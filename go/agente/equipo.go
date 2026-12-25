package agente

import (
	"slices"
	"strconv"
	"strings"

	"pidashboard/formato"
)

// contadores son los valores acumulados de una lectura. Se restan de los siguientes.
// Un nil es un contador que existía pero no se pudo leer.
type contadores struct {
	ms            int64
	cpu           []tiempos // el total y después cada núcleo
	lee, escribe  map[string]*int64
	recibe, envia map[string]*int64
	partes        map[string]*int64 // microsegundos de CPU de cada cgroup
}

type tiempos struct{ total, ocupado int64 }

// porcentaje de a entre b, en centésimas y sin pasar de 100 %.
func porcentaje(a, b int64) *int {
	if b <= 0 {
		return nil
	}
	p := int(min((20000*max(a, 0)+b)/(2*b), 10000))
	return &p
}

// aumento desde la lectura anterior. Un contador que bajó, o que no existía, empezó
// desde cero.
func aumento(antes map[string]*int64, clave string, ahora *int64) *int64 {
	previo, existia := antes[clave]
	switch {
	case ahora == nil || existia && previo == nil:
		return nil
	case !existia || *ahora < *previo:
		return ahora
	}
	d := *ahora - *previo
	return &d
}

// velocidad suma lo que aumentó cada disco o interfaz, en bytes por segundo.
func velocidad(antes, ahora map[string]*int64, ms int64) *int64 {
	if antes == nil || ahora == nil || ms <= 0 {
		return nil
	}
	var suma int64
	for clave, v := range ahora {
		a := aumento(antes, clave, v)
		if a == nil {
			return nil
		}
		suma += *a
	}
	suma = suma * 1000 / ms
	return &suma
}

func leerEquipo(f Fuente) formato.Equipo {
	e := formato.Equipo{Nombre: texto(f, "/proc/sys/kernel/hostname"), Modelo: texto(f, "/proc/device-tree/model")}
	if e.Modelo != nil {
		*e.Modelo, _, _ = strings.Cut(*e.Modelo, " Model")
	}
	if s := texto(f, "/proc/uptime"); s != nil {
		entero, _, _ := strings.Cut(*s, ".")
		e.EncendidoS = aNumero(entero)
	}
	return e
}

func leerCarga(f Fuente) []float64 {
	carga := []float64{}
	s := texto(f, "/proc/loadavg")
	if s == nil {
		return carga
	}
	p := strings.Fields(*s)
	for _, x := range p[:min(3, len(p))] {
		v, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return []float64{}
		}
		carga = append(carga, v)
	}
	return carga
}

func leerRAM(f Fuente) formato.RAM {
	m := campos(f, "/proc/meminfo")
	dato := func(clave string) *int64 {
		if v, hay := m[clave]; hay {
			return &v
		}
		return nil
	}
	resta := func(a, b *int64) *int64 {
		if a == nil || b == nil {
			return nil
		}
		v := *a - *b
		return &v
	}
	r := formato.RAM{TotalKB: dato("MemTotal"), DisponibleKB: dato("MemAvailable")}
	r.UsadaKB = resta(r.TotalKB, r.DisponibleKB)
	r.SwapUsadaKB = resta(dato("SwapTotal"), dato("SwapFree"))
	return r
}

// leerTiempos lee los primeros 8 campos de cada línea cpu: user, nice, system, idle,
// iowait, irq, softirq y steal.
func leerTiempos(f Fuente) []tiempos {
	b, err := f.Leer("/proc/stat")
	if err != nil {
		return nil
	}
	var todos []tiempos
	for r := range strings.Lines(string(b)) {
		p := strings.Fields(r)
		if len(p) < 9 || !strings.HasPrefix(p[0], "cpu") {
			break // las líneas cpu van primero
		}
		var t tiempos
		for i, x := range p[1:9] {
			n := aNumero(x)
			if n == nil {
				return nil
			}
			t.total += *n
			if i != 3 && i != 4 {
				t.ocupado += *n
			}
		}
		todos = append(todos, t)
	}
	return todos
}

// usoCPU devuelve el porcentaje total y el de cada núcleo.
func usoCPU(antes, ahora []tiempos) (total *int, nucleos []*int) {
	nucleos = make([]*int, max(len(ahora)-1, 0))
	for i, t := range ahora {
		if i >= len(antes) {
			break
		}
		p := porcentaje(t.ocupado-antes[i].ocupado, t.total-antes[i].total)
		if i == 0 {
			total = p
		} else {
			nucleos[i-1] = p
		}
	}
	return total, nucleos
}

// sensores son los valores de hwmon, buscados por nombre: el número de cada uno cambia
// de un arranque a otro.
type sensores struct {
	cpu, nvme   *int // décimas de grado
	ventilador  *int64
	voltajeBajo *bool
}

func leerSensores(f Fuente) (s sensores) {
	const base = "/sys/class/hwmon/"
	lista, _ := f.Lista(strings.TrimSuffix(base, "/"))
	grados := func(ruta string) *int {
		v := numero(f, ruta)
		if v == nil {
			return nil
		}
		d := int((*v + 50) / 100)
		return &d
	}
	for _, h := range lista {
		nombre := texto(f, base+h+"/name")
		if nombre == nil {
			continue
		}
		switch *nombre {
		case "cpu_thermal":
			s.cpu = grados(base + h + "/temp1_input")
		case "nvme":
			if s.nvme == nil {
				s.nvme = grados(base + h + "/temp1_input")
			}
		case "pwmfan":
			s.ventilador = numero(f, base+h+"/fan1_input")
		case "rpi_volt":
			if v := numero(f, base+h+"/in0_lcrit_alarm"); v != nil {
				bajo := *v == 1
				s.voltajeBajo = &bajo
			}
		}
	}
	return s
}

func decimas(v *int) *float64 {
	if v == nil {
		return nil
	}
	f := float64(*v) / 10
	return &f
}

// Los espacios de una ruta vienen en octal en /proc/self/mounts.
var sinEscapes = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

func leerDiscos(f Fuente) []formato.Disco {
	discos := []formato.Disco{}
	b, _ := f.Leer("/proc/self/mounts")
	vistos := map[string]bool{}
	for r := range strings.Lines(string(b)) {
		p := strings.Fields(r)
		if len(p) < 2 || !strings.HasPrefix(p[0], "/dev/") || vistos[p[0]] || p[1] == "/boot" || strings.HasPrefix(p[1], "/boot/") {
			continue
		}
		vistos[p[0]] = true
		d := formato.Disco{Montaje: sinEscapes.Replace(p[1])}
		if total, libre, err := f.Disco(d.Montaje); err == nil {
			usado := total - libre
			d.TotalKB, d.UsadoKB = &total, &usado
		}
		discos = append(discos, d)
	}
	return discos
}

// leerActividad lee los bytes leídos y escritos por cada disco completo.
func leerActividad(f Fuente) (lee, escribe map[string]*int64) {
	b, err := f.Leer("/proc/diskstats")
	bloques, err2 := f.Lista("/sys/block")
	if err != nil || err2 != nil {
		return nil, nil
	}
	lee, escribe = map[string]*int64{}, map[string]*int64{}
	bytesDe := func(sectores string) *int64 {
		n := aNumero(sectores)
		if n != nil {
			*n *= 512
		}
		return n
	}
	for r := range strings.Lines(string(b)) {
		p := strings.Fields(r)
		if len(p) < 10 || !slices.Contains(bloques, p[2]) || strings.HasPrefix(p[2], "loop") || strings.HasPrefix(p[2], "ram") || strings.HasPrefix(p[2], "zram") {
			continue
		}
		lee[p[2]], escribe[p[2]] = bytesDe(p[5]), bytesDe(p[9])
	}
	return lee, escribe
}

// leerRed lee los bytes de las interfaces físicas.
func leerRed(f Fuente) (recibe, envia map[string]*int64) {
	const base = "/sys/class/net/"
	interfaces, err := f.Lista(strings.TrimSuffix(base, "/"))
	if err != nil {
		return nil, nil
	}
	recibe, envia = map[string]*int64{}, map[string]*int64{}
	for _, i := range interfaces {
		if _, err := f.Lista(base + i + "/device"); err != nil {
			continue
		}
		recibe[i] = numero(f, base+i+"/statistics/rx_bytes")
		envia[i] = numero(f, base+i+"/statistics/tx_bytes")
	}
	return recibe, envia
}
