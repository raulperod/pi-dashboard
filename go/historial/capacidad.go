package historial

import (
	"slices"

	"pidashboard/formato"
)

const (
	tipicoMinimoKB = 51200 // los proyectos más chicos inflarían el resultado
	cpuDisponible  = 7000  // 70 %, en centésimas: el resto es la reserva
)

// resumen es lo que la capacidad saca del historial. Se calcula una vez por minuto.
type resumen struct {
	picoRAM              *int64
	picoCPU              int64
	tipicoRAM, tipicoCPU int64
	hayTipico            bool
	dias                 int64
}

// Capacidad calcula cuántos proyectos más caben.
func (h *Historial) Capacidad(totalKB, disponibleKB *int64, hora int64) formato.Capacidad {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.resumenListo || h.resumenMinuto != hora/60 {
		h.resumen, h.resumenMinuto, h.resumenListo = h.resumir(hora/60), hora/60, true
	}
	s := h.resumen
	c := formato.Capacidad{PicoKB: s.picoRAM, DiasMedidos: s.dias}
	if totalKB == nil {
		return c
	}
	reserva := *totalKB * 20 / 100
	c.ReservaKB = &reserva
	if disponibleKB != nil {
		libre := max(*disponibleKB-reserva, 0)
		c.LibreAhoraKB = &libre
	}
	if s.dias == 0 || !s.hayTipico {
		return c
	}
	caben, limita := max((*totalKB-reserva-*s.picoRAM)/s.tipicoRAM, 0), "ram"
	if s.tipicoCPU > 0 {
		if porCPU := max((cpuDisponible-s.picoCPU)/s.tipicoCPU, 0); porCPU < caben {
			caben, limita = porCPU, "cpu"
		}
	}
	c.TipicoKB, c.Caben, c.Limita = &s.tipicoRAM, &caben, &limita
	return c
}

func (h *Historial) resumir(ahora int64) resumen {
	type maximos struct {
		ram uint32
		cpu []uint16
	}
	porEntidad := make([]maximos, len(h.ids))
	for i := range porEntidad {
		porEntidad[i].ram = nada32
	}
	desde := ahora - diasMemoria*minutosDia
	for _, r := range h.memoria {
		if m := int64(r.Minuto); m <= desde || m > ahora || int(r.Entidad) >= len(porEntidad) {
			continue
		}
		e := &porEntidad[r.Entidad]
		e.ram = mayor32(e.ram, r.RAMMax)
		if r.CPUMax != nada16 {
			e.cpu = append(e.cpu, r.CPUMax)
		}
	}

	var s resumen
	if h.primeroPi != 0 {
		s.dias = min(max((ahora-int64(h.primeroPi))/minutosDia, 0), diasMemoria)
	}
	s.picoRAM, s.picoCPU = kb(porEntidad[0].ram), percentil95(porEntidad[0].cpu)
	var ram, cpu promedio
	for _, e := range porEntidad[1:] {
		if e.ram != nada32 && e.ram > tipicoMinimoKB {
			ram.agregar(int64(e.ram), 1)
			cpu.agregar(percentil95(e.cpu), 1)
		}
	}
	s.tipicoRAM, s.hayTipico = ram.valor()
	s.tipicoCPU, _ = cpu.valor()
	s.hayTipico = s.hayTipico && s.picoRAM != nil
	return s
}

// percentil95 ordena la lista que recibe.
func percentil95(v []uint16) int64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return int64(v[(95*len(v)+99)/100-1])
}
