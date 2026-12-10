package chatlog

import (
	"encoding/json"
	"strings"
	"testing"

	"git-client-mx/internal/redact"
)

// toolLine geeft de regel van het uittreksel voor een Bash-aanroep zonder omschrijving.
func toolLine(t *testing.T, command string) string {
	t.Helper()

	input, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		t.Fatal(err)
	}
	reader := &transcriptReader{commits: map[string]bool{}}
	reader.toolUse(transcriptBlock{Type: "tool_use", ID: "t1", Name: "Bash", Input: input})
	if len(reader.window) != 1 {
		t.Fatalf("window = %+v", reader.window)
	}

	// Zoals Add het bewaart.
	return Scrub(reader.window[0].Text)
}

// De naam van de tool voor de opdracht mag de regels die op het begin van een regel letten niet uitschakelen.
func TestToolLineRedactsAnAssignmentAtTheStartOfACommand(t *testing.T) {
	for _, command := range []string{"PGPASSWORD=hunter2 psql -h db", "export API_TOKEN=hunter2"} {
		got := toolLine(t, command)
		if strings.Contains(got, "hunter2") || !strings.Contains(got, redact.Marker) || !strings.HasPrefix(got, "Bash ") {
			t.Errorf("%q werd %q", command, got)
		}
	}
}

// Een geheim dat over de grens van de regel loopt, wordt eerst weggehaald en dan pas afgekapt.
func TestToolLineRedactsBeforeCutting(t *testing.T) {
	command := "deploy " + strings.Repeat("x", 260) + ` --set token="Zk3J9qLm2Xv8Rt5Yb1Nc7Wd4Hf6Sg0Pa"`

	if got := toolLine(t, command); strings.Contains(got, "Zk3J9q") || !strings.Contains(got, redact.Marker) {
		t.Errorf("het geheim is niet vóór het afkappen weggehaald: %q", got)
	}
}
