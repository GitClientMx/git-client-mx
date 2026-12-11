package desktop

import "testing"

func TestHidesToTray(t *testing.T) {
	if !HidesToTray("windows", false) {
		t.Error("de desktop-app op Windows hoort in de tray te blijven")
	}
	if HidesToTray("windows", true) || HidesToTray("linux", false) || HidesToTray("darwin", false) {
		t.Error("zonder venster of zonder Windows hoort sluiten de app te sluiten")
	}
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
