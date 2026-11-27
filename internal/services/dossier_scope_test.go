package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"git-client-mx/internal/git"
)

func requestsOf(texts ...string) []DossierRequest {
	requests := make([]DossierRequest, 0, len(texts))
	for _, text := range texts {
		requests = append(requests, DossierRequest{Request: text, Approaches: []string{}, Commits: []string{}})
	}

	return requests
}

func filesOf(change git.ChangeKind, paths ...string) []git.CommitFile {
	files := make([]git.CommitFile, 0, len(paths))
	for _, p := range paths {
		files = append(files, git.CommitFile{Path: p, Change: change})
	}

	return files
}

func TestNamedPaths(t *testing.T) {
	t.Parallel()

	got := namedPaths(requestsOf(
		"Fix the bug in `src/parser/lex.go`, e.g. the escape handling (see https://example.com/a/b.html).",
		`Also update .\docs\guide.md and Taskfile.yml. Do not touch ./internal/git/ or lex.go:42.`,
		"Ruim de module op",
	))
	want := []string{"src/parser/lex.go", "docs/guide.md", "Taskfile.yml", "internal/git", "lex.go"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("namedPaths = %v, want %v", got, want)
	}
}

func TestScopeOfFlagsOtherDirsLockfilesAndReformatting(t *testing.T) {
	t.Parallel()

	modified := filesOf(git.ChangeModified, "src/parser/lex.go", "src/parser/parse.go", "src/util/x.go", "package-lock.json", "README.md", "cmd/main.go")
	// Alleen README.md en cmd/main.go hebben meer dan witruimte als verschil; src/util/x.go niet.
	content := map[string]bool{"src/parser/lex.go": true, "src/parser/parse.go": true, "package-lock.json": true, "README.md": true, "cmd/main.go": true}

	scope := scopeOf(requestsOf("Fix the bug in src/parser/lex.go"), modified, content)
	want := []ScopeFile{
		{Path: "src/util/x.go", Reason: ScopeReformat},
		{Path: "package-lock.json", Reason: ScopeLockfile},
		{Path: "README.md", Reason: ScopeOtherDir},
		{Path: "cmd/main.go", Reason: ScopeOtherDir},
	}
	if !reflect.DeepEqual(scope.Outside, want) || !reflect.DeepEqual(scope.Named, []string{"src/parser/lex.go"}) {
		t.Errorf("scope = %+v", scope)
	}

	// Een lockfile die de opdracht zelf noemt, is gevraagd.
	scope = scopeOf(requestsOf("Bump the dependency in package.json and package-lock.json"), filesOf(git.ChangeModified, "package.json", "package-lock.json"), nil)
	if len(scope.Outside) != 0 {
		t.Errorf("named lockfile: Outside = %+v", scope.Outside)
	}
}

func TestScopeOfNeedsSomethingToCompareWith(t *testing.T) {
	t.Parallel()

	// Een opdracht zonder bestandsnamen: geen mappen om af te wijken van, dus geen label per map.
	files := filesOf(git.ChangeModified, "a/one.go", "b/two.go", "yarn.lock")
	scope := scopeOf(requestsOf("Clean up the module"), files, nil)
	want := []ScopeFile{{Path: "yarn.lock", Reason: ScopeLockfile}}
	if !reflect.DeepEqual(scope.Outside, want) || len(scope.Named) != 0 {
		t.Errorf("scope = %+v", scope)
	}

	// Zonder opdracht: dezelfde vaste patronen, geen verzonnen oordeel.
	scope = scopeOf(nil, files, nil)
	if !reflect.DeepEqual(scope.Outside, want) {
		t.Errorf("no request: scope = %+v", scope)
	}

	// Een genoemde map telt voor alles eronder; het hoofdniveau is alleen het hoofdniveau.
	scope = scopeOf(requestsOf("Work in internal/services only"), filesOf(git.ChangeAdded, "internal/services/a/b.go", "internal/git/c.go", "main.go"), nil)
	want = []ScopeFile{{Path: "internal/git/c.go", Reason: ScopeOtherDir}, {Path: "main.go", Reason: ScopeOtherDir}}
	if !reflect.DeepEqual(scope.Outside, want) {
		t.Errorf("named dir: Outside = %+v", scope.Outside)
	}
}

// commitPathIn schrijft een bestand in een werkmap, met de mappen erbij, en commit het.
func (w *worktreeEnv) commitPathIn(dir, file, content string) {
	w.t.Helper()

	full := filepath.Join(dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		w.t.Fatal(err)
	}
	runIn(w.t, dir, "add", "--", file)
	runIn(w.t, dir, "commit", "--quiet", "-m", "commit "+file)
}

func TestDossierScopeOfARealBranch(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, countingRunner(new(atomic.Int32)), nil)
	ctx := context.Background()
	one := q.create("one")
	reporter := NewAgentReporter(q.workspace, q.statuses)

	q.commitPathIn(one, "src/lexer.go", "package src\n")
	if _, err := reporter.RecordIntent(ctx, one, "", "Fix the escape bug in src/lexer.go", ""); err != nil {
		t.Fatal(err)
	}
	q.commitPathIn(one, "a.txt", "  a\n") // Alleen inspringing.
	q.commitPathIn(one, "package-lock.json", "{}\n")
	q.commitPathIn(one, "docs/notes.md", "notes\n")
	q.commitPathIn(one, "src/helper.go", "package src\n")

	dossier, err := dossiers.Dossier(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}

	want := []ScopeFile{
		{Path: "a.txt", Reason: ScopeReformat},
		{Path: "docs/notes.md", Reason: ScopeOtherDir},
		{Path: "package-lock.json", Reason: ScopeLockfile},
	}
	if !reflect.DeepEqual(dossier.Scope.Outside, want) || !reflect.DeepEqual(dossier.Scope.Named, []string{"src/lexer.go"}) {
		t.Errorf("Scope = %+v", dossier.Scope)
	}
}

// fakeScopeChecker geeft een vast oordeel, en onthoudt welke dossiers hij kreeg.
type fakeScopeChecker struct {
	check    ScopeCheck
	err      error
	dossiers []MergeDossier
}

func (f *fakeScopeChecker) CheckScope(_ context.Context, _ string, dossier MergeDossier) (ScopeCheck, error) {
	f.dossiers = append(f.dossiers, dossier)

	return f.check, f.err
}

func TestCheckScope(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, countingRunner(new(atomic.Int32)), nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")

	// Zonder opdracht en zonder Claude: er gaat niets naar Claude en er wordt niets verzonnen.
	checker := &fakeScopeChecker{check: ScopeCheck{Summary: "ok", Belongs: []ScopeItem{{File: "b.txt", Why: "asked"}}, Outside: []ScopeItem{}}}
	dossiers.SetScopeChecker(checker)
	if _, err := dossiers.CheckScope(ctx, q.root, one); err == nil {
		t.Fatal("CheckScope zonder opdracht gaf geen fout")
	}
	if len(checker.dossiers) != 0 {
		t.Errorf("Claude kreeg %d dossiers zonder opdracht", len(checker.dossiers))
	}

	reporter := NewAgentReporter(q.workspace, q.statuses)
	if _, err := reporter.RecordIntent(ctx, one, "", "Add b.txt", ""); err != nil {
		t.Fatal(err)
	}
	check, err := dossiers.CheckScope(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(check, checker.check) || len(checker.dossiers) != 1 || checker.dossiers[0].Requests[0].Request != "Add b.txt" {
		t.Errorf("check = %+v, dossiers = %+v", check, checker.dossiers)
	}

	// Een fout van Claude, zoals geen sleutel, komt door.
	checker.err = errors.New("kapot")
	if _, err := dossiers.CheckScope(ctx, q.root, one); err == nil {
		t.Error("CheckScope met een fout van Claude gaf geen fout")
	}

	// Zonder Claude in deze build.
	dossiers.SetScopeChecker(nil)
	if _, err := dossiers.CheckScope(ctx, q.root, one); err == nil {
		t.Error("CheckScope zonder checker gaf geen fout")
	}
}

func TestCheckScopeIsSavedAndKnowsWhetherItIsStillCurrent(t *testing.T) {
	t.Parallel()

	q, dossiers := newDossierEnv(t, countingRunner(new(atomic.Int32)), nil)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")
	checker := &fakeScopeChecker{check: ScopeCheck{Summary: "ok", Belongs: []ScopeItem{{File: "b.txt", Why: "asked"}}, Outside: []ScopeItem{}}}
	dossiers.SetScopeChecker(checker)
	reporter := NewAgentReporter(q.workspace, q.statuses)
	if _, err := reporter.RecordIntent(ctx, one, "", "Add b.txt", ""); err != nil {
		t.Fatal(err)
	}

	// Nog niets bewaard.
	if saved, err := dossiers.SavedScopeCheck(ctx, q.root, one); err != nil || saved != nil {
		t.Fatalf("zonder oordeel: %+v, %v", saved, err)
	}

	if _, err := dossiers.CheckScope(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	saved, err := dossiers.SavedScopeCheck(ctx, q.root, one)
	if err != nil || saved == nil || !saved.Current || saved.Check.Summary != "ok" || saved.At.IsZero() || saved.Head == "" {
		t.Fatalf("bewaard oordeel = %+v, %v", saved, err)
	}
	if len(checker.dossiers) != 1 {
		t.Errorf("het oordeel lezen hoort Claude niets te vragen: %d aanroepen", len(checker.dossiers))
	}

	// Een nieuwe commit: het oordeel blijft, maar hoort niet meer bij de huidige stand.
	q.commitIn(one, "c.txt", "c\n")
	stale, err := dossiers.SavedScopeCheck(ctx, q.root, one)
	if err != nil || stale == nil || stale.Current || stale.Head != saved.Head {
		t.Errorf("na een commit: %+v, %v", stale, err)
	}
}
