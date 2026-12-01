//go:build unix

package queuetest

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// De sloten van scripts/queue-remote.sh (QUEUE_SLOTS): twee runs naast elkaar voor de merge-trein van de queue ("Test ahead"). Het echte script, met de
// nepversie van docker uit remote_test.go. De sloten zijn een flock; zonder flock slaan deze tests over.

// result is wat één script teruggaf.
type result struct {
	output string
	calls  []string
	err    error
}

func needFlock(t *testing.T) {
	t.Helper()

	if _, err := exec.LookPath("flock"); err != nil {
		t.Skip("flock ontbreekt: de sloten van het script hebben het nodig")
	}
}

// start laat r.run in de achtergrond lopen en zet de uitkomst in *into als group klaar is.
func start(group *sync.WaitGroup, r *remote, into *result, extraEnv ...string) {
	group.Add(1)
	go func() {
		defer group.Done()

		output, calls, err := r.run(extraEnv...)
		*into = result{output: output, calls: calls, err: err}
	}()
}

// runLine is de aanroep van docker run in calls.
func runLine(t *testing.T, calls []string) string {
	t.Helper()

	for _, call := range dockerCalls(calls) {
		if strings.Contains(call, " run --rm -i ") {
			return call
		}
	}
	t.Fatalf("geen run in de aanroepen: %q", calls)

	return ""
}

// valueAfter is het woord achter flag in line.
func valueAfter(line, flag string) string {
	fields := strings.Fields(line)
	for i, field := range fields {
		if field == flag && i+1 < len(fields) {
			return fields[i+1]
		}
	}

	return ""
}

// Twee runs naast elkaar: elk een eigen slot met een eigen containernaam en work-volume, en samen niet meer dan het budget. Anders brak de tweede de eerste af
// en deelden ze een node_modules.
func TestTwoSlotsRunSideBySideWithTheirOwnNamesAndHalfTheBudget(t *testing.T) {
	t.Parallel()
	needFlock(t)

	shared := "XDG_CACHE_HOME=" + t.TempDir()
	var group sync.WaitGroup
	results := make([]result, 2)
	for i := range results {
		start(&group, newRemote(t), &results[i], shared, "QUEUE_SLOTS=2", "QT_RUN_SLEEP=2")
	}
	group.Wait()

	names, volumes := map[string]bool{}, map[string]bool{}
	cpus, memory := 0.0, 0
	for _, r := range results {
		if r.err != nil || len(localCalls(r.calls)) != 0 {
			t.Fatalf("een run faalde of draaide lokaal: %v\n%s\n%q", r.err, r.output, r.calls)
		}
		line := runLine(t, r.calls)
		names[valueAfter(line, "--name")] = true
		for _, field := range strings.Fields(line) {
			if strings.HasSuffix(field, ":/work") {
				volumes[strings.TrimSuffix(field, ":/work")] = true
			}
		}

		count, err := strconv.ParseFloat(valueAfter(line, "--cpus"), 64)
		if err != nil {
			t.Fatalf("--cpus: %v in %s", err, line)
		}
		cpus += count
		megabytes, err := strconv.Atoi(strings.TrimSuffix(valueAfter(line, "--memory"), "m"))
		if err != nil {
			t.Fatalf("--memory: %v in %s", err, line)
		}
		memory += megabytes
		if valueAfter(line, "--memory-swap") != valueAfter(line, "--memory") {
			t.Errorf("het geheugen heeft swap: %s", line)
		}
	}

	if !names["git-client-mx-queue"] || !names["git-client-mx-queue-s1"] || len(names) != 2 {
		t.Errorf("namen van de containers: %v", names)
	}
	// Het eerste slot houdt het volume van een run zonder slots (warm), het tweede heeft het eigen.
	if !volumes["git-client-mx-queue-work"] || !volumes["git-client-mx-queue-work-s1"] || len(volumes) != 2 {
		t.Errorf("work-volumes: %v", volumes)
	}
	if cpus > 8 || memory > 10*1024 {
		t.Errorf("samen %.2f kernen en %d MB, meer dan het budget van 8 kernen en 10 GB", cpus, memory)
	}
}

// Meer runs dan slots: de extra wacht op een vrij slot, en geen lopende run wordt afgebroken. Na de wachttijd valt hij terug op lokaal, met de reden.
func TestARunWaitsForAFreeSlotAndThenFallsBackToLocal(t *testing.T) {
	t.Parallel()
	needFlock(t)

	shared := "XDG_CACHE_HOME=" + t.TempDir()
	var group sync.WaitGroup
	running := make([]result, 2)
	for i := range running {
		start(&group, newRemote(t), &running[i], shared, "QUEUE_SLOTS=2", "QT_RUN_SLEEP=6")
	}
	time.Sleep(2 * time.Second)

	output, calls, err := newRemote(t).run(shared, "QUEUE_SLOTS=2", "QUEUE_SLOT_WAIT=2", "QUEUE_SLOT_POLL=1")
	group.Wait()

	if err != nil || !strings.Contains(output, "alle 2 slots zijn bezet; wachten") || !strings.Contains(output, "tests lokaal in WSL: alle 2 slots op de thuisserver zijn bezet") {
		t.Errorf("de derde run: %v\n%s", err, output)
	}
	if !ranLocally(calls, "go test") || hasCall(dockerCalls(calls), " run --rm -i ") {
		t.Errorf("de derde run hoort lokaal te draaien en niet op de server: %q", calls)
	}
	for _, r := range running {
		if r.err != nil || len(localCalls(r.calls)) != 0 || !strings.Contains(r.output, "hier draaien de tests") {
			t.Errorf("een lopende run is gestoord: %v\n%s", r.err, r.output)
		}
	}
}

// Zonder QUEUE_SLOTS is er niets veranderd: geen slotbestand, de namen en volumes van altijd.
func TestWithoutSlotsNothingChanges(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	output, calls, err := r.run()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}

	line := runLine(t, calls)
	for _, want := range []string{"--name git-client-mx-queue ", "--cpus 8 ", "--memory 10g ", "-v git-client-mx-queue-work:/work"} {
		if !strings.Contains(line, want) {
			t.Errorf("de run mist %q: %s", want, line)
		}
	}
	if strings.Contains(output, "slot ") {
		t.Errorf("de uitvoer noemt een slot:\n%s", output)
	}
	if locks, _ := filepath.Glob(filepath.Join(r.cache, "git-client-mx", "*.lock")); len(locks) != 0 {
		t.Errorf("slotbestanden zonder slots: %v", locks)
	}
}

// Een budget dat niet te delen is (geen g of m) is een reden om lokaal te draaien, niet om een run met een verkeerde grens te starten.
func TestABudgetThatCannotBeSplitFallsBackToLocal(t *testing.T) {
	t.Parallel()
	needFlock(t)

	output, calls, err := newRemote(t).run("QUEUE_SLOTS=2", "QUEUE_MEMORY=10")
	if err != nil || !strings.Contains(output, "is niet te delen over 2 slots") || !ranLocally(calls, "go test") || hasCall(dockerCalls(calls), " run --rm -i ") {
		t.Errorf("%v\n%s\n%q", err, output, calls)
	}
}

// Draait er naast deze run een andere, dan is de belasting van die van ons: niet wachten tot de server rustig is, het budget is al verdeeld.
func TestItDoesNotWaitForTheLoadOfItsOwnSibling(t *testing.T) {
	t.Parallel()
	needFlock(t)

	output, calls, err := newRemote(t).run("QUEUE_SLOTS=2", "QT_SIBLING_RUNNING=1", "QT_LOAD_HIGH_CALLS=999", "QUEUE_LOAD_WAIT=60", "QUEUE_LOAD_POLL=1")
	if err != nil || strings.Contains(output, "de thuisserver is druk") || len(localCalls(calls)) != 0 {
		t.Errorf("het wachtte op de belasting van de eigen buurman: %v\n%s", err, output)
	}
}
