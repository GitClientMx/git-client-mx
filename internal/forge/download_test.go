package forge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// twoServers geeft een API-server die de log doorstuurt en een opslagserver die hem geeft, allebei met TLS (het token gaat
// alleen over https). De opslagserver onthoudt welke Authorization hij zag.
func twoServers(t *testing.T, redirect func(storage string) string) (*httptest.Server, *string, *sync.Mutex) {
	t.Helper()

	var (
		mu   sync.Mutex
		seen = "niet gevraagd"
	)
	storage := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = r.Header.Get("Authorization")
		mu.Unlock()
		_, _ = w.Write([]byte("step 1\nFAIL: TestThing\n"))
	}))
	t.Cleanup(storage.Close)

	apiServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/iemand/app/commits/" + sha + "/check-runs":
			_, _ = w.Write([]byte(`{"check_runs":[{"id":42,"name":"test","status":"completed","conclusion":"failure","app":{"slug":"github-actions"},"output":{"title":"Failed","summary":"exit 1"}}]}`))
		case "/repos/iemand/app/actions/jobs/42/logs":
			http.Redirect(w, r, redirect(storage.URL), http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(apiServer.Close)

	return apiServer, &seen, &mu
}

func TestGitHubFailedJobFollowsTheLogToSignedStorageWithoutTheToken(t *testing.T) {
	t.Parallel()

	apiServer, seen, mu := twoServers(t, func(storage string) string { return storage + "/job-logs.txt?sig=abc" })
	adapter := &GitHubAdapter{
		Client: &Client{HTTP: apiServer.Client(), Token: "geheim", UserAgent: "git-client-mx-test"},
		API:    apiServer.URL, Owner: "iemand", Repo: "app",
	}

	got, err := adapter.FailedJob(context.Background(), sha)
	if err != nil || got.Log != "step 1\nFAIL: TestThing\n" {
		t.Fatalf("FailedJob = %+v, %v, want the log from the storage host", got, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if *seen != "" {
		t.Errorf("the storage host saw Authorization %q, want none", *seen)
	}
}

func TestOtherRequestsStillRefuseARedirectToAnotherHost(t *testing.T) {
	t.Parallel()

	apiServer, _, _ := twoServers(t, func(storage string) string { return storage + "/x" })
	client := &Client{HTTP: apiServer.Client(), Token: "geheim", UserAgent: "git-client-mx-test"}

	_, err := client.getText(context.Background(), apiServer.URL+"/repos/iemand/app/actions/jobs/42/logs", textHeader)
	if !errors.Is(err, errRedirect) {
		t.Errorf("getText error = %v, want errRedirect", err)
	}
}

func TestDownloadRefusesARedirectToAnotherScheme(t *testing.T) {
	t.Parallel()

	apiServer, _, _ := twoServers(t, func(string) string { return "http://example.invalid/log" })
	client := &Client{HTTP: apiServer.Client(), Token: "geheim", UserAgent: "git-client-mx-test"}

	_, err := client.getDownload(context.Background(), apiServer.URL+"/repos/iemand/app/actions/jobs/42/logs", textHeader)
	if !errors.Is(err, errRedirect) {
		t.Errorf("getDownload error = %v, want errRedirect", err)
	}
}

func TestDownloadRefusesARedirectToAnotherPrivateHost(t *testing.T) {
	t.Parallel()

	// De API staat op 127.0.0.1; de opslag is hetzelfde adres onder een andere naam: ook privé, maar niet dezelfde host.
	apiServer, _, _ := twoServers(t, func(storage string) string { return strings.Replace(storage, "127.0.0.1", "localhost", 1) + "/x" })
	client := &Client{HTTP: apiServer.Client(), Token: "geheim", UserAgent: "git-client-mx-test"}

	_, err := client.getDownload(context.Background(), apiServer.URL+"/repos/iemand/app/actions/jobs/42/logs", textHeader)
	if !errors.Is(err, errRedirect) {
		t.Errorf("getDownload error = %v, want errRedirect", err)
	}
}

func TestDownloadRedirectKeepsOnlyAcceptAndUserAgent(t *testing.T) {
	t.Parallel()

	first, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://api.example/logs", http.NoBody)
	next, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://storage.example/log?sig=abc", http.NoBody)
	for name, value := range map[string]string{
		"Authorization": "Bearer geheim", "Cookie": "sessie=geheim", "X-Api-Token": "geheim", "Proxy-Authorization": "geheim",
		"Accept": "text/plain", "User-Agent": "git-client-mx-test",
	} {
		next.Header.Set(name, value)
	}

	if err := downloadClient(nil).CheckRedirect(next, []*http.Request{first}); err != nil {
		t.Fatal(err)
	}

	if len(next.Header) != 2 || next.Header.Get("Accept") != "text/plain" || next.Header.Get("User-Agent") != "git-client-mx-test" {
		t.Errorf("headers na de redirect = %v, want alleen Accept en User-Agent", next.Header)
	}
}

func TestDownloadKeepsACheckRedirectTheCallerChose(t *testing.T) {
	t.Parallel()

	chosen := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if got := downloadClient(chosen); got != chosen {
		t.Error("downloadClient replaced the CheckRedirect of the caller")
	}
}

func TestSigningKeyErrorNamesTheMissingTokenScope(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-OAuth-Scopes", "delete_repo, repo, workflow")
		w.Header().Set("X-Accepted-OAuth-Scopes", "admin:ssh_signing_key, write:ssh_signing_key")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}))
	t.Cleanup(server.Close)
	adapter := &GitHubAdapter{
		Client: &Client{HTTP: server.Client(), Token: "geheim", UserAgent: "git-client-mx-test"},
		API:    server.URL, Owner: "iemand", Repo: "app",
	}

	err := adapter.AddSigningKey(context.Background(), "titel", "ssh-ed25519 AAAA")
	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Status != http.StatusNotFound ||
		!strings.Contains(rejected.Message, "lacks the scope admin:ssh_signing_key or write:ssh_signing_key") ||
		!strings.Contains(rejected.Message, "Not Found") {
		t.Errorf("AddSigningKey error = %v, want a message that names the missing scope", err)
	}
}

func TestANotFoundWithTheRightScopeKeepsItsMessage(t *testing.T) {
	t.Parallel()

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-OAuth-Scopes", "repo")
		w.Header().Set("X-Accepted-OAuth-Scopes", "repo")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}))
	t.Cleanup(server.Close)
	adapter := &GitHubAdapter{
		Client: &Client{HTTP: server.Client(), Token: "geheim", UserAgent: "git-client-mx-test"},
		API:    server.URL, Owner: "iemand", Repo: "app",
	}

	err := adapter.AddSigningKey(context.Background(), "titel", "ssh-ed25519 AAAA")
	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Message != "Not Found" {
		t.Errorf("AddSigningKey error = %v, want the plain Not Found", err)
	}
}

// CheckRedirect ziet alleen IP-adressen en "localhost"; een naam die naar een privé-adres wijst, moet de dial zelf weigeren,
// behalve de host van het eerste verzoek (een forge op het eigen netwerk).
func TestDownloadDialRefusesAForeignNameThatResolvesToAPrivateAddress(t *testing.T) {
	t.Parallel()

	transport, ok := downloadClient(&http.Client{Transport: &http.Transport{}}).Transport.(*http.Transport)
	if !ok {
		t.Fatal("the download client has no *http.Transport")
	}

	// "localhost" staat hier voor een naam van de aanvaller die naar 127.0.0.1 wijst.
	foreign := context.WithValue(context.Background(), downloadKey{}, "forge.example")
	if _, err := transport.DialContext(foreign, "tcp", "localhost:1"); !errors.Is(err, errPrivateAddress) {
		t.Errorf("dial to a foreign name that resolves to loopback = %v, want errPrivateAddress", err)
	}

	// De eigen host mag privé zijn: de verbinding wordt geprobeerd (poort 1 is dicht), en geweigerd door het systeem, niet door ons.
	own := context.WithValue(context.Background(), downloadKey{}, "localhost")
	if _, err := transport.DialContext(own, "tcp", "localhost:1"); errors.Is(err, errPrivateAddress) {
		t.Errorf("dial to the host of the first request was refused as private: %v", err)
	}
}
