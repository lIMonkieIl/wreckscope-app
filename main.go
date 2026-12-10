package main

import (
	"embed"
	"log"

	"wreckscope/internal/app"
	"wreckscope/internal/settings"
	"wreckscope/internal/update"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/dock"
)

//go:embed all:ui/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

func main() {
	service := app.New(assets)
	service.SetTrayIcon(appIcon)
	dockSvc := dock.New()
	service.AttachDock(dockSvc)

	windowsOpts := application.WindowsOptions{}
	if dataDir, err := settings.WebviewDataDir(); err != nil {
		log.Printf("WebView data dir: %v", err)
	} else {
		// Always %AppData%\WreckScope\webview — never beside the exe / named after the binary.
		windowsOpts.WebviewUserDataPath = dataDir
	}

	var wailsApp *application.App
	wailsApp = application.New(application.Options{
		Name:        "WreckScope",
		Description: "WreckScope dashboard",
		Services: []application.Service{
			application.NewService(service),
			application.NewService(dockSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "com.wreckscope.app",
			OnSecondInstanceLaunch: func(_ application.SecondInstanceData) {
				focusMainWindow(wailsApp)
			},
		},
		Windows: windowsOpts,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	if err := update.Configure(wailsApp); err != nil {
		log.Printf("Updater: %v", err)
	}

	placement, hadSaved := app.LoadSavedWindowBounds()
	winOpts := application.WebviewWindowOptions{
		Title:            "WreckScope",
		Frameless:        true,
		BackgroundColour: application.NewRGB(27, 38, 54),
		URL:              "/",
		Windows: application.WindowsWindow{
			// Lets app-region / --wails-draggable title-bar chrome behave natively.
			NonClientRegionSupport: true,
		},
	}
	// Size/position via options only — SetPosition before Run is a no-op / can deadlock.
	app.ApplyWindowPlacement(&winOpts, wailsApp, placement, hadSaved)
	win := wailsApp.Window.NewWithOptions(winOpts)
	service.AttachUI(wailsApp, win)

	if err := wailsApp.Run(); err != nil {
		log.Fatal(err)
	}
}

func focusMainWindow(wailsApp *application.App) {
	if wailsApp == nil {
		return
	}
	win := wailsApp.Window.Current()
	if win == nil {
		for _, w := range wailsApp.Window.GetAll() {
			win = w
			break
		}
	}
	if win == nil {
		return
	}
	win.Restore()
	win.Show()
	win.Focus()
}
