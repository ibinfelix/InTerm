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
	initialBackdrop := application.Acrylic
	switch savedSettings.WindowBackdrop {
	case manager.BackdropMica:
		initialBackdrop = application.Mica
	case manager.BackdropSolidDark:
		initialBackdrop = application.None
	}
	initialWinTheme := application.Dark
	if savedSettings.Theme == manager.ThemeLight {
		initialWinTheme = application.Light
	}

	// DisableFramelessWindowDecorations prevents Wails WM_ACTIVATE from resetting our
	// full-client DWM glass margins (-1) back to 1px while keeping DWM Acrylic/Mica active.
	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "InTerm",
		Width:            1280,
		Height:           800,
		MinWidth:         860,
		MinHeight:        540,
		Frameless:        true,
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		URL:              "/",
		Windows: application.WindowsWindow{
			BackdropType:                      initialBackdrop,
			Theme:                             initialWinTheme,
			DisableFramelessWindowDecorations: true,
			NonClientRegionSupport:            true,
		},
	})

	// Re-apply full-client DWM glass frame on show & focus
	reapplyBackdrop := func() {
		s := mgr.GetSettings()
		applyWindowsBackdrop(win.NativeWindow(), s.WindowBackdrop, s.Theme)
	}
	win.OnWindowEvent(events.Common.WindowShow, func(_ *application.WindowEvent) {
		reapplyBackdrop()
	})
	win.OnWindowEvent(events.Common.WindowFocus, func(_ *application.WindowEvent) {
		reapplyBackdrop()
	})

	// FR-17 & S4: Live runtime Windows backdrop + Light/Dark material switching
	mgr.SetBackdropFunc(func(mode manager.BackdropMode, theme manager.ThemeMode) {
		applyWindowsBackdrop(win.NativeWindow(), mode, theme)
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
