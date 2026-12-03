package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/redact"
)

// trackerEnv is een repository met een IssueService, een nagebootste tracker op https en een kluis in het geheugen.
type trackerEnv struct {
	e       *env
	service *IssueService
	forge   *ForgeService
	vault   *memoryVault
	srv     *httptest.Server
	host    string
	base    string
	logged  []string
}

func newTrackerEnv(t *testing.T, handler http.HandlerFunc) *trackerEnv {
	t.Helper()

	te := &trackerEnv{e: openRepo(t), vault: &memoryVault{}}
	te.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		te.logged = append(te.logged, r.Method+" "+r.URL.RequestURI())
		handler(w, r)
	}))
	t.Cleanup(te.srv.Close)

	te.base = te.srv.URL
	te.host = strings.TrimPrefix(te.srv.URL, "https://")
	te.forge = NewForgeService(te.e.workspace, ForgeOptions{Memory: &forgeMemory{}, HTTP: te.srv.Client(), Vault: te.vault, UserAgent: "test"})
	te.forge.trackerBase = te.srv.URL + "/graphql"
	te.service = NewIssueService(te.e.workspace, te.forge, &memoryTrackers{})

	return te
}

func (te *trackerEnv) save(t *testing.T, trackers ...IssueTracker) ([]IssueTracker, error) {
	t.Helper()

	return te.service.SaveTrackers(context.Background(), te.e.root, trackers)
}

func jiraDC(base, token string, allow bool) IssueTracker {
	return IssueTracker{Prefix: "OPS", URL: "https://jira.example/browse/{id}", Kind: "jira-dc", Base: base, Key: token, AllowPrivate: allow}
}

func TestSavingATrackerKeepsTheKeyInTheVaultAndNeverGivesItBack(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(http.ResponseWriter, *http.Request) {})

	saved, err := te.save(t, jiraDC(te.base, "pt-geheim", true))
	if err != nil || len(saved) != 1 || !saved[0].HasKey || saved[0].Key != "" {
		t.Fatalf("SaveTrackers = %+v, %v", saved, err)
	}
	if got := te.vault.Get(te.host); got != "pt-geheim" {
		t.Errorf("the vault holds %q for %s", got, te.host)
	}

	// Opnieuw bewaren zonder sleutel laat de sleutel staan.
	if _, err := te.save(t, jiraDC(te.base, "", true)); err != nil || te.vault.Get(te.host) != "pt-geheim" {
		t.Errorf("saving without a key: %v, vault %q", err, te.vault.Get(te.host))
	}

	links, err := te.service.Links(context.Background(), te.e.root)
	if err != nil || len(links.Trackers) != 1 || !links.Trackers[0].HasKey || links.Trackers[0].Key != "" || !links.Trackers[0].AllowPrivate {
		t.Errorf("Links = %+v, %v", links, err)
	}
}

func TestSavingATrackerChecksTheConnection(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(http.ResponseWriter, *http.Request) {})

	cases := map[string]IssueTracker{
		"unknown kind":            {Prefix: "OPS", URL: "https://x/{id}", Kind: "trello", Base: "https://x.example"},
		"http address":            jiraDC("http://jira.example", "t", false),
		"no address":              jiraDC("", "t", false),
		"a login in the address":  jiraDC("https://jan:pw@jira.example", "t", false),
		"cloud without an e-mail": {Prefix: "OPS", URL: "https://x/{id}", Kind: "jira-cloud", Base: "https://acme.atlassian.net", Key: "t"},
		"a private address":       jiraDC(te.base, "t", false),
		"a private name":          jiraDC("https://localhost:8443", "t", false),
	}
	for name, tracker := range cases {
		_, err := te.save(t, tracker)

		var got *Error
		if !errors.As(err, &got) || got.Code != CodeInvalidArgument {
			t.Errorf("%s: err = %v, want invalid_argument", name, err)
		}
	}
	if te.vault.Get(te.host) != "" {
		t.Error("a refused save put a key in the vault")
	}
}

func TestTrackerDetailsForJiraDataCenterRedactsTheText(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer pt-geheim" || r.URL.Path != "/rest/api/2/issue/OPS-7" {
			http.Error(w, "unexpected", http.StatusBadRequest)

			return
		}
		_, _ = io.WriteString(w, `{"key":"OPS-7","fields":{"summary":"Rotate keys","description":"Use password = \"hunter2hunter2hunter2\" for the test","status":{"name":"In Review","statusCategory":{"key":"indeterminate"}}}}`)
	})
	if _, err := te.save(t, jiraDC(te.base, "pt-geheim", true)); err != nil {
		t.Fatal(err)
	}

	details, err := te.service.TrackerDetails(context.Background(), te.e.root, "ops-7")
	if err != nil || !details.Supported || !details.Found || details.Key != "OPS-7" || details.Title != "Rotate keys" || details.Status != "In Review" || details.State != "open" {
		t.Fatalf("TrackerDetails = %+v, %v", details, err)
	}
	if strings.Contains(details.Body, "hunter2") || !strings.Contains(details.Body, redact.Marker) {
		t.Errorf("the body is not redacted: %q", details.Body)
	}
	if details.URL != "https://jira.example/browse/OPS-7" {
		t.Errorf("URL = %q, want the template of the tracker", details.URL)
	}
}

func TestTrackerDetailsForJiraCloudUsesTheEmail(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(w http.ResponseWriter, r *http.Request) {
		user, token, ok := r.BasicAuth()
		if !ok || user != "jan@example.org" || token != "api-geheim" || r.URL.Path != "/rest/api/3/issue/CLD-1" {
			http.Error(w, "unexpected", http.StatusBadRequest)

			return
		}
		_, _ = io.WriteString(w, `{"key":"CLD-1","fields":{"summary":"Cloud title","status":{"name":"Done","statusCategory":{"key":"done"}}}}`)
	})
	if _, err := te.save(t, IssueTracker{Prefix: "CLD", URL: "https://x/{id}", Kind: "jira-cloud", Base: te.base, Email: "jan@example.org", Key: "api-geheim", AllowPrivate: true}); err != nil {
		t.Fatal(err)
	}

	details, err := te.service.TrackerDetails(context.Background(), te.e.root, "CLD-1")
	if err != nil || !details.Found || details.State != "closed" || details.Status != "Done" {
		t.Fatalf("TrackerDetails = %+v, %v", details, err)
	}
}

func TestTrackerDetailsForLinear(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" || r.Header.Get("Authorization") != "lin_api_geheim" {
			http.Error(w, "unexpected", http.StatusBadRequest)

			return
		}
		_, _ = io.WriteString(w, `{"data":{"issue":{"identifier":"ENG-12","title":"Speed up","description":"Slow, see password = \"hunter2hunter2hunter2\"","url":"https://linear.app/acme/issue/ENG-12","state":{"name":"In Review","type":"started"}}}}`)
	})
	if _, err := te.save(t, IssueTracker{Prefix: "ENG", URL: "https://linear.app/acme/issue/{id}", Kind: "linear", Key: "lin_api_geheim"}); err != nil {
		t.Fatal(err)
	}
	if te.vault.Get("api.linear.app") != "lin_api_geheim" {
		t.Fatal("the Linear key belongs under api.linear.app")
	}

	details, err := te.service.TrackerDetails(context.Background(), te.e.root, "ENG-12")
	if err != nil || !details.Supported || !details.Found || details.Key != "ENG-12" || details.Title != "Speed up" || details.Status != "In Review" || details.State != "open" {
		t.Fatalf("TrackerDetails = %+v, %v", details, err)
	}
	if details.URL != "https://linear.app/acme/issue/ENG-12" {
		t.Errorf("URL = %q, want the one Linear gave", details.URL)
	}
	if strings.Contains(details.Body, "hunter2") || !strings.Contains(details.Body, redact.Marker) {
		t.Errorf("the body is not redacted: %q", details.Body)
	}
	if everything := fmt.Sprintf("%+v", details); strings.Contains(everything, "lin_api_geheim") {
		t.Errorf("the key is in the result: %s", everything)
	}
	if len(te.logged) != 1 || te.logged[0] != "POST /graphql" {
		t.Errorf("requests = %v, want one POST /graphql", te.logged)
	}
}

func TestTrackerDetailsAnswers(t *testing.T) {
	t.Parallel()

	status := http.StatusOK
	te := newTrackerEnv(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"errorMessages":["x"]}`)
	})
	if _, err := te.save(t, jiraDC(te.base, "pt-geheim", true)); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	status = http.StatusNotFound
	if d, err := te.service.TrackerDetails(ctx, te.e.root, "OPS-9"); err != nil || !d.Supported || d.Found {
		t.Errorf("404: %+v, %v (a missing issue is not an error)", d, err)
	}

	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		status = code
		var got *Error
		if _, err := te.service.TrackerDetails(ctx, te.e.root, "OPS-9"); !errors.As(err, &got) || got.Code != CodeForgeNoAccess {
			t.Errorf("%d: err = %v, want forge_no_access", code, err)
		} else if strings.Contains(got.Error(), "pt-geheim") {
			t.Errorf("the key is in the error: %v", got)
		}
	}

	status = http.StatusInternalServerError
	var got *Error
	if _, err := te.service.TrackerDetails(ctx, te.e.root, "OPS-9"); !errors.As(err, &got) || got.Code != CodeForgeRejected {
		t.Errorf("500: err = %v, want forge_rejected", err)
	}
}

func TestTrackerDetailsWithoutAKeyOrAConnection(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(http.ResponseWriter, *http.Request) {})
	ctx := context.Background()

	if _, err := te.save(t, IssueTracker{Prefix: "LNK", URL: "https://x/{id}"}, jiraDC(te.base, "", true)); err != nil {
		t.Fatal(err)
	}

	if d, err := te.service.TrackerDetails(ctx, te.e.root, "LNK-1"); err != nil || d.Supported {
		t.Errorf("a link-only tracker: %+v, %v", d, err)
	}
	if d, err := te.service.TrackerDetails(ctx, te.e.root, "NOPE-1"); err != nil || d.Supported {
		t.Errorf("an unknown prefix: %+v, %v", d, err)
	}

	var got *Error
	if _, err := te.service.TrackerDetails(ctx, te.e.root, "OPS-1"); !errors.As(err, &got) || got.Code != CodeForgeNoAccess {
		t.Errorf("without a key in the vault: %v, want forge_no_access", err)
	}
	if _, err := te.service.TrackerDetails(ctx, te.e.root, "not a key"); !errors.As(err, &got) || got.Code != CodeInvalidArgument {
		t.Errorf("a bad key: %v, want invalid_argument", err)
	}
	if len(te.logged) != 0 {
		t.Errorf("the server was asked without a key: %v", te.logged)
	}
}

func TestSavingTwoTrackersOnOneHostWithDifferentKeysIsRefused(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(http.ResponseWriter, *http.Request) {})
	first, second := jiraDC(te.base, "eerste-sleutel", true), jiraDC(te.base, "tweede-sleutel", true)
	second.Prefix = "DEV"

	var got *Error
	if _, err := te.save(t, first, second); !errors.As(err, &got) || got.Code != CodeInvalidArgument || !strings.Contains(got.Detail, "one key per server") {
		t.Fatalf("err = %v, want invalid_argument about one key per server", err)
	}
	if te.vault.Get(te.host) != "" {
		t.Error("a refused save changed the vault")
	}

	// Dezelfde sleutel twee keer, of een regel zonder nieuwe sleutel, mag wel.
	prefixes := func(list []IssueTracker) string {
		var out []string
		for _, tracker := range list {
			out = append(out, tracker.Prefix)
		}

		return strings.Join(out, ",")
	}

	// Dezelfde sleutel twee keer: beide regels worden bewaard.
	second.Key = "eerste-sleutel"
	saved, err := te.save(t, first, second)
	if err != nil || prefixes(saved) != "OPS,DEV" || te.vault.Get(te.host) != "eerste-sleutel" {
		t.Fatalf("the same key twice: %q, %v, vault %q", prefixes(saved), err, te.vault.Get(te.host))
	}
	links, err := te.service.Links(context.Background(), te.e.root)
	if err != nil || prefixes(links.Trackers) != "OPS,DEV" || !links.Trackers[1].HasKey {
		t.Errorf("stored trackers = %q, %v (both rows must stay)", prefixes(links.Trackers), err)
	}

	// Dezelfde host zonder nieuwe sleutel, en een bestaande regel die ongewijzigd blijft.
	second.Key = ""
	saved, err = te.save(t, first, second)
	if err != nil || prefixes(saved) != "OPS,DEV" || te.vault.Get(te.host) != "eerste-sleutel" {
		t.Errorf("a row without a new key: %q, %v, vault %q", prefixes(saved), err, te.vault.Get(te.host))
	}
	first.Key = ""
	saved, err = te.save(t, first, second)
	if err != nil || prefixes(saved) != "OPS,DEV" || !saved[0].HasKey || te.vault.Get(te.host) != "eerste-sleutel" {
		t.Errorf("unchanged rows: %q, %v, vault %q", prefixes(saved), err, te.vault.Get(te.host))
	}
}

// Het eindpunt van Linear is vast. Een Base in de instellingen (met de hand bewerkt, of uit een oudere versie) mag het
// niet vervangen: de sleutel zou naar een andere server gaan.
func TestLinearAlwaysUsesTheFixedEndpoint(t *testing.T) {
	t.Parallel()

	te := newTrackerEnv(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"data":{"issue":{"identifier":"ENG-1","title":"T","state":{"name":"S","type":"started"}}}}`)
	})
	// Zonder testnaad: de service gebruikt dan het echte eindpunt.
	te.forge.trackerBase = ""

	// Via SaveTrackers wordt een Base voor Linear weggehaald.
	saved, err := te.save(t, IssueTracker{Prefix: "ENG", URL: "https://x/{id}", Kind: "linear", Base: te.base + "/graphql", AllowPrivate: true, Key: "lin_api_geheim"})
	if err != nil || len(saved) != 1 || saved[0].Base != "" || saved[0].AllowPrivate {
		t.Fatalf("SaveTrackers = %+v, %v: Base and AllowPrivate mean nothing for Linear", saved, err)
	}

	// Via de instellingen zelf (het bestand is te bewerken) komt een Base er wel in; de koppeling negeert hem.
	store := te.service.store.(*memoryTrackers)
	main, err := te.service.workspace.mainWorktree(context.Background(), te.e.root)
	if err != nil {
		t.Fatal(err)
	}
	store.saved[main][0].Base, store.saved[main][0].AllowPrivate = te.base+"/graphql", true

	// Een transport dat alleen opschrijft waarheen het verzoek ging.
	var asked []string
	te.forge.http = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.String())

		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}, Request: r}, nil
	})}

	_, _ = te.service.TrackerDetails(context.Background(), te.e.root, "ENG-1")
	if len(asked) != 1 || asked[0] != forge.LinearEndpoint || len(te.logged) != 0 {
		t.Fatalf("requests = %v, server saw %v: Linear must always go to %s", asked, te.logged, forge.LinearEndpoint)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
