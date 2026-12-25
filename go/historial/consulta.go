package historial

import (
	"errors"
	"path/filepath"

	"pidashboard/formato"
)

var (
	ErrRango   = errors.New("el rango de fechas no es válido")
	ErrEntidad = errors.New("la entidad no existe")
)

const maxPuntos = 720

// Consultar agrupa los minutos entre desde y hasta en 720 puntos como máximo.
func (h *Historial) Consultar(entidad string, desde, hasta int64) (formato.Historial, error) {
	const lejos = 1 << 40 // más allá no es una fecha, y así nada se desborda
	if desde < 0 || hasta > lejos || desde >= hasta {
		return formato.Historial{}, ErrRango
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	n, hay := h.orden[entidad]
	if !hay {
		return formato.Historial{}, ErrEntidad
	}
	ini, fin := desde/60, (hasta+59)/60
	ini = max(ini, fin-diasGuardados*minutosDia)
	paso := (fin - ini + maxPuntos - 1) / maxPuntos

	type grupo struct {
		cpu, ram     promedio
		cpuMax, temp uint16
		ramMax       uint32
		hay          bool
	}
	grupos := make([]grupo, (fin-ini+paso-1)/paso)
	sumar := func(r Registro) {
		m := int64(r.Minuto)
		if r.Entidad != uint16(n) || m < ini || m >= fin {
			return
		}
		g := &grupos[(m-ini)/paso]
		if !g.hay {
			*g = grupo{cpuMax: nada16, temp: nada16, ramMax: nada32, hay: true}
		}
		if r.CPU != nada16 {
			g.cpu.agregar(int64(r.CPU), int64(r.Lecturas))
		}
		if r.RAM != nada32 {
			g.ram.agregar(int64(r.RAM), int64(r.Lecturas))
		}
		g.cpuMax, g.temp, g.ramMax = mayor16(g.cpuMax, r.CPUMax), mayor16(g.temp, r.Temp), mayor32(g.ramMax, r.RAMMax)
	}

	// Lo reciente está en memoria; lo demás se lee del disco.
	for _, r := range h.memoria {
		if r.Minuto >= h.memoriaDesde {
			sumar(r)
		}
	}
	if h.carpeta != "" {
		for m := ini / minutosDia * minutosDia; m < fin && m < int64(h.memoriaDesde); m += minutosDia {
			err := leerArchivo(filepath.Join(h.carpeta, dia(uint32(m))), func(r Registro) {
				if r.Minuto < h.memoriaDesde {
					sumar(r)
				}
			})
			if err != nil {
				return formato.Historial{}, err
			}
		}
	}

	r := formato.Historial{V: formato.Version, Entidad: entidad, Desde: ini * 60, Hasta: fin * 60, PasoMin: paso, Puntos: []formato.Punto{}}
	for i, g := range grupos {
		if g.hay {
			r.Puntos = append(r.Puntos, formato.Punto{
				Hora:   (ini + int64(i)*paso) * 60,
				CPUPct: pct(g.cpu.corto()), CPUMax: pct(g.cpuMax),
				RAMKB: kb(g.ram.largo()), RAMMaxKB: kb(g.ramMax),
				TemperaturaMaxima: decimas(g.temp),
			})
		}
	}
	return r, nil
}

func pct(v uint16) *float64     { return entre(v, 100) }
func decimas(v uint16) *float64 { return entre(v, 10) }

func entre(v uint16, n float64) *float64 {
	if v == nada16 {
		return nil
	}
	f := float64(v) / n
	return &f
}

func kb(v uint32) *int64 {
	if v == nada32 {
		return nil
	}
	n := int64(v)
	return &n
}
