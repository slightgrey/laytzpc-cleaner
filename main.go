// LaytzPC Cleaner shows what uses disk space on Windows and safely removes what
// isn't needed.
package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"

	"laytzpc-cleaner/internal/app"
	"laytzpc-cleaner/internal/appinfo"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	var window *application.WebviewWindow
	a := application.New(application.Options{
		Name:        appinfo.Name,
		Description: "Shows what uses disk space and safely removes what isn't needed",
		Services: []application.Service{
			application.NewService(app.NewScanService(hooks.host)),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "app." + appinfo.ID,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: webviewData(),
			// The app works offline, so the browser part has no reason to go online.
			DisabledFeatures:      []string{"msSmartScreenProtection"},
			AdditionalBrowserArgs: append([]string{"--disable-background-networking", "--disable-component-update"}, hooks.browserArgs...),
		},
	})
	window = a.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     appinfo.Name,
		Width:     1120,
		Height:    740,
		MinWidth:  860,
		MinHeight: 560,
		URL:       "/",
	})
	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}

// webviewData keeps the UI's browser files with the app's other files.
func webviewData() string {
	dir, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		return ""
	}
	return filepath.Join(dir, appinfo.Name, "WebView2")
}
