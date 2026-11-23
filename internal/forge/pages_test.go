package forge

import "testing"

func TestFileURL(t *testing.T) {
	t.Parallel()

	sha := "0123456789abcdef0123456789abcdef01234567"
	for name, tc := range map[string]struct {
		kind   Kind
		url    string
		item   string
		folder bool
		want   string
	}{
		"GitHub, bestand": {GitHub, "git@github.com:o/r.git", "internal/git/log.go", false, "https://github.com/o/r/blob/" + sha + "/internal/git/log.go"},
		"GitHub, map":     {GitHub, "git@github.com:o/r.git", "internal/git", true, "https://github.com/o/r/tree/" + sha + "/internal/git"},
		"GitLab":          {GitLab, "https://gitlab.com/g/s/r.git", "a b/c#d.txt", false, "https://gitlab.com/g/s/r/-/blob/" + sha + "/a%20b/c%23d.txt"},
		"Forgejo":         {Forgejo, "https://codeberg.org/o/r", "docs", true, "https://codeberg.org/o/r/src/commit/" + sha + "/docs"},
		"onbekende forge": {Bitbucket, "https://bitbucket.org/o/r", "x", false, ""},
	} {
		remote, ok := ParseRemote(tc.url)
		if !ok {
			t.Fatalf("%s: ParseRemote(%q) mislukt", name, tc.url)
		}
		if got := FileURL(tc.kind, remote, sha, tc.item, tc.folder); got != tc.want {
			t.Errorf("%s: FileURL = %q; want %q", name, got, tc.want)
		}
	}
}
