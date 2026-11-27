package forge

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

const (
	issueCommentReply = `{"id":31,"body":"Looks good.","html_url":"https://forge.example/o/r/pulls/7#issuecomment-31","created_at":"2026-11-27T10:00:00Z","user":{"login":"me"}}`
	gitlabNoteReply   = `{"id":41,"body":"Looks good.","created_at":"2026-11-27T10:00:00Z","author":{"username":"me"}}`
)

func TestCommentingOnARequestGoesToTheRightPlace(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/issues/7/comments":           {http.StatusCreated, issueCommentReply},
		"POST /projects/g%2Fp/merge_requests/7/notes": {http.StatusCreated, gitlabNoteReply},
	})

	for name, adapter := range actionAdapters(server, "tok") {
		comment, err := adapter.(RequestCommenter).CommentOnRequest(context.Background(), 7, "Looks good.")
		if err != nil || comment.Body != "Looks good." || comment.Author != "me" || comment.ID == "" {
			t.Errorf("%s: CommentOnRequest = %+v, %v", name, comment, err)
		}
	}

	got := calls()
	if len(got) != 3 {
		t.Fatalf("verzoeken = %+v", got)
	}
	for _, call := range got {
		if call.method != http.MethodPost || call.body["body"] != "Looks good." || call.auth != "Bearer tok" {
			t.Errorf("verzoek = %+v", call)
		}
	}
}

func TestReplyingToALineThread(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/pulls/7/comments/20/replies":                    {http.StatusCreated, issueCommentReply},
		"POST /repos/o/r/pulls/7/reviews":                                {http.StatusOK, `{"id":55,"html_url":"https://forge.example/o/r/pulls/7#r55","submitted_at":"2026-11-27T10:00:00Z","user":{"login":"me"}}`},
		"POST /projects/g%2Fp/merge_requests/7/discussions/abc123/notes": {http.StatusCreated, gitlabNoteReply},
	})
	adapters := actionAdapters(server, "tok")
	thread := RequestThread{ID: "20", Path: "internal/a.go", Line: 12, Side: SideNew}

	if _, err := adapters["github"].(RequestCommenter).ReplyToThread(context.Background(), 7, thread, "Done."); err != nil {
		t.Fatalf("github: %v", err)
	}
	if _, err := adapters["forgejo"].(RequestCommenter).ReplyToThread(context.Background(), 7, thread, "Done."); err != nil {
		t.Fatalf("forgejo: %v", err)
	}
	thread.ID = "abc123"
	if _, err := adapters["gitlab"].(RequestCommenter).ReplyToThread(context.Background(), 7, thread, "Done."); err != nil {
		t.Fatalf("gitlab: %v", err)
	}

	got := calls()
	if len(got) != 3 || got[0].body["body"] != "Done." || got[2].body["body"] != "Done." {
		t.Fatalf("verzoeken = %+v", got)
	}

	// Forgejo kent geen antwoord: het is een opmerking op dezelfde plek in een review.
	review := got[1].body
	comments, _ := review["comments"].([]any)
	if review["event"] != "COMMENT" || len(comments) != 1 {
		t.Fatalf("Forgejo kreeg %v", review)
	}
	placed, _ := comments[0].(map[string]any)
	if placed["path"] != "internal/a.go" || placed["new_position"] != float64(12) || placed["body"] != "Done." {
		t.Errorf("opmerking = %v", placed)
	}
}

func TestReplyingOnTheOldSideUsesTheOldPosition(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{"POST /repos/o/r/pulls/7/reviews": {http.StatusOK, `{"id":1}`}})
	thread := RequestThread{ID: "20", Path: "a.go", Line: 3, Side: SideOld}

	if _, err := actionAdapters(server, "tok")["forgejo"].(RequestCommenter).ReplyToThread(context.Background(), 7, thread, "x"); err != nil {
		t.Fatal(err)
	}

	comments, _ := calls()[0].body["comments"].([]any)
	placed, _ := comments[0].(map[string]any)
	if placed["old_position"] != float64(3) || placed["new_position"] != nil {
		t.Errorf("opmerking = %v", placed)
	}
}

func TestReplyingUnderTheRequestIsANewComment(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/issues/7/comments":                          {http.StatusCreated, issueCommentReply},
		"POST /projects/g%2Fp/merge_requests/7/discussions/d1/notes": {http.StatusCreated, gitlabNoteReply},
	})
	adapters := actionAdapters(server, "tok")

	for _, name := range []string{"github", "forgejo"} {
		if _, err := adapters[name].(RequestCommenter).ReplyToThread(context.Background(), 7, RequestThread{ID: "c90"}, "Thanks."); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := adapters["gitlab"].(RequestCommenter).ReplyToThread(context.Background(), 7, RequestThread{ID: "d1"}, "Thanks."); err != nil {
		t.Fatalf("gitlab: %v", err)
	}

	for _, call := range calls() {
		if call.path == "" || call.body["body"] != "Thanks." {
			t.Errorf("verzoek = %+v", call)
		}
	}
}

func TestCommentRefusalsAreVisible(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/issues/7/comments":           {http.StatusForbidden, `{"message":"Resource not accessible by personal access token"}`},
		"POST /projects/g%2Fp/merge_requests/7/notes": {http.StatusUnprocessableEntity, `{"message":"Discussion is locked"}`},
	})
	adapters := actionAdapters(server, "tok")

	var rejected *RejectedError
	if _, err := adapters["github"].(RequestCommenter).CommentOnRequest(context.Background(), 7, "x"); !errors.As(err, &rejected) || rejected.Status != http.StatusForbidden {
		t.Errorf("github 403 = %v", err)
	}
	if _, err := adapters["gitlab"].(RequestCommenter).CommentOnRequest(context.Background(), 7, "x"); !errors.As(err, &rejected) || rejected.Message != "Discussion is locked" {
		t.Errorf("gitlab 422 = %v", err)
	}
}

func TestCommentingNeedsAToken(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, nil)
	for name, adapter := range actionAdapters(server, "") {
		if _, err := adapter.(RequestCommenter).CommentOnRequest(context.Background(), 7, "x"); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s zonder token = %v", name, err)
		}
	}
	if len(calls()) != 0 {
		t.Error("zonder token kreeg de forge verzoeken")
	}
}
