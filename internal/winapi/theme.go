package winapi

import "golang.org/x/sys/windows/registry"

// DarkApps reports whether Windows is set to dark mode for apps.
func DarkApps() bool {
	light, ok := registryNumber(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, "AppsUseLightTheme")
	return ok && light == 0
}
