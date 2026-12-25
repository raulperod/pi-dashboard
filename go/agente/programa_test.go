package agente

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pidashboard/formato"
)

type registroSeguro struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (r *registroSeguro) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.Write(b)
}

func (r *registroSeguro) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.String()
}

func puertoLibre(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func esperar(t *testing.T, que string, listo func() bool) {
	t.Helper()
	for limite := time.Now().Add(5 * time.Second); time.Now().Before(limite); time.Sleep(10 * time.Millisecond) {
		if listo() {
			return
		}
	}
	t.Fatalf("no pasó en 5 segundos: %s", que)
}

func TestCorrer(t *testing.T) {
	c := caso(t, "normal")
	registro := &registroSeguro{}
	o := Opciones{Escuchar: puertoLibre(t), Datos: filepath.Join(t.TempDir(), "datos"), Version: "prueba",
		Inventario: RutaInventario, Proyectos: RutaProyectos, Cada: 20 * time.Millisecond, Registro: log.New(registro, "", 0)}
	ctx, parar := context.WithCancel(context.Background())
	termino := make(chan error, 1)
	go func() { termino <- Correr(ctx, &fuenteCaso{c.Lecturas[0]}, o) }()

	var e formato.Estado
	esperar(t, "que conteste con los servicios y la CPU", func() bool {
		r, err := http.Get("http://" + o.Escuchar + "/v1/estado")
		if err != nil {
			return false
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode == 200 && json.Unmarshal(b, &e) == nil && len(e.Proyectos) == 3 && e.DiscoBPS.Lee != nil
	})
	if e.Agente != (formato.Agente{Lenguaje: "go", Version: "prueba"}) || time.Now().Unix()-e.Hora > 5 {
		t.Errorf("%+v, hora %d", e.Agente, e.Hora)
	}
	parar()
	select {
	case err := <-termino:
		if err != nil {
			t.Errorf("al detenerse: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no se detuvo")
	}
	dias, _ := filepath.Glob(filepath.Join(o.Datos, "*.bin"))
	if len(dias) == 0 {
		t.Fatal("no guardó el historial al detenerse")
	}
	if i, _ := os.Stat(dias[0]); i.Size() == 0 || i.Size()%24 != 0 {
		t.Errorf("%s mide %d", dias[0], i.Size())
	}
}

// Al arrancar la Pi, la dirección de Tailscale tarda en existir. El agente termina y
// systemd lo vuelve a intentar.
func TestDireccionQueNoExiste(t *testing.T) {
	inicio := time.Now()
	err := Correr(context.Background(), &fuenteCaso{}, Opciones{Escuchar: "192.0.2.1:8140", Registro: log.New(io.Discard, "", 0)})
	if err == nil || time.Since(inicio) > time.Second {
		t.Errorf("%v en %s", err, time.Since(inicio))
	}
}

func TestAvisosSinRepetir(t *testing.T) {
	registro := &registroSeguro{}
	a := avisos{registro: log.New(registro, "", 0)}
	for range 3 {
		a.poner("historial", errors.New("disco lleno"))
	}
	a.poner("servicios", errors.New("no contestó"))
	a.poner("historial", errors.New("sin permiso"))
	a.poner("historial", nil)
	a.poner("historial", nil)
	a.poner("historial", errors.New("disco lleno"))
	debe := "historial: disco lleno\nservicios: no contestó\nhistorial: sin permiso\nhistorial: ya funciona\nhistorial: disco lleno\n"
	if s := registro.String(); s != debe {
		t.Errorf("escribió:\n%s", s)
	}
}

// Quien abre conexiones y no pide nada no bloquea a los demás para siempre.
func TestLimiteDeConexiones(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := servidorHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "ok") }))
	s.ReadHeaderTimeout = 300 * time.Millisecond
	go s.Serve(limitar(l, maxConexiones))
	defer s.Close()
	for range maxConexiones {
		c, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
	inicio := time.Now()
	r, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://" + l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if d := time.Since(inicio); d < 100*time.Millisecond {
		t.Errorf("no esperó su turno: %s", d)
	}
}

func TestSepararSystemctl(t *testing.T) {
	r, err := separarServicios("Id=a.service\nLoadState=loaded\n\nId=b.service\nLoadState=masked\n", []string{"a.service", "b.service"})
	if err != nil || !strings.Contains(r["a.service"], "loaded") || !strings.Contains(r["b.service"], "masked") || strings.Contains(r["a.service"], "masked") {
		t.Errorf("%q, %v", r, err)
	}
	if _, err := separarServicios("Id=a.service\n", []string{"a.service", "b.service"}); err == nil {
		t.Error("si faltan respuestas no se sabe de quién es cada una")
	}
}
