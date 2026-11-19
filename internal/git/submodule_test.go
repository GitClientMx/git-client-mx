package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fileProtocol staat lokale paden toe voor submodules, wat git sinds 2.38.1 standaard weigert. Alleen
// in de aanroepen van de tests: als -c bij git zelf, of via de omgeving bij de Runner onder test
// (die geeft het door aan de git-processen die een submodule klonen). Nooit in de config.
var fileProtocol = []string{"-c", "protocol.file.allow=always"}

// fileProtocolRunner is een Runner die lokale paden voor submodules toestaat; zie fileProtocol.
func fileProtocolRunner() *Runner {
	r := NewRunner()
	r.SetExtraEnv([]string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.file.allow", "GIT_CONFIG_VALUE_0=always"})

	return r
}

// submoduleFixture is een bare repository lib (de bron van de submodule), een werkkopie libWork om
// er commits in te maken, en een repository super met lib als submodule op sub/lib, gecommit.
type submoduleFixture struct {
	lib, libWork, super string
	// first is de commit die super vastlegt.
	first string
}

func newSubmoduleFixture(t *testing.T) submoduleFixture {
	t.Helper()

	var f submoduleFixture
	f.libWork = newRepo(t)
	f.first = commit(t, f.libWork, "a.txt", "a\n")
	f.lib = filepath.Join(t.TempDir(), "lib.git")
	git(t, f.libWork, "clone", "--quiet", "--bare", "--", f.libWork, f.lib)

	f.super = newRepo(t)
	commit(t, f.super, "readme.txt", "super\n")
	git(t, f.super, append(fileProtocol, "submodule", "add", "--quiet", "--", f.lib, "sub/lib")...)
	git(t, f.super, "commit", "--quiet", "-m", "submodule")

	return f
}

func submodules(t *testing.T, r *Runner, root string) []Submodule {
	t.Helper()

	list, err := r.Submodules(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}

	return list
}

func onlySubmodule(t *testing.T, r *Runner, root string) Submodule {
	t.Helper()

	list := submodules(t, r, root)
	if len(list) != 1 {
		t.Fatalf("Submodules = %+v, want er één", list)
	}

	return list[0]
}

func TestSubmoduleStates(t *testing.T) {
	t.Parallel()

	f := newSubmoduleFixture(t)
	r := NewRunner()
	ctx := context.Background()
	inSub := filepath.Join(f.super, "sub", "lib")

	got := onlySubmodule(t, r, f.super)
	if got.Name != "sub/lib" || got.Path != "sub/lib" || got.URL != f.lib || got.Recorded != f.first || got.Current != f.first || got.State != SubmoduleClean || got.Nested {
		t.Fatalf("na toevoegen: %+v", got)
	}

	// Eigen wijziging in een gevolgd bestand.
	write(t, inSub, "a.txt", "anders\n")
	if got := onlySubmodule(t, r, f.super); got.State != SubmoduleModified || !got.Modified || got.Untracked || got.Current != f.first {
		t.Errorf("met een gewijzigd bestand: %+v", got)
	}
	status, err := r.Status(ctx, f.super)
	if err != nil || len(status.Files) != 1 || !status.Files[0].Submodule || !status.Files[0].SubmoduleModified || status.Files[0].SubmoduleCommit {
		t.Errorf("Status met een gewijzigde submodule = %+v, %v", status.Files, err)
	}
	diff, err := r.DiffWorktree(ctx, f.super, "sub/lib")
	if err != nil || diff.Submodule == nil || diff.Submodule.Old != f.first || diff.Submodule.New != f.first || !diff.Submodule.Dirty || diff.LFS != nil {
		t.Errorf("diff van de gewijzigde submodule = %+v, %v", diff.Submodule, err)
	}
	git(t, inSub, "checkout", "--quiet", "--", "a.txt")

	// Alleen een nieuw bestand.
	write(t, inSub, "nieuw.txt", "n\n")
	if got := onlySubmodule(t, r, f.super); got.State != SubmoduleModified || got.Modified || !got.Untracked {
		t.Errorf("met een nieuw bestand: %+v", got)
	}
	if err := os.Remove(filepath.Join(inSub, "nieuw.txt")); err != nil {
		t.Fatal(err)
	}

	// Op een andere commit.
	second := commit(t, inSub, "b.txt", "b\n")
	got = onlySubmodule(t, r, f.super)
	if got.State != SubmoduleDifferent || got.Recorded != f.first || got.Current != second {
		t.Errorf("op een nieuwe commit: %+v", got)
	}
	status, err = r.Status(ctx, f.super)
	if err != nil || len(status.Files) != 1 || !status.Files[0].SubmoduleCommit {
		t.Errorf("Status met een submodule op een andere commit = %+v, %v", status.Files, err)
	}
	diff, err = r.DiffWorktree(ctx, f.super, "sub/lib")
	if err != nil || diff.Submodule == nil || diff.Submodule.Old != f.first || diff.Submodule.New != second || diff.Submodule.Dirty {
		t.Errorf("diff van de submodule = %+v, %v", diff.Submodule, err)
	}

	// Gestaged: de diff van de index tegenover HEAD.
	git(t, f.super, "add", "sub/lib")
	diff, err = r.DiffIndex(ctx, f.super, "sub/lib", "")
	if err != nil || diff.Submodule == nil || diff.Submodule.Old != f.first || diff.Submodule.New != second {
		t.Errorf("gestagede diff van de submodule = %+v, %v", diff.Submodule, err)
	}
	if got := onlySubmodule(t, r, f.super); got.State != SubmoduleClean || got.Recorded != second {
		t.Errorf("na stagen is de nieuwe commit de vastgelegde: %+v", got)
	}

	// Een geneste submodule: alleen de aanwijzing.
	write(t, inSub, ".gitmodules", "[submodule \"diep\"]\n\tpath = diep\n\turl = ../diep.git\n")
	if got := onlySubmodule(t, r, f.super); !got.Nested {
		t.Errorf("met een eigen .gitmodules: %+v", got)
	}
}

func TestSubmoduleInitializeAndUpdate(t *testing.T) {
	t.Parallel()

	f := newSubmoduleFixture(t)
	ctx := context.Background()
	clone := filepath.Join(t.TempDir(), "kloon")
	git(t, f.super, "clone", "--quiet", "--", f.super, clone)

	got := onlySubmodule(t, NewRunner(), clone)
	if got.State != SubmoduleUninitialized || got.Current != "" || got.Recorded != f.first || got.URL != f.lib {
		t.Fatalf("na een clone zonder submodules: %+v", got)
	}

	// Zonder protocol.file.allow weigert git een lokaal pad; de app zet dat nergens aan.
	err := NewRunner().UpdateSubmodules(ctx, clone, []string{"sub/lib"}, nil)
	var gitErr *Error
	if !errors.As(err, &gitErr) || !strings.Contains(gitErr.Stderr, "transport 'file' not allowed") {
		t.Fatalf("UpdateSubmodules zonder protocol.file.allow = %v", err)
	}

	r := fileProtocolRunner()
	var progress []Progress
	if err := r.UpdateSubmodules(ctx, clone, []string{"sub/lib"}, func(p Progress) { progress = append(progress, p) }); err != nil {
		t.Fatal(err)
	}
	if len(progress) == 0 {
		t.Error("geen enkele voortgangsregel")
	}
	if got := onlySubmodule(t, r, clone); got.State != SubmoduleClean || got.Current != f.first {
		t.Errorf("na initialiseren: %+v", got)
	}
	if data, err := os.ReadFile(filepath.Join(clone, "sub", "lib", "a.txt")); err != nil || string(data) != "a\n" {
		t.Errorf("a.txt in de submodule = %q, %v", data, err)
	}

	// De submodule loopt achter: super legt een nieuwe commit vast. Update zet hem erop.
	second := commit(t, f.libWork, "b.txt", "b\n")
	git(t, f.libWork, "push", "--quiet", f.lib, "main")
	git(t, filepath.Join(f.super, "sub", "lib"), "pull", "--quiet", "--ff-only", "origin", "main")
	git(t, f.super, "commit", "--quiet", "-am", "nieuwe lib")
	git(t, clone, "pull", "--quiet", "--ff-only")
	if got := onlySubmodule(t, r, clone); got.State != SubmoduleDifferent || got.Recorded != second || got.Current != f.first {
		t.Fatalf("na een pull van super: %+v", got)
	}
	// Zonder paden: allemaal.
	if err := r.UpdateSubmodules(ctx, clone, nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := onlySubmodule(t, r, clone); got.State != SubmoduleClean || got.Current != second {
		t.Errorf("na Update: %+v", got)
	}
}

func TestSubmoduleMissingAndConflict(t *testing.T) {
	t.Parallel()

	f := newSubmoduleFixture(t)
	r := NewRunner()

	// In .gitmodules, maar niet in de index; en een pad buiten de werkmap telt niet mee.
	modules, err := os.ReadFile(filepath.Join(f.super, ".gitmodules"))
	if err != nil {
		t.Fatal(err)
	}
	extra := "[submodule \"weg\"]\n\tpath = weg\n\turl = ../weg.git\n[submodule \"buiten\"]\n\tpath = ../buiten\n\turl = ../buiten.git\n"
	write(t, f.super, ".gitmodules", string(modules)+extra)
	list := submodules(t, r, f.super)
	if len(list) != 2 || list[0].Path != "sub/lib" || list[1].Path != "weg" || list[1].State != SubmoduleMissing || list[1].Recorded != "" {
		t.Fatalf("Submodules = %+v", list)
	}

	// Een conflict: de index heeft de submodule in stage 1, 2 en 3.
	second := commit(t, filepath.Join(f.super, "sub", "lib"), "b.txt", "b\n")
	git(t, f.super, "update-index", "--force-remove", "--", "sub/lib")
	info := "160000 " + f.first + " 1\tsub/lib\n160000 " + f.first + " 2\tsub/lib\n160000 " + second + " 3\tsub/lib\n"
	if _, err := r.RunInput(context.Background(), f.super, []byte(info), "update-index", "--index-info"); err != nil {
		t.Fatal(err)
	}
	if got := submodules(t, r, f.super)[0]; got.State != SubmoduleConflict {
		t.Errorf("met een conflict: %+v", got)
	}
}

func TestSubmodulesWithoutGitmodules(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	if list := submodules(t, NewRunner(), dir); len(list) != 0 {
		t.Errorf("Submodules zonder .gitmodules = %+v", list)
	}
}

func TestCloneWithSubmodules(t *testing.T) {
	t.Parallel()

	f := newSubmoduleFixture(t)
	dest := filepath.Join(t.TempDir(), "kloon")

	if err := fileProtocolRunner().Clone(context.Background(), f.super, dest, true, nil); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "sub", "lib", "a.txt")); err != nil || string(data) != "a\n" {
		t.Errorf("a.txt in de submodule van de kloon = %q, %v", data, err)
	}
	if got := onlySubmodule(t, NewRunner(), dest); got.State != SubmoduleClean {
		t.Errorf("submodule na clone --recurse-submodules: %+v", got)
	}
}

// Ook als de gebruiker protocol.allow=always heeft, haalt de app nooit iets op met ext::. De
// test zet de URL zoals `git submodule init` hem in .git/config zet; update gebruikt die.
func TestUpdateSubmodulesNeverUsesExt(t *testing.T) {
	t.Parallel()

	f := newSubmoduleFixture(t)
	clone := filepath.Join(t.TempDir(), "kloon")
	git(t, f.super, "clone", "--quiet", "--", f.super, clone)
	marker := filepath.Join(t.TempDir(), "uitgevoerd")
	git(t, clone, "config", "submodule.sub/lib.url", "ext::sh -c touch% "+filepath.ToSlash(marker))

	r := NewRunner()
	r.SetExtraEnv([]string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=protocol.allow", "GIT_CONFIG_VALUE_0=always"})
	if err := r.UpdateSubmodules(context.Background(), clone, []string{"sub/lib"}, nil); err == nil {
		t.Fatal("UpdateSubmodules met ext:: hoort te mislukken")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("git voerde het commando uit ext:: uit")
	}
	if got := onlySubmodule(t, r, clone); got.URL != "ext::sh -c touch% "+filepath.ToSlash(marker) || got.State != SubmoduleUninitialized {
		t.Errorf("de URL uit .git/config gaat voor: %+v", got)
	}
}

func TestCheckSubmoduleURL(t *testing.T) {
	t.Parallel()

	safe := []string{
		"https://example.com/lib.git",
		"HTTP://example.com/lib.git",
		"ssh://git@example.com/lib.git",
		"git://example.com/lib.git",
		"git+ssh://example.com/lib.git",
		"file:///srv/lib.git",
		"git@example.com:team/lib.git",
		"example.com:lib.git",
		"../lib.git",
		"./lib",
		"/srv/git/lib.git",
		`C:\repos\lib.git`,
		"C:/repos/lib.git",
		`\\server\share\lib.git`,
	}
	for _, url := range safe {
		if err := CheckSubmoduleURL(url); err != nil {
			t.Errorf("CheckSubmoduleURL(%q) = %v, want nil", url, err)
		}
	}

	unsafe := []string{
		"",
		"ext::sh -c touch% /tmp/pwned",
		"fd::17",
		"foo::bar",
		"evil://example.com/lib.git",
		"-oProxyCommand=touch /tmp/x",
		"ssh://-oProxyCommand=touch/x",
		"ssh://user@-host/x",
		"-host:lib.git",
		"git@-host:lib.git",
		"https://example.com/lib.git\nfoo",
	}
	for _, url := range unsafe {
		if err := CheckSubmoduleURL(url); !errors.Is(err, ErrUnsafeURL) {
			t.Errorf("CheckSubmoduleURL(%q) = %v, want ErrUnsafeURL", url, err)
		}
	}
}
