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

	savedSettings := mgr.GetSettings()
	bgType := application.BackgroundTypeTranslucent
	winBackdrop := application.Acrylic
	bgColour := application.NewRGBA(14, 16, 22, 0)
	switch savedSettings.WindowBackdrop {
	case manager.BackdropMica:
		winBackdrop = application.Mica
	case manager.BackdropSolidDark:
		bgType = application.BackgroundTypeSolid
		winBackdrop = application.None
		bgColour = application.NewRGBA(13, 16, 22, 255)
	}

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "InTerm",
		Width:            1240,
		Height:           780,
		MinWidth:         820,
		MinHeight:        520,
		Frameless:        true,
		BackgroundType:   bgType,
		BackgroundColour: bgColour,
		URL:              "/",
		Windows: application.WindowsWindow{
			BackdropType:           winBackdrop,
			Theme:                  application.Dark,
			NonClientRegionSupport: true,
		},
	})

	// FR-17: Live runtime Windows backdrop switching (Acrylic / Mica / Solid Dark)
	mgr.SetBackdropFunc(func(mode manager.BackdropMode) {
		if mode == manager.BackdropSolidDark {
			win.SetBackgroundColour(application.NewRGBA(13, 16, 22, 255))
		} else {
			win.SetBackgroundColour(application.NewRGBA(14, 16, 22, 0))
		}
		applyWindowsBackdrop(win.NativeWindow(), mode)
	})

	// FR-16: Native Windows folder picker for Saved Workspace Bookmarks
	mgr.SetPickDirFunc(func() (string, error) {
		return app.Dialog.OpenFile().
			SetTitle("Bookmark Workspace Directory").
			CanChooseDirectories(true).
			CanChooseFiles(false).
			AttachToWindow(win).
			PromptForSingleSelection()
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
