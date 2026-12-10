package services

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// movingRepo is een repository waarvan origin een kale repository op deze computer is, en waarvoor
// https://new.example/me/app.git bij een andere kale repository uitkomt.
func movingRepo(t *testing.T) (e *env, service *ForgeService, newHost string) {
	t.Helper()

	e = openRepo(t)
	e.commit("a.txt", "1")

	old := filepath.Join(t.TempDir(), "app.git")
	newHost = filepath.Join(t.TempDir(), "app.git")
	for _, bare := range []string{old, newHost} {
		e.git("init", "--bare", "-q", bare)
	}
	e.git("remote", "add", "origin", old)
	e.git("push", "-q", "origin", "main")
	e.git("config", "url."+newHost+".insteadOf", "https://new.example/me/app.git")
	// Geen test praat met Azure DevOps: elk adres daar komt op deze computer uit.
	nowhere := t.TempDir()
	for _, prefix := range []string{"https://dev.azure.com/", "git@ssh.dev.azure.com:"} {
		e.git("config", "--add", "url."+nowhere+"/.insteadOf", prefix)
	}

	return e, NewForgeService(e.workspace, ForgeOptions{}), newHost
}

// configured geeft de waarden van een sleutel in de config, zoals ze er staan.
func configured(e *env, key string) string {
	// Zonder de sleutel is de exitcode 1 en is er niets.
	out, _ := git.NewRunner().Read(context.Background(), e.root, "config", "--get-all", key)

	return strings.TrimSpace(string(out))
}

func TestMoveRemoteFetchesTheOldRemoteBeforePushing(t *testing.T) {
	t.Parallel()

	e, service, newHost := movingRepo(t)
	e.commit("b.txt", "2")
	e.git("push", "-q", "origin", "main", "main:collega")
	theirs := e.rev("HEAD")
	// Alsof een collega dit na de laatste fetch pushte: hier is er niets van bekend.
	e.git("reset", "-q", "--hard", "HEAD~1")
	e.git("update-ref", "refs/remotes/origin/main", "HEAD")
	e.git("update-ref", "-d", "refs/remotes/origin/collega")

	result, err := service.MoveRemote(context.Background(), e.root, MoveInput{Remote: "origin", Host: "new.example", Owner: "me", Push: true})
	if err != nil || result.Problem != "" || !result.Switched {
		t.Fatalf("%+v, %v", result, err)
	}

	for _, branch := range []string{"main", "collega"} {
		out, err := git.NewRunner().Read(context.Background(), newHost, "rev-parse", "refs/heads/"+branch)
		if got := strings.TrimSpace(string(out)); err != nil || got != theirs {
			t.Errorf("%s op de nieuwe host = %q, %v; want %q", branch, got, err, theirs)
		}
	}
}

func TestMoveRemoteStopsWhenTheOldRemoteCannotBeFetched(t *testing.T) {
	t.Parallel()

	e, service, _ := movingRepo(t)
	gone := filepath.Join(t.TempDir(), "weg", "app.git")
	e.git("remote", "set-url", "origin", gone)

	result, err := service.MoveRemote(context.Background(), e.root, MoveInput{Remote: "origin", Host: "new.example", Owner: "me", Push: true})
	if err != nil || result.Switched || !strings.Contains(result.Problem, "fetching from origin failed") {
		t.Fatalf("%+v, %v", result, err)
	}
	if got := configured(e, "remote.origin.url"); got != gone {
		t.Errorf("het adres veranderde: %q", got)
	}
}

func TestMoveRemoteWithItsOwnPushAddress(t *testing.T) {
	t.Parallel()

	e, service, _ := movingRepo(t)
	old := configured(e, "remote.origin.url")
	e.git("remote", "set-url", "--add", "--push", "origin", "https://old.example/me/app.git")
	e.git("remote", "set-url", "--add", "--push", "origin", "https://mirror.example/me/app.git")
	both := configured(e, "remote.origin.pushurl")
	input := MoveInput{Remote: "origin", Host: "new.example", Owner: "me"}

	// Zonder het oude adres te houden zouden de push-adressen verdwijnen.
	result, err := service.MoveRemote(context.Background(), e.root, input)
	if err != nil || result.Switched || !strings.Contains(result.Problem, "push address") {
		t.Fatalf("zonder houden: %+v, %v", result, err)
	}
	if got := configured(e, "remote.origin.url"); got != old {
		t.Errorf("het adres veranderde: %q", got)
	}

	input.Keep = "before"
	result, err = service.MoveRemote(context.Background(), e.root, input)
	if err != nil || !result.Switched || result.Problem != "" {
		t.Fatalf("met houden: %+v, %v", result, err)
	}
	if got := configured(e, "remote.origin.pushurl"); got != "" {
		t.Errorf("origin pusht nog naar %q", got)
	}
	if got := configured(e, "remote.before.pushurl"); got != both {
		t.Errorf("before pusht naar %q, want %q", got, both)
	}
}

func TestMoveRemoteToAzure(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		host, project string
		ssh           bool
		want          string
	}{
		{"dev.azure.com/org", "My Project/app", false, "https://dev.azure.com/org/My%20Project/_git/app"},
		{"dev.azure.com/org", "My Project/app", true, "git@ssh.dev.azure.com:v3/org/My%20Project/app"},
		{"team.visualstudio.com", "p/app", false, "https://team.visualstudio.com/p/_git/app"},
		{"team.visualstudio.com", "p/app", true, "git@vs-ssh.visualstudio.com:v3/team/p/app"},
	} {
		if got := addressOn(test.host, test.project, test.ssh); got != test.want {
			t.Errorf("addressOn(%q, %q, %v) = %q, want %q", test.host, test.project, test.ssh, got, test.want)
		}
	}

	e, service, _ := movingRepo(t)
	for host, owner := range map[string]string{"dev.azure.com": "p", "dev.azure.com/org": "p/sub"} {
		_, err := service.MoveRemote(context.Background(), e.root, MoveInput{Remote: "origin", Host: host, Owner: owner})
		if errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s %s: %v", host, owner, err)
		}
	}

	result, err := service.MoveRemote(context.Background(), e.root, MoveInput{Remote: "origin", Host: "dev.azure.com/org", Owner: "My Project"})
	if want := "https://dev.azure.com/org/My%20Project/_git/app"; err != nil || configured(e, "remote.origin.url") != want {
		t.Errorf("%+v, %v", result, err)
	}
}
