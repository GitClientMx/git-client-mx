package assistant

import (
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		args  string
		class Class
		// forbidden: een deel van de foutmelding; leeg als het mag.
		forbidden string
	}{
		{"status", ClassRead, ""},
		{"log --oneline -n 20", ClassRead, ""},
		{"log -p -- a.txt", ClassRead, ""},
		{"diff --cached", ClassRead, ""},
		{"branch -vv", ClassRead, ""},
		{"branch --show-current", ClassRead, ""},
		{"stash list", ClassRead, ""},
		{"reflog -n 10", ClassRead, ""},
		{"config --get user.name", ClassRead, ""},
		{"remote -v", ClassRead, ""},
		{"clean -n", ClassRead, ""},

		{"add a.txt", ClassChange, ""},
		{"commit -m bericht", ClassChange, ""},
		{"stash", ClassChange, ""},
		{"stash push -m tijdelijk", ClassChange, ""},
		{"stash pop", ClassChange, ""},
		{"merge --abort", ClassChange, ""},
		{"rebase --continue", ClassChange, ""},
		{"reset --hard HEAD~1", ClassChange, ""},
		{"switch -c nieuw", ClassChange, ""},
		{"branch nieuw", ClassChange, ""},
		{"branch -d oud", ClassChange, ""},
		{"fetch origin", ClassChange, ""},

		{"push", ClassDanger, ""},
		{"push --force-with-lease", ClassDanger, ""},
		{"clean -fd", ClassDanger, ""},
		{"branch -D oud", ClassDanger, ""},
		{"stash drop", ClassDanger, ""},

		{"-c core.editor=vim commit", "", "global options"},
		{"add -p", "", "interactive"},
		{"rebase -i HEAD~3", "", "interactive"},
		{"rebase -x make main", "", "runs commands"},
		{"commit -n -m x", "", "hooks"},
		{"push --no-verify", "", "--no-verify"},
		{"diff --no-index a b", "", "--no-index"},
		{"fetch --upload-pack=evil", "", "--upload-pack"},
		{"config user.name iemand", "", "only reading"},
		{"config --unset user.name", "", "changing the git config"},
		{"remote add evil https://example.invalid", "", "only reading remotes"},
		{"reflog expire --all", "", "reflog"},
		{"gc --prune=now", "", "not on the list"},
		{"update-ref -d refs/heads/main", "", "not on the list"},
		{"filter-branch", "", "not on the list"},
		{"push --mirror", "", "--mirror"},
	}

	for _, tt := range tests {
		verdict, err := Check(strings.Fields(tt.args))
		switch {
		case tt.forbidden != "":
			if err == nil || !strings.Contains(err.Error(), tt.forbidden) {
				t.Errorf("Check(%q) = %v, %v; want an error with %q", tt.args, verdict, err, tt.forbidden)
			}
		case err != nil || verdict.Class != tt.class:
			t.Errorf("Check(%q) = %v, %v; want %s", tt.args, verdict, err, tt.class)
		}
	}
}

func TestCheckRejectsOddArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"commit", "-m", "a\nb"}, {"log", strings.Repeat("x", maxArgLen+1)}} {
		if _, err := Check(args); err == nil {
			t.Errorf("Check(%q) = nil error", args)
		}
	}

	if verdict, _ := Check([]string{"push", "origin", ":oud"}); verdict.Reason != "Deletes something on the remote." {
		t.Errorf("deleting push reason = %q", verdict.Reason)
	}
}
