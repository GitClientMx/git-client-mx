package desktop

import (
	"io"
	"strings"
	"testing"
)

// De commandoregel gaat zoals getypt naar cmd.exe, ook met aanhalingstekens en &&.
func TestStartCommandInPseudoConsoleKeepsQuotes(t *testing.T) {
	console, err := StartCommandInPseudoConsole(t.TempDir(), `echo "een twee" && echo drie`, 120, 30)
	if err != nil {
		t.Fatal(err)
	}

	output := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(console) //nolint:errcheck // Wat gelezen is, telt.
		output <- string(data)
	}()
	code := console.Wait()
	console.Close()

	got := <-output
	if code != 0 || !strings.Contains(got, `"een twee"`) || strings.Contains(got, `\"`) || !strings.Contains(got, "drie") {
		t.Errorf("exit %d, output %q", code, got)
	}
}
