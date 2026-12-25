//go:build linux && agentes

// Package comparar corre los dos agentes ya compilados en Linux y revisa que se porten
// igual. Uso: blood/compilar-agente.sh comparar.
package comparar

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"pidashboard/formato"
)

// Los programas llegan por variables; el que falte no se prueba.
var programas = []struct{ nombre, variable string }{{"go", "PD_GO"}, {"blood", "PD_BLOOD"}}

type agente struct {
	nombre, direccion, datos string
	c                        *exec.Cmd
	errores                  *strings.Builder
}

// arrancar levanta un agente. Con comandos distinto de "", ahí está su systemctl.
func arrancar(t *testing.T, nombre, programa, datos, comandos string) *agente {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	a := &agente{nombre: nombre, direccion: l.Addr().String(), datos: datos, errores: &strings.Builder{}}
	l.Close()
	a.c = exec.Command(programa, "-escuchar", a.direccion, "-datos", datos, "-inventario", filepath.Join(datos, "../inventario.json"), "-proyectos", filepath.Join(datos, "../proyectos.json"))
	a.c.Stderr = a.errores
	if comandos != "" {
		a.c.Env = append(os.Environ(), "PATH="+comandos+":"+os.Getenv("PATH"))
	}
	if err := a.c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.c.Process.Kill(); a.c.Wait() })
	for limite := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if codigo, _ := a.pedir("GET", "/v1/estado"); codigo == 200 {
			return a
		}
		if time.Now().After(limite) {
			t.Fatalf("%s no contesta: %s", nombre, a.errores)
		}
	}
}

func (a *agente) pedir(metodo, ruta string) (int, string) { return a.mandar(metodo, ruta, "") }

func (a *agente) mandar(metodo, ruta, cuerpo string) (int, string) {
	return a.mandarA(a.direccion, metodo, ruta, cuerpo)
}

func (a *agente) mandarA(host, metodo, ruta, cuerpo string) (int, string) {
	r, err := http.NewRequest(metodo, "http://"+a.direccion+ruta, strings.NewReader(cuerpo))
	if err != nil {
		return 0, err.Error()
	}
	r.Host = host
	r.Close = true // cada petición, en su propia conexión
	w, err := (&http.Client{Timeout: 15 * time.Second}).Do(r)
	if err != nil {
		return 0, err.Error()
	}
	defer w.Body.Close()
	b, _ := io.ReadAll(w.Body)
	return w.StatusCode, string(b)
}

func (a *agente) estado(t *testing.T) (e formato.Estado) {
	t.Helper()
	codigo, cuerpo := a.pedir("GET", "/v1/estado")
	if codigo != 200 || json.Unmarshal([]byte(cuerpo), &e) != nil {
		t.Fatalf("%s: %d %s", a.nombre, codigo, cuerpo)
	}
	return e
}

func cada(t *testing.T, f func(t *testing.T, nombre, programa string)) {
	for _, p := range programas {
		if ruta := os.Getenv(p.variable); ruta != "" {
			t.Run(p.nombre, func(t *testing.T) { t.Parallel(); f(t, p.nombre, ruta) })
		}
	}
}

// carpeta es una Pi pequeña: un servicio que no existe en este contenedor y dos nombres.
func carpeta(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	os.WriteFile(d+"/inventario.json", fmt.Appendf(nil, `{"v":1,"hora":%d,"contenedores":[],"servicios":[{"id":"uno.service","activo":"active","sub":"running","habilitado":"enabled","cgroup":"/no-existe"}]}`, time.Now().Unix()), 0o644)
	os.WriteFile(d+"/proyectos.json", []byte(`{"nombres":{"uno":"El primero"}}`), 0o644)
	return d + "/datos"
}

// Los dos leen la misma máquina a la vez: deben decir lo mismo.
func TestMismosDatos(t *testing.T) {
	d := carpeta(t)
	var todos []*agente
	for _, p := range programas {
		if ruta := os.Getenv(p.variable); ruta != "" {
			todos = append(todos, arrancar(t, p.nombre, ruta, d+"-"+p.nombre, ""))
		}
	}
	if len(todos) != 2 {
		t.Skip("hacen falta los dos")
	}
	time.Sleep(4500 * time.Millisecond)
	a, b := todos[0].estado(t), todos[1].estado(t)
	igual := func(que string, x, y any) {
		if !reflect.DeepEqual(x, y) {
			x, _ := json.Marshal(x)
			y, _ := json.Marshal(y)
			t.Errorf("%s: Go dice %s y Blood %s", que, x, y)
		}
	}
	igual("nombre", a.Equipo.Nombre, b.Equipo.Nombre)
	igual("modelo", a.Equipo.Modelo, b.Equipo.Modelo)
	igual("núcleos", a.Equipo.Nucleos, b.Equipo.Nucleos)
	igual("RAM total", a.RAM.TotalKB, b.RAM.TotalKB)
	igual("discos", len(a.Discos), len(b.Discos))
	for i := range min(len(a.Discos), len(b.Discos)) {
		igual("disco", a.Discos[i].Montaje, b.Discos[i].Montaje)
		igual("disco total", a.Discos[i].TotalKB, b.Discos[i].TotalKB)
		cerca(t, "disco usado", float64(*a.Discos[i].UsadoKB), float64(*b.Discos[i].UsadoKB), 0.02)
	}
	igual("núcleos en %", len(a.CPU.NucleosPct), len(b.CPU.NucleosPct))
	igual("reserva", a.Capacidad.ReservaKB, b.Capacidad.ReservaKB)
	igual("proyectos", a.Proyectos, b.Proyectos)
	igual("carga", len(a.CPU.Carga), len(b.CPU.Carga))
	cerca(t, "encendido", float64(*a.Equipo.EncendidoS), float64(*b.Equipo.EncendidoS), 0.001)
	cerca(t, "RAM usada", float64(*a.RAM.UsadaKB), float64(*b.RAM.UsadaKB), 0.05)
	if a.CPU.Pct == nil || b.CPU.Pct == nil {
		t.Error("falta la CPU")
	}
	if len(a.Proyectos) != 1 || a.Proyectos[0].Nombre != "El primero" {
		t.Errorf("proyectos: %+v", a.Proyectos)
	}

	// Cada uno se encuentra a sí mismo entre los procesos, con la RAM que dice el kernel.
	for _, x := range todos {
		_, cuerpo := x.pedir("GET", "/v1/procesos")
		var p formato.Procesos
		if err := json.Unmarshal([]byte(cuerpo), &p); err != nil {
			t.Fatal(err)
		}
		hay := false
		for _, uno := range p.Procesos {
			if uno.PID == x.c.Process.Pid {
				hay = true
				cerca(t, x.nombre+", RAM", float64(uno.RAMKB), float64(memoria(t, uno.PID)), 0.25)
			}
		}
		if !hay {
			t.Errorf("%s no está en su lista de procesos: %s", x.nombre, cuerpo)
		}
	}
}

func cerca(t *testing.T, que string, a, b, tolerancia float64) {
	t.Helper()
	if math.Abs(a-b) > tolerancia*max(a, b)+2 {
		t.Errorf("%s: %v y %v", que, a, b)
	}
}

// memoria son los kB propios de un proceso.
func memoria(t *testing.T, pid int) (kb int64) {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	for r := range strings.Lines(string(b)) {
		if p := strings.Fields(r); len(p) > 1 && (p[0] == "RssAnon:" || p[0] == "RssShmem:") {
			n, _ := strconv.ParseInt(p[1], 10, 64)
			kb += n
		}
	}
	return kb
}

func TestRutas(t *testing.T) {
	cada(t, func(t *testing.T, nombre, programa string) {
		a := arrancar(t, nombre, programa, carpeta(t), "")
		ahora := time.Now().Unix()
		for _, c := range []struct {
			metodo, ruta string
			codigo       int
		}{
			{"GET", "/v1/estado", 200}, {"GET", "/v1/estado?x=1", 200}, {"GET", "/v1/procesos", 200}, {"GET", "/v1/salud", 200},
			{"GET", fmt.Sprintf("/v1/historial?entidad=_pi&desde=%d&hasta=%d", ahora-3600, ahora), 200},
			{"GET", fmt.Sprintf("/v1/historial?entidad=uno&desde=%d&hasta=%d", ahora-3600, ahora), 200},
			{"GET", fmt.Sprintf("/v1/historial?entidad=nadie&desde=%d&hasta=%d", ahora-3600, ahora), 404},
			{"GET", "/v1/historial", 400}, {"GET", "/v1/historial?entidad=_pi&desde=9&hasta=1", 400}, {"GET", "/v1/historial?%zz", 400},
			{"HEAD", "/v1/estado", 405}, {"POST", "/v1/estado", 405}, {"DELETE", "/v1/historial", 405}, {"OPTIONS", "/v1/salud", 405}, {"PUT", "/v1/procesos", 405},
			{"GET", "/", 404}, {"GET", "/v1/nada", 404}, {"POST", "/v1/nada", 404}, {"OPTIONS", "/v1/nada", 404}, {"GET", "//v1/estado", 404}, {"GET", "/v1/estado/", 404},
		} {
			codigo, cuerpo := a.pedir(c.metodo, c.ruta)
			if codigo != c.codigo {
				t.Errorf("%s %s: %d, debe ser %d", c.metodo, c.ruta, codigo, c.codigo)
			}
			if codigo != 200 && strings.Contains(cuerpo, a.datos) {
				t.Errorf("%s enseña rutas: %s", c.ruta, cuerpo)
			}
		}
		for host, debe := range map[string]int{"sitio-ajeno.example:8140": 403, "raspberry:8140": 200, "raspberry.red-ejemplo.ts.net": 200} {
			if codigo, _ := a.mandarA(host, "GET", "/v1/estado", ""); codigo != debe {
				t.Errorf("a %s: %d, debe ser %d", host, codigo, debe)
			}
		}
		// Un cuerpo no cambia la respuesta.
		for ruta, debe := range map[string]int{"/v1/estado": 405, "/v1/nada": 404} {
			if codigo, _ := a.mandar("POST", ruta, `{"a":1}`); codigo != debe {
				t.Errorf("POST %s con cuerpo: %d, debe ser %d", ruta, codigo, debe)
			}
		}
		// Basura en vez de HTTP no lo detiene.
		for _, basura := range []string{"\x00\x01\x02\r\n\r\n", "GET\r\n\r\n", "GET / HTTP/9.9\r\n\r\n", "GET /v1/estado HTTP/1.1\r\n\r\n", strings.Repeat("a", 200000)} {
			if c, err := net.Dial("tcp", a.direccion); err == nil {
				c.SetDeadline(time.Now().Add(2 * time.Second))
				io.WriteString(c, basura)
				io.Copy(io.Discard, io.LimitReader(c, 1<<16))
				c.Close()
			}
		}
		a.estado(t)
	})
}

// Quien abre conexiones y no pide nada no detiene la lectura ni bloquea para siempre.
func TestConexionesAtoradas(t *testing.T) {
	cada(t, func(t *testing.T, nombre, programa string) {
		a := arrancar(t, nombre, programa, carpeta(t), "")
		antes := a.estado(t).Hora
		for i := range 16 {
			c, err := net.Dial("tcp", a.direccion)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if i%2 == 0 {
				io.WriteString(c, "GET /v1/est")
			}
		}
		inicio := time.Now()
		despues := a.estado(t).Hora
		if d := time.Since(inicio); d < time.Second || d > 12*time.Second {
			t.Errorf("tardó %s", d)
		} else {
			t.Logf("contestó después de %s", d.Round(time.Millisecond))
		}
		if despues <= antes && time.Since(inicio) > 3*time.Second {
			t.Errorf("dejó de leer: %d y %d", antes, despues)
		}
	})
}

func TestDetenerYVolver(t *testing.T) {
	cada(t, func(t *testing.T, nombre, programa string) {
		datos := carpeta(t)
		a := arrancar(t, nombre, programa, datos, "")
		// Una conexión abierta no debe retrasar el cierre.
		c, _ := net.Dial("tcp", a.direccion)
		defer c.Close()
		time.Sleep(2500 * time.Millisecond)
		inicio := time.Now()
		a.c.Process.Signal(syscall.SIGTERM)
		if err := a.c.Wait(); err != nil {
			t.Errorf("terminó con %v: %s", err, a.errores)
		}
		if d := time.Since(inicio); d > 5*time.Second {
			t.Errorf("tardó %s en detenerse", d)
		}
		dias, _ := filepath.Glob(datos + "/*.bin")
		if len(dias) == 0 {
			t.Fatalf("no guardó el historial: %s", a.errores)
		}
		if i, _ := os.Stat(dias[0]); i.Size() == 0 || i.Size()%24 != 0 {
			t.Errorf("%s mide %d", dias[0], i.Size())
		}
		if b, _ := os.ReadFile(datos + "/entidades.txt"); string(b) != "_pi\nuno\n" {
			t.Errorf("entidades: %q", b)
		}
		a = arrancar(t, nombre, programa, datos, "")
		ahora := time.Now().Unix()
		_, cuerpo := a.pedir("GET", fmt.Sprintf("/v1/historial?entidad=_pi&desde=%d&hasta=%d", ahora-600, ahora+60))
		var h formato.Historial
		if json.Unmarshal([]byte(cuerpo), &h) != nil || len(h.Puntos) == 0 || h.Puntos[0].RAMKB == nil {
			t.Errorf("al volver: %s", cuerpo)
		}
	})
}

// El historial de uno lo entiende el otro: el formato en el disco es el mismo.
func TestMismoArchivo(t *testing.T) {
	datos := carpeta(t)
	var textos []string
	for _, p := range programas {
		ruta := os.Getenv(p.variable)
		if ruta == "" {
			t.Skip("hacen falta los dos")
		}
		a := arrancar(t, p.nombre, ruta, datos, "")
		time.Sleep(300 * time.Millisecond)
		a.c.Process.Signal(syscall.SIGTERM)
		a.c.Wait()
		textos = append(textos, a.errores.String())
	}
	a := arrancar(t, "go", os.Getenv("PD_GO"), datos, "")
	b := arrancar(t, "blood", os.Getenv("PD_BLOOD"), datos, "")
	ahora := time.Now().Unix()
	consulta := fmt.Sprintf("/v1/historial?entidad=_pi&desde=%d&hasta=%d", ahora-600, ahora+60)
	_, x := a.pedir("GET", consulta)
	_, y := b.pedir("GET", consulta)
	var p, q any
	json.Unmarshal([]byte(x), &p)
	json.Unmarshal([]byte(y), &q)
	if !reflect.DeepEqual(p, q) || !strings.Contains(x, "[[") {
		t.Errorf("Go lee %s\nBlood lee %s\navisos %q", x, y, textos)
	}
}

func TestSystemctl(t *testing.T) {
	bueno := "#!/bin/sh\nshift 5\nfor s in \"$@\"; do echo \"Id=$s\"; echo LoadState=loaded; echo FragmentPath=/etc/systemd/system/$s; echo ActiveState=failed; echo SubState=failed; echo UnitFileState=enabled; echo ControlGroup=; echo; done\n"
	os.MkdirAll("/etc/systemd/system", 0o755)
	os.WriteFile("/etc/systemd/system/web-tunel.service", nil, 0o644)
	for nombre, c := range map[string]struct {
		guion, aviso string
		proyecto     bool
	}{
		"bueno":  {bueno, "", true},
		"falla":  {"#!/bin/sh\nexit 1\n", "servicios: ", false},
		"lento":  {"#!/bin/sh\nsleep 30\n", "servicios: ", false},
		"enorme": {"#!/bin/sh\nyes | head -c 5000000\n", "?", false},
	} {
		cada(t, func(t *testing.T, agente, programa string) {
			comandos := t.TempDir()
			os.WriteFile(comandos+"/systemctl", []byte(c.guion), 0o755)
			a := arrancar(t, agente, programa, carpeta(t), comandos)
			time.Sleep(3500 * time.Millisecond)
			hay := false
			for _, p := range a.estado(t).Proyectos {
				hay = hay || p.ID == "web" && p.Estado == formato.Falla
			}
			if hay != c.proyecto {
				t.Errorf("%s: %+v", nombre, a.estado(t).Proyectos)
			}
			if s := a.errores.String(); c.aviso != "?" && ((c.aviso == "") != (s == "") || strings.Count(s, "\n") > 1 || !strings.Contains(s, c.aviso)) {
				t.Errorf("%s: escribió %q", nombre, s)
			}
		})
	}
}

func TestArgumentos(t *testing.T) {
	cada(t, func(t *testing.T, nombre, programa string) {
		if err := exec.Command(programa).Run(); err == nil || err.(*exec.ExitError).ExitCode() != 2 {
			t.Errorf("sin argumentos: %v", err)
		}
		inicio := time.Now()
		b, err := exec.Command(programa, "-escuchar", "192.0.2.1:8140", "-datos", carpeta(t)).CombinedOutput()
		if err == nil || time.Since(inicio) > time.Second || !strings.Contains(string(b), "no se pudo escuchar en 192.0.2.1:8140") {
			t.Errorf("dirección que no existe: %v, %s", err, b)
		}
	})
}

// Cuánto gasta cada uno, contestando una vez cada 2 segundos.
func TestConsumo(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	const segundos = 24
	cada(t, func(t *testing.T, nombre, programa string) {
		a := arrancar(t, nombre, programa, carpeta(t), "")
		antes := tics(a.c.Process.Pid)
		for range segundos / 2 {
			a.estado(t)
			time.Sleep(2 * time.Second)
		}
		gasto := float64(tics(a.c.Process.Pid)-antes) / 100 / segundos * 100
		t.Logf("%.2f %% de un núcleo, %d kB", gasto, memoria(t, a.c.Process.Pid))
		if gasto > 5 {
			t.Error("gasta demasiado")
		}
	})
}

func tics(pid int) int64 {
	f, err := os.Open(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	defer f.Close()
	s, _ := bufio.NewReader(f).ReadString('\n')
	p := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	u, _ := strconv.ParseInt(p[11], 10, 64)
	k, _ := strconv.ParseInt(p[12], 10, 64)
	return u + k
}
