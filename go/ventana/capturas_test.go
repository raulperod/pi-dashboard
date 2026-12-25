package ventana

import (
	"errors"
	"flag"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/pointer"

	"pidashboard/formato"
)

var capturas = flag.Bool("capturas", false, "guarda en go/capturas una imagen de cada pantalla")

// foto dibuja la ventana en una imagen, sin abrirla.
func (b *banco) foto(nombre string) {
	b.t.Helper()
	w, err := headless.NewWindow(b.tamano.X, b.tamano.Y)
	if err != nil {
		b.t.Fatal(err)
	}
	defer w.Release()
	if err := w.Frame(b.dibujar()); err != nil {
		b.t.Fatal(err)
	}
	m := image.NewRGBA(image.Rectangle{Max: b.tamano})
	if err := w.Screenshot(m); err != nil {
		b.t.Fatal(err)
	}
	ruta := filepath.Join("..", "capturas", nombre+".png")
	os.MkdirAll(filepath.Dir(ruta), 0o755)
	f, err := os.Create(ruta)
	if err != nil {
		b.t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, m); err != nil {
		b.t.Fatal(err)
	}
}

// vivo le da a la ventana un minuto de lecturas que suben y bajan.
func (b *banco) vivo() {
	for i := range int64(31) {
		e := ejemplo()
		e.Hora += i*2 - 60
		*e.CPU.Pct = 1.5 + float64(i*7%11)/3
		*e.RAM.UsadaKB += i * 7 % 5 * 9000
		*e.Temperatura.CPU = 50 + float64(i*3%7)/2
		for j := range e.Proyectos {
			if e.Proyectos[j].Estado != "apagado" {
				*e.Proyectos[j].CPUPct += float64((i*5+int64(j)*3)%13) * *e.Proyectos[j].CPUPct / 2
			}
		}
		b.recibir(e, nil)
	}
	b.recibir(ejemplo(), nil)
}

func TestCapturas(t *testing.T) {
	if !*capturas {
		t.Skip("solo con -capturas")
	}
	const pi = "100.64.0.1:8140"
	for _, tema := range []string{TemaClaro, TemaOscuro} {
		hacer := func(nombre, direccion string, preparar func(*banco)) {
			t.Run(nombre+"-"+tema, func(t *testing.T) {
				b := nuevoBanco(t, direccion)
				b.a.config.Tema = tema
				b.dibujar()
				preparar(b)
				b.foto(nombre + "-" + tema)
			})
		}
		hacer("principal", pi, func(b *banco) { b.vivo(); b.clic("Ver las partes de cursos") })
		hacer("avisos", pi, func(b *banco) {
			b.vivo()
			e := ejemplo()
			*e.VoltajeBajo, *e.Temperatura.CPU, *e.RAM.DisponibleKB, e.InventarioS = true, 82.4, 900000, nil
			b.recibir(e, nil)
		})
		hacer("sin-conexion", pi, func(b *banco) {
			b.vivo()
			for range 3 {
				b.ahora = b.ahora.Add(50 * time.Second)
				b.recibir(nil, errors.New("la Pi no contesta en "+pi+"; revisa que esté encendida y que Tailscale permita ese puerto"))
			}
		})
		hacer("primera-vez", "", func(*banco) {})
		hacer("ajustes", pi, func(b *banco) { b.vivo(); b.clic("Ajustes") })
		hacer("nulos", pi, func(b *banco) { b.recibir(nulos(), nil) })
		hacer("angosta", pi, func(b *banco) { b.tamano = image.Pt(480, 640); b.vivo(); b.clic("Ver las partes de cursos") })
		hacer("muchos", pi, func(b *banco) { b.vivo(); b.recibir(muchos(), nil) })
		// Un historial con altas, bajas, un respaldo cada noche y un hueco.
		conHistorial := func(b *banco) {
			b.falsa.historial = func(id string, desde, hasta int64) (*formato.Historial, error) {
				h := historialDe(id, desde, hasta)
				var puntos []formato.Punto
				for i, x := range h.Puntos {
					f := float64(i)
					if n := len(h.Puntos); i > n*6/10 && i < n*7/10 {
						continue
					}
					base := 2 + math.Sin(f/40) + math.Sin(f/9)/2
					*x.CPUPct, *x.CPUMax = base, base+1+2*math.Abs(math.Sin(f*1.7))
					if x.Hora%86400 < 1200 {
						*x.CPUMax += 14
					}
					*x.RAMKB = 1300000 + int64(90000*math.Sin(f/70))
					*x.RAMMaxKB = *x.RAMKB + int64(120000*math.Abs(math.Sin(f/5)))
					if id != formato.Pi {
						*x.RAMKB, *x.RAMMaxKB = *x.RAMKB/12, *x.RAMMaxKB/11
					}
					*x.TemperaturaMaxima = 52 + 3*math.Sin(f/50) + math.Sin(f)
					puntos = append(puntos, x)
				}
				h.Puntos = puntos
				return h, nil
			}
		}
		ver := func(que, rango string) func(*banco) {
			return func(b *banco) {
				conHistorial(b)
				b.vivo()
				b.clic(que)
				if rango != "" {
					b.clic(rango)
					b.atender()
					b.dibujar()
				}
			}
		}
		hacer("detalle-pi-60s", pi, func(b *banco) { b.tamano.Y = 900; ver("52 °C", "")(b) })
		hacer("detalle-pi-24h", pi, func(b *banco) { b.tamano.Y = 900; ver("52 °C", "24 h")(b) })
		hacer("detalle-pi-30d", pi, ver("52 °C", "30 días"))
		hacer("detalle-cursos-60s", pi, ver("cursos", ""))
		hacer("detalle-cursos-7d", pi, func(b *banco) {
			ver("cursos", "7 días")(b)
			b.mandar(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(300, 200)})
		})
		conProcesos := func(b *banco) {
			b.falsa.procesos = func() (*formato.Procesos, error) {
				r := listaDeProcesos()
				for i := range 30 {
					r.Procesos = append(r.Procesos, formato.Proceso{PID: 3000 + i*17, Nombre: "python3", Proyecto: p("revistas-hd"), CPUPct: p(float64(i) / 40), RAMKB: int64(3000 + i*700)})
				}
				return r, nil
			}
			b.vivo()
			b.clic("Procesos")
			b.atender()
		}
		hacer("procesos", pi, conProcesos)
		hacer("procesos-angosta", pi, func(b *banco) { b.tamano = image.Pt(480, 640); conProcesos(b) })
		hacer("sin-conexion-angosta", pi, func(b *banco) {
			b.tamano = image.Pt(480, 400)
			b.vivo()
			for range 3 {
				b.ahora = b.ahora.Add(time.Minute)
				b.recibir(nil, errors.New("la Pi no contesta en "+pi+"; revisa que esté encendida y que Tailscale permita ese puerto"))
			}
		})
		hacer("detalle-angosta", pi, func(b *banco) { b.tamano = image.Pt(480, 900); ver("52 °C", "1 h")(b) })
	}
	t.Run("escala-300", func(t *testing.T) {
		b := nuevoBanco(t, pi)
		b.tamano, b.escala = image.Pt(1440, 1200), 3
		b.vivo()
		b.foto("escala-300")
	})
}
