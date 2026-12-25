package ventana

import (
	"slices"
	"time"

	"pidashboard/formato"
)

const (
	cadaCuanto      = 2 * time.Second
	sinConexionCada = 5 * time.Second
	fallasSeguidas  = 3
	segundosEnVivo  = 60
	muestraSistema  = "_sistema" // «Sistema y otros», que el agente no guarda aparte
)

// Los tres estados de la conexión.
const (
	Conectando  = "Conectando…"
	EnLinea     = "En línea"
	SinConexion = "Sin conexión"
)

// Modelo es lo que la ventana sabe de la Pi.
type Modelo struct {
	datos     *formato.Estado
	recibido  time.Time
	ahora     time.Time
	fallas    int
	problema  string
	recientes []instante
}

type instante struct {
	hora  int64
	datos map[string]Muestra
}

// Muestra es el consumo en un momento. Un nil es un dato que falta.
type Muestra struct {
	Hora             int64
	CPU, Temperatura *float64
	RAM              *int64
}

// Vista es lo que se dibuja.
type Vista struct {
	Estado   string
	Detalle  string // la edad de los datos, si no hay conexión
	Problema string // por qué falló la última petición
	Atenuado bool
	Datos    *formato.Estado // nil si no hay nada que mostrar
	Avisos   []string
	Espera   time.Duration // cuánto falta para volver a pedir
}

// Recibir anota una respuesta o una falla.
func (m *Modelo) Recibir(e *formato.Estado, err error, ahora time.Time) {
	m.ahora = ahora.Round(0) // la hora de pared: el otro reloj se detiene si la PC se suspende
	if err != nil {
		m.fallas++
		m.problema = err.Error()
		return
	}
	m.datos, m.recibido, m.fallas, m.problema = e, m.ahora, 0, ""
	m.anotar(e)
}

func (m *Modelo) anotar(e *formato.Estado) {
	if n := len(m.recientes); n > 0 {
		ultima := m.recientes[n-1].hora
		if e.Hora == ultima {
			return
		}
		if e.Hora < ultima {
			m.recientes = nil
		}
	}
	i := instante{e.Hora, map[string]Muestra{formato.Pi: {Hora: e.Hora, CPU: e.CPU.Pct, RAM: e.RAM.UsadaKB, Temperatura: e.Temperatura.CPU}}}
	i.datos[muestraSistema] = Muestra{Hora: e.Hora, CPU: e.Sistema.CPUPct, RAM: e.Sistema.RAMKB}
	for _, p := range e.Proyectos {
		i.datos[p.ID] = Muestra{Hora: e.Hora, CPU: p.CPUPct, RAM: p.RAMKB}
	}
	m.recientes = append(m.recientes, i)
	m.recientes = slices.DeleteFunc(m.recientes, func(x instante) bool { return x.hora < e.Hora-segundosEnVivo })
}

// Recientes son las lecturas del último minuto de la Pi o de un proyecto, con la hora
// de la Pi. Si faltaron lecturas, se nota en las horas.
func (m *Modelo) Recientes(id string) []Muestra {
	r := make([]Muestra, len(m.recientes))
	for i, x := range m.recientes {
		r[i] = x.datos[id]
		r[i].Hora = x.hora
	}
	return r
}

func (m *Modelo) Vista() Vista {
	v := Vista{Estado: EnLinea, Problema: m.problema, Datos: m.datos, Espera: cadaCuanto}
	switch {
	case m.fallas >= fallasSeguidas:
		v.Estado, v.Espera, v.Atenuado = SinConexion, sinConexionCada, m.datos != nil
		if m.datos != nil {
			v.Detalle = "datos de " + HaceCuanto(int64(m.ahora.Sub(m.recibido).Seconds()))
		}
	case m.datos == nil:
		v.Estado = Conectando
	}
	if m.datos != nil {
		v.Avisos = Avisos(m.datos)
	}
	return v
}
