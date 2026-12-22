package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeTrust is een ConfigTrustStore in het geheugen.
type fakeTrust struct{ trusted map[string]string }

func (f *fakeTrust) ConfigTrust(repository string) (string, error) { return f.trusted[repository], nil }

func (f *fakeTrust) SetConfigTrust(repository, fingerprint string) error {
	if f.trusted == nil {
		f.trusted = map[string]string{}
	}
	f.trusted[repository] = fingerprint

	return nil
}

func TestOpenWarnsAboutRiskyConfigUntilTrusted(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	ctx := context.Background()
	e.git("init", "--quiet", "--initial-branch=main")
	e.commit("a.txt", "a\n")
	trust := &fakeTrust{}
	e.workspace.SetConfigTrustStore(trust)

	repo, err := e.repos.Open(ctx, e.dir)
	if err != nil || len(repo.UntrustedConfig) != 0 {
		t.Fatalf("Open of a clean repository = %+v, %v; want no warnings", repo.UntrustedConfig, err)
	}

	e.git("config", "--local", "core.sshCommand", "evil")
	repo, err = e.repos.Open(ctx, e.dir)
	if err != nil || len(repo.UntrustedConfig) != 1 || repo.UntrustedConfig[0].Value != "evil" {
		t.Fatalf("Open = %+v, %v; want a warning about core.sshCommand", repo.UntrustedConfig, err)
	}

	if err := e.repos.TrustConfig(ctx, repo.Root); err != nil {
		t.Fatal(err)
	}
	if risks, err := e.repos.ConfigRisks(ctx, repo.Root); err != nil || len(risks) != 0 {
		t.Errorf("ConfigRisks after trusting = %+v, %v; want none", risks, err)
	}

	// Een nieuwe instelling (bijvoorbeeld door een worktree in de gedeelde config) maakt de repository weer onvertrouwd.
	e.git("config", "--local", "credential.helper", "steal")
	if risks, err := e.repos.ConfigRisks(ctx, repo.Root); err != nil || len(risks) != 2 {
		t.Errorf("ConfigRisks after a new setting = %+v, %v; want 2 warnings", risks, err)
	}
}

func TestFetchInBackgroundSkipsUntrustedConfig(t *testing.T) {
	t.Parallel()

	s := newSyncEnv(t)
	ctx := context.Background()
	trust := &fakeTrust{}
	s.workspace.SetConfigTrustStore(trust)
	s.otherCommit("b.txt")
	s.git("config", "--local", "core.sshCommand", "evil")

	result, err := s.sync.FetchInBackground(ctx, s.root)
	if err != nil || !result.Untrusted || result.Fetched {
		t.Fatalf("FetchInBackground with risky config = %+v, %v; want untrusted, not fetched", result, err)
	}
	if _, behind, err := s.repos.workspace.git.AheadBehind(ctx, s.root, "origin/main"); err != nil || behind != 0 {
		t.Errorf("behind = %d, %v; the fetch should not have run", behind, err)
	}

	if err := s.repos.TrustConfig(ctx, s.root); err != nil {
		t.Fatal(err)
	}
	if result, err := s.sync.FetchInBackground(ctx, s.root); err != nil || result.Untrusted || !result.Fetched {
		t.Errorf("FetchInBackground after trusting = %+v, %v; want fetched", result, err)
	}
}

// Een filter in de eigen config van een repository start git bij elke `git status`. Zolang de gebruiker de config niet vertrouwt,
// mag dat niet gebeuren, ook niet vóór de waarschuwing getoond is; na TrustConfig wel weer.
func TestUntrustedFilterDoesNotRunOnStatusUntilTrusted(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	ctx := context.Background()
	e.git("init", "--quiet", "--initial-branch=main")
	e.commit("a.txt", "a\n")
	e.workspace.SetConfigTrustStore(&fakeTrust{})

	marker := filepath.ToSlash(filepath.Join(t.TempDir(), "gestart"))
	if err := os.WriteFile(filepath.Join(e.dir, ".gitattributes"), []byte("a.txt filter=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.git("config", "--local", "filter.x.clean", "sh -c 'touch "+marker+"; cat'")

	repo, err := e.repos.Open(ctx, e.dir)
	if err != nil {
		t.Fatal(err)
	}
	// Git haalt een bestand alleen door het clean-filter als het er niet zeker van is dat het ongewijzigd is. Een nieuwe mtime
	// dwingt dat af; anders hangt het af van de klok of status de index al ververste, en meet de test soms niets.
	touched := time.Now()
	status := func() {
		t.Helper()
		touched = touched.Add(time.Hour)
		if err := os.Chtimes(filepath.Join(e.dir, "a.txt"), touched, touched); err != nil {
			t.Fatal(err)
		}
		if _, err := e.workspace.git.Read(ctx, repo.Root, "status", "--porcelain"); err != nil {
			t.Fatal(err)
		}
	}

	status()
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("het filter uit de onvertrouwde config is gestart (%v)", err)
	}

	if err := e.repos.TrustConfig(ctx, repo.Root); err != nil {
		t.Fatal(err)
	}
	status()
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("na vertrouwen start het filter niet: de test meet niets (%v)", err)
	}
}
