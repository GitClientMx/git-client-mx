package forge

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// trackerServer is een nagebootste tracker op https, op een loopbackadres: de test zet AllowPrivate aan.
func trackerServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, Tracker) {
	t.Helper()

	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	return srv, Tracker{Base: srv.URL, Token: "geheim-token", AllowPrivate: true, HTTP: srv.Client(), UserAgent: "test"}
}

func TestJiraCloudReadsTitleAndStatusWithBasicAuth(t *testing.T) {
	t.Parallel()

	srv, tracker := trackerServer(t, func(w http.ResponseWriter, r *http.Request) {
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte("jan@example.org:geheim-token"))
		if r.URL.Path != "/rest/api/3/issue/PROJ-45" || r.URL.Query().Get("fields") != "summary,status" || r.Header.Get("Authorization") != want {
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)

			return
		}
		_, _ = io.WriteString(w, `{"key":"PROJ-45","fields":{"summary":"Fix the login","status":{"name":"In Progress","statusCategory":{"key":"indeterminate"}}}}`)
	})
	_ = srv
	tracker.Kind, tracker.Email = JiraCloud, "jan@example.org"

	issue, found, err := tracker.ReadIssue(context.Background(), "PROJ-45")
	if err != nil || !found || issue.Title != "Fix the login" || issue.Status != "In Progress" || issue.Closed {
		t.Fatalf("ReadIssue = %+v, %v, %v", issue, found, err)
	}
}

func TestJiraDataCenterUsesAPI2WithABearerToken(t *testing.T) {
	t.Parallel()

	_, tracker := trackerServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/2/issue/OPS-7" || r.Header.Get("Authorization") != "Bearer geheim-token" {
			http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)

			return
		}
		_, _ = io.WriteString(w, `{"key":"OPS-7","fields":{"summary":"Rotate keys","description":"Do it today","status":{"name":"Done","statusCategory":{"key":"done"}}}}`)
	})
	tracker.Kind = JiraDataCenter

	issue, found, err := tracker.ReadIssue(context.Background(), "OPS-7")
	if err != nil || !found || issue.Body != "Do it today" || !issue.Closed || issue.Status != "Done" {
		t.Fatalf("ReadIssue = %+v, %v, %v", issue, found, err)
	}
}

func TestJiraErrorsAreNotFoundNoAccessOrRejected(t *testing.T) {
	t.Parallel()

	for status, check := range map[int]func(found bool, err error) bool{
		http.StatusNotFound:            func(found bool, err error) bool { return !found && err == nil },
		http.StatusUnauthorized:        func(found bool, err error) bool { return !found && errors.Is(err, ErrNoAccess) },
		http.StatusForbidden:           func(found bool, err error) bool { return !found && errors.Is(err, ErrNoAccess) },
		http.StatusInternalServerError: func(found bool, err error) bool { return !found && err != nil && !errors.Is(err, ErrNoAccess) },
	} {
		_, tracker := trackerServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
		tracker.Kind, tracker.Email = JiraCloud, "jan@example.org"

		_, found, err := tracker.ReadIssue(context.Background(), "PROJ-1")
		if !check(found, err) {
			t.Errorf("status %d: found=%v err=%v", status, found, err)
		}
		if err != nil && strings.Contains(err.Error(), "geheim-token") {
			t.Errorf("status %d: the token is in the error: %v", status, err)
		}
	}
}

func TestJiraNeedsHTTPSAnEmailForCloudAndAToken(t *testing.T) {
	t.Parallel()

	for name, tracker := range map[string]Tracker{
		"http":     {Kind: JiraDataCenter, Base: "http://jira.example", Token: "x"},
		"no email": {Kind: JiraCloud, Base: "https://acme.atlassian.net", Token: "x"},
		"no host":  {Kind: JiraDataCenter, Base: "https://", Token: "x"},
	} {
		if _, _, err := tracker.ReadIssue(context.Background(), "PROJ-1"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	if _, _, err := (Tracker{Kind: JiraDataCenter, Base: "https://jira.example"}).ReadIssue(context.Background(), "PROJ-1"); !errors.Is(err, ErrNoAccess) {
		t.Errorf("without a token: %v, want ErrNoAccess", err)
	}
}

func TestTrackerRefusesAPrivateAddressUnlessAllowed(t *testing.T) {
	t.Parallel()

	called := false
	_, tracker := trackerServer(t, func(http.ResponseWriter, *http.Request) { called = true })
	tracker.Kind, tracker.AllowPrivate = JiraDataCenter, false

	_, _, err := tracker.ReadIssue(context.Background(), "PROJ-1")
	if !errors.Is(err, errPrivateAddress) || called {
		t.Fatalf("err = %v, called = %v: a loopback address needs AllowPrivate", err, called)
	}
}

func TestTrackerDoesNotFollowARedirectToAnotherHost(t *testing.T) {
	t.Parallel()

	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the other host got a request with Authorization %q", r.Header.Get("Authorization"))
	}))
	t.Cleanup(other.Close)

	_, tracker := trackerServer(t, func(w http.ResponseWriter, r *http.Request) {
		// 127.0.0.1 en localhost zijn verschillende hosts voor checkRedirect.
		http.Redirect(w, r, strings.Replace(other.URL, "127.0.0.1", "localhost", 1)+"/x", http.StatusFound)
	})
	tracker.Kind = JiraDataCenter

	if _, _, err := tracker.ReadIssue(context.Background(), "PROJ-1"); !errors.Is(err, errRedirect) {
		t.Fatalf("err = %v, want errRedirect", err)
	}
}

func TestLinearReadsAnIssueWithAGraphQLQuery(t *testing.T) {
	t.Parallel()

	_, tracker := trackerServer(t, func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.Header.Get("Authorization") != "geheim-token" || !strings.Contains(string(data), `"id":"ENG-12"`) {
			http.Error(w, "unexpected", http.StatusBadRequest)

			return
		}
		_, _ = io.WriteString(w, `{"data":{"issue":{"identifier":"ENG-12","title":"Speed up the build","description":"It is slow.","url":"https://linear.app/acme/issue/ENG-12","state":{"name":"Todo","type":"unstarted"}}}}`)
	})
	tracker.Kind = Linear

	issue, found, err := tracker.ReadIssue(context.Background(), "ENG-12")
	if err != nil || !found || issue.Title != "Speed up the build" || issue.Body != "It is slow." || issue.Status != "Todo" || issue.Closed || issue.URL == "" {
		t.Fatalf("ReadIssue = %+v, %v, %v", issue, found, err)
	}
}

func TestLinearErrors(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		status int
		body   string
		check  func(found bool, err error) bool
	}{
		"401":           {http.StatusUnauthorized, `{}`, func(f bool, err error) bool { return !f && errors.Is(err, ErrNoAccess) }},
		"auth in a 400": {http.StatusBadRequest, `{"errors":[{"message":"Authentication required","extensions":{"code":"AUTHENTICATION_ERROR"}}]}`, func(f bool, err error) bool { return !f && errors.Is(err, ErrNoAccess) }},
		"not found":     {http.StatusOK, `{"errors":[{"message":"Entity not found: Issue","extensions":{"type":"invalid input"}}],"data":null}`, func(f bool, err error) bool { return !f && err == nil }},
		"null issue":    {http.StatusOK, `{"data":{"issue":null}}`, func(f bool, err error) bool { return !f && err == nil }},
		"other error": {http.StatusOK, `{"errors":[{"message":"Boom"}]}`, func(f bool, err error) bool {
			var r *RejectedError
			return !f && errors.As(err, &r) && r.Message == "Boom"
		}},
		"server failure": {http.StatusBadGateway, `bad gateway`, func(f bool, err error) bool { return !f && err != nil && !errors.Is(err, ErrNoAccess) }},
	}
	for name, c := range cases {
		_, tracker := trackerServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = io.WriteString(w, c.body)
		})
		tracker.Kind = Linear

		_, found, err := tracker.ReadIssue(context.Background(), "ENG-1")
		if !c.check(found, err) {
			t.Errorf("%s: found=%v err=%v", name, found, err)
		}
		if err != nil && strings.Contains(err.Error(), "geheim-token") {
			t.Errorf("%s: the token is in the error: %v", name, err)
		}
	}
}

func TestLinearClosedStates(t *testing.T) {
	t.Parallel()

	for stateType, closed := range map[string]bool{"completed": true, "canceled": true, "started": false, "backlog": false} {
		_, tracker := trackerServer(t, func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"data":{"issue":{"identifier":"ENG-1","title":"T","state":{"name":"S","type":"`+stateType+`"}}}}`)
		})
		tracker.Kind = Linear

		issue, found, err := tracker.ReadIssue(context.Background(), "ENG-1")
		if err != nil || !found || issue.Closed != closed {
			t.Errorf("%s: %+v, %v, %v", stateType, issue, found, err)
		}
	}
}
