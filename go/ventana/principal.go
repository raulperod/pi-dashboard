package ventana

import (
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pidashboard/formato"
)

// ordenados pone primero lo que más RAM usa. Los que no tienen el dato van al final de
// los que corren, y después los apagados.
func ordenados(e *formato.Estado) []formato.Proyecto {
	lugar := func(p formato.Proyecto) int {
		switch {
		case p.Estado == formato.Apagado:
			return 2
		case p.RAMKB == nil:
			return 1
		}
		return 0
	}
	p := slices.Clone(e.Proyectos)
	slices.SortStableFunc(p, func(a, b formato.Proyecto) int {
		if x, y := lugar(a), lugar(b); x != y {
			return x - y
		}
		if a.RAMKB != nil && b.RAMKB != nil && *a.RAMKB != *b.RAMKB {
			if *a.RAMKB > *b.RAMKB {
				return -1
			}
			return 1
		}
		return 0
	})
	return p
}

type segmento struct {
	id    string
	orden *int
	ancho float32
}

const (
	separacion  = 2
	anchoMinimo = 3
)

// segmentos reparte el ancho de la barra. Las partes pequeñas miden al menos
// anchoMinimo y el espacio libre absorbe la diferencia, para que la suma sea exacta.
// La RAM de un proyecto que no se pudo medir queda dentro de «sistema».
func segmentos(e *formato.Estado, ancho float32) []segmento {
	total, usada, reserva := e.RAM.TotalKB, e.RAM.UsadaKB, e.Capacidad.ReservaKB
	if total == nil || *total <= 0 || usada == nil || reserva == nil {
		return nil
	}
	var s []segmento
	var kb []int64
	poner := func(id string, orden *int, v int64) {
		s, kb = append(s, segmento{id: id, orden: orden}), append(kb, v)
	}
	sistema := *usada
	for _, p := range ordenados(e) {
		if p.RAMKB != nil && *p.RAMKB > 0 {
			poner(p.ID, p.Orden, *p.RAMKB)
			sistema -= *p.RAMKB
		}
	}
	poner("sistema", nil, max(sistema, 0))
	libre := len(s)
	poner("libre", nil, 0)
	poner("reserva", nil, *reserva)

	util := ancho - separacion*float32(len(s)-1)
	ocupado := float32(0)
	for i := range s {
		if i != libre {
			s[i].ancho = max(anchoMinimo, float32(kb[i])/float32(*total)*util)
			ocupado += s[i].ancho
		}
	}
	s[libre].ancho = util - ocupado
	if s[libre].ancho < anchoMinimo { // no caben: se encogen todas por igual
		s[libre].ancho = min(anchoMinimo, max(util, 0))
		for i := range s {
			if i != libre {
				s[i].ancho *= (max(util, 0) - s[libre].ancho) / ocupado
			}
		}
	}
	return s
}

// fila recuerda los clics de un proyecto aunque cambie de lugar.
type fila struct{ partes, abrir widget.Clickable }

func (a *App) filaDe(id string) *fila {
	f := a.filas[id]
	if f == nil {
		f = &fila{}
		a.filas[id] = f
	}
	return f
}

const idSistema = "" // ningún proyecto tiene un nombre vacío

func (a *App) dibujarPrincipal(gtx layout.Context, v Vista) layout.Dimensions {
	if v.Datos == nil {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if a.irPi.Clicked(gtx) || a.irPiRAM.Clicked(gtx) {
		a.ir(Detalle(formato.Pi))
	}
	e := v.Datos
	partes := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return a.arriba(gtx, v) }}
	agregar := func(p formato.Proyecto, id string) {
		f := a.filaDe(id)
		if f.partes.Clicked(gtx) {
			a.abiertas[id] = !a.abiertas[id]
			if !a.abiertas[id] {
				delete(a.abiertas, id)
			}
		}
		if f.abrir.Clicked(gtx) {
			a.ir(Detalle(id))
		}
		// Un proyecto y sus partes son un solo elemento: así Tab siempre encuentra el siguiente.
		partes = append(partes, func(gtx layout.Context) layout.Dimensions {
			hijos := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.fila(gtx, p, id, f) })}
			if a.abiertas[id] {
				for _, x := range p.Partes {
					hijos = append(hijos, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return a.parte(gtx, x, columnaFlecha+4+anchoColorFila, false)
					}))
				}
				hijos = append(hijos, alto(6))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, hijos...)
		})
	}
	sistema := formato.Proyecto{Nombre: "Sistema y otros", Estado: formato.Activo, CPUPct: e.Sistema.CPUPct, RAMKB: e.Sistema.RAMKB, Partes: e.Sistema.Partes}
	puesto := false
	for _, p := range ordenados(e) {
		if p.Estado == formato.Apagado && !puesto {
			agregar(sistema, idSistema)
			puesto = true
		}
		agregar(p, p.ID)
	}
	if !puesto {
		agregar(sistema, idSistema)
	}
	partes = append(partes, layout.Spacer{Height: 20}.Layout)

	return a.listaDe(gtx, &a.lista, len(partes), func(gtx layout.Context, i int) layout.Dimensions { return partes[i](gtx) })
}

// arriba es todo lo que va antes de las filas.
func (a *App) arriba(gtx layout.Context, v Vista) layout.Dimensions {
	e := v.Datos
	hijos := []layout.FlexChild{alto(aireArriba)}
	for _, s := range v.Avisos {
		hijos = append(hijos, layout.Rigid(a.texto(13, "⚠ "+s, a.pal.aviso, renglones(2))), alto(4))
	}
	if len(v.Avisos) > 0 {
		hijos = append(hijos, alto(8))
	}
	hijos = append(hijos,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.resumen(gtx, e) }), alto(14),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.barra(gtx, e) }), alto(8),
		layout.Rigid(a.texto(13, Caben(e.Capacidad), a.pal.secundario, renglones(2))), alto(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, layout.Spacer{}.Layout),
				a.tituloDe(a.anchoGrafica(), "CPU, 60 s", text.Start), a.tituloDe(columnaCPU, "CPU", text.End), a.tituloDe(columnaRAM, "RAM", text.End), ancho(margenDerecho))
		}), alto(6))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, hijos...)
}

// tituloDe dice qué es una columna de números o de gráficas.
func (a *App) tituloDe(w unit.Dp, s string, orilla text.Alignment) layout.FlexChild {
	return a.columna(w, 12, s, a.pal.secundario, func(l *material.LabelStyle) { l.Alignment = orilla })
}

func (a *App) anchoGrafica() unit.Dp {
	if a.angosta {
		return 90
	}
	return 200
}

func (a *App) resumen(gtx layout.Context, e *formato.Estado) layout.Dimensions {
	return layout.Flex{Alignment: layout.End}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.conAire(gtx, &a.irPiRAM, "Ver el detalle de la RAM", func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(a.texto(13, "RAM libre para proyectos nuevos", a.pal.secundario)),
						layout.Rigid(a.texto(32, KB(e.Capacidad.LibreAhoraKB), a.pal.texto, seminegrita)))
				})
			})
		}),
		ancho(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.conAire(gtx, &a.irPi, "Ver el detalle de la CPU y la temperatura", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
					layout.Rigid(a.texto(14, "CPU "+Porcentaje(e.CPU.Pct), a.pal.texto)), alto(2),
					layout.Rigid(a.texto(14, Temperatura(e.Temperatura.CPU), a.pal.texto)), alto(4))
			})
		}))
}

func (a *App) barra(gtx layout.Context, e *formato.Estado) layout.Dimensions {
	tam := image.Pt(gtx.Constraints.Max.X, gtx.Dp(28))
	escala := gtx.Metric.PxPerDp
	x := float32(0)
	for _, s := range segmentos(e, float32(tam.X)/escala) {
		r := image.Rect(redondo(x*escala), 0, redondo((x+s.ancho)*escala), tam.Y)
		x += s.ancho + separacion
		radio := min(gtx.Dp(3), r.Dx()/2)
		forma := clip.UniformRRect(r, radio)
		switch s.id {
		case "libre":
			paint.FillShape(gtx.Ops, a.pal.linea, clip.Stroke{Path: clip.UniformRRect(r.Inset(1), radio).Path(gtx.Ops), Width: max(1, escala)}.Op())
		case "reserva":
			paint.FillShape(gtx.Ops, a.pal.tenue, forma.Op(gtx.Ops))
		default:
			paint.FillShape(gtx.Ops, a.pal.deProyecto(s.orden), forma.Op(gtx.Ops))
		}
	}
	return layout.Dimensions{Size: tam}
}

// Lo que miden las columnas de números, iguales en las filas y en sus partes.
const (
	columnaCPU     = unit.Dp(72)
	columnaRAM     = unit.Dp(80)
	columnaFlecha  = unit.Dp(26)
	margenDerecho  = unit.Dp(12)
	anchoColorFila = unit.Dp(20) // el cuadro de color y su espacio
)

func (a *App) fila(gtx layout.Context, p formato.Proyecto, id string, f *fila) layout.Dimensions {
	apagado := p.Estado == formato.Apagado
	tinta, marca := a.pal.texto, a.pal.deProyecto(p.Orden)
	cpu, ram := Porcentaje(p.CPUPct), KB(p.RAMKB)
	if apagado {
		tinta, marca, cpu, ram = a.pal.secundario, a.pal.tenue, "", ""
	}
	abierta := a.abiertas[id]

	columnaDeFlecha := func(gtx layout.Context) layout.Dimensions {
		tam := image.Pt(gtx.Dp(columnaFlecha), gtx.Dp(46))
		if len(p.Partes) == 0 {
			return layout.Dimensions{Size: tam}
		}
		nombre, hacia := "Ver las partes de "+p.Nombre, '>'
		if abierta {
			nombre, hacia = "Ocultar las partes de "+p.Nombre, 'v'
		}
		gtx.Constraints = layout.Exact(tam)
		return a.pulsable(gtx, &f.partes, nombre, 6, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, flecha(a.pal.secundario, hacia))
		})
	}
	resto := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			deAltura(46), ancho(4),
			layout.Rigid(punto(marca, 10, 2)), ancho(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				hijos := []layout.FlexChild{layout.Rigid(a.texto(14, p.Nombre, tinta))}
				if s, c := a.estadoResaltado(p.Estado); s != "" {
					hijos = append(hijos, layout.Rigid(a.texto(12, s, c)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, hijos...)
			}),
			ancho(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				tam := image.Pt(gtx.Dp(a.anchoGrafica()), gtx.Dp(24))
				if !apagado {
					de := id
					if id == idSistema {
						de = muestraSistema
					}
					minigrafica(gtx, a.modelo.Recientes(de), tam, a.pal.secundario)
				}
				return layout.Dimensions{Size: tam}
			}),
			a.columna(columnaCPU, 14, cpu, tinta), a.columna(columnaRAM, 14, ram, tinta), ancho(margenDerecho))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.separador),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(columnaDeFlecha),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if id == idSistema { // no guarda historial, así que no tiene detalle
						return resto(gtx)
					}
					return a.pulsable(gtx, &f.abrir, "Ver el detalle de "+p.Nombre, 6, resto)
				}))
		}))
}

// parte es un renglón de una parte. conEstado dice también cuando está activa.
func (a *App) parte(gtx layout.Context, p formato.Parte, sangria unit.Dp, conEstado bool) layout.Dimensions {
	cpu, ram := Porcentaje(p.CPUPct), KB(p.RAMKB)
	if p.Estado == formato.Apagado {
		cpu, ram = "", ""
	}
	estado, tono := a.estadoResaltado(p.Estado)
	if estado == "" && conEstado {
		estado = p.Estado
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		deAltura(28), ancho(sangria),
		layout.Flexed(1, a.texto(13, p.Nombre, a.pal.secundario)), ancho(12),
		layout.Rigid(a.texto(12, estado, tono)),
		a.columna(columnaCPU, 13, cpu, a.pal.secundario), a.columna(columnaRAM, 13, ram, a.pal.secundario), ancho(margenDerecho))
}
