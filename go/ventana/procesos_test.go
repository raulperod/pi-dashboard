package ventana

import (
	"errors"
	"image"
	"strings"
	"testing"
	"time"

	"pidashboard/formato"
)

func listaDeProcesos() *formato.Procesos {
	return &formato.Procesos{V: 1, Hora: 1798086874, Procesos: []formato.Proceso{
		{PID: 2044, Nombre: "postgres", Proyecto: p("sitio-pruebas"), CPUPct: p(0.5), RAMKB: 40960},
		{PID: 812, Nombre: "caddy", Proyecto: p("cursos-aula"), CPUPct: p(0.1), RAMKB: 20480},
		{PID: 700, Nombre: "caddy", Proyecto: p("cursos-aula"), CPUPct: p(0.1), RAMKB: 20480},
		{PID: 90, Nombre: "dockerd", Proyecto: nil, CPUPct: p(9.5), RAMKB: 90000},
		{PID: 31, Nombre: "Xorg", Proyecto: nil, CPUPct: nil, RAMKB: 100},
	}}
}

// enPantalla son los PID en el orden en que se ven.
func (b *banco) enPantalla() string {
	var filas []nodo
	for _, x := range b.textos() {
		if strings.Trim(x.texto, "0123456789") == "" {
			filas = append(filas, x)
		}
	}
	var s []string
	for len(filas) > 0 {
		m := 0
		for i, x := range filas {
			if x.bounds.Min.Y < filas[m].bounds.Min.Y {
				m = i
			}
		}
		s = append(s, filas[m].texto)
		filas = append(filas[:m:m], filas[m+1:]...)
	}
	return strings.Join(s, " ")
}

func TestProcesos(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	veces := 0
	b.falsa.procesos = func() (*formato.Procesos, error) { veces++; return listaDeProcesos(), nil }
	b.vivo()
	b.pasar(10 * time.Second)
	if veces != 0 {
		t.Fatal("pidió los procesos sin estar viéndolos")
	}
	b.clic("Procesos")
	b.seVe("Trayendo los procesos…")
	b.atender()
	b.dibujar()
	b.seVe("Nombre", "Proyecto", "PID", "CPU", "RAM", "postgres", "sitio-apps", "cursos", "9.5 %", "88 MB", nada)
	b.noSeVe("Trayendo los procesos…", "sitio-pruebas")
	b.ordenado("procesos")

	// De entrada, por CPU de mayor a menor; lo que no tiene dato, al final.
	if da := b.enPantalla(); da != "90 2044 700 812 31" {
		t.Errorf("por CPU: %s", da)
	}
	for _, c := range [][2]string{
		{"RAM", "90 2044 700 812 31"}, {"RAM", "31 700 812 2044 90"},
		{"Nombre", "700 812 90 2044 31"}, {"Nombre", "31 2044 90 700 812"},
		{"Proyecto", "700 812 2044 31 90"}, {"Proyecto", "2044 700 812 31 90"},
		{"CPU", "90 2044 700 812 31"}, {"CPU", "700 812 2044 90 31"},
	} {
		b.clic("Ordenar por " + c[0])
		if da := b.enPantalla(); da != c[1] {
			t.Errorf("%s: %s, debe ser %s", c[0], da, c[1])
		}
	}

	// Cada 2 segundos, y el orden se conserva.
	antes := veces
	b.pasar(1900 * time.Millisecond)
	if veces != antes {
		t.Error("pidió antes de 2 segundos")
	}
	b.pasar(200 * time.Millisecond)
	if veces != antes+1 || b.enPantalla() != "700 812 2044 90 31" {
		t.Errorf("pidió %d veces y el orden es %s", veces-antes, b.enPantalla())
	}
	b.clic("Volver")
	antes = veces
	b.pasar(10 * time.Second)
	if veces != antes {
		t.Error("siguió pidiendo después de salir")
	}
}

func TestProcesosConFallas(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.falsa.procesos = func() (*formato.Procesos, error) { return nil, errors.New("la Pi no contesta en 100.64.0.1:8140") }
	b.vivo()
	b.clic("Procesos")
	b.atender()
	b.dibujar()
	b.seVe("⚠ La Pi no contesta en 100.64.0.1:8140")

	// Con una falla se siguen viendo los últimos.
	b.falsa.procesos = func() (*formato.Procesos, error) { return listaDeProcesos(), nil }
	b.pasar(6 * time.Second)
	b.seVe("postgres")
	b.noSeVe("⚠ La Pi no contesta en 100.64.0.1:8140")
	b.falsa.procesos = func() (*formato.Procesos, error) { return nil, errors.New("la Pi no contesta en 100.64.0.1:8140") }
	b.pasar(6 * time.Second)
	b.seVe("postgres", "⚠ La Pi no contesta en 100.64.0.1:8140")

	// Una respuesta que llega después de cambiar de equipo se descarta.
	b.falsa.procesos = func() (*formato.Procesos, error) { return listaDeProcesos(), nil }
	b.ahora = b.ahora.Add(6 * time.Second)
	b.dibujar()
	b.a.mu.Lock()
	b.a.conectar("100.64.0.2:8140")
	b.a.mu.Unlock()
	b.atender()
	b.dibujar()
	if b.a.procesos.datos != nil {
		t.Error("mezcló los procesos de dos equipos")
	}
}

func TestPosicionDeProcesos(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.falsa.procesos = func() (*formato.Procesos, error) {
		r := &formato.Procesos{V: 1}
		for i := range 50 {
			r.Procesos = append(r.Procesos, formato.Proceso{PID: 1000 + i, Nombre: "proceso-con-nombre", RAMKB: int64(5000 - i*10), CPUPct: p(0.0)})
		}
		return r, nil
	}
	b.vivo()
	b.clic("Procesos")
	b.atender()
	b.dibujar()
	b.a.procesos.lista.Position.First, b.a.procesos.lista.Position.BeforeEnd = 20, true
	b.dibujar()
	b.seVe("1020", "Nombre") // los títulos no se desplazan
	b.pasar(3 * time.Second)
	if n := b.a.procesos.lista.Position.First; n != 20 {
		t.Errorf("la lista se movió a %d", n)
	}
}

func TestProcesosEnTamanos(t *testing.T) {
	for _, tamano := range []image.Point{{480, 400}, {900, 640}, {1600, 1000}} {
		for _, escala := range []float32{1, 1.5, 3} {
			b := nuevoBanco(t, "100.64.0.1:8140")
			b.falsa.procesos = func() (*formato.Procesos, error) {
				r := listaDeProcesos()
				r.Procesos[0].Nombre, r.Procesos[0].PID, r.Procesos[0].Proyecto = "abcdefghijklmno", 4194304, p("sitio-pruebas-otro-otro-otro-otro-otro")
				return r, nil
			}
			b.tamano, b.escala = image.Pt(int(float32(tamano.X)*escala), int(float32(tamano.Y)*escala)), escala
			b.recibir(muchos(), nil)
			b.clic("Procesos")
			b.atender()
			b.dibujar()
			b.seVe("abcdefghijklmno", "4194304")
			b.ordenado("procesos " + tamano.String())
		}
	}
}
