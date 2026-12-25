package ventana

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pidashboard/formato"
)

// Con el cliente de verdad: se conecta, cambia de equipo y se detiene.
func TestCorrer(t *testing.T) {
	agente := func(nombre string) (direccion string, pedidos *atomic.Int64) {
		pedidos = new(atomic.Int64)
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			pedidos.Add(1)
			e := ejemplo()
			e.Equipo.Nombre = &nombre
			json.NewEncoder(w).Encode(e)
		}))
		t.Cleanup(s.Close)
		return strings.TrimPrefix(s.URL, "http://"), pedidos
	}
	uno, _ := agente("uno")
	dos, pedidosDos := agente("dos")
	a := nueva(t.TempDir()+"/go.json", Config{Direccion: uno, Tema: TemaClaro}, nil, letras, func(d string) consultas { return NuevoCliente(d) })
	var cuadros atomic.Int64
	ctx, parar := context.WithCancel(context.Background())
	termino := make(chan struct{})
	go func() { a.Correr(ctx, func() { cuadros.Add(1) }); close(termino) }()

	quien := func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if d := a.modelo.Vista().Datos; d != nil {
			return *d.Equipo.Nombre
		}
		return ""
	}
	esperar := func(que string, listo func() bool) {
		t.Helper()
		for limite := time.Now().Add(5 * time.Second); !listo(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(limite) {
				t.Fatalf("no pasó: %s", que)
			}
		}
	}
	esperar("datos del primero", func() bool { return quien() == "uno" })

	// Cambiar de equipo no espera a la siguiente vuelta ni mezcla datos.
	inicio := time.Now()
	a.mu.Lock()
	a.conectar(dos)
	a.mu.Unlock()
	if quien() != "" {
		t.Error("siguen los datos del equipo anterior")
	}
	esperar("datos del segundo", func() bool { return quien() == "dos" })
	if d := time.Since(inicio); d > time.Second {
		t.Errorf("tardó %s en cambiar", d)
	}
	time.Sleep(300 * time.Millisecond)
	if n := pedidosDos.Load(); n != 1 {
		t.Errorf("pidió %d veces en menos de 2 segundos", n)
	}
	if cuadros.Load() < 2 {
		t.Error("no pidió que se dibujara")
	}
	parar()
	select {
	case <-termino:
	case <-time.After(3 * time.Second):
		t.Fatal("no se detuvo")
	}
}

// Una respuesta del equipo anterior que llega tarde se descarta.
func TestRespuestaDelEquipoAnterior(t *testing.T) {
	pidio, soltar := make(chan struct{}), make(chan struct{})
	lenta := &falsa{estado: func() (*formato.Estado, error) { close(pidio); <-soltar; return ejemplo(), nil }}
	otra := &falsa{estado: func() (*formato.Estado, error) { select {} }}
	a := nueva(t.TempDir()+"/go.json", Config{Direccion: "a", Tema: TemaClaro}, nil, letras, func(d string) consultas {
		if d == "a" {
			return lenta
		}
		return otra
	})
	ctx, parar := context.WithCancel(context.Background())
	defer parar()
	llego := make(chan struct{}, 10)
	go a.Correr(ctx, func() { llego <- struct{}{} })
	<-pidio
	a.mu.Lock()
	a.conectar("b")
	a.mu.Unlock()
	close(soltar)
	<-llego
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.modelo.Vista().Datos != nil {
		t.Error("mezcló los datos de dos equipos")
	}
}
