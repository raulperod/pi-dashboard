package ventana

import (
	"context"
	"encoding/json"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"pidashboard/casos"
	"pidashboard/formato"
)

// Cargar las letras de Windows tarda, así que las pruebas comparten una sola copia.
var letras = text.NewShaper()

// falsa es un agente de mentira que contesta lo que se le diga.
type falsa struct {
	estado    func() (*formato.Estado, error)
	procesos  func() (*formato.Procesos, error)
	historial func(id string, desde, hasta int64) (*formato.Historial, error)
}

func (f *falsa) Estado(context.Context) (*formato.Estado, error)     { return f.estado() }
func (f *falsa) Procesos(context.Context) (*formato.Procesos, error) { return f.procesos() }
func (f *falsa) Historial(_ context.Context, id string, desde, hasta int64) (*formato.Historial, error) {
	return f.historial(id, desde, hasta)
}

// banco maneja la ventana sin abrirla: dibuja, hace clics y busca textos.
type banco struct {
	t      *testing.T
	a      *App
	r      input.Router
	tamano image.Point
	escala float32
	ahora  time.Time
	ruta   string
	falsa  falsa
	tareas []func() // lo que la ventana mandó pedir
}

func nuevoBanco(t *testing.T, direccion string) *banco {
	t.Helper()
	b := &banco{t: t, tamano: image.Pt(900, 640), escala: 1, ahora: ahora, ruta: filepath.Join(t.TempDir(), "go.json")}
	b.a = nueva(b.ruta, Config{Direccion: direccion, Tema: TemaClaro}, nil, letras, func(string) consultas { return &b.falsa })
	b.a.lanzar = func(f func()) { b.tareas = append(b.tareas, f) }
	return b
}

func (b *banco) dibujar() *op.Ops {
	ops := new(op.Ops)
	m := unit.Metric{PxPerDp: b.escala, PxPerSp: b.escala}
	b.a.Dibujar(layout.Context{Ops: ops, Source: b.r.Source(), Now: b.ahora, Metric: m, Constraints: layout.Exact(b.tamano)})
	b.r.Frame(ops)
	return ops
}

// pasar deja correr el tiempo y atiende lo que la ventana haya pedido.
func (b *banco) pasar(d time.Duration) {
	b.ahora = b.ahora.Add(d)
	b.dibujar()
	b.atender()
	b.dibujar()
}

func (b *banco) atender() {
	for len(b.tareas) > 0 {
		f := b.tareas[0]
		b.tareas = b.tareas[1:]
		f()
	}
}

func (b *banco) recibir(e *formato.Estado, err error) {
	b.a.mu.Lock()
	b.a.modelo.Recibir(e, err, b.ahora)
	b.a.mu.Unlock()
	b.dibujar()
}

// mandar entrega los eventos uno por uno y dibuja solo los cuadros que Gio dibujaría.
func (b *banco) mandar(eventos ...event.Event) {
	b.t.Helper()
	for _, e := range eventos {
		b.r.Queue(e)
		for n := 0; ; n++ {
			if t, hay := b.r.WakeupTime(); !hay || t.After(b.ahora) {
				break
			}
			if n == 20 {
				b.t.Fatal("la ventana pide dibujar sin parar")
			}
			b.dibujar()
		}
	}
}

type nodo struct {
	texto  string
	bounds image.Rectangle
}

func (b *banco) textos() []nodo {
	var n []nodo
	for _, x := range b.r.AppendSemantics(nil) {
		if x.Desc.Description != "" && x.Desc.Class != semantic.Button && x.Desc.Description != nombreVentana {
			n = append(n, nodo{x.Desc.Description, x.Desc.Bounds})
		}
	}
	return n
}

func (b *banco) busca(que string) (image.Rectangle, bool) {
	for _, x := range b.r.AppendSemantics(nil) {
		if x.Desc.Description == que {
			return x.Desc.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

func (b *banco) clic(que string) {
	b.t.Helper()
	r, hay := b.busca(que)
	if !hay {
		b.t.Fatalf("no se ve «%s»; se ve: %s", que, b.todo())
	}
	b.clicEn(r.Min.Add(r.Size().Div(2)))
}

func (b *banco) clicEn(p image.Point) {
	donde := f32.Pt(float32(p.X), float32(p.Y))
	b.mandar(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: donde},
		pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: donde})
}

func (b *banco) tecla(n key.Name) {
	b.mandar(key.Event{Name: n, State: key.Press}, key.Event{Name: n, State: key.Release})
}

func (b *banco) todo() string {
	var s []string
	for _, x := range b.textos() {
		s = append(s, x.texto)
	}
	return strings.Join(s, " | ")
}

func (b *banco) seVe(textos ...string) {
	b.t.Helper()
	for _, s := range textos {
		if _, hay := b.busca(s); !hay {
			b.t.Errorf("no se ve «%s»; se ve: %s", s, b.todo())
		}
	}
}

func (b *banco) noSeVe(textos ...string) {
	b.t.Helper()
	for _, s := range textos {
		if _, hay := b.busca(s); hay {
			b.t.Errorf("se ve «%s»", s)
		}
	}
}

// ordenado revisa que ningún texto se encime con otro ni se salga por los lados.
func (b *banco) ordenado(nombre string) {
	b.t.Helper()
	n := b.textos()
	for i, x := range n {
		if x.bounds.Min.Y >= b.tamano.Y {
			continue
		}
		if x.bounds.Min.X < 0 || x.bounds.Max.X > b.tamano.X || x.bounds.Min.Y < 0 {
			b.t.Errorf("%s: «%s» se sale de la ventana: %v", nombre, x.texto, x.bounds)
		}
		for _, y := range n[i+1:] {
			if !x.bounds.Intersect(y.bounds).Empty() {
				b.t.Errorf("%s: se enciman «%s» %v y «%s» %v", nombre, x.texto, x.bounds, y.texto, y.bounds)
			}
		}
	}
}

// ejemplo es una Pi con datos inventados.
func ejemplo() *formato.Estado {
	pruebas, err := casos.Seccion("ventana", "ejemplo")
	if err != nil {
		panic(err)
	}
	e := new(formato.Estado)
	if err := json.Unmarshal(pruebas[0].Entrada, e); err != nil {
		panic(err)
	}
	return e
}

// nulos es la misma Pi cuando casi nada se pudo leer.
func nulos() *formato.Estado {
	e := ejemplo()
	e.CPU, e.RAM, e.Temperatura, e.VentiladorRPM, e.VoltajeBajo = formato.CPU{NucleosPct: []*float64{nil, nil}}, formato.RAM{}, formato.Temperatura{}, nil, nil
	e.Equipo, e.DiscoBPS, e.RedBPS, e.Capacidad = formato.Equipo{}, formato.DiscoBPS{}, formato.RedBPS{}, formato.Capacidad{}
	e.Discos = []formato.Disco{{Montaje: "/"}}
	e.Sistema.CPUPct, e.Sistema.RAMKB = nil, nil
	e.Proyectos[3].CPUPct, e.Proyectos[3].RAMKB, e.Proyectos[3].Orden = nil, nil, nil
	return e
}

// muchos son 20 proyectos con nombres largos.
func muchos() *formato.Estado {
	e := ejemplo()
	for i := range 14 {
		x := e.Proyectos[1+i%4]
		x.ID += strings.Repeat("-otro", i+1)
		x.Nombre = x.ID + "-con-un-nombre-muy-largo-que-no-cabe-en-la-fila"
		orden := 9 + i
		x.Orden = &orden
		e.Proyectos = append(e.Proyectos, x)
	}
	return e
}
