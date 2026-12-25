package agente

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"pidashboard/formato"
)

const (
	cgroups          = "/sys/fs/cgroup"
	carpetaUnidades  = "/etc/systemd/system"
	frescoS          = 60     // un inventario más viejo ya no explica un contenedor nuevo
	reinicioReciente = 600000 // ms
	largoIDCorto     = 12
)

var sufijos = []string{"-tunel", "-caddy", "-https", "-respaldo", "-restauracion", "-copia", "-v2"}

// servicio es lo que se sabe de un servicio, del sistema o del usuario.
type servicio struct {
	ID         string `json:"id"`
	Activo     string `json:"activo"`
	Sub        string `json:"sub"`
	Habilitado string `json:"habilitado"`
	Cgroup     string `json:"cgroup"`
}

type contenedor struct {
	ID         string  `json:"id"`
	Nombre     string  `json:"nombre"`
	Grupo      *string `json:"grupo"`
	Estado     string  `json:"estado"`
	Salud      *string `json:"salud"`
	Reinicios  int64   `json:"reinicios"`
	SinMemoria bool    `json:"sin_memoria"`
	Salida     int64   `json:"salida"`
	Politica   string  `json:"politica"`
}

type inventario struct {
	V            int          `json:"v"`
	Hora         *int64       `json:"hora"`
	Contenedores []contenedor `json:"contenedores"`
	Servicios    []servicio   `json:"servicios"`
}

type configuracion struct {
	Nombres map[string]string `json:"nombres"`
	Juntar  map[string]string `json:"juntar"`
	Ocultar []string          `json:"ocultar"`
	Sufijos []string          `json:"sufijos"`
}

// archivoJSON relee un archivo y lo interpreta solo cuando cambia.
type archivoJSON struct{ antes []byte }

// leer devuelve true si el archivo cambió y se pudo interpretar en destino.
func (a *archivoJSON) leer(b []byte, destino any) bool {
	if a.antes != nil && bytes.Equal(a.antes, b) {
		return false
	}
	a.antes = append([]byte{}, b...)
	return bytes.HasPrefix(bytes.TrimSpace(b), []byte("{")) && json.Unmarshal(b, destino) == nil
}

// seguidor recuerda qué servicios corrían en la consulta anterior. Con eso sabe desde
// cuándo repartir el consumo de uno que acaba de aparecer.
type seguidor struct {
	consultado bool
	momento    int64
	corren     map[string]bool
	// Lo que descubrió la última consulta. Solo sirve para la siguiente lectura.
	nuevos  map[string]int64 // cuándo se supo por última vez que no corrían
	primera bool             // no se sabe desde cuándo corren
}

func (s *seguidor) consulta(momento int64, lista []servicio) {
	corren := map[string]bool{}
	s.nuevos = map[string]int64{}
	for _, x := range lista {
		if x.Cgroup == "" {
			continue
		}
		corren[x.ID] = true
		if s.consultado && !s.corren[x.ID] {
			s.nuevos[x.ID] = s.momento
		}
	}
	s.primera = !s.consultado
	s.consultado, s.corren, s.momento = true, corren, momento
}

func (s *seguidor) leido() { s.nuevos, s.primera = nil, false }

// memoria es lo que el lector recuerda para saber qué hay en la Pi.
type memoria struct {
	archivoInventario, archivoConfig archivoJSON

	config       configuracion
	hora         *int64 // la del último inventario
	contenedores []contenedor
	conocidos    bool // si ya hubo una lista de contenedores
	dockerAlDia  bool // si el último inventario trae la lista de contenedores
	deUsuario    []servicio
	delSistema   []servicio

	usuario, sistema seguidor
	reinicios        map[string]int64
	subieron         map[string]int64 // cuándo subieron, en ms
}

// Consultar pregunta a systemctl por los servicios. Si no contesta, se conserva lo
// último que dijo.
func (l *Lector) Consultar(ms int64) error {
	archivos, err := l.f.Lista(carpetaUnidades)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	nombres := slices.DeleteFunc(archivos, func(n string) bool {
		return !strings.HasSuffix(n, ".service") || strings.Contains(n, "@.")
	})
	respuestas := map[string]string{}
	if len(nombres) > 0 { // sin nombres, systemctl habla de sí mismo
		if respuestas, err = l.f.Systemctl(nombres); err != nil {
			return err
		}
	}
	lista := []servicio{}
	vistos := map[string]bool{}
	for _, n := range nombres {
		d := map[string]string{}
		for r := range strings.Lines(respuestas[n]) {
			clave, valor, _ := strings.Cut(strings.TrimRight(r, "\n"), "=")
			d[clave] = valor
		}
		if d["LoadState"] != "loaded" || !strings.HasPrefix(d["FragmentPath"], carpetaUnidades+"/") || vistos[d["Id"]] {
			continue
		}
		vistos[d["Id"]] = true
		lista = append(lista, servicio{ID: d["Id"], Activo: d["ActiveState"], Sub: d["SubState"], Habilitado: d["UnitFileState"], Cgroup: d["ControlGroup"]})
	}
	l.m.delSistema = lista
	l.m.sistema.consulta(ms, lista)
	return nil
}

func (l *Lector) leerConfiguracion() {
	b, err := l.f.Leer(l.rutaProyectos)
	if errors.Is(err, fs.ErrNotExist) {
		l.m.config, l.m.archivoConfig = configuracion{}, archivoJSON{}
		return
	}
	var c configuracion
	if err == nil && l.m.archivoConfig.leer(b, &c) {
		l.m.config = c
	}
}

func (l *Lector) leerInventario(ms int64) {
	b, err := l.f.Leer(l.rutaInventario)
	if err != nil {
		return
	}
	var i inventario
	if !l.m.archivoInventario.leer(b, &i) || i.V != formato.Version || i.Hora == nil {
		return
	}
	m := &l.m
	m.hora = i.Hora
	if i.Servicios != nil {
		m.deUsuario = i.Servicios
		m.usuario.consulta(*i.Hora, i.Servicios)
	}
	m.dockerAlDia = i.Contenedores != nil
	if !m.dockerAlDia {
		return
	}
	m.contenedores, m.conocidos = i.Contenedores, true
	reinicios, subieron := map[string]int64{}, map[string]int64{}
	for _, c := range i.Contenedores {
		reinicios[c.ID] = c.Reinicios
		if antes, hay := m.reinicios[c.ID]; hay && c.Reinicios > antes {
			subieron[c.ID] = ms
		} else if cuando, hay := m.subieron[c.ID]; hay {
			subieron[c.ID] = cuando
		}
	}
	m.reinicios, m.subieron = reinicios, subieron
}

// familia quita los sufijos conocidos: «cursos-aula-tunel» es de «cursos-aula».
func (c configuracion) familia(nombre string) string {
	todos := slices.Concat(sufijos, c.Sufijos)
	for quitado := true; quitado; {
		quitado = false
		for _, s := range todos {
			if s != "" && len(nombre) > len(s) && strings.HasSuffix(nombre, s) {
				nombre, quitado = strings.TrimSuffix(nombre, s), true
			}
		}
	}
	return nombre
}

// proyecto dice a cuál pertenece un nombre; vacío si va en el sistema. El nombre puede salir
// de la etiqueta de una imagen ajena, y el id se guarda en un renglón de entidades.txt.
func (c configuracion) proyecto(nombre string) string {
	id := c.familia(strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return '-'
		}
		return r
	}, nombre))
	if otro, hay := c.Juntar[id]; hay {
		id = otro
	}
	if id == formato.Pi {
		id = "pi" // el otro es el total del equipo
	}
	if slices.Contains(c.Ocultar, id) {
		return ""
	}
	return id
}

// parte es una de las piezas de un proyecto, con lo que hace falta para sumarla.
type parte struct {
	formato.Parte
	proyecto   string // vacío: sistema
	permanente bool
	cgroup     string // vacío: no corre
	cpu        *int   // centésimas
	cache      *int64
	limite     *int64

	servicio *seguidor // nil en los contenedores
	paso     int64     // ms entre los que se reparte su CPU, si acaba de aparecer
}

func (l *Lector) partes(ms, hora int64) []parte {
	var todas []parte
	servicios := func(lista []servicio, tipo string, s *seguidor, edad func(int64) int64) {
		for _, x := range lista {
			p := parte{Parte: formato.Parte{Nombre: x.ID, Tipo: tipo, Estado: x.estado()}, cgroup: x.Cgroup, servicio: s,
				permanente: x.Habilitado == "enabled" || x.Habilitado == "enabled-runtime"}
			nombre := strings.TrimSuffix(x.ID, ".service")
			if x.ID != "docker.service" && !strings.HasPrefix(nombre, "pi-dashboard") {
				p.proyecto = l.m.config.proyecto(nombre)
			}
			if desde, nuevo := s.nuevos[x.ID]; nuevo {
				p.paso = edad(desde)
			}
			todas = append(todas, p)
		}
	}
	servicios(l.m.delSistema, "systemd", &l.m.sistema, func(desde int64) int64 { return ms - desde })
	servicios(l.m.deUsuario, "usuario", &l.m.usuario, func(desde int64) int64 { return (hora - desde) * 1000 })

	corriendo := l.cgroupsDeDocker()
	conocidos := map[string]bool{}
	for _, c := range l.m.contenedores {
		conocidos[c.ID] = true
		cuando, subio := l.m.subieron[c.ID]
		proyecto := "" // suelto y sin política de reinicio: es de paso
		if c.Grupo != nil && *c.Grupo != "" {
			proyecto = l.m.config.proyecto(*c.Grupo)
		} else if c.permanente() {
			proyecto = l.m.config.proyecto(c.Nombre)
		}
		todas = append(todas, parte{
			Parte:      formato.Parte{Nombre: c.Nombre, Tipo: "docker", Estado: c.estado(subio && ms-cuando < reinicioReciente)},
			permanente: c.permanente(), cgroup: corriendo[c.ID], proyecto: proyecto,
		})
	}
	sinNombre := formato.SinIdentificar
	if l.m.dockerAlDia && hora-*l.m.hora <= frescoS {
		sinNombre = "" // su aviso viene en camino
	}
	for id, cgroup := range corriendo {
		if !conocidos[id] {
			todas = append(todas, parte{Parte: formato.Parte{Nombre: id[:min(largoIDCorto, len(id))], Tipo: "docker", Estado: formato.Activo}, cgroup: cgroup, proyecto: sinNombre})
		}
	}
	slices.SortStableFunc(todas, func(a, b parte) int { return strings.Compare(a.Nombre, b.Nombre) })
	return todas
}

// cgroupsDeDocker busca los contenedores que corren: del ID a su cgroup.
func (l *Lector) cgroupsDeDocker() map[string]string {
	r := map[string]string{}
	usuarios, _ := l.f.Lista(cgroups + "/user.slice")
	for _, u := range usuarios {
		if !strings.HasPrefix(u, "user-") || !strings.HasSuffix(u, ".slice") {
			continue
		}
		servicios, _ := l.f.Lista(cgroups + "/user.slice/" + u)
		for _, s := range servicios {
			if !strings.HasPrefix(s, "user@") || !strings.HasSuffix(s, ".service") {
				continue
			}
			carpeta := "/user.slice/" + u + "/" + s + "/user.slice"
			lista, _ := l.f.Lista(cgroups + carpeta)
			for _, c := range lista {
				id, docker := strings.CutPrefix(c, "docker-")
				id, scope := strings.CutSuffix(id, ".scope")
				if docker && scope {
					r[id] = carpeta + "/" + c
				}
			}
		}
	}
	return r
}

func (s servicio) estado() string {
	switch {
	case s.Activo == "failed" || strings.HasPrefix(s.Sub, "auto-restart"):
		return formato.Falla
	case slices.Contains([]string{"active", "reloading", "activating", "deactivating"}, s.Activo):
		return formato.Activo
	}
	return formato.Apagado
}

func (c contenedor) permanente() bool { return c.Politica != "" && c.Politica != "no" }

func (c contenedor) estado(reinicioHacePoco bool) string {
	corre := c.Estado == "running"
	switch {
	case c.Estado == "restarting",
		corre && c.Salud != nil && *c.Salud == "unhealthy",
		!corre && c.SinMemoria,
		reinicioHacePoco,
		!corre && !c.permanente() && !slices.Contains([]int64{0, 130, 137, 143}, c.Salida):
		return formato.Falla
	case corre:
		return formato.Activo
	}
	return formato.Apagado
}

// medir lee el consumo de una parte. Si su carpeta ya no existe, no consume nada; si
// existe y no se puede leer, no se sabe.
func (l *Lector) medir(p *parte, antes, ahora *contadores, nucleos int64) {
	cero, nada := 0, int64(0)
	apagada := func() { p.cpu, p.RAMKB, p.cache, p.limite = &cero, &nada, &nada, nil }
	if p.cgroup == "" {
		apagada()
		return
	}
	carpeta := cgroups + p.cgroup
	detalle := campos(l.f, carpeta+"/memory.stat")
	var uso *int64
	if v, hay := campos(l.f, carpeta+"/cpu.stat")["usage_usec"]; hay {
		uso = &v
	}
	if detalle == nil || uso == nil {
		if _, err := l.f.Lista(carpeta); errors.Is(err, fs.ErrNotExist) {
			apagada()
			return
		}
	}

	ahora.partes[p.cgroup] = uso
	if detalle != nil {
		cache := detalle["active_file"] + detalle["inactive_file"] + detalle["slab_reclaimable"]
		// memory.current no sirve: trae hasta 1 MB por núcleo que el kernel apartó y nadie usa.
		total, completo := int64(0), true
		for _, c := range []string{"anon", "file", "kernel", "sock"} {
			v, hay := detalle[c]
			total, completo = total+v, completo && hay
		}
		if completo {
			ram := max(total-cache, 0) / 1024
			p.RAMKB = &ram
		}
		cache /= 1024
		p.cache = &cache
	}
	if limite := numero(l.f, carpeta+"/memory.max"); limite != nil { // «max» no es un número
		*limite /= 1024
		p.limite = limite
	}
	if antes == nil || p.servicio != nil && p.servicio.primera {
		return // no se sabe cuánto llevaba
	}
	previos := antes.partes
	if p.paso > 0 {
		previos = nil // acaba de aparecer: cuenta todo lo que lleva
	}
	if a := aumento(previos, p.cgroup, uso); a != nil {
		p.cpu = porcentaje(*a, max(ahora.ms-antes.ms, p.paso)*1000*nucleos)
	}
}

// suma da nil si falta algún dato.
func suma[T int | int64](v []*T) *T {
	var total T
	for _, x := range v {
		if x == nil {
			return nil
		}
		total += *x
	}
	return &total
}

// armar junta las partes de un proyecto.
func (c configuracion) armar(id string, partes []parte) (formato.Proyecto, *int) {
	p := formato.Proyecto{ID: id, Nombre: id, Partes: []formato.Parte{}}
	if n, hay := c.Nombres[id]; hay && n != "" {
		p.Nombre = n
	}
	if id == formato.SinIdentificar {
		p.Nombre = "sin identificar"
	}
	var cpu []*int
	var ram, cache []*int64
	var permanentes, permanentesActivas, activas int
	falla := false
	for _, x := range partes {
		cpu, ram, cache = append(cpu, x.cpu), append(ram, x.RAMKB), append(cache, x.cache)
		if x.limite != nil && (p.LimiteKB == nil || *x.limite > *p.LimiteKB) {
			p.LimiteKB = x.limite
		}
		falla = falla || x.Estado == formato.Falla
		if x.Estado == formato.Activo {
			activas++
		}
		if x.permanente {
			permanentes++
			if x.Estado == formato.Activo {
				permanentesActivas++
			}
		}
		x.CPUPct = formato.Pct(x.cpu)
		p.Partes = append(p.Partes, x.Parte)
	}
	switch {
	case falla:
		p.Estado = formato.Falla
	case permanentes > 0 && permanentesActivas == permanentes, permanentes == 0 && activas > 0:
		p.Estado = formato.Activo
	case permanentesActivas > 0:
		p.Estado = formato.Incompleto
	default:
		p.Estado = formato.Apagado
	}
	total := suma(cpu)
	if total != nil {
		*total = min(*total, 10000)
	}
	p.CPUPct, p.RAMKB, p.CacheKB = formato.Pct(total), suma(ram), suma(cache)
	return p, total
}

// Dueno dice de qué proyecto es un cgroup, o el que lo contiene. Se puede llamar desde
// cualquier rutina.
func (l *Lector) Dueno(cgroup string) *string {
	duenos := l.duenos.Load()
	if duenos == nil {
		return nil
	}
	for cgroup != "" {
		if id, hay := (*duenos)[cgroup]; hay {
			if id == "" {
				return nil
			}
			return &id
		}
		cgroup = cgroup[:max(strings.LastIndexByte(cgroup, '/'), 0)]
	}
	return nil
}
