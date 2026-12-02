package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"interm/internal/manager"
)

//go:embed all:frontend/dist
var embeddedAssets embed.FS

func main() {
	cwdFlag := flag.String("cwd", "", "Initial working directory for InTerm")
	flag.Parse()

	initialCwd := *cwdFlag
	if initialCwd == "" {
		initialCwd, _ = os.Getwd()
	}

	mgr, err := manager.NewManager(initialCwd, nil)
	if err != nil {
		log.Fatalf("failed to initialize InTerm manager: %v", err)
	}

	distFS, err := fs.Sub(embeddedAssets, "frontend/dist")
	if err != nil {
		log.Fatalf("failed to load embedded frontend assets: %v", err)
	}

	app := application.New(application.Options{
		Name:        "InTerm",
		Description: "InTerm — Keyboard-First Windows Integrated Terminal Workstation",
		Services: []application.Service{
			application.NewService(mgr),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(distFS),
		},
		OnShutdown: func() {
			mgr.Shutdown()
		},
	})

	mgr.SetEmitter(func(eventName string, data any) {
		app.Event.Emit(eventName, data)
	})
	mgr.SetQuitFunc(func() {
		app.Quit()
	})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "InTerm",
		Width:            1240,
		Height:           780,
		MinWidth:         820,
		MinHeight:        520,
		Frameless:        true,
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: application.NewRGBA(14, 16, 22, 0),
		URL:              "/",
		Windows: application.WindowsWindow{
			BackdropType:           application.Acrylic,
			Theme:                  application.Dark,
			NonClientRegionSupport: true,
		},
	})

	// FR-10 Safe Exit Confirmation Modal close intercept
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !mgr.AllowExit() && mgr.ProcessStack.RunningCount() > 0 {
			e.Cancel()
			app.Event.Emit("app:confirm_exit", map[string]any{
				"runningCount": mgr.ProcessStack.RunningCount(),
				"processes":    mgr.ProcessStack.List(),
			})
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
