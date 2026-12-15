//go:build unix

package queuetest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// De lokale testlock van scripts/local-lock.sh (docs/PLAN-test-wachtrij.md, fase 1): hoogstens één zware testrun tegelijk op deze machine. De echte scripts, met de
// nepversies uit script_test.go en remote_test.go. De lock is een flock; zonder flock kan deze suite hem niet bewaken en faalt zij, omdat een omgeving zonder
// flock de lock zelf ook niet neemt.

// busyForever is een lock die langer bezet blijft dan elke test duurt: hij gaat los als de test eindigt.
const busyForever = "600"

// holdLock houdt de lokale lock van p vast, zoals een andere testrun op deze machine, tot de test eindigt.
func holdLock(t *testing.T, p *project, seconds string) {
	t.Helper()

	if _, err := exec.LookPath("flock"); err != nil {
		t.Fatalf("flock ontbreekt: de lokale testlock heeft het nodig: %v", err)
	}

	dir := filepath.Join(p.cache, "git-client-mx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "test-local.lock")

	// flock voert zijn commando uit zonder te forken, dus het stoppen van dit proces laat de lock los.
	holder := exec.CommandContext(t.Context(), "flock", lock, "sleep", seconds)
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Wait() })

	// Wachten tot de houder hem echt heeft: een niet-blokkerende poging moet falen.
	for range 100 {
		if exec.CommandContext(t.Context(), "flock", "-n", lock, "true").Run() != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("de houder kreeg de lock niet")
}

// exitCode is de exitcode van een gefaald script, of -1 als het geen exitcode was.
func exitCode(err error) int {
	if exitErr := (*exec.ExitError)(nil); errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}

	return -1
}

func TestAFreeLocalLockDoesNotDelayTheRun(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	output, calls := p.mustRun()

	if strings.Contains(output, "wachten op de lokale testlock") {
		t.Fatalf("er was niets om op te wachten:\n%s", output)
	}
	if !hasCall(calls, callGoTest) {
		t.Fatalf("de tests draaiden niet: %q", calls)
	}
}

// Een tweede run wacht op de eerste, en draait daarna gewoon. Anders deelden twee agents de 4 GB van WSL.
func TestARunWaitsForTheLocalLockAndThenRuns(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	holdLock(t, p, "2")

	started := time.Now()
	output, calls := p.mustRun("QUEUE_LOCAL_LOCK_WAIT=60", "QUEUE_LOCAL_LOCK_POLL=1")

	if !strings.Contains(output, "wachten op de lokale testlock") {
		t.Fatalf("de run meldde niet dat hij wacht:\n%s", output)
	}
	if waited := time.Since(started); waited < time.Second {
		t.Fatalf("de run wachtte maar %s terwijl de lock bezet was", waited)
	}
	if !hasCall(calls, callGoTest) {
		t.Fatalf("de tests draaiden niet na het wachten: %q", calls)
	}
}

// Blijft de lock bezet, dan draait er niets en telt de queue het als rood (75, zoals QUEUE_LOCAL_FALLBACK=0), met de reden in de uitvoer. Geen stille hang.
func TestARunGivesUpWhenTheLocalLockStaysBusy(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	holdLock(t, p, busyForever)

	output, calls, err := p.run("QUEUE_LOCAL_LOCK_WAIT=2", "QUEUE_LOCAL_LOCK_POLL=1")

	if code := exitCode(err); code != 75 {
		t.Fatalf("exitcode %d, verwacht 75:\n%s", code, output)
	}
	if !strings.Contains(output, "GEEN TESTS GEDRAAID") {
		t.Fatalf("de reden ontbreekt in de uitvoer:\n%s", output)
	}
	if len(localCalls(calls)) != 0 {
		t.Fatalf("er draaide toch iets: %q", localCalls(calls))
	}
	if !strings.Contains(p.log(), "exit=75") {
		t.Fatalf("het log noemt de geweigerde run niet:\n%s", p.log())
	}
}

// Op de thuisserver heeft elk slot zijn eigen container en budget, en het cachevolume is voor alle slots hetzelfde: een lock daar zou de slots achter
// elkaar zetten. QUEUE_LOCAL_LOCK=0 is een bewuste keuze.
func TestNoLocalLockOnTheServerOrWhenSwitchedOff(t *testing.T) {
	t.Parallel()

	for name, env := range map[string]string{
		"op de thuisserver":      "QUEUE_WHERE=thuisserver",
		"met QUEUE_LOCAL_LOCK=0": "QUEUE_LOCAL_LOCK=0",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			p := newProject(t)
			holdLock(t, p, busyForever)

			output, calls := p.mustRun(env, "QUEUE_LOCAL_LOCK_WAIT=2", "QUEUE_LOCAL_LOCK_POLL=1")

			if strings.Contains(output, "wachten op de lokale testlock") {
				t.Fatalf("de run wachtte op een lock die hier niet geldt:\n%s", output)
			}
			if !hasCall(calls, callGoTest) {
				t.Fatalf("de tests draaiden niet: %q", calls)
			}
		})
	}
}

// queue-remote.sh gaat lokaal verder met exec; het queue-test.sh waar hij heen gaat mag de lock niet nog eens nemen, anders wacht het script op zichzelf.
func TestTheFallbackTakesTheLocalLockOnceAndDoesNotWaitForItself(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	output, calls, err := r.run("QUEUE_LOCAL=1", "QUEUE_LOCAL_LOCK_WAIT=5", "QUEUE_LOCAL_LOCK_POLL=1")
	if err != nil {
		t.Fatalf("het script faalde: %v\n%s", err, output)
	}

	if strings.Contains(output, "wachten op de lokale testlock") {
		t.Fatalf("het script wachtte op zichzelf:\n%s", output)
	}
	if !ranLocally(calls, callGoTest) {
		t.Fatalf("de tests draaiden niet lokaal: %q", calls)
	}
}

func TestTheFallbackRefusesToRunWhileTheLocalLockIsBusy(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	holdLock(t, r.project, busyForever)

	output, calls, err := r.run("QUEUE_LOCAL=1", "QUEUE_LOCAL_LOCK_WAIT=2", "QUEUE_LOCAL_LOCK_POLL=1")

	if code := exitCode(err); code != 75 {
		t.Fatalf("exitcode %d, verwacht 75:\n%s", code, output)
	}
	if !strings.Contains(output, "GEEN TESTS GEDRAAID") {
		t.Fatalf("de reden ontbreekt in de uitvoer:\n%s", output)
	}
	if len(localCalls(calls)) != 0 {
		t.Fatalf("er draaide toch iets: %q", localCalls(calls))
	}
}

// Een run op de thuisserver is geen lokale run: de lock gaat hem niet aan, ook niet als de laptop bezet is.
func TestARunOnTheServerIgnoresTheLocalLock(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	holdLock(t, r.project, busyForever)

	output, calls, err := r.run("QUEUE_LOCAL_LOCK_WAIT=2", "QUEUE_LOCAL_LOCK_POLL=1")
	if err != nil {
		t.Fatalf("het script faalde: %v\n%s", err, output)
	}

	if strings.Contains(output, "wachten op de lokale testlock") {
		t.Fatalf("een run op de server wachtte op de lokale lock:\n%s", output)
	}
	if !hasCall(calls, " run --rm -i ") {
		t.Fatalf("de run ging niet naar de server: %q", calls)
	}
}
