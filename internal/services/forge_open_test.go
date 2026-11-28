package services

import (
	"context"
	"fmt"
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

	issues, err := service.OpenIssues(ctx, e.root, 0, 0)
	if err != nil || !issues.Supported || issues.Reason != "" || len(issues.Issues) != 1 || issues.Issues[0].Number != 7 || issues.Issues[0].Author != "ann" {
		t.Fatalf("OpenIssues = %+v, %v", issues, err)
	}

	requests, err := service.OpenRequests(ctx, e.root, 0, 1000)
	if err != nil || !requests.Supported || requests.Name != "pull request" || len(requests.Requests) != 1 || requests.Requests[0].Head != "agent/one" || requests.Requests[0].Base != "main" {
		t.Fatalf("OpenRequests = %+v, %v", requests, err)
	}

	if _, err := service.OpenIssues(ctx, e.root, 0, 5); err != nil {
		t.Fatal(err)
	}

	// Wat de forge te horen kreeg: elke vraag haalt een volle pagina van 50 op (zo weet de service ook of er meer volgt), welk aantal de aanroeper ook koos,
	// en één verzoek per vraag zolang de lijst op die ene pagina past.
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queries) != 3 {
		t.Fatalf("queries = %q", f.queries)
	}
	for _, query := range f.queries {
		if !strings.Contains(query, "limit=50") || !strings.Contains(query, "page=1") {
			t.Errorf("een vraag aan de forge: %q, verwacht limit=50 en page=1", query)
		}
	}
}

func TestOpenListsSayWhyTheyAreEmpty(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Zonder forge die de app kent: een lege lijst (geen nil, want de weergave krijgt dan null) en de reden.
	bare := openRepo(t)
	service := NewForgeService(bare.workspace, ForgeOptions{Memory: &forgeMemory{}})

	issues, err := service.OpenIssues(ctx, bare.root, 0, 10)
	if err != nil || issues.Supported || issues.Reason != ActivityNoForge || issues.Issues == nil {
		t.Errorf("OpenIssues zonder forge = %+v, %v", issues, err)
	}
	requests, err := service.OpenRequests(ctx, bare.root, 0, 10)
	if err != nil || requests.Supported || requests.Reason != ActivityNoForge || requests.Requests == nil {
		t.Errorf("OpenRequests zonder forge = %+v, %v", requests, err)
	}

	// De forge faalt: een reden en een lege lijst, geen fout.
	f := newRequestForge(t)
	f.failIssues = true
	e, _ := requestRepo(t, f)
	failing, err := requestService(e, f, "").OpenIssues(ctx, e.root, 0, 10)
	if err != nil || !failing.Supported || failing.Reason != ActivityUnreachable || len(failing.Issues) != 0 || failing.Issues == nil {
		t.Errorf("OpenIssues met een fout van de forge = %+v, %v", failing, err)
	}

	// Geen geldige repository.
	if _, err := service.OpenIssues(ctx, t.TempDir(), 0, 10); err == nil {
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

	issues, err := service.OpenIssues(ctx, e.root, 0, 10)
	if err != nil || !issues.Supported || issues.Reason != ActivityRateLimited || len(issues.Issues) != 0 {
		t.Errorf("OpenIssues = %+v, %v", issues, err)
	}
	requests, err := service.OpenRequests(ctx, e.root, 0, 10)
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

// Een lange lijst: de service geeft de pagina vanaf de offset, en zegt of de forge meer heeft.
func TestOpenIssuesPagesAndSaysWhetherThereIsMore(t *testing.T) {
	t.Parallel()

	var items []string
	for i := range 120 {
		items = append(items, fmt.Sprintf(`{"number":%d,"html_url":"https://forge.example/team/app/issues/%d","title":"Issue %d","user":{"login":"ann"}}`, 1000-i, 1000-i, i))
	}

	f := newRequestForge(t)
	f.issues = "[" + strings.Join(items, ",") + "]"
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "")
	ctx := context.Background()

	first, err := service.OpenIssues(ctx, e.root, 0, 30)
	if err != nil || len(first.Issues) != 30 || !first.More || first.Issues[0].Number != 1000 {
		t.Fatalf("de eerste pagina = %d issues, more %v, %v", len(first.Issues), first.More, err)
	}

	later, err := service.OpenIssues(ctx, e.root, 30, 30)
	if err != nil || len(later.Issues) != 30 || !later.More || later.Issues[0].Number != 970 {
		t.Fatalf("de tweede pagina = %d issues, eerste %d, more %v, %v", len(later.Issues), later.Issues[0].Number, later.More, err)
	}

	// Het einde van een lijst, en wat er dan gebeurt met de pagina's van de forge, staat in de tests van internal/forge: deze nepforge geeft elke pagina
	// dezelfde 120 items en kan dus niet eindigen.
}

// Een offset die de forge-laag niet bereikt, is een fout van de aanroeper, voordat de forge iets te horen krijgt.
func TestOpenListsRefuseAnOffsetThatCannotBeReached(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	f.issues, f.open = activityIssues, activityPulls
	e, _ := requestRepo(t, f)
	service := requestService(e, f, "")
	ctx := context.Background()

	for _, offset := range []int{-1, MaxOpenOffset + 1} {
		if _, err := service.OpenIssues(ctx, e.root, offset, 10); err == nil || !strings.Contains(err.Error(), "offset must be") {
			t.Errorf("OpenIssues met offset %d: %v", offset, err)
		}
		if _, err := service.OpenRequests(ctx, e.root, offset, 10); err == nil || !strings.Contains(err.Error(), "offset must be") {
			t.Errorf("OpenRequests met offset %d: %v", offset, err)
		}
	}
	if _, err := service.OpenIssues(ctx, e.root, MaxOpenOffset, 10); err != nil {
		t.Errorf("de grootste offset hoort te kunnen: %v", err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queries) != 1 {
		t.Errorf("de forge kreeg %d vragen; alleen die met de grootste offset hoort er te zijn: %q", len(f.queries), f.queries)
	}
}
