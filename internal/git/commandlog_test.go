package git

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCommandLogKeepsTheNewestEntriesFirst(t *testing.T) {
	t.Parallel()

	log := NewCommandLog()
	for i := range CommandLogSize + 5 {
		log.add(CommandEntry{Command: "git " + string(rune('a'+i%26)), ExitCode: i})
	}

	entries := log.Entries()
	if len(entries) != CommandLogSize {
		t.Fatalf("len = %d, want %d", len(entries), CommandLogSize)
	}
	if entries[0].ExitCode != CommandLogSize+4 {
		t.Errorf("nieuwste regel = %d, want %d", entries[0].ExitCode, CommandLogSize+4)
	}
	if entries[len(entries)-1].ExitCode != 5 {
		t.Errorf("oudste regel = %d, want 5: de eerste vijf horen eruit gevallen te zijn", entries[len(entries)-1].ExitCode)
	}
	if entries[0].ID != int64(CommandLogSize+5) {
		t.Errorf("ID van de nieuwste = %d, want %d", entries[0].ID, CommandLogSize+5)
	}
}

func TestCommandLogClipsALongSentText(t *testing.T) {
	t.Parallel()

	log := NewCommandLog()
	// Meerbytetekens op de grens: de afkapping mag er geen doormidden snijden.
	long := strings.Repeat("é", maxLoggedSent)
	log.Record(CommandEntry{Kind: "claude", Sent: long})
	log.Record(CommandEntry{Kind: "claude", Sent: "kort"})

	entries := log.Entries()
	if entries[0].Sent != "kort" {
		t.Errorf("a short text must stay as it is, got %q", entries[0].Sent)
	}

	clipped := entries[1].Sent
	if len(clipped) > maxLoggedSent+100 || !strings.Contains(clipped, "more bytes were sent") {
		t.Errorf("the long text must be cut and say so, got %d bytes", len(clipped))
	}

	if !utf8.ValidString(clipped) {
		t.Error("the cut must fall on a character boundary")
	}
}

func TestCommandLogClearKeepsIDsUnique(t *testing.T) {
	t.Parallel()

	log := NewCommandLog()
	log.add(CommandEntry{})
	log.Clear()
	if got := log.Entries(); len(got) != 0 {
		t.Fatalf("na Clear: %d regels", len(got))
	}

	log.add(CommandEntry{})
	if got := log.Entries(); len(got) != 1 || got[0].ID != 2 {
		t.Errorf("na Clear en nog een regel: %+v, want één regel met ID 2", got)
	}
}

func TestNilCommandLogDoesNothing(t *testing.T) {
	t.Parallel()

	var log *CommandLog
	log.add(CommandEntry{})
	log.Clear()
	if got := log.Entries(); got != nil {
		t.Errorf("Entries() = %v, want nil", got)
	}
}

func TestDisplayCommandQuotesWhatTheShellWouldSplit(t *testing.T) {
	t.Parallel()

	got := displayCommand([]string{"commit", "-m", "fix: it's broken", "--", "a b.txt", ""})
	want := `git commit -m 'fix: it'\''s broken' -- 'a b.txt' ''`
	if got != want {
		t.Errorf("displayCommand = %s, want %s", got, want)
	}
}

func TestRunnerLogsSuccessAndFailure(t *testing.T) {
	requireGit(t)

	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()

	if _, err := r.Read(ctx, dir, "status", "--porcelain"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, dir, "checkout", "bestaat-niet"); err == nil {
		t.Fatal("verwachtte een fout")
	}

	entries := r.Commands().Entries()
	if len(entries) != 2 {
		t.Fatalf("%d regels, want 2: %+v", len(entries), entries)
	}

	failed, ok := entries[0], entries[1]
	if failed.Command != "git checkout bestaat-niet" || !failed.Failed() || failed.ReadOnly || failed.Output == "" || failed.Dir != dir {
		t.Errorf("mislukte aanroep = %+v", failed)
	}
	if ok.Command != "git status --porcelain" || ok.Failed() || !ok.ReadOnly || ok.Output != "" {
		t.Errorf("gelukte aanroep = %+v: zonder vaste opties, met de uitvoer leeg", ok)
	}
}

func TestRunnerLogHidesSecrets(t *testing.T) {
	requireGit(t)

	dir := newRepo(t)
	r := NewRunner()

	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	_, _ = r.Run(context.Background(), dir, "remote", "add", "origin", "https://jan:"+token+"@github.com/team/repo.git")

	entries := r.Commands().Entries()
	if len(entries) != 1 {
		t.Fatalf("%d regels, want 1", len(entries))
	}
	if strings.Contains(entries[0].Command, token) || !strings.Contains(entries[0].Command, "<redacted>") {
		t.Errorf("command = %s", entries[0].Command)
	}
}

func TestHiddenArgsStayOutOfTheLogAndTheError(t *testing.T) {
	t.Parallel()

	runner := NewRunner()
	dir := t.TempDir()
	if _, err := runner.Run(context.Background(), dir, "init", "--quiet"); err != nil {
		t.Skip("git is not available:", err)
	}

	secret := "ghp_nietEchtMaarWelEenGeheim0123456789"
	ctx := WithHiddenArgs(context.Background(), 1)
	// Een log in een lege repository mislukt (geen commits): zowel het log als de fout mogen de waarde niet tonen.
	_, err := runner.Read(ctx, dir, "log", "-S"+secret)

	var logged bool
	for _, entry := range runner.Commands().Entries() {
		if strings.Contains(entry.Command, secret) || strings.Contains(entry.Output, secret) {
			t.Errorf("the log shows the hidden value: %q", entry.Command)
		}
		if strings.Contains(entry.Command, hiddenArg) {
			logged = true
		}
	}
	if !logged {
		t.Error("the call must still be in the log, with the argument hidden")
	}
	if err != nil && strings.Contains(err.Error(), secret) {
		t.Errorf("the error shows the hidden value: %v", err)
	}
}
