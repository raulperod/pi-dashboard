//go:build windows

// La ventana de Pi Dashboard: muestra en la PC lo que contesta el agente de la Pi.
package main

import (
	"context"
	"flag"
	"io"
	"os"
	"unsafe"

	"gioui.org/app"
	"gioui.org/op"
	"golang.org/x/sys/windows"

	"pidashboard/ventana"
)

const titulo = "Pi Dashboard (Go)"

func main() {
	porDefecto, err := ventana.RutaConfig()
	opciones := flag.NewFlagSet("", flag.ContinueOnError)
	opciones.SetOutput(io.Discard)
	ruta := opciones.String("config", porDefecto, "")
	if opciones.Parse(os.Args[1:]) != nil || opciones.NArg() > 0 || *ruta == "" || err != nil && *ruta == porDefecto {
		avisar("Uso: PiDashboard-Go.exe [-config archivo.json]")
		os.Exit(2)
	}
	c, err := ventana.LeerConfig(*ruta)
	a := ventana.Nueva(*ruta, c, err)
	go func() {
		if err := bucle(a); err != nil {
			avisar("No se pudo abrir la ventana:\n" + err.Error())
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

// avisar muestra un mensaje de Windows y espera a que lo cierren. El programa no tiene
// consola, así que un error impreso no se vería.
func avisar(texto string) {
	t, _ := windows.UTF16PtrFromString(texto)
	n, _ := windows.UTF16PtrFromString(titulo)
	windows.MessageBox(0, t, n, windows.MB_OK|windows.MB_ICONERROR)
}

func bucle(a *ventana.App) error {
	w := new(app.Window)
	w.Option(app.Title(titulo), app.Size(900, 640), app.MinSize(480, 400))
	ctx, parar := context.WithCancel(context.Background())
	defer parar()
	go a.Correr(ctx, w.Invalidate)

	var ops op.Ops
	var hwnd uintptr
	marco := false
	for {
		switch e := w.Event().(type) {
		case app.Win32ViewEvent:
			hwnd, marco = e.HWND, false
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			a.Dibujar(app.NewContext(&ops, e))
			e.Frame(&ops)
			if oscuro := a.Oscuro(); hwnd != 0 && marco != oscuro {
				marco = oscuro
				marcoOscuro(hwnd, marco)
			}
		}
	}
}

var dwm = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

// marcoOscuro pinta la barra de título de Windows igual que el tema.
func marcoOscuro(hwnd uintptr, si bool) {
	const usarModoOscuro = 20
	valor := int32(0)
	if si {
		valor = 1
	}
	dwm.Call(hwnd, usarModoOscuro, uintptr(unsafe.Pointer(&valor)), unsafe.Sizeof(valor))
}
