package ventana

import (
	"image"
	"image/color"
	"math"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"pidashboard/formato"
)

type paleta struct {
	fondo, texto, secundario, tenue, linea, sistema, bien, aviso, acento color.NRGBA
	proyectos                                                            [8]color.NRGBA
	atenuado                                                             float32 // qué tanto se ven los datos cuando no hay conexión
}

func hex(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

var (
	claro = paleta{hex(0xffffff), hex(0x1a1a1a), hex(0x666666), hex(0xefefef), hex(0xe7e7e7), hex(0xb3b3b3), hex(0x008a17), hex(0x8a5300), hex(0x257de0),
		[8]color.NRGBA{hex(0x257de0), hex(0xf47230), hex(0x00b894), hex(0xf2a600), hex(0xee7fac), hex(0x008a17), hex(0x6a4ce2), hex(0xec4647)}, 0.82}
	oscuro = paleta{hex(0x191919), hex(0xefefef), hex(0x9c9c9c), hex(0x2b2b2b), hex(0x303030), hex(0x5e5e5e), hex(0x0aac23), hex(0xfbb315), hex(0x338ced),
		[8]color.NRGBA{hex(0x338ced), hex(0xe76624), hex(0x00a888), hex(0xd28e05), hex(0xe24d8b), hex(0x0aac23), hex(0x9887ef), hex(0xeb6263)}, 0.5}
)

// deProyecto da a cada proyecto su color fijo. Del noveno en adelante, gris.
func (p paleta) deProyecto(orden *int) color.NRGBA {
	if orden != nil && *orden >= 1 && *orden <= len(p.proyectos) {
		return p.proyectos[*orden-1]
	}
	return p.sistema
}

func conAlfa(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// oracion pone la primera letra en mayúscula.
func oracion(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// texto dibuja un renglón, o varios si renglones lo permite, dentro de su propia área.
// Así las pruebas saben dónde quedó cada uno.
func (a *App) texto(tam unit.Sp, s string, c color.NRGBA, cambios ...func(*material.LabelStyle)) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Label(a.tema, tam, s)
		l.Color, l.MaxLines = c, 1
		for _, cambiar := range cambios {
			cambiar(&l)
		}
		m := op.Record(gtx.Ops)
		d := l.Layout(gtx)
		dibujo := m.Stop()
		if s == "" {
			return d
		}
		defer clip.Rect{Max: d.Size}.Push(gtx.Ops).Pop()
		semantic.DescriptionOp(s).Add(gtx.Ops)
		dibujo.Add(gtx.Ops)
		return d
	}
}

func seminegrita(l *material.LabelStyle) { l.Font.Weight = font.SemiBold }
func aLaDerecha(l *material.LabelStyle)  { l.Alignment = text.End }
func renglones(n int) func(*material.LabelStyle) {
	return func(l *material.LabelStyle) { l.MaxLines = n }
}

// deAltura hace que un renglón mida al menos d, sin estirar lo demás.
func deAltura(d unit.Dp) layout.FlexChild { return layout.Rigid(layout.Spacer{Height: d}.Layout) }

func alto(d unit.Dp) layout.FlexChild  { return layout.Rigid(layout.Spacer{Height: d}.Layout) }
func ancho(d unit.Dp) layout.FlexChild { return layout.Rigid(layout.Spacer{Width: d}.Layout) }

// columna es un texto alineado a la derecha en un ancho fijo.
func (a *App) columna(w unit.Dp, tam unit.Sp, s string, c color.NRGBA, cambios ...func(*material.LabelStyle)) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Dp(w), 0), Max: image.Pt(gtx.Dp(w), gtx.Constraints.Max.Y)}
		return a.texto(tam, s, c, append([]func(*material.LabelStyle){aLaDerecha}, cambios...)...)(gtx)
	})
}

// pulsable convierte w en algo que se puede oprimir. Se marca al pasar el mouse y, si se
// llega con el teclado, lleva un anillo.
func (a *App) pulsable(gtx layout.Context, c *widget.Clickable, nombre string, radio unit.Dp, w layout.Widget) layout.Dimensions {
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		if nombre != "" {
			semantic.DescriptionOp(nombre).Add(gtx.Ops)
		}
		m := op.Record(gtx.Ops)
		d := w(gtx)
		dibujo := m.Stop()
		forma := clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(radio))
		if c.Hovered() {
			paint.FillShape(gtx.Ops, a.pal.tenue, forma.Op(gtx.Ops))
		}
		dibujo.Add(gtx.Ops)
		if a.conTeclado(gtx, c) {
			grueso := max(gtx.Dp(2), 1)
			dentro := clip.UniformRRect(image.Rectangle{Max: d.Size}.Inset(grueso/2), gtx.Dp(radio))
			paint.FillShape(gtx.Ops, a.pal.acento, clip.Stroke{Path: dentro.Path(gtx.Ops), Width: float32(grueso)}.Op())
		}
		return d
	})
}

const (
	aireLados  = unit.Dp(8)
	aireArriba = unit.Dp(4)
)

// conAire es un pulsable cuyo recuadro sobresale alrededor de w, que no se mueve de su lugar.
func (a *App) conAire(gtx layout.Context, c *widget.Clickable, nombre string, w layout.Widget) layout.Dimensions {
	aire := image.Pt(gtx.Dp(aireLados), gtx.Dp(aireArriba))
	defer op.Offset(image.Pt(-aire.X, -aire.Y)).Push(gtx.Ops).Pop()
	gtx.Constraints.Max = gtx.Constraints.Max.Add(aire.Mul(2))
	d := a.pulsable(gtx, c, nombre, 6, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: aireArriba, Bottom: aireArriba, Left: aireLados, Right: aireLados}.Layout(gtx, w)
	})
	d.Size = d.Size.Sub(aire.Mul(2))
	return d
}

// conTeclado dice si c tiene el foco y no fue por un clic.
func (a *App) conTeclado(gtx layout.Context, c *widget.Clickable) bool {
	if !gtx.Focused(c) {
		if a.foco == c {
			a.foco = nil
		}
		return false
	}
	if a.foco != c {
		h := c.History()
		a.foco, a.focoDelMouse = c, len(h) > 0 && gtx.Now.Sub(h[len(h)-1].Start) < time.Second
	}
	return !a.focoDelMouse
}

func (a *App) boton(gtx layout.Context, c *widget.Clickable, s string, elegido bool) layout.Dimensions {
	return a.pulsable(gtx, c, "", 6, func(gtx layout.Context) layout.Dimensions {
		borde, tinta := a.pal.linea, a.pal.texto
		if elegido {
			semantic.SelectedOp(true).Add(gtx.Ops)
			borde = a.pal.acento
		}
		return widget.Border{Color: borde, CornerRadius: 6, Width: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 5, Bottom: 6, Left: 12, Right: 12}.Layout(gtx, a.texto(13, s, tinta))
		})
	})
}

func (a *App) separador(gtx layout.Context) layout.Dimensions {
	tam := image.Pt(gtx.Constraints.Max.X, max(1, gtx.Dp(1)))
	paint.FillShape(gtx.Ops, a.pal.linea, clip.Rect{Max: tam}.Op())
	return layout.Dimensions{Size: tam}
}

// listaDe dibuja una lista que se puede desplazar. La barra va en el margen derecho de la
// ventana, sin tapar nada.
func (a *App) listaDe(gtx layout.Context, l *widget.List, n int, elemento layout.ListElement) layout.Dimensions {
	estilo := material.List(a.tema, l)
	estilo.AnchorStrategy = material.Overlay
	estilo.Indicator.MinorWidth, estilo.Track.MinorPadding = 5, 3
	estilo.Indicator.Color, estilo.Indicator.HoverColor = conAlfa(a.pal.secundario, 0x60), conAlfa(a.pal.secundario, 0xb0)
	// La lista recorta por los lados: abarca también el margen izquierdo para que quepan los
	// recuadros que sobresalen.
	margen := gtx.Dp(a.margen)
	defer op.Offset(image.Pt(-margen, 0)).Push(gtx.Ops).Pop()
	gtx.Constraints.Min.X += margen
	gtx.Constraints.Max.X += margen
	d := estilo.Layout(gtx, n, func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: a.margen, Right: a.margen}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return elemento(gtx, i) })
	})
	d.Size.X -= margen
	return d
}

func punto(c color.NRGBA, lado, radio unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		t := gtx.Dp(lado)
		paint.FillShape(gtx.Ops, c, clip.UniformRRect(image.Rect(0, 0, t, t), gtx.Dp(radio)).Op(gtx.Ops))
		return layout.Dimensions{Size: image.Pt(t, t)}
	}
}

// flecha apunta a la derecha «>», a la izquierda «<», hacia abajo «v» o hacia arriba «^».
func flecha(c color.NRGBA, hacia rune) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		t := gtx.Dp(12)
		lado := float32(t)
		v := [3]f32.Point{f32.Pt(.36, .2), f32.Pt(.68, .5), f32.Pt(.36, .8)}
		for i, p := range v {
			switch hacia {
			case '<':
				v[i].X = 1 - p.X
			case 'v':
				v[i] = f32.Pt(p.Y, p.X)
			case '^':
				v[i] = f32.Pt(p.Y, 1-p.X)
			}
		}
		var ruta clip.Path
		ruta.Begin(gtx.Ops)
		ruta.MoveTo(v[0].Mul(lado))
		ruta.LineTo(v[1].Mul(lado))
		ruta.LineTo(v[2].Mul(lado))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: ruta.End(), Width: 1.5 * gtx.Metric.PxPerDp}.Op())
		return layout.Dimensions{Size: image.Pt(t, t)}
	}
}

// lecturaPerdida es cuántos segundos sin datos cortan la línea del último minuto.
const lecturaPerdida = 5

// minigrafica dibuja la CPU del último minuto. La escala llega por lo menos a 1 %, para
// que un proyecto quieto se vea quieto.
func minigrafica(gtx layout.Context, v []Muestra, tam image.Point, c color.NRGBA) {
	if len(v) == 0 {
		return
	}
	tope := 1.0
	for _, x := range v {
		if x.CPU != nil {
			tope = math.Max(tope, *x.CPU*1.15)
		}
	}
	grueso := 1.5 * gtx.Metric.PxPerDp
	fin := v[len(v)-1].Hora
	defer clip.Rect{Max: tam}.Push(gtx.Ops).Pop()
	var ruta clip.Path
	ruta.Begin(gtx.Ops)
	anterior := int64(math.MinInt64 / 2)
	for _, x := range v {
		if x.CPU == nil {
			continue
		}
		p := f32.Pt(float32(tam.X)*(1-float32(fin-x.Hora)/segundosEnVivo),
			grueso/2+(float32(tam.Y)-grueso)*(1-float32(*x.CPU/tope)))
		if x.Hora-anterior > lecturaPerdida {
			ruta.MoveTo(p)
		} else {
			ruta.LineTo(p)
		}
		anterior = x.Hora
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: ruta.End(), Width: grueso}.Op())
}

func redondo(x float32) int { return int(math.Round(float64(x))) }

// estadoResaltado es el texto de un estado que no es «activo», con su color.
func (a *App) estadoResaltado(estado string) (string, color.NRGBA) {
	switch estado {
	case formato.Incompleto:
		return "⚠ incompleto", a.pal.aviso
	case formato.Falla:
		return "⚠ con falla", a.pal.aviso
	case formato.Apagado:
		return "apagado", a.pal.secundario
	}
	return "", a.pal.secundario
}
