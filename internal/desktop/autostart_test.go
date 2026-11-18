package desktop

import "testing"

func TestAutostartCommand(t *testing.T) {
	if got, want := AutostartCommand(`C:\a b\app.exe`), `"C:\a b\app.exe" --minimized`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestStartMinimised(t *testing.T) {
	if !StartMinimised([]string{"--minimized"}) {
		t.Error("met de vlag hoort minimaal te starten")
	}
	if StartMinimised(nil) || StartMinimised([]string{"other"}) {
		t.Error("zonder de vlag hoort het venster gewoon te openen")
	}
}
