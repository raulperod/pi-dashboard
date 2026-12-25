package agente

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"pidashboard/casos"
	"pidashboard/formato"
	"pidashboard/historial"
)

// fuenteCaso es una Pi hecha con la lectura de un caso.
type fuenteCaso struct{ casos.Lectura }

func (f *fuenteCaso) Leer(ruta string) ([]byte, error) {
	s, hay := f.Archivos[ruta]
	if !hay {
		return nil, fs.ErrNotExist
	}
	return []byte(s), nil
}

func (f *fuenteCaso) Lista(carpeta string) ([]string, error) {
	var nombres []string
	for ruta := range f.Archivos {
		if resto, dentro := strings.CutPrefix(ruta, carpeta+"/"); dentro {
			nombre, _, _ := strings.Cut(resto, "/")
			nombres = append(nombres, nombre)
		}
	}
	if nombres == nil {
		return nil, fs.ErrNotExist
	}
	slices.Sort(nombres)
	return slices.Compact(nombres), nil
}

func (f *fuenteCaso) Systemctl(servicios []string) (map[string]string, error) {
	if f.Lectura.Systemctl == nil {
		return nil, errors.New("systemctl no contestó")
	}
	r := map[string]string{}
	for _, s := range servicios {
		if strings.Contains(s, "@.") {
			return nil, errors.New("no se debe preguntar por la plantilla " + s)
		}
		r[s] = f.Lectura.Systemctl[s]
	}
	return r, nil
}

func (f *fuenteCaso) Disco(montaje string) (int64, int64, error) {
	for _, d := range f.Discos {
		if d.Montaje == montaje {
			return d.TotalKB, d.LibreKB, nil
		}
	}
	return 0, 0, fs.ErrNotExist
}

// prueba es un lector con su fuente, listo para darle lecturas.
type prueba struct {
	f *fuenteCaso
	h *historial.Historial
	l *Lector
}

func nueva(c casos.Caso) prueba {
	h, _ := historial.Abrir("", c.Lecturas[0].Hora)
	for _, s := range c.Historial {
		cpu, ram := uint16(s.CPUMax*100+0.5), uint32(s.RAMMaxKB)
		for m := range s.Minutos {
			h.Agregar(s.Entidad, historial.Registro{Minuto: uint32(s.DesdeMin + m), Temp: 500, CPU: cpu, CPUMax: cpu, RAM: ram, RAMMax: ram, Lecturas: 30})
		}
	}
	f := &fuenteCaso{}
	return prueba{f, h, NuevoLector(f, h, "go", "prueba")}
}

func (p prueba) leer(l casos.Lectura) formato.Estado {
	p.f.Lectura = l
	if l.Consulta {
		_ = p.l.Consultar(l.MS) // que no conteste es parte de algunos casos
	}
	return p.l.Leer(l.MS, l.Hora)
}

func caso(t *testing.T, nombre string) casos.Caso {
	t.Helper()
	todos, err := casos.Estado()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range todos {
		if c.Nombre == nombre {
			return c
		}
	}
	t.Fatalf("no está el caso %s", nombre)
	return casos.Caso{}
}
