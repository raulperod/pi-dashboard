package ventana

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCliente(t *testing.T) {
	var ruta, cuerpo string
	codigo := 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ruta = r.URL.RequestURI()
		if codigo == 302 {
			w.Header().Set("Location", "/v1/salud")
		}
		w.WriteHeader(codigo)
		io.WriteString(w, cuerpo)
	}))
	defer s.Close()
	c := NuevoCliente(strings.TrimPrefix(s.URL, "http://"))
	ctx := context.Background()

	cuerpo = `{"v":1,"hora":5,"proyectos":[{"id":"x"}]}`
	if e, err := c.Estado(ctx); err != nil || e.Hora != 5 || e.Proyectos[0].ID != "x" || ruta != "/v1/estado" {
		t.Errorf("%+v, %v, %s", e, err, ruta)
	}
	cuerpo = `{"v":1,"procesos":[{"pid":7}]}`
	if e, err := c.Procesos(ctx); err != nil || e.Procesos[0].PID != 7 || ruta != "/v1/procesos" {
		t.Errorf("%+v, %v, %s", e, err, ruta)
	}
	cuerpo = `{"v":1,"paso_min":2,"puntos":[[60,1.5,2,3,4,null]]}`
	if e, err := c.Historial(ctx, "a&b", 60, 120); err != nil || *e.Puntos[0].CPUPct != 1.5 || ruta != "/v1/historial?desde=60&entidad=a%26b&hasta=120" {
		t.Errorf("%+v, %v, %s", e, err, ruta)
	}

	for _, x := range []struct {
		codigo       int
		cuerpo, dice string
	}{
		{500, "", "código 500"},
		{302, "", "código 302"},
		{200, `{"v":1,"hora":`, "no es el agente"},
		{200, "<html>Mi router</html>", "no es el agente"},
		{200, `{"v":2}`, "otra versión"},
		{200, `{}`, "no es el agente"},
		{200, `{"v":1,"hora":"` + strings.Repeat("x", 5<<20) + `"}`, "no es el agente"},
	} {
		codigo, cuerpo = x.codigo, x.cuerpo
		if e, err := c.Estado(ctx); err == nil || e != nil || !strings.Contains(err.Error(), x.dice) {
			t.Errorf("con %d %.30s: %v", x.codigo, x.cuerpo, err)
		}
	}
	codigo = 404
	if _, err := c.Historial(ctx, "nadie", 1, 2); err != ErrSinHistorial {
		t.Errorf("%v", err)
	}
	s.Close()
	if _, err := c.Estado(ctx); err == nil || !strings.Contains(err.Error(), "no está corriendo") {
		t.Errorf("con el agente apagado: %v", err)
	}
}

func TestQuienNoContesta(t *testing.T) {
	soltar := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-soltar }))
	defer s.Close()
	defer close(soltar)
	c := NuevoCliente(strings.TrimPrefix(s.URL, "http://"))
	if c.http.Timeout != 5*time.Second {
		t.Errorf("espera %s", c.http.Timeout)
	}
	c.http.Timeout = 100 * time.Millisecond
	if _, err := c.Estado(context.Background()); err == nil || !strings.Contains(err.Error(), "no contesta") || !strings.Contains(err.Error(), "Tailscale permita ese puerto") {
		t.Errorf("%v", err)
	}
}
