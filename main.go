// LaytzPC Cleaner shows what uses disk space on Windows and safely removes what
// isn't needed.
package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"golang.org/x/sys/windows"

	"laytzpc-cleaner/internal/app"
	"laytzpc-cleaner/internal/appinfo"
	"laytzpc-cleaner/internal/launch"
	"laytzpc-cleaner/internal/safety"
	"laytzpc-cleaner/internal/winapi"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--remove-data" { // the uninstaller does this if the user says so
		os.Exit(removeData())
	}
	if !hooks.hasWebView2() {
		if winapi.Ask(appinfo.Name, appinfo.Name+" needs Microsoft Edge WebView2 to show its window, and this PC doesn't have it. It is free and made by Microsoft.\n\nChoose OK to open Microsoft's download page. Install it, then start "+appinfo.Name+" again.") {
			_ = launch.WebView2.Open()
		}
		return
	}
	var window *application.WebviewWindow
	core := app.NewCore(hooks.host, app.Parts{DataFolder: dataFolder(), Recycler: hooks.recycler, Bin: hooks.bin, Helper: hooks.helper, Locate: hooks.locate})
	core.Tidy()
	scans, clean := app.NewScanService(core), app.NewCleanService(core)
	recycle := app.NewRecycleService(core, scans)
	a := application.New(application.Options{
		Name:        appinfo.Name,
		Description: "Shows what uses disk space and safely removes what isn't needed",
		Services: []application.Service{
			application.NewService(scans),
			application.NewService(clean),
			application.NewService(recycle),
			application.NewService(app.NewDeveloperService(core, clean, recycle)),
			application.NewService(app.NewHistoryService(core)),
			application.NewService(app.NewSettingsService(core)),
			application.NewService(app.NewUpdateService(core, hooks.updates(), hooks.install, hooks.installed())),
		},
		Assets: application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: hooks.instance,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(dataFolder(), "WebView2"),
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
		// Shown until the page is there, and at the edges while resizing.
		BackgroundColour: background(winapi.DarkApps()),
	})
	a.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) {
		window.SetBackgroundColour(background(winapi.DarkApps()))
	})
	if err := a.Run(); err != nil {
		log.Fatal(err)
	}
}

// background is --page in frontend/src/styles.css.
func background(dark bool) application.RGBA {
	if dark {
		return application.NewRGB(0x10, 0x17, 0x14)
	}
	return application.NewRGB(0xf1, 0xf4, 0xf2)
}

// installed reports whether this is the installed app. The installer always uses
// the same folder, so anywhere else it is the portable version.
func installed() bool {
	own, err := os.Executable()
	return err == nil && safety.Same(filepath.Dir(own), filepath.Join(winapi.KnownFolder(windows.FOLDERID_ProgramFiles), appinfo.Name))
}

// removeData removes the settings, logs and browser files of the current user.
// The browser part can take a moment to close its files after the app closes.
func removeData() int {
	for range 20 {
		left, err := safety.DeleteOwnData(dataFolder())
		if err != nil {
			return 2
		}
		if left == 0 {
			return 0
		}
		time.Sleep(500 * time.Millisecond)
	}
	return 1
}

// dataFolder is where the app keeps its settings, logs and browser files.
func dataFolder() string {
	local, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		log.Fatal(err)
	}
	return filepath.Join(local, appinfo.Name)
}
