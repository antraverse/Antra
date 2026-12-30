package main

import (
	"context"
	"embed"
	"os"
	"runtime"
	"strings"

	"github.com/anandprtp/Antra/desktop/internal/applog"
	"github.com/anandprtp/Antra/desktop/internal/locallib"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	applog.Install()
	applyDevOverrides(os.Getenv)
	resetAtStart() // Settings > Reset Antra restarted us: clear the old data before the window exists
	app := NewApp()
	app.wire()
	err := wails.Run(&options.App{
		Title:     "Antra",
		Width:     1100,
		Height:    720,
		MinWidth:  720,
		MinHeight: 480,
		Frameless: frameless(runtime.GOOS),
		Mac:       &mac.Options{TitleBar: mac.TitleBarHiddenInset()}, // macOS keeps its traffic lights over the strip
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: mediaHandler(locallib.Media(app.localRoot)), // /local/a/<id>, /local/i/<id>, /local/w/<token>
		},
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		OnStartup:   func(ctx context.Context) { app.startup(ctx); registerFileDrop(ctx) },
		OnShutdown:  func(context.Context) { app.shutdown() },
		Bind:        []interface{}{app},
		// One window per profile: a second launch would be a second writer on the same queue file and library.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               instanceID(profile),
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { app.focusWindow() },
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}

// wire connects the seams the C7 tasks left: a Wails file drop goes to the analyzer, and
// Downloaded Music ids open in it (only files inside the library, via locallib's confinement).
func (a *App) wire() {
	onFileDrop = a.setDroppedFiles
	a.setLocalResolver(func(id string) (string, error) { return locallib.Default().Path(a.localRoot(), id) })
}

// shutdown ends a running browser login first (the browser is killed, its temp profile removed), then saves the queue.
func (a *App) shutdown() { a.stopBrowserLogin(); a.closeQueue(); a.stopSoulseek() }

// instanceID names the single-instance lock after the profile folder, so a dev profile can run beside the real one.
func instanceID(profile string) string {
	return "io.github.antraverse.antra." + strings.NewReplacer(`\`, ".", "/", ".").Replace(strings.ToLower(profile))
}

// focusWindow brings the running window back when Antra is launched a second time.
func (a *App) focusWindow() {
	if a.ctx == nil {
		return
	}
	wruntime.WindowUnminimise(a.ctx)
	wruntime.WindowShow(a.ctx)
}

// frameless: Windows gets the title strip's own buttons; macOS keeps its native traffic lights (hidden-inset bar).
// Linux keeps the window manager's own title bar: many WMs draw it on a frameless window anyway, which gave two
// headers with two sets of buttons (owner 2026-12-31).
func frameless(goos string) bool { return goos == "windows" }
