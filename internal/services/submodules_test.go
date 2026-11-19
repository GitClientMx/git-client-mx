package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// fileProtocolEnv staat lokale paden toe voor submodules (git weigert ze sinds 2.38.1). Alleen in
// de Runner van de test, via de omgeving; nooit in een config.
var fileProtocolEnv = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.file.allow", "GIT_CONFIG_VALUE_0=always"}

// submoduleEnv is een bare repository lib.git (de bron van de submodule), een repository super met
// lib.git als submodule op sub/lib, en een clone van super zonder submodules, geopend als env.
type submoduleEnv struct {
	*env
	base       string
	lib        string
	super      string
	first      string
	notifier   *fakeNotifier
	submodules *SubmoduleService
}

func newSubmoduleEnv(t *testing.T) *submoduleEnv {
	t.Helper()

	e := newEnv(t)
	base := t.TempDir()
	libWork := filepath.Join(base, "libwork")
	lib := filepath.Join(base, "lib.git")
	super := filepath.Join(base, "super")

	runIn(t, base, "init", "--quiet", "--initial-branch=main", libWork)
	commitIn(t, libWork, "a.txt", "a\n")
	runIn(t, base, "clone", "--quiet", "--bare", "--", libWork, lib)
	runIn(t, base, "init", "--quiet", "--initial-branch=main", super)
	commitIn(t, super, "readme.txt", "super\n")
	runIn(t, super, "-c", "protocol.file.allow=always", "submodule", "add", "--quiet", "--", lib, "sub/lib")
	runIn(t, super, "commit", "--quiet", "-m", "submodule")
	runIn(t, base, "clone", "--quiet", "--", super, e.dir)

	repo, err := e.repos.Open(context.Background(), e.dir)
	if err != nil {
		t.Fatal(err)
	}
	e.root = repo.Root
	e.workspace.git.SetExtraEnv(fileProtocolEnv)

	head, err := git.NewRunner().Read(context.Background(), libWork, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	notifier := &fakeNotifier{}

	return &submoduleEnv{
		env: e, base: base, lib: lib, super: super, first: strings.TrimSpace(string(head)),
		notifier: notifier, submodules: NewSubmoduleService(e.workspace, notifier),
	}
}

func commitIn(t *testing.T, dir, file, content string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(dir, file), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	runIn(t, dir, "add", "--", file)
	runIn(t, dir, "commit", "--quiet", "-m", "commit "+file)
}

func (s *submoduleEnv) list() []Submodule {
	s.t.Helper()

	list, err := s.submodules.List(context.Background(), s.root)
	if err != nil {
		s.t.Fatal(err)
	}

	return list
}

func (s *submoduleEnv) only() Submodule {
	s.t.Helper()

	list := s.list()
	if len(list) != 1 {
		s.t.Fatalf("List = %+v, want er één", list)
	}

	return list[0]
}

func TestSubmoduleServiceInitializeAndUpdate(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()

	got := s.only()
	if got.Path != "sub/lib" || got.Root != filepath.Join(s.root, "sub", "lib") || got.State != SubmoduleUninitialized || got.Recorded != s.first || got.UnsafeURL != "" {
		t.Fatalf("na een clone zonder submodules: %+v", got)
	}

	if err := s.submodules.Update(ctx, s.root, []string{"sub/lib"}); err != nil {
		t.Fatal(err)
	}
	if got := s.only(); got.State != SubmoduleClean || got.Current != s.first {
		t.Errorf("na Initialize: %+v", got)
	}
	progress := s.notifier.progressEvents()
	if len(progress) == 0 || progress[0].Operation != SyncSubmodules || progress[0].Root != s.root {
		t.Errorf("voortgang = %+v, want operatie submodules", progress)
	}

	// Een eigen commit in de submodule: op een andere commit. Update zet hem terug.
	commitIn(t, filepath.Join(s.root, "sub", "lib"), "b.txt", "b\n")
	if got := s.only(); got.State != SubmoduleDifferent || got.Current == s.first {
		t.Fatalf("na een commit in de submodule: %+v", got)
	}
	if err := s.submodules.Update(ctx, s.root, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.only(); got.State != SubmoduleClean || got.Current != s.first {
		t.Errorf("na Update: %+v", got)
	}

	// Alleen bekende submodules.
	var serviceErr *Error
	if err := s.submodules.Update(ctx, s.root, []string{"readme.txt"}); !errors.As(err, &serviceErr) || serviceErr.Code != CodeNotFound {
		t.Errorf("Update van een gewoon bestand = %v, want not_found", err)
	}
	if err := s.submodules.Update(ctx, s.root, []string{"../buiten"}); !errors.As(err, &serviceErr) || serviceErr.Code != CodeInvalidArgument {
		t.Errorf("Update van een pad buiten de werkmap = %v, want invalid_argument", err)
	}
}

// Een gevaarlijk adres in .git/config (of .gitmodules): de app start git niet eens.
func TestSubmoduleServiceRefusesUnsafeURL(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	marker := filepath.Join(t.TempDir(), "uitgevoerd")
	s.git("config", "submodule.sub/lib.url", "ext::sh -c touch% "+filepath.ToSlash(marker))

	if got := s.only(); !strings.Contains(got.UnsafeURL, "ext::") {
		t.Errorf("UnsafeURL = %q, want een uitleg met ext::", got.UnsafeURL)
	}

	for _, paths := range [][]string{{"sub/lib"}, nil} {
		err := s.submodules.Update(context.Background(), s.root, paths)
		var serviceErr *Error
		if !errors.As(err, &serviceErr) || serviceErr.Code != CodeUnsafeURL || !strings.Contains(serviceErr.Detail, "sub/lib") {
			t.Errorf("Update(%v) = %v, want unsafe_url", paths, err)
		}
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("het commando uit ext:: is uitgevoerd")
	}
	if len(s.notifier.progressEvents()) != 0 {
		t.Error("git hoort niet te starten")
	}
}

// In Changes staat een gewijzigde submodule als submodule, met de commits ervoor en erna.
func TestChangesShowASubmodule(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()
	if err := s.submodules.Update(ctx, s.root, nil); err != nil {
		t.Fatal(err)
	}
	inSub := filepath.Join(s.root, "sub", "lib")
	commitIn(t, inSub, "b.txt", "b\n")
	if err := os.WriteFile(filepath.Join(inSub, "a.txt"), []byte("anders\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	status, err := s.changes.Status(ctx, s.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Files) != 1 {
		t.Fatalf("Files = %+v", status.Files)
	}
	file := status.Files[0]
	if !file.Submodule || !file.SubmoduleCommit || !file.SubmoduleModified || file.SubmoduleUntracked || file.Unstaged != ChangeModified {
		t.Errorf("de submodule in de status = %+v", file)
	}

	diff, err := s.changes.Diff(ctx, s.root, "sub/lib", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if diff.Submodule == nil || diff.Submodule.Old != s.first || diff.Submodule.New == s.first || !diff.Submodule.Dirty || len(diff.Hunks) != 0 {
		t.Errorf("Diff van de submodule = %+v (submodule %+v)", diff, diff.Submodule)
	}
}

func TestCloneWithSubmodules(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	runner := git.NewRunner()
	runner.SetExtraEnv(fileProtocolEnv)
	clones := NewCloneService(runner, nil)
	parent := t.TempDir()

	dest, err := clones.Clone(context.Background(), s.super, parent, "kloon", true)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "sub", "lib", "a.txt")); err != nil || string(data) != "a\n" {
		t.Errorf("a.txt in de submodule van de kloon = %q, %v", data, err)
	}

	// Zonder de keuze blijft de submodule leeg.
	dest, err = clones.Clone(context.Background(), s.super, parent, "zonder", false)
	if err != nil {
		t.Fatal(err)
	}
	assertEntries(t, filepath.Join(dest, "sub", "lib"), []string{})
}

func TestLFSStatusAndDiff(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	lfs := NewLFSService(e.workspace)
	pointer := func(oid string, size string) string {
		return "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat(oid, 64) + "\nsize " + size + "\n"
	}

	status, err := lfs.Status(ctx, e.root)
	if err != nil || status.Used {
		t.Fatalf("Status zonder LFS = %+v, %v", status, err)
	}
	if status.Installed != (status.Version != "") {
		t.Errorf("Installed en Version spreken elkaar tegen: %+v", status)
	}

	e.commit(".gitattributes", "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	e.commit("data.bin", pointer("a", "1024"))
	e.write("data.bin", pointer("b", "2048"))

	if status, err := lfs.Status(ctx, e.root); err != nil || !status.Used {
		t.Errorf("Status met filter=lfs = %+v, %v", status, err)
	}
	diff, err := e.changes.Diff(ctx, e.root, "data.bin", "", AreaUnstaged, false)
	if err != nil {
		t.Fatal(err)
	}
	if diff.LFS == nil || diff.LFS.Old == nil || diff.LFS.New == nil || diff.LFS.Old.Size != 1024 || diff.LFS.New.Size != 2048 || diff.LFS.New.Oid != strings.Repeat("b", 64) {
		t.Errorf("LFS in de diff = %+v", diff.LFS)
	}

	health, err := NewHealthService(e.workspace).Check(ctx, e.root)
	if err != nil || !health.LFS.Used {
		t.Errorf("LFS in het gezondheidsrapport = %+v, %v", health.LFS, err)
	}
}

// Een adres dat iemand in .gitmodules wijzigde, komt pas in de config met sync; tot dan meldt de
// lijst het verschil, en haalt Update nog van het oude adres op.
func TestSubmoduleServiceSyncAfterChangedURL(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()
	if err := s.submodules.Update(ctx, s.root, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.only(); got.GitmodulesURL != "" {
		t.Fatalf("zonder wijziging: GitmodulesURL = %q", got.GitmodulesURL)
	}

	moved := filepath.Join(s.base, "moved.git")
	runIn(t, s.base, "clone", "--quiet", "--bare", "--", s.lib, moved)
	s.git("config", "--file", ".gitmodules", "submodule.sub/lib.url", moved)

	got := s.only()
	if got.URL != s.lib || got.GitmodulesURL != moved {
		t.Fatalf("na het wijzigen van .gitmodules: URL = %q, GitmodulesURL = %q", got.URL, got.GitmodulesURL)
	}

	if err := s.submodules.Sync(ctx, s.root, []string{"sub/lib"}); err != nil {
		t.Fatal(err)
	}
	if got := s.only(); got.URL != moved || got.GitmodulesURL != "" {
		t.Errorf("na Sync: URL = %q, GitmodulesURL = %q", got.URL, got.GitmodulesURL)
	}
	remote, err := s.workspace.git.Read(ctx, filepath.Join(s.root, "sub", "lib"), "config", "remote.origin.url")
	if err != nil || strings.TrimSpace(string(remote)) != moved {
		t.Errorf("de remote van de submodule = %q, %v; wil %q", remote, err, moved)
	}

	if err := s.submodules.Sync(ctx, s.root, []string{"nergens"}); errorCode(err) != CodeNotFound {
		t.Errorf("Sync van een pad dat geen submodule is = %v; wil %s", err, CodeNotFound)
	}
}

// Sync zet het adres uit .gitmodules over; een gevaarlijk adres daar komt dus niet in de config.
func TestSubmoduleServiceSyncRefusesUnsafeURL(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()
	if err := s.submodules.Update(ctx, s.root, nil); err != nil {
		t.Fatal(err)
	}
	s.git("config", "--file", ".gitmodules", "submodule.sub/lib.url", "ext::sh -c true")

	if err := s.submodules.Sync(ctx, s.root, nil); errorCode(err) != CodeUnsafeURL {
		t.Fatalf("Sync met ext:: = %v; wil %s", err, CodeUnsafeURL)
	}
	if got := s.only(); got.URL != s.lib {
		t.Errorf("URL = %q; de config hoort ongewijzigd te zijn", got.URL)
	}
}

// Een relatief adres in .gitmodules zet git bij het initialiseren om; dat is geen wijziging.
func TestSubmoduleRelativeURLIsNotAChange(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	if err := s.submodules.Update(context.Background(), s.root, nil); err != nil {
		t.Fatal(err)
	}
	s.git("config", "--file", ".gitmodules", "submodule.sub/lib.url", "../lib.git")

	if got := s.only(); got.GitmodulesURL != "" {
		t.Errorf("GitmodulesURL = %q bij een relatief adres", got.GitmodulesURL)
	}
}

func TestSubmoduleServiceRange(t *testing.T) {
	t.Parallel()

	s := newSubmoduleEnv(t)
	ctx := context.Background()
	sub := filepath.Join(s.root, "sub", "lib")

	// Niet uitgecheckt: de commits zijn er niet, dus Missing.
	got, err := s.submodules.Range(ctx, s.root, "sub/lib", s.first, s.first)
	if err != nil || !got.Missing || len(got.Added) != 0 {
		t.Fatalf("Range zonder uitgecheckte submodule = %+v, %v; wil Missing", got, err)
	}

	if err := s.submodules.Update(ctx, s.root, nil); err != nil {
		t.Fatal(err)
	}
	commitIn(t, sub, "b.txt", "b\n")
	commitIn(t, sub, "c.txt", "c\n")
	second, err := git.NewRunner().Read(ctx, sub, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	tip := strings.TrimSpace(string(second))

	// Vooruit: twee commits erbij, nieuwste eerst, niets eraf.
	got, err = s.submodules.Range(ctx, s.root, "sub/lib", s.first, tip)
	if err != nil || got.Missing || len(got.Added) != 2 || len(got.Removed) != 0 || got.Added[0].Hash != tip || got.Added[0].Subject != "commit c.txt" {
		t.Fatalf("Range vooruit = %+v, %v", got, err)
	}

	// Terug: dezelfde commits staan nu in Removed.
	got, err = s.submodules.Range(ctx, s.root, "sub/lib", tip, s.first)
	if err != nil || len(got.Added) != 0 || len(got.Removed) != 2 {
		t.Fatalf("Range terug = %+v, %v", got, err)
	}

	// Een commit die de submodule niet kent.
	got, err = s.submodules.Range(ctx, s.root, "sub/lib", s.first, strings.Repeat("a", 40))
	if err != nil || !got.Missing {
		t.Errorf("Range met een onbekende commit = %+v, %v; wil Missing", got, err)
	}

	var serviceErr *Error
	if _, err := s.submodules.Range(ctx, s.root, "readme.txt", s.first, tip); !errors.As(err, &serviceErr) || serviceErr.Code != CodeNotFound {
		t.Errorf("Range van een gewoon bestand = %v, wil not_found", err)
	}
	if _, err := s.submodules.Range(ctx, s.root, "sub/lib", "--help", tip); !errors.As(err, &serviceErr) || serviceErr.Code != CodeInvalidArgument {
		t.Errorf("Range met een ongeldige hash = %v, wil invalid_argument", err)
	}
}
