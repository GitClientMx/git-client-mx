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
		if _, ok := Unreachable(stderr); ok {
			t.Errorf("Unreachable(%q) hoort onwaar te zijn", stderr)
		}
	}
}

func TestUnreachable(t *testing.T) {
	t.Parallel()

	cases := []struct{ stderr, host string }{
		{
			"ssh: connect to host forgejo.thuisserver.local port 2222: Connection timed out\nfatal: Could not read from remote repository.\n\n" +
				"Please make sure you have the correct access rights\nand the repository exists.\nerror: could not fetch origin",
			"forgejo.thuisserver.local",
		},
		{"ssh: connect to host 192.168.1.33 port 22: Connection refused\r\nfatal: Could not read from remote repository.", "192.168.1.33"},
		{"ssh: connect to host git.example.org port 22: No route to host", "git.example.org"},
		{"fatal: unable to access 'https://127.0.0.1:1/x.git/': Failed to connect to 127.0.0.1 port 1 after 2045 ms: Couldn't connect to server", "127.0.0.1"},
		{"fatal: unable to access 'https://git.example.org/x.git/': Failed to connect to git.example.org port 443: Connection refused", "git.example.org"},
		{"fatal: unable to access 'https://git.example.org/x.git/': Connection timed out after 300013 milliseconds", ""},
		{"fatal: unable to connect to git.example.org:\ngit.example.org[0: 10.0.0.5]: errno=Connection refused", "git.example.org"},
	}
	for _, c := range cases {
		host, ok := Unreachable(c.stderr)
		if !ok || host != c.host {
			t.Errorf("Unreachable(%q) = %q, %v; want %q, true", c.stderr, host, ok, c.host)
		}
		if HostUnknown(c.stderr) || RemoteNotFound(c.stderr) {
			t.Errorf("%q is een server die niet antwoordt, geen onbekende host of ontbrekende repository", c.stderr)
		}
	}

	// Wel verbinding, maar geen toegang: dat is iets anders.
	for _, stderr := range []string{
		"git@forgejo.thuisserver.local: Permission denied (publickey).\nfatal: Could not read from remote repository.",
		"ssh: Could not resolve hostname nohost.invalid: Name or service not known",
	} {
		if _, ok := Unreachable(stderr); ok {
			t.Errorf("Unreachable(%q) hoort onwaar te zijn", stderr)
		}
	}
}
