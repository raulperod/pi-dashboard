package ventana

import (
	"errors"
	"image"
	"image/color"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"pidashboard/formato"
)

func ids(p []formato.Proyecto) string {
	var s []string
	for _, x := range p {
		s = append(s, x.ID)
	}
	return strings.Join(s, " ")
}

func TestOrdenados(t *testing.T) {
	if da := ids(ordenados(ejemplo())); da != "revistas-hd cursos-aula sitio-pruebas media-player cliente-mensajes tickets" {
		t.Error(da)
	}
	// Sin dato de RAM va al final de los que corren.
	if da := ids(ordenados(nulos())); da != "cursos-aula sitio-pruebas media-player cliente-mensajes revistas-hd tickets" {
		t.Error(da)
	}
}

func revisarBarra(t *testing.T, s []segmento, ancho float32) {
	t.Helper()
	suma := separacion * float32(len(s)-1)
	for _, x := range s {
		if math.IsNaN(float64(x.ancho)) || x.ancho < 0 {
			t.Errorf("%s mide %v", x.id, x.ancho)
		}
		suma += x.ancho
	}
	if math.Abs(float64(suma-ancho)) > 0.01 {
		t.Errorf("la barra mide %.2f, debe medir %.0f", suma, ancho)
	}
}

func TestSegmentos(t *testing.T) {
	s := segmentos(ejemplo(), 1000)
	revisarBarra(t, s, 1000)
	if len(s) != 8 || s[0].id != "revistas-hd" || math.Abs(float64(s[0].ancho-23.24)) > 0.1 || s[5].id != "sistema" || s[6].id != "libre" || s[7].id != "reserva" {
		t.Errorf("%+v", s)
	}
	for _, x := range s {
		if x.ancho < anchoMinimo {
			t.Errorf("%s mide %.2f", x.id, x.ancho)
		}
	}
	revisarBarra(t, segmentos(muchos(), 480), 480)
	revisarBarra(t, segmentos(muchos(), 60), 60)

	// Una RAM que no se conoce no ocupa la barra: queda dentro de «sistema».
	antes := s[5].ancho
	e := ejemplo()
	e.Proyectos[3].RAMKB = nil
	s = segmentos(e, 1000)
	revisarBarra(t, s, 1000)
	if len(s) != 7 || s[0].id == "revistas-hd" || s[4].id != "sistema" || math.Abs(float64(s[4].ancho-antes-23.24)) > 1 {
		t.Errorf("antes %.2f, ahora %+v", antes, s)
	}
	if s := segmentos(nulos(), 1000); len(s) != 0 {
		t.Errorf("sin RAM total hay %d segmentos", len(s))
	}
}

func TestColores(t *testing.T) {
	uno, nueve := 1, 9
	if claro.deProyecto(&uno) != claro.proyectos[0] || claro.deProyecto(&nueve) != claro.sistema || claro.deProyecto(nil) != claro.sistema {
		t.Error("el color es el orden menos uno, y gris del noveno en adelante")
	}
}

func TestPrincipal(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.dibujar()
	b.seVe("Conectando…")
	b.noSeVe("0 MB", "0.0 %", nada)
	b.recibir(ejemplo(), nil)
	b.seVe("Raspberry Pi 5", EnLinea, "5.0 GB", "CPU 2.1 %", "52 °C", "Caben unos 20 proyectos más, según los picos de 7 días",
		"revistas", "190 MB", "cursos", "<0.1 %", "⚠ incompleto", "⚠ con falla", "Sistema y otros", "tickets", "apagado")
	b.noSeVe("Conectando…", "cursos-aula.service")
	b.ordenado("principal")
	for _, s := range []string{"52 °C", "Ajustes", "190 MB"} {
		if r, _ := b.busca(s); r.Max.X < 850 {
			t.Errorf("«%s» no está a la derecha: %v", s, r)
		}
	}
	titulo, _ := b.busca("Raspberry Pi 5")
	boton, _ := b.busca("Ajustes")
	if d := titulo.Min.Add(titulo.Max).Div(2).Y - boton.Min.Add(boton.Max).Div(2).Y; d < -2 || d > 2 {
		t.Errorf("el título %v y el botón %v no están a la misma altura", titulo, boton)
	}

	// «Sistema y otros» va después de los activos.
	sistema, _ := b.busca("Sistema y otros")
	mensajes, _ := b.busca("cliente-mensajes")
	tickets, _ := b.busca("tickets")
	if !(mensajes.Min.Y < sistema.Min.Y && sistema.Min.Y < tickets.Min.Y) {
		t.Errorf("orden de las filas: %v %v %v", mensajes, sistema, tickets)
	}
}

// conTitulos revisa que cada número diga qué es: su título va arriba de la primera fila y
// termina en la misma orilla que él.
func (b *banco) conTitulos(cpu, ram, primera string) {
	b.t.Helper()
	fila, _ := b.busca(primera)
	for titulo, valor := range map[string]string{"CPU": cpu, "RAM": ram} {
		y, hay := b.busca(valor)
		if !hay || !slices.ContainsFunc(b.textos(), func(x nodo) bool {
			return x.texto == titulo && x.bounds.Max.X == y.Max.X && x.bounds.Max.Y <= fila.Min.Y && fila.Min.Y-x.bounds.Max.Y < 30
		}) {
			b.t.Errorf("«%s» %v no tiene arriba su título «%s»", valor, y, titulo)
		}
	}
}

func TestTitulosDeLasColumnas(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.recibir(ejemplo(), nil)
	for _, tam := range []image.Point{b.tamano, image.Pt(480, 640)} {
		b.tamano = tam
		b.dibujar()
		b.conTitulos("<0.1 %", "190 MB", "revistas")
		grafica, hay := b.busca("CPU, 60 s")
		cpu, _ := b.busca("CPU")
		if !hay || grafica.Max.X > cpu.Min.X || grafica.Min.Y != cpu.Min.Y {
			t.Errorf("la minigráfica no dice qué es: %v, y CPU está en %v", grafica, cpu)
		}
		b.ordenado("con títulos")
	}
}

// Al pasar el mouse, el recuadro deja aire alrededor del texto sin sacarlo de su orilla.
func TestRecuadrosConAire(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.recibir(ejemplo(), nil)
	for nombre, texto := range map[string]string{"Ver el detalle de la RAM": "5.0 GB", "Ver el detalle de la CPU y la temperatura": "52 °C"} {
		r, _ := b.busca(nombre)
		x, _ := b.busca(texto)
		if x.Min.X-r.Min.X < 8 || r.Max.X-x.Max.X < 8 || r.Max.Y-x.Max.Y < 4 {
			t.Errorf("«%s» %v queda pegado a su recuadro %v", texto, x, r)
		}
	}
	titulo, _ := b.busca("Raspberry Pi 5")
	libre, _ := b.busca("5.0 GB")
	ajustes, _ := b.busca("Ajustes")
	grados, _ := b.busca("52 °C")
	if libre.Min.X != titulo.Min.X || grados.Max.X > ajustes.Max.X+13 {
		t.Errorf("se salió de la orilla: %v y %v, %v y %v", titulo, libre, ajustes, grados)
	}
}

func TestPartes(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.recibir(ejemplo(), nil)
	b.clic("Ver las partes de cursos")
	b.seVe("cursos-aula.service", "cursos-aula-tunel.service", "74 MB")
	if b.a.pantalla != Principal {
		t.Fatal("la flecha no debe abrir el detalle")
	}
	b.ordenado("con partes")
	// Siguen abiertas al llegar datos nuevos, aunque cambie el orden.
	e := ejemplo()
	e.Hora += 2
	*e.Proyectos[1].RAMKB = 900000
	b.recibir(e, nil)
	b.seVe("cursos-aula.service")
	b.clic("Ocultar las partes de cursos")
	b.noSeVe("cursos-aula.service")

	b.clic("Ver las partes de Sistema y otros")
	b.seVe("docker.service")
	b.noSeVe("Ver las partes de tickets") // no tiene
}

func TestIrYVolver(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.recibir(ejemplo(), nil)
	for que, a := range map[string]Pantalla{"cursos": Detalle("cursos-aula"), "tickets": Detalle("tickets"), "CPU 2.1 %": Detalle(formato.Pi), "52 °C": Detalle(formato.Pi),
		"5.0 GB": Detalle(formato.Pi), "Procesos": Procesos, "Ajustes": Ajustes} {
		b.clic(que)
		if b.a.pantalla != a {
			t.Errorf("«%s» lleva a %+v", que, b.a.pantalla)
		}
		b.tecla(key.NameEscape)
		if b.a.pantalla != Principal {
			t.Fatalf("Esc no regresa de %+v", b.a.pantalla)
		}
		b.clic(que)
		b.clic("Volver")
		if b.a.pantalla != Principal {
			t.Fatalf("Volver no regresa de %+v", b.a.pantalla)
		}
	}
}

func TestConTeclado(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.recibir(ejemplo(), nil)
	vistos := map[Pantalla]bool{}
	for i := range 30 {
		for range i + 1 {
			b.r.MoveFocus(key.FocusForward)
			b.r.RevealFocus(image.Rectangle{Max: b.tamano}) // como hace la ventana de Gio
			b.dibujar()
		}
		b.tecla(key.NameReturn)
		vistos[b.a.pantalla] = true
		b.a.Ir(Principal)
		b.dibujar()
		b.r.Source().Execute(key.FocusCmd{})
		b.dibujar()
	}
	for _, x := range []Pantalla{Procesos, Ajustes, Detalle(formato.Pi), Detalle("revistas-hd"), Detalle("tickets")} {
		if !vistos[x] {
			t.Errorf("con el teclado no se llega a %+v", x)
		}
	}
	if len(b.a.abiertas) == 0 {
		t.Error("con el teclado no se abren las partes")
	}
}

func TestAvisosYSinConexion(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	e := ejemplo()
	*e.VoltajeBajo, *e.Temperatura.CPU, *e.RAM.DisponibleKB, e.InventarioS = true, 82.4, 900000, nil
	b.recibir(e, nil)
	b.seVe("⚠ Voltaje bajo: revisa la fuente de la Pi", "⚠ La CPU está a 82 °C", "⚠ Queda menos del 20 % de la RAM", "⚠ La lista de proyectos puede estar desactualizada")
	b.ordenado("avisos")
	for range 3 {
		b.ahora = b.ahora.Add(50 * time.Second)
		b.recibir(nil, errors.New("la Pi no contesta en 100.64.0.1:8140; revisa que esté encendida y que Tailscale permita ese puerto"))
	}
	b.seVe("Sin conexión · datos de hace 2 min", "La Pi no contesta en 100.64.0.1:8140; revisa que esté encendida y que Tailscale permita ese puerto", "190 MB")
	b.ordenado("sin conexión")

	// En la ventana más angosta la explicación pasa al segundo renglón, sin cortarse.
	b.tamano = image.Pt(480, 400)
	b.dibujar()
	r, _ := b.busca("La Pi no contesta en 100.64.0.1:8140; revisa que esté encendida y que Tailscale permita ese puerto")
	if r.Dy() < 30 {
		t.Errorf("la explicación mide %d de alto: quedó en un renglón", r.Dy())
	}
	b.ordenado("sin conexión, angosta")
}

func TestPrimeraVez(t *testing.T) {
	b := nuevoBanco(t, "")
	b.dibujar()
	if b.a.pantalla != Ajustes {
		t.Fatalf("abre en %+v", b.a.pantalla)
	}
	b.noSeVe("Volver")
	b.tecla(key.NameEscape)
	if b.a.pantalla != Ajustes {
		t.Error("sin dirección no hay a dónde regresar")
	}
	b.ordenado("primera vez")

	b.a.direccion.SetText("100.64.0")
	b.clic("Guardar")
	b.seVe("⚠ La dirección IP está incompleta o mal escrita")
	if _, err := os.Stat(b.ruta); err == nil || b.a.pantalla != Ajustes {
		t.Error("guardó una dirección mala")
	}
	b.a.direccion.SetText(" 100.64.0.1 ")
	b.clic("Guardar")
	if c, err := LeerConfig(b.ruta); err != nil || c.Direccion != "100.64.0.1:8140" || b.a.pantalla != Principal {
		t.Errorf("%+v, %v, %+v", c, err, b.a.pantalla)
	}
	b.seVe("Conectando…")
}

func TestAjustes(t *testing.T) {
	b := nuevoBanco(t, "100.64.0.1:8140")
	b.recibir(ejemplo(), nil)
	b.clic("Ajustes")
	b.seVe("Volver", "El agente es la versión 0.1.0 (go) y corre en pi-de-prueba")
	b.ordenado("ajustes")
	for nombre, tema := range map[string]string{"Oscuro": TemaOscuro, "Claro": TemaClaro, "Como Windows": TemaWindows} {
		b.clic(nombre)
		if c, _ := LeerConfig(b.ruta); c.Tema != tema || c.Direccion != "100.64.0.1:8140" {
			t.Errorf("%s guarda %+v", nombre, c)
		}
	}
	b.clic("Oscuro")
	if !b.a.Oscuro() {
		t.Error("no cambió a oscuro")
	}
	b.clic("Como Windows")
	b.a.oscuroWindows = true
	if !b.a.Oscuro() {
		t.Error("no sigue a Windows")
	}
	// Con otra dirección se empieza de nuevo: no se mezclan datos de dos equipos.
	b.a.direccion.SetText("100.64.0.2:8141")
	b.clic("Guardar")
	b.seVe("Conectando…")
	b.noSeVe("190 MB")
}

// Si no se puede guardar, la ventana sigue y lo dice.
func TestNoSePuedeGuardar(t *testing.T) {
	b := nuevoBanco(t, "")
	os.Mkdir(b.ruta, 0o755)
	b.dibujar()
	b.a.direccion.SetText("100.64.0.1")
	b.clic("Guardar")
	b.a.Ir(Ajustes)
	b.dibujar()
	if s := b.todo(); !strings.Contains(s, "⚠ No se pudo guardar la configuración") {
		t.Error(s)
	}
	if b.a.cliente == nil {
		t.Error("debe conectarse aunque no se guarde")
	}
}

// Ventana angosta, muchos proyectos y nombres largos: nada se encima ni se sale.
func TestTamanos(t *testing.T) {
	for _, tamano := range []image.Point{{480, 400}, {900, 640}, {1600, 1000}} {
		for _, escala := range []float32{1, 1.5, 3} {
			for nombre, e := range map[string]*formato.Estado{"ejemplo": ejemplo(), "muchos": muchos(), "nulos": nulos()} {
				b := nuevoBanco(t, "100.64.0.1:8140")
				b.tamano, b.escala = image.Pt(int(float32(tamano.X)*escala), int(float32(tamano.Y)*escala)), escala
				b.recibir(e, nil)
				b.clic("Ver las partes de " + ordenados(e)[0].Nombre)
				b.ordenado(nombre + " " + tamano.String())
				b.a.Ir(Ajustes)
				b.dibujar()
				b.ordenado("ajustes " + tamano.String())
			}
		}
	}
}

// Sin conexión los datos se ven apagados, pero se siguen leyendo.
func TestDatosAtenuadosSeLeen(t *testing.T) {
	luz := func(c color.NRGBA) float64 {
		canal := func(v uint8) float64 {
			f := float64(v) / 255
			if f <= 0.04045 {
				return f / 12.92
			}
			return math.Pow((f+0.055)/1.055, 2.4)
		}
		return 0.2126*canal(c.R) + 0.7152*canal(c.G) + 0.0722*canal(c.B)
	}
	contraste := func(a, b float64) float64 { return (max(a, b) + 0.05) / (min(a, b) + 0.05) }
	for nombre, p := range map[string]paleta{"claro": claro, "oscuro": oscuro} {
		fondo := luz(p.fondo)
		for que, c := range map[string]color.NRGBA{"texto": p.texto, "secundario": p.secundario, "aviso": p.aviso} {
			// Gio mezcla con la luz, no con el valor del color.
			f := float64(p.atenuado)
			if da := contraste(luz(c)*f+fondo*(1-f), fondo); da < 3 {
				t.Errorf("%s: el contraste de %s es %.1f, debe ser al menos 3", nombre, que, da)
			}
		}
		if p.atenuado > 0.85 {
			t.Errorf("%s: casi no se nota que está atenuado", nombre)
		}
	}
}
