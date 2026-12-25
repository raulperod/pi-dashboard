package ventana

import (
	"fmt"
	"image/color"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type ajustes struct {
	direccion      widget.Editor
	guardar        widget.Clickable
	temas          [3]widget.Clickable
	errorDireccion string
	errorConfig    string
}

var opcionesTema = [3]struct{ tema, nombre string }{{TemaWindows, "Como Windows"}, {TemaClaro, "Claro"}, {TemaOscuro, "Oscuro"}}

func (a *App) prepararAjustes(errConfig error) {
	a.direccion.SingleLine, a.direccion.Submit = true, true
	if errConfig != nil {
		a.errorConfig = oracion(errConfig.Error())
	}
	a.abrirAjustes()
}

func (a *App) abrirAjustes() {
	a.direccion.SetText(a.config.Direccion)
	a.errorDireccion = ""
}

func (a *App) guardarConfig() {
	a.errorConfig = ""
	if err := a.config.Guardar(a.ruta); err != nil {
		a.errorConfig = oracion(err.Error())
	}
}

func (a *App) atenderAjustes(gtx layout.Context) {
	aceptar := a.guardar.Clicked(gtx)
	for {
		e, hay := a.direccion.Update(gtx)
		if !hay {
			break
		}
		if _, enter := e.(widget.SubmitEvent); enter {
			aceptar = true
		}
	}
	if aceptar {
		d, err := Direccion(a.direccion.Text())
		if err != nil {
			a.errorDireccion = oracion(err.Error())
		} else {
			a.config.Direccion = d
			a.guardarConfig()
			a.conectar(d)
			a.ir(Principal)
		}
	}
	for i := range a.temas {
		if a.temas[i].Clicked(gtx) {
			a.config.Tema = opcionesTema[i].tema
			a.guardarConfig()
		}
	}
}

func (a *App) dibujarAjustes(gtx layout.Context, v Vista) layout.Dimensions {
	a.atenderAjustes(gtx)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
	gtx.Constraints.Min.X = gtx.Constraints.Max.X

	aviso := func(s string) layout.FlexChild {
		if s == "" {
			return alto(0)
		}
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, a.texto(13, "⚠ "+s, a.pal.aviso, renglones(3)))
		})
	}
	agente := "Todavía no se conecta con el agente"
	if v.Datos != nil {
		x := v.Datos
		agente = fmt.Sprintf("El agente es la versión %s (%s)", x.Agente.Version, x.Agente.Lenguaje)
		if x.Equipo.Nombre != nil {
			agente += " y corre en " + *x.Equipo.Nombre
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		alto(6),
		layout.Rigid(a.texto(13, "Dirección de la Pi", a.pal.texto, seminegrita)), alto(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, a.campoDireccion), ancho(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.boton(gtx, &a.guardar, "Guardar", false) }))
		}),
		aviso(a.errorDireccion), alto(8),
		layout.Rigid(a.texto(13, "Es la que mostró el instalador en la Pi. Por ejemplo, 100.64.0.1:8140", a.pal.secundario, renglones(2))),
		alto(28),
		layout.Rigid(a.texto(13, "Tema", a.pal.texto, seminegrita)), alto(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			hijos := []layout.FlexChild{}
			for i, x := range opcionesTema {
				hijos = append(hijos, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.boton(gtx, &a.temas[i], x.nombre, a.config.Tema == x.tema)
				}), ancho(8))
			}
			return layout.Flex{}.Layout(gtx, hijos...)
		}),
		aviso(a.errorConfig), alto(28),
		layout.Rigid(a.texto(13, agente, a.pal.secundario, renglones(2))))
}

func (a *App) campoDireccion(gtx layout.Context) layout.Dimensions {
	borde, grueso := a.pal.linea, unit.Dp(1)
	if gtx.Focused(&a.direccion) {
		borde = a.pal.acento
	}
	return widget.Border{Color: borde, CornerRadius: 6, Width: grueso}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 5, Bottom: 6, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			e := material.Editor(a.tema, &a.direccion, "100.64.0.1:8140")
			e.TextSize, e.Color, e.HintColor = 13, a.pal.texto, color.NRGBA(a.pal.sistema)
			e.SelectionColor = conAlfa(a.pal.acento, 0x60)
			return e.Layout(gtx)
		})
	})
}
