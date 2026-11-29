package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The built frontend (frontend/dist) is embedded in the binary.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	svc, err := NewAppService()
	if err != nil {
		log.Fatal(err)
	}

	app := application.New(application.Options{
		Name:        "Ultimate Guild Roster Helper",
		Description: "Brings guild profession data into the Ultimate Guild Roster Helper addon",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Ultimate Guild Roster Helper",
		Width:            1000,
		Height:           700,
		BackgroundColour: application.NewRGB(18, 18, 24),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
