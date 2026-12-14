package desktop

import (
	"fmt"
	"strings"
	"time"
)

// Het menu van het icoon in de tray. Dit bestand beschrijft het menu als gegevens, zonder Wails, zodat
// de volgorde, de teksten en de uitgeschakelde items te testen zijn; tray_window.go bouwt er het echte menu van.

// De acties van het tray-menu die de frontend uitvoert; ze gaan met EventTrayAction naar het venster.
const (
	// TrayFetch haalt de actieve repository op, zoals de automatische fetch.
	TrayFetch = "fetch"
	// TraySettings opent Instellingen.
	TraySettings = "settings"
	// TrayTerminal opent een terminal in de actieve repository.
	TrayTerminal = "terminal"
	// TrayCockpit opent de cockpit (Worktrees).
	TrayCockpit = "cockpit"
	// TrayUpdate zoekt naar een nieuwe versie.
	TrayUpdate = "update"
	// TrayOpenPrefix gaat vooraf aan het pad van een recente repository: "open:C:\code\app".
	TrayOpenPrefix = "open:"
)

// De acties van het tray-menu die de backend zelf uitvoert.
const (
	// TrayOpenWindow haalt het venster naar voren.
	TrayOpenWindow = "window"
	// TrayAutostart zet starten met Windows aan of uit.
	TrayAutostart = "autostart"
	// TrayPause zet de meldingen een uur stil; TrayResume zet ze weer aan.
	TrayPause  = "pause"
	TrayResume = "resume"
	// TrayDataFolder opent de map met instellingen en gegevens van de app.
	TrayDataFolder = "data-folder"
	// TrayQuit sluit de app af.
	TrayQuit = "quit"
)

// TrayPauseFor is hoe lang "Pause notifications" de meldingen stil zet.
const TrayPauseFor = time.Hour

// MaxTrayRecent is het hoogste aantal recente repositories in het menu.
const MaxTrayRecent = 8

// TrayRecent is een recente repository in het menu.
type TrayRecent struct {
	Path string
	Name string
}

// TrayState is wat het menu van de app moet weten om zich te tonen.
type TrayState struct {
	// Waiting en Blocked zijn de agents die op de gebruiker wachten of vastzitten.
	Waiting, Blocked int
	Recent           []TrayRecent
	// AutostartSupported en AutostartOn: starten met Windows kan, en staat aan.
	AutostartSupported, AutostartOn bool
	// PausedUntil is tot wanneer de meldingen stil staan; de nulwaarde of een tijd in het verleden betekent niet gepauzeerd.
	PausedUntil time.Time
	Now         time.Time
	Version     string
	// NextRun en NextTitle zijn de eerstvolgende geplande run van de scheduler en wat er dan start; de nulwaarde is niets gepland.
	NextRun   time.Time
	NextTitle string
}

// TrayEntry is een regel van het menu.
type TrayEntry struct {
	// ID is de actie die een klik uitvoert; leeg bij een scheidingslijn, een kop of een submenu.
	ID        string
	Label     string
	Disabled  bool
	Checked   bool
	Checkable bool
	Separator bool
	Children  []TrayEntry
}

func trayAction(id, label string) TrayEntry {
	return TrayEntry{ID: id, Label: label}
}

var traySeparator = TrayEntry{Separator: true}

// TrayMenu beschrijft het menu voor de gegeven stand.
func TrayMenu(state TrayState) []TrayEntry {
	entries := []TrayEntry{trayAction(TrayOpenWindow, "Open Git Client MX")}

	if status := agentSummary(state.Waiting, state.Blocked); status != "" {
		entries = append(entries, trayAction(TrayCockpit, status))
	} else {
		entries = append(entries, trayAction(TrayCockpit, "Open the cockpit"))
	}

	if next := nextRunLabel(state); next != "" {
		entries = append(entries, TrayEntry{Label: next, Disabled: true})
	}

	entries = append(entries, traySeparator,
		trayAction(TrayFetch, "Fetch now"),
		trayAction(TrayTerminal, "New terminal"),
		trayAction(TraySettings, "Settings…"),
		traySeparator,
		recentSubmenu(state.Recent),
		traySeparator,
		pauseEntry(state),
	)

	if state.AutostartSupported {
		entries = append(entries, TrayEntry{ID: TrayAutostart, Label: "Start with Windows", Checkable: true, Checked: state.AutostartOn})
	}

	entries = append(entries, traySeparator,
		trayAction(TrayUpdate, "Check for updates"),
		trayAction(TrayDataFolder, "Open data folder"),
	)

	if state.Version != "" {
		entries = append(entries, TrayEntry{Label: "Version " + state.Version, Disabled: true})
	}

	return append(entries, traySeparator, trayAction(TrayQuit, "Quit"))
}

// nextRunLabel is de regel over de eerstvolgende geplande run, of leeg als er niets gepland is. Vandaag staat alleen het uur, een andere dag
// ook de dag van de week.
func nextRunLabel(state TrayState) string {
	if state.NextRun.IsZero() {
		return ""
	}

	next, now := state.NextRun.Local(), state.Now.Local()
	when := next.Format("Mon 15:04")
	if next.Year() == now.Year() && next.YearDay() == now.YearDay() {
		when = next.Format("15:04")
	}

	return fmt.Sprintf("Next scheduled run: %s, %s", state.NextTitle, when)
}

// agentSummary is de regel over de agents, of leeg als geen agent op de gebruiker wacht.
func agentSummary(waiting, blocked int) string {
	switch {
	case waiting > 0 && blocked > 0:
		return fmt.Sprintf("%d waiting for you, %d blocked", waiting, blocked)
	case waiting > 0:
		return fmt.Sprintf("%d waiting for you", waiting)
	case blocked > 0:
		return fmt.Sprintf("%d blocked", blocked)
	default:
		return ""
	}
}

// folderName is de naam van de laatste map in een pad, met / of \ als scheiding. filepath.Base kent alleen het
// scheidingsteken van het besturingssysteem; een pad uit de recente lijst kan ook van een ander systeem komen.
func folderName(path string) string {
	path = strings.TrimRight(path, `/\`)

	return path[strings.LastIndexAny(path, `/\`)+1:]
}

// recentSubmenu is het submenu met recente repositories; zonder zijn er geen items om in een submenu te zetten,
// dus dan staat er een uitgeschakelde regel.
func recentSubmenu(recent []TrayRecent) TrayEntry {
	menu := TrayEntry{Label: "Recent repositories"}

	for _, repository := range recent[:min(len(recent), MaxTrayRecent)] {
		label := repository.Name
		if label == "" {
			label = folderName(repository.Path)
		}

		menu.Children = append(menu.Children, trayAction(TrayOpenPrefix+repository.Path, label))
	}

	if len(menu.Children) == 0 {
		return TrayEntry{Label: "No recent repositories", Disabled: true}
	}

	return menu
}

func pauseEntry(state TrayState) TrayEntry {
	if state.PausedUntil.After(state.Now) {
		return trayAction(TrayResume, "Resume notifications (paused until "+state.PausedUntil.Local().Format("15:04")+")")
	}

	return trayAction(TrayPause, "Pause notifications for 1 hour")
}
