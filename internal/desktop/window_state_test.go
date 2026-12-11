package desktop

import (
	"path/filepath"
	"testing"

	"git-client-mx/internal/settings"
)

// restart is een keer starten, herstellen op een scherm, de gebeurtenissen en afsluiten.
func restart(store *settings.Store, areaWidth, areaHeight int, events ...WindowSnapshot) (width, height int, maximised bool) {
	memory := NewWindowMemory(store)
	width, height, maximised = memory.Fit(areaWidth, areaHeight)
	memory.Track(width, height)
	for _, event := range events {
		memory.Observe(event)
	}
	memory.Save()

	return width, height, maximised
}

func TestWindowMemory(t *testing.T) {
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	expect := func(step string, width, height int, maximised bool, wantWidth, wantHeight int, wantMaximised bool) {
		t.Helper()
		if width != wantWidth || height != wantHeight || maximised != wantMaximised {
			t.Errorf("%s: got %dx%d maximised %v, want %dx%d maximised %v",
				step, width, height, maximised, wantWidth, wantHeight, wantMaximised)
		}
	}

	width, height, maximised := restart(store, 2560, 1400, WindowSnapshot{Width: 1800, Height: 1100})
	expect("first start", width, height, maximised, DefaultWindowWidth, DefaultWindowHeight, false)

	// Op de laptop past het niet. Het verkleinde venster meldt zich (een pixel anders door de
	// schaal), maar dat is niet de gebruiker: de maat van thuis blijft staan.
	width, height, maximised = restart(store, 1280, 680, WindowSnapshot{Width: 1279, Height: 681})
	expect("laptop", width, height, maximised, 1280, 680, false)

	width, height, maximised = restart(store, 2560, 1400,
		WindowSnapshot{Width: 2576, Height: 1416, Maximised: true},
		WindowSnapshot{Width: 160, Height: 28, Minimised: true},
		WindowSnapshot{Width: 2560, Height: 1440, Fullscreen: true})
	expect("home again", width, height, maximised, 1800, 1100, false)

	width, height, maximised = restart(store, 1280, 680, WindowSnapshot{Width: 1000, Height: 600})
	expect("maximised on the laptop", width, height, maximised, 1280, 680, true)

	width, height, maximised = restart(store, 0, 0)
	expect("unknown screen", width, height, maximised, 1000, 600, false)
}

func TestWindowMemoryIgnoresEventsBeforeRestoring(t *testing.T) {
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"))
	want := settings.WindowState{Width: 1200, Height: 800, Maximised: true}
	if err := store.SetWindow(want); err != nil {
		t.Fatal(err)
	}

	memory := NewWindowMemory(store)
	memory.Observe(WindowSnapshot{Width: DefaultWindowWidth, Height: DefaultWindowHeight})
	memory.Save()

	if got, err := store.Window(); err != nil || got != want {
		t.Errorf("Window() = %+v, %v; want %+v", got, err, want)
	}
}
