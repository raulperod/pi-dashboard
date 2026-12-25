package ventana

import "golang.org/x/sys/windows/registry"

// windowsOscuro dice si las aplicaciones de Windows usan el tema oscuro.
func windowsOscuro() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	claro, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && claro == 0
}
