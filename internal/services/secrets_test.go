package services

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Verzonnen sleutels, met de vorm van een echte.
const (
	secretToken = "ghp_Q8vL2mXz7RtK4nBw9YcD3hFa6JsE1uPo5GxT"
	secretAWS   = "AKIAJ3KQ7WMZ5VN2XB4R"
)

type fakeSecretStore struct {
	mu   sync.Mutex
	keys map[string][]string
}

func (f *fakeSecretStore) SecretDismissals(repository string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.keys[repository]), nil
}

func (f *fakeSecretStore) SetSecretDismissals(repository string, keys []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.keys == nil {
		f.keys = map[string][]string{}
	}
	f.keys[repository] = slices.Clone(keys)

	return nil
}

func TestSecretScanFindsStagedSecretsOnly(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.write("new.go", "package x\n\nvar token = \""+secretToken+"\"\n")
	e.write("loose.go", "var key = \""+secretAWS+"\"\n")
	e.write(".env", "DB_HOST=localhost\n")
	e.git("add", "new.go", ".env")

	service := NewSecretService(e.workspace, &fakeSecretStore{})
	scan, err := service.Scan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	if len(scan.Findings) != 2 {
		t.Fatalf("vondsten = %+v, want er twee (het ongestagede bestand telt niet)", scan.Findings)
	}
	byPath := map[string]SecretFinding{}
	for _, f := range scan.Findings {
		byPath[f.Path] = f
	}
	if f := byPath["new.go"]; f.Line != 3 || f.Masked != "ghp_••••" || !f.Searchable || f.Low {
		t.Errorf("vondst in new.go = %+v", f)
	}
	if f := byPath[".env"]; f.Line != 0 || f.Searchable {
		t.Errorf("vondst in .env = %+v", f)
	}
	for _, f := range scan.Findings {
		if strings.Contains(f.Masked, secretToken[6:]) || strings.Contains(f.Kind, secretToken[6:]) {
			t.Errorf("de waarde lekt in %+v", f)
		}
	}
}

func TestSecretDismissIsPerLineAndRestorable(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.write("new.go", "var token = \""+secretToken+"\"\n")
	e.git("add", "new.go")

	service := NewSecretService(e.workspace, &fakeSecretStore{})
	ctx := context.Background()

	scan, err := service.Scan(ctx, e.root)
	if err != nil || len(scan.Findings) != 1 {
		t.Fatalf("scan = %+v, %v", scan, err)
	}

	if err := service.Dismiss(ctx, e.root, []string{scan.Findings[0].Key}); err != nil {
		t.Fatal(err)
	}
	scan, _ = service.Scan(ctx, e.root)
	if len(scan.Findings) != 0 || scan.Dismissed != 1 {
		t.Errorf("na Dismiss = %+v", scan)
	}

	// Een andere regel met een geheim blijft gemeld.
	e.write("other.go", "var key = \""+secretAWS+"\"\n")
	e.git("add", "other.go")
	scan, _ = service.Scan(ctx, e.root)
	if len(scan.Findings) != 1 || scan.Findings[0].Path != "other.go" {
		t.Errorf("andere regel = %+v", scan)
	}

	if err := service.RestoreDismissed(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	scan, _ = service.Scan(ctx, e.root)
	if len(scan.Findings) != 2 || scan.Dismissed != 0 {
		t.Errorf("na Restore = %+v", scan)
	}
}

func TestSecretFindInHistory(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.commit("old.go", "var token = \""+secretToken+"\"\n")
	e.write("new.go", "var again = \""+secretToken+"\"\n")
	e.git("add", "new.go")

	service := NewSecretService(e.workspace, &fakeSecretStore{})
	ctx := context.Background()
	scan, err := service.Scan(ctx, e.root)
	if err != nil || len(scan.Findings) != 1 {
		t.Fatalf("scan = %+v, %v", scan, err)
	}

	history, err := service.FindInHistory(ctx, e.root, scan.Findings[0].Key)
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Commits) != 1 || history.Commits[0].Hash == "" || history.Truncated {
		t.Errorf("historie = %+v", history)
	}

	// De zoekwaarde is een geheim: ze hoort niet in het commandolog te staan.
	for _, entry := range e.workspace.git.Commands().Entries() {
		if strings.Contains(entry.Command, secretToken) {
			t.Errorf("het commandolog bevat de waarde: %q", entry.Command)
		}
	}

	_, err = service.FindInHistory(ctx, e.root, "bestaat-niet")
	assertCode(t, err, CodeNotFound)
}

func TestSecretScanNeedsAnOpenRepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	_, err := NewSecretService(e.workspace, &fakeSecretStore{}).Scan(context.Background(), e.root+"-niet-open")
	assertCode(t, err, CodeNotOpen)
}
