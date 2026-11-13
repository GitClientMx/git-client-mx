// Command git-client-mx is een desktop-GUI voor git: een Angular-frontend in een Wails-venster,
// met een Go-backend die de geïnstalleerde git aanstuurt.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"git-client-mx/internal/desktop"
	"git-client-mx/internal/git"
	"git-client-mx/internal/repo"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/trash"
)

// De gebouwde Angular-app. `ng build` schrijft hem naar frontend/dist (zie angular.json).
//
//go:embed all:frontend/dist
var assets embed.FS

// EventRepositoryChanged meldt dat de git-metadata van een geopende repository veranderd is.
// De data is de root van die repository.
const EventRepositoryChanged = "repo:changed"

func init() {
	// Geregistreerd, zodat de bindings er een getypeerd event voor maken.
	application.RegisterEvent[string](EventRepositoryChanged)
}

func main() {
	settingsPath, err := settings.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}

	var app *application.App

	runner := git.NewRunner()
	workspace := services.NewWorkspace(runner)
	// De watcher meldt pas iets na Open, en dan draait de app al.
	watcher := repo.NewWatcher(func(root string) {
		app.Event.Emit(EventRepositoryChanged, root)
	}, repo.DefaultDebounce)

	app = application.New(application.Options{
		Name:        "Git Client MX",
		Description: "Desktop-GUI voor git",
		Services: []application.Service{
			application.NewService(services.NewSystemService(runner)),
			application.NewService(services.NewRepositoryService(workspace, settings.NewStore(settingsPath), watcher)),
			application.NewService(services.NewChangesService(workspace, trash.Move)),
			application.NewService(services.NewCommitService(workspace)),
			application.NewService(services.NewHistoryService(workspace)),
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
		watcher.Stop()
		log.Fatal(err)
	}
	watcher.Stop()
}
