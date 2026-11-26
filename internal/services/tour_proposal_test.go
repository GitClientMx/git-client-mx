package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUnifiedDiff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, before, after, want string
	}{
		{"gelijk", "a\n", "a\n", ""},
		{"nieuw bestand", "", "x\ny\n", "--- /dev/null\n+++ b/F.md\n@@ -0,0 +1,2 @@\n+x\n+y\n"},
		{"onderaan", "a\nb\n", "a\nb\nc\n", "--- a/F.md\n+++ b/F.md\n@@ -1,2 +1,3 @@\n a\n b\n+c\n"},
		{"in het midden", "1\n2\n3\n4\n5\n6\n7\n8\n", "1\n2\n3\nX\n5\n6\n7\n8\n",
			"--- a/F.md\n+++ b/F.md\n@@ -1,7 +1,7 @@\n 1\n 2\n 3\n-4\n+X\n 5\n 6\n 7\n"},
		{"slotregel ontbrak", "a\nb", "a\nb\nc\n",
			"--- a/F.md\n+++ b/F.md\n@@ -1,2 +1,3 @@\n a\n-b\n\\ No newline at end of file\n+b\n+c\n"},
	}
	for _, tt := range tests {
		if got := unifiedDiff("F.md", tt.before, tt.after); got != tt.want {
			t.Errorf("%s:\n got %q\nwant %q", tt.name, got, tt.want)
		}
	}
}

func TestWithTourSection(t *testing.T) {
	t.Parallel()

	section := "<!-- map-from-history:start commit=abcdef1 date=2026-11-26 -->\nmap\n" + tourMarkEnd + "\n"

	if got := withTourSection("", section); got != "# Architecture\n\n"+section {
		t.Errorf("leeg bestand: %q", got)
	}
	if got := withTourSection("Intro\n", section); got != "Intro\n\n"+section {
		t.Errorf("onderaan: %q", got)
	}
	if got := withTourSection("Intro", section); got != "Intro\n\n"+section {
		t.Errorf("zonder slotregel: %q", got)
	}

	old := "Intro\n<!-- map-from-history:start commit=abcdef0 date=2026-01-01 -->\nold\n" + tourMarkEnd + "\nOutro\n"
	if got := withTourSection(old, section); got != "Intro\n"+section+"Outro\n" {
		t.Errorf("vervangen: %q", got)
	}

	// Zonder eindmarkering weten we niet wat van de app is: dan komt er een tweede stuk bij, niets wordt gewist.
	open := "Intro\n<!-- map-from-history:start commit=abcdef0 date=2026-01-01 -->\nold\n"
	if got := withTourSection(open, section); !strings.HasPrefix(got, open) {
		t.Errorf("zonder einde is er iets gewist: %q", got)
	}
}

func TestTourPropose(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	tourCommit(e, "Add api", map[string]string{"api/a.go": "0\n"})
	service := NewTourService(e.workspace, NewHotspotService(e.workspace))
	ctx := context.Background()

	status, err := service.MapStatus(ctx, e.root)
	if err != nil || status.Exists || status.HasMap || status.Stale {
		t.Fatalf("zonder bestand: %+v, %v", status, err)
	}

	proposal, err := service.Propose(ctx, e.root, TourQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if proposal.File != ArchitectureFile || !strings.HasPrefix(proposal.Diff, "--- /dev/null\n+++ b/ARCHITECTURE.md\n") {
		t.Fatalf("voorstel voor een nieuw bestand = %q", proposal.Diff)
	}
	for _, want := range []string{"+<!-- map-from-history:start commit=", "+## Map from history", "+#### `api/`", "+" + tourMarkEnd} {
		if !strings.Contains(proposal.Diff, want) {
			t.Errorf("diff lacks %q:\n%s", want, proposal.Diff)
		}
	}
	if strings.Contains(proposal.Section, "\r") || !strings.Contains(proposal.Section, "map-from-history:end") {
		t.Errorf("section = %q", proposal.Section)
	}
	if _, err := os.Stat(filepath.Join(e.dir, ArchitectureFile)); err == nil {
		t.Error("de app schreef zelf ARCHITECTURE.md")
	}

	// De gebruiker neemt het over, en later is de kaart ouder dan HEAD.
	e.write("ARCHITECTURE.md", "# Architecture\n\nOwn text.\n\n"+proposal.Section)
	status, err = service.MapStatus(ctx, e.root)
	if err != nil || !status.HasMap || status.Behind != 0 || status.Stale {
		t.Fatalf("na overnemen: %+v, %v", status, err)
	}

	for i := range staleCommits {
		tourCommit(e, fmt.Sprintf("More %d", i), map[string]string{"api/a.go": fmt.Sprint(i + 1)})
	}
	status, _ = service.MapStatus(ctx, e.root)
	if status.Behind != staleCommits || !status.Stale {
		t.Errorf("na %d commits: %+v", staleCommits, status)
	}

	again, err := service.Propose(ctx, e.root, TourQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(again.Diff, "-<!-- map-from-history:start") {
		t.Errorf("het nieuwe voorstel vervangt de oude kaart niet:\n%s", again.Diff)
	}
	if strings.Contains(again.Diff, "-Own text.") {
		t.Errorf("de tekst van de gebruiker staat in de diff als verwijderd:\n%s", again.Diff)
	}
	if !again.Status.Stale {
		t.Errorf("het voorstel meldt niet dat de oude kaart verouderd was: %+v", again.Status)
	}
}

func TestTourFileCoChange(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	tourCommit(e, "Start", map[string]string{"api/a.go": "0\n", "api/b.go": "0\n", "api/once.go": "0\n", "api/gone.go": "0\n"})
	for i := range 4 {
		files := map[string]string{"api/a.go": fmt.Sprint(i + 1), "api/b.go": fmt.Sprint(i + 1)}
		if i == 0 {
			files["api/once.go"] = "1"
		}
		tourCommit(e, fmt.Sprintf("Change %d", i), files)
	}
	e.git("rm", "--quiet", "--", "api/gone.go")
	e.git("commit", "--quiet", "--no-gpg-sign", "-m", "Remove")

	service := NewTourService(e.workspace, NewHotspotService(e.workspace))

	files, err := service.FileCoChange(context.Background(), e.root, "api/a.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "api/b.go" || files[0].Commits != 5 {
		t.Errorf("co-change of a.go = %+v, want only b.go (5 commits)", files)
	}

	if _, err := service.FileCoChange(context.Background(), e.root, "../x"); err == nil {
		t.Error("een pad buiten de repository is geweigerd")
	}
}
