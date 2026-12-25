package historial

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"pidashboard/formato"
)

const (
	minutosDia    = 1440
	diasGuardados = 30
	diasMemoria   = 7  // los que necesita la capacidad
	paraConfiar   = 60 // minutos que debe sostenerse una fecha antes de borrar algo
	archivoIDs    = "entidades.txt"
)

var nombreDia = regexp.MustCompile(`^\d{4}-\d\d-\d\d\.bin$`)

// Muestra es lo que consumió una entidad en una lectura. CPU en centésimas, RAM en kB.
type Muestra struct {
	ID  string
	CPU *int
	RAM *int64
}

// Historial se puede usar desde varias rutinas a la vez.
type Historial struct {
	mu       sync.Mutex
	carpeta  string // vacía: solo en memoria
	sinDisco error  // por qué no se guarda, si Abrir no pudo leer entidades.txt

	ids      []string
	orden    map[string]int
	escritos int // cuántos ids ya están en el disco

	memoria    []Registro // completa desde el minuto memoriaDesde
	pendientes []Registro // los que faltan de escribir
	ultimo     map[uint16]uint32
	primeroPi  uint32   // 0: ninguno
	recientes  []uint32 // los últimos minutos de _pi desde que arrancó el agente

	memoriaDesde uint32
	minuto       uint32 // el que se está juntando
	temp         uint16
	abierto      map[uint16]*acumulado

	resumen       resumen
	resumenMinuto int64
	resumenListo  bool
}

type acumulado struct {
	cpu, ram promedio
	cpuMax   uint16
	ramMax   uint32
	lecturas uint16
}

// Abrir siempre devuelve un historial que sirve. Si la carpeta no se puede usar,
// trabaja en memoria y el error dice por qué. Guardar lo vuelve a intentar, salvo que
// entidades.txt exista y no se pueda leer.
func Abrir(carpeta string, hora int64) (*Historial, error) {
	h := &Historial{carpeta: carpeta, orden: map[string]int{}, ultimo: map[uint16]uint32{}, abierto: map[uint16]*acumulado{}}
	h.agregarID(formato.Pi)
	if carpeta == "" {
		return h, nil
	}
	h.memoriaDesde = restar(hora/60, diasMemoria)
	if err := os.MkdirAll(carpeta, 0o755); err != nil {
		return h, err
	}
	if err := h.leerIDs(); err != nil {
		// Sin saber el orden guardado, escribir mezclaría los datos de los proyectos.
		h.carpeta, h.memoriaDesde, h.sinDisco = "", 0, err
		return h, err
	}
	return h, h.leerDias()
}

func restar(minuto int64, dias int64) uint32 { return uint32(max(minuto-dias*minutosDia, 0)) }

func (h *Historial) agregarID(id string) int {
	n := len(h.ids)
	h.ids = append(h.ids, id)
	h.orden[id] = n
	return n
}

// leerIDs lee entidades.txt. Un último renglón sin terminar quedó a medias por un
// apagón, y se quita.
func (h *Historial) leerIDs() error {
	ruta := filepath.Join(h.carpeta, archivoIDs)
	b, err := os.ReadFile(ruta)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	completo := b[:bytes.LastIndexByte(b, '\n')+1]
	if len(completo) < len(b) {
		if err := os.Truncate(ruta, int64(len(completo))); err != nil {
			return err
		}
	}
	for i, id := range strings.Split(strings.TrimSuffix(string(completo), "\n"), "\n") {
		if i > 0 { // la primera siempre es _pi
			h.agregarID(id)
		}
	}
	if len(completo) > 0 {
		h.escritos = len(h.ids)
	}
	return nil
}

// leerDias no borra los días viejos: el reloj puede estar mal al arrancar.
func (h *Historial) leerDias() error {
	archivos, err := os.ReadDir(h.carpeta)
	if err != nil {
		return err
	}
	var fallas []error
	for _, a := range archivos {
		if !nombreDia.MatchString(a.Name()) || a.IsDir() {
			continue
		}
		ruta := filepath.Join(h.carpeta, a.Name())
		if i, err := a.Info(); err == nil && i.Size()%Tamano != 0 {
			fallas = append(fallas, os.Truncate(ruta, i.Size()/Tamano*Tamano))
		}
		fallas = append(fallas, leerArchivo(ruta, func(r Registro) {
			h.anotarFechas(r)
			if r.Minuto >= h.memoriaDesde {
				h.memoria = append(h.memoria, r)
			}
		}))
	}
	return errors.Join(fallas...)
}

// leerArchivo se salta los registros que no son del día del archivo: están dañados, y una
// fecha equivocada echaría a perder todo lo que se calcula con ella.
func leerArchivo(ruta string, usar func(Registro)) error {
	b, err := os.ReadFile(ruta)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for ; len(b) >= Tamano; b = b[Tamano:] {
		if r := Decodificar([Tamano]byte(b)); dia(r.Minuto) == filepath.Base(ruta) {
			usar(r)
		}
	}
	return nil
}

func dia(minuto uint32) string {
	return time.Unix(int64(minuto)*60, 0).UTC().Format("2006-01-02") + ".bin"
}

func (h *Historial) anotarFechas(r Registro) {
	h.ultimo[r.Entidad] = max(h.ultimo[r.Entidad], r.Minuto)
	if r.Entidad == 0 && (h.primeroPi == 0 || r.Minuto < h.primeroPi) {
		h.primeroPi = r.Minuto
	}
}

// Orden es el número fijo de un proyecto. Si es nuevo, lo agrega.
func (h *Historial) Orden(id string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.ordenDe(id)
}

func (h *Historial) ordenDe(id string) int {
	if n, hay := h.orden[id]; hay {
		return n
	}
	n := h.agregarID(id)
	// Si no se puede escribir ahora, Guardar lo intenta otra vez y lo reporta.
	_ = h.guardarIDs()
	return n
}

// Anotar suma una lectura al minuto que se está juntando. Al empezar otro minuto,
// cierra el anterior.
func (h *Historial) Anotar(hora int64, temp *int, muestras []Muestra) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if m := uint32(max(hora, 0) / 60); m != h.minuto {
		h.cerrar()
		h.minuto, h.temp = m, nada16
	}
	h.temp = mayor16(h.temp, corto(temp))
	for _, m := range muestras {
		n := uint16(h.ordenDe(m.ID))
		a := h.abierto[n]
		if a == nil {
			a = &acumulado{cpuMax: nada16, ramMax: nada32}
			h.abierto[n] = a
		}
		a.lecturas++
		if m.CPU != nil {
			a.cpu.agregar(int64(*m.CPU), 1)
			a.cpuMax = mayor16(a.cpuMax, corto(m.CPU))
		}
		if m.RAM != nil {
			a.ram.agregar(*m.RAM, 1)
			a.ramMax = mayor32(a.ramMax, largo(m.RAM))
		}
	}
}

func (h *Historial) cerrar() {
	nums := make([]uint16, 0, len(h.abierto))
	for n := range h.abierto {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	for _, n := range nums {
		a := h.abierto[n]
		h.agregar(Registro{Minuto: h.minuto, Entidad: n, Temp: h.temp, CPU: a.cpu.corto(), CPUMax: a.cpuMax,
			RAM: a.ram.largo(), RAMMax: a.ramMax, Lecturas: a.lecturas})
	}
	clear(h.abierto)
}

// Agregar guarda un minuto ya cerrado.
func (h *Historial) Agregar(id string, r Registro) {
	h.mu.Lock()
	defer h.mu.Unlock()
	r.Entidad = uint16(h.ordenDe(id))
	h.agregar(r)
}

func (h *Historial) agregar(r Registro) {
	h.anotarFechas(r)
	h.resumenListo = false
	h.memoria = append(h.memoria, r)
	if r.Entidad == 0 {
		h.recientes = append(h.recientes, r.Minuto)
		h.recientes = h.recientes[max(len(h.recientes)-paraConfiar, 0):]
	}
	if h.carpeta != "" {
		h.pendientes = append(h.pendientes, r)
		if corte := restar(int64(r.Minuto), 1); h.pendientes[0].Minuto < corte {
			h.pendientes = slices.DeleteFunc(h.pendientes, func(p Registro) bool { return p.Minuto < corte })
		}
	}
	h.olvidar()
}

// fechaFirme es el minuto más antiguo de la última hora anotada. Con él se decide qué ya
// es viejo: así, un reloj que se adelanta un rato no borra nada.
func (h *Historial) fechaFirme() (uint32, bool) {
	if len(h.recientes) < paraConfiar {
		return 0, false
	}
	return slices.Min(h.recientes), true
}

// olvidar saca de la memoria lo que ya no hace falta, una vez cada tanto.
func (h *Historial) olvidar() {
	minuto, firme := h.fechaFirme()
	if !firme {
		return
	}
	dias := int64(diasMemoria)
	if h.carpeta == "" {
		dias = diasGuardados
	}
	const cadaCuanto = 60
	if corte := restar(int64(minuto), dias); corte > h.memoriaDesde+cadaCuanto {
		h.memoria = slices.DeleteFunc(h.memoria, func(r Registro) bool { return r.Minuto < corte })
		h.memoriaDesde = corte
	}
}

func (h *Historial) guardarIDs() error {
	if h.carpeta == "" || h.escritos == len(h.ids) {
		return nil
	}
	texto := strings.Join(h.ids[h.escritos:], "\n") + "\n"
	if err := agregarA(filepath.Join(h.carpeta, archivoIDs), []byte(texto), 1); err != nil {
		return err
	}
	h.escritos = len(h.ids)
	return nil
}

// Guardar escribe los minutos cerrados que falten. Lo que no se pueda escribir se
// queda para la siguiente vez, un día como máximo.
func (h *Historial) Guardar() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.sinDisco != nil {
		return h.sinDisco
	}
	if h.carpeta == "" || len(h.pendientes) == 0 && h.escritos == len(h.ids) {
		return nil
	}
	if err := os.MkdirAll(h.carpeta, 0o755); err != nil {
		return err
	}
	// Primero los nombres: un registro nunca debe apuntar a uno que no existe.
	if err := h.guardarIDs(); err != nil {
		return err
	}
	porDia := map[string][]byte{}
	for _, r := range h.pendientes {
		b := r.Codificar()
		porDia[dia(r.Minuto)] = append(porDia[dia(r.Minuto)], b[:]...)
	}
	var fallas []error
	for _, nombre := range slices.Sorted(maps.Keys(porDia)) {
		if err := agregarA(filepath.Join(h.carpeta, nombre), porDia[nombre], Tamano); err != nil {
			fallas = append(fallas, err)
			continue
		}
		h.pendientes = slices.DeleteFunc(h.pendientes, func(r Registro) bool { return dia(r.Minuto) == nombre })
	}
	return errors.Join(append(fallas, h.borrarViejos())...)
}

// borrarViejos quita los días que pasaron de 30.
func (h *Historial) borrarViejos() error {
	minuto, firme := h.fechaFirme()
	if !firme {
		return nil
	}
	archivos, err := os.ReadDir(h.carpeta)
	if err != nil {
		return err
	}
	viejo := dia(restar(int64(minuto), diasGuardados))
	var fallas []error
	for _, a := range archivos {
		if nombreDia.MatchString(a.Name()) && !a.IsDir() && a.Name() < viejo {
			fallas = append(fallas, os.Remove(filepath.Join(h.carpeta, a.Name())))
		}
	}
	return errors.Join(fallas...)
}

// agregarA escribe al final del archivo, alineado a un múltiplo de unidad. Si se
// queda a medias, por ejemplo con el disco lleno, lo deja como estaba.
func agregarA(ruta string, b []byte, unidad int64) (err error) {
	f, err := os.OpenFile(ruta, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	i, err := f.Stat()
	if err != nil {
		return err
	}
	fin := i.Size() / unidad * unidad
	if _, err := f.WriteAt(b, fin); err != nil {
		return errors.Join(fmt.Errorf("no se pudo guardar el historial: %w", err), f.Truncate(fin))
	}
	return f.Sync()
}

// Cerrar guarda todo, también el minuto que se estaba juntando.
func (h *Historial) Cerrar() error {
	h.mu.Lock()
	h.cerrar()
	h.mu.Unlock()
	return h.Guardar()
}

// ConRegistros son los proyectos con algún registro en los últimos 30 días.
func (h *Historial) ConRegistros(hora int64) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	corte := restar(hora/60, diasGuardados)
	var ids []string
	for n, id := range h.ids {
		if u, hay := h.ultimo[uint16(n)]; n > 0 && hay && u > corte {
			ids = append(ids, id)
		}
	}
	return ids
}
