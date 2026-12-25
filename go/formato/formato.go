// Package formato es el JSON que comparten el agente y la ventana. El contrato está
// en comun/formato.md.
//
// Un puntero en nil es un dato que no se pudo leer y viaja como null. Las listas van
// siempre, aunque estén vacías.
package formato

import (
	"encoding/json"
	"fmt"
)

// Version del formato. Una respuesta con otra no se debe interpretar.
const Version = 1

// Pi es la entidad del historial que guarda el total del equipo.
const Pi = "_pi"

// SinIdentificar agrupa los contenedores que el inventario no conoce.
const SinIdentificar = "sin-identificar"

// Estados de un proyecto. Una parte nunca está incompleta.
const (
	Activo     = "activo"
	Apagado    = "apagado"
	Incompleto = "incompleto"
	Falla      = "falla"
)

type Estado struct {
	V             int         `json:"v"`
	Hora          int64       `json:"hora"`
	Agente        Agente      `json:"agente"`
	Equipo        Equipo      `json:"equipo"`
	CPU           CPU         `json:"cpu"`
	RAM           RAM         `json:"ram"`
	Temperatura   Temperatura `json:"temperatura"`
	VentiladorRPM *int64      `json:"ventilador_rpm"`
	VoltajeBajo   *bool       `json:"voltaje_bajo"`
	Discos        []Disco     `json:"discos"`
	DiscoBPS      DiscoBPS    `json:"disco_bps"`
	RedBPS        RedBPS      `json:"red_bps"`
	Capacidad     Capacidad   `json:"capacidad"`
	InventarioS   *int64      `json:"inventario_s"`
	Sistema       Sistema     `json:"sistema"`
	Proyectos     []Proyecto  `json:"proyectos"`
}

type Agente struct {
	Lenguaje string `json:"lenguaje"`
	Version  string `json:"version"`
}

type Equipo struct {
	Nombre     *string `json:"nombre"`
	Modelo     *string `json:"modelo"`
	EncendidoS *int64  `json:"encendido_s"`
	Nucleos    *int64  `json:"nucleos"`
}

type CPU struct {
	Pct        *float64   `json:"pct"`
	NucleosPct []*float64 `json:"nucleos_pct"`
	MHz        *int64     `json:"mhz"`
	Carga      []float64  `json:"carga"`
}

type RAM struct {
	TotalKB      *int64 `json:"total_kb"`
	UsadaKB      *int64 `json:"usada_kb"`
	DisponibleKB *int64 `json:"disponible_kb"`
	SwapUsadaKB  *int64 `json:"swap_usada_kb"`
}

type Temperatura struct {
	CPU  *float64 `json:"cpu_c"`
	NVMe *float64 `json:"nvme_c"`
}

type Disco struct {
	Montaje string `json:"montaje"`
	TotalKB *int64 `json:"total_kb"`
	UsadoKB *int64 `json:"usado_kb"`
}

type DiscoBPS struct {
	Lee     *int64 `json:"lee"`
	Escribe *int64 `json:"escribe"`
}

type RedBPS struct {
	Recibe *int64 `json:"recibe"`
	Envia  *int64 `json:"envia"`
}

type Capacidad struct {
	ReservaKB    *int64  `json:"reserva_kb"`
	LibreAhoraKB *int64  `json:"libre_ahora_kb"`
	PicoKB       *int64  `json:"pico_kb"`
	TipicoKB     *int64  `json:"tipico_kb"`
	Caben        *int64  `json:"caben"`
	Limita       *string `json:"limita"`
	DiasMedidos  int64   `json:"dias_medidos"`
}

type Sistema struct {
	CPUPct *float64 `json:"cpu_pct"`
	RAMKB  *int64   `json:"ram_kb"`
	Partes []Parte  `json:"partes"`
}

type Proyecto struct {
	ID       string   `json:"id"`
	Nombre   string   `json:"nombre"`
	Orden    *int     `json:"orden"`
	Estado   string   `json:"estado"`
	CPUPct   *float64 `json:"cpu_pct"`
	RAMKB    *int64   `json:"ram_kb"`
	CacheKB  *int64   `json:"cache_kb"`
	LimiteKB *int64   `json:"limite_kb"`
	Partes   []Parte  `json:"partes"`
}

type Parte struct {
	Nombre string   `json:"nombre"`
	Tipo   string   `json:"tipo"`
	Estado string   `json:"estado"`
	CPUPct *float64 `json:"cpu_pct"`
	RAMKB  *int64   `json:"ram_kb"`
}

type Procesos struct {
	V        int       `json:"v"`
	Hora     int64     `json:"hora"`
	Procesos []Proceso `json:"procesos"`
}

type Proceso struct {
	PID      int      `json:"pid"`
	Nombre   string   `json:"nombre"`
	Proyecto *string  `json:"proyecto"`
	CPUPct   *float64 `json:"cpu_pct"`
	RAMKB    int64    `json:"ram_kb"`
}

type Historial struct {
	V       int     `json:"v"`
	Entidad string  `json:"entidad"`
	Desde   int64   `json:"desde"`
	Hasta   int64   `json:"hasta"`
	PasoMin int64   `json:"paso_min"`
	Puntos  []Punto `json:"puntos"`
}

// Punto viaja como lista: hora, CPU promedio y máxima, RAM promedio y máxima, y
// temperatura máxima.
type Punto struct {
	Hora              int64
	CPUPct, CPUMax    *float64
	RAMKB, RAMMaxKB   *int64
	TemperaturaMaxima *float64
}

func (p Punto) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{p.Hora, p.CPUPct, p.CPUMax, p.RAMKB, p.RAMMaxKB, p.TemperaturaMaxima})
}

func (p *Punto) UnmarshalJSON(b []byte) error {
	var datos []json.RawMessage
	if err := json.Unmarshal(b, &datos); err != nil {
		return err
	}
	campos := []any{&p.Hora, &p.CPUPct, &p.CPUMax, &p.RAMKB, &p.RAMMaxKB, &p.TemperaturaMaxima}
	if len(datos) != len(campos) {
		return fmt.Errorf("un punto del historial trae %d datos y no %d", len(datos), len(campos))
	}
	for i, d := range datos {
		if err := json.Unmarshal(d, campos[i]); err != nil {
			return err
		}
	}
	return nil
}

// Pct convierte centésimas a un porcentaje del JSON.
func Pct(centesimas *int) *float64 {
	if centesimas == nil {
		return nil
	}
	v := float64(*centesimas) / 100
	return &v
}
