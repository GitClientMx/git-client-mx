package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"git-client-mx/internal/git"
)

func TestCloneWithSubmodulesRefusesAGitThatIsNotSafe(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	c.clones.versionOK = func(git.Version) bool { return false }

	_, err := c.clones.Clone(context.Background(), fileURL(c.bare), c.parent, "kloon", true)

	var appErr *Error
	if !errors.As(err, &appErr) || appErr.Code != CodeUnsupported {
		t.Fatalf("Clone met submodules = %v, want unsupported", err)
	}
	if _, statErr := os.Stat(filepath.Join(c.parent, "kloon")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("er staat een map na de weigering: %v", statErr)
	}

	// Zonder submodules is de versie niet van belang.
	if _, err := c.clones.Clone(context.Background(), fileURL(c.bare), c.parent, "gewoon", false); err != nil {
		t.Errorf("Clone zonder submodules = %v", err)
	}
}
