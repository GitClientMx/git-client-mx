package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"git-client-mx/internal/desktop"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// trayState verzamelt wat het menu van het tray-icoon toont. Een fout bij het lezen laat dat deel leeg:
// het menu hoort er altijd te zijn, ook als de instellingen even niet te lezen zijn.
func trayState(store *settings.Store, statuses *services.AgentStatuses, notices *services.AgentAttention, autostart *services.AutostartService, scheduler *services.ScheduleService) desktop.TrayState {
	state := desktop.TrayState{Now: time.Now(), PausedUntil: notices.PausedUntil(), Version: appVersion}
	state.Waiting, state.Blocked = statuses.Counts()
	if scheduler != nil {
		state.NextRun, state.NextTitle = scheduler.Next()
	}

	if recent, err := store.Recent(); err == nil {
		for _, repository := range recent {
			state.Recent = append(state.Recent, desktop.TrayRecent{Path: repository.Path, Name: repository.Name})
		}
	}

	if status, err := autostart.Status(context.Background()); err == nil {
		state.AutostartSupported, state.AutostartOn = status.Supported, status.Enabled
	}

	return state
}

// doTrayAction voert een klik in het menu van het tray-icoon uit. Wat het venster moet doen (fetch, instellingen,
// terminal, cockpit, update, een repository openen) gaat naar toWindow; de rest doet de backend zelf.
func doTrayAction(id, dataDir string, app *application.App, notices *services.AgentAttention, autostart *services.AutostartService, toWindow func(id string)) {
	switch id {
	case desktop.TrayQuit:
		app.Quit()
	case desktop.TrayPause:
		notices.PauseUntil(time.Now().Add(desktop.TrayPauseFor))
	case desktop.TrayResume:
		notices.PauseUntil(time.Time{})
	case desktop.TrayAutostart:
		status, err := autostart.Status(context.Background())
		if err == nil {
			err = autostart.SetEnabled(context.Background(), !status.Enabled)
		}

		if err != nil {
			slog.Warn("autostart vanuit de tray", "error", err)
		}
	case desktop.TrayDataFolder:
		if err := desktop.OpenFile("", dataDir); err != nil {
			slog.Warn("gegevensmap openen", "error", err)
		}
	default:
		toWindow(id)
	}
}

// newScheduler maakt de scheduler (111) met de routines en de taakrij als bron. De tray-pauze (die ook de meldingen stilzet) houdt hem
// tegen; wat hij start of niet kan starten, gaat als toast naar het venster en als melding naar het besturingssysteem.
func newScheduler(store *settings.Store, limits func() services.ScheduleLimits, repositories *services.RepositoryService, terminals *services.TerminalService, notices *services.AgentAttention, notifier *eventNotifier, queue *services.MergeQueue, sources ...services.ScheduleSource) *services.ScheduleService {
	return services.NewScheduleService(services.ScheduleOptions{
		Sources: sources,
		Limits:  limits,
		Log:     store,
		Each:    func(ctx context.Context, root string) { services.WakeNightQueue(ctx, queue, root) },
		Repositories: func() []string {
			recent, err := store.Recent()
			if err != nil {
				slog.Warn("scheduler: recente repositories", "error", err)

				return nil
			}

			paths := make([]string, 0, len(recent))
			for _, repository := range recent {
				paths = append(paths, repository.Path)
			}

			return paths
		},
		// Stil: Open zou de repository elke tik bovenaan de recente lijst zetten en een watcher starten.
		Open: func(ctx context.Context, path string) (string, error) {
			return services.OpenQuietly(ctx, repositories, path)
		},
		Running:   func(id string) bool { return services.TerminalRunning(terminals, id) },
		Paused:    func() bool { return !notices.PausedUntil().IsZero() },
		Notify:    notices.Scheduled,
		Summarize: notices.Scheduled,
		Started:   func(record services.ScheduleRecord) { services.ScheduleStartedEvent.Emit(notifier, record) },
	})
}
