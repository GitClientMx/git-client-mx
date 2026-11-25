package askpass

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// Als git de test-binary als askpass aanroept, speelt die de client: precies wat de app-binary in
// main doet.
func TestMain(m *testing.M) {
	if ClientMode() {
		os.Exit(RunClient(os.Args[1:], os.Stdout, os.Stderr))
	}

	os.Exit(m.Run())
}

func TestIsSecret(t *testing.T) {
	for _, secret := range []string{"Password for 'https://x@example.com': ", "Enter passphrase for key 'C:/Users/x/.ssh/id_ed25519': "} {
		if !IsSecret(secret) {
			t.Errorf("IsSecret(%q) = false", secret)
		}
	}
	for _, open := range []string{"Username for 'https://example.com': ", "Are you sure you want to continue connecting (yes/no/[fingerprint])? "} {
		if IsSecret(open) {
			t.Errorf("IsSecret(%q) = true", open)
		}
	}
}

// Echte git vraagt via de test-binary om gebruikersnaam en wachtwoord, en krijgt de antwoorden van
// de server.
func TestGitAsksThroughServer(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	var mu sync.Mutex
	var asked []Request
	server, err := Start(func(_ context.Context, req Request) (string, bool) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, req)
		if req.Secret {
			return "geheim", true
		}

		return "ann", true
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close() //nolint:errcheck

	out := credentialFill(t, server, os.Args[0])

	if !strings.Contains(out, "username=ann") || !strings.Contains(out, "password=geheim") {
		t.Errorf("git credential fill = %q", out)
	}
	if len(asked) != 2 || asked[0].Secret || !asked[1].Secret {
		t.Errorf("vragen = %+v", asked)
	}
}

func TestCancelStopsGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	server, err := Start(func(context.Context, Request) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close() //nolint:errcheck

	cmd := gitCredential(t, server, os.Args[0])
	if err := cmd.Run(); err == nil {
		t.Error("git hoort te falen als de gebruiker annuleert")
	}
}

func TestWrongTokenGetsNoAnswer(t *testing.T) {
	server, err := Start(func(context.Context, Request) (string, bool) { return "geheim", true })
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close() //nolint:errcheck

	if _, _, err := ask(server.listener.Addr().String(), "verkeerd", "Password: "); err == nil {
		t.Error("een verkeerd token hoort geen antwoord te krijgen")
	}
	if _, _, err := ask("example.com:80", "x", "Password: "); err == nil {
		t.Error("alleen 127.0.0.1 hoort toegestaan te zijn")
	}
}

// Met GIT_CLIENT_MX_ASKPASS_EXE kan de echte app-binary als client getest worden; standaard is
// dat de test-binary.
func TestAppBinaryAsClient(t *testing.T) {
	exe := os.Getenv("GIT_CLIENT_MX_ASKPASS_EXE")
	if exe == "" {
		t.Skip("zet GIT_CLIENT_MX_ASKPASS_EXE op bin/git-client-mx.exe om de app-binary te testen")
	}

	server, err := Start(func(_ context.Context, req Request) (string, bool) {
		if req.Secret {
			return "uit-de-app", true
		}

		return "ann", true
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close() //nolint:errcheck

	if out := credentialFill(t, server, exe); !strings.Contains(out, "password=uit-de-app") {
		t.Errorf("git credential fill = %q", out)
	}
}

func credentialFill(t *testing.T, server *Server, exe string) string {
	t.Helper()

	cmd := gitCredential(t, server, exe)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git credential fill: %v\n%s", err, stderr.String())
	}

	return stdout.String()
}

// gitCredential laat git zonder credential-helper om gebruikersnaam en wachtwoord vragen.
func gitCredential(t *testing.T, server *Server, exe string) *exec.Cmd {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", "credential", "fill")
	cmd.Stdin = strings.NewReader("protocol=https\nhost=example.invalid\n\n")
	// Een eigen map: git credential fill heeft geen repository nodig, en in de pakketmap zou git
	// omhoog zoeken naar de checkout. Die kan een worktree zijn waarvan .git naar een pad wijst dat
	// deze git niet kent (de proef-checkouts van de merge-wachtrij, gemaakt met Windows-git).
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+filepath.Join(t.TempDir(), "gitconfig"),
		"GIT_TERMINAL_PROMPT=0",
	)
	cmd.Env = append(cmd.Env, server.Env(exe)...)

	return cmd
}
