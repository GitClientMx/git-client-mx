package desktop

import (
	"log/slog"
	"sync"

	"git-client-mx/internal/settings"
)

const (
	// DefaultWindowWidth is de breedte van het hoofdvenster zolang de gebruiker er zelf geen koos.
	DefaultWindowWidth = 1430
	// DefaultWindowHeight is de hoogte daarbij.
	DefaultWindowHeight = 950
	// MinWindowWidth is de kleinste breedte van het hoofdvenster.
	MinWindowWidth = 800
	// MinWindowHeight is de kleinste hoogte ervan.
	MinWindowHeight = 500

	// sizeRounding is hoeveel een maat mag verschillen zonder dat de gebruiker hem veranderde: bij
	// een schermschaal zoals 150% komt een gezette maat niet altijd op de pixel terug.
	sizeRounding = 2
)

// WindowStore bewaart de stand van het hoofdvenster; *settings.Store doet dat.
type WindowStore interface {
	Window() (settings.WindowState, error)
	SetWindow(window settings.WindowState) error
}

// WindowSnapshot is hoe het venster er op een moment bij staat.
type WindowSnapshot struct {
	Width      int
	Height     int
	Maximised  bool
	Minimised  bool
	Fullscreen bool
}

// WindowMemory onthoudt tussen twee keer starten of het hoofdvenster gemaximaliseerd is en hoe
// groot het anders is.
type WindowMemory struct {
	store WindowStore

	mu       sync.Mutex
	state    settings.WindowState
	saved    settings.WindowState
	tracking bool
	// appliedWidth en appliedHeight zijn de maat die het venster bij het herstellen kreeg, tot de
	// gebruiker hem verandert. Die kan kleiner zijn dan de bewaarde maat, omdat dit scherm kleiner is.
	appliedWidth  int
	appliedHeight int
}

// NewWindowMemory leest de bewaarde stand. Lukt dat niet, dan begint de app met de standaardmaat.
func NewWindowMemory(store WindowStore) *WindowMemory {
	state, err := store.Window()
	if err != nil {
		slog.Warn("read window state", "error", err)
	}

	return &WindowMemory{store: store, state: state, saved: state}
}

// Fit geeft de maat en stand voor een scherm met deze werkruimte (zonder taakbalk). Past de bewaarde
// maat er niet op, dan wordt hij kleiner. Een werkruimte van 0 is onbekend en begrenst niets.
func (m *WindowMemory) Fit(areaWidth, areaHeight int) (width, height int, maximised bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return fitSide(m.state.Width, DefaultWindowWidth, areaWidth),
		fitSide(m.state.Height, DefaultWindowHeight, areaHeight),
		m.state.Maximised
}

func fitSide(saved, fallback, available int) int {
	if saved <= 0 {
		saved = fallback
	}
	if available <= 0 {
		return saved
	}

	return min(saved, available)
}

// Track begint met bijhouden, nadat het venster hersteld is op deze maat. Wat het venster daarvoor
// meldt, is niet door de gebruiker gedaan en telt niet.
func (m *WindowMemory) Track(width, height int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.tracking = true
	m.appliedWidth, m.appliedHeight = width, height
}

// Observe neemt over hoe het venster er nu bij staat. Geminimaliseerd en volledig scherm zeggen niets
// over de stand van de volgende keer.
func (m *WindowMemory) Observe(window WindowSnapshot) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.tracking || window.Minimised || window.Fullscreen {
		return
	}
	m.state.Maximised = window.Maximised
	if window.Maximised || window.Width < MinWindowWidth || window.Height < MinWindowHeight {
		return
	}
	if nearly(window.Width, m.appliedWidth) && nearly(window.Height, m.appliedHeight) {
		return
	}
	m.appliedWidth, m.appliedHeight = 0, 0
	m.state.Width, m.state.Height = window.Width, window.Height
}

func nearly(a, b int) bool {
	return a-b <= sizeRounding && b-a <= sizeRounding
}

// Save schrijft de stand weg als die veranderd is.
func (m *WindowMemory) Save() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.state == m.saved {
		return
	}
	if err := m.store.SetWindow(m.state); err != nil {
		slog.Warn("save window state", "error", err)

		return
	}
	m.saved = m.state
}
