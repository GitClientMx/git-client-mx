package forge

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestCommentOnALineGoesToTheRightPlaceOnEachForge(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/pulls/7/comments":                  {http.StatusCreated, `{"id":60,"body":"Why?","html_url":"https://forge.example/o/r/pulls/7#r60","user":{"login":"me"}}`},
		"POST /repos/o/r/pulls/7/reviews":                   {http.StatusOK, `{"id":61,"user":{"login":"me"}}`},
		"GET /projects/g%2Fp/merge_requests/7":              {http.StatusOK, `{"diff_refs":{"base_sha":"b1","start_sha":"s1","head_sha":"h1"}}`},
		"POST /projects/g%2Fp/merge_requests/7/discussions": {http.StatusCreated, `{"id":"d9","notes":[{"id":62,"body":"Why?","author":{"username":"me"}}]}`},
	})
	adapters := actionAdapters(server, "tok")
	comment := LineComment{Path: "internal/a.go", Line: 12, Side: SideNew, Body: "Why?", HeadSHA: "tip1"}

	for name, adapter := range adapters {
		posted, err := adapter.(LineCommenter).CommentOnLine(context.Background(), 7, comment)
		if err != nil || posted.ID == "" {
			t.Errorf("%s: CommentOnLine = %+v, %v", name, posted, err)
		}
	}

	byPath := map[string]actionCall{}
	for _, call := range calls() {
		if call.method == http.MethodPost {
			byPath[call.path] = call
		}
	}

	github := byPath["/repos/o/r/pulls/7/comments"].body
	if github["path"] != "internal/a.go" || github["line"] != float64(12) || github["side"] != "RIGHT" || github["commit_id"] != "tip1" || github["body"] != "Why?" {
		t.Errorf("GitHub kreeg %v", github)
	}
	review := byPath["/repos/o/r/pulls/7/reviews"].body
	placed, _ := review["comments"].([]any)
	if review["event"] != "COMMENT" || review["commit_id"] != "tip1" || len(placed) != 1 {
		t.Errorf("Forgejo kreeg %v", review)
	}
	gitlab := byPath["/projects/g%2Fp/merge_requests/7/discussions"].body
	position, _ := gitlab["position"].(map[string]any)
	if position["new_line"] != float64(12) || position["head_sha"] != "h1" || position["base_sha"] != "b1" || position["new_path"] != "internal/a.go" {
		t.Errorf("GitLab kreeg %v", gitlab)
	}
}

func TestCommentOnTheOldSideAndOverSeveralLines(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/pulls/7/comments": {http.StatusCreated, `{"id":60}`},
		"POST /repos/o/r/pulls/7/reviews":  {http.StatusOK, `{"id":61}`},
	})
	adapters := actionAdapters(server, "tok")
	comment := LineComment{Path: "a.go", StartLine: 10, Line: 14, Side: SideOld, Body: "Drop this.", HeadSHA: "t"}

	if _, err := adapters["github"].(LineCommenter).CommentOnLine(context.Background(), 7, comment); err != nil {
		t.Fatal(err)
	}
	if _, err := adapters["forgejo"].(LineCommenter).CommentOnLine(context.Background(), 7, comment); err != nil {
		t.Fatal(err)
	}

	got := calls()
	if got[0].body["side"] != "LEFT" || got[0].body["start_line"] != float64(10) || got[0].body["start_side"] != "LEFT" {
		t.Errorf("GitHub kreeg %v", got[0].body)
	}
	placed, _ := got[1].body["comments"].([]any)
	first, _ := placed[0].(map[string]any)
	text, _ := first["body"].(string)
	if first["old_position"] != float64(14) || !strings.HasPrefix(text, "Lines 10 to 14:") || !strings.HasSuffix(text, "Drop this.") {
		t.Errorf("Forgejo kreeg %v", first)
	}
}

func TestGitHubReadsTheTipWhenNoneIsGiven(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"GET /repos/o/r/pulls/7":           {http.StatusOK, `{"number":7,"head":{"sha":"fromforge"}}`},
		"POST /repos/o/r/pulls/7/comments": {http.StatusCreated, `{"id":60}`},
	})

	if _, err := actionAdapters(server, "tok")["github"].(LineCommenter).CommentOnLine(context.Background(), 7, LineComment{Path: "a.go", Line: 1, Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := calls(); got[len(got)-1].body["commit_id"] != "fromforge" {
		t.Errorf("verzoeken = %+v", got)
	}
}

func TestCommentOnALineShowsWhyTheForgeRefused(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/pulls/7/comments": {http.StatusUnprocessableEntity, `{"message":"Validation Failed","errors":[{"message":"pull_request_review_thread.line must be part of the diff"}]}`},
	})

	_, err := actionAdapters(server, "tok")["github"].(LineCommenter).CommentOnLine(context.Background(), 7, LineComment{Path: "a.go", Line: 99, Body: "x", HeadSHA: "t"})

	var rejected *RejectedError
	if !errors.As(err, &rejected) || !strings.Contains(rejected.Message, "must be part of the diff") {
		t.Errorf("422 = %v, want de reden van de forge", err)
	}
}

func TestCommentOnALineNeedsAToken(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, nil)
	for name, adapter := range actionAdapters(server, "") {
		if _, err := adapter.(LineCommenter).CommentOnLine(context.Background(), 7, LineComment{Path: "a.go", Line: 1, Body: "x", HeadSHA: "t"}); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s zonder token = %v", name, err)
		}
	}
	for _, call := range calls() {
		if call.method != http.MethodGet {
			t.Errorf("zonder token kreeg de forge %+v", call)
		}
	}
}
