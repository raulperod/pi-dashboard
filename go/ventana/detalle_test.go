package ventana

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"pidashboard/formato"
)

// historialDe contesta un punto cada paso, con CPU de 2 % y máximo de 9.4 %.
func historialDe(id string, desde, hasta int64) *formato.Historial {
	h := &formato.Historial{V: 1, Entidad: id, Desde: desde / 60 * 60, Hasta: hasta, PasoMin: max((hasta-desde)/60/720, 1), Puntos: []formato.Punto{}}
	for t := h.Desde; t < hasta; t += h.PasoMin * 60 {
		h.Puntos = append(h.Puntos, formato.Punto{Hora: t, CPUPct: p(2.0), CPUMax: p(9.4), RAMKB: p(int64(105472)), RAMMaxKB: p(int64(215040)), TemperaturaMaxima: p(55.0)})
	}
	return h
}

type pedido struct {
	id           string
	desde, hasta int64
}

// anotarPedidos hace que el agente de mentira conteste y guarde qué le pidieron.
func (b *banco) anotarPedidos() *[]pedido {
	var v []pedido
	b.falsa.historial = func(id string, desde, hasta int64) (*formato.Historial, error) {
		v = append(v, pedido{id, desde, hasta})
		return historialDe(id, desde, hasta), nil
	}
	return &v
}

func TestRangos(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	pedidos := b.anotarPedidos()
	b.vivo()
	b.clic("cursos")
	b.pasar(time.Second)
	if len(*pedidos) != 0 {
		t.Fatalf("60 segundos no necesita pedir nada, y pidió %v", *pedidos)
	}
	b.seVe("60 s", "1 h", "24 h", "7 días", "30 días", "CPU", "RAM", "ahora <0.1 %", "ahora 103 MB", "Caché", "79 MB", "Límite", "6.0 GB",
		"⚠ Su límite de memoria es 6.0 GB, más que la RAM libre", "cursos-aula.service", "activo")
	b.noSeVe("Temperatura")
	b.ordenado("detalle")

	hora := ejemplo().Hora
	for i, c := range []struct {
		boton    string
		segundos int64
	}{{"1 h", 3600}, {"24 h", 86400}, {"7 días", 7 * 86400}, {"30 días", 30 * 86400}} {
		b.clic(c.boton)
		b.atender()
		b.dibujar()
		if n := len(*pedidos); n != i+1 || (*pedidos)[i] != (pedido{"cursos-aula", hora - c.segundos, hora}) {
			t.Fatalf("%s pidió %v", c.boton, *pedidos)
		}
		b.seVe("máx. 9.4 %", "máx. 210 MB")
		b.ordenado(c.boton)
	}

	// Se vuelve a pedir cada minuto, y no antes.
	b.pasar(59 * time.Second)
	if n := len(*pedidos); n != 4 {
		t.Errorf("antes de un minuto llevaba %d", n)
	}
	b.pasar(2 * time.Second)
	if n := len(*pedidos); n != 5 {
		t.Errorf("después de un minuto llevaba %d", n)
	}
}

func TestDetalleDeLaPi(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	pedidos := b.anotarPedidos()
	b.tamano.Y = 1100
	b.vivo()
	b.clic("52 °C")
	b.seVe("Raspberry Pi 5", "CPU", "RAM", "Temperatura", "ahora 2.1 %", "ahora 1.3 GB", "ahora 52 °C",
		"Núcleos", "1.9 % · 2.4 % · 2.0 % · 2.1 %", "Frecuencia", "1500 MHz", "Carga", "0.21 · 0.14 · 0.12", "Encendida", "14 h 29 min",
		"RAM total", "7.9 GB", "Swap usada", "0 MB", "Disco NVMe", "50 °C", "Ventilador", "2266 rpm", "Voltaje", "normal",
		"Disco /", "69.0 GB de 235.0 GB", "Disco lee", "0 B/s", "Disco escribe", "12.0 KB/s", "Red recibe", "2.0 KB/s", "Red envía", "5.0 KB/s")
	b.ordenado("detalle de la Pi")
	b.clic("24 h")
	b.atender()
	if len(*pedidos) != 1 || (*pedidos)[0].id != formato.Pi {
		t.Errorf("pidió %v", *pedidos)
	}

	b.recibir(nulos(), nil)
	b.noSeVe("0 B/s", "0 rpm", "normal")
	b.ordenado("detalle sin datos")
	e := ejemplo()
	e.Hora += 2
	*e.VoltajeBajo = true
	b.recibir(e, nil)
	b.seVe("⚠ bajo")
}

// Una respuesta que llega después de cambiar de rango o de proyecto se descarta.
func TestRespuestaTardia(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.anotarPedidos()
	b.vivo()
	b.clic("cursos")
	b.clic("24 h")
	tardia := b.tareas
	b.tareas = nil
	b.clic("7 días")
	b.atender()
	siete := b.a.detalle.datos
	for _, f := range tardia {
		f()
	}
	if b.a.detalle.datos != siete || siete.PasoMin != 14 {
		t.Error("la respuesta de 24 horas reemplazó a la de 7 días")
	}

	// Ir a otro proyecto y volver tampoco revive una respuesta vieja.
	b.clic("24 h")
	tardia, b.tareas = b.tareas, nil
	b.clic("Volver")
	b.clic("revistas")
	if b.a.detalle.datos != nil {
		t.Error("se ven los datos de otro proyecto")
	}
	b.tareas = nil
	b.clic("Volver")
	b.clic("cursos")
	b.tareas = nil
	for _, f := range tardia {
		f()
	}
	if b.a.detalle.datos != nil {
		t.Error("revivió una respuesta vieja")
	}
}

// Al despertar la PC se pide otra vez en cuanto llega una lectura nueva: la gráfica no se
// queda un minuto con los datos de antes de dormir.
func TestDetalleAlDespertar(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	pedidos := b.anotarPedidos()
	b.vivo()
	b.clic("cursos")
	b.clic("24 h")
	b.atender()
	b.dibujar()
	b.pasar(8 * time.Hour) // despierta: todavía con la última lectura de antes
	antes := len(*pedidos)
	e := ejemplo()
	e.Hora += 8 * 3600
	b.recibir(e, nil)
	b.atender()
	b.dibujar()
	if n := len(*pedidos); n != antes+1 || (*pedidos)[n-1].hasta != e.Hora {
		t.Fatalf("pidió %v", (*pedidos)[antes:])
	}
	// Una lectura cada 2 segundos no lo pide de más.
	for range 20 {
		e.Hora += 2
		b.ahora = b.ahora.Add(2 * time.Second)
		b.recibir(e, nil)
		b.atender()
	}
	if n := len(*pedidos); n != antes+1 {
		t.Errorf("pidió %d veces más en 40 segundos", n-antes-1)
	}
	// Si falla, espera antes de volver a intentar.
	veces := 0
	b.falsa.historial = func(string, int64, int64) (*formato.Historial, error) { veces++; return nil, errors.New("no") }
	e.Hora += 3600
	for range 3 {
		b.recibir(e, nil)
		b.atender()
	}
	if veces != 1 {
		t.Errorf("con falla lo intentó %d veces seguidas", veces)
	}
}

func TestDetalleSinDatos(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.vivo()
	b.clic("cursos")
	b.falsa.historial = func(id string, _, _ int64) (*formato.Historial, error) {
		return &formato.Historial{V: 1, Entidad: id, PasoMin: 1, Desde: 0, Hasta: 3600}, nil
	}
	b.clic("1 h")
	b.seVe("Trayendo el historial…")
	b.atender()
	b.dibujar()
	b.seVe("Aún no hay datos de este periodo")
	b.noSeVe("Trayendo el historial…")

	veces := 0
	b.falsa.historial = func(string, int64, int64) (*formato.Historial, error) {
		veces++
		return nil, errors.New("la Pi no contesta en 100.64.0.1:8140; revisa que esté encendida y que Tailscale permita ese puerto")
	}
	b.clic("7 días")
	b.atender()
	b.dibujar()
	b.seVe("⚠ La Pi no contesta en 100.64.0.1:8140; revisa que esté encendida y que Tailscale permita ese puerto")
	b.ordenado("con error")
	b.pasar(6 * time.Second) // con error se intenta antes
	if veces != 2 {
		t.Errorf("lo intentó %d veces", veces)
	}
	b.falsa.historial = func(string, int64, int64) (*formato.Historial, error) { return nil, ErrSinHistorial }
	b.clic("24 h")
	b.atender()
	b.dibujar()
	b.seVe("⚠ No se guarda historial de este proyecto")
}

func TestProyectoQueDesaparece(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.vivo()
	b.clic("cursos")
	e := ejemplo()
	e.Hora += 2
	e.Proyectos = e.Proyectos[2:]
	b.recibir(e, nil)
	if b.a.pantalla != Detalle("cursos-aula") {
		t.Error("se cerró la pantalla")
	}
	b.seVe("Este proyecto ya no está en la Pi")
	b.noSeVe("ahora 0.0 %")
}

func TestTramos(t *testing.T) {
	v := func(x ...any) []lectura {
		var r []lectura
		for i := 0; i < len(x); i += 2 {
			q := lectura{hora: int64(x[i].(int))}
			if f, hay := x[i+1].(float64); hay {
				q.valor = &f
			}
			r = append(r, q)
		}
		return r
	}
	for _, c := range []struct {
		nombre string
		puntos []lectura
		debe   string
	}{
		{"seguidos", v(0, 1.0, 60, 2.0, 120, 3.0), "3"},
		{"justo 3 pasos no corta", v(0, 1.0, 180, 2.0), "2"},
		{"más de 3 pasos corta", v(0, 1.0, 60, 1.0, 241, 2.0), "2 1"},
		{"un null corta", v(0, 1.0, 60, nil, 120, 3.0, 180, 3.0), "1 2"},
		{"nada", nil, ""},
		{"puros null", v(0, nil, 60, nil), ""},
	} {
		var s []string
		for _, x := range tramos(c.puntos, 180) {
			s = append(s, fmt.Sprint(len(x)))
		}
		if da := strings.Join(s, " "); da != c.debe {
			t.Errorf("%s: %q, debe ser %q", c.nombre, da, c.debe)
		}
	}
}

func TestEscalas(t *testing.T) {
	for maximo, debe := range map[float64]float64{0: 1, 0.4: 1, 1: 1, 1.01: 2, 4: 5, 9.4: 10, 12: 25, 30: 50, 51: 100, 100: 100} {
		if da := topeCPU(maximo); da != debe {
			t.Errorf("CPU %v: %v, debe ser %v", maximo, da, debe)
		}
	}
	const mb, gb = 1024, 1024 * 1024
	for maximo, debe := range map[float64]float64{0: mb, 3 * mb: 5 * mb, 103 * mb: 200 * mb, 200 * mb: 200 * mb, 600 * mb: gb, 1.5 * gb: 2 * gb, 7 * gb: 10 * gb} {
		if da := topeRAM(maximo); da != debe {
			t.Errorf("RAM %v: %v, debe ser %v", maximo, da, debe)
		}
	}
	for _, c := range [][4]float64{{50, 55, 30, 90}, {25, 60, 20, 90}, {50, 90, 30, 90}, {50, 91, 30, 100}, {-3, 40, -10, 90}} {
		if piso, tope := escalaTemperatura(c[0], c[1]); piso != c[2] || tope != c[3] {
			t.Errorf("de %v a %v: %v y %v", c[0], c[1], piso, tope)
		}
	}
}

// Al pasar el mouse se lee el valor de ese momento en todas las gráficas.
func TestLectura(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.anotarPedidos()
	b.vivo()
	b.clic("cursos")
	b.clic("24 h")
	b.atender()
	b.dibujar()
	cpu, _ := b.busca("CPU")
	donde := f32.Pt(450, float32(cpu.Max.Y+40))
	b.mandar(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: donde})
	s := b.todo()
	if !strings.Contains(s, "promedio 2.0 % · máximo 9.4 %") || !strings.Contains(s, "promedio 103 MB · máximo 210 MB") {
		t.Errorf("no se lee el valor: %s", s)
	}
	b.ordenado("con lectura")
	// «ahora» va donde termina la gráfica, no debajo de la escala.
	for _, x := range b.textos() {
		if x.texto == "ahora" && x.bounds.Max.X > 815 {
			t.Errorf("«ahora» quedó en %v", x.bounds)
		}
	}
	b.mandar(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(450, 5)})
	if s := b.todo(); strings.Contains(s, "· máximo") {
		t.Errorf("la lectura se quedó: %s", s)
	}
}

func TestTitulosDeLasPartes(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.recibir(ejemplo(), nil)
	b.tamano.Y = 1400
	b.clic("cursos")
	b.conTitulos("<0.1 %", "74 MB", "cursos-aula-tunel.service")
	b.ordenado("detalle con títulos")
}

func TestDetalleEnTamanos(t *testing.T) {
	for _, tamano := range []image.Point{{480, 400}, {900, 640}, {1600, 1000}} {
		for _, escala := range []float32{1, 1.5, 3} {
			for _, e := range []*formato.Estado{ejemplo(), nulos(), muchos()} {
				for _, id := range []string{formato.Pi, "cursos-aula", e.Proyectos[len(e.Proyectos)-1].ID} {
					b := nuevoBanco(t, "100.64.0.1:8140")
					b.anotarPedidos()
					b.tamano, b.escala = image.Pt(int(float32(tamano.X)*escala), int(float32(tamano.Y)*escala)), escala
					b.recibir(e, nil)
					b.a.Ir(Detalle(id))
					b.dibujar()
					b.ordenado("detalle de " + id + " " + tamano.String())
					b.clic("30 días")
					b.atender()
					b.dibujar()
					b.ordenado("30 días de " + id + " " + tamano.String())
				}
			}
		}
	}
}
