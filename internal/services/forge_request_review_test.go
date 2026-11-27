package services

import (
	"context"
	"strings"
	"testing"
)

func TestReviewRequestApprovesWithTheTip(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{"POST /repos/team/app/pulls/5/reviews": {200, `{"id":9}`}})
	service, e := routeService(t, f, "geheim")

	outcome, err := service.ReviewRequest(context.Background(), e.root, 5, "approve", "", "abc123")
	if err != nil || outcome.Verdict != "approve" || outcome.Name != "pull request" {
		t.Fatalf("ReviewRequest = %+v, %v", outcome, err)
	}
	if got := f.changes(); len(got) != 1 || !strings.Contains(got[0], `"event":"APPROVED"`) || !strings.Contains(got[0], `"commit_id":"abc123"`) {
		t.Errorf("verzoeken = %v", got)
	}
}

func TestReviewRequestChangesNeedsAnExplanation(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{"POST /repos/team/app/pulls/5/reviews": {200, `{"id":9}`}})
	service, e := routeService(t, f, "geheim")
	ctx := context.Background()

	if _, err := service.ReviewRequest(ctx, e.root, 5, "changes", "  ", ""); errorCode(err) != CodeInvalidArgument {
		t.Errorf("zonder toelichting = %v, want %s", err, CodeInvalidArgument)
	}
	if _, err := service.ReviewRequest(ctx, e.root, 5, "maybe", "x", ""); errorCode(err) != CodeInvalidArgument {
		t.Errorf("onbekend oordeel = %v", err)
	}
	if len(f.changes()) != 0 {
		t.Errorf("de forge kreeg %v", f.changes())
	}

	if _, err := service.ReviewRequest(ctx, e.root, 5, "changes", " Add a test. ", ""); err != nil {
		t.Fatal(err)
	}
	if got := f.changes(); len(got) != 1 || !strings.Contains(got[0], `"event":"REQUEST_CHANGES"`) || !strings.Contains(got[0], `"body":"Add a test."`) {
		t.Errorf("verzoeken = %v", got)
	}
}

func TestReviewRequestShowsTheReasonOfARefusal(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{"POST /repos/team/app/pulls/5/reviews": {422, `{"message":"approve your own pull request is not allowed"}`}})
	service, e := routeService(t, f, "geheim")

	_, err := service.ReviewRequest(context.Background(), e.root, 5, "approve", "", "")
	if errorCode(err) != CodeForgeRejected || !strings.Contains(detailOf(err), "not allowed") {
		t.Errorf("422 = %v met uitleg %q", err, detailOf(err))
	}

	f = newRouteForge(t, map[string]routeReply{"POST /repos/team/app/pulls/5/reviews": {403, `{"message":"no"}`}})
	service, e = routeService(t, f, "geheim")
	_, err = service.ReviewRequest(context.Background(), e.root, 5, "approve", "", "")
	if !strings.Contains(detailOf(err), "write:repository") {
		t.Errorf("403 = %q, want het recht write:repository", detailOf(err))
	}
}

func TestReviewRequestNeedsAToken(t *testing.T) {
	t.Parallel()

	service, e := routeService(t, newRouteForge(t, nil), "")

	if _, err := service.ReviewRequest(context.Background(), e.root, 5, "approve", "", ""); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v", err)
	}
}

func TestAbilitiesSayWhatGitLabCannot(t *testing.T) {
	t.Parallel()

	if got := unsupportedVerdict("gitlab"); !strings.Contains(got, "Request changes") {
		t.Errorf("uitleg = %q", got)
	}

	service, e := routeService(t, newRouteForge(t, nil), "geheim")
	abilities, err := service.RequestAbilities(context.Background(), e.root)
	if err != nil || !abilities.Approve || !abilities.RequestChanges || len(abilities.Limits) != 0 {
		t.Errorf("Forgejo kan beide oordelen: %+v, %v", abilities, err)
	}
}
