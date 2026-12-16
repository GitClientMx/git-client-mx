package mcp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"git-client-mx/internal/services"
)

// queueCommands geeft voor elke repository hetzelfde testcommando.
type queueCommands struct {
	mu      sync.Mutex
	command string
}

func (q *queueCommands) TestCommand(string) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.command, nil
}

func (q *queueCommands) SetTestCommand(_, command string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.command = command

	return nil
}

func TestGetQueueFeedback(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	ctx := context.Background()
	x := filepath.Join(r.dir, ".claude", "worktrees", "x")
	y := filepath.Join(r.dir, ".claude", "worktrees", "y")
	r.git("worktree", "add", "--quiet", "-b", "agent/x", x)
	r.git("worktree", "add", "--quiet", "-b", "agent/y", y)
	if err := os.WriteFile(filepath.Join(x, "x.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn := func(dir string, args ...string) {
		if out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	gitIn(x, "add", "x.txt")
	gitIn(x, "commit", "--quiet", "-m", "x")

	// Een wachtrij met een testcommando dat faalt; de tool hoort bij dezelfde AgentStatuses als
	// report_status, zodat done de branch in de rij zet.
	commands := &queueCommands{command: "echo broken-test && exit 3"}
	worktrees := services.NewWorktreeService(r.workspace, nil, nil, nil, r.statuses)
	events := &recordingNotifier{}
	queue := services.NewMergeQueue(r.workspace, worktrees, r.statuses, commands, nil, nil, events)
	r.tools = NewTools(r.app, Services{
		Agents:    services.NewAgentReporter(r.workspace, r.statuses),
		Worktrees: worktrees,
		Queue:     services.NewAgentQueue(queue),
	})
	quoted := func(s string) string {
		b, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}
	feedback := func(worktree string) string {
		t.Helper()

		return r.ok("get_queue_feedback", `{"worktree":`+quoted(worktree)+`}`)
	}
	// waitFor vraagt het tot de tekst want bevat. Elke vraag start een handvol git-processen;
	// daarom vraagt waitFor pas opnieuw na een nieuw event (de wachtrij meldt elke verandering) of
	// na een seconde, en niet zo vaak als hij kan. Dat laatste maakte de tests die tegelijk lopen
	// op Windows merkbaar trager.
	waitFor := func(worktree, want string) string {
		t.Helper()

		deadline := time.Now().Add(30 * time.Second)
		for {
			// Eerst tellen: een event tijdens de vraag geeft dan meteen een nieuwe vraag.
			seen := events.count()
			text := feedback(worktree)
			if strings.Contains(text, want) {
				return text
			}
			if time.Now().After(deadline) {
				t.Fatalf("get_queue_feedback zegt nog geen %q: %s", want, text)
			}
			events.waitForMore(seen, time.Second)
		}
	}

	// Ook zonder gekozen repository in de app, zoals report_status.
	r.app.state.Root = ""
	if text := feedback(x); !strings.Contains(text, "not in the merge queue") || !strings.Contains(text, "report_status") {
		t.Errorf("voor done: %s", text)
	}

	// Done: de wachtrij test, en de agent leest wat er faalde.
	r.ok("report_status", `{"worktree":`+quoted(x)+`,"state":"done"}`)
	text := waitFor(x, "exit code 3")
	for _, want := range []string{
		"Git Client MX merge queue: your branch agent/x needs work (tested as a trial merge into main).",
		"broken-test",
		"report_status with state done",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("get_queue_feedback mist %q:\n%s", want, text)
		}
	}

	// Wie daarna wacht, krijgt de ronde. Wie nog eens wacht zonder te herstellen, krijgt de tekst opnieuw: de wachtrij kan haar
	// eerder alleen naar zijn terminal gestuurd hebben, waar hij haar midden in een beurt nog niet las.
	wait := `{"worktree":` + quoted(x) + `,"timeout_seconds":5}`
	if text := r.ok("wait_for_queue_event", wait); !strings.Contains(text, "broken-test") || !strings.Contains(text, "Repair round 1") {
		t.Errorf("wait_for_queue_event: %s", text)
	}
	if text := r.ok("wait_for_queue_event", wait); !strings.Contains(text, "already passed on to you") || !strings.Contains(text, "broken-test") {
		t.Errorf("wait_for_queue_event, opnieuw: %s", text)
	}

	// Gerepareerd: geslaagd, niets te doen.
	if err := queue.SetTestCommand(ctx, r.dir, "exit 0"); err != nil {
		t.Fatal(err)
	}
	if text := waitFor(filepath.Join(x, "sub"), "passed the merge queue"); !strings.Contains(text, "nothing for you to fix") {
		t.Errorf("x na de reparatie: %s", text)
	}

	// Een andere worktree staat er niet in.
	if text := feedback(y); !strings.Contains(text, "not in the merge queue") {
		t.Errorf("y: %s", text)
	}

	// Geslaagd, maar met een overgeslagen test (roadmap 21): de agent hoort het, en mag kiezen.
	if err := os.WriteFile(filepath.Join(y, "y_test.go"), []byte("package y\n\nfunc TestY(t *testing.T) {\n\tt.Skip(\"later\")\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitIn(y, "add", "y_test.go")
	gitIn(y, "commit", "--quiet", "-m", "y")
	r.ok("report_status", `{"worktree":`+quoted(y)+`,"state":"done"}`)
	text = waitFor(y, "passed the merge queue")
	for _, want := range []string{"The queue did find something", "- y_test.go:4, skipped test: t.Skip(\"later\")"} {
		if !strings.Contains(text, want) {
			t.Errorf("y met een smell mist %q:\n%s", want, text)
		}
	}

	for name, args := range map[string]string{
		"relatief":        `{"worktree":"src"}`,
		"elders":          `{"worktree":` + quoted(t.TempDir()) + `}`,
		"onbekend veld":   `{"worktree":` + quoted(x) + `,"branch":"main"}`,
		"zonder worktree": `{}`,
	} {
		if text, failed := r.call("get_queue_feedback", args); !failed {
			t.Errorf("%s: get_queue_feedback lukte: %s", name, text)
		}
	}

	// Zonder wachtrij is de tool er niet.
	if NewTools(r.app, Services{}).Has("get_queue_feedback") {
		t.Error("get_queue_feedback zonder wachtrij")
	}
}
