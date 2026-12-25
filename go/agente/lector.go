package agente

import (
	"maps"
	"slices"
	"sync/atomic"

	"pidashboard/formato"
	"pidashboard/historial"
)

// Lector convierte lo que dice la Pi en la respuesta de /v1/estado. Recuerda la
// lectura anterior, así que lo usa una sola rutina.
type Lector struct {
	f      Fuente
	h      *historial.Historial
	agente formato.Agente
	antes  *contadores // nil en la primera lectura
	m      memoria
	duenos atomic.Pointer[map[string]string] // del cgroup al proyecto

	rutaInventario, rutaProyectos string
}

// Dónde están los dos archivos que no son del sistema.
const (
	RutaInventario = "/run/pi-dashboard/inventario.json"
	RutaProyectos  = "/etc/pi-dashboard/proyectos.json"
)

// Rutas cambia los archivos del inventario y de la configuración.
func (l *Lector) Rutas(inventario, proyectos string) {
	l.rutaInventario, l.rutaProyectos = inventario, proyectos
}

func NuevoLector(f Fuente, h *historial.Historial, lenguaje, version string) *Lector {
	return &Lector{f: f, h: h, agente: formato.Agente{Lenguaje: lenguaje, Version: version},
		rutaInventario: RutaInventario, rutaProyectos: RutaProyectos}
}

// Leer hace una lectura completa. ms es un reloj que nunca retrocede y hora, los
// segundos unix.
func (l *Lector) Leer(ms, hora int64) formato.Estado {
	l.leerConfiguracion()
	l.leerInventario(ms)
	ahora := &contadores{ms: ms, cpu: leerTiempos(l.f), partes: map[string]*int64{}}
	ahora.lee, ahora.escribe = leerActividad(l.f)
	ahora.recibe, ahora.envia = leerRed(l.f)

	e := formato.Estado{V: formato.Version, Hora: hora, Agente: l.agente, Equipo: leerEquipo(l.f), RAM: leerRAM(l.f), Discos: leerDiscos(l.f)}
	if n := int64(len(ahora.cpu) - 1); n > 0 {
		e.Equipo.Nucleos = &n
	}

	antes := l.antes
	if antes == nil {
		antes = &contadores{ms: ms}
	}
	total, nucleos := usoCPU(antes.cpu, ahora.cpu)
	e.CPU = formato.CPU{Pct: formato.Pct(total), NucleosPct: []*float64{}, Carga: leerCarga(l.f)}
	for _, n := range nucleos {
		e.CPU.NucleosPct = append(e.CPU.NucleosPct, formato.Pct(n))
	}
	if khz := numero(l.f, "/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq"); khz != nil {
		*khz /= 1000
		e.CPU.MHz = khz
	}
	paso := ms - antes.ms
	e.DiscoBPS = formato.DiscoBPS{Lee: velocidad(antes.lee, ahora.lee, paso), Escribe: velocidad(antes.escribe, ahora.escribe, paso)}
	e.RedBPS = formato.RedBPS{Recibe: velocidad(antes.recibe, ahora.recibe, paso), Envia: velocidad(antes.envia, ahora.envia, paso)}

	s := leerSensores(l.f)
	e.Temperatura = formato.Temperatura{CPU: decimas(s.cpu), NVMe: decimas(s.nvme)}
	e.VentiladorRPM, e.VoltajeBajo = s.ventilador, s.voltajeBajo

	if l.m.hora != nil {
		edad := max(hora-*l.m.hora, 0)
		e.InventarioS = &edad
	}
	l.proyectos(&e, ahora, total, s.cpu)
	e.Capacidad = l.h.Capacidad(e.RAM.TotalKB, e.RAM.DisponibleKB, hora)
	l.antes = ahora
	l.m.sistema.leido()
	l.m.usuario.leido()
	return e
}

// proyectos reparte el consumo de la Pi y lo anota en el historial.
func (l *Lector) proyectos(e *formato.Estado, ahora *contadores, totalCPU, temperatura *int) {
	grupos := map[string][]parte{}
	duenos := map[string]string{}
	for _, p := range l.partes(ahora.ms, e.Hora) {
		l.medir(&p, l.antes, ahora, int64(max(len(ahora.cpu)-1, 0)))
		grupos[p.proyecto] = append(grupos[p.proyecto], p)
		if p.cgroup != "" {
			duenos[p.cgroup] = p.proyecto
		}
	}
	l.duenos.Store(&duenos)

	e.Sistema.Partes = []formato.Parte{}
	for _, p := range grupos[""] {
		p.CPUPct = formato.Pct(p.cpu)
		e.Sistema.Partes = append(e.Sistema.Partes, p.Parte)
	}
	delete(grupos, "")
	if l.m.sistema.consultado && l.m.usuario.consultado && l.m.conocidos {
		for _, id := range l.h.ConRegistros(e.Hora) {
			// Si ahora tiene otro nombre o está oculto, ya está en otra fila.
			if _, hay := grupos[id]; !hay && l.m.config.proyecto(id) == id {
				grupos[id] = nil
			}
		}
	}

	restoCPU, restoRAM := totalCPU, e.RAM.UsadaKB
	muestras := []historial.Muestra{{ID: formato.Pi, CPU: totalCPU, RAM: e.RAM.UsadaKB}}
	e.Proyectos = []formato.Proyecto{}
	for _, id := range slices.Sorted(maps.Keys(grupos)) {
		p, cpu := l.m.config.armar(id, grupos[id])
		if id != formato.SinIdentificar {
			orden := l.h.Orden(id)
			p.Orden = &orden
			if len(p.Partes) > 0 {
				muestras = append(muestras, historial.Muestra{ID: id, CPU: cpu, RAM: p.RAMKB})
			}
		}
		restoCPU, restoRAM = menos(restoCPU, cpu), menos(restoRAM, p.RAMKB)
		e.Proyectos = append(e.Proyectos, p)
	}
	e.Sistema.CPUPct, e.Sistema.RAMKB = formato.Pct(restoCPU), restoRAM
	l.h.Anotar(e.Hora, temperatura, muestras)
}

// menos resta sin bajar de cero. Un proyecto sin dato no se resta.
func menos[T int | int64](a, b *T) *T {
	if a == nil || b == nil {
		return a
	}
	r := max(*a-*b, 0)
	return &r
}
