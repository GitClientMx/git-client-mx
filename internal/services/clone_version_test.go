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

func TestCloneWithSubmodulesRefusesAGitThatIsNotSafe(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	c.clones.versionOK = func(git.Version) bool { return false }

	_, err := c.clones.CloneWith(context.Background(), fileURL(c.bare), c.parent, "kloon", CloneOptions{Submodules: true})

	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != CodeUnsupported {
		t.Fatalf("Clone met submodules = %v, want unsupported", err)
	}
	// "Update git" alleen helpt niet bij een distro-git met de fix onder een oud nummer: de melding geeft ook de andere weg.
	for _, want := range []string{"Linux distribution", "git submodule update --init"} {
		if !strings.Contains(appErr.Detail, want) {
			t.Errorf("de melding %q noemt %q niet", appErr.Detail, want)
		}
	}
	if _, statErr := os.Stat(filepath.Join(c.parent, "kloon")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("er staat een map na de weigering: %v", statErr)
	}

	// Zonder submodules is de versie niet van belang.
	if _, err := c.clones.CloneWith(context.Background(), fileURL(c.bare), c.parent, "gewoon", CloneOptions{}); err != nil {
		t.Errorf("Clone zonder submodules = %v", err)
	}
}

func TestValidCloneURLRefusesAHostThatStartsWithADash(t *testing.T) {
	t.Parallel()

	for _, url := range []string{"ssh://-oProxyCommand=touch%20x/repo", "ssh://git@-oProxyCommand=x/repo", "-oProxyCommand=x:repo", "git@-oProxyCommand=x:repo"} {
		if err := validCloneURL(url); err == nil {
			t.Errorf("validCloneURL(%q) = nil, want an error", url)
		}
	}
	for _, url := range []string{"https://example.com/a/b.git", "git@example.com:a/b.git", "ssh://git@example.com/a/b.git", `C:\repos\x`, "/tmp/x.git"} {
		if err := validCloneURL(url); err != nil {
			t.Errorf("validCloneURL(%q) = %v, want nil", url, err)
		}
	}
}
