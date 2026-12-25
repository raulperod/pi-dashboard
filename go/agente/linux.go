//go:build linux

package agente

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"syscall"
	"time"
)

// Sistema es la Pi de verdad.
type Sistema struct{}

func (Sistema) Leer(ruta string) ([]byte, error) { return os.ReadFile(ruta) }

func (Sistema) Lista(carpeta string) ([]string, error) {
	f, err := os.Open(carpeta)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	nombres, err := f.Readdirnames(-1)
	slices.Sort(nombres)
	return nombres, err
}

func (Sistema) Systemctl(servicios []string) (map[string]string, error) {
	ctx, listo := context.WithTimeout(context.Background(), 2*time.Second)
	defer listo()
	c := exec.CommandContext(ctx, "systemctl", append([]string{"show", "--no-pager",
		"-p", "Id,LoadState,FragmentPath,Type,ActiveState,SubState,UnitFileState,Result,ControlGroup", "--"}, servicios...)...)
	c.WaitDelay = time.Second
	salida, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("systemctl no contestó: %w", err)
	}
	return separarServicios(string(salida), servicios)
}

func (Sistema) Disco(montaje string) (totalKB, libreKB int64, err error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(montaje, &s); err != nil {
		return 0, 0, err
	}
	bloque := int64(s.Frsize)
	return int64(s.Blocks) * bloque / 1024, int64(s.Bfree) * bloque / 1024, nil
}
