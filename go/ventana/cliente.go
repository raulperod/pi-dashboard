package ventana

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"syscall"
	"time"

	"pidashboard/formato"
)

// ErrSinHistorial: el agente no guarda historial de esa entidad.
var ErrSinHistorial = errors.New("no se guarda historial de este proyecto")

const (
	esperaMaxima    = 5 * time.Second
	respuestaMaxima = 4 << 20
)

// Cliente le pregunta al agente. Sus errores explican qué pasó, en español.
type Cliente struct {
	direccion string
	http      *http.Client
}

func NuevoCliente(direccion string) *Cliente {
	return &Cliente{direccion, &http.Client{
		Timeout: esperaMaxima,
		// Sin proxy: la Pi está en la red privada.
		Transport:     &http.Transport{MaxIdleConnsPerHost: 2, IdleConnTimeout: 20 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Cliente) Estado(ctx context.Context) (*formato.Estado, error) {
	return traer(ctx, c, "/v1/estado", func(e *formato.Estado) int { return e.V })
}

func (c *Cliente) Procesos(ctx context.Context) (*formato.Procesos, error) {
	return traer(ctx, c, "/v1/procesos", func(p *formato.Procesos) int { return p.V })
}

func (c *Cliente) Historial(ctx context.Context, entidad string, desde, hasta int64) (*formato.Historial, error) {
	q := url.Values{"entidad": {entidad}, "desde": {strconv.FormatInt(desde, 10)}, "hasta": {strconv.FormatInt(hasta, 10)}}
	h, err := traer(ctx, c, "/v1/historial?"+q.Encode(), func(h *formato.Historial) int { return h.V })
	if codigo, es := errors.AsType[errorCodigo](err); es && codigo.codigo == http.StatusNotFound {
		return nil, ErrSinHistorial
	}
	return h, err
}

type errorCodigo struct {
	direccion string
	codigo    int
}

func (e errorCodigo) Error() string {
	return fmt.Sprintf("%s contestó con el código %d", e.direccion, e.codigo)
}

func traer[T any](ctx context.Context, c *Cliente, ruta string, version func(*T) int) (*T, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+c.direccion+ruta, nil)
	if err != nil {
		return nil, fmt.Errorf("la dirección %s no es válida", c.direccion)
	}
	resp, err := c.http.Do(r)
	if err != nil {
		return nil, c.explicar(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errorCodigo{c.direccion, resp.StatusCode}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, respuestaMaxima))
	if err != nil {
		return nil, c.explicar(err)
	}
	// Primero la versión: con otra, los demás datos pueden significar otra cosa.
	var v struct {
		V *int `json:"v"`
	}
	datos := new(T)
	if json.Unmarshal(b, &v) != nil || v.V == nil {
		return nil, fmt.Errorf("lo que contesta en %s no es el agente de Pi Dashboard", c.direccion)
	}
	if *v.V != formato.Version {
		return nil, fmt.Errorf("el agente usa otra versión del formato (%d): actualiza la ventana o el agente", *v.V)
	}
	if json.Unmarshal(b, datos) != nil || version(datos) != formato.Version {
		return nil, fmt.Errorf("no se entiende lo que contestó el agente en %s", c.direccion)
	}
	return datos, nil
}

// WSAECONNREFUSED, el código de Windows. syscall.ECONNREFUSED no es el mismo número.
const conexionRechazada = syscall.Errno(10061)

func (c *Cliente) explicar(err error) error {
	if dns, es := errors.AsType[*net.DNSError](err); es {
		return fmt.Errorf("no se encontró el equipo «%s»", dns.Name)
	}
	if errors.Is(err, conexionRechazada) || errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("el agente no está corriendo en %s", c.direccion)
	}
	return fmt.Errorf("la Pi no contesta en %s; revisa que esté encendida y que Tailscale permita ese puerto", c.direccion)
}
