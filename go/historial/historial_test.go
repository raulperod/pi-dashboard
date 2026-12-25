package historial

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"pidashboard/casos"
	"pidashboard/formato"
)

const hora = 1798086874 // minuto 29968114, 24 de diciembre de 2026 en UTC
const minuto = hora / 60

func recorrer[E any](t *testing.T, archivo, seccion string, f func(t *testing.T, e E, esperado json.RawMessage)) {
	t.Helper()
	pruebas, err := casos.Seccion(archivo, seccion)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pruebas {
		t.Run(p.Nombre, func(t *testing.T) {
			var e E
			if err := json.Unmarshal(p.Entrada, &e); err != nil {
				t.Fatal(err)
			}
			f(t, e, p.Esperado)
		})
	}
}

func comparar(t *testing.T, esperado json.RawMessage, real any) {
	t.Helper()
	for _, f := range casos.Comparar(esperado, real) {
		t.Error(f)
	}
}

// Un registro como lo escriben los casos.
type registroJSON struct {
	Minuto    uint32   `json:"minuto"`
	Entidad   uint16   `json:"entidad"`
	Temp      *float64 `json:"temp_c"`
	CPU       *float64 `json:"cpu_pct"`
	CPUMax    *float64 `json:"cpu_max_pct"`
	RAM       *int64   `json:"ram_kb"`
	RAMMax    *int64   `json:"ram_max_kb"`
	Lecturas  uint16   `json:"lecturas"`
	DesdeMin  uint32   `json:"desde_min"`
	Repetidos uint32   `json:"minutos"`
}

func entero(v *float64, por float64) *int {
	if v == nil {
		return nil
	}
	n := int(math.Round(*v * por))
	return &n
}

func (r registroJSON) registro() Registro {
	return Registro{Minuto: r.Minuto, Entidad: r.Entidad, Temp: corto(entero(r.Temp, 10)), CPU: corto(entero(r.CPU, 100)),
		CPUMax: corto(entero(r.CPUMax, 100)), RAM: largo(r.RAM), RAMMax: largo(r.RAMMax), Lecturas: r.Lecturas}
}

func bytesDe(t *testing.T, texto string) []byte {
	t.Helper()
	b, err := hex.DecodeString(strings.ReplaceAll(texto, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRegistro(t *testing.T) {
	recorrer(t, "historial", "registro", func(t *testing.T, e registroJSON, esperado json.RawMessage) {
		var texto string
		json.Unmarshal(esperado, &texto)
		b := [Tamano]byte(bytesDe(t, texto))
		if da := e.registro().Codificar(); da != b {
			t.Errorf("escribe % x, debe escribir % x", da, b)
		}
		if da := Decodificar(b); da != e.registro() {
			t.Errorf("lee %+v, debe leer %+v", da, e.registro())
		}
	})
}

func TestMinuto(t *testing.T) {
	type entrada struct {
		Minuto   int64          `json:"minuto"`
		Entidad  int            `json:"entidad"`
		Lecturas []registroJSON `json:"lecturas"`
	}
	recorrer(t, "historial", "minuto", func(t *testing.T, e entrada, esperado json.RawMessage) {
		var texto string
		json.Unmarshal(esperado, &texto)
		h, _ := Abrir("", hora)
		h.Orden("uno")
		h.Orden("dos")
		for i, l := range e.Lecturas {
			h.Anotar(e.Minuto*60+int64(i)*2, entero(l.Temp, 10), []Muestra{{ID: "dos", CPU: entero(l.CPU, 100), RAM: l.RAM}})
		}
		if len(h.memoria) != 0 {
			t.Fatal("el minuto se cerró antes de tiempo")
		}
		h.Anotar((e.Minuto+1)*60, nil, nil)
		if len(h.memoria) != 1 {
			t.Fatalf("hay %d registros", len(h.memoria))
		}
		if da := h.memoria[0].Codificar(); da != [Tamano]byte(bytesDe(t, texto)) {
			t.Errorf("guarda % x, debe guardar %s", da, texto)
		}
	})
}

func TestArchivoCortado(t *testing.T) {
	type salida struct {
		Bytes   int64    `json:"bytes"`
		Minutos []uint32 `json:"minutos"`
	}
	recorrer(t, "historial", "archivo", func(t *testing.T, contenido string, esperado json.RawMessage) {
		d := t.TempDir()
		ruta := filepath.Join(d, "2026-12-24.bin")
		os.WriteFile(filepath.Join(d, "entidades.txt"), []byte("_pi\nrevistas-hd\n"), 0o644)
		os.WriteFile(ruta, bytesDe(t, contenido), 0o644)
		h, err := Abrir(d, hora)
		if err != nil {
			t.Fatal(err)
		}
		s := salida{Minutos: []uint32{}}
		for _, r := range h.memoria {
			s.Minutos = append(s.Minutos, r.Minuto)
		}
		i, _ := os.Stat(ruta)
		s.Bytes = i.Size()
		comparar(t, esperado, s)

		// Lo que se escribe después queda alineado.
		h.Agregar("revistas-hd", Registro{Minuto: minuto, CPU: 7, Lecturas: 1})
		if err := h.Guardar(); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(ruta)
		if int64(len(b)) != s.Bytes+Tamano || Decodificar([Tamano]byte(b[len(b)-Tamano:])).CPU != 7 {
			t.Errorf("quedaron %d bytes", len(b))
		}
	})
}

func TestConsulta(t *testing.T) {
	type entrada struct {
		Entidades []string       `json:"entidades"`
		Registros []registroJSON `json:"registros"`
		Consulta  string         `json:"consulta"`
	}
	recorrer(t, "historial", "consulta", func(t *testing.T, e entrada, esperado json.RawMessage) {
		q, _ := url.ParseQuery(e.Consulta)
		desde, err1 := strconv.ParseInt(q.Get("desde"), 10, 64)
		hasta, err2 := strconv.ParseInt(q.Get("hasta"), 10, 64)
		if err1 != nil || err2 != nil || !q.Has("entidad") {
			t.Skip("esto lo revisa el servidor")
		}
		// Igual en memoria que con todo ya guardado en archivos viejos.
		for _, carpeta := range []string{"", t.TempDir()} {
			h, _ := Abrir(carpeta, hora)
			for _, id := range e.Entidades {
				h.Orden(id)
			}
			for _, r := range e.Registros {
				for m := range r.Repetidos {
					uno := r.registro()
					uno.Minuto = r.DesdeMin + m
					h.Agregar(e.Entidades[r.Entidad], uno)
				}
			}
			if carpeta != "" {
				if err := h.Guardar(); err != nil {
					t.Fatal(err)
				}
				h, _ = Abrir(carpeta, hora+20*86400) // ya salieron de la memoria
				if len(h.memoria) != 0 {
					t.Fatalf("quedaron %d registros en memoria", len(h.memoria))
				}
			}
			comparar(t, esperado, respuesta(h.Consultar(q.Get("entidad"), desde, hasta)))
		}
	})
}

// respuesta agrega lo que los casos revisan además del JSON.
func respuesta(r formato.Historial, err error) map[string]any {
	switch {
	case errors.Is(err, ErrRango):
		return map[string]any{"codigo": 400}
	case errors.Is(err, ErrEntidad):
		return map[string]any{"codigo": 404}
	case err != nil:
		return map[string]any{"codigo": 500}
	}
	m := map[string]any{"codigo": 200, "desde": r.Desde, "hasta": r.Hasta, "paso_min": r.PasoMin, "puntos": r.Puntos, "cantidad": len(r.Puntos)}
	if n := len(r.Puntos); n > 0 {
		m["primero"], m["ultimo"] = r.Puntos[0], r.Puntos[n-1]
	}
	return m
}

func agregarSeries(h *Historial, series []casos.Serie) {
	for _, s := range series {
		cpu, ram := corto(entero(&s.CPUMax, 100)), uint32(s.RAMMaxKB)
		for m := range s.Minutos {
			h.Agregar(s.Entidad, Registro{Minuto: uint32(s.DesdeMin + m), Temp: 500, CPU: cpu, CPUMax: cpu, RAM: ram, RAMMax: ram, Lecturas: 30})
		}
	}
}

func TestCapacidad(t *testing.T) {
	type entrada struct {
		Hora         int64         `json:"hora"`
		TotalKB      int64         `json:"total_kb"`
		DisponibleKB int64         `json:"disponible_kb"`
		Historial    []casos.Serie `json:"historial"`
	}
	recorrer(t, "capacidad", "casos", func(t *testing.T, e entrada, esperado json.RawMessage) {
		h, _ := Abrir("", e.Hora)
		agregarSeries(h, e.Historial)
		comparar(t, esperado, h.Capacidad(&e.TotalKB, &e.DisponibleKB, e.Hora))
	})
	t.Run("sin memoria total", func(t *testing.T) {
		h, _ := Abrir("", hora)
		if c := h.Capacidad(nil, nil, hora); c.ReservaKB != nil || c.LibreAhoraKB != nil || c.Caben != nil {
			t.Errorf("%+v", c)
		}
	})
	t.Run("se actualiza al cerrar un minuto", func(t *testing.T) {
		h, _ := Abrir("", hora)
		total, disponible, ram := int64(8000000), int64(6000000), int64(3000000)
		h.Capacidad(&total, &disponible, hora)
		h.Anotar(hora, nil, []Muestra{{ID: formato.Pi, RAM: &ram}})
		h.Anotar(hora+60, nil, nil)
		if c := h.Capacidad(&total, &disponible, hora+60); c.PicoKB == nil || *c.PicoKB != ram {
			t.Errorf("%+v", c)
		}
	})
}

func p[T any](v T) *T { return &v }

// llenar anota 10 minutos de dos entidades a partir de la hora.
func llenar(h *Historial, desde int64) {
	for s := int64(0); s < 600; s += 2 {
		h.Anotar(desde+s, p(500), []Muestra{{ID: formato.Pi, CPU: p(200), RAM: p(int64(1400000))}, {ID: "revistas-hd", CPU: p(int(s % 7)), RAM: p(200000 + s)}})
	}
	h.Anotar(desde+600, nil, nil)
}

func TestGuardarYAbrir(t *testing.T) {
	d := t.TempDir()
	h, err := Abrir(d, hora)
	if err != nil {
		t.Fatal(err)
	}
	const inicio = 1798156500 // 24 de diciembre, 23:55 UTC: cruza la medianoche
	llenar(h, inicio)
	antes, _ := h.Consultar("revistas-hd", inicio, inicio+600)
	if len(antes.Puntos) != 10 {
		t.Fatalf("hay %d puntos sin guardar", len(antes.Puntos))
	}
	if err := h.Guardar(); err != nil {
		t.Fatal(err)
	}
	if err := h.Guardar(); err != nil { // no repite nada
		t.Fatal(err)
	}
	for nombre, debe := range map[string]int64{"2026-12-24.bin": 5 * 2 * Tamano, "2026-12-25.bin": 5 * 2 * Tamano} {
		if i, err := os.Stat(filepath.Join(d, nombre)); err != nil || i.Size() != debe {
			t.Errorf("%s: %v, debe medir %d", nombre, i, debe)
		}
	}
	otra, err := Abrir(d, inicio+600)
	if err != nil {
		t.Fatal(err)
	}
	despues, _ := otra.Consultar("revistas-hd", inicio, inicio+600)
	if !reflect.DeepEqual(antes, despues) {
		t.Errorf("antes %+v\ndespués %+v", antes, despues)
	}
	if otra.Orden("revistas-hd") != 1 || otra.Orden("nuevo") != 2 {
		t.Error("cambió el orden")
	}
	if ids := otra.ConRegistros(inicio + 600); !reflect.DeepEqual(ids, []string{"revistas-hd"}) {
		t.Errorf("con registros: %v", ids)
	}
	if ids := otra.ConRegistros(inicio + 31*86400); len(ids) != 0 {
		t.Errorf("después de 30 días quedan %v", ids)
	}
}

// Solo borra lo suyo.
func TestBorrarViejos(t *testing.T) {
	d := t.TempDir()
	for _, n := range []string{"2026-11-23.bin", "notas.bin", "2020-01-01.txt"} {
		os.WriteFile(filepath.Join(d, n), nil, 0o644)
	}
	h, _ := Abrir(d, hora)
	anotarMinutos(t, h, hora, 70)
	if da := enCarpeta(t, d); da != "2026-12-24 notas" {
		t.Errorf("quedan %s", da)
	}
	if _, err := os.Stat(filepath.Join(d, "2020-01-01.txt")); err != nil {
		t.Error("borró un archivo que no es suyo")
	}
}

func TestEntidadesAMedias(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "entidades.txt"), []byte("_pi\nrevistas-hd\ncursos-a"), 0o644)
	h, err := Abrir(d, hora)
	if err != nil {
		t.Fatal(err)
	}
	if n := h.Orden("podcast"); n != 2 {
		t.Errorf("podcast es el %d", n)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "entidades.txt")); string(b) != "_pi\nrevistas-hd\npodcast\n" {
		t.Errorf("quedó %q", b)
	}
}

// Si no se conoce el orden guardado, escribir mezclaría los datos de los proyectos.
func TestEntidadesIlegible(t *testing.T) {
	d := t.TempDir()
	ruta := filepath.Join(d, "entidades.txt")
	os.Mkdir(ruta, 0o755)
	h, err := Abrir(d, hora)
	if err == nil {
		t.Fatal("debió dar error")
	}
	const antes = "_pi\ncursos-aula\nrevistas-hd\n"
	os.Remove(ruta)
	os.WriteFile(ruta, []byte(antes), 0o644)
	llenar(h, minuto*60)
	if h.Guardar() == nil {
		t.Error("no dijo que no está guardando")
	}
	if b, _ := os.ReadFile(ruta); string(b) != antes {
		t.Errorf("cambió el archivo: %q", b)
	}
	if bin, _ := filepath.Glob(filepath.Join(d, "*.bin")); len(bin) != 0 {
		t.Errorf("escribió %v", bin)
	}
	if r, err := h.Consultar("revistas-hd", minuto*60, minuto*60+600); err != nil || len(r.Puntos) != 10 {
		t.Errorf("%d puntos, %v", len(r.Puntos), err)
	}
}

func TestNoSePuedeEscribir(t *testing.T) {
	d := t.TempDir()
	h, err := Abrir(d, hora)
	if err != nil {
		t.Fatal(err)
	}
	h.Orden("revistas-hd")
	// Una carpeta con el nombre del archivo del día impide escribirlo.
	estorbo := filepath.Join(d, "2026-12-24.bin")
	os.Mkdir(estorbo, 0o755)
	llenar(h, hora)
	if h.Guardar() == nil {
		t.Fatal("debió dar error")
	}
	if r, err := h.Consultar(formato.Pi, hora, hora+600); err != nil || len(r.Puntos) != 10 {
		t.Errorf("la consulta debe seguir: %d puntos, %v", len(r.Puntos), err)
	}
	os.Remove(estorbo)
	if err := h.Guardar(); err != nil {
		t.Fatal(err)
	}
	if i, _ := os.Stat(estorbo); i.Size() != 10*2*Tamano {
		t.Errorf("guardó %d bytes", i.Size())
	}

	// Nunca acumula más de un día sin escribir.
	os.Remove(estorbo)
	os.Mkdir(estorbo, 0o755)
	for m := range uint32(3000) {
		h.Agregar(formato.Pi, Registro{Minuto: minuto + m, Lecturas: 1})
	}
	if len(h.pendientes) > 1441 {
		t.Errorf("hay %d registros pendientes", len(h.pendientes))
	}

	// Sin carpeta posible trabaja en memoria y lo dice.
	archivo := filepath.Join(t.TempDir(), "x")
	os.WriteFile(archivo, nil, 0o644)
	h, err = Abrir(filepath.Join(archivo, "sub"), hora)
	if err == nil || h == nil {
		t.Fatalf("debe dar error y un historial que sirva: %v, %v", h, err)
	}
	llenar(h, hora)
	if r, err := h.Consultar(formato.Pi, hora, hora+600); err != nil || len(r.Puntos) != 10 {
		t.Errorf("%d puntos, %v", len(r.Puntos), err)
	}
}

func TestHoraQueRetrocede(t *testing.T) {
	const inicio = minuto * 60
	h, _ := Abrir(t.TempDir(), hora)
	llenar(h, inicio)
	llenar(h, inicio-3600)
	if err := h.Guardar(); err != nil {
		t.Fatal(err)
	}
	r, err := h.Consultar(formato.Pi, inicio-3600, inicio+600)
	if err != nil || len(r.Puntos) != 20 {
		t.Errorf("%d puntos, %v", len(r.Puntos), err)
	}
	total, disponible := int64(8000000), int64(6000000)
	if c := h.Capacidad(&total, &disponible, hora-7200); c.DiasMedidos < 0 {
		t.Errorf("%d días", c.DiasMedidos)
	}
}

func TestRangosRaros(t *testing.T) {
	h, _ := Abrir("", hora)
	for _, r := range [][2]int64{{-5, 100}, {0, math.MaxInt64}, {math.MinInt64, math.MaxInt64}} {
		if _, err := h.Consultar(formato.Pi, r[0], r[1]); !errors.Is(err, ErrRango) {
			t.Errorf("%v da %v", r, err)
		}
	}
}

func enCarpeta(t *testing.T, d string) string {
	t.Helper()
	v, err := filepath.Glob(filepath.Join(d, "*.bin"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range v {
		v[i] = strings.TrimSuffix(filepath.Base(v[i]), ".bin")
	}
	return strings.Join(v, " ")
}

// anotarMinutos anota n minutos seguidos de _pi y guarda.
func anotarMinutos(t *testing.T, h *Historial, desde int64, n int) {
	t.Helper()
	cpu, ram := 200, int64(1400000)
	for i := range n + 1 { // el último solo cierra el anterior
		h.Anotar(desde+int64(i)*60, nil, []Muestra{{ID: formato.Pi, CPU: &cpu, RAM: &ram}})
		if i%720 == 0 {
			if err := h.Guardar(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := h.Guardar(); err != nil {
		t.Fatal(err)
	}
}

// Los días viejos se borran cuando la fecha ya se sostuvo una hora, no antes.
func TestBorrarEsperaUnaHora(t *testing.T) {
	const viejos, quedan = "2026-11-23 2026-11-24 2026-12-24", "2026-11-24 2026-12-24"
	d := t.TempDir()
	for _, n := range strings.Fields(viejos) {
		os.WriteFile(filepath.Join(d, n+".bin"), nil, 0o644)
	}
	h, err := Abrir(d, hora)
	if err != nil {
		t.Fatal(err)
	}
	anotarMinutos(t, h, hora, 58)
	if da := enCarpeta(t, d); da != viejos {
		t.Errorf("antes de una hora quedan %s", da)
	}
	anotarMinutos(t, h, hora+60*60, 5)
	if da := enCarpeta(t, d); da != quedan {
		t.Errorf("después de una hora quedan %s", da)
	}
}

// Un reloj que se adelanta un rato y regresa no borra nada ni vacía la memoria.
func TestRelojQueSeAdelanta(t *testing.T) {
	d := t.TempDir()
	const inicio = hora - 10*86400
	h, _ := Abrir(d, inicio)
	anotarMinutos(t, h, inicio, 10*1440)
	total, disponible := int64(8000000), int64(6000000)
	antes, dias := h.Capacidad(&total, &disponible, hora), enCarpeta(t, d)
	if antes.DiasMedidos != 7 || len(strings.Fields(dias)) != 11 {
		t.Fatalf("%d días medidos y %s", antes.DiasMedidos, dias)
	}
	enMemoria := len(h.memoria)

	anotarMinutos(t, h, hora+60*86400, 30)
	anotarMinutos(t, h, hora+60, 5)
	if da := enCarpeta(t, d); da != dias+" 2027-02-22" {
		t.Errorf("quedan %s", da)
	}
	if len(h.memoria) < enMemoria {
		t.Errorf("la memoria pasó de %d a %d registros", enMemoria, len(h.memoria))
	}
	if da := h.Capacidad(&total, &disponible, hora+360); da.DiasMedidos != 7 || da.PicoKB == nil || *da.PicoKB != *antes.PicoKB {
		t.Errorf("la capacidad cambió a %+v", da)
	}

	// Arrancar con el reloj adelantado tampoco borra.
	if _, err := Abrir(d, hora+90*86400); err != nil {
		t.Fatal(err)
	}
	if da := enCarpeta(t, d); da != dias+" 2027-02-22" {
		t.Errorf("al arrancar quedan %s", da)
	}
}

// Un registro que no es del día de su archivo está dañado: no cuenta.
func TestRegistroDeOtroDia(t *testing.T) {
	d := t.TempDir()
	const inicio = hora - 10*86400
	h, _ := Abrir(d, inicio)
	anotarMinutos(t, h, inicio, 10*1440)
	dias := enCarpeta(t, d)
	ruta := filepath.Join(d, "2026-12-20.bin")
	b, _ := os.ReadFile(ruta)
	b[2] ^= 0x10                             // un bit: 728 días adelante
	b = append(b, make([]byte, 5*Tamano)...) // un bloque en ceros
	os.WriteFile(ruta, b, 0o644)

	h, err := Abrir(d, hora)
	if err != nil {
		t.Fatal(err)
	}
	anotarMinutos(t, h, hora, 70)
	if da := enCarpeta(t, d); da != dias {
		t.Errorf("quedan %s, había %s", da, dias)
	}
	total, disponible := int64(8000000), int64(6000000)
	if c := h.Capacidad(&total, &disponible, hora+70*60); c.DiasMedidos != 7 {
		t.Errorf("%d días medidos", c.DiasMedidos)
	}
	r, err := h.Consultar(formato.Pi, hora-5*86400, hora)
	if err != nil || len(r.Puntos) != 655 { // 7201 minutos, de 11 en 11 y sin huecos
		t.Errorf("%d puntos, %v", len(r.Puntos), err)
	}
}

// El agente escribe cada error una sola vez, así que el texto no debe cambiar solo.
func TestErrorEstable(t *testing.T) {
	d := t.TempDir()
	const inicio = 1798156500 // cruza la medianoche
	h, _ := Abrir(d, inicio)
	h.Orden("revistas-hd")
	llenar(h, inicio)
	os.Mkdir(filepath.Join(d, "2026-12-24.bin"), 0o755)
	os.Mkdir(filepath.Join(d, "2026-12-25.bin"), 0o755)
	primero := h.Guardar()
	for range 40 {
		if err := h.Guardar(); primero == nil || err == nil || err.Error() != primero.Error() {
			t.Fatalf("primero %v\nluego %v", primero, err)
		}
	}
}
