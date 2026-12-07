package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/registry"
)

// Het plan verstuurt niets, houdt eigen namen tegen, en daarna gaat alleen wat erin stond de deur uit.
func TestPackageCheckAsksOnlyWhatThePlanListed(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var requests []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.URL.EscapedPath())
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)

	q := newQueueEnv(t, nil)
	q.queue.packages.client = registry.New(registry.Endpoints{NPM: server.URL, NPMDownloads: server.URL})
	// Nooit de echte configuratie van wie de test draait.
	q.queue.packages.user = func(*registry.Config) {}

	q.commit("package.json", `{"dependencies": {"react": "1"}}`)
	one := q.create("one")
	q.commitIn(one, "package.json", `{"dependencies": {"react": "1", "left-pad": "1", "@acme/ui": "1", "@open/kit": "1", "own": "file:../own"}}`)
	// Niet in git, zoals een .npmrc vaak is.
	if err := os.WriteFile(filepath.Join(q.root, ".npmrc"), []byte("@acme:registry=https://npm.acme.example/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	item := itemOf(t, q.waitFor("klaar", itemState("one", QueueReady)), "one")

	if _, err := q.queue.PackageFacts(ctx, one, item.Merge, registry.NPM, "left-pad"); err == nil {
		t.Error("zonder plan mag er niets weg")
	}
	plan, err := q.queue.PackageCheckPlan(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, name := range plan.Names {
		state := "send"
		switch {
		case name.Withheld != "":
			state = "keep"
		case name.Scoped:
			state = "ask"
		}
		got = append(got, name.Name+" "+state+" "+strings.Repeat("host", len(name.Hosts)))
	}
	slices.Sort(got)
	want := []string{"@acme/ui keep ", "@open/kit ask hosthost", "left-pad send hosthost", "own keep "}
	if !slices.Equal(got, want) {
		t.Errorf("plan = %q, want %q", got, want)
	}
	if len(requests) != 0 {
		t.Fatalf("het plan verstuurde %q", requests)
	}

	for _, refused := range []struct{ merge, name string }{{item.Merge, "@acme/ui"}, {item.Merge, "own"}, {item.Merge, "react"}, {"oud", "left-pad"}} {
		if _, err := q.queue.PackageFacts(ctx, one, refused.merge, registry.NPM, refused.name); err == nil {
			t.Errorf("%+v hoort geweigerd te worden", refused)
		}
	}
	if len(requests) != 0 {
		t.Fatalf("geweigerd en toch verstuurd: %q", requests)
	}

	facts, err := q.queue.PackageFacts(ctx, one, plan.Merge, registry.NPM, "left-pad")
	if err != nil || facts.Status != registry.StatusMissing {
		t.Errorf("facts = %+v, %v", facts, err)
	}
	if !slices.Equal(requests, []string{"/left-pad"}) {
		t.Errorf("requests = %q", requests)
	}
}
