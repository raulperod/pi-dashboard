package casos

import (
	"strings"
	"testing"
)

func buscar(t *testing.T, nombre string) Caso {
	t.Helper()
	todos, err := Estado()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range todos {
		if c.Nombre == nombre {
			return c
		}
	}
	t.Fatalf("no está el caso %s", nombre)
	return Caso{}
}

func TestEstado(t *testing.T) {
	todos, err := Estado()
	if err != nil {
		t.Fatal(err)
	}
	if len(todos) != 46 {
		t.Errorf("hay %d casos", len(todos))
	}

	c := buscar(t, "respaldo-ya-empezado")
	if len(c.Lecturas) != 3 || !c.Lecturas[0].Consulta || c.Lecturas[1].Consulta || !c.Lecturas[2].Consulta {
		t.Fatalf("lecturas: %+v", c.Lecturas)
	}
	if c.Lecturas[1].MS != 8000 || c.Lecturas[2].Hora != 1798086882 {
		t.Errorf("tiempos: %d y %d", c.Lecturas[1].MS, c.Lecturas[2].Hora)
	}
	// La lectura de en medio parte de «antes»: trae sus contadores y los de comun.
	for _, ruta := range []string{"/proc/stat", "/proc/meminfo", "/sys/fs/cgroup/system.slice/revistas-hd-respaldo.service/cpu.stat"} {
		if c.Lecturas[1].Archivos[ruta] == "" {
			t.Errorf("falta %s en la lectura de en medio", ruta)
		}
	}
	if len(c.Historial) != 2 || c.Historial[0].Entidad != "_pi" || c.Historial[0].Minutos != 11000 {
		t.Errorf("historial: %+v", c.Historial)
	}

	if n := len(buscar(t, "primera-lectura").Lecturas); n != 1 {
		t.Errorf("primera-lectura tiene %d lecturas", n)
	}
}

func TestArchivos(t *testing.T) {
	const ruta = "/run/pi-dashboard/inventario.json"
	ultima := func(nombre string) Lectura {
		c := buscar(t, nombre)
		return c.Lecturas[len(c.Lecturas)-1]
	}
	if s := ultima("normal").Archivos[ruta]; !strings.HasPrefix(s, "{") || !strings.Contains(s, "1798086870") {
		t.Errorf("un archivo escrito como JSON debe llegar como texto: %.60s", s)
	}
	if s := ultima("docker-sin-responder").Archivos[ruta]; !strings.Contains(s, `"contenedores": null`) {
		t.Errorf("un archivo escrito como texto debe llegar igual: %.60s", s)
	}
	if _, hay := ultima("sin-inventario").Archivos[ruta]; hay {
		t.Error("null no borró el archivo")
	}
	if ultima("systemctl-nunca-contesta").Systemctl != nil || ultima("normal").Systemctl == nil {
		t.Error("un systemctl que no contesta debe quedar en nil")
	}
	if d := ultima("normal").Discos; len(d) != 3 || d[0].LibreKB != 170000000 {
		t.Errorf("discos: %+v", d)
	}
}

func TestSeccion(t *testing.T) {
	p, err := Seccion("textos", "kb")
	if err != nil || len(p) != 13 || string(p[0].Entrada) != "null" {
		t.Fatalf("%d pruebas, %v", len(p), err)
	}
	if _, err := Seccion("textos", "peso"); err == nil {
		t.Error("una sección que no existe debe dar error")
	}
}

func TestComparar(t *testing.T) {
	type par struct {
		A *int    `json:"a"`
		B float64 `json:"b"`
	}
	cero := 0
	for _, c := range []struct {
		nombre         string
		esperado, real any
		fallas         int
	}{
		{"2 y 2.0", map[string]any{"b": 2.0}, par{B: 2}, 0},
		{"una llave que sobra", map[string]any{}, par{}, 0},
		{"una llave que falta", map[string]any{"c": 1}, par{}, 1},
		{"null contra cero", map[string]any{"a": nil}, par{A: &cero}, 1},
		{"cero contra null", map[string]any{"a": 0}, par{}, 1},
		{"null contra null", map[string]any{"a": nil}, par{}, 0},
		{"listas de otro largo", []int{1, 2}, []int{1, 2, 3}, 1},
		{"dos elementos distintos", []int{1, 2, 3}, []int{0, 2, 4}, 2},
		{"falso no es cero", false, 0, 1},
	} {
		if f := Comparar(c.esperado, c.real); len(f) != c.fallas {
			t.Errorf("%s: %q", c.nombre, f)
		}
	}
	f := Comparar(map[string]any{"p": []any{map[string]any{"b": 1}}}, map[string]any{"p": []par{{B: 3}}})
	if len(f) != 1 || f[0] != "p[0].b: debe ser 1 y es 3" {
		t.Errorf("%q", f)
	}
}
