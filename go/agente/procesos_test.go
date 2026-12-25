package agente

import (
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"pidashboard/casos"
	"pidashboard/formato"
)

const cuatroNucleos = "cpu  1 1 1 1 1 1 1 1 0 0\ncpu0 1 1 1 1 1 1 1 1 0 0\ncpu1 1 1 1 1 1 1 1 1 0 0\ncpu2 1 1 1 1 1 1 1 1 0 0\ncpu3 1 1 1 1 1 1 1 1 0 0\n"

func procesosDe(archivos map[string]string, duenos map[string]string) (*fuenteCaso, *Procesos) {
	f := &fuenteCaso{casos.Lectura{Archivos: archivos}}
	l := &Lector{}
	l.duenos.Store(&duenos)
	return f, NuevosProcesos(f, l.Dueno)
}

func TestProcesosLectura(t *testing.T) {
	pruebas, err := casos.Seccion("procesos", "lectura")
	if err != nil {
		t.Fatal(err)
	}
	type lectura struct {
		MS       int64             `json:"ms"`
		Archivos map[string]string `json:"archivos"`
	}
	for _, c := range pruebas {
		t.Run(c.Nombre, func(t *testing.T) {
			var e struct {
				Duenos         map[string]string `json:"duenos"`
				Antes, Despues *lectura
			}
			if err := json.Unmarshal(c.Entrada, &e); err != nil {
				t.Fatal(err)
			}
			f, p := procesosDe(nil, e.Duenos)
			var r formato.Procesos
			for _, l := range []*lectura{e.Antes, e.Despues} {
				if l != nil {
					l.Archivos["/proc/stat"] = cuatroNucleos
					l.Archivos["/proc/self/stat"] = "no es un proceso"
					f.Archivos = l.Archivos
					r = p.Pedir(l.MS, 1798086872+l.MS/1000)
				}
			}
			for _, x := range casos.Comparar(c.Esperado, r.Procesos) {
				t.Error(x)
			}
		})
	}
}

func TestProcesosSeleccion(t *testing.T) {
	pruebas, err := casos.Seccion("procesos", "seleccion")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range pruebas {
		t.Run(c.Nombre, func(t *testing.T) {
			var e []struct {
				PID  int    `json:"pid"`
				Tics *int64 `json:"tics"`
				RAM  int64  `json:"ram_kb"`
			}
			var esperado, salen []int
			if json.Unmarshal(c.Entrada, &e) != nil || json.Unmarshal(c.Esperado, &esperado) != nil {
				t.Fatal("no se entiende el caso")
			}
			var todos []proceso
			for _, x := range e {
				todos = append(todos, proceso{pid: x.PID, ram: x.RAM, aumento: x.Tics})
			}
			for _, x := range elegir(todos) {
				salen = append(salen, x.pid)
			}
			if !reflect.DeepEqual(salen, esperado) {
				t.Errorf("salen %v\ndeben salir %v", salen, esperado)
			}
		})
	}
}

// El kernel corta el nombre a 15 bytes y puede partir una letra.
func TestNombreCortado(t *testing.T) {
	_, p := procesosDe(map[string]string{
		"/proc/7/stat":   "7 (configuracion\xc3) S 1 7 7 0 -1 0 0 0 0 0 1 1 0 0 20 0 1 0 5 0 0",
		"/proc/7/status": "RssAnon:\t 10 kB\n", "/proc/7/cgroup": "0::/\n",
	}, nil)
	b, err := json.Marshal(p.Pedir(0, 1))
	if err != nil || !strings.Contains(string(b), "\"nombre\":\"configuracion\uFFFD\"") && !strings.Contains(string(b), `"nombre":"configuracion\ufffd"`) {
		t.Errorf("%s, %v", b, err)
	}
	if n := p.Pedir(5000, 6).Procesos[0].Nombre; n != "configuracion\uFFFD" {
		t.Errorf("%q", n)
	}
}

func TestProcesosSinDatos(t *testing.T) {
	_, p := procesosDe(nil, nil)
	b, _ := json.Marshal(p.Pedir(0, 1798086872))
	if string(b) != `{"v":1,"hora":1798086872,"procesos":[]}` {
		t.Errorf("%s", b)
	}
	_, p = procesosDe(map[string]string{"/proc/7/stat": "7 (a) S 1", "/proc/8/stat": "", "/proc/9/stat": "9 a S"}, nil)
	if n := len(p.Pedir(0, 1).Procesos); n != 0 {
		t.Errorf("salieron %d procesos mal escritos", n)
	}
}

func TestPeticionesALaVez(t *testing.T) {
	_, p := procesosDe(map[string]string{"/proc/7/stat": "7 (a) S 1 7 7 0 -1 0 0 0 0 0 1 1 0 0 20 0 1 0 5 0 0", "/proc/7/status": "", "/proc/7/cgroup": "0::/\n"}, nil)
	var g sync.WaitGroup
	for i := range int64(20) {
		g.Go(func() {
			if n := len(p.Pedir(i*700, i).Procesos); n != 1 {
				t.Errorf("salieron %d", n)
			}
		})
	}
	g.Wait()
}
