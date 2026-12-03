package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type writerEnv struct {
	*reproEnv
	writer *ReproWriterService
}

// newWriterEnv maakt een rij van 6 commits waarvan bug.txt er vanaf commit 4 in staat.
func newWriterEnv(t *testing.T) *writerEnv {
	t.Helper()

	e := &writerEnv{reproEnv: newReproEnv(t, 6, 4)}
	e.writer = NewReproWriterService(e.workspace, e.service, e.statuses, e.queue, e.repro)

	return e
}

func (e *writerEnv) start(symptom string) (StartedTask, error) {
	return e.writer.Start(context.Background(), e.root, symptom, "", e.hashes[1])
}

func TestReproWriterReturnsTheScriptTheAgentWrote(t *testing.T) {
	t.Parallel()

	e := newWriterEnv(t)
	started, err := e.start("the export has empty lines")
	if err != nil {
		t.Fatal(err)
	}

	// Een wegwerp-worktree op een eigen branch, met de opdracht erbij.
	if !strings.HasPrefix(started.Name, "repro-") || filepath.Base(started.Paths[0]) != started.Name {
		t.Fatalf("started = %+v", started)
	}
	for _, want := range []string{"the export has empty lines", e.hashes[len(e.hashes)-1][:7], e.hashes[1][:7], ReproScriptFile} {
		if !strings.Contains(started.Task, want) {
			t.Errorf("de opdracht mist %q: %s", want, started.Task)
		}
	}
	if state, _ := e.writer.State(context.Background(), e.root); state.Phase != ReproWriterRunning || state.Bad != e.hashes[len(e.hashes)-1] || state.Good != e.hashes[1] {
		t.Fatalf("State = %+v", state)
	}

	// Een done-melding van de schrijver komt niet in de merge-wachtrij.
	if !e.writer.agents.owns(started.Paths[0]) {
		t.Error("de worktree van de schrijver is niet van de service")
	}
	if !e.queue.skip(started.Paths[0]) {
		t.Error("de wachtrij slaat de schrijver niet over")
	}

	script := "test ! -f bug.txt\n"
	if err := os.WriteFile(filepath.Join(started.Paths[0], ReproScriptFile), []byte(strings.ReplaceAll(script, "\n", "\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := e.writer.Finish(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if state.Phase != ReproWriterFinished || state.Result == nil || state.Result.Script != script || state.Result.Problem != "" {
		t.Fatalf("Finish = %+v", state)
	}

	// Opgeruimd: de worktree en zijn branch zijn weg.
	if fileExists(started.Paths[0]) {
		t.Errorf("de worktree staat er nog: %s", started.Paths[0])
	}
	if branches := e.out("branch", "--list", "agent/repro-*"); strings.TrimSpace(branches) != "" {
		t.Errorf("branch staat er nog: %s", branches)
	}

	// Het script is alleen tekst: het draait pas via Run, na bevestiging, en dan op slecht en goed.
	if err := e.run(state.Result.Script, e.hashes[len(e.hashes)-1], e.hashes[1], false); err != nil {
		t.Fatal(err)
	}
	if status := e.wait(); status.Phase != ReproFound || status.Culprit == nil || status.Culprit.Hash != e.hashes[4] {
		t.Fatalf("zoektocht = %+v", status)
	}
}

func TestReproWriterReportsWhyThereIsNoScript(t *testing.T) {
	t.Parallel()

	tests := map[string]func(t *testing.T, worktree string){
		"missing": func(*testing.T, string) {},
		"empty": func(t *testing.T, worktree string) {
			t.Helper()
			writeIn(t, worktree, ReproScriptFile, " \n")
		},
		"binary": func(t *testing.T, worktree string) {
			t.Helper()
			writeIn(t, worktree, ReproScriptFile, "exit 1\x00")
		},
		"too long": func(t *testing.T, worktree string) {
			t.Helper()
			writeIn(t, worktree, ReproScriptFile, strings.Repeat("x", maxReproScript+1))
		},
		"directory": func(t *testing.T, worktree string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Join(worktree, ReproScriptFile), 0o750); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, prepare := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			e := newWriterEnv(t)
			started, err := e.start("it breaks")
			if err != nil {
				t.Fatal(err)
			}
			prepare(t, started.Paths[0])

			state, err := e.writer.Finish(context.Background(), e.root)
			if err != nil {
				t.Fatal(err)
			}
			if state.Phase != ReproWriterFinished || state.Result == nil || state.Result.Script != "" || state.Result.Problem == "" {
				t.Fatalf("Finish = %+v", state)
			}
		})
	}
}

func TestReproWriterFinishesWhenTheAgentReportsDone(t *testing.T) {
	t.Parallel()

	e := newWriterEnv(t)
	started, err := e.start("it breaks")
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, started.Paths[0], ReproScriptFile, "exit 1\n")
	e.statuses.set(started.Paths[0], AgentDone, "checks the bug file")

	deadline := time.Now().Add(30 * time.Second)
	for {
		state, _ := e.writer.State(context.Background(), e.root)
		if state.Phase == ReproWriterFinished {
			if state.Result == nil || state.Result.Script != "exit 1\n" || state.Result.Report != "checks the bug file" {
				t.Fatalf("State = %+v", state)
			}

			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("de schrijver werd niet afgerond: %+v", state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestReproWriterRefusesBadInput(t *testing.T) {
	t.Parallel()

	e := newWriterEnv(t)
	ctx := context.Background()
	for name, call := range map[string]func() error{
		"no symptom":       func() error { _, err := e.writer.Start(ctx, e.root, "  ", "", e.hashes[1]); return err },
		"no good commit":   func() error { _, err := e.writer.Start(ctx, e.root, "x", "", ""); return err },
		"same commit":      func() error { _, err := e.writer.Start(ctx, e.root, "x", e.hashes[2], e.hashes[2]); return err },
		"good is newer":    func() error { _, err := e.writer.Start(ctx, e.root, "x", e.hashes[1], e.hashes[4]); return err },
		"unknown revision": func() error { _, err := e.writer.Start(ctx, e.root, "x", "", "no-such-rev"); return err },
		"too long": func() error {
			_, err := e.writer.Start(ctx, e.root, strings.Repeat("x", maxSymptom+1), "", e.hashes[1])
			return err
		},
	} {
		if err := call(); err == nil {
			t.Errorf("%s: geen fout", name)
		}
	}
	if state, _ := e.writer.State(ctx, e.root); state.Phase != ReproWriterIdle {
		t.Errorf("State = %+v", state)
	}
}

func TestReproWriterAllowsOneAgentPerRepositoryAndDiscards(t *testing.T) {
	t.Parallel()

	e := newWriterEnv(t)
	started, err := e.start("it breaks")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.start("it breaks again"); err == nil {
		t.Error("een tweede agent werd toegelaten")
	}
	if err := e.writer.Discard(context.Background(), e.root); err != nil {
		t.Fatal(err)
	}
	if fileExists(started.Paths[0]) {
		t.Errorf("de worktree staat er nog: %s", started.Paths[0])
	}
	if state, _ := e.writer.State(context.Background(), e.root); state.Phase != ReproWriterIdle {
		t.Errorf("State = %+v", state)
	}
	if _, err := e.writer.Finish(context.Background(), e.root); err == nil {
		t.Error("Finish zonder agent gaf geen fout")
	}
	if _, err := e.start("it breaks"); err != nil {
		t.Errorf("opnieuw starten na wissen: %v", err)
	}
}
