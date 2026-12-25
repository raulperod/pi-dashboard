package agente

import (
	"testing"

	"pidashboard/casos"
)

func TestCasosDeEstado(t *testing.T) {
	todos, err := casos.Estado()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range todos {
		t.Run(c.Nombre, func(t *testing.T) {
			p := nueva(c)
			e := p.leer(c.Lecturas[0])
			for _, l := range c.Lecturas[1:] {
				e = p.leer(l)
			}
			for _, f := range casos.Comparar(c.Esperado, e) {
				t.Error(f)
			}
		})
	}
}

func TestMontajesConEspacios(t *testing.T) {
	c := caso(t, "normal")
	l := c.Lecturas[0]
	l.Archivos["/proc/self/mounts"] = "/dev/sda1 /mnt/mi\\040disco ext4 rw 0 0\n/dev/sdb1 /mnt/otro ext4 rw 0 0\n"
	l.Discos = []casos.Disco{{Montaje: "/mnt/mi disco", TotalKB: 100, LibreKB: 40}}
	e := nueva(c).leer(l)
	if f := casos.Comparar([]any{
		map[string]any{"montaje": "/mnt/mi disco", "total_kb": 100, "usado_kb": 60},
		map[string]any{"montaje": "/mnt/otro", "total_kb": nil, "usado_kb": nil},
	}, e.Discos); len(f) > 0 {
		t.Error(f)
	}
}

// Una Pi donde no se puede leer nada da datos vacíos, no ceros ni un error.
func TestSinNada(t *testing.T) {
	c := casos.Caso{Lecturas: []casos.Lectura{{MS: 0, Hora: 1798086872}}}
	p := nueva(c)
	p.leer(c.Lecturas[0])
	e := p.leer(casos.Lectura{MS: 2000, Hora: 1798086874})
	if f := casos.Comparar(map[string]any{
		"equipo":         map[string]any{"nombre": nil, "modelo": nil, "encendido_s": nil, "nucleos": nil},
		"cpu":            map[string]any{"pct": nil, "nucleos_pct": []any{}, "mhz": nil, "carga": []any{}},
		"ram":            map[string]any{"total_kb": nil, "usada_kb": nil, "disponible_kb": nil, "swap_usada_kb": nil},
		"temperatura":    map[string]any{"cpu_c": nil, "nvme_c": nil},
		"ventilador_rpm": nil, "voltaje_bajo": nil, "discos": []any{}, "inventario_s": nil,
		"sistema": map[string]any{"cpu_pct": nil, "ram_kb": nil, "partes": []any{}}, "proyectos": []any{},
		"disco_bps": map[string]any{"lee": nil, "escribe": nil},
		"red_bps":   map[string]any{"recibe": nil, "envia": nil},
	}, e); len(f) > 0 {
		t.Error(f)
	}
}
