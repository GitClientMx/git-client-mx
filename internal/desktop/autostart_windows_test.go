package desktop

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Een eigen sleutel onder HKCU: de echte Run-sleutel van de gebruiker blijft onaangeroerd.
func TestRunKey(t *testing.T) {
	const path = `Software\git-client-mx-test\Run`
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, path)
		_ = registry.DeleteKey(registry.CURRENT_USER, `Software\git-client-mx-test`)
	})

	key := RunKey{Path: path, Name: "Test"}

	if _, ok, err := key.Command(); err != nil || ok {
		t.Fatalf("zonder sleutel: ok=%v err=%v", ok, err)
	}
	if err := key.Remove(); err != nil {
		t.Fatalf("weghalen zonder sleutel: %v", err)
	}

	want := AutostartCommand(`C:\Program Files\App\app.exe`)
	if err := key.Set(want); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := key.Command(); err != nil || !ok || got != want {
		t.Fatalf("na Set: got=%q ok=%v err=%v", got, ok, err)
	}

	if err := key.Remove(); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := key.Command(); ok {
		t.Error("de waarde hoort weg te zijn")
	}
	if err := key.Remove(); err != nil {
		t.Errorf("twee keer weghalen: %v", err)
	}
}
