package ventana

import (
	"encoding/json"
	"testing"

	"pidashboard/casos"
	"pidashboard/formato"
)

func revisarTextos[E any](t *testing.T, seccion string, f func(E) string) {
	t.Helper()
	pruebas, err := casos.Seccion("textos", seccion)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pruebas {
		var e E
		var debe string
		if json.Unmarshal(p.Entrada, &e) != nil || json.Unmarshal(p.Esperado, &debe) != nil {
			t.Fatalf("%s: no se entiende %s", seccion, p.Entrada)
		}
		if da := f(e); da != debe {
			t.Errorf("%s de %s: %q, debe ser %q", seccion, p.Entrada, da, debe)
		}
	}
}

func TestTextos(t *testing.T) {
	revisarTextos(t, "porcentaje", Porcentaje)
	revisarTextos(t, "kb", KB)
	revisarTextos(t, "temperatura", Temperatura)
	revisarTextos(t, "velocidad", Velocidad)
	revisarTextos(t, "encendido", Encendido)
	revisarTextos(t, "caben", Caben)
}

func TestAvisos(t *testing.T) {
	pruebas, err := casos.Seccion("ventana", "avisos")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pruebas {
		var e formato.Estado
		if err := json.Unmarshal(p.Entrada, &e); err != nil {
			t.Fatal(err)
		}
		for _, f := range casos.Comparar(p.Esperado, Avisos(&e)) {
			t.Errorf("%s: %s", p.Nombre, f)
		}
	}
}

func TestHaceCuanto(t *testing.T) {
	for s, debe := range map[int64]string{-3: "hace 0 s", 0: "hace 0 s", 59: "hace 59 s", 60: "hace 1 min", 3599: "hace 59 min", 3600: "hace 1 h", 86399: "hace 23 h", 86400: "hace 1 d", 200000: "hace 2 d"} {
		if da := HaceCuanto(s); da != debe {
			t.Errorf("%d: %q, debe ser %q", s, da, debe)
		}
	}
}
