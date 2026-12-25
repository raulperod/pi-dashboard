// Package historial guarda el consumo de cada minuto durante 30 días. El formato de
// los archivos está en la sección 7 de comun/formato.md.
package historial

import "encoding/binary"

// Tamano de un registro en el disco.
const Tamano = 24

// Los valores que significan «sin dato».
const (
	nada16 = 0xFFFF
	nada32 = 0xFFFFFFFF
)

// Registro es un minuto de una entidad. La temperatura va en décimas, la CPU en
// centésimas y la RAM en kB.
type Registro struct {
	Minuto                     uint32
	Entidad, Temp, CPU, CPUMax uint16
	RAM, RAMMax                uint32
	Lecturas                   uint16
}

func (r Registro) Codificar() (b [Tamano]byte) {
	e := binary.LittleEndian
	e.PutUint32(b[0:], r.Minuto)
	e.PutUint16(b[4:], r.Entidad)
	e.PutUint16(b[6:], r.Temp)
	e.PutUint16(b[8:], r.CPU)
	e.PutUint16(b[10:], r.CPUMax)
	e.PutUint32(b[12:], r.RAM)
	e.PutUint32(b[16:], r.RAMMax)
	e.PutUint16(b[20:], r.Lecturas)
	return b
}

func Decodificar(b [Tamano]byte) Registro {
	e := binary.LittleEndian
	return Registro{
		Minuto: e.Uint32(b[0:]), Entidad: e.Uint16(b[4:]), Temp: e.Uint16(b[6:]),
		CPU: e.Uint16(b[8:]), CPUMax: e.Uint16(b[10:]),
		RAM: e.Uint32(b[12:]), RAMMax: e.Uint32(b[16:]), Lecturas: e.Uint16(b[20:]),
	}
}

// corto y largo convierten un dato que puede faltar a como se guarda.
func corto(v *int) uint16 {
	if v == nil {
		return nada16
	}
	return uint16(min(max(*v, 0), nada16-1))
}

func largo(v *int64) uint32 {
	if v == nil {
		return nada32
	}
	return uint32(min(max(*v, 0), nada32-1))
}

// promedio junta valores enteros con su peso y redondea la mitad hacia arriba.
type promedio struct{ suma, n int64 }

func (p *promedio) agregar(v, peso int64) { p.suma += v * peso; p.n += peso }

func (p promedio) valor() (int64, bool) {
	if p.n == 0 {
		return 0, false
	}
	return (2*p.suma + p.n) / (2 * p.n), true
}

func (p promedio) corto() uint16 {
	if v, hay := p.valor(); hay {
		return uint16(v)
	}
	return nada16
}

func (p promedio) largo() uint32 {
	if v, hay := p.valor(); hay {
		return uint32(v)
	}
	return nada32
}

// mayor16 y mayor32 devuelven el máximo, sin contar los que no tienen dato.
func mayor16(a, b uint16) uint16 {
	if a == nada16 || (b != nada16 && b > a) {
		return b
	}
	return a
}

func mayor32(a, b uint32) uint32 {
	if a == nada32 || (b != nada32 && b > a) {
		return b
	}
	return a
}
