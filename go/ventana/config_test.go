package ventana

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfig(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "PiDashboard", "go.json")
	if c, err := LeerConfig(ruta); err != nil || c != (Config{Tema: TemaWindows}) {
		t.Errorf("sin archivo: %+v, %v", c, err)
	}
	quiero := Config{Direccion: "100.64.0.1:8140", Tema: TemaOscuro}
	if err := quiero.Guardar(ruta); err != nil {
		t.Fatal(err)
	}
	if c, err := LeerConfig(ruta); err != nil || c != quiero {
		t.Errorf("%+v, %v", c, err)
	}
	if archivos, _ := os.ReadDir(filepath.Dir(ruta)); len(archivos) != 1 {
		t.Errorf("quedaron %v", archivos)
	}
	for _, malo := range []string{"", "{", "[]", `{"direccion":5}`} {
		os.WriteFile(ruta, []byte(malo), 0o644)
		if c, err := LeerConfig(ruta); err == nil || c != (Config{Tema: TemaWindows}) {
			t.Errorf("con %q: %+v, %v", malo, c, err)
		}
	}
	// Alguien la editó a mano: lo que no sirve se ignora.
	os.WriteFile(ruta, []byte(`{"direccion":"http://x/y z","tema":"morado"}`), 0o644)
	if c, err := LeerConfig(ruta); err != nil || c != (Config{Tema: TemaWindows}) {
		t.Errorf("%+v, %v", c, err)
	}
	// Donde no se puede escribir, lo dice.
	if err := quiero.Guardar(filepath.Join(ruta, "otra", "go.json")); err == nil {
		t.Error("debió dar error")
	}
}

func TestDireccion(t *testing.T) {
	for escrito, debe := range map[string]string{
		"100.64.0.1": "100.64.0.1:8140", " 100.64.0.1:9000 ": "100.64.0.1:9000", "raspberry": "raspberry:8140", "pi.red.ts.net:8141": "pi.red.ts.net:8141",
		"http://100.64.0.1:8140": "100.64.0.1:8140", "http://100.64.0.1/": "100.64.0.1:8140", "fd7a:115c:a1e0::1": "[fd7a:115c:a1e0::1]:8140", "[::1]:8140": "[::1]:8140",
	} {
		if da, err := Direccion(escrito); err != nil || da != debe {
			t.Errorf("%q: %q, %v", escrito, da, err)
		}
	}
	for _, malo := range []string{"", "  ", "mi pi", "http://100.64.0.1/estado", "https://100.64.0.1", "100.64.0", "300.1.1.1", "100.64.0.1:", "100.64.0.1:0", "100.64.0.1:99999", "100.64.0.1:abc", ":8140", "usuario@pi", "-pi", "ñandú"} {
		if da, err := Direccion(malo); err == nil || da != "" {
			t.Errorf("%q: %q", malo, da)
		}
	}
}
