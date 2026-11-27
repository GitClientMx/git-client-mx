package forge

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
)

func TestApprovingSendsTheRightEventToEachForge(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/pulls/7/reviews":               {http.StatusOK, `{"id":1}`},
		"POST /projects/g%2Fp/merge_requests/7/approve": {http.StatusCreated, `{"approved":true}`},
	})

	for name, adapter := range actionAdapters(server, "tok") {
		if err := adapter.(RequestApprover).SubmitReview(context.Background(), 7, ReviewApprove, "Nice.", "tip1"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	got := calls()
	if len(got) != 3 {
		t.Fatalf("verzoeken = %+v", got)
	}
	for _, call := range got {
		if call.path == "/projects/g%2Fp/merge_requests/7/approve" {
			if call.body["sha"] != "tip1" {
				t.Errorf("GitLab: het oordeel is niet aan de tip gebonden: %v", call.body)
			}

			continue
		}
		// GitHub zegt APPROVE, Forgejo APPROVED; beide binden het oordeel aan de tip.
		if (call.body["event"] != "APPROVE" && call.body["event"] != "APPROVED") || call.body["commit_id"] != "tip1" || call.body["body"] != "Nice." {
			t.Errorf("verzoek = %+v", call)
		}
	}
}

func TestRequestingChangesCarriesTheExplanation(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{"POST /repos/o/r/pulls/7/reviews": {http.StatusOK, `{"id":1}`}})
	adapters := actionAdapters(server, "tok")

	if err := adapters["github"].(RequestApprover).SubmitReview(context.Background(), 7, ReviewRequestChanges, "Please add a test.", ""); err != nil {
		t.Fatal(err)
	}
	if err := adapters["forgejo"].(RequestApprover).SubmitReview(context.Background(), 7, ReviewRequestChanges, "Please add a test.", ""); err != nil {
		t.Fatal(err)
	}

	for _, call := range calls() {
		if call.body["event"] != "REQUEST_CHANGES" || call.body["body"] != "Please add a test." {
			t.Errorf("verzoek = %+v", call)
		}
		if _, has := call.body["commit_id"]; has {
			t.Error("zonder tip hoort er geen commit_id mee")
		}
	}
}

func TestGitLabHasNoRequestChanges(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, nil)
	gitlab := actionAdapters(server, "tok")["gitlab"].(RequestApprover)

	if slices.Contains(gitlab.ReviewVerdicts(), ReviewRequestChanges) {
		t.Error("GitLab zegt dat het request changes kan")
	}
	if err := gitlab.SubmitReview(context.Background(), 7, ReviewRequestChanges, "x", ""); !errors.Is(err, ErrReviewUnsupported) {
		t.Errorf("SubmitReview = %v, want ErrReviewUnsupported", err)
	}
	if len(calls()) != 0 {
		t.Error("de forge kreeg een verzoek voor een oordeel dat hij niet kent")
	}

	for _, name := range []string{"github", "forgejo"} {
		if !slices.Contains(actionAdapters(server, "tok")[name].(RequestApprover).ReviewVerdicts(), ReviewRequestChanges) {
			t.Errorf("%s mist request changes", name)
		}
	}
}

func TestReviewRefusalsAreVisible(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{
		"POST /repos/o/r/pulls/7/reviews":               {http.StatusUnprocessableEntity, `{"message":"Unprocessable Entity","errors":["Can not approve your own pull request"]}`},
		"POST /projects/g%2Fp/merge_requests/7/approve": {http.StatusForbidden, `{"message":"403 Forbidden"}`},
	})
	adapters := actionAdapters(server, "tok")

	var rejected *RejectedError
	err := adapters["github"].(RequestApprover).SubmitReview(context.Background(), 7, ReviewApprove, "", "")
	if !errors.As(err, &rejected) || rejected.Status != http.StatusUnprocessableEntity || rejected.Message == "" {
		t.Errorf("github 422 = %v", err)
	}
	err = adapters["gitlab"].(RequestApprover).SubmitReview(context.Background(), 7, ReviewApprove, "", "")
	if !errors.As(err, &rejected) || rejected.Status != http.StatusForbidden {
		t.Errorf("gitlab 403 = %v", err)
	}
}

func TestReviewNeedsAToken(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, nil)
	for name, adapter := range actionAdapters(server, "") {
		if err := adapter.(RequestApprover).SubmitReview(context.Background(), 7, ReviewApprove, "", ""); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s zonder token = %v", name, err)
		}
	}
	if len(calls()) != 0 {
		t.Error("zonder token kreeg de forge verzoeken")
	}
}
