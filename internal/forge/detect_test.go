package forge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// memory is een Memory in het geheugen, voor tests.
type memory struct {
	mu    sync.Mutex
	kinds map[string]string
	fail  bool
}

func (m *memory) ForgeKind(host string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.kinds[host], nil
}

func (m *memory) SetForgeKind(host, kind string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.fail {
		return errors.New("schijf vol")
	}
	if m.kinds == nil {
		m.kinds = map[string]string{}
	}
	m.kinds[host] = kind

	return nil
}

// server is een httptest-server die op de drie vragen antwoordt zoals een forge, en telt hoe vaak
// hij gevraagd wordt.
func server(t *testing.T, routes map[string]http.HandlerFunc) (Remote, *atomic.Int32) {
	t.Helper()

	var calls atomic.Int32
	mux := http.NewServeMux()
	for path, handler := range routes {
		mux.HandleFunc(path, handler)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	return remoteFor(t, srv.URL, "team/app"), &calls
}

func remoteFor(t *testing.T, base, path string) Remote {
	t.Helper()

	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}

	return Remote{Scheme: parsed.Scheme, Host: parsed.Hostname(), Port: parsed.Port(), Path: path}
}

func json200(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func TestDetectKnownHostsWithoutAsking(t *testing.T) {
	d := &Detector{HTTP: &http.Client{Transport: failingTransport{}}}

	for raw, want := range map[string]Kind{
		"git@github.com:iemand/app.git":          GitHub,
		"https://gitlab.com/groep/sub/app.git":   GitLab,
		"https://codeberg.org/iemand/app.git":    Forgejo,
		"git@bitbucket.org:team/app.git":         Bitbucket,
		"https://dev.azure.com/o/p/_git/app":     Azure,
		"git@ssh.dev.azure.com:v3/o/p/app":       Azure,
		"https://team.visualstudio.com/p/_git/a": Azure,
	} {
		remote, _ := ParseRemote(raw)
		if got := d.Detect(context.Background(), remote); got != want {
			t.Errorf("Detect(%q) = %q, want %q", raw, got, want)
		}
	}
}

// failingTransport laat elke vraag mislukken: een test die hem gebruikt, mag niets vragen.
type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("geen netwerk in deze test")
}

func TestDetectAsksAnUnknownServerOnce(t *testing.T) {
	tests := []struct {
		name   string
		routes map[string]http.HandlerFunc
		want   Kind
	}{
		{"forgejo", map[string]http.HandlerFunc{"/api/v1/version": json200(`{"version":"11.0.1+gitea-1.22.0"}`)}, Forgejo},
		{"gitea", map[string]http.HandlerFunc{"/api/v1/version": json200(`{"version":"1.24.2"}`)}, Forgejo},
		{"gitlab met login", map[string]http.HandlerFunc{"/api/v4/version": json200(`{"version":"18.5.0-ee","revision":"abc"}`)}, GitLab},
		{"gitlab zonder login", map[string]http.HandlerFunc{"/api/v4/version": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"401 Unauthorized"}`))
		}}, GitLab},
		{"github enterprise", map[string]http.HandlerFunc{"/api/v3/meta": json200(`{"verifiable_password_authentication":false,"installed_version":"3.17.0"}`)}, GitHub},
		{"github enterprise in private mode", map[string]http.HandlerFunc{"/api/v3/meta": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-GitHub-Enterprise-Version", "3.17.0")
			w.WriteHeader(http.StatusUnauthorized)
		}}, GitHub},
		// Een server die op alles hetzelfde antwoordt, of een gewone webserver: geen forge.
		{"geen forge", map[string]http.HandlerFunc{"/": func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "<html>niet gevonden</html>", http.StatusNotFound)
		}}, None},
		{"lege versie", map[string]http.HandlerFunc{"/api/v1/version": json200(`{"version":""}`)}, None},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			remote, calls := server(t, tt.routes)
			mem := &memory{}
			d := &Detector{Memory: mem}

			if got := d.Detect(context.Background(), remote); got != tt.want {
				t.Fatalf("Detect = %q, want %q", got, tt.want)
			}
			if mem.kinds[remote.WebHost()] != string(tt.want) {
				t.Errorf("onthouden: %q", mem.kinds)
			}
			asked := calls.Load()

			// Daarna uit het geheugen, ook in een nieuwe sessie.
			if got := (&Detector{Memory: mem}).Detect(context.Background(), remote); got != tt.want || calls.Load() != asked {
				t.Errorf("tweede keer = %q, %d vragen (was %d)", got, calls.Load(), asked)
			}
		})
	}
}

func TestDetectRemembersFailuresOnlyForAWhile(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	mem := &memory{}
	d := &Detector{Memory: mem, HTTP: &http.Client{Transport: failingTransport{}}, now: func() time.Time { return now }}
	remote := Remote{Scheme: "https", Host: "git.example.invalid", Path: "team/app"}

	if got := d.Detect(context.Background(), remote); got != Unknown {
		t.Fatalf("Detect zonder verbinding = %q", got)
	}
	if len(mem.kinds) != 0 {
		t.Errorf("geen antwoord werd onthouden: %q", mem.kinds)
	}

	// Binnen de wachttijd vraagt hij het niet opnieuw; daarna wel.
	var calls atomic.Int32
	d.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return failingTransport{}.RoundTrip(r)
	})}
	d.Detect(context.Background(), remote)
	if calls.Load() != 0 {
		t.Errorf("binnen de wachttijd %d vragen", calls.Load())
	}
	now = now.Add(retryProbe + time.Second)
	d.Detect(context.Background(), remote)
	if calls.Load() != 3 {
		t.Errorf("na de wachttijd %d vragen, want 3", calls.Load())
	}
}

func TestDetectKeepsTheAnswerWhenSavingFails(t *testing.T) {
	remote, calls := server(t, map[string]http.HandlerFunc{"/api/v1/version": json200(`{"version":"1.24.2"}`)})
	d := &Detector{Memory: &memory{fail: true}}

	if got := d.Detect(context.Background(), remote); got != Forgejo {
		t.Fatalf("Detect = %q", got)
	}
	asked := calls.Load()
	if got := d.Detect(context.Background(), remote); got != Forgejo || calls.Load() != asked {
		t.Errorf("tweede keer = %q met %d vragen (was %d)", got, calls.Load(), asked)
	}
}

func TestDetectAsksOnceForConcurrentCallers(t *testing.T) {
	release := make(chan struct{})
	var versions atomic.Int32
	remote, _ := server(t, map[string]http.HandlerFunc{"/api/v1/version": func(w http.ResponseWriter, _ *http.Request) {
		versions.Add(1)
		<-release
		json200(`{"version":"1.24.2"}`)(w, nil)
	}})
	d := &Detector{Memory: &memory{}}

	var wg sync.WaitGroup
	results := make([]Kind, 5)
	for i := range results {
		wg.Go(func() { results[i] = d.Detect(context.Background(), remote) })
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	for i, got := range results {
		if got != Forgejo {
			t.Errorf("aanroep %d = %q", i, got)
		}
	}
	if versions.Load() != 1 {
		t.Errorf("de server kreeg de vraag %d keer", versions.Load())
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
