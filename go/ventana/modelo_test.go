package ventana

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"pidashboard/casos"
	"pidashboard/formato"
)

var ahora = time.Unix(1798086874, 0)

func p[T any](v T) *T { return &v }

func TestConexion(t *testing.T) {
	pruebas, err := casos.Seccion("ventana", "casos")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pruebas {
		t.Run(c.Nombre, func(t *testing.T) {
			var respuestas []struct {
				Bien *struct {
					CPU        *float64 `json:"cpu_pct"`
					Inventario *int64   `json:"inventario_s"`
				} `json:"bien"`
				Falla string `json:"falla"`
			}
			if err := json.Unmarshal(c.Entrada, &respuestas); err != nil {
				t.Fatal(err)
			}
			m := &Modelo{}
			var seVe []map[string]any
			for i, r := range respuestas {
				var e *formato.Estado
				err := errors.New(r.Falla)
				if r.Bien != nil {
					e, err = &formato.Estado{V: 1, Hora: ahora.Unix() + int64(i)*2, CPU: formato.CPU{Pct: r.Bien.CPU}, InventarioS: r.Bien.Inventario}, nil
				}
				m.Recibir(e, err, ahora.Add(time.Duration(i)*2*time.Second))
				v := m.Vista()
				fila := map[string]any{"estado": v.Estado, "cpu": nil, "atenuado": v.Atenuado, "aviso": nil, "espera_s": v.Espera.Seconds()}
				if v.Datos != nil {
					fila["cpu"] = Porcentaje(v.Datos.CPU.Pct)
				}
				if len(v.Avisos) > 0 {
					fila["aviso"] = v.Avisos[0]
				}
				seVe = append(seVe, fila)
			}
			for _, f := range casos.Comparar(c.Esperado, seVe) {
				t.Error(f)
			}
		})
	}
}

func estadoCon(hora int64, cpu float64) *formato.Estado {
	return &formato.Estado{V: 1, Hora: hora, CPU: formato.CPU{Pct: &cpu}, RAM: formato.RAM{UsadaKB: p(int64(1000))}, InventarioS: p(int64(1)),
		Temperatura: formato.Temperatura{CPU: p(50.5)},
		Proyectos:   []formato.Proyecto{{ID: "revistas-hd", CPUPct: p(cpu / 2), RAMKB: p(int64(200))}}}
}

func TestAntesDeConectar(t *testing.T) {
	v := (&Modelo{}).Vista()
	if v.Estado != "Conectando…" || v.Datos != nil || v.Atenuado || v.Espera != 2*time.Second {
		t.Errorf("%+v", v)
	}
}

func TestEdadDeLosDatos(t *testing.T) {
	m := &Modelo{}
	m.Recibir(estadoCon(ahora.Unix(), 1), nil, ahora)
	for i := range 3 {
		m.Recibir(nil, errors.New("no contesta"), ahora.Add(time.Duration(i+1)*40*time.Second))
	}
	if v := m.Vista(); v.Detalle != "datos de hace 2 min" || v.Problema != "no contesta" {
		t.Errorf("%+v", v)
	}
	m.Recibir(estadoCon(ahora.Unix()+130, 1), nil, ahora.Add(130*time.Second))
	if v := m.Vista(); v.Detalle != "" || v.Problema != "" {
		t.Errorf("%+v", v)
	}
}

func TestRecientes(t *testing.T) {
	m := &Modelo{}
	hora := ahora.Unix()
	for i := range int64(100) {
		m.Recibir(estadoCon(hora+i*2, float64(i)), nil, ahora)
	}
	r := m.Recientes(formato.Pi)
	if len(r) != 31 || r[0].Hora != hora+138 || r[30].Hora != hora+198 || *r[30].CPU != 99 || *r[30].RAM != 1000 || *r[30].Temperatura != 50.5 {
		t.Fatalf("%d puntos: %+v", len(r), r)
	}
	if r := m.Recientes("revistas-hd"); len(r) != 31 || *r[30].CPU != 49.5 || *r[30].RAM != 200 || r[30].Temperatura != nil {
		t.Errorf("del proyecto: %+v", r)
	}
	if r := m.Recientes("nadie"); len(r) != 31 || r[0].CPU != nil {
		t.Errorf("de uno que no existe: %+v", r)
	}

	// La misma lectura dos veces no se repite.
	m.Recibir(estadoCon(hora+198, 99), nil, ahora)
	if n := len(m.Recientes(formato.Pi)); n != 31 {
		t.Errorf("quedaron %d", n)
	}
	// Un hueco conserva sus horas: la gráfica no une los puntos.
	m.Recibir(estadoCon(hora+206, 1), nil, ahora)
	r = m.Recientes(formato.Pi)
	if u := r[len(r)-2:]; u[1].Hora-u[0].Hora != 8 {
		t.Errorf("%+v", u)
	}
	// Después de suspender la PC 10 minutos no quedan puntos viejos.
	m.Recibir(estadoCon(hora+800, 1), nil, ahora)
	if r := m.Recientes(formato.Pi); len(r) != 1 {
		t.Errorf("quedaron %d puntos", len(r))
	}
	// Si el reloj de la Pi retrocede, se empieza de nuevo.
	m.Recibir(estadoCon(hora-5000, 1), nil, ahora)
	if r := m.Recientes(formato.Pi); len(r) != 1 || r[0].Hora != hora-5000 {
		t.Errorf("%+v", r)
	}
}
