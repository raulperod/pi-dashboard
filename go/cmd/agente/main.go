//go:build linux

// El agente de Pi Dashboard: lee la Raspberry Pi y le contesta a la ventana.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"pidashboard/agente"
)

const version = "0.1.0"

func main() {
	o := agente.Opciones{Version: version, Registro: log.New(os.Stderr, "", 0)}
	flag.StringVar(&o.Escuchar, "escuchar", "", "dirección y puerto, por ejemplo 127.0.0.1:8140")
	flag.StringVar(&o.Datos, "datos", "/var/lib/pi-dashboard-go", "carpeta del historial")
	flag.StringVar(&o.Inventario, "inventario", agente.RutaInventario, "archivo del inventario")
	flag.StringVar(&o.Proyectos, "proyectos", agente.RutaProyectos, "archivo con los nombres de los proyectos")
	flag.Parse()
	if o.Escuchar == "" || flag.NArg() > 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, parar := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer parar()
	if err := agente.Correr(ctx, agente.Sistema{}, o); err != nil {
		o.Registro.Fatal(err)
	}
}
