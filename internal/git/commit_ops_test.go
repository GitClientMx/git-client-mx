package git

import (
	"context"
	"errors"
	"testing"
)

// Reset, ResetSoft en ResetMerge zetten een "--" achter de hash in plaats van --end-of-options
// ervoor (dat kent reset pas sinds git 2.44). Een bestand met de hash als naam maakt de hash dan
// niet dubbelzinnig, en een optie komt niet langs ValidHash.
func TestResetTakesTheHashAsARevisionEvenIfAFileHasThatName(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	first := commit(t, dir, "a.txt", "een\n")
	commit(t, dir, first, "bestand met de hash als naam\n")
	runner := NewRunner()
	ctx := context.Background()

	for name, reset := range map[string]func() error{
		"Reset":      func() error { return runner.Reset(ctx, dir, ResetMixed, first) },
		"ResetSoft":  func() error { return runner.ResetSoft(ctx, dir, first) },
		"ResetMerge": func() error { return runner.ResetMerge(ctx, dir, first) },
	} {
		second := commit(t, dir, "b.txt", name+"\n")
		if err := reset(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := trim(git(t, dir, "rev-parse", "HEAD")); got != first {
			t.Errorf("%s: HEAD = %s, want %s (was %s)", name, got, first, second)
		}
		git(t, dir, "reset", "--quiet", "--hard", second, "--")
	}

	for _, bad := range []string{"--hard", "-q", "HEAD~1", ""} {
		if err := runner.Reset(ctx, dir, ResetHard, bad); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("Reset(%q) = %v, want ErrInvalidRevision", bad, err)
		}
	}
}
