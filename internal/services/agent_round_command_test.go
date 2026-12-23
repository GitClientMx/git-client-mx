package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// withWSL geeft de wachtrij van r fake als wsl.exe, met een vast voorvoegsel voor de paden in WSL.
func (r *turnEnv) withWSL(fake *fakeWSL) {
	UseWSL(r.queue, fake.run)
	r.queue.wslDir = func(dir string) (string, error) { return "/mnt/test" + filepath.ToSlash(dir), nil }
}

func TestRoundOwnCommandGoesBeforeTheTouchedTestsAndTheQueue(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	commitFiles(t, r.root, map[string]string{"go.mod": "module x\n", "pkg/a.go": "package pkg\n", "pkg/a_test.go": "package pkg\n"})
	one := r.create("one")
	r.writeIn(one, filepath.Join("pkg", "a.go"), "package pkg\n// beter\n")
	if err := r.tests.SetTestCommand(r.root, "make check"); err != nil {
		t.Fatal(err)
	}

	if err := r.rounds.SetRoundTestCommand(ctx, r.root, "  make rounds  ", false, ""); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)
	got := r.roundsOf(one)
	if len(got) != 1 || got[0].Command != "make rounds" || got[0].Related || got[0].WSL || got[0].State != RoundPassed {
		t.Fatalf("rondes = %+v, want the own command, not related, on this computer", got)
	}

	// Leegmaken: weer de geraakte tests.
	if err := r.rounds.SetRoundTestCommand(ctx, r.root, "", true, "Debian"); err != nil {
		t.Fatal(err)
	}
	if setup, err := r.rounds.RoundTestCommand(ctx, r.root); err != nil || setup.Command != "" || setup.WSL || setup.Distro != "" {
		t.Fatalf("RoundTestCommand na leegmaken = %+v, %v", setup, err)
	}
	r.rounds.start(one, true)
	if got = r.roundsOf(one); got[0].Command != "go test ./pkg" || !got[0].Related {
		t.Fatalf("ronde = %+v, want the touched tests again", got[0])
	}
}

func TestRoundOwnCommandKeepsTheInstalledPackages(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	one := r.create("one")
	if err := r.rounds.SetRoundTestCommand(context.Background(), r.root, "npm ci && npm test", false, ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(one, "node_modules"), 0o700); err != nil {
		t.Fatal(err)
	}

	r.rounds.start(one, true)
	if got := r.roundsOf(one); len(got) != 1 || got[0].Command != "npm test" {
		t.Fatalf("rondes = %+v, want the tests without npm ci", got)
	}
}

func TestRoundOwnCommandRunsInWSLInTheWorktreeItself(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	r.rounds.cmd = true
	fake := &fakeWSL{list: utf16le("Ubuntu-24.04\r\n")}
	r.withWSL(fake)
	one := r.create("one")
	command := "CI=1 npm test"
	fake.during = func(_ context.Context, args []string, out io.Writer) (int, error) {
		want := []string{"--distribution", "Ubuntu-24.04", "--exec", "sh", "-c", wslScript, "git-client-mx", "/mnt/test" + filepath.ToSlash(one), one, command}
		if !reflect.DeepEqual(args, want) {
			t.Errorf("wsl.exe kreeg %q, want %q", args, want)
		}
		_, _ = io.WriteString(out, "uit wsl\n")

		return 0, nil
	}

	// Een Linux-commando op deze computer start niet: cmd.exe kent NAAM=waarde niet.
	if err := r.rounds.SetRoundTestCommand(context.Background(), r.root, command, false, ""); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)
	if got := r.roundsOf(one); got[0].State != RoundNotStarted || !strings.Contains(got[0].Problem, "cmd.exe") {
		t.Fatalf("ronde = %+v, want not started in cmd.exe", got[0])
	}

	// In WSL wel.
	if err := r.rounds.SetRoundTestCommand(context.Background(), r.root, command, true, "Ubuntu-24.04"); err != nil {
		t.Fatal(err)
	}
	r.rounds.start(one, true)
	got := r.roundsOf(one)
	if got[0].State != RoundPassed || !got[0].WSL || got[0].Distro != "Ubuntu-24.04" || !strings.Contains(got[0].Output, "uit wsl") {
		t.Fatalf("ronde = %+v, want passed in WSL", got[0])
	}
	if fake.ran() != 1 || len(r.commands) != 0 {
		t.Errorf("wsl.exe %d keer, shell van de app %q; want only WSL", fake.ran(), r.commands)
	}
	// Bij het teruglezen blijft hij gestart: in WSL is NAAM=waarde geen probleem.
	if got = r.roundsOf(one); got[0].State != RoundPassed {
		t.Errorf("teruggelezen ronde = %+v", got[0])
	}
}

func TestRoundOwnCommandSaysWhenWSLIsMissing(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	fake := &fakeWSL{list: utf16le("Debian\r\n")}
	r.withWSL(fake)
	one := r.create("one")
	if err := r.rounds.SetRoundTestCommand(context.Background(), r.root, "npm test", true, "Ubuntu-24.04"); err != nil {
		t.Fatal(err)
	}

	r.rounds.start(one, true)
	got := r.roundsOf(one)
	if got[0].State != RoundNotStarted || !strings.Contains(got[0].Problem, "Ubuntu-24.04") || fake.ran() != 0 || len(r.commands) != 0 {
		t.Fatalf("ronde = %+v, wsl %d, shell %q; want not started and nothing run", got[0], fake.ran(), r.commands)
	}
}

func TestRoundWithoutOwnCommandNeverFollowsTheQueueIntoWSL(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()
	fake := &fakeWSL{list: utf16le("Ubuntu-24.04\r\n")}
	r.withWSL(fake)
	one := r.create("one")
	r.writeIn(one, "readme.txt", "geen code\n")
	if err := r.queue.SetTestCommand(ctx, r.root, "npm ci && npm test"); err != nil {
		t.Fatal(err)
	}
	if err := r.queue.SetTestEnvironment(ctx, r.root, settings.TestEnvironment{WSL: true}); err != nil {
		t.Fatal(err)
	}

	setup, err := r.rounds.RoundTestCommand(ctx, r.root)
	if err != nil {
		t.Fatal(err)
	}
	if want := (RoundTestSetup{QueueCommand: "npm ci && npm test", QueueWSL: true, WSLSupported: true}); setup != want {
		t.Errorf("RoundTestCommand = %+v, want %+v", setup, want)
	}

	r.rounds.start(one, true)
	got := r.roundsOf(one)
	if got[0].WSL || fake.ran() != 0 || len(r.commands) != 1 {
		t.Fatalf("ronde = %+v, wsl %d, shell %q; want the queue command on this computer", got[0], fake.ran(), r.commands)
	}
}

func TestRoundOwnCommandInWSLStopsOnANewPrompt(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	fake := &fakeWSL{list: utf16le("Ubuntu-24.04\r\n")}
	r.withWSL(fake)
	one := r.create("one")
	running := make(chan struct{})
	fake.during = func(ctx context.Context, _ []string, _ io.Writer) (int, error) {
		close(running)
		<-ctx.Done()

		return -1, ctx.Err()
	}
	if err := r.rounds.SetRoundTestCommand(context.Background(), r.root, "npm test", true, ""); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		r.rounds.start(one, true)
		close(done)
	}()
	<-running
	r.rounds.stop(one)
	<-done

	if got := r.roundsOf(one); got[0].State != RoundStopped || !got[0].WSL {
		t.Fatalf("ronde = %+v, want stopped", got[0])
	}
}

func TestSetRoundTestCommandChecksLikeTheQueue(t *testing.T) {
	t.Parallel()

	r := newTurnEnv(t)
	ctx := context.Background()

	assertCode(t, r.rounds.SetRoundTestCommand(ctx, r.root, strings.Repeat("a", MaxTestCommand+1), false, ""), CodeInvalidArgument)
	assertCode(t, r.rounds.SetRoundTestCommand(ctx, r.root, "npm test\nrm -rf /", false, ""), CodeInvalidArgument)
	// Zonder WSL in de app kan het niet; op deze computer wel.
	assertCode(t, r.rounds.SetRoundTestCommand(ctx, r.root, "npm test", true, ""), CodeUnsupported)
	if setup, _ := r.rounds.RoundTestCommand(ctx, r.root); setup.WSLSupported || setup.Command != "" {
		t.Errorf("RoundTestCommand = %+v, want no WSL and nothing stored", setup)
	}

	r.withWSL(&fakeWSL{})
	for _, distro := range []string{"-d", "Ubuntu 24.04", "a;b", strings.Repeat("a", maxDistroName+1)} {
		assertCode(t, r.rounds.SetRoundTestCommand(ctx, r.root, "npm test", true, distro), CodeInvalidArgument)
	}
	// Een distributie zonder WSL telt niet.
	if err := r.rounds.SetRoundTestCommand(ctx, r.root, "npm test", false, "Debian"); err != nil {
		t.Fatal(err)
	}
	if setup, _ := r.rounds.RoundTestCommand(ctx, r.root); setup.Command != "npm test" || setup.WSL || setup.Distro != "" {
		t.Errorf("RoundTestCommand = %+v", setup)
	}
}
