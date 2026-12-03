package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/git"
)

// memoryOrigin is een OriginSettings in het geheugen.
type memoryOrigin struct {
	mu      sync.Mutex
	include map[string]bool
}

func (m *memoryOrigin) IncludeAgentRequest(repository string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.include[repository], nil
}

func (m *memoryOrigin) SetIncludeAgentRequest(repository string, include bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.include == nil {
		m.include = map[string]bool{}
	}
	m.include[repository] = include

	return nil
}

func commitAt(t *testing.T, dir string) string {
	t.Helper()

	head, err := git.NewRunner().Head(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}

	return head.Commit
}

func TestOriginNoteRoundTrip(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 21, 9, 30, 0, 0, time.UTC)
	note := formatOrigin(Origin{Agent: AgentClaudeCode, Model: "claude-opus-4", Time: at, Request: "fix de bug"})
	if want := "Agent: Claude Code\nModel: claude-opus-4\nTime: 2026-11-21T09:30:00Z\nRequest: fix de bug"; note != want {
		t.Errorf("formatOrigin = %q", note)
	}

	origin, ok := parseOrigin(note + "\n\nAgent: Iets anders\nModel: x")
	if !ok || origin.Agent != AgentClaudeCode || origin.Model != "claude-opus-4" || !origin.Time.Equal(at) || origin.Request != "fix de bug" {
		t.Errorf("parseOrigin = %+v, %v (de eerste herkomst telt)", origin, ok)
	}

	// Zonder model en opdracht: alleen agent en tijd.
	if note := formatOrigin(Origin{Agent: AgentClaudeCode, Time: at}); strings.Contains(note, "Model") || strings.Contains(note, "Request") {
		t.Errorf("formatOrigin zonder model of opdracht = %q", note)
	}
	if _, ok := parseOrigin("Request: dit is geen herkomst"); ok {
		t.Error("een note zonder agent is geen herkomst")
	}
}

func TestBlameShowsTheOriginPerCommit(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	history := NewHistoryService(w.workspace)

	one := w.create("one")
	w.commitIn(one, "b.txt", "van de agent\n")
	agentCommit := commitAt(t, one)
	w.list()

	blame, err := history.Blame(ctx, w.root, "b.txt", agentCommit)
	if err != nil {
		t.Fatal(err)
	}
	if len(blame.Commits) != 1 || blame.Commits[0].Origin == nil || blame.Commits[0].Origin.Agent != AgentClaudeCode {
		t.Fatalf("commits in blame = %+v, hoort de herkomst van de agent te hebben", blame.Commits)
	}

	// Een bestand van de mens op main heeft geen herkomst.
	w.commit("mens.txt", "van de mens\n")
	blame, err = history.Blame(ctx, w.root, "mens.txt", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range blame.Commits {
		if c.Origin != nil {
			t.Errorf("herkomst bij een commit van de mens: %+v", c.Origin)
		}
	}
}

func TestListStampsOriginOfAgentCommitsOnly(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	history := NewHistoryService(w.workspace)

	one := w.create("one")
	w.commitIn(one, "b.txt", "b\n")
	agentCommit := commitAt(t, one)
	mainCommit := commitAt(t, w.root)

	w.list()
	w.list() // Een tweede keer geeft geen tweede note.

	details, err := history.Commit(ctx, w.root, agentCommit)
	if err != nil {
		t.Fatal(err)
	}
	if details.Origin == nil || details.Origin.Agent != AgentClaudeCode || details.Origin.Request != "" || details.Origin.Model != "" || details.Origin.Time.IsZero() {
		t.Errorf("Origin van de agent-commit = %+v", details.Origin)
	}
	// Het bericht blijft zoals het was: de herkomst staat niet in een trailer.
	if details.Body != "" || details.Subject != "commit b.txt" {
		t.Errorf("het bericht veranderde: %q / %q", details.Subject, details.Body)
	}
	if note := runInOut(t, w.root, "notes", "--ref="+git.ProvenanceNotes, "show", agentCommit); strings.Count(note, "Agent:") != 1 {
		t.Errorf("note = %q, hoort één herkomst te hebben", note)
	}

	// Een commit van de mens op main heeft geen herkomst.
	details, err = history.Commit(ctx, w.root, mainCommit)
	if err != nil {
		t.Fatal(err)
	}
	if details.Origin != nil {
		t.Errorf("Origin van een commit op main = %+v", details.Origin)
	}

	// De badge in Historie: alleen de agent-commit heeft een herkomst.
	page, err := history.Log(ctx, w.root, HistoryQuery{All: true}, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, entry := range page.Entries {
		if (entry.Origin != nil) != (entry.Hash == agentCommit) {
			t.Errorf("Origin van %s = %+v", entry.Subject, entry.Origin)
		}
		seen++
	}
	if seen < 2 {
		t.Errorf("de log heeft %d commits", seen)
	}
}

func TestOriginKeepsTheRequestOutUnlessAsked(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	settings := &memoryOrigin{}
	EnableOrigins(w.terminals, w.workspace, settings)
	history := NewHistoryService(w.workspace)

	prompt := "Haal https://jan:hunter2geheim@example.invalid/repo.git op en fix de bug"
	notify := func(dir string) {
		for _, fn := range w.terminals.sessionObservers.all() {
			fn(Terminal{Path: dir}, "claude-opus-4")
		}
		for _, fn := range w.terminals.submitObservers.all() {
			fn(Terminal{Path: dir}, prompt)
		}
	}

	// Standaard uit: wel het model, nooit de opdracht.
	one := w.create("one")
	notify(one)
	w.commitIn(one, "b.txt", "b\n")
	w.list()
	details, _ := history.Commit(ctx, w.root, commitAt(t, one))
	if details.Origin == nil || details.Origin.Model != "claude-opus-4" || details.Origin.Request != "" {
		t.Errorf("Origin met de instelling uit = %+v", details.Origin)
	}

	// Aan: de opdracht komt erin, zonder het wachtwoord.
	if err := settings.SetIncludeAgentRequest(w.root, true); err != nil {
		t.Fatal(err)
	}
	two := w.create("two")
	notify(two)
	w.commitIn(two, "c.txt", "c\n")
	w.list()
	details, _ = history.Commit(ctx, w.root, commitAt(t, two))
	if details.Origin == nil || !strings.Contains(details.Origin.Request, "fix de bug") || strings.Contains(details.Origin.Request, "hunter2geheim") {
		t.Errorf("Origin met de instelling aan = %+v", details.Origin)
	}
	if note := runInOut(t, w.root, "notes", "--ref="+git.ProvenanceNotes, "show", commitAt(t, two)); strings.Contains(note, "hunter2geheim") {
		t.Errorf("het wachtwoord staat in de note: %q", note)
	}
}

func TestOriginIsNeverPushedWithTheIntentNotes(t *testing.T) {
	t.Parallel()

	// De herkomst heeft een eigen ref: wat Release... van de intent-notes meepusht, raakt haar niet.
	if git.ProvenanceNotes == git.IntentNotes || strings.HasPrefix(git.ProvenanceNotes, git.IntentNotes+"/") {
		t.Errorf("ProvenanceNotes %q hoort naast IntentNotes %q te staan", git.ProvenanceNotes, git.IntentNotes)
	}
}

func TestProvenanceServiceKeepsTheChoice(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	settings := &memoryOrigin{}
	service := NewProvenanceService(w.workspace, settings)

	if on, err := service.RequestIncluded(ctx, w.root); err != nil || on {
		t.Fatalf("RequestIncluded = %v, %v, hoort standaard uit te zijn", on, err)
	}
	if err := service.SetRequestIncluded(ctx, w.root, true); err != nil {
		t.Fatal(err)
	}
	if on, _ := service.RequestIncluded(ctx, w.root); !on {
		t.Error("de keuze bleef niet staan")
	}
	if _, err := service.RequestIncluded(ctx, filepath.Join(w.root, "niet-open")); err == nil {
		t.Error("een repository die niet open is, geeft een fout")
	}
}

func TestShareCountsAgentLinesAndWhatSurvived(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	service := NewProvenanceService(w.workspace, &memoryOrigin{})

	// Zonder agent-commits is er niets te tonen.
	if share, err := service.Share(ctx, w.root, ""); err != nil || share.Commits != 0 || len(share.Rows) != 0 {
		t.Fatalf("Share zonder herkomst = %+v, %v", share, err)
	}

	// Een agent schrijft vier regels in src/, en een bestand in docs/.
	one := w.create("one")
	for file, content := range map[string]string{"src/x.txt": "een\ntwee\ndrie\nvier\n", "docs/y.txt": "uitleg\n"} {
		path := filepath.Join(one, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		runIn(t, one, "add", "--", file)
	}
	runIn(t, one, "commit", "--quiet", "-m", "agent werk")
	w.list()

	// Het werk komt op main, een mens past één regel aan en schrijft zelf een bestand.
	runIn(t, w.root, "merge", "--quiet", "--no-ff", "-m", "merge", "agent/one")
	edited := filepath.Join(w.root, "src", "x.txt")
	if err := os.WriteFile(edited, []byte("een\nTWEE\ndrie\nvier\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.root, "src", "mens.txt"), []byte("a\nb\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runIn(t, w.root, "add", "--", "src")
	runIn(t, w.root, "commit", "--quiet", "-m", "mens werk")

	share, err := service.Share(ctx, w.root, "")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]ShareRow{}
	for _, row := range share.Rows {
		rows[row.Path] = row
	}
	if src := rows["src"]; !src.Folder || src.Written != 4 || src.AgentLines != 3 || src.Lines != 6 {
		t.Errorf("src = %+v, hoort 4 geschreven, 3 over en 6 regels te hebben", src)
	}
	if docs := rows["docs"]; docs.Written != 1 || docs.AgentLines != 1 || docs.Lines != 1 {
		t.Errorf("docs = %+v", docs)
	}
	if a := rows["a.txt"]; a.Written != 0 || a.AgentLines != 0 || a.Lines != 1 {
		t.Errorf("a.txt = %+v, de mens schreef het", a)
	}
	if share.Commits != 1 || share.Written != 5 || share.AgentLines != 4 || share.Truncated {
		t.Errorf("Share = %+v", share)
	}

	// Eén map dieper.
	inner, err := service.Share(ctx, w.root, "src")
	if err != nil {
		t.Fatal(err)
	}
	if len(inner.Rows) != 2 || inner.Rows[0].Path != "src/x.txt" || inner.Rows[0].Folder || inner.Rows[0].AgentLines != 3 {
		t.Errorf("Share(src) = %+v", inner.Rows)
	}
	if _, err := service.Share(ctx, w.root, "../buiten"); err == nil {
		t.Error("een pad buiten de repository hoort te falen")
	}
}
