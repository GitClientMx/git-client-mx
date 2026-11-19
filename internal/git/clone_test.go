package git

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCloneAndInit(t *testing.T) {
	t.Parallel()

	work := newRepo(t)
	commit(t, work, "a.txt", "a\n")
	r := NewRunner()
	ctx := context.Background()

	dest := filepath.Join(t.TempDir(), "kloon")
	var progress []Progress
	if err := r.Clone(ctx, work, dest, false, func(p Progress) { progress = append(progress, p) }); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "a.txt")); err != nil || string(got) != "a\n" {
		t.Errorf("a.txt in de kloon = %q, %v", got, err)
	}
	if len(progress) == 0 {
		t.Error("geen enkele voortgangsregel")
	}

	empty := t.TempDir()
	if err := r.Init(ctx, empty, "trunk"); err != nil {
		t.Fatal(err)
	}
	head, err := r.Head(ctx, empty)
	if err != nil || head.Branch != "trunk" || !head.Unborn {
		t.Errorf("Head na Init = %+v, %v", head, err)
	}
}

// Een adres dat op een optie lijkt, blijft een adres: git voert niets uit.
func TestCloneReadsTheURLNeverAsOption(t *testing.T) {
	t.Parallel()

	requireGit(t)
	parent := t.TempDir()
	marker := filepath.Join(parent, "uitgevoerd")

	err := NewRunner().Clone(context.Background(), "--upload-pack=touch "+filepath.ToSlash(marker), filepath.Join(parent, "kloon"), false, nil)
	if err == nil {
		t.Fatal("Clone met een adres als optie: verwachtte een fout")
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("git las het adres als --upload-pack")
	}
}

func TestHostUnknownAndRemoteNotFound(t *testing.T) {
	t.Parallel()

	hosts := []string{
		"fatal: unable to access 'https://nohost.invalid/x/y.git/': Could not resolve host: nohost.invalid",
		"ssh: Could not resolve hostname nohost.invalid: Name or service not known\nfatal: Could not read from remote repository.",
		"fatal: unable to look up nohost.invalid (port 9418) (No such host is known. )",
	}
	for _, stderr := range hosts {
		if !HostUnknown(stderr) || RemoteNotFound(stderr) {
			t.Errorf("HostUnknown(%q) hoort waar te zijn, RemoteNotFound onwaar", stderr)
		}
	}

	missing := []string{
		"remote: Repository not found.\nfatal: repository 'https://example.invalid/x/y.git/' not found",
		"ERROR: Repository not found.\nfatal: Could not read from remote repository.",
		"fatal: 'C:/nope.git' does not appear to be a git repository",
		"fatal: repository '/srv/nope' does not exist",
	}
	for _, stderr := range missing {
		if !RemoteNotFound(stderr) || HostUnknown(stderr) {
			t.Errorf("RemoteNotFound(%q) hoort waar te zijn, HostUnknown onwaar", stderr)
		}
	}

	// Andere meldingen met "not found" of "does not exist" gaan niet over een remote.
	for _, stderr := range []string{"fatal: path 'a.txt' does not exist in 'HEAD'", "error: pathspec 'x' did not match", "fatal: kapot"} {
		if RemoteNotFound(stderr) || HostUnknown(stderr) {
			t.Errorf("%q gaat niet over de remote", stderr)
		}
	}
}
