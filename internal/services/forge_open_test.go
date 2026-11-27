package services

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestOpenIssuesAndRequestsGiveTheListsWithTheirOwnLimit(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.issues, f.open = activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "")
	ctx := context.Background()

	issues, err := service.OpenIssues(ctx, e.root, 0)
	if err != nil || !issues.Supported || issues.Reason != "" || len(issues.Issues) != 1 || issues.Issues[0].Number != 7 || issues.Issues[0].Author != "ann" {
		t.Fatalf("OpenIssues = %+v, %v", issues, err)
	}

	requests, err := service.OpenRequests(ctx, e.root, 1000)
	if err != nil || !requests.Supported || requests.Name != "pull request" || len(requests.Requests) != 1 || requests.Requests[0].Head != "agent/one" || requests.Requests[0].Base != "main" {
		t.Fatalf("OpenRequests = %+v, %v", requests, err)
	}

	if _, err := service.OpenIssues(ctx, e.root, 5); err != nil {
		t.Fatal(err)
	}

	// Het aantal dat de forge te horen kreeg: de standaard, het grootste (een grotere vraag wordt teruggebracht), en wat de aanroeper koos.
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queries) != 3 || !strings.Contains(f.queries[0], "limit=30") || !strings.Contains(f.queries[1], "limit=50") || !strings.Contains(f.queries[2], "limit=5") {
		t.Errorf("queries = %q", f.queries)
	}
}

func TestOpenListsSayWhyTheyAreEmpty(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Zonder forge die de app kent: een lege lijst (geen nil, want de weergave krijgt dan null) en de reden.
	bare := openRepo(t)
	service := NewForgeService(bare.workspace, ForgeOptions{Memory: &forgeMemory{}})

	issues, err := service.OpenIssues(ctx, bare.root, 10)
	if err != nil || issues.Supported || issues.Reason != ActivityNoForge || issues.Issues == nil {
		t.Errorf("OpenIssues zonder forge = %+v, %v", issues, err)
	}
	requests, err := service.OpenRequests(ctx, bare.root, 10)
	if err != nil || requests.Supported || requests.Reason != ActivityNoForge || requests.Requests == nil {
		t.Errorf("OpenRequests zonder forge = %+v, %v", requests, err)
	}

	// De forge faalt: een reden en een lege lijst, geen fout.
	f := newRequestForge(t)
	f.failIssues = true
	e, _ := requestRepo(t, f)
	failing, err := requestService(e, f, "").OpenIssues(ctx, e.root, 10)
	if err != nil || !failing.Supported || failing.Reason != ActivityUnreachable || len(failing.Issues) != 0 || failing.Issues == nil {
		t.Errorf("OpenIssues met een fout van de forge = %+v, %v", failing, err)
	}

	// Geen geldige repository.
	if _, err := service.OpenIssues(ctx, t.TempDir(), 10); err == nil {
		t.Error("OpenIssues van een map die niet is geopend gaf geen fout")
	}
}

func TestOpenListsWaitWhileTheForgeIsHoldingUsOff(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.issues, f.open = activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "")
	ctx := context.Background()

	// Na een rate limit of een weigering wil de forge even niets horen: ook deze lijsten vragen hem dan niet.
	target := service.target(ctx, e.root)
	service.mu.Lock()
	target.blocked = time.Now().Add(time.Hour)
	service.mu.Unlock()

	issues, err := service.OpenIssues(ctx, e.root, 10)
	if err != nil || !issues.Supported || issues.Reason != ActivityRateLimited || len(issues.Issues) != 0 {
		t.Errorf("OpenIssues = %+v, %v", issues, err)
	}
	requests, err := service.OpenRequests(ctx, e.root, 10)
	if err != nil || requests.Reason != ActivityRateLimited || len(requests.Requests) != 0 {
		t.Errorf("OpenRequests = %+v, %v", requests, err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queries) != 0 {
		t.Errorf("de forge kreeg toch vragen terwijl hij ons afremde: %q", f.queries)
	}
}

func TestOpenListLimit(t *testing.T) {
	t.Parallel()

	for limit, want := range map[int]int{-5: DefaultOpenList, 0: DefaultOpenList, 1: 1, 49: 49, MaxOpenList: MaxOpenList, MaxOpenList + 1: MaxOpenList, 1 << 30: MaxOpenList} {
		if got := openListLimit(limit); got != want {
			t.Errorf("openListLimit(%d) = %d, want %d", limit, got, want)
		}
	}
}
