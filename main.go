// Command git-client-mx is een desktop-GUI voor git: een Angular-frontend in een Wails-venster,
// met een Go-backend die de geïnstalleerde git aanstuurt.
//
// Dezelfde binary is ook de askpass-helper: start git hem met de variabelen uit askpass.Env, dan
// vraagt hij het antwoord aan de draaiende app en stopt meteen weer.
package main

import (
	"embed"
	"log"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"git-client-mx/internal/askpass"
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
	// Geregistreerd, zodat de bindings er getypeerde events voor maken.
	application.RegisterEvent[string](EventRepositoryChanged)
	application.RegisterEvent[services.SyncProgress](services.EventSyncProgress)
	application.RegisterEvent[services.AskpassRequest](services.EventAskpass)
}

// eventNotifier stuurt events van de services via Wails naar de frontend.
type eventNotifier struct {
	app *application.App
}

func (n *eventNotifier) Emit(name string, data any) {
	if n.app != nil {
		n.app.Event.Emit(name, data)
	}
}

func main() {
	// Als askpass-helper gestart door git: geen venster, alleen de vraag doorgeven.
	if askpass.ClientMode() {
		os.Exit(askpass.RunClient(os.Args[1:], os.Stdout, os.Stderr))
	}

	settingsPath, err := settings.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}

	notifier := &eventNotifier{}
	runner := git.NewRunner()
	workspace := services.NewWorkspace(runner)
	broker := services.NewAskpassBroker(notifier)

	// Zonder askpass werkt alles nog, alleen niet als git om een wachtwoord of passphrase vraagt.
	if server, err := askpass.Start(broker.Prompt); err != nil {
		slog.Warn("askpass server", "error", err)
	} else if executable, err := os.Executable(); err != nil {
		slog.Warn("askpass executable", "error", err)
	} else {
		runner.SetExtraEnv(server.Env(executable))
		defer server.Close() //nolint:errcheck // Bij afsluiten valt er niets meer te doen.
	}

	// De watcher meldt pas iets na Open, en dan draait de app al.
	watcher := repo.NewWatcher(func(root string) {
		notifier.Emit(EventRepositoryChanged, root)
	}, repo.DefaultDebounce)
	defer watcher.Stop()

	app := application.New(application.Options{
		Name:        "Git Client MX",
		Description: "Desktop-GUI voor git",
		Services: []application.Service{
			application.NewService(services.NewSystemService(runner)),
			application.NewService(services.NewRepositoryService(workspace, settings.NewStore(settingsPath), watcher)),
			application.NewService(services.NewChangesService(workspace, trash.Move)),
			application.NewService(services.NewCommitService(workspace)),
			application.NewService(services.NewHistoryService(workspace)),
			application.NewService(services.NewBranchService(workspace)),
			application.NewService(services.NewSyncService(workspace, notifier)),
			application.NewService(services.NewOperationService(workspace)),
			application.NewService(services.NewConflictService(workspace, trash.Move)),
			application.NewService(services.NewAskpassService(broker)),
			application.NewService(&desktop.DialogService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})
	notifier.app = app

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
		log.Fatal(err) //nolint:gocritic // De defers hierboven doen bij een crash niets wat telt.
	}
}
