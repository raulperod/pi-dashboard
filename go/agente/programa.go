package agente

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"pidashboard/historial"
)

const (
	cadaLectura   = 2 * time.Second
	porConsulta   = 5 // una consulta a systemctl cada 5 lecturas
	cadaGuardado  = 5 * time.Minute
	paraDetenerse = 3 * time.Second
)

type Opciones struct {
	Escuchar, Datos       string
	Inventario, Proyectos string
	Version               string
	Cada                  time.Duration // 0: cada 2 segundos
	Registro              *log.Logger
}

// Correr lee y contesta hasta que ctx termine. Entonces guarda el historial.
func Correr(ctx context.Context, f Fuente, o Opciones) error {
	if o.Cada == 0 {
		o.Cada = cadaLectura
	}
	// Primero la dirección: si todavía no existe, no hay nada que hacer.
	red, err := net.Listen("tcp", o.Escuchar)
	if err != nil {
		return fmt.Errorf("no se pudo escuchar en %s: %w", o.Escuchar, err)
	}
	a := avisos{registro: o.Registro}
	_, hora := Reloj()
	h, err := historial.Abrir(o.Datos, hora)
	a.poner("historial", err)

	l := NuevoLector(f, h, "go", o.Version)
	l.Rutas(o.Inventario, o.Proyectos)
	var ultimo atomic.Pointer[[]byte]
	estado := func() []byte {
		if b := ultimo.Load(); b != nil {
			return *b
		}
		return nil
	}

	s := servidorHTTP(NuevoServidor(estado, NuevosProcesos(f, l.Dueno), h))
	s.ErrorLog = log.New(ignorar{}, "", 0) // conexiones cortadas: no dicen nada útil
	fallo := make(chan error, 1)
	go func() { fallo <- s.Serve(limitar(red, maxConexiones)) }()

	reloj := time.NewTicker(o.Cada)
	defer reloj.Stop()
	guardado := time.Now()
	for n := 0; ; n++ {
		if n%porConsulta == 0 {
			ms, _ := Reloj()
			a.poner("servicios", l.Consultar(ms))
		}
		b, err := json.Marshal(l.Leer(Reloj()))
		a.poner("lectura", err)
		if err == nil {
			ultimo.Store(&b)
		}
		if time.Since(guardado) >= cadaGuardado {
			a.poner("historial", h.Guardar())
			guardado = time.Now()
		}

		select {
		case <-reloj.C:
			continue
		case <-ctx.Done():
			err = nil
		case err = <-fallo:
		}
		cierre, listo := context.WithTimeout(context.Background(), paraDetenerse)
		defer listo()
		if s.Shutdown(cierre) != nil {
			s.Close()
		}
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		return errors.Join(err, h.Cerrar())
	}
}

type ignorar struct{}

func (ignorar) Write(b []byte) (int, error) { return len(b), nil }

// avisos escribe cada problema una sola vez, y cuando se resuelve.
type avisos struct {
	registro *log.Logger
	ultimo   map[string]string
}

func (a *avisos) poner(tema string, err error) {
	texto := ""
	if err != nil {
		texto = strings.ReplaceAll(err.Error(), "\n", "; ")
	}
	if a.ultimo == nil {
		a.ultimo = map[string]string{}
	}
	if a.ultimo[tema] == texto {
		return
	}
	a.ultimo[tema] = texto
	if texto == "" {
		texto = "ya funciona"
	}
	a.registro.Printf("%s: %s", tema, texto)
}
