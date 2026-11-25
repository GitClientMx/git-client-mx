package services

import (
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/desktop"
	"git-client-mx/internal/settings"
)

// De wachtrij met echte WSL, alleen op verzoek: zet GIT_CLIENT_MX_WSL_TEST op een geïnstalleerde
// distributie, zoals Ubuntu-24.04, en draai op Windows
//
//	go test -run InRealWSL ./internal/services
//
// De gewone tests hebben geen WSL nodig (wsl_test.go en wsl_script_test.go).
func realWSL(t *testing.T) (*queueEnv, string) {
	t.Helper()

	distro := os.Getenv("GIT_CLIENT_MX_WSL_TEST")
	if distro == "" {
		t.Skip("zet GIT_CLIENT_MX_WSL_TEST=<distributie> om met echte WSL te testen")
	}
	q := newQueueEnv(t, func(_ context.Context, _, command string, _ io.Writer) (int, error) {
		t.Errorf("de shell van de app draaide %q", command)

		return 1, nil
	})
	UseWSL(q.queue, desktop.RunWSL)
	if err := q.queue.SetTestEnvironment(context.Background(), q.root, settings.TestEnvironment{WSL: true, Distro: distro}); err != nil {
		t.Fatal(err)
	}

	return q, distro
}

// inWSL draait een los commando in de distributie, voor de controle van de test.
func inWSL(distro, script string) string {
	out, _ := exec.CommandContext(context.Background(), wslExe(), "--distribution", distro, "--exec", "sh", "-c", script).CombinedOutput() //nolint:errcheck // De uitvoer zegt het.

	return string(out)
}

func wslExe() string {
	return os.Getenv("SystemRoot") + `\System32\wsl.exe`
}

func TestMergeQueueInRealWSL(t *testing.T) {
	q, _ := realWSL(t)
	ctx := context.Background()
	// Zoals Git for Windows standaard: CRLF bij het uitchecken. In WSL hoort het toch LF te zijn.
	runIn(t, q.root, "config", "core.autocrlf", "true")
	one := q.create("one")
	q.commitIn(one, "b.sh", "echo uit-b\n")

	command := `test "$GIT_CONFIG_GLOBAL" = /dev/null && test "$CI" = true && sh b.sh && ! grep -q "$(printf '\r')" b.sh && ` +
		`case "$PWD" in /mnt/*) echo in-wsl;; esac && ! git rev-parse --git-dir 2>/dev/null && echo "a  b"`
	if err := q.queue.SetTestCommand(ctx, q.root, command); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	item := itemOf(t, q.waitFor("klaar of gefaald", func(l MergeQueueList) bool {
		return itemState("one", QueueReady)(l) || itemState("one", QueueFailed)(l)
	}), "one")
	if test := item.Test; item.State != QueueReady || test == nil || !test.WSL ||
		!strings.Contains(test.Output, "uit-b") || !strings.Contains(test.Output, "in-wsl") || !strings.Contains(test.Output, "a  b") {
		t.Errorf("item = %s, %q; Test = %+v", item.State, item.Error, item.Test)
	}
}

func TestMergeQueueCancelStopsTheTestsInRealWSL(t *testing.T) {
	q, distro := realWSL(t)
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "b.txt", "b\n")
	// Het patroon 973[1] vindt niet de sh die pgrep start: diens commandoregel bevat "973[1]".
	t.Cleanup(func() { inWSL(distro, `pkill -f "sleep 973[1]"`) })

	if err := q.queue.SetTestCommand(ctx, q.root, "sleep 9731 & sleep 9731"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	running := func() bool { return strings.Contains(inWSL(distro, `pgrep -f "sleep 973[1]" || true`), "\n") }
	deadline := time.Now().Add(30 * time.Second)
	for !running() {
		if time.Now().After(deadline) {
			t.Fatal("het testcommando startte niet in WSL")
		}
		time.Sleep(200 * time.Millisecond)
	}

	// Uit de rij halen breekt de test af; dan stopt ook wat in WSL draait.
	if err := q.queue.Remove(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for running() {
		if time.Now().After(deadline) {
			t.Fatal("na afbreken draait het testcommando nog in WSL")
		}
		time.Sleep(200 * time.Millisecond)
	}
}
