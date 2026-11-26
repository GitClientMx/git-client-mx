package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretSmellInQueueHasNoValue(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	base := e.revParse("HEAD")
	e.write("conf.go", "package x\n\nvar token = \""+secretToken+"\"\n")
	e.write("guide.md", "token: "+secretAWS+"\n")
	e.git("add", ".")
	e.git("commit", "--quiet", "-m", "met geheim")
	merge := e.revParse("HEAD")

	// Afgezet: de scan draait niet en er is geen smell.
	if off, err := findSmells(context.Background(), e.workspace.git, e.root, base, merge, false); err != nil || len(off) != 0 {
		t.Fatalf("smells met de smell uit = %+v, %v; hoort leeg", off, err)
	}

	smells, err := findSmells(context.Background(), e.workspace.git, e.root, base, merge, true)
	if err != nil {
		t.Fatal(err)
	}

	// Alleen de zekere vondst (conf.go); het voorbeeld in een .md-bestand geeft geen smell.
	if len(smells) != 1 {
		t.Fatalf("smells = %+v, want er een", smells)
	}
	smell := smells[0]
	if smell.Kind != SmellSecret || smell.File != "conf.go" || smell.Line != 3 || smell.Pattern != "GitHub token" || smell.Text != "ghp_••••" {
		t.Errorf("smell = %+v", smell)
	}

	// Ook niet in de herstelopdracht aan de agent: alleen soort en plaats.
	prompt := feedbackPrompt(QueueItem{Branch: "agent/one", State: QueueReady, Smells: smells}, "main", "")
	if !strings.Contains(prompt, "conf.go:3, possible secret") || strings.Contains(prompt, secretToken[6:]) {
		t.Errorf("prompt = %q", prompt)
	}
}

func TestSmellTextDropsSecretsOfOtherSmells(t *testing.T) {
	t.Parallel()

	got := clipSmell("x() //nolint // https://user:hunter2hunter2@example.com/repo")
	if strings.Contains(got, "hunter2hunter2") {
		t.Errorf("clipSmell = %q", got)
	}
}

func TestSecretScanBranchAndHistory(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	worktree := filepath.Join(t.TempDir(), "agent-x")
	e.git("worktree", "add", "-b", "agent/x", worktree)

	if err := os.WriteFile(filepath.Join(worktree, "conf.go"), []byte("package x\n\nvar token = \""+secretToken+"\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.git("-C", worktree, "add", "conf.go")
	e.git("-C", worktree, "commit", "--quiet", "-m", "met geheim")

	service := NewSecretService(e.workspace, &fakeSecretStore{})
	ctx := context.Background()

	scan, err := service.ScanBranch(ctx, e.root, worktree)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Findings) != 1 || scan.Findings[0].Path != "conf.go" || scan.Findings[0].Masked != "ghp_••••" || !scan.Findings[0].Searchable {
		t.Fatalf("scan = %+v", scan)
	}

	history, err := service.FindBranchInHistory(ctx, e.root, worktree, scan.Findings[0].Key)
	if err != nil || len(history.Commits) != 1 {
		t.Errorf("historie = %+v, %v", history, err)
	}

	if _, err := service.ScanBranch(ctx, e.root, filepath.Join(t.TempDir(), "bestaat-niet")); err == nil {
		t.Error("een onbekende worktree moet een fout geven")
	}
}
