package agente

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"pidashboard/casos"
	"pidashboard/formato"
)

const (
	rutaInventario = "/run/pi-dashboard/inventario.json"
	rutaProyectos  = "/etc/pi-dashboard/proyectos.json"
)

func proyecto(t *testing.T, e formato.Estado, id string) formato.Proyecto {
	t.Helper()
	for _, p := range e.Proyectos {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no está %s", id)
	return formato.Proyecto{}
}

// siguiente repite una lectura más adelante, sin que nada haya consumido CPU.
func siguiente(l casos.Lectura, ms int64) casos.Lectura {
	l.MS += ms
	l.Hora += ms / 1000
	l.Consulta = false
	return l
}

func TestLoQueSeGuarda(t *testing.T) {
	c := caso(t, "contenedor-desconocido-61s") // trae «sin-identificar»
	p := nueva(c)
	var e formato.Estado
	for _, l := range c.Lecturas {
		e = p.leer(l)
	}
	proyecto(t, e, formato.SinIdentificar)
	ultima := c.Lecturas[len(c.Lecturas)-1]
	p.leer(siguiente(ultima, 60000)) // cierra el minuto
	hora := ultima.Hora + 60
	if ids := slices.Sorted(slices.Values(p.h.ConRegistros(hora))); !reflect.DeepEqual(ids, []string{"media-player", "revistas-hd", "sitio-pruebas"}) {
		t.Errorf("se guardaron %v", ids)
	}
	r, err := p.h.Consultar(formato.Pi, ultima.Hora-120, hora)
	if err != nil || len(r.Puntos) != 1 {
		t.Fatalf("%+v, %v", r, err)
	}
	if u := r.Puntos[0]; *u.RAMMaxKB != *e.RAM.UsadaKB || *u.TemperaturaMaxima != *e.Temperatura.CPU || *u.CPUMax != *e.CPU.Pct {
		t.Errorf("de la Pi se guardó %+v", u)
	}
	r, _ = p.h.Consultar("revistas-hd", ultima.Hora-120, hora)
	if len(r.Puntos) != 1 || *r.Puntos[0].RAMMaxKB != *proyecto(t, e, "revistas-hd").RAMKB {
		t.Errorf("de revistas-hd se guardó %+v", r.Puntos)
	}
}

// Los ocultos y los que ya no existen no se guardan.
func TestLoQueNoSeGuarda(t *testing.T) {
	for _, nombre := range []string{"eliminado", "configuracion"} {
		c := caso(t, nombre)
		c.Historial = nil
		p := nueva(c)
		var e formato.Estado
		for _, l := range c.Lecturas {
			e = p.leer(l)
		}
		ultima := c.Lecturas[len(c.Lecturas)-1]
		p.leer(siguiente(ultima, 60000))
		var visibles []string
		for _, x := range e.Proyectos {
			if len(x.Partes) > 0 {
				visibles = append(visibles, x.ID)
			}
		}
		if ids := p.h.ConRegistros(ultima.Hora + 60); !reflect.DeepEqual(ids, visibles) {
			t.Errorf("%s: se guardaron %v y se ven %v", nombre, ids, visibles)
		}
	}
}

// Si la lista llega después de la primera lectura, sus servicios ya llevaban tiempo
// corriendo. Tomar su contador completo daría un salto falso al 100 %.
func TestListasQueLleganTarde(t *testing.T) {
	c := caso(t, "normal")
	antes, despues := c.Lecturas[0], c.Lecturas[1]
	inventario, systemctl := antes.Archivos[rutaInventario], antes.Systemctl
	delete(antes.Archivos, rutaInventario)
	antes.Systemctl = nil
	p := nueva(c)
	p.leer(antes)
	despues.Archivos[rutaInventario], despues.Systemctl = inventario, systemctl
	e := p.leer(despues)
	for _, id := range []string{"media-player", "revistas-hd"} {
		if x := proyecto(t, e, id); x.CPUPct != nil || x.RAMKB == nil {
			t.Errorf("%s: CPU %v, RAM %v", id, x.CPUPct, x.RAMKB)
		}
	}
	e = p.leer(siguiente(despues, 2000))
	for _, id := range []string{"media-player", "revistas-hd"} {
		if x := proyecto(t, e, id); x.CPUPct == nil || *x.CPUPct != 0 {
			t.Errorf("%s en la siguiente: CPU %v", id, x.CPUPct)
		}
	}
}

// Un contador que no se pudo leer la vez anterior tampoco da un salto.
func TestContadorIlegible(t *testing.T) {
	c := caso(t, "normal")
	const ruta = "/sys/fs/cgroup/system.slice/revistas-hd-v2.service/cpu.stat"
	delete(c.Lecturas[0].Archivos, ruta)
	p := nueva(c)
	p.leer(c.Lecturas[0])
	if x := proyecto(t, p.leer(c.Lecturas[1]), "revistas-hd"); x.CPUPct != nil {
		t.Errorf("CPU %v", *x.CPUPct)
	}
}

func TestConfiguracion(t *testing.T) {
	c := caso(t, "normal")
	p := nueva(c)
	l := c.Lecturas[0]
	poner := func(texto string) formato.Estado {
		l = siguiente(l, 2000)
		if l.Archivos[rutaProyectos] = texto; texto == "" {
			delete(l.Archivos, rutaProyectos)
		}
		return p.leer(l)
	}
	if e := p.leer(l); proyecto(t, e, "revistas-hd").Nombre != "revistas" {
		t.Error("no leyó la configuración")
	}
	for _, mala := range []string{"{", "null", "[]", `{"nombres":[]}`, "\n"} {
		if e := poner(mala); proyecto(t, e, "revistas-hd").Nombre != "revistas" {
			t.Errorf("con %q debe seguir la anterior", mala)
		}
	}
	// Un sufijo vacío no debe trabar al agente.
	if e := poner(`{"sufijos":["","-player"]}`); proyecto(t, e, "media").Nombre != "media" {
		t.Error("no usó el sufijo")
	}
	if e := poner(""); proyecto(t, e, "revistas-hd").Nombre != "revistas-hd" {
		t.Error("sin archivo no hay nombres")
	}
}

func TestDueno(t *testing.T) {
	c := caso(t, "normal")
	p := nueva(c)
	if p.l.Dueno("/system.slice/revistas-hd-v2.service") != nil {
		t.Error("antes de leer no hay dueños")
	}
	p.leer(c.Lecturas[0])
	const usuario = "/user.slice/user-1000.slice/user@1000.service"
	for cgroup, debe := range map[string]string{
		"/system.slice/revistas-hd-v2.service":                               "revistas-hd",
		"/system.slice/revistas-hd-v2.service/hijo/nieto":                    "revistas-hd",
		"/system.slice/revistas-hd-v2.service-otro":                          "",
		usuario + "/user.slice/docker-" + strings.Repeat("1", 64) + ".scope": "sitio-pruebas",
		usuario + "/app.slice/media-player.service":                          "media-player",
		usuario + "/app.slice/docker.service":                                "",
		"/system.slice/ssh.service":                                          "",
		"/":                                                                  "", "": "",
	} {
		d := p.l.Dueno(cgroup)
		if d == nil && debe != "" || d != nil && *d != debe {
			t.Errorf("%s: %v, debe ser %q", cgroup, d, debe)
		}
	}
}

// Nada de lo que se manda trae rutas ni cgroups.
func TestSinDatosPrivados(t *testing.T) {
	c := caso(t, "normal")
	p := nueva(c)
	p.leer(c.Lecturas[0])
	e := p.leer(c.Lecturas[1])
	e.Discos = nil // aquí las rutas son los montajes, y sí van
	b, _ := json.Marshal(e)
	for _, no := range []string{"/", strings.Repeat("1", 13)} {
		if strings.Contains(string(b), no) {
			t.Errorf("el JSON trae %q: %s", no, b)
		}
	}
}

func TestInventarioConDatosRaros(t *testing.T) {
	c := caso(t, "normal")
	p := nueva(c)
	bueno := p.leer(c.Lecturas[0])
	l := c.Lecturas[1]
	for _, malo := range []string{"", "null", "[]", `{"v":1}`, `{"v":1,"hora":"ayer","contenedores":[],"servicios":[]}`, `{"v":1,"hora":1798086874,"contenedores":{},"servicios":[]}`} {
		l.Archivos[rutaInventario] = malo
		e := p.leer(l)
		if len(e.Proyectos) != len(bueno.Proyectos) {
			t.Errorf("con %q quedaron %d proyectos", malo, len(e.Proyectos))
		}
		l = siguiente(l, 2000)
	}
}

func TestEnlaceRepetido(t *testing.T) {
	c := caso(t, "normal")
	l := c.Lecturas[0]
	l.Archivos["/etc/systemd/system/alias.service"] = ""
	l.Systemctl["alias.service"] = l.Systemctl["revistas-hd-v2.service"]
	n := 0
	for _, x := range proyecto(t, nueva(c).leer(l), "revistas-hd").Partes {
		if x.Nombre == "revistas-hd-v2.service" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("salió %d veces", n)
	}
	if !slices.IsSortedFunc(proyecto(t, nueva(c).leer(l), "revistas-hd").Partes, func(a, b formato.Parte) int { return strings.Compare(a.Nombre, b.Nombre) }) {
		t.Error("las partes no van en orden")
	}
}
