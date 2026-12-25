package ventana

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Los temas de la ventana. El primero sigue al de Windows.
const (
	TemaWindows = "windows"
	TemaClaro   = "claro"
	TemaOscuro  = "oscuro"
)

const puertoAgente = "8140"

// Config es lo que la ventana recuerda.
type Config struct {
	Direccion string `json:"direccion"`
	Tema      string `json:"tema"`
}

// RutaConfig es el archivo de la configuración en %APPDATA%.
func RutaConfig() (string, error) {
	carpeta, err := os.UserConfigDir()
	return filepath.Join(carpeta, "PiDashboard", "go.json"), err
}

// LeerConfig siempre devuelve una configuración que sirve.
func LeerConfig(ruta string) (Config, error) {
	vacia := Config{Tema: TemaWindows}
	b, err := os.ReadFile(ruta)
	if errors.Is(err, fs.ErrNotExist) {
		return vacia, nil
	}
	if err != nil {
		return vacia, errors.New("no se pudo leer la configuración guardada")
	}
	c := vacia
	if json.Unmarshal(b, &c) != nil {
		return vacia, errors.New("la configuración guardada está dañada: escribe la dirección otra vez")
	}
	c.Direccion, _ = Direccion(c.Direccion)
	if c.Tema != TemaClaro && c.Tema != TemaOscuro {
		c.Tema = TemaWindows
	}
	return c, nil
}

// Guardar escribe en un temporal y lo renombra, para no dejar el archivo a medias.
func (c Config) Guardar(ruta string) error {
	falla := func(error) error { return fmt.Errorf("no se pudo guardar la configuración en %s", ruta) }
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		return falla(err)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return falla(err)
	}
	temporal := ruta + ".nuevo"
	if err := os.WriteFile(temporal, append(b, '\n'), 0o644); err != nil {
		return falla(err)
	}
	if err := os.Rename(temporal, ruta); err != nil {
		os.Remove(temporal)
		return falla(err)
	}
	return nil
}

var (
	nombreEquipo = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
	soloNumeros  = regexp.MustCompile(`^[0-9.]+$`)
)

// Direccion revisa lo que se escribió y le agrega el puerto si falta.
func Direccion(escrito string) (string, error) {
	s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(escrito), "http://"), "/")
	if s == "" {
		return "", errors.New("escribe la dirección de la Pi")
	}
	equipo, puerto := s, puertoAgente
	if _, err := netip.ParseAddr(s); err != nil && strings.Contains(s, ":") {
		if equipo, puerto, err = net.SplitHostPort(s); err != nil {
			return "", errors.New("la dirección debe ser como 100.64.0.1 o 100.64.0.1:8140")
		}
	}
	if n, err := strconv.ParseUint(puerto, 10, 16); err != nil || n == 0 {
		return "", errors.New("el puerto debe ser un número entre 1 y 65535")
	}
	if _, err := netip.ParseAddr(equipo); err != nil {
		if soloNumeros.MatchString(equipo) {
			return "", errors.New("la dirección IP está incompleta o mal escrita")
		}
		if !nombreEquipo.MatchString(equipo) {
			return "", errors.New("la dirección debe ser como 100.64.0.1 o 100.64.0.1:8140")
		}
	}
	return net.JoinHostPort(equipo, puerto), nil
}
