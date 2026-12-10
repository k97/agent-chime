package main

import (
	"embed"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/777genius/agent-notifications/internal/logging"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The Go build embeds the built frontend, so build it before compiling.
//
//go:embed all:frontend/dist
var assets embed.FS

// background matches the page so the window never flashes black or white. Under glass (withGlass) macOS draws the
// material over it, and Windows keeps the web view clear instead.
func background(dark bool) application.RGBA {
	if dark {
		return application.NewRGB(0x1e, 0x1e, 0x1f)
	}
	return application.NewRGB(0xff, 0xff, 0xff)
}

// withGlass puts a system material behind a transparent page: the macOS window material (Wails' NSVisualEffectView),
// or Mica on Windows 11. ?glass makes index.html set html.glass, so the page lets it through in the sidebar only.
func withGlass(o *application.WebviewWindowOptions) {
	o.URL += "?glass"
	o.Mac.Backdrop = application.MacBackdropTranslucent
	o.BackgroundType = application.BackgroundTypeTranslucent // Windows and Linux read this; macOS reads Mac.Backdrop
	o.Windows.BackdropType = application.Mica
}

// initLog keeps warnings from the engine packages, such as failed backup pruning,
// in the app's own cache folder, never inside an engine install.
// shortcut: the log is never rotated; add rotation if more than rare warnings go there.
func initLog() error {
	cache, err := os.UserCacheDir()
	if err != nil {
		return err // no fallback: an empty folder would mean the working directory
	}
	dir := filepath.Join(cache, "agent-chime")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_, err = logging.InitLogger(dir)
	return err
}

func main() {
	if err := initLog(); err != nil {
		log.Printf("no log file: %v", err)
	}
	bound := &App{}
	app := application.New(application.Options{
		Name:        "Agent Chime",
		Description: "Settings for agent notifications",
		Services: []application.Service{
			application.NewService(bound),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	bound.app = app
	updates, err := initUpdates(app.Updater, release, updatePublicKey)
	if err != nil {
		log.Printf("updates are off: %v", err)
	}
	bound.updates = updates
	// Only where it can work: Windows has no app menu, and a build with updates off has nothing to check.
	if runtime.GOOS == "darwin" && updates {
		app.Menu.Set(withUpdateItem(application.DefaultApplicationMenu(), func(*application.Context) {
			if err := bound.CheckForUpdates(); err != nil {
				logging.Warn("update: %v", err)
			}
		}))
	}
	bound.usage = newUsage(release, gaSecret, os.Getenv)
	// Once per start while counting is on (on by default; Preferences > Privacy turns it off).
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { go bound.usage.launch() })

	options := application.WebviewWindowOptions{
		Title:            "Agent Chime",
		Width:            1000,
		Height:           680,
		MinWidth:         560,
		MinHeight:        480,
		URL:              "/",
		BackgroundColour: background(false),
		// macOS: transparent title bar over full-size content, traffic lights kept. The page
		// drags the window from its own top strip (--wails-draggable), not an invisible title
		// bar, which would also swallow clicks on controls under it. Windows is unaffected.
		Mac: application.MacWindow{TitleBar: application.MacTitleBarHidden},
	}
	if hasGlass() {
		withGlass(&options)
	}
	window := app.Window.NewWithOptions(options)
	// The theme is known only once the app runs.
	setBackground := func(*application.ApplicationEvent) { window.SetBackgroundColour(background(app.Env.IsDarkMode())) }
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, setBackground)
	app.Event.OnApplicationEvent(events.Common.ThemeChanged, setBackground)
	// The app spends most of its time in the background. Hand the heap a busy moment left free back to
	// macOS then, or it stays counted in the footprint for hours (docs/agent-chime-performance.md).
	// Wails runs each window listener on its own goroutine, so the forced GC never blocks the UI.
	window.OnWindowEvent(events.Common.WindowLostFocus, func(*application.WindowEvent) { debug.FreeOSMemory() })

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
