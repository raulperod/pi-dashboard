package ventana

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// lectura es un punto de una gráfica. Sin maximo, valor es una sola medida y no un
// promedio.
type lectura struct {
	hora          int64
	valor, maximo *float64
}

// grafica es una de las del detalle.
type grafica struct {
	titulo       string
	ahora        string // vacío si no se sabe
	lecturas     []lectura
	desde, hasta int64
	corte        int64 // un hueco de más segundos corta la línea
	piso, tope   float64
	escribir     func(float64) string
	escala       func(float64) string // para las orillas
	color        color.NRGBA
	inicio       string // qué dice abajo a la izquierda
	soloMaximo   bool   // la temperatura solo guarda el máximo
}

// tramos separa las lecturas donde falta un dato o hay un hueco.
func tramos(v []lectura, corte int64) [][]lectura {
	var r [][]lectura
	junto := false
	for i, x := range v {
		if x.valor == nil {
			junto = false
			continue
		}
		if !junto || x.hora-v[i-1].hora > corte {
			r = append(r, nil)
		}
		r[len(r)-1] = append(r[len(r)-1], x)
		junto = true
	}
	return r
}

// topeCPU es el primer valor cómodo que alcanza.
func topeCPU(maximo float64) float64 {
	for _, t := range []float64{1, 2, 5, 10, 25, 50} {
		if maximo <= t {
			return t
		}
	}
	return 100
}

// topeRAM es lo mismo en kB: 1, 2, 5, 10… MB y luego GB.
func topeRAM(maximo float64) float64 {
	for _, unidad := range []float64{1 << 10, 1 << 20} {
		for _, t := range []float64{1, 2, 5, 10, 20, 50, 100, 200, 500} {
			if maximo <= t*unidad {
				return t * unidad
			}
		}
	}
	return maximo
}

// escalaTemperatura va de 30 a 90 °C y crece de 10 en 10 si hace falta.
func escalaTemperatura(minimo, maximo float64) (piso, tope float64) {
	return math.Min(30, math.Floor(minimo/10)*10), math.Max(90, math.Ceil(maximo/10)*10)
}

// extremos de lo que se va a dibujar, y si hay algo.
func extremos(v []lectura) (minimo, maximo float64, hay bool) {
	for _, x := range v {
		if x.valor == nil {
			continue
		}
		alto := *x.valor
		if x.maximo != nil {
			alto = math.Max(alto, *x.maximo)
		}
		if !hay {
			minimo, maximo, hay = *x.valor, alto, true
		}
		minimo, maximo = math.Min(minimo, *x.valor), math.Max(maximo, alto)
	}
	return minimo, maximo, hay
}

// leer da el texto de la lectura de una hora.
func (g *grafica) leer(hora int64) (string, bool) {
	for _, x := range g.lecturas {
		if x.hora != hora || x.valor == nil {
			continue
		}
		switch {
		case g.soloMaximo:
			return "máximo " + g.escribir(*x.valor), true
		case x.maximo != nil:
			return "promedio " + g.escribir(*x.valor) + " · máximo " + g.escribir(*x.maximo), true
		}
		return g.escribir(*x.valor), true
	}
	return "", false
}

const (
	altoGrafica = unit.Dp(110)
	anchoEscala = unit.Dp(58)
)

// dibujarGrafica pone el título, la gráfica y sus orillas. sobre es la hora que señala el
// mouse, si señala alguna, y textoHora la escribe.
func (a *App) dibujarGrafica(gtx layout.Context, g *grafica, marca event.Tag, sobre *int64, textoHora func(int64) string) layout.Dimensions {
	_, maximo, hay := extremos(g.lecturas)
	derecha := g.ahora
	if hay {
		if derecha != "" {
			derecha += "|"
		}
		derecha += "máx. " + g.escribir(maximo)
	}
	if sobre != nil {
		if s, hay := g.leer(*sobre); hay {
			derecha = textoHora(*sobre) + " · " + s
		}
	}
	titulo := []layout.FlexChild{layout.Rigid(a.texto(13, g.titulo, a.pal.texto, seminegrita)), ancho(12), layout.Flexed(1, layout.Spacer{}.Layout)}
	for i, s := range partir(derecha) {
		if i > 0 {
			titulo = append(titulo, ancho(16))
		}
		titulo = append(titulo, layout.Rigid(a.texto(13, s, a.pal.secundario)))
	}
	orilla := func(s string) layout.Widget { return a.texto(11, s, a.pal.secundario) }
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Flex{}.Layout(gtx, titulo...) }), alto(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					tam := image.Pt(gtx.Constraints.Max.X, gtx.Dp(altoGrafica))
					a.trazar(gtx, g, tam, sobre)
					area := clip.Rect{Max: tam}.Push(gtx.Ops)
					event.Op(gtx.Ops, marca)
					area.Pop()
					a.detalle.anchoTrazo = tam.X
					return layout.Dimensions{Size: tam}
				}),
				ancho(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(anchoEscala), gtx.Dp(altoGrafica)))
					return layout.Flex{Axis: layout.Vertical, Spacing: layout.SpaceBetween}.Layout(gtx,
						layout.Rigid(orilla(g.escala(g.tope))), layout.Rigid(orilla(g.escala(g.piso))))
				}))
		}), alto(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X -= gtx.Dp(anchoEscala + 8)
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx, layout.Rigid(orilla(g.inicio)), layout.Rigid(orilla("ahora")))
		}))
}

func partir(s string) []string {
	if s == "" {
		return nil
	}
	for i := range s {
		if s[i] == '|' {
			return []string{s[:i], s[i+1:]}
		}
	}
	return []string{s}
}

func (a *App) trazar(gtx layout.Context, g *grafica, tam image.Point, sobre *int64) {
	unDp := max(gtx.Dp(1), 1)
	for _, y := range []int{0, (tam.Y - unDp) / 2, tam.Y - unDp} {
		paint.FillShape(gtx.Ops, a.pal.linea, clip.Rect(image.Rect(0, y, tam.X, y+unDp)).Op())
	}
	if g.hasta <= g.desde || g.tope <= g.piso {
		return
	}
	grueso := 1.75 * gtx.Metric.PxPerDp
	x := func(hora int64) float32 {
		return float32(tam.X) * float32(float64(hora-g.desde)/float64(g.hasta-g.desde))
	}
	y := func(v float64) float32 {
		f := math.Min(math.Max((v-g.piso)/(g.tope-g.piso), 0), 1)
		return grueso/2 + (float32(tam.Y)-grueso)*float32(1-f)
	}
	defer clip.Rect{Max: tam}.Push(gtx.Ops).Pop()
	for _, t := range tramos(g.lecturas, g.corte) {
		if len(t) == 1 { // una lectura sola no hace línea
			centro := image.Pt(redondo(x(t[0].hora)), redondo(y(*t[0].valor)))
			r := max(redondo(grueso), 1)
			paint.FillShape(gtx.Ops, g.color, clip.Ellipse{Min: centro.Sub(image.Pt(r, r)), Max: centro.Add(image.Pt(r, r))}.Op(gtx.Ops))
			continue
		}
		if t[0].maximo != nil { // sombra entre el promedio y el máximo
			var sombra clip.Path
			sombra.Begin(gtx.Ops)
			sombra.MoveTo(f32.Pt(x(t[0].hora), y(*t[0].valor)))
			for _, p := range t {
				arriba := *p.valor
				if p.maximo != nil {
					arriba = *p.maximo
				}
				sombra.LineTo(f32.Pt(x(p.hora), y(arriba)))
			}
			for i := len(t) - 1; i >= 0; i-- {
				sombra.LineTo(f32.Pt(x(t[i].hora), y(*t[i].valor)))
			}
			sombra.Close()
			paint.FillShape(gtx.Ops, conAlfa(g.color, 0x55), clip.Outline{Path: sombra.End()}.Op())
		}
		var linea clip.Path
		linea.Begin(gtx.Ops)
		for i, p := range t {
			q := f32.Pt(x(p.hora), y(*p.valor))
			if i == 0 {
				linea.MoveTo(q)
			} else {
				linea.LineTo(q)
			}
		}
		paint.FillShape(gtx.Ops, g.color, clip.Stroke{Path: linea.End(), Width: grueso}.Op())
	}
	if sobre == nil {
		return
	}
	for _, p := range g.lecturas {
		if p.hora != *sobre || p.valor == nil {
			continue
		}
		cx, cy := redondo(x(p.hora)), redondo(y(*p.valor))
		paint.FillShape(gtx.Ops, a.pal.secundario, clip.Rect(image.Rect(cx, 0, cx+unDp, tam.Y)).Op())
		for _, c := range []struct {
			radio int
			color color.NRGBA
		}{{gtx.Dp(6), a.pal.fondo}, {gtx.Dp(4), g.color}} {
			r := image.Pt(c.radio, c.radio)
			o := op.Offset(image.Pt(cx, cy)).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, c.color, clip.Ellipse{Min: r.Mul(-1), Max: r}.Op(gtx.Ops))
			o.Pop()
		}
	}
}
