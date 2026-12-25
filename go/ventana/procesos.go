package ventana

import (
	"cmp"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"pidashboard/formato"
)

const (
	porNombre = iota
	porProyecto
	porCPU
	porRAM
)

var columnas = [4]string{porNombre: "Nombre", porProyecto: "Proyecto", porCPU: "CPU", porRAM: "RAM"}

type procesos struct {
	lista   widget.List
	titulos [len(columnas)]widget.Clickable
	orden   int
	alReves bool

	vuelta    int // cambia al abrir la pantalla: las respuestas viejas se descartan
	pidiendo  bool
	siguiente time.Time
	datos     *formato.Procesos
	problema  string
}

func (a *App) abrirProcesos() {
	p := &a.procesos
	p.vuelta++
	p.pidiendo, p.siguiente, p.datos, p.problema = false, time.Time{}, nil, ""
}

// pedirProcesos los trae cada 2 segundos, solo mientras se están viendo.
func (a *App) pedirProcesos(gtx layout.Context, v Vista) {
	p := &a.procesos
	if p.pidiendo || v.Estado != EnLinea {
		return
	}
	if gtx.Now.Before(p.siguiente) {
		gtx.Execute(op.InvalidateCmd{At: p.siguiente})
		return
	}
	p.pidiendo = true
	cliente, ctx, vuelta := a.cliente, a.ctx, p.vuelta
	p.siguiente = gtx.Now.Add(cadaCuanto)
	a.lanzar(func() {
		r, err := cliente.Procesos(ctx)
		a.mu.Lock()
		if vuelta == p.vuelta {
			p.pidiendo, p.problema = false, ""
			if err != nil {
				p.problema = err.Error()
			} else {
				p.datos = r
			}
		}
		invalidar := a.invalidar
		a.mu.Unlock()
		invalidar()
	})
}

// renglonProceso es un proceso con el nombre de su proyecto como se ve.
type renglonProceso struct {
	formato.Proceso
	proyecto string // vacío: del sistema
}

// ordenarProcesos deja al final los que no tienen el dato, en cualquier sentido. Los
// empates van por PID.
func ordenarProcesos(v []renglonProceso, orden int, alReves bool) {
	comparar := func(a, b renglonProceso) (r int, sinA, sinB bool) {
		switch orden {
		case porNombre:
			return strings.Compare(strings.ToLower(a.Nombre), strings.ToLower(b.Nombre)), false, false
		case porProyecto:
			return strings.Compare(strings.ToLower(a.proyecto), strings.ToLower(b.proyecto)), a.proyecto == "", b.proyecto == ""
		case porCPU:
			if a.CPUPct == nil || b.CPUPct == nil {
				return 0, a.CPUPct == nil, b.CPUPct == nil
			}
			return cmp.Compare(*b.CPUPct, *a.CPUPct), false, false
		}
		return cmp.Compare(b.RAMKB, a.RAMKB), false, false
	}
	slices.SortFunc(v, func(a, b renglonProceso) int {
		r, sinA, sinB := comparar(a, b)
		if sinA != sinB {
			if sinA {
				return 1
			}
			return -1
		}
		if alReves {
			r = -r
		}
		return cmp.Or(r, cmp.Compare(a.PID, b.PID))
	})
}

func (a *App) dibujarProcesos(gtx layout.Context, v Vista) layout.Dimensions {
	p := &a.procesos
	if v.Datos == nil {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	for i := range p.titulos {
		if p.titulos[i].Clicked(gtx) {
			p.alReves = i == p.orden && !p.alReves
			p.orden = i
			p.lista.Position = layout.Position{}
		}
	}
	a.pedirProcesos(gtx, v)

	arriba := []layout.FlexChild{}
	aviso := func(w layout.Widget) {
		arriba = append(arriba, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: a.margen, Bottom: 10}.Layout(gtx, w)
		}))
	}
	if p.problema != "" {
		aviso(a.texto(13, "⚠ "+oracion(p.problema), a.pal.aviso, renglones(2)))
	} else if p.datos == nil {
		aviso(a.texto(13, "Trayendo los procesos…", a.pal.secundario))
	}
	if p.datos == nil {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, arriba...)
	}
	filas := make([]renglonProceso, len(p.datos.Procesos))
	for i, x := range p.datos.Procesos {
		filas[i] = renglonProceso{Proceso: x}
		if x.Proyecto != nil {
			filas[i].proyecto = *x.Proyecto
			if q := proyectoDe(v.Datos, *x.Proyecto); q != nil {
				filas[i].proyecto = q.Nombre
			}
		}
	}
	ordenarProcesos(filas, p.orden, p.alReves)

	arriba = append(arriba,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: a.margen}.Layout(gtx, a.titulosDeProcesos)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return a.listaDe(gtx, &p.lista, len(filas), func(gtx layout.Context, i int) layout.Dimensions { return a.proceso(gtx, filas[i]) })
		}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, arriba...)
}

const columnaPID = unit.Dp(64)

// Los títulos y los renglones usan las mismas columnas.
func columnasDeProcesos(gtx layout.Context, alto unit.Dp, nombre, proyecto, pid, cpu, ram layout.Widget) layout.Dimensions {
	fija := func(d unit.Dp, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			x := gtx.Dp(d)
			gtx.Constraints = layout.Constraints{Min: image.Pt(x, 0), Max: image.Pt(x, gtx.Constraints.Max.Y)}
			return w(gtx)
		})
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, deAltura(alto),
		layout.Flexed(1, nombre), ancho(12), layout.Flexed(1, proyecto),
		fija(columnaPID, pid), fija(columnaCPU, cpu), fija(columnaRAM, ram), ancho(margenDerecho))
}

func (a *App) titulosDeProcesos(gtx layout.Context) layout.Dimensions {
	p := &a.procesos
	titulo := func(i int, haciaDonde layout.Direction) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			tinta := a.pal.secundario
			if i == p.orden {
				tinta = a.pal.texto
			}
			return haciaDonde.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.pulsable(gtx, &p.titulos[i], "Ordenar por "+columnas[i], 4, func(gtx layout.Context) layout.Dimensions {
					hijos := []layout.FlexChild{layout.Rigid(a.texto(12, columnas[i], tinta))}
					if i == p.orden {
						// La flecha hacia abajo es el orden de entrada de cada columna.
						hacia := 'v'
						if p.alReves {
							hacia = '^'
						}
						hijos = append(hijos, ancho(2), layout.Rigid(flecha(tinta, hacia)))
					}
					return layout.Inset{Top: 5, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, hijos...)
					})
				})
			})
		}
	}
	return columnasDeProcesos(gtx, 30, titulo(porNombre, layout.W), titulo(porProyecto, layout.W),
		a.texto(12, "PID", a.pal.secundario, aLaDerecha), titulo(porCPU, layout.E), titulo(porRAM, layout.E))
}

func (a *App) proceso(gtx layout.Context, x renglonProceso) layout.Dimensions {
	proyecto := x.proyecto
	if proyecto == "" {
		proyecto = "sistema"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.separador),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return columnasDeProcesos(gtx, 30,
				a.texto(13, x.Nombre, a.pal.texto), a.texto(13, proyecto, a.pal.secundario),
				a.texto(13, strconv.Itoa(x.PID), a.pal.secundario, aLaDerecha),
				a.texto(13, Porcentaje(x.CPUPct), a.pal.texto, aLaDerecha), a.texto(13, KB(&x.RAMKB), a.pal.texto, aLaDerecha))
		}))
}
