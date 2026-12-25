// Package casos lee los casos de prueba de comun/casos. Solo lo usan las pruebas.
// Las reglas están en comun/casos/LEEME.md.
package casos

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Caso es uno de /v1/estado, ya mezclado con su base.
type Caso struct {
	Nombre    string
	Lecturas  []Lectura
	Historial []Serie
	Esperado  any
}

// Lectura es lo que el agente encuentra en la Pi en un momento.
type Lectura struct {
	MS, Hora int64
	Consulta bool // si en esta lectura le pregunta a systemctl
	Archivos map[string]string
	// Systemctl va de cada servicio a su respuesta; nil si no contestó.
	Systemctl map[string]string
	Discos    []Disco
}

type Disco struct {
	Montaje string `json:"montaje"`
	TotalKB int64  `json:"total_kb"`
	LibreKB int64  `json:"libre_kb"`
}

// Serie son varios minutos seguidos e iguales del historial.
type Serie struct {
	Entidad  string  `json:"entidad"`
	DesdeMin int64   `json:"desde_min"`
	Minutos  int64   `json:"minutos"`
	CPUMax   float64 `json:"cpu_max"`
	RAMMaxKB int64   `json:"ram_max_kb"`
}

// Prueba es una de las secciones de los demás archivos.
type Prueba struct {
	Nombre   string          `json:"nombre"`
	Entrada  json.RawMessage `json:"entrada"`
	Esperado json.RawMessage `json:"esperado"`
}

type objeto = map[string]any

func carpeta() string {
	_, aqui, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(aqui), "..", "..", "comun", "casos")
}

// Seccion devuelve las pruebas de una sección, por ejemplo «kb» de textos.json.
func Seccion(archivo, seccion string) ([]Prueba, error) {
	b, err := os.ReadFile(filepath.Join(carpeta(), archivo+".json"))
	if err != nil {
		return nil, err
	}
	var todas map[string][]Prueba
	if err := json.Unmarshal(b, &todas); err != nil {
		return nil, fmt.Errorf("%s: %w", archivo, err)
	}
	p, hay := todas[seccion]
	if !hay {
		return nil, fmt.Errorf("%s no tiene la sección %s", archivo, seccion)
	}
	return p, nil
}

// Estado devuelve todos los casos de /v1/estado.
func Estado() ([]Caso, error) {
	rutas, err := filepath.Glob(filepath.Join(carpeta(), "estado", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(rutas)
	var todos []Caso
	for _, ruta := range rutas {
		nombre := strings.TrimSuffix(filepath.Base(ruta), ".json")
		c, err := leer(nombre)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", nombre, err)
		}
		todos = append(todos, c)
	}
	return todos, nil
}

func leerObjeto(nombre string) (objeto, error) {
	b, err := os.ReadFile(filepath.Join(carpeta(), "estado", nombre+".json"))
	if err != nil {
		return nil, err
	}
	var o objeto
	return o, json.Unmarshal(b, &o)
}

func leer(nombre string) (Caso, error) {
	o, err := leerObjeto(nombre)
	if err != nil {
		return Caso{}, err
	}
	esperado := o["esperado"]
	delete(o, "esperado")
	if base, hay := o["base"].(string); hay {
		b, err := leerObjeto(base)
		if err != nil {
			return Caso{}, err
		}
		delete(b, "esperado")
		o = mezclar(b, o).(objeto)
	}
	c := Caso{Nombre: nombre, Esperado: esperado}
	if err := convertir(o["historial"], &c.Historial); err != nil {
		return c, err
	}

	agregar := func(lectura any, consulta bool) error {
		l, err := nuevaLectura(lectura.(objeto))
		l.Consulta = consulta
		c.Lecturas = append(c.Lecturas, l)
		return err
	}
	if o["antes"] != nil {
		antes := mezclar(o["comun"], o["antes"])
		if err := agregar(antes, true); err != nil {
			return c, err
		}
		entre, _ := o["entre"].([]any)
		for _, e := range entre {
			if err := agregar(mezclar(antes, e), false); err != nil {
				return c, err
			}
		}
	}
	return c, agregar(mezclar(o["comun"], o["despues"]), true)
}

func nuevaLectura(o objeto) (Lectura, error) {
	var l Lectura
	var crudo struct {
		MS        int64             `json:"ms"`
		Hora      int64             `json:"hora"`
		Archivos  map[string]any    `json:"archivos"`
		Systemctl map[string]string `json:"systemctl"`
		Discos    []Disco           `json:"discos"`
	}
	if err := convertir(o, &crudo); err != nil {
		return l, err
	}
	l = Lectura{MS: crudo.MS, Hora: crudo.Hora, Systemctl: crudo.Systemctl, Discos: crudo.Discos, Archivos: map[string]string{}}
	for ruta, contenido := range crudo.Archivos {
		if texto, es := contenido.(string); es {
			l.Archivos[ruta] = texto
			continue
		}
		b, err := json.Marshal(contenido)
		if err != nil {
			return l, err
		}
		l.Archivos[ruta] = string(b)
	}
	return l, nil
}

// mezclar aplica el parche encima: los objetos se mezclan, lo demás se reemplaza
// y null borra. No cambia ninguno de los dos.
func mezclar(base, parche any) any {
	b, esB := base.(objeto)
	p, esP := parche.(objeto)
	if !esB || !esP {
		return parche
	}
	r := objeto{}
	for k, v := range b {
		r[k] = v
	}
	for k, v := range p {
		if v == nil {
			delete(r, k)
		} else {
			r[k] = mezclar(r[k], v)
		}
	}
	return r
}

func convertir(de, a any) error {
	b, err := json.Marshal(de)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, a)
}

// Comparar devuelve las diferencias, una por texto. Solo revisa lo que aparece en
// esperado; las listas se comparan completas.
func Comparar(esperado, real any) []string {
	var e, r any
	if err := convertir(esperado, &e); err != nil {
		return []string{err.Error()}
	}
	if err := convertir(real, &r); err != nil {
		return []string{err.Error()}
	}
	return comparar(e, r, "")
}

func comparar(e, r any, ruta string) []string {
	switch e := e.(type) {
	case objeto:
		o, es := r.(objeto)
		if !es {
			break
		}
		var f []string
		llaves := make([]string, 0, len(e))
		for k := range e {
			llaves = append(llaves, k)
		}
		sort.Strings(llaves)
		for _, k := range llaves {
			sub := strings.TrimPrefix(ruta+"."+k, ".")
			v, hay := o[k]
			if !hay {
				f = append(f, sub+": falta")
				continue
			}
			f = append(f, comparar(e[k], v, sub)...)
		}
		return f
	case []any:
		l, es := r.([]any)
		if !es {
			break
		}
		if len(l) != len(e) {
			return []string{fmt.Sprintf("%s: debe tener %d elementos y tiene %d", ruta, len(e), len(l))}
		}
		var f []string
		for i := range e {
			f = append(f, comparar(e[i], l[i], fmt.Sprintf("%s[%d]", ruta, i))...)
		}
		return f
	default:
		if e == r {
			return nil
		}
	}
	return []string{fmt.Sprintf("%s: debe ser %s y es %s", ruta, texto(e), texto(r))}
}

func texto(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
