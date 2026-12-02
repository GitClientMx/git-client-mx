package forge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// De adapter moet alles kunnen wat de services met een type-assertion vragen.
var (
	_ PullRequester = (*BitbucketAdapter)(nil)
	_ RequestReader = (*BitbucketAdapter)(nil)
	_ RequestLister = (*BitbucketAdapter)(nil)
	_ RequestPager  = (*BitbucketAdapter)(nil)
)

// bitbucketFake is een nagebootste API: handle beantwoordt elk verzoek, en asked houdt ze bij.
func bitbucketFake(t *testing.T, handle func(r *http.Request, body string) (int, string)) (*BitbucketAdapter, *[]string) {
	t.Helper()

	var asked []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.Path)
		code, reply := handle(r, string(body))
		w.WriteHeader(code)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)

	client := &Client{HTTP: server.Client(), Token: "geheim", AllowBasic: true}

	return &BitbucketAdapter{Client: client, API: server.URL, Owner: "team", Repo: "app"}, &asked
}

const bitbucketOne = `{"id":7,"title":"Iets","state":"OPEN","links":{"html":{"href":"https://bitbucket.org/team/app/pull-requests/7"}},
	"source":{"branch":{"name":"werk"},"commit":{"hash":"abc123def456"},"repository":{"full_name":"team/app"}},
	"destination":{"branch":{"name":"main"}}}`

func TestBitbucketCreatePullRequest(t *testing.T) {
	t.Parallel()

	var sent map[string]any
	adapter, _ := bitbucketFake(t, func(r *http.Request, body string) (int, string) {
		switch {
		case r.Method == http.MethodPost:
			_ = json.Unmarshal([]byte(body), &sent)

			return 201, bitbucketOne
		case strings.HasSuffix(r.URL.Path, "/members"):
			return 200, `{"values":[{"user":{"uuid":"{u1}","nickname":"Ann","display_name":"Ann de Vries"}}]}`
		default:
			return 200, `{"values":[]}`
		}
	})

	created, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{
		Title: "Iets", Body: "Uitleg", Head: "werk", Base: "main", Draft: true,
		Labels: []string{"bug"}, Reviewers: []string{"anndevries", "onbekend"},
	})
	if err != nil || created.Number != 7 || created.URL != "https://bitbucket.org/team/app/pull-requests/7" {
		t.Fatalf("CreatePullRequest = %+v, %v", created, err)
	}
	if len(created.Warnings) != 2 || !strings.Contains(created.Warnings[0], "labels") || !strings.Contains(created.Warnings[1], "onbekend") {
		t.Errorf("waarschuwingen: %q", created.Warnings)
	}
	got, _ := json.Marshal(sent)
	want := `{"description":"Uitleg","destination":{"branch":{"name":"main"}},"draft":true,"reviewers":[{"uuid":"{u1}"}],` +
		`"source":{"branch":{"name":"werk"}},"title":"Iets"}`
	if string(got) != want {
		t.Errorf("verstuurd: %s", got)
	}
}

func TestBitbucketCreatePullRequestThatExistsSendsNothing(t *testing.T) {
	t.Parallel()

	var query string
	adapter, asked := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		query = r.URL.Query().Get("q")

		return 200, `{"values":[` + bitbucketOne + `]}`
	})

	_, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{Title: "Nieuw", Head: `we"rk\`, Base: "main"})
	if !errors.Is(err, ErrRequestExists) {
		t.Fatalf("fout = %v", err)
	}
	if slices.ContainsFunc(*asked, func(a string) bool { return strings.HasPrefix(a, http.MethodPost) }) {
		t.Errorf("toch verstuurd: %v", *asked)
	}
	if want := `source.branch.name="we\"rk\\" AND destination.branch.name="main" AND state="OPEN"`; query != want {
		t.Errorf("q = %s; want %s", query, want)
	}
}

func TestBitbucketRefusedReviewerKeepsTheRequest(t *testing.T) {
	t.Parallel()

	posts := 0
	adapter, _ := bitbucketFake(t, func(r *http.Request, body string) (int, string) {
		switch {
		case r.Method == http.MethodPost:
			posts++
			if strings.Contains(body, "reviewers") {
				return 400, `{"type":"error","error":{"message":"reviewers: is the author"}}`
			}

			return 201, bitbucketOne
		case strings.HasSuffix(r.URL.Path, "/members"):
			return 200, `{"values":[{"user":{"uuid":"{ik}","nickname":"ik"}}]}`
		default:
			return 200, `{"values":[]}`
		}
	})

	created, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{Title: "T", Head: "werk", Base: "main", Reviewers: []string{"ik"}})
	if err != nil || posts != 2 || len(created.Warnings) != 1 || created.Warnings[0] != "Could not ask the reviewers: reviewers: is the author." {
		t.Errorf("CreatePullRequest = %+v, %v na %d keer", created, err, posts)
	}
}

func TestBitbucketCreatePullRequestRefused(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		if r.Method == http.MethodPost {
			return 400, `{"type":"error","error":{"message":"There are no changes to be pulled"}}`
		}

		return 200, `{"values":[]}`
	})

	_, err := adapter.CreatePullRequest(context.Background(), PullRequestRequest{Title: "T", Head: "werk", Base: "main"})
	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Message != "There are no changes to be pulled" {
		t.Errorf("fout = %v", err)
	}
}

func TestBitbucketReadPullRequest(t *testing.T) {
	t.Parallel()

	full := strings.TrimSuffix(bitbucketOne, "}") + `,"draft":true,"comment_count":3,
		"author":{"uuid":"{a}","nickname":"auteur"},"reviewers":[{"uuid":"{b}","nickname":"bo"},{"uuid":"{c}","nickname":"cas"}],
		"participants":[
			{"user":{"uuid":"{b}","nickname":"bo"},"approved":true,"state":"approved","participated_on":"2026-12-01T10:00:00Z"},
			{"user":{"uuid":"{a}","nickname":"auteur"},"participated_on":"2026-12-01T10:00:00Z"},
			{"user":{"uuid":"{d}","nickname":"dee"},"state":"changes_requested"}]}`
	adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/pullrequests/7"):
			return 200, full
		case strings.HasSuffix(r.URL.Path, "/statuses"):
			return 200, `{"values":[{"state":"SUCCESSFUL"}]}`
		default:
			return 200, `{"values":[` + bitbucketOne + `]}`
		}
	})

	status, found, err := adapter.ReadPullRequest(context.Background(), "werk")
	if err != nil || !found {
		t.Fatalf("ReadPullRequest: %v, %v", found, err)
	}
	if status.State != RequestOpen || status.Mergeable != MergeBlocked || status.CI != CIPassed || status.Comments != 3 ||
		status.Author != "auteur" || status.Head != "werk" || status.Base != "main" || status.HeadSHA != "abc123def456" {
		t.Errorf("status = %+v", status)
	}
	want := []Reviewer{{"bo", VerdictApproved}, {"cas", VerdictPending}, {"dee", VerdictChanges}}
	if !slices.Equal(status.Reviewers, want) {
		t.Errorf("reviewers = %v", status.Reviewers)
	}
}

func TestBitbucketReadPullRequestIgnoresForks(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketFake(t, func(_ *http.Request, _ string) (int, string) {
		return 200, `{"values":[` + strings.Replace(bitbucketOne, "team/app\"", "ander/app\"", 1) + `]}`
	})

	if _, found, err := adapter.ReadPullRequest(context.Background(), "werk"); found || err != nil {
		t.Errorf("ReadPullRequest = %v, %v", found, err)
	}
}

func TestBitbucketListPullRequests(t *testing.T) {
	t.Parallel()

	var asked string
	adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		asked = r.URL.RawQuery

		return 200, `{"values":[` + bitbucketOne + `],"next":"https://elders.example/volgende"}`
	})

	list, more, err := adapter.ListPullRequestsAt(context.Background(), 0, 10)
	if err != nil || more || len(list) != 1 || list[0].Number != 7 || list[0].Head != "werk" {
		t.Errorf("ListPullRequestsAt = %+v, %v, %v", list, more, err)
	}
	if asked != "fields=%2Bvalues.reviewers&page=1&pagelen=50&sort=-updated_on&state=OPEN" {
		t.Errorf("query = %s", asked)
	}
}
