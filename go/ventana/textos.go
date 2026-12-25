// Package ventana es la ventana de Pi Dashboard para Windows, con Gio. Los textos y
// las reglas de conexión están en comun/formato.md.
package ventana

import (
	"fmt"
	"math"

	"pidashboard/formato"
)

const nada = "—" // un dato que falta

// Los redondeos van con enteros: fmt redondea la mitad al par más cercano.
func conDecimal(decimas int64) string { return fmt.Sprintf("%d.%d", decimas/10, decimas%10) }

func Porcentaje(v *float64) string {
	if v == nil {
		return nada
	}
	c := int64(math.Round(*v * 100))
	if c > 0 && c < 10 {
		return "<0.1 %"
	}
	return conDecimal((c+5)/10) + " %"
}

func KB(v *int64) string {
	if v == nil {
		return nada
	}
	if *v > 0 && *v < 512 {
		return "<1 MB"
	}
	if mb := (*v + 512) / 1024; mb <= 1023 {
		return fmt.Sprintf("%d MB", mb)
	}
	return conDecimal((*v*10+1<<19)>>20) + " GB"
}

func Temperatura(v *float64) string {
	if v == nil {
		return nada
	}
	return fmt.Sprintf("%d °C", (int64(math.Round(*v*10))+5)/10)
}

func Velocidad(v *int64) string {
	if v == nil {
		return nada
	}
	if *v <= 1023 {
		return fmt.Sprintf("%d B/s", *v)
	}
	if kb := (*v*10 + 512) / 1024; kb < 10240 {
		return conDecimal(kb) + " KB/s"
	}
	return conDecimal((*v*10+1<<19)>>20) + " MB/s"
}

func Encendido(v *int64) string {
	if v == nil {
		return nada
	}
	d, h, m := *v/86400, *v/3600%24, *v/60%60
	switch {
	case d > 0:
		return fmt.Sprintf("%d d %d h", d, h)
	case h > 0:
		return fmt.Sprintf("%d h %d min", h, m)
	}
	return fmt.Sprintf("%d min", m)
}

func Caben(c formato.Capacidad) string {
	if c.Caben == nil {
		return "Todavía no hay datos para calcular cuántos proyectos caben"
	}
	texto := "No cabe otro proyecto"
	switch {
	case *c.Caben == 1:
		texto = "Cabe 1 proyecto más"
	case *c.Caben > 1:
		texto = fmt.Sprintf("Caben unos %d proyectos más", *c.Caben)
	}
	if c.DiasMedidos == 1 {
		return texto + ", según los picos de 1 día"
	}
	return fmt.Sprintf("%s, según los picos de %d días", texto, c.DiasMedidos)
}

// Avisos de la pantalla principal, en orden y sin el icono.
func Avisos(e *formato.Estado) []string {
	avisos := []string{}
	if e.VoltajeBajo != nil && *e.VoltajeBajo {
		avisos = append(avisos, "Voltaje bajo: revisa la fuente de la Pi")
	}
	if t := e.Temperatura.CPU; t != nil && math.Round(*t*10) > 800 {
		avisos = append(avisos, "La CPU está a "+Temperatura(t))
	}
	if d, t := e.RAM.DisponibleKB, e.RAM.TotalKB; d != nil && t != nil && *d*100 < *t*20 {
		avisos = append(avisos, "Queda menos del 20 % de la RAM")
	}
	if e.InventarioS == nil || *e.InventarioS > 60 {
		avisos = append(avisos, "La lista de proyectos puede estar desactualizada")
	}
	return avisos
}

func HaceCuanto(segundos int64) string {
	s := max(segundos, 0)
	switch {
	case s < 60:
		return fmt.Sprintf("hace %d s", s)
	case s < 3600:
		return fmt.Sprintf("hace %d min", s/60)
	case s < 86400:
		return fmt.Sprintf("hace %d h", s/3600)
	}
	return fmt.Sprintf("hace %d d", s/86400)
}
