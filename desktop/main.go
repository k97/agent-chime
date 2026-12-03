package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The Go build embeds the built frontend, so build it before compiling.
//
//go:embed all:frontend/dist
var assets embed.FS

// App holds the methods bound to the frontend.
type App struct{}

// Ping proves the frontend can call into Go.
func (a *App) Ping() string { return "pong" }

func main() {
	app := application.New(application.Options{
		Name:        "Agent Chime",
		Description: "Settings for agent notifications",
		Services: []application.Service{
			application.NewService(&App{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Agent Chime",
		Width:  1000,
		Height: 618,
		URL:    "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
