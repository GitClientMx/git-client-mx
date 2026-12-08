package desktop

import (
	"io"
	"strings"
	"testing"
)

// De commandoregel gaat zoals getypt naar cmd.exe, ook met aanhalingstekens en &&.
func TestStartCommandInPseudoConsoleKeepsQuotes(t *testing.T) {
	console, err := StartCommandInPseudoConsole(t.TempDir(), `echo "een twee" && echo drie`, nil, 120, 30)
	if err != nil {
		t.Fatal(err)
	}

	output := make(chan string, 1)
	go func() {
		data, err := io.ReadAll(console)
		if err != nil {
			// Wat gelezen is, telt; een gesloten console geeft hier een fout.
			t.Log(err)
		}
		output <- string(data)
	}()
	code := console.Wait()
	console.Close()

	got := <-output
	if code != 0 || !strings.Contains(got, `"een twee"`) || strings.Contains(got, `\"`) || !strings.Contains(got, "drie") {
		t.Errorf("exit %d, output %q", code, got)
	}
}

// De extra variabelen komen bij de omgeving van de app, die gewoon meegaat.
func TestStartCommandInPseudoConsoleAddsVariables(t *testing.T) {
	t.Setenv("GCMX_VAN_DE_APP", "app")
	console, err := StartCommandInPseudoConsole(t.TempDir(), `echo [%GCMX_VAN_DE_APP%][%GCMX_EXTRA%]`, []string{"GCMX_EXTRA=extra"}, 120, 30)
	if err != nil {
		t.Fatal(err)
	}

	output := make(chan string, 1)
	go func() {
		data, err := io.ReadAll(console)
		if err != nil {
			// Wat gelezen is, telt; een gesloten console geeft hier een fout.
			t.Log(err)
		}
		output <- string(data)
	}()
	code := console.Wait()
	console.Close()

	if got := <-output; code != 0 || !strings.Contains(got, "[app][extra]") {
		t.Errorf("exit %d, output %q", code, got)
	}
}
