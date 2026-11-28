package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Bladeren door de lijsten van de forge, tegen een server die `page` en de paginagrootte echt volgt (pathServer geeft elke keer dezelfde lijst).

// pagedRoute is een lijst bij een pad: total items die de server heeft, item maakt het i-de (vanaf 0), en failPage laat die pagina falen (0 is nooit).
type pagedRoute struct {
	total    int
	item     func(i int) string
	failPage int
}

type pagedServer struct {
	*httptest.Server

	mu      sync.Mutex
	queries []string
}

func newListServer(t *testing.T, routes map[string]pagedRoute) *pagedServer {
	t.Helper()

	server := &pagedServer{}
	server.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		server.mu.Lock()
		server.queries = append(server.queries, r.URL.Path+"?"+r.URL.RawQuery)
		server.mu.Unlock()

		route, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)

			return
		}

		page, size := 1, 50
		if value, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil {
			page = value
		}
		for _, name := range []string{"per_page", "limit"} {
			if value, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil {
				size = min(value, 50)
			}
		}
		if page == route.failPage {
			http.Error(w, "kapot", http.StatusInternalServerError)

			return
		}

		var items []string
		for i := (page - 1) * size; i < min(page*size, route.total); i++ {
			items = append(items, route.item(i))
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[" + strings.Join(items, ",") + "]"))
	}))
	t.Cleanup(server.Close)

	return server
}

func (s *pagedServer) requests() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.queries)
}

// githubItem is een issue (of, met pull, een pull request in de lijst van issues) met nummer number.
func githubItem(number int, pull bool) string {
	marker := ""
	if pull {
		marker = `,"pull_request":{}`
	}

	return fmt.Sprintf(`{"number":%d,"html_url":"https://x/o/r/issues/%d","title":"Titel %d","user":{"login":"a"}%s}`, number, number, number, marker)
}

func gitlabItem(number int) string {
	return fmt.Sprintf(`{"iid":%d,"web_url":"https://x/g/r/-/issues/%d","title":"Titel %d","author":{"username":"a"}}`, number, number, number)
}

func numbersOf(issues []IssueSummary) []int {
	numbers := make([]int, 0, len(issues))
	for _, issue := range issues {
		numbers = append(numbers, issue.Number)
	}

	return numbers
}

func githubAdapter(server *pagedServer) *GitHubAdapter {
	return &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}
}

// De issuelijst van GitHub bevat pull requests: elke derde is er een. Een offset telt de issues die overblijven, ook als ze over meer pagina's
// verspreid staan, en de pagina's sluiten op elkaar aan.
func TestGitHubIssuePagesSkipPullRequestsAcrossForgePages(t *testing.T) {
	t.Parallel()

	// 130 items van de forge, nummer = 1000 - i; elk derde is een pull request, dus 86 issues.
	const total = 130
	var want []int
	for i := range total {
		if i%3 != 0 {
			want = append(want, 1000-i)
		}
	}
	if len(want) != 86 {
		t.Fatalf("de opstelling klopt niet: %d issues", len(want))
	}

	server := newListServer(t, map[string]pagedRoute{"/repos/o/r/issues": {total: total, item: func(i int) string { return githubItem(1000-i, i%3 == 0) }}})
	adapter := githubAdapter(server)
	ctx := context.Background()

	var got []int
	offset := 0
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("de pagina's houden niet op")
		}

		issues, more, err := adapter.ListIssuesAt(ctx, offset, 30)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, numbersOf(issues)...)

		// Alleen de laatste pagina heeft geen meer, en elke andere is vol.
		if more != (offset+len(issues) < len(want)) || (more && len(issues) != 30) {
			t.Fatalf("offset %d: %d issues, more %v", offset, len(issues), more)
		}
		if !more {
			break
		}
		offset += len(issues)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("de pagina's samen zijn niet de lijst van de forge:\n%v\n%v", got, want)
	}
}

// Elke pagina kost de forge verzoeken: de eerste vraagt er één, een diepere meer, en nooit meer dan MaxListPages.
func TestListPagesCostOnlyWhatTheyNeedAndStopAtTheCap(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	plain := map[string]pagedRoute{"/repos/o/r/issues": {total: 1000, item: func(i int) string { return githubItem(i, false) }}}

	for name, test := range map[string]struct {
		offset, limit int
		requests      int
		wantFirst     int
		count         int
		more          bool
	}{
		"de eerste pagina is één verzoek":            {offset: 0, limit: 30, requests: 1, wantFirst: 0, count: 30, more: true},
		"net binnen de eerste pagina van de forge":   {offset: 10, limit: 39, requests: 1, wantFirst: 10, count: 39, more: true},
		"net eroverheen vraagt een tweede pagina":    {offset: 10, limit: 40, requests: 2, wantFirst: 10, count: 40, more: true},
		"de tweede pagina vanaf offset 50":           {offset: 50, limit: 10, requests: 2, wantFirst: 50, count: 10, more: true},
		"de laatste die kan: de pagina's zijn op":    {offset: 240, limit: 10, requests: MaxListPages, wantFirst: 240, count: 10, more: true},
		"voorbij wat bereikbaar is: leeg, geen meer": {offset: 300, limit: 10, requests: MaxListPages, count: 0, more: false},
	} {
		server := newListServer(t, plain)
		issues, more, err := githubAdapter(server).ListIssuesAt(ctx, test.offset, test.limit)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if len(issues) != test.count || more != test.more || server.requests() != test.requests {
			t.Errorf("%s: %d issues, more %v, %d verzoeken; verwacht %d, %v en %d", name, len(issues), more, server.requests(), test.count, test.more, test.requests)
		}
		if test.count > 0 && issues[0].Number != test.wantFirst {
			t.Errorf("%s: het eerste issue is %d, verwacht %d", name, issues[0].Number, test.wantFirst)
		}
	}
}

// Een korte pagina is het einde van de lijst: er komt geen verzoek meer, en geen "meer".
func TestAShortPageIsTheEndOfTheList(t *testing.T) {
	t.Parallel()

	server := newListServer(t, map[string]pagedRoute{"/repos/o/r/issues": {total: 12, item: func(i int) string { return githubItem(i, false) }}})
	adapter := githubAdapter(server)

	issues, more, err := adapter.ListIssuesAt(context.Background(), 10, 30)
	if err != nil || len(issues) != 2 || more || server.requests() != 1 {
		t.Errorf("%d issues, more %v, %d verzoeken, %v", len(issues), more, server.requests(), err)
	}

	// Precies op het einde, en erachter.
	for _, offset := range []int{12, 40} {
		if issues, more, err := adapter.ListIssuesAt(context.Background(), offset, 5); err != nil || issues == nil || len(issues) != 0 || more {
			t.Errorf("offset %d: %v, more %v, %v (hoort een lege lijst te zijn, geen nil)", offset, issues, more, err)
		}
	}
}

// Een fout bij een van de pagina's is een fout voor de hele vraag: geen halve pagina als er iets misging.
func TestAFailingPageFailsTheWholeList(t *testing.T) {
	t.Parallel()

	server := newListServer(t, map[string]pagedRoute{"/repos/o/r/issues": {total: 200, item: func(i int) string { return githubItem(i, false) }, failPage: 2}})

	issues, more, err := githubAdapter(server).ListIssuesAt(context.Background(), 40, 30)
	if err == nil || len(issues) != 0 || more {
		t.Errorf("%d issues, more %v, %v; verwacht een fout en niets anders", len(issues), more, err)
	}
}

// De andere forges vragen hun eigen paginaparameters, en pull requests (alleen bij GitHub en Gitea een mengsel in de issuelijst) blijven eruit.
func TestForgejoAndGitLabAskForTheirOwnPages(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	forgejo := newListServer(t, map[string]pagedRoute{
		"/repos/o/r/issues": {total: 60, item: func(i int) string { return githubItem(i, i%2 == 1) }},
		"/repos/o/r/pulls":  {total: 60, item: func(i int) string { return githubItem(i, false) }},
	})
	gitea := &ForgejoAdapter{Client: &Client{HTTP: forgejo.Client(), UserAgent: "test"}, API: forgejo.URL, Owner: "o", Repo: "r"}

	// 30 issues (de even nummers van 60), dus offset 20 + 10 komt uit de eerste pagina; offset 25 + 10 loopt over naar de tweede.
	if issues, more, err := gitea.ListIssuesAt(ctx, 20, 10); err != nil || fmt.Sprint(numbersOf(issues)) != "[40 42 44 46 48 50 52 54 56 58]" || more {
		t.Errorf("Forgejo issues = %v, more %v, %v", numbersOf(issues), more, err)
	}
	requests, more, err := gitea.ListPullRequestsAt(ctx, 50, 5)
	if err != nil || len(requests) != 5 || !more || requests[0].Number != 50 {
		t.Errorf("Forgejo pulls = %d, more %v, %v", len(requests), more, err)
	}
	if !strings.Contains(strings.Join(forgejo.queries, " "), "limit=50&page=2") {
		t.Errorf("Forgejo kreeg geen limit=50&page=2: %q", forgejo.queries)
	}

	gitlab := newListServer(t, map[string]pagedRoute{
		"/projects/g/r/issues":         {total: 60, item: gitlabItem},
		"/projects/g/r/merge_requests": {total: 60, item: gitlabItem},
	})
	lab := &GitLabAdapter{Client: &Client{HTTP: gitlab.Client(), UserAgent: "test"}, API: gitlab.URL, Project: "g/r"}

	issues, more, err := lab.ListIssuesAt(ctx, 55, 10)
	if err != nil || len(issues) != 5 || more || issues[0].Number != 55 {
		t.Errorf("GitLab issues = %d, more %v, %v", len(issues), more, err)
	}
	if merge, more, err := lab.ListPullRequestsAt(ctx, 0, 3); err != nil || len(merge) != 3 || !more {
		t.Errorf("GitLab merge requests = %d, more %v, %v", len(merge), more, err)
	}
	if !strings.Contains(strings.Join(gitlab.queries, " "), "per_page=50&page=2") {
		t.Errorf("GitLab kreeg geen per_page=50&page=2: %q", gitlab.queries)
	}
}
