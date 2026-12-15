//go:build unix

package queuetest

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// De lokale testlock van scripts/local-lock.sh (docs/PLAN-test-wachtrij.md, fase 1): hoogstens één zware testrun tegelijk op deze machine. De echte scripts, met de
// nepversies uit script_test.go en remote_test.go. De lock is een flock; zonder flock kan deze suite hem niet bewaken en faalt zij, omdat een omgeving zonder
// flock de lock zelf ook niet neemt.

// busyForever is een lock die langer bezet blijft dan elke test duurt: hij gaat los als de test eindigt.
const busyForever = "600"

// slotFile is het slotbestand van plek n van p, zoals scripts/local-lock.sh het kiest.
func slotFile(t *testing.T, p *project, n int) string {
	t.Helper()

	dir := filepath.Join(p.cache, "git-client-mx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	return filepath.Join(dir, "test-local-"+strconv.Itoa(n)+".lock")
}

// holdLock houdt alle plekken van de lokale lock van p vast (twee, de standaard), zoals een andere queue-run op deze machine, tot de test eindigt.
func holdLock(t *testing.T, p *project, seconds string) {
	t.Helper()

	holdSlot(t, p, 0, seconds)
	holdSlot(t, p, 1, seconds)
}

// holdSlot houdt één plek vast.
func holdSlot(t *testing.T, p *project, n int, seconds string) {
	t.Helper()

	if _, err := exec.LookPath("flock"); err != nil {
		t.Fatalf("flock ontbreekt: de lokale testlock heeft het nodig: %v", err)
	}

	holdFile(t, slotFile(t, p, n), seconds)
}

// holdFile houdt de flock op dit bestand vast tot de test eindigt.
func holdFile(t *testing.T, lock, seconds string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
		t.Fatal(err)
	}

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

// holder is een lopende scripts/local-lock-hold.sh: wat scripts/test-linux.sh in WSL start. Hij houdt de lock tot zijn stdin dichtgaat.
type holder struct {
	t     *testing.T
	stdin io.WriteCloser
	lines chan string
	done  chan struct{}
}

// startHolder start local-lock-hold.sh als een Go-run (light, zoals test-linux.sh) met de extra omgeving. De queue-run (heavy) is queue-test.sh zelf.
func startHolder(t *testing.T, p *project, extraEnv ...string) *holder {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "bash", filepath.Join(p.dir, "scripts", "local-lock-hold.sh"), "test", "light")
	cmd.Env = append(ownEnv(), "XDG_CACHE_HOME="+p.cache, "QUEUE_LOCAL_LOCK_POLL=1")
	cmd.Env = append(cmd.Env, extraEnv...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	h := &holder{t: t, stdin: stdin, lines: make(chan string, 64), done: make(chan struct{})}
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			h.lines <- scanner.Text()
		}
		_ = cmd.Wait()
		close(h.done)
	}()
	t.Cleanup(h.release)

	return h
}

// outcome wacht op LOCKED of DENIED en geeft het woord.
func (h *holder) outcome() string {
	h.t.Helper()

	timeout := time.After(30 * time.Second)
	for {
		select {
		case line := <-h.lines:
			if line == "LOCKED" || line == "DENIED" {
				return line
			}
		case <-timeout:
			h.t.Fatal("de houder zei niet LOCKED of DENIED")
		}
	}
}

// release sluit stdin, zoals test-linux.sh dat doet als het stopt, en wacht tot de houder weg is.
func (h *holder) release() {
	_ = h.stdin.Close()
	select {
	case <-h.done:
	case <-time.After(10 * time.Second):
	}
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

// Twee Go-runs naast elkaar, want twee passen samen in het geheugen en zijn samen sneller dan achter elkaar (gemeten 15 dec. 2026). Een derde wacht.
func TestTwoLightRunsShareTheLockAndAThirdWaits(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	first := startHolder(t, p)
	second := startHolder(t, p)

	if got := first.outcome(); got != "LOCKED" {
		t.Fatalf("de eerste kreeg %s", got)
	}
	if got := second.outcome(); got != "LOCKED" {
		t.Fatalf("de tweede kreeg %s: twee light-runs horen naast elkaar te kunnen", got)
	}

	third := startHolder(t, p, "QUEUE_LOCAL_LOCK_WAIT=2")
	if got := third.outcome(); got != "DENIED" {
		t.Fatalf("de derde kreeg %s, terwijl beide plekken bezet zijn", got)
	}
}

// Met een plek is elke run uitsluitend, zoals de eerste versie van de lock.
func TestOneSlotMakesEveryRunExclusive(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	first := startHolder(t, p, "QUEUE_LOCAL_LOCK_SLOTS=1")
	if got := first.outcome(); got != "LOCKED" {
		t.Fatalf("de eerste kreeg %s", got)
	}

	second := startHolder(t, p, "QUEUE_LOCAL_LOCK_SLOTS=1", "QUEUE_LOCAL_LOCK_WAIT=2")
	if got := second.outcome(); got != "DENIED" {
		t.Fatalf("de tweede kreeg %s met één plek", got)
	}
}

// Een queue-run is heavy: hij draait niet naast een Go-run (de frontend past er niet naast), en start zodra die klaar is.
func TestAHeavyRunWaitsForALightRunAndThenRuns(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	light := startHolder(t, p)
	if got := light.outcome(); got != "LOCKED" {
		t.Fatalf("de light-run kreeg %s", got)
	}

	var (
		group  sync.WaitGroup
		output string
		calls  []string
		err    error
	)
	group.Add(1)
	go func() {
		defer group.Done()

		output, calls, err = p.run("QUEUE_LOCAL_LOCK_WAIT=60", "QUEUE_LOCAL_LOCK_POLL=1")
	}()

	time.Sleep(1500 * time.Millisecond)
	light.release()
	group.Wait()

	if err != nil {
		t.Fatalf("de queue-run faalde: %v\n%s", err, output)
	}
	if !strings.Contains(output, "wachten op de lokale testlock (heavy)") {
		t.Fatalf("de queue-run meldde niet dat hij wacht:\n%s", output)
	}
	if !hasCall(calls, callGoTest) {
		t.Fatalf("de tests draaiden niet na het wachten: %q", calls)
	}
}

// En andersom: een light-run draait niet naast een queue-run, die alle plekken heeft.
func TestALightRunWaitsForAHeavyRun(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	holdLock(t, p, busyForever)

	light := startHolder(t, p, "QUEUE_LOCAL_LOCK_WAIT=2")
	if got := light.outcome(); got != "DENIED" {
		t.Fatalf("de light-run kreeg %s naast een queue-run", got)
	}
}

// Een queue-run die wacht op een Go-run mag niet door nieuwe Go-runs worden uitgehongerd: hij houdt plek 0 vast terwijl hij wacht, dus nieuwe light-runs
// moeten de andere plek nemen en daar wachten.
func TestAWaitingHeavyRunKeepsNewLightRunsFromStarvingIt(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	holdSlot(t, p, 1, busyForever)

	var (
		group sync.WaitGroup
		err   error
	)
	group.Add(1)
	go func() {
		defer group.Done()

		_, _, err = p.run("QUEUE_LOCAL_LOCK_WAIT=4", "QUEUE_LOCAL_LOCK_POLL=1")
	}()

	// Zodra de queue-run wacht, heeft hij plek 0: een light-run vindt dan niets vrij (plek 1 is van de houder).
	time.Sleep(1500 * time.Millisecond)
	light := startHolder(t, p, "QUEUE_LOCAL_LOCK_WAIT=1")
	if got := light.outcome(); got != "DENIED" {
		t.Fatalf("de light-run kreeg %s terwijl een queue-run wacht en de andere plek bezet is", got)
	}
	group.Wait()

	if code := exitCode(err); code != 75 {
		t.Fatalf("de queue-run kreeg exitcode %d, verwacht 75: de andere plek bleef bezet", code)
	}
}
