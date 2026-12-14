package desktop

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHidesToTray(t *testing.T) {
	if !HidesToTray("windows", false) {
		t.Error("de desktop-app op Windows hoort in de tray te blijven")
	}
	if HidesToTray("windows", true) || HidesToTray("linux", false) || HidesToTray("darwin", false) {
		t.Error("zonder venster of zonder Windows hoort sluiten de app te sluiten")
	}
}

func labels(entries []TrayEntry) []string {
	var out []string

	for _, entry := range entries {
		if !entry.Separator {
			out = append(out, entry.Label)
		}
	}

	return out
}

func find(entries []TrayEntry, id string) (TrayEntry, bool) {
	for _, entry := range entries {
		if entry.ID == id {
			return entry, true
		}
	}

	return TrayEntry{}, false
}

func TestTrayMenuQuietState(t *testing.T) {
	entries := TrayMenu(TrayState{Now: time.Now()})

	got := labels(entries)
	want := []string{
		"Open Git Client MX", "Open the cockpit", "Fetch now", "New terminal", "Settings…",
		"No recent repositories", "Pause notifications for 1 hour", "Check for updates", "Open data folder", "Quit",
	}

	if !slices.Equal(got, want) {
		t.Errorf("menu = %q, want %q", got, want)
	}
}

func TestTrayMenuAgentSummary(t *testing.T) {
	for name, test := range map[string]struct {
		waiting, blocked int
		want             string
	}{
		"wachtend":           {2, 0, "2 waiting for you"},
		"vastgelopen":        {0, 1, "1 blocked"},
		"allebei":            {1, 3, "1 waiting for you, 3 blocked"},
		"niets te melden":    {0, 0, "Open the cockpit"},
		"alleen de teller":   {5, 0, "5 waiting for you"},
		"nog een vastzitter": {0, 2, "2 blocked"},
	} {
		entry, ok := find(TrayMenu(TrayState{Waiting: test.waiting, Blocked: test.blocked}), TrayCockpit)
		if !ok || entry.Label != test.want {
			t.Errorf("%s: cockpit-regel = %q (aanwezig %v), want %q", name, entry.Label, ok, test.want)
		}
	}
}

func TestTrayMenuRecentRepositories(t *testing.T) {
	recent := []TrayRecent{{Path: `C:\code\app`, Name: "app"}, {Path: `C:\code\zonder-naam`}}
	for i := range 10 {
		recent = append(recent, TrayRecent{Path: fmt.Sprintf(`C:\code\r%d`, i), Name: fmt.Sprintf("r%d", i)})
	}

	var submenu TrayEntry

	for _, entry := range TrayMenu(TrayState{Recent: recent}) {
		if entry.Label == "Recent repositories" {
			submenu = entry
		}
	}

	if len(submenu.Children) != MaxTrayRecent {
		t.Fatalf("recente repositories = %d, want %d", len(submenu.Children), MaxTrayRecent)
	}

	if first := submenu.Children[0]; first.ID != `open:C:\code\app` || first.Label != "app" {
		t.Errorf("eerste = %+v", first)
	}

	if second := submenu.Children[1]; second.Label != "zonder-naam" {
		t.Errorf("zonder naam hoort de mapnaam te tonen, kreeg %q", second.Label)
	}
}

func TestTrayMenuAutostartOnlyWhenSupported(t *testing.T) {
	if _, ok := find(TrayMenu(TrayState{}), TrayAutostart); ok {
		t.Error("zonder ondersteuning hoort er geen regel voor starten met Windows te staan")
	}

	entry, ok := find(TrayMenu(TrayState{AutostartSupported: true, AutostartOn: true}), TrayAutostart)
	if !ok || !entry.Checkable || !entry.Checked {
		t.Errorf("autostart = %+v (aanwezig %v), want een aangevinkte regel", entry, ok)
	}
}

func TestTrayMenuPause(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	if _, ok := find(TrayMenu(TrayState{Now: now}), TrayPause); !ok {
		t.Error("zonder pauze hoort er een regel om te pauzeren te staan")
	}

	if _, ok := find(TrayMenu(TrayState{Now: now, PausedUntil: now.Add(-time.Minute)}), TrayPause); !ok {
		t.Error("een pauze in het verleden telt niet meer")
	}

	until := now.Add(TrayPauseFor)
	entry, ok := find(TrayMenu(TrayState{Now: now, PausedUntil: until}), TrayResume)

	if !ok || !strings.Contains(entry.Label, until.Local().Format("15:04")) {
		t.Errorf("tijdens de pauze hoort er een regel om te hervatten met de eindtijd te staan, kreeg %q (aanwezig %v)", entry.Label, ok)
	}
}

func TestTrayMenuVersionIsDisabled(t *testing.T) {
	entries := TrayMenu(TrayState{Version: "1.2.3"})

	for _, entry := range entries {
		if entry.Label == "Version 1.2.3" {
			if !entry.Disabled || entry.ID != "" {
				t.Errorf("de versieregel hoort uitgeschakeld te zijn en niets te doen: %+v", entry)
			}

			return
		}
	}

	t.Error("geen versieregel")
}

func TestStartFor(t *testing.T) {
	for name, test := range map[string]struct {
		args []string
		tray bool
		want WindowStart
	}{
		"gewone start":                {nil, true, StartShown},
		"gewone start zonder tray":    {nil, false, StartShown},
		"met Windows mee":             {[]string{MinimisedFlag}, true, StartInTray},
		"geminimaliseerd zonder tray": {[]string{MinimisedFlag}, false, StartInTaskbar},
	} {
		if got := StartFor(test.args, test.tray); got != test.want {
			t.Errorf("%s: StartFor = %v, want %v", name, got, test.want)
		}
	}
}

func TestTrayMenuNextScheduledRun(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.Local)

	for _, label := range labels(TrayMenu(TrayState{Now: now})) {
		if strings.HasPrefix(label, "Next scheduled run") {
			t.Fatalf("zonder geplande run staat er geen regel: %q", label)
		}
	}

	for name, test := range map[string]struct {
		at   time.Time
		want string
	}{
		"vandaag": {now.Add(5 * time.Hour), "Next scheduled run: Fix newly failing tests, 15:00"},
		"morgen":  {now.Add(17 * time.Hour), "Next scheduled run: Fix newly failing tests, Tue 03:00"},
	} {
		entries := TrayMenu(TrayState{Now: now, NextRun: test.at, NextTitle: "Fix newly failing tests"})
		var found TrayEntry
		for _, entry := range entries {
			if entry.Disabled && entry.Label == test.want {
				found = entry
			}
		}
		if found.Label == "" {
			t.Errorf("%s: geen regel %q in %v", name, test.want, labels(entries))
		}
	}
}
