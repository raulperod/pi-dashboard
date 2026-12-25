package agente

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"pidashboard/historial"
)

const maxConexiones = 16

var arranque = time.Now()

// Reloj devuelve los milisegundos de un reloj que nunca retrocede y la hora unix.
func Reloj() (ms, hora int64) {
	return time.Since(arranque).Milliseconds(), time.Now().Unix()
}

// NuevoServidor contesta las rutas del contrato. No usa el enrutador de Go, que acepta
// HEAD y redirige «//v1/estado».
func NuevoServidor(estado func() []byte, p *Procesos, h *historial.Historial) http.Handler {
	rutas := map[string]http.HandlerFunc{
		"/v1/salud": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Write([]byte("ok"))
		},
		"/v1/estado": func(w http.ResponseWriter, _ *http.Request) {
			if b := estado(); b != nil {
				mandar(w, b)
				return
			}
			http.Error(w, "todavía no hay una lectura", http.StatusServiceUnavailable)
		},
		"/v1/procesos": func(w http.ResponseWriter, _ *http.Request) {
			mandarJSON(w, p.Pedir(Reloj()))
		},
		"/v1/historial": func(w http.ResponseWriter, r *http.Request) {
			q, err := url.ParseQuery(r.URL.RawQuery)
			desde, err1 := strconv.ParseInt(q.Get("desde"), 10, 64)
			hasta, err2 := strconv.ParseInt(q.Get("hasta"), 10, 64)
			if err != nil || err1 != nil || err2 != nil || q.Get("entidad") == "" {
				http.Error(w, "faltan datos o no son válidos", http.StatusBadRequest)
				return
			}
			datos, err := h.Consultar(q.Get("entidad"), desde, hasta)
			switch {
			case errors.Is(err, historial.ErrRango):
				http.Error(w, err.Error(), http.StatusBadRequest)
			case errors.Is(err, historial.ErrEntidad):
				http.Error(w, err.Error(), http.StatusNotFound)
			case err != nil: // el error trae rutas del disco: no se manda
				http.Error(w, "no se pudo leer el historial", http.StatusInternalServerError)
			default:
				mandarJSON(w, datos)
			}
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		ruta, hay := rutas[r.URL.Path]
		switch {
		case !nombrePropio(r.Host):
			http.Error(w, "solo se contesta por la IP de la Pi o por su nombre", http.StatusForbidden)
		case !hay:
			http.Error(w, "no existe", http.StatusNotFound)
		case r.Method != http.MethodGet:
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "solo se acepta GET", http.StatusMethodNotAllowed)
		default:
			ruta(w, r)
		}
	})
}

// nombrePropio dice si al agente lo llamaron por una IP, un nombre corto o uno de Tailscale.
// Una página web puede apuntar su propio dominio a la Pi para que el navegador la deje leer
// los datos; por ese nombre no se contesta.
func nombrePropio(host string) bool {
	if strings.HasPrefix(host, "[") {
		return true // una IPv6
	}
	nombre, _, _ := strings.Cut(host, ":")
	nombre = strings.ToLower(strings.TrimSuffix(nombre, "."))
	_, err := netip.ParseAddr(nombre)
	return err == nil || !strings.Contains(nombre, ".") || strings.HasSuffix(nombre, ".ts.net")
}

func mandarJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "no se pudo contestar", http.StatusInternalServerError)
		return
	}
	mandar(w, b)
}

func mandar(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}

func servidorHTTP(h http.Handler) *http.Server {
	const limite = 5 * time.Second
	return &http.Server{Handler: h, ReadHeaderTimeout: limite, ReadTimeout: limite, WriteTimeout: limite, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10}
}

// limitar deja pasar n conexiones a la vez; las demás esperan.
func limitar(l net.Listener, n int) net.Listener {
	return &limitado{Listener: l, lugares: make(chan struct{}, n)}
}

type limitado struct {
	net.Listener
	lugares chan struct{}
}

func (l *limitado) Accept() (net.Conn, error) {
	l.lugares <- struct{}{}
	c, err := l.Listener.Accept()
	if err != nil {
		<-l.lugares
		return nil, err
	}
	return &conexion{Conn: c, liberar: sync.OnceFunc(func() { <-l.lugares })}, nil
}

type conexion struct {
	net.Conn
	liberar func()
}

func (c *conexion) Close() error {
	defer c.liberar()
	return c.Conn.Close()
}
