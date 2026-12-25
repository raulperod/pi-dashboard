// Package agente lee la Raspberry Pi y contesta a la ventana. Las reglas están en
// comun/formato.md.
package agente

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// Fuente es de donde sale todo lo que el agente lee. En la Pi es el sistema; en las
// pruebas, un caso de comun/casos.
type Fuente interface {
	// Leer devuelve un archivo. Si no existe, el error es fs.ErrNotExist.
	Leer(ruta string) ([]byte, error)
	// Lista devuelve los nombres de una carpeta, en orden.
	Lista(carpeta string) ([]string, error)
	// Systemctl devuelve lo que dice «systemctl show» de cada servicio.
	Systemctl(servicios []string) (map[string]string, error)
	Disco(montaje string) (totalKB, libreKB int64, err error)
}

// texto lee un archivo sin espacios ni bytes nulos al final; nil si no se puede.
func texto(f Fuente, ruta string) *string {
	b, err := f.Leer(ruta)
	if err != nil {
		return nil
	}
	s := string(bytes.TrimRight(b, "\x00 \n"))
	return &s
}

func numero(f Fuente, ruta string) *int64 {
	s := texto(f, ruta)
	if s == nil {
		return nil
	}
	return aNumero(*s)
}

func aNumero(s string) *int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

// campos lee un archivo de renglones «nombre valor», como memory.stat o meminfo.
func campos(f Fuente, ruta string) map[string]int64 {
	b, err := f.Leer(ruta)
	if err != nil {
		return nil
	}
	m := map[string]int64{}
	for r := range strings.Lines(string(b)) {
		p := strings.Fields(r)
		if len(p) < 2 {
			continue
		}
		if n := aNumero(p[1]); n != nil {
			m[strings.TrimSuffix(p[0], ":")] = *n
		}
	}
	return m
}

// separarServicios reparte la salida de «systemctl show»: un bloque por servicio, en el
// orden en que se pidieron.
func separarServicios(salida string, servicios []string) (map[string]string, error) {
	bloques := strings.Split(strings.TrimSpace(salida), "\n\n")
	if len(bloques) != len(servicios) {
		return nil, fmt.Errorf("systemctl contestó por %d servicios y se preguntó por %d", len(bloques), len(servicios))
	}
	r := map[string]string{}
	for i, s := range servicios {
		r[s] = bloques[i]
	}
	return r, nil
}
