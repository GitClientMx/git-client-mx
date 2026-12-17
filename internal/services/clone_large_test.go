package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// largeSource maakt van de bare repository van c een bron met vier commits waarvan de eerste twee een bestand
// hebben dat later verandert, en laat hem filteren (een partial clone vraagt dat van de server).
func largeSource(t *testing.T, c *cloneEnv) {
	t.Helper()

	for i, text := range []string{"twee\n", "drie\n", "vier\n"} {
		c.commit("a.txt", text)
		_ = i
	}
	c.git("push", "--quiet", c.bare, "main")
	runIn(t, c.bare, "config", "uploadpack.allowFilter", "true")
	runIn(t, c.bare, "config", "uploadpack.allowAnySHA1InWant", "true")
}

func countCommits(t *testing.T, dir string) string {
	t.Helper()

	out, err := git.NewRunner().Read(context.Background(), dir, "rev-list", "--count", "HEAD")
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestCloneWithADepthGivesAShallowClone(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	largeSource(t, c)

	dest, err := c.clones.CloneWith(context.Background(), fileURL(c.bare), c.parent, "ondiep", CloneOptions{Depth: 2})
	if err != nil {
		t.Fatal(err)
	}

	if got := countCommits(t, dest); got != "2" {
		t.Errorf("%s commits, want 2", got)
	}
	if _, err := os.Stat(filepath.Join(dest, ".git", "shallow")); err != nil {
		t.Errorf("a shallow clone has .git/shallow: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "a.txt")); err != nil || string(got) != "vier\n" {
		t.Errorf("a.txt = %q, %v", got, err)
	}
}

func TestCloneWithBloblessIsAPartialCloneThatStillChecksOut(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	largeSource(t, c)

	dest, err := c.clones.CloneWith(context.Background(), fileURL(c.bare), c.parent, "gedeeltelijk", CloneOptions{Blobless: true})
	if err != nil {
		t.Fatal(err)
	}

	runner := git.NewRunner()
	filter, err := runner.Read(context.Background(), dest, "config", "--get", "remote.origin.partialclonefilter")
	if err != nil || strings.TrimSpace(string(filter)) != "blob:none" {
		t.Errorf("partialclonefilter = %q, %v, want blob:none", filter, err)
	}
	// De hele geschiedenis is er, en de uitgecheckte bestanden ook: die haalde git bij het uitchecken op.
	if got := countCommits(t, dest); got != "4" {
		t.Errorf("%s commits, want 4", got)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "a.txt")); err != nil || string(got) != "vier\n" {
		t.Errorf("a.txt = %q, %v", got, err)
	}
}

func TestCloneWithBothAndWithSubmodulesKeepsTheSwitches(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)
	largeSource(t, c)
	// Het gaat hier om de schakelaars; de versiecontrole heeft zijn eigen test (clone_version_test.go).
	c.clones.versionOK = func(git.Version) bool { return true }

	dest, err := c.clones.CloneWith(context.Background(), fileURL(c.bare), c.parent, "klein", CloneOptions{Blobless: true, Depth: 1, Submodules: true})
	if err != nil {
		t.Fatal(err)
	}
	if got := countCommits(t, dest); got != "1" {
		t.Errorf("%s commits, want 1", got)
	}
}

func TestCloneWithRefusesADepthOutOfRange(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)

	for _, depth := range []int{-1, git.MaxCloneDepth + 1} {
		_, err := c.clones.CloneWith(context.Background(), fileURL(c.bare), c.parent, "nee", CloneOptions{Depth: depth})
		assertCode(t, err, CodeInvalidArgument)
	}
	assertEntries(t, filepath.Join(c.parent, "nee"), nil)
}

func TestCloneKeepsWorkingWithTheOldSignature(t *testing.T) {
	t.Parallel()

	c := newCloneEnv(t)

	dest, err := c.clones.CloneWith(context.Background(), fileURL(c.bare), c.parent, "gewoon", CloneOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := countCommits(t, dest); got != "1" {
		t.Errorf("%s commits, want the whole history (1)", got)
	}
	if _, err := os.Stat(filepath.Join(dest, ".git", "shallow")); err == nil {
		t.Error("a plain clone is not shallow")
	}
}
