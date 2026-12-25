package agente

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"pidashboard/formato"
)

const (
	cuantosProcesos = 25
	esperaMinima    = 1000  // ms: antes de esto se contesta lo mismo
	esperaMaxima    = 10000 // ms: después, la petición anterior ya no sirve
)

// Procesos contesta /v1/procesos. Solo lee /proc cuando alguien lo pide.
type Procesos struct {
	f     Fuente
	dueno func(cgroup string) *string

	mu        sync.Mutex
	hay       bool
	ms        int64
	respuesta formato.Procesos
	antes     map[int]proceso
}

type proceso struct {
	pid      int
	nombre   string
	proyecto *string
	inicio   int64 // con el PID, identifica al proceso
	tics     int64
	aumento  *int64 // en tics; nil si no se sabe
	ram      int64
}

func NuevosProcesos(f Fuente, dueno func(string) *string) *Procesos {
	return &Procesos{f: f, dueno: dueno}
}

// Pedir se puede llamar desde varias rutinas a la vez.
func (p *Procesos) Pedir(ms, hora int64) formato.Procesos {
	p.mu.Lock()
	defer p.mu.Unlock()
	paso := ms - p.ms
	if p.hay && paso < esperaMinima {
		return p.respuesta
	}
	conCPU := p.hay && paso <= esperaMaxima

	ahora := map[int]proceso{}
	var todos []proceso
	pids, _ := p.f.Lista("/proc")
	for _, nombre := range pids {
		pid, err := strconv.Atoi(nombre)
		if err != nil {
			continue
		}
		x, bien := p.leer(pid)
		if !bien {
			continue
		}
		if conCPU {
			a := x.tics
			if previo, hay := p.antes[pid]; hay && previo.inicio == x.inicio && x.tics >= previo.tics {
				a -= previo.tics
			}
			x.aumento = &a
		}
		ahora[pid] = x
		todos = append(todos, x)
	}

	r := formato.Procesos{V: formato.Version, Hora: hora, Procesos: []formato.Proceso{}}
	nucleos := int64(len(leerTiempos(p.f)) - 1)
	for _, x := range elegir(todos) {
		s := formato.Proceso{PID: x.pid, Nombre: x.nombre, Proyecto: x.proyecto, RAMKB: x.ram}
		if x.aumento != nil {
			s.CPUPct = formato.Pct(porcentaje(*x.aumento*10, paso*nucleos))
		}
		r.Procesos = append(r.Procesos, s)
	}
	p.hay, p.ms, p.respuesta, p.antes = true, ms, r, ahora
	return r
}

// leer da falso si el proceso terminó mientras se leía.
func (p *Procesos) leer(pid int) (x proceso, bien bool) {
	carpeta := "/proc/" + strconv.Itoa(pid)
	b, err := p.f.Leer(carpeta + "/stat")
	if err != nil {
		return x, false
	}
	s := string(b)
	abre, cierra := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
	if abre < 0 || cierra < abre {
		return x, false
	}
	// Después del último paréntesis va el campo 3.
	resto := strings.Fields(s[cierra+1:])
	if len(resto) < 20 {
		return x, false
	}
	usuario, sistema, inicio := aNumero(resto[14-3]), aNumero(resto[15-3]), aNumero(resto[22-3])
	memoria := campos(p.f, carpeta+"/status")
	cgroup := texto(p.f, carpeta+"/cgroup")
	if usuario == nil || sistema == nil || inicio == nil || memoria == nil || cgroup == nil {
		return x, false
	}
	x = proceso{
		pid: pid, inicio: *inicio, tics: *usuario + *sistema, ram: memoria["RssAnon"] + memoria["RssShmem"],
		nombre: string([]rune(s[abre+1 : cierra])), // cada byte inválido pasa a U+FFFD
	}
	if ruta, hay := strings.CutPrefix(*cgroup, "0::"); hay {
		x.proyecto = p.dueno(ruta)
	}
	return x, true
}

// elegir deja los que más CPU y los que más RAM usan, ordenados por RAM.
func elegir(todos []proceso) []proceso {
	porRAM := func(a, b proceso) int { return cmp.Or(cmp.Compare(b.ram, a.ram), cmp.Compare(a.pid, b.pid)) }
	porCPU := func(a, b proceso) int { return cmp.Or(cmp.Compare(*b.aumento, *a.aumento), cmp.Compare(a.pid, b.pid)) }
	primeros := func(v []proceso) []proceso { return v[:min(cuantosProcesos, len(v))] }

	orden := slices.SortedFunc(slices.Values(todos), porRAM)
	elegidos := slices.Clone(primeros(orden))
	if len(orden) > 0 && orden[0].aumento != nil {
		slices.SortFunc(orden, porCPU)
		for _, x := range primeros(orden) {
			if !slices.ContainsFunc(elegidos, func(y proceso) bool { return y.pid == x.pid }) {
				elegidos = append(elegidos, x)
			}
		}
	}
	slices.SortFunc(elegidos, porRAM)
	return elegidos
}
