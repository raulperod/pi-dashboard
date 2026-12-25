package ventana

import (
	"context"
	"sync"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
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

const nombreVentana = "Pi Dashboard (Go)"

// Pantalla es lo que se está viendo.
type Pantalla struct{ clase, id string }

var (
	Principal = Pantalla{clase: "principal"}
	Procesos  = Pantalla{clase: "procesos"}
	Ajustes   = Pantalla{clase: "ajustes"}
)

// Detalle es la pantalla con las gráficas de un proyecto, o de la Pi con formato.Pi.
func Detalle(id string) Pantalla { return Pantalla{"detalle", id} }

// consultas es lo que la ventana le pide al agente.
type consultas interface {
	Estado(context.Context) (*formato.Estado, error)
	Procesos(context.Context) (*formato.Procesos, error)
	Historial(ctx context.Context, entidad string, desde, hasta int64) (*formato.Historial, error)
}

// App es la ventana completa. Los datos llegan de otras rutinas, así que todo lo que
// cambia se protege con mu.
type App struct {
	mu sync.Mutex

	ruta         string
	config       Config
	nuevoCliente func(string) consultas
	lanzar       func(func()) // corre algo en otra rutina
	invalidar    func()       // pide que se vuelva a dibujar

	// La conexión con el agente. Al cambiar la dirección se empieza de nuevo.
	cliente consultas
	ctx     context.Context
	soltar  context.CancelFunc
	cambio  chan struct{}
	modelo  *Modelo

	tema          *material.Theme
	pal           paleta
	oscuroWindows bool
	angosta       bool
	margen        unit.Dp
	foco          *widget.Clickable
	focoDelMouse  bool

	pantalla                                     Pantalla
	volver, irProcesos, irAjustes, irPi, irPiRAM widget.Clickable

	lista    widget.List
	filas    map[string]*fila
	abiertas map[string]bool // proyectos con sus partes a la vista

	ajustes
	detalle  detalle
	procesos procesos
}

// Nueva prepara la ventana. errConfig es el problema que hubo al leer la configuración.
func Nueva(ruta string, c Config, errConfig error) *App {
	return nueva(ruta, c, errConfig, text.NewShaper(), func(d string) consultas { return NuevoCliente(d) })
}

func nueva(ruta string, c Config, errConfig error, letras *text.Shaper, cliente func(string) consultas) *App {
	tema := material.NewTheme()
	tema.Shaper, tema.Face = letras, "Segoe UI"
	a := &App{ruta: ruta, config: c, nuevoCliente: cliente, tema: tema, modelo: &Modelo{}, cambio: make(chan struct{}, 1),
		lanzar: func(f func()) { go f() }, invalidar: func() {}, pantalla: Principal, filas: map[string]*fila{}, abiertas: map[string]bool{},
		oscuroWindows: windowsOscuro()}
	a.procesos.orden = porCPU
	for _, l := range []*widget.List{&a.lista, &a.detalle.lista, &a.procesos.lista} {
		l.Axis = layout.Vertical
	}
	a.prepararAjustes(errConfig)
	if c.Direccion == "" {
		a.pantalla = Ajustes
	} else {
		a.conectar(c.Direccion)
	}
	return a
}

func (a *App) conectar(direccion string) {
	if a.soltar != nil {
		a.soltar()
	}
	a.ctx, a.soltar = context.WithCancel(context.Background())
	a.cliente, a.modelo = a.nuevoCliente(direccion), &Modelo{}
	a.abrirDetalle()
	a.abrirProcesos()
	select {
	case a.cambio <- struct{}{}:
	default:
	}
}

// Correr pide los datos hasta que ctx termine. invalidar debe pedir otro cuadro.
func (a *App) Correr(ctx context.Context, invalidar func()) {
	a.mu.Lock()
	a.invalidar = invalidar
	a.mu.Unlock()
	for ctx.Err() == nil {
		inicio := time.Now()
		a.mu.Lock()
		cliente, conexion := a.cliente, a.ctx
		a.mu.Unlock()

		var e *formato.Estado
		var err error
		if cliente != nil {
			e, err = cliente.Estado(conexion)
		}
		esOscuro := windowsOscuro()

		a.mu.Lock()
		espera := cadaCuanto
		if cliente != nil && cliente == a.cliente {
			a.modelo.Recibir(e, err, time.Now())
			espera = a.modelo.Vista().Espera
		}
		a.oscuroWindows = esOscuro
		a.mu.Unlock()
		invalidar()

		select {
		case <-ctx.Done():
		case <-a.cambio:
		case <-time.After(time.Until(inicio.Add(espera))):
		}
	}
}

// Ir cambia de pantalla.
func (a *App) Ir(p Pantalla) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ir(p)
}

func (a *App) ir(p Pantalla) {
	if p == Ajustes && a.pantalla != Ajustes {
		a.abrirAjustes()
	}
	a.pantalla = p
	switch p.clase {
	case "detalle":
		a.detalle.lista.Position = layout.Position{}
		a.abrirDetalle()
	case "procesos":
		a.procesos.lista.Position = layout.Position{}
		a.abrirProcesos()
	}
}

// Oscuro dice si se está usando el tema oscuro.
func (a *App) Oscuro() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.oscuro()
}

func (a *App) oscuro() bool {
	return a.config.Tema == TemaOscuro || a.config.Tema != TemaClaro && a.oscuroWindows
}

func (a *App) puedeVolver() bool { return a.pantalla != Principal && a.cliente != nil }

// Dibujar atiende el mouse y el teclado, y dibuja un cuadro.
func (a *App) Dibujar(gtx layout.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()

	// Todo va dentro de una sola área: con varias, Gio solo describe el primer nivel.
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	semantic.DescriptionOp(nombreVentana).Add(gtx.Ops)
	event.Op(gtx.Ops, a)
	for {
		e, hay := gtx.Event(key.Filter{Name: key.NameEscape})
		if !hay {
			break
		}
		if k, es := e.(key.Event); es && k.State == key.Press && a.puedeVolver() {
			a.ir(Principal)
		}
	}
	if a.volver.Clicked(gtx) && a.puedeVolver() {
		a.ir(Principal)
	}
	if a.irProcesos.Clicked(gtx) {
		a.ir(Procesos)
	}
	if a.irAjustes.Clicked(gtx) {
		a.ir(Ajustes)
	}

	a.pal = claro
	if a.oscuro() {
		a.pal = oscuro
	}
	a.tema.Palette = material.Palette{Bg: a.pal.fondo, Fg: a.pal.texto, ContrastBg: a.pal.acento, ContrastFg: a.pal.fondo}
	paint.Fill(gtx.Ops, a.pal.fondo)
	a.angosta = gtx.Constraints.Max.X < gtx.Dp(640)
	a.margen = 24
	if a.angosta {
		a.margen = 16
	}

	// Un clic en el cuerpo puede cambiar la pantalla o el tema cuando este cuadro ya empezó
	// a dibujarse con lo anterior: se pide otro.
	antes, eraOscuro := a.pantalla, a.oscuro()
	defer func() {
		if a.pantalla != antes || a.oscuro() != eraOscuro {
			gtx.Execute(op.InvalidateCmd{})
		}
	}()

	v := a.modelo.Vista()
	cuerpo := a.dibujarPrincipal
	switch a.pantalla.clase {
	case "detalle":
		cuerpo = a.dibujarDetalle
	case "procesos":
		cuerpo = a.dibujarProcesos
	case "ajustes":
		cuerpo = a.dibujarAjustes
	}
	layout.Inset{Top: 20, Left: a.margen}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: a.margen}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return a.encabezado(gtx, v) })
			}),
			alto(14),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if v.Atenuado && a.pantalla != Ajustes {
					defer paint.PushOpacity(gtx.Ops, a.pal.atenuado).Pop()
				}
				return cuerpo(gtx, v)
			}))
	})
}

func (a *App) titulo(v Vista) string {
	switch a.pantalla.clase {
	case "procesos":
		return "Procesos"
	case "ajustes":
		return "Ajustes"
	}
	if v.Datos == nil {
		return "Pi Dashboard"
	}
	if a.pantalla.clase == "detalle" && a.pantalla.id != formato.Pi {
		if p := proyectoDe(v.Datos, a.pantalla.id); p != nil {
			return p.Nombre
		}
		return a.pantalla.id
	}
	switch q := v.Datos.Equipo; {
	case q.Modelo != nil && *q.Modelo != "":
		return *q.Modelo
	case q.Nombre != nil && *q.Nombre != "":
		return *q.Nombre
	}
	return "Pi Dashboard"
}

func proyectoDe(e *formato.Estado, id string) *formato.Proyecto {
	for i := range e.Proyectos {
		if e.Proyectos[i].ID == id {
			return &e.Proyectos[i]
		}
	}
	return nil
}

func (a *App) encabezado(gtx layout.Context, v Vista) layout.Dimensions {
	titulo := a.texto(16, a.titulo(v), a.pal.texto, seminegrita)
	izquierda := titulo
	if a.puedeVolver() {
		izquierda = func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return a.pulsable(gtx, &a.volver, "Volver", 6, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4, Bottom: 5, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(flecha(a.pal.secundario, '<')), ancho(6), layout.Rigid(titulo))
					})
				})
			})
		}
	}
	estado := v.Estado
	if v.Detalle != "" {
		estado += " · " + v.Detalle
	}
	tono := a.pal.sistema
	if v.Estado == EnLinea {
		tono = a.pal.bien
	} else if v.Estado == SinConexion {
		tono = a.pal.aviso
	}
	conexion := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(punto(tono, 8, 4)), ancho(6), layout.Rigid(a.texto(13, estado, a.pal.secundario)))
	}
	hijos := []layout.FlexChild{deAltura(32), layout.Flexed(1, izquierda), ancho(12)}
	// En una ventana angosta el estado largo va en su propio renglón.
	abajo := a.angosta && v.Detalle != ""
	if a.cliente != nil && !abajo {
		hijos = append(hijos, layout.Rigid(conexion))
	}
	if a.pantalla == Principal {
		hijos = append(hijos, ancho(16),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.boton(gtx, &a.irProcesos, "Procesos", false) }), ancho(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.boton(gtx, &a.irAjustes, "Ajustes", false) }))
	}
	partes := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, hijos...)
	})}
	if abajo {
		partes = append(partes, alto(6), layout.Rigid(conexion))
	}
	if v.Problema != "" && v.Estado != EnLinea && a.cliente != nil {
		partes = append(partes, alto(6), layout.Rigid(a.texto(13, oracion(v.Problema), a.pal.secundario, renglones(2))))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, partes...)
}
