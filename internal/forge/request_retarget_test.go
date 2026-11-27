package forge

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

// editRoutes zijn de adressen waarop elke forge een request aanpast.
const (
	githubEdit = "PATCH /repos/o/r/pulls/8"
	gitlabEdit = "PUT /projects/g%2Fp/merge_requests/8"
)

func TestRetargetingSendsTheNewBaseToEachForge(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		githubEdit: {http.StatusOK, `{"number":8}`},
		gitlabEdit: {http.StatusOK, `{"iid":8}`},
	})

	for name, adapter := range actionAdapters(server, "tok") {
		if err := adapter.(RequestRetargeter).RetargetPullRequest(context.Background(), 8, "main"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	seen := 0
	for _, call := range calls() {
		seen++
		key := "base"
		if call.method == http.MethodPut {
			key = "target_branch"
		}
		if len(call.body) != 1 || call.body[key] != "main" {
			t.Errorf("%s %s kreeg %v, wil alleen %s=main", call.method, call.path, call.body, key)
		}
		if call.auth != "Bearer tok" {
			t.Errorf("%s %s: autorisatie = %q", call.method, call.path, call.auth)
		}
	}
	if seen != 3 {
		t.Errorf("%d verzoeken, wil 3 (een per forge)", seen)
	}
}

func TestDescribingReplacesOnlyTheBody(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		githubEdit: {http.StatusOK, `{}`},
		gitlabEdit: {http.StatusOK, `{}`},
	})

	for name, adapter := range actionAdapters(server, "tok") {
		if err := adapter.(RequestDescriber).SetPullRequestBody(context.Background(), 8, "The stack"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	for _, call := range calls() {
		key := "body"
		if call.method == http.MethodPut {
			key = "description"
		}
		if len(call.body) != 1 || call.body[key] != "The stack" {
			t.Errorf("%s %s kreeg %v", call.method, call.path, call.body)
		}
	}
}

func TestRetargetingShowsTheReasonOfARefusal(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{
		githubEdit: {http.StatusUnprocessableEntity, `{"message":"Base branch does not exist"}`},
		gitlabEdit: {http.StatusForbidden, `{"message":"403 Forbidden"}`},
	})

	for name, adapter := range actionAdapters(server, "tok") {
		err := adapter.(RequestRetargeter).RetargetPullRequest(context.Background(), 8, "gone")

		var rejected *RejectedError
		if !errors.As(err, &rejected) || rejected.Message == "" {
			t.Errorf("%s: de weigering ontbreekt of zegt niets: %v", name, err)
		}
	}
}

func TestRetargetingWithoutATokenIsNoAccess(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, nil)

	for name, adapter := range actionAdapters(server, "") {
		if err := adapter.(RequestRetargeter).RetargetPullRequest(context.Background(), 8, "main"); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s: %v, wil ErrNoAccess", name, err)
		}
	}
	if len(calls()) != 0 {
		t.Errorf("zonder token ging er toch een verzoek weg: %v", calls())
	}
}
