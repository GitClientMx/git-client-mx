package mcp

import (
	"strings"
	"testing"
)

func TestMergeFavoringOneSide(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.branchWith("ander", "a.txt", "van de branch\n")
	r.write("a.txt", "van main\n")
	r.git("add", "a.txt")
	r.git("commit", "--quiet", "-m", "Op main")
	before := strings.TrimSpace(r.git("rev-parse", "HEAD"))

	if text, failed := r.call("merge", `{"ref":"ander","favor":"beide"}`); !failed {
		t.Errorf("favor beide hoort te weigeren: %q", text)
	}
	if text, failed := r.call("merge", `{"ref":"ander","favor":"theirs","squash":true}`); !failed {
		t.Errorf("favor met squash hoort te weigeren: %q", text)
	}

	for favor, want := range map[string]string{"ours": "van main", "theirs": "van de branch"} {
		r.git("reset", "--quiet", "--hard", before)
		r.ok("merge", `{"ref":"ander","favor":"`+favor+`"}`)
		if got := strings.TrimSpace(r.git("show", "HEAD:a.txt")); got != want {
			t.Errorf("%s: a.txt = %q, want %q", favor, got, want)
		}
		question := r.app.asked[len(r.app.asked)-1]
		if !question.Danger || !strings.Contains(strings.Join(question.Details, "\n"), "dropped") {
			t.Errorf("%s: vraag = %+v", favor, question)
		}
	}
}
