//go:build !windows

package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// SecureClipboard is buiten Windows het klembord van Wails (clipboard_windows.go is de echte).
type SecureClipboard struct{}

// SetText zet tekst op het klembord.
func (SecureClipboard) SetText(text string) bool {
	return application.Get().Clipboard.SetText(text)
}

// Text is de tekst op het klembord.
func (SecureClipboard) Text() (string, bool) {
	return application.Get().Clipboard.Text()
}
