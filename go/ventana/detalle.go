package ventana

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"pidashboard/formato"
)

// Los rangos de las gráficas. El primero lo junta la ventana; los demás los guarda el
// agente.
var rangos = [5]struct {
	nombre, inicio string
	segundos       int64
}{
	{"60 s", "hace 60 s", 0},
	{"1 h", "hace 1 h", 3600},
	{"24 h", "hace 24 h", 86400},
	{"7 días", "hace 7 días", 7 * 86400},
	{"30 días", "hace 30 días", 30 * 86400},
}

const (
	cadaHistorial  = time.Minute
	trasUnaFalla   = 5 * time.Second
	pasosDeUnHueco = 3
	muyAtrasado    = 2 * 60 // segundos
)

type claveHistorial struct {
	id    string
	rango int
}

type detalle struct {
	rango   int
	botones [len(rangos)]widget.Clickable
	lista   widget.List

	clave       claveHistorial
	vuelta      int // cambia con cada pantalla o rango: las respuestas viejas se descartan
	pidiendo    bool
	siguiente   time.Time
	pedidoHasta int64
	datos       *formato.Historial
	problema    string

	marcas     [3]int // una por gráfica, para saber dónde está el mouse
	anchoTrazo int
	sobre      *int64 // la hora que señala el mouse
}

// abrirDetalle olvida lo que se veía antes.
func (a *App) abrirDetalle() {
	d := &a.detalle
	d.vuelta++
	d.clave = claveHistorial{a.pantalla.id, d.rango}
	d.pidiendo, d.siguiente, d.datos, d.problema, d.sobre = false, time.Time{}, nil, "", nil
}

// pedirHistorial lo trae cuando hace falta: al abrir, al cambiar de rango y cada minuto.
func (a *App) pedirHistorial(gtx layout.Context, v Vista) {
	d := &a.detalle
	largo := rangos[d.rango].segundos
	if largo == 0 || d.pidiendo || v.Estado != EnLinea {
		return
	}
	// Al despertar la PC, la última lectura avanza de golpe y lo que se ve quedó atrás.
	atrasado := d.datos != nil && d.problema == "" && v.Datos.Hora-d.pedidoHasta > muyAtrasado
	if gtx.Now.Before(d.siguiente) && !atrasado {
		gtx.Execute(op.InvalidateCmd{At: d.siguiente})
		return
	}
	d.pidiendo, d.pedidoHasta = true, v.Datos.Hora
	cliente, ctx, vuelta, id, hasta, inicio := a.cliente, a.ctx, d.vuelta, d.clave.id, v.Datos.Hora, gtx.Now
	a.lanzar(func() {
		h, err := cliente.Historial(ctx, id, hasta-largo, hasta)
		a.mu.Lock()
		if vuelta == d.vuelta {
			d.pidiendo = false
			if err != nil {
				d.problema, d.siguiente = err.Error(), inicio.Add(trasUnaFalla)
			} else {
				d.datos, d.problema, d.siguiente = h, "", inicio.Add(cadaHistorial)
			}
		}
		invalidar := a.invalidar
		a.mu.Unlock()
		invalidar()
	})
}

func (a *App) dibujarDetalle(gtx layout.Context, v Vista) layout.Dimensions {
	if v.Datos == nil {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	d := &a.detalle
	for i := range d.botones {
		if d.botones[i].Clicked(gtx) && i != d.rango {
			d.rango = i
			a.abrirDetalle()
		}
	}
	a.pedirHistorial(gtx, v)

	proyecto := proyectoDe(v.Datos, a.pantalla.id)
	esPi := a.pantalla.id == formato.Pi
	graficas := a.graficasDe(v.Datos, proyecto)
	a.seguirMouse(gtx, graficas)

	partes := []layout.Widget{a.dibujarRangos}
	if !esPi && proyecto == nil {
		partes = append(partes, a.renglon("Este proyecto ya no está en la Pi", a.pal.aviso))
	} else if proyecto != nil {
		if s, c := a.estadoResaltado(proyecto.Estado); s != "" {
			partes = append(partes, a.renglon(s, c))
		}
	}
	mensaje, tono := a.mensajeDelHistorial()
	partes = append(partes, a.renglon(mensaje, tono), layout.Spacer{Height: 14}.Layout)
	for i := range graficas {
		partes = append(partes, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.dibujarGrafica(gtx, &graficas[i], &d.marcas[i], d.sobre, a.textoHora)
			})
		})
	}
	if esPi {
		partes = append(partes, a.pares(a.datosDeLaPi(v.Datos)))
	} else if proyecto != nil {
		partes = append(partes, a.datosDelProyecto(v.Datos, proyecto)...)
	}
	partes = append(partes, layout.Spacer{Height: 20}.Layout)
	return a.listaDe(gtx, &d.lista, len(partes), func(gtx layout.Context, i int) layout.Dimensions { return partes[i](gtx) })
}

func (a *App) dibujarRangos(gtx layout.Context) layout.Dimensions {
	hijos := []layout.FlexChild{}
	for i, r := range rangos {
		hijos = append(hijos, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return a.boton(gtx, &a.detalle.botones[i], r.nombre, i == a.detalle.rango)
		}), ancho(8))
	}
	return layout.Flex{}.Layout(gtx, hijos...)
}

func (a *App) renglon(s string, c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 10}.Layout(gtx, a.texto(13, s, c, renglones(2)))
	}
}

func (a *App) mensajeDelHistorial() (string, color.NRGBA) {
	d := &a.detalle
	switch {
	case d.rango == 0:
		return "Una lectura cada 2 segundos", a.pal.secundario
	case d.problema != "":
		return "⚠ " + oracion(d.problema), a.pal.aviso
	case d.datos == nil:
		return "Trayendo el historial…", a.pal.secundario
	case len(d.datos.Puntos) == 0:
		return "Aún no hay datos de este periodo", a.pal.secundario
	}
	return "La línea es el promedio y la sombra llega hasta el máximo", a.pal.secundario
}

func (a *App) textoHora(hora int64) string {
	t := time.Unix(hora, 0)
	switch s := rangos[a.detalle.rango].segundos; {
	case s == 0:
		return t.Format("15:04:05")
	case s <= 86400:
		return t.Format("15:04")
	}
	meses := [...]string{"ene", "feb", "mar", "abr", "may", "jun", "jul", "ago", "sep", "oct", "nov", "dic"}
	return fmt.Sprintf("%d %s %s", t.Day(), meses[t.Month()-1], t.Format("15:04"))
}

// seguirMouse busca la lectura más cercana a donde está el mouse.
func (a *App) seguirMouse(gtx layout.Context, graficas []grafica) {
	d := &a.detalle
	for i := range d.marcas {
		for {
			e, hay := gtx.Event(pointer.Filter{Target: &d.marcas[i], Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Cancel})
			if !hay {
				break
			}
			p, es := e.(pointer.Event)
			if !es {
				continue
			}
			d.sobre = nil
			if p.Kind == pointer.Leave || p.Kind == pointer.Cancel || i >= len(graficas) || d.anchoTrazo == 0 {
				continue
			}
			g := &graficas[i]
			hora := g.desde + int64(float64(p.Position.X)/float64(d.anchoTrazo)*float64(g.hasta-g.desde))
			cerca := int64(-1)
			for _, x := range g.lecturas {
				if x.valor != nil && (d.sobre == nil || distancia(x.hora, hora) < cerca) {
					cerca, d.sobre = distancia(x.hora, hora), &x.hora
				}
			}
		}
	}
}

func distancia(a, b int64) int64 { return max(a-b, b-a) }

func enKB(v *int64) *float64 {
	if v == nil {
		return nil
	}
	f := float64(*v)
	return &f
}

// graficasDe arma CPU y RAM, y también la temperatura si es la Pi.
func (a *App) graficasDe(e *formato.Estado, p *formato.Proyecto) []grafica {
	d := &a.detalle
	esPi := a.pantalla.id == formato.Pi
	r := rangos[d.rango]
	var cpu, ram, temp []lectura
	base := grafica{desde: e.Hora - segundosEnVivo, hasta: e.Hora, corte: lecturaPerdida, inicio: r.inicio, color: a.pal.acento}
	if r.segundos == 0 {
		for _, x := range a.modelo.Recientes(a.pantalla.id) {
			cpu = append(cpu, lectura{x.Hora, x.CPU, nil})
			ram = append(ram, lectura{x.Hora, enKB(x.RAM), nil})
			temp = append(temp, lectura{x.Hora, x.Temperatura, nil})
		}
	} else if h := d.datos; h != nil {
		base.desde, base.hasta, base.corte = h.Desde, h.Hasta, h.PasoMin*60*pasosDeUnHueco
		for _, x := range h.Puntos {
			cpu = append(cpu, lectura{x.Hora, x.CPUPct, x.CPUMax})
			ram = append(ram, lectura{x.Hora, enKB(x.RAMKB), enKB(x.RAMMaxKB)})
			temp = append(temp, lectura{x.Hora, x.TemperaturaMaxima, nil})
		}
	}

	comoKB := func(v float64) string { n := int64(v); return KB(&n) }
	c, m, t := base, base, base
	c.titulo, c.lecturas, c.escribir = "CPU", cpu, func(v float64) string { return Porcentaje(&v) }
	c.escala = func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + " %" }
	_, maximo, _ := extremos(cpu)
	c.tope = topeCPU(maximo)
	m.titulo, m.lecturas, m.escribir, m.escala = "RAM", ram, comoKB, comoKB
	_, maximo, _ = extremos(ram)
	m.tope = topeRAM(maximo)
	switch {
	case esPi:
		c.ahora, m.ahora = "ahora "+Porcentaje(e.CPU.Pct), "ahora "+KB(e.RAM.UsadaKB)
		if e.RAM.TotalKB != nil {
			m.tope = max(m.tope, 1)
			if total := float64(*e.RAM.TotalKB); total >= maximo {
				m.tope = total
			}
		}
	case p != nil:
		c.color, m.color = a.pal.deProyecto(p.Orden), a.pal.deProyecto(p.Orden)
		c.ahora, m.ahora = "ahora "+Porcentaje(p.CPUPct), "ahora "+KB(p.RAMKB)
	}
	if !esPi {
		return []grafica{c, m}
	}
	t.titulo, t.lecturas, t.escribir = "Temperatura", temp, func(v float64) string { return Temperatura(&v) }
	t.escala, t.ahora, t.soloMaximo = t.escribir, "ahora "+Temperatura(e.Temperatura.CPU), r.segundos != 0
	t.piso, t.tope = 30, 90
	if minimo, maximo, hay := extremos(temp); hay {
		t.piso, t.tope = escalaTemperatura(minimo, maximo)
	}
	return []grafica{c, m, t}
}

type par struct {
	nombre, valor string
	aviso         bool
}

// pares dibuja nombres y valores en dos columnas, o en una si la ventana es angosta.
func (a *App) pares(v []par) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		columnas := 2
		if a.angosta {
			columnas = 1
		}
		celda := func(p par) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				tinta := a.pal.texto
				if p.aviso {
					tinta = a.pal.aviso
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, deAltura(28),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						w := gtx.Dp(unit.Dp(120))
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
						return a.texto(13, p.nombre, a.pal.secundario)(gtx)
					}), ancho(8),
					layout.Flexed(1, a.texto(13, p.valor, tinta)))
			}
		}
		filas := []layout.FlexChild{}
		alturas := (len(v) + columnas - 1) / columnas
		for f := range alturas {
			filas = append(filas, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				hijos := []layout.FlexChild{}
				for c := range columnas {
					if c > 0 {
						hijos = append(hijos, ancho(20))
					}
					w := layout.Widget(layout.Spacer{}.Layout)
					if i := c*alturas + f; i < len(v) {
						w = celda(v[i])
					}
					hijos = append(hijos, layout.Flexed(1, w))
				}
				return layout.Flex{}.Layout(gtx, hijos...)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, filas...)
	}
}

func juntos[T any](v []T, escribir func(T) string) string {
	if len(v) == 0 {
		return nada
	}
	var s []string
	for _, x := range v {
		s = append(s, escribir(x))
	}
	return strings.Join(s, " · ")
}

func conUnidad(v *int64, unidad string) string {
	if v == nil {
		return nada
	}
	return fmt.Sprintf("%d %s", *v, unidad)
}

func (a *App) datosDeLaPi(e *formato.Estado) []par {
	voltaje := par{nombre: "Voltaje", valor: nada}
	if e.VoltajeBajo != nil {
		voltaje.valor = "normal"
		if *e.VoltajeBajo {
			voltaje.valor, voltaje.aviso = "⚠ bajo", true
		}
	}
	v := []par{
		{nombre: "Núcleos", valor: juntos(e.CPU.NucleosPct, Porcentaje)},
		{nombre: "Frecuencia", valor: conUnidad(e.CPU.MHz, "MHz")},
		{nombre: "Carga", valor: juntos(e.CPU.Carga, func(x float64) string { return strconv.FormatFloat(x, 'f', 2, 64) })},
		{nombre: "Encendida", valor: Encendido(e.Equipo.EncendidoS)},
		{nombre: "RAM total", valor: KB(e.RAM.TotalKB)},
		{nombre: "Swap usada", valor: KB(e.RAM.SwapUsadaKB)},
		{nombre: "Disco NVMe", valor: Temperatura(e.Temperatura.NVMe)},
		{nombre: "Ventilador", valor: conUnidad(e.VentiladorRPM, "rpm")},
		voltaje,
	}
	for _, d := range e.Discos {
		valor := nada
		if d.UsadoKB != nil && d.TotalKB != nil {
			valor = KB(d.UsadoKB) + " de " + KB(d.TotalKB)
		}
		v = append(v, par{nombre: "Disco " + d.Montaje, valor: valor})
	}
	return append(v,
		par{nombre: "Disco lee", valor: Velocidad(e.DiscoBPS.Lee)}, par{nombre: "Disco escribe", valor: Velocidad(e.DiscoBPS.Escribe)},
		par{nombre: "Red recibe", valor: Velocidad(e.RedBPS.Recibe)}, par{nombre: "Red envía", valor: Velocidad(e.RedBPS.Envia)})
}

func (a *App) datosDelProyecto(e *formato.Estado, p *formato.Proyecto) []layout.Widget {
	limite := "sin límite"
	if p.LimiteKB != nil {
		limite = KB(p.LimiteKB)
	}
	r := []layout.Widget{a.pares([]par{{nombre: "Caché", valor: KB(p.CacheKB)}, {nombre: "Límite", valor: limite}})}
	if libre := e.Capacidad.LibreAhoraKB; p.LimiteKB != nil && libre != nil && *p.LimiteKB > *libre {
		r = append(r, a.renglon("⚠ Su límite de memoria es "+limite+", más que la RAM libre", a.pal.aviso))
	}
	if len(p.Partes) > 0 {
		r = append(r, layout.Spacer{Height: 18}.Layout, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, a.texto(13, "Partes", a.pal.texto, seminegrita)),
				a.tituloDe(columnaCPU, "CPU", text.End), a.tituloDe(columnaRAM, "RAM", text.End), ancho(margenDerecho))
		}, layout.Spacer{Height: 4}.Layout)
	}
	for _, x := range p.Partes {
		r = append(r, func(gtx layout.Context) layout.Dimensions { return a.parte(gtx, x, 0, true) })
	}
	return r
}
