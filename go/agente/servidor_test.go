package agente

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pidashboard/casos"
	"pidashboard/historial"
)

func pedir(t *testing.T, s http.Handler, metodo, ruta string) (codigo int, tipo, cuerpo string) {
	t.Helper()
	return pedirA(t, s, "pi:8140", metodo, ruta)
}

func pedirA(t *testing.T, s http.Handler, host, metodo, ruta string) (codigo int, tipo, cuerpo string) {
	t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequest(metodo, "http://pi:8140/", nil)
	r.Host = host
	camino, consulta, _ := strings.Cut(ruta, "?")
	r.URL.Path, r.URL.RawQuery = camino, consulta
	s.ServeHTTP(w, r)
	b, _ := io.ReadAll(w.Result().Body)
	return w.Code, w.Header().Get("Content-Type"), string(b)
}

func servidorDePrueba(estado []byte) (http.Handler, *historial.Historial) {
	h, _ := historial.Abrir("", 1798086874)
	_, p := procesosDe(nil, nil)
	return NuevoServidor(func() []byte { return estado }, p, h), h
}

func TestRutas(t *testing.T) {
	s, _ := servidorDePrueba([]byte(`{"v":1}`))
	for _, c := range []struct {
		metodo, ruta string
		codigo       int
		tipo         string
	}{
		{"GET", "/v1/estado", 200, "application/json"},
		{"GET", "/v1/estado?x=1", 200, "application/json"},
		{"GET", "/v1/procesos", 200, "application/json"},
		{"GET", "/v1/historial?entidad=_pi&desde=1798000440&hasta=1798086840", 200, "application/json"},
		{"GET", "/v1/salud", 200, "text/plain; charset=utf-8"},
		{"HEAD", "/v1/estado", 405, ""}, {"POST", "/v1/estado", 405, ""}, {"DELETE", "/v1/historial", 405, ""}, {"OPTIONS", "/v1/salud", 405, ""},
		{"GET", "/", 404, ""}, {"GET", "/v1/nada", 404, ""}, {"POST", "/v1/nada", 404, ""}, {"GET", "/v1/estado/", 404, ""},
		{"GET", "//v1/estado", 404, ""}, {"GET", "/V1/estado", 404, ""}, {"GET", "/v1/../v1/estado", 404, ""},
	} {
		codigo, tipo, _ := pedir(t, s, c.metodo, c.ruta)
		if codigo != c.codigo || c.tipo != "" && tipo != c.tipo {
			t.Errorf("%s %s: %d %s", c.metodo, c.ruta, codigo, tipo)
		}
	}
	if _, _, cuerpo := pedir(t, s, "GET", "/v1/salud"); cuerpo != "ok" {
		t.Errorf("salud dice %q", cuerpo)
	}
	if _, _, cuerpo := pedir(t, s, "GET", "/v1/estado"); cuerpo != `{"v":1}` {
		t.Errorf("estado dice %q", cuerpo)
	}
}

// Una página web puede apuntar su propio dominio a la Pi. A ese nombre no se le contesta.
func TestHost(t *testing.T) {
	pruebas, err := casos.Seccion("red", "host")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := servidorDePrueba([]byte(`{"v":1}`))
	for _, c := range pruebas {
		var host string
		var debe int
		json.Unmarshal(c.Entrada, &host)
		json.Unmarshal(c.Esperado, &debe)
		if codigo, _, _ := pedirA(t, s, host, "GET", "/v1/salud"); codigo != debe {
			t.Errorf("a %q contesta %d y debe ser %d", host, codigo, debe)
		}
	}
	for _, ruta := range []string{"/v1/estado", "/v1/procesos", "/v1/historial?entidad=_pi&desde=1&hasta=60", "/v1/nada"} {
		for _, metodo := range []string{"GET", "POST"} {
			if codigo, _, cuerpo := pedirA(t, s, "sitio-ajeno.example:8140", metodo, ruta); codigo != 403 || strings.Contains(cuerpo, "{") {
				t.Errorf("%s %s contesta %d: %s", metodo, ruta, codigo, cuerpo)
			}
		}
	}
}

func TestAntesDeLaPrimeraLectura(t *testing.T) {
	s, _ := servidorDePrueba(nil)
	if codigo, _, _ := pedir(t, s, "GET", "/v1/estado"); codigo != 503 {
		t.Errorf("contestó %d", codigo)
	}
}

// Los códigos salen de los casos; las respuestas completas se prueban en historial.
func TestCodigosDelHistorial(t *testing.T) {
	pruebas, err := casos.Seccion("historial", "consulta")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pruebas {
		t.Run(c.Nombre, func(t *testing.T) {
			var e struct {
				Entidades []string `json:"entidades"`
				Consulta  string   `json:"consulta"`
			}
			var debe struct {
				Codigo  int   `json:"codigo"`
				Desde   int64 `json:"desde"`
				PasoMin int64 `json:"paso_min"`
			}
			json.Unmarshal(c.Entrada, &e)
			json.Unmarshal(c.Esperado, &debe)
			s, h := servidorDePrueba(nil)
			for _, id := range e.Entidades {
				h.Orden(id)
			}
			codigo, _, cuerpo := pedir(t, s, "GET", "/v1/historial?"+e.Consulta)
			if codigo != debe.Codigo {
				t.Fatalf("contestó %d y debe ser %d", codigo, debe.Codigo)
			}
			if codigo != 200 {
				return
			}
			var r struct {
				Desde   int64 `json:"desde"`
				PasoMin int64 `json:"paso_min"`
			}
			if json.Unmarshal([]byte(cuerpo), &r) != nil || r.Desde != debe.Desde || debe.PasoMin != 0 && r.PasoMin != debe.PasoMin {
				t.Errorf("contestó %s", cuerpo)
			}
		})
	}
	s, _ := servidorDePrueba(nil)
	for _, q := range []string{"", "entidad=_pi&desde=1&hasta=99999999999999999999", "entidad=_pi&desde=-60&hasta=60", "entidad=_pi&desde=1.5&hasta=60", "%zz"} {
		if codigo, _, _ := pedir(t, s, "GET", "/v1/historial?"+q); codigo != 400 {
			t.Errorf("%q contesta %d", q, codigo)
		}
	}
}
