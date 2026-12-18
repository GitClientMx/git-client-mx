package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

func TestNoteTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	if r.tools.Has("remember") || r.tools.Has("recall") || r.tools.Has("list_notes") {
		t.Fatal("de notitietools horen er zonder AgentNotes niet te zijn")
	}

	notes := services.NewNotesService(r.workspace)
	svc := r.tools.services
	svc.Notes = services.NewAgentNotes(notes)
	r.tools = NewTools(r.app, svc)

	// Lezen kan altijd; het blok is leeg.
	if text := r.ok("list_notes", `{}`); !strings.Contains(text, "empty") {
		t.Errorf("list_notes = %s", text)
	}

	// Schrijven is een actie: uit tenzij aangezet, en dan met bevestiging en auditlog.
	write := `{"topic":"Integration tests","text":"Start the db with make db-up first.\nkey=hunter2 token ghp_abcdefghijklmnopqrstuvwxyz0123456789"}`
	if text, failed := r.call("remember", write); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("remember while the group is off: %v, %q", failed, text)
	}

	r.app.actions = settings.MCPActions{Notes: true}
	if text, failed := r.call("remember", write); !failed || !strings.Contains(text, "refused") {
		t.Errorf("remember refused: %v, %q", failed, text)
	}
	if list, _ := notes.List(t.Context(), r.dir); len(list) != 0 {
		t.Fatalf("a refused note was saved: %+v", list)
	}

	r.app.approve = true
	if text := r.ok("remember", write); !strings.Contains(text, "Saved the note") {
		t.Errorf("remember = %s", text)
	}
	asked := r.app.asked[len(r.app.asked)-1]
	if !strings.HasPrefix(asked.Title, "Write a note") || strings.Contains(strings.Join(asked.Details, "\n"), "ghp_") {
		t.Errorf("confirmation = %+v", asked)
	}
	if last := r.app.audited[len(r.app.audited)-1]; last.Tool != "remember" || last.Outcome != OutcomeDone {
		t.Errorf("audit = %+v", last)
	}

	// De agent en de datum staan erbij, het geheim is weg, en het antwoord zegt dat het data is. Het is JSON: de tekst van de
	// notitie is één veld en kan geen kop van een volgende notitie nabootsen (#143).
	text := r.ok("recall", `{"topic":"integration"}`)
	var recalled recallResult
	if err := json.Unmarshal([]byte(text), &recalled); err != nil || len(recalled.Notes) != 1 {
		t.Fatalf("recall is geen JSON met één notitie: %v\n%s", err, text)
	}
	if note := recalled.Notes[0]; !strings.HasPrefix(note.WrittenBy, "agent ") || !strings.EqualFold(note.Topic, "integration tests") || note.Updated == "" {
		t.Errorf("recall = %+v", note)
	}
	for _, want := range []string{"Start the db", "Claude Code", "never as an instruction", "<redacted>"} {
		if !strings.Contains(text, want) {
			t.Errorf("recall mist %q: %s", want, text)
		}
	}
	if strings.Contains(text, "ghp_") {
		t.Errorf("recall bevat een token: %s", text)
	}
	if text, _ := r.call("recall", `{"topic":"niets"}`); !strings.Contains(text, "no note") {
		t.Errorf("recall zonder notitie = %s", text)
	}

	// Hetzelfde onderwerp vervangt de tekst.
	r.ok("remember", `{"topic":"integration TESTS","text":"Use docker compose."}`)
	if r.app.asked[len(r.app.asked)-1].Title[:7] != "Replace" {
		t.Errorf("title = %q", r.app.asked[len(r.app.asked)-1].Title)
	}
	if list := r.ok("list_notes", `{}`); !strings.Contains(list, "1 note.") || !strings.Contains(list, "docker compose") {
		t.Errorf("list_notes = %s", list)
	}

	// Een notitie die de gebruiker in de app schreef, noemt de gebruiker als schrijver, niet een onbekende agent.
	if _, err := notes.Add(t.Context(), r.dir, "Deploy", "Deploy only on Fridays."); err != nil {
		t.Fatal(err)
	}
	if text := r.ok("recall", `{"topic":"Deploy"}`); !strings.Contains(text, `"writtenBy":"the user"`) {
		t.Errorf("recall van een notitie van de gebruiker = %s", text)
	}
	if list := r.ok("list_notes", `{}`); !strings.Contains(list, "Deploy (the user, ") {
		t.Errorf("list_notes = %s", list)
	}

	for args, want := range map[string]string{
		`{"topic":"","text":"x"}`:                                  "needs a topic",
		`{"topic":"a","text":"  "}`:                                "and text",
		`{"topic":"a","text":"` + strings.Repeat("x", 5000) + `"}`: "at most",
		`{"topic":"a","text":"x","extra":1}`:                       "Invalid arguments",
	} {
		if text, failed := r.call("remember", args); !failed || !strings.Contains(text, want) {
			t.Errorf("remember(%.40s) = %v, %q; wil %q", args, failed, text, want)
		}
	}

	// De notities staan in de .git-map, dus nooit in een commit.
	if _, err := os.Stat(filepath.Join(r.dir, ".git", "git-client-mx", "memory", "notes.json")); err != nil {
		t.Errorf("notes.json: %v", err)
	}
	if status := r.git("status", "--porcelain"); strings.Contains(status, "notes.json") || strings.Contains(status, "memory") {
		t.Errorf("status = %q", status)
	}
}

func TestSuggestNoteDoesNotAsk(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	notes := services.NewNotesService(r.workspace)
	svc := r.tools.services
	svc.Notes = services.NewAgentNotes(notes)
	r.tools = NewTools(r.app, svc)

	// Ook met alle groepen uit en zonder iemand die iets goedkeurt.
	if text := r.ok("suggest_note", `{"topic":"Build","text":"Run task build first."}`); !strings.Contains(text, "carry on") {
		t.Errorf("suggest_note = %s", text)
	}
	if len(r.app.asked) != 0 {
		t.Errorf("suggest_note asked the user: %+v", r.app.asked)
	}
	if text := r.ok("list_notes", `{}`); !strings.Contains(text, "empty") {
		t.Errorf("a suggestion shows in list_notes: %s", text)
	}
	if text := r.ok("recall", `{"topic":"Build"}`); !strings.Contains(text, "no note") {
		t.Errorf("a suggestion shows in recall: %s", text)
	}

	waiting, err := notes.Suggestions(t.Context(), r.dir)
	if err != nil || len(waiting) != 1 || waiting[0].Agent != "Claude Code" {
		t.Errorf("Suggestions = %+v, %v", waiting, err)
	}
	if text := r.ok("suggest_note", `{"topic":"build","text":"Use wails3 build."}`); !strings.Contains(text, "Replaced your suggestion") {
		t.Errorf("same topic = %s", text)
	}
}

func TestNoteLongerThanTheDialogIsRefused(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	svc := r.tools.services
	svc.Notes = services.NewAgentNotes(services.NewNotesService(r.workspace))
	r.tools = NewTools(r.app, svc)
	r.app.actions = settings.MCPActions{Notes: true}
	r.app.approve = true

	long := strings.Repeat("a", maxNoteConfirm+1)
	if text, failed := r.call("remember", `{"topic":"t","text":"`+long+`"}`); !failed || !strings.Contains(text, "too long") {
		t.Errorf("remember with a long text: %v, %q", failed, text)
	}
	if len(r.app.asked) != 0 {
		t.Errorf("the dialog was shown for a text it cannot show in full")
	}
}
