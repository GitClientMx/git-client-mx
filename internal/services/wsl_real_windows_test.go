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

// inWSL draait een los commando in de distributie, voor de controle van de test; args zijn $1 en
// verder.
func inWSL(distro, script string, args ...string) string {
	argv := append([]string{"--distribution", distro, "--exec", "sh", "-c", script, "git-client-mx"}, args...)
	out, _ := exec.CommandContext(context.Background(), wslExe(), argv...).CombinedOutput() //nolint:errcheck // De uitvoer zegt het.

	return string(out)
}

func wslExe() string {
	return os.Getenv("SystemRoot") + `\System32\wsl.exe`
}

func TestMergeQueueInRealWSL(t *testing.T) {
	q, distro := realWSL(t)
	ctx := context.Background()
	// Zoals Git for Windows standaard: CRLF bij het uitchecken. In WSL hoort het toch LF te zijn.
	runIn(t, q.root, "config", "core.autocrlf", "true")
	one := q.create("one")
	q.commitIn(one, "b.sh", "echo uit-b\n")

	// Het commando draait in Linux, in een kopie op het Linux-bestandssysteem en niet op /mnt/c.
	command := `test "$GIT_CONFIG_GLOBAL" = /dev/null && test "$CI" = true && sh b.sh && ! grep -q "$(printf '\r')" b.sh && ` +
		`test "$(uname -s)" = Linux && case "$PWD" in /mnt/*) ;; */git-client-mx/trials/*) echo in-copy;; esac && ` +
		`printf 'pwd=%s\n' "$PWD" && ! git rev-parse --git-dir 2>/dev/null && echo "a  b"`
	if err := q.queue.SetTestCommand(ctx, q.root, command); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	item := itemOf(t, q.waitFor("klaar of gefaald", func(l MergeQueueList) bool {
		return itemState("one", QueueReady)(l) || itemState("one", QueueFailed)(l)
	}), "one")
	test := item.Test
	if item.State != QueueReady || test == nil || !test.WSL ||
		!strings.Contains(test.Output, "uit-b") || !strings.Contains(test.Output, "in-copy") || !strings.Contains(test.Output, "a  b") {
		t.Fatalf("item = %s, %q; Test = %+v", item.State, item.Error, item.Test)
	}
	// De kopie blijft na afloop staan (de blijvende proef-worktree, A3), zodat de volgende ronde hem
	// bijwerkt in plaats van opnieuw te kopiëren.
	_, rest, _ := strings.Cut(test.Output, "pwd=")
	pwd, _, _ := strings.Cut(rest, "\n")
	if got := inWSL(distro, `test -e "$1" && echo staat-er-nog || echo weg`+"\n", pwd); !strings.Contains(got, "staat-er-nog") || !strings.Contains(pwd, "/persist-") {
		t.Errorf("de blijvende kopie %s: %s", pwd, got)
	}
	t.Cleanup(func() { inWSL(distro, `rm -rf -- "$1"`, pwd) })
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
