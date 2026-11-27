package git

import (
	"reflect"
	"testing"
)

func TestValidBranchRefRejectsGlobCharacters(t *testing.T) {
	t.Parallel()

	for _, ref := range []string{
		"refs/heads/*", "refs/heads/feat*", "refs/heads/a?b", "refs/heads/[ab]", "refs/heads/a[0-9]",
		"refs/heads/a\\b", "refs/remotes/origin/*", "refs/heads/{a,b}", "refs/heads/a b", "refs/heads/a:b", "refs/heads/a\x00b",
		"refs/heads/x/../y", "refs/heads/-x", "refs/heads/!a", "refs/heads/^a", "refs/heads/@{u}",
	} {
		if ValidBranchRef(ref) {
			t.Errorf("ValidBranchRef(%q) = true", ref)
		}
	}
}

func TestExcludeArgsOnlyPassesValidRefs(t *testing.T) {
	t.Parallel()

	hidden := []string{"refs/heads/a", "refs/heads/*", "refs/remotes/origin/b", "refs/heads/x?", "refs/heads/[a]", "refs/heads/"}

	if got, want := excludeArgs(hidden, "refs/heads/"), []string{"--exclude=a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("excludeArgs heads = %v, want %v", got, want)
	}
	if got, want := excludeArgs(hidden, "refs/remotes/"), []string{"--exclude=origin/b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("excludeArgs remotes = %v, want %v", got, want)
	}
}
