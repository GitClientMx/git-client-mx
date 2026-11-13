// Command git-client-mx is een desktop-GUI voor git: een Angular-frontend in een Wails-venster,
// met een Go-backend die de geïnstalleerde git aanstuurt.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"git-client-mx/internal/desktop"
	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// De gebouwde Angular-app. `ng build` schrijft hem naar frontend/dist (zie angular.json).
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	runner := git.NewRunner()

	app := application.New(application.Options{
		Name:        "Git Client MX",
		Description: "Desktop-GUI voor git",
		Services: []application.Service{
			application.NewService(services.NewSystemService(runner)),
			application.NewService(services.NewRepositoryService(runner)),
			application.NewService(&desktop.DialogService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Git Client MX",
		Width:     1280,
		Height:    800,
		MinWidth:  800,
		MinHeight: 500,
		// Gelijk aan --color-bg van het donkere thema, zodat er bij het openen geen witte flits is.
		BackgroundColour: application.NewRGB(24, 25, 28),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
