package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Een geheim dat een latere commit weghaalt, gaat met de historie mee en moet dus gevonden worden, met de commit die
// het binnenbracht.
func TestSecretScanFindsWhatALaterCommitRemoved(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	worktree := filepath.Join(t.TempDir(), "agent-x")
	e.git("worktree", "add", "-b", "agent/x", worktree)

	commit := func(content, message string) {
		t.Helper()

		if err := os.WriteFile(filepath.Join(worktree, "conf.go"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		e.git("-C", worktree, "add", "conf.go")
		e.git("-C", worktree, "commit", "--quiet", "-m", message)
	}
	commit("package x\n\nvar token = \""+secretToken+"\"\n", "met geheim")
	added := e.revParse("agent/x")
	commit("package x\n", "geheim weg")

	service := NewSecretService(e.workspace, &fakeSecretStore{})
	ctx := context.Background()
	scan, err := service.ScanBranch(ctx, e.root, worktree)
	if err != nil {
		t.Fatal(err)
	}
	if len(scan.Findings) != 1 || scan.Findings[0].Path != "conf.go" || scan.Findings[0].Line != 3 || scan.Findings[0].Commit != added {
		t.Fatalf("scan = %+v, want de vondst uit %s", scan, added)
	}

	// Zoeken in de historie werkt ook voor zo'n vondst: toegevoegd en weggehaald.
	history, err := service.FindBranchInHistory(ctx, e.root, worktree, scan.Findings[0].Key)
	if err != nil || len(history.Commits) != 2 {
		t.Errorf("historie = %+v, %v", history, err)
	}

	// Staat de waarde er aan het eind weer, dan is het de gewone vondst, zonder commit.
	commit("package x\n\nvar token = \""+secretToken+"\"\n", "toch weer")
	scan, err = service.ScanBranch(ctx, e.root, worktree)
	if err != nil || len(scan.Findings) != 1 || scan.Findings[0].Commit != "" {
		t.Errorf("scan = %+v, %v", scan, err)
	}
}

// Een merge telt niet mee met wat de andere kant bracht, wel met wat bij het oplossen werd toegevoegd.
func TestSecretScanOfAMergeSeesOnlyTheResolution(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.git("checkout", "--quiet", "-b", "side")
	e.commit("side.txt", "zij\n")
	e.git("checkout", "--quiet", "main")
	e.commit("main.go", "package x\n\nvar token = \""+secretToken+"\"\n")
	from := e.revParse("HEAD")
	e.git("checkout", "--quiet", "side")

	// De merge van main brengt het geheim van main mee: dat was er al.
	e.git("merge", "--quiet", "--no-edit", "main")
	matches, _, err := rangeMatches(context.Background(), e.workspace.git, e.root, from, e.revParse("HEAD"), maxSecretCommits)
	if err != nil || len(matches) != 0 {
		t.Fatalf("na een schone merge = %+v, %v; hoort leeg", matches, err)
	}

	// Iets dat alleen in de mergecommit zelf zit en daarna verdwijnt, telt wel.
	e.write("evil.go", "package x\n\nvar key = \""+secretAWS+"\"\n")
	e.git("add", "evil.go")
	e.git("commit", "--quiet", "--amend", "--no-edit")
	merge := e.revParse("HEAD")
	e.git("rm", "--quiet", "evil.go")
	e.git("commit", "--quiet", "-m", "weg")

	matches, _, err = rangeMatches(context.Background(), e.workspace.git, e.root, from, e.revParse("HEAD"), maxSecretCommits)
	if err != nil || len(matches) != 1 || matches[0].Path != "evil.go" || matches[0].Commit != merge {
		t.Errorf("na een merge met eigen toevoeging = %+v, %v", matches, err)
	}
}

// Boven de grens kijkt de scan niet naar elke commit, en dat zegt hij: anders leest "niets gevonden" als zekerheid.
func TestSecretScanSaysWhenCommitsAreSkipped(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	from := e.revParse("HEAD")
	e.commit("conf.go", "package x\n\nvar token = \""+secretToken+"\"\n")
	e.commit("conf.go", "package x\n")
	to := e.revParse("HEAD")

	for limit, want := range map[int]bool{1: true, 2: false} {
		matches, partial, err := rangeMatches(context.Background(), e.workspace.git, e.root, from, to, limit)
		if err != nil || partial != want {
			t.Fatalf("limit %d: partial = %v, %v; want %v", limit, partial, err, want)
		}
		// Met een grens van een zit alleen de nieuwste erin, die het geheim weghaalde.
		if want == (len(matches) != 0) {
			t.Errorf("limit %d: matches = %+v", limit, matches)
		}
	}
}
