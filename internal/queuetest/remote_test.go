//go:build unix

package queuetest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// De tests van scripts/queue-remote.sh: het echte script, met een nepversie van docker. Daarmee is elke route na te bootsen (de server weg, de verbinding
// die wegvalt, een test die faalt) zonder een echte server aan te raken. Wat het script wel en niet mag doen op de server, staat hier vast.

// dockerShim is een nepversie van docker (of docker.exe): hij schrijft zijn aanroep op, en gedraagt zich naar de QT_-variabelen.
const dockerShim = `#!/bin/sh
# Eén regel per aanroep, ook als een argument (het script voor in de container) over meerdere regels loopt.
printf 'docker %s\n' "$*" | tr '\n' ' ' >> "$QT_CALLS"
echo >> "$QT_CALLS"
if [ "$1" = "--context" ]; then shift 2; fi
cmd="$1"
shift
case "$cmd" in
  version) exit "${QT_VERSION_EXIT:-0}" ;;
  image) exit "${QT_IMAGE_EXIT:-0}" ;;
  build) cat > "$QT_BUILD_STDIN"; exit "${QT_BUILD_EXIT:-0}" ;;
  rm) exit 0 ;;
  inspect) [ -n "$QT_SIBLING_RUNNING" ] && echo true; exit 0 ;;
  run)
    case "$*" in
      *alpine:3.22*)
        n=$(cat "$QT_LOAD_COUNTER" 2>/dev/null || echo 0)
        echo $((n + 1)) > "$QT_LOAD_COUNTER"
        if [ "$n" -lt "${QT_LOAD_HIGH_CALLS:-0}" ]; then echo "9.00 9.00 9.00 1/1 1"; else echo "0.10 0.10 0.10 1/1 1"; fi
        exit 0 ;;
    esac
    # Zoals de container: eerst de lengte, dan zoveel bytes bron, dan de tekens van leven. Meer dan het eerste wordt niet gelezen.
    read -r size
    head -c "$size" > "$QT_TAR"
    head -n 1 > "$QT_HEARTBEAT"
    sleep "${QT_RUN_SLEEP:-0}"
    case "${QT_RUN:-pass}" in
      pass) echo "==> hier draaien de tests"; echo "QUEUE_TEST_RESULT mode=full key=abc123def456 seconds=5 exit=0"; echo "QUEUE_REMOTE_EXIT=0"; exit 0 ;;
      skip) echo "==> hier draaien de tests"; echo "QUEUE_TEST_RESULT mode=skip key=abc123def456 seconds=2 exit=0"; echo "QUEUE_REMOTE_EXIT=0"; exit 0 ;;
      fail) echo "EEN TEST FAALDE"; echo "QUEUE_TEST_RESULT mode=full key=abc123def456 seconds=5 exit=3"; echo "QUEUE_REMOTE_EXIT=3"; exit 3 ;;
      drop) echo "de verbinding viel weg"; exit 255 ;;
    esac ;;
esac
exit 0
`

// remote is een project met een nepversie van docker, en de paden waarin die zijn gegevens opslaat.
type remote struct {
	*project
	tar, buildStdin, counter, heartbeat string
}

func newRemote(t *testing.T) *remote {
	t.Helper()

	p := newProject(t)
	p.write("bin/docker", dockerShim)

	return &remote{project: p, tar: filepath.Join(p.dir, "sent.tar.gz"), buildStdin: filepath.Join(p.dir, "build.stdin"), counter: filepath.Join(p.dir, "load.count"), heartbeat: filepath.Join(p.dir, "heartbeat")}
}

// run draait scripts/queue-remote.sh, met de nepversie als docker.
func (r *remote) run(extraEnv ...string) (output string, calls []string, err error) {
	r.t.Helper()

	env := append([]string{"QUEUE_DOCKER=docker", "QT_TAR=" + r.tar, "QT_BUILD_STDIN=" + r.buildStdin, "QT_LOAD_COUNTER=" + r.counter, "QT_HEARTBEAT=" + r.heartbeat}, extraEnv...)

	return r.runScript("queue-remote.sh", env...)
}

// dockerCalls zijn de aanroepen van docker, zonder de aanroepen van go en de andere nepversies.
func dockerCalls(calls []string) []string {
	var found []string
	for _, call := range calls {
		if strings.HasPrefix(call, "docker ") {
			found = append(found, call)
		}
	}

	return found
}

// localCalls zijn de aanroepen van de nepversies van go, npm, npx en golangci-lint: wat er lokaal draaide.
func localCalls(calls []string) []string {
	var found []string
	for _, call := range calls {
		for _, program := range []string{"go ", "npm ", "npx ", "golangci-lint "} {
			if strings.HasPrefix(call, program) {
				found = append(found, call)
			}
		}
	}

	return found
}

// ranLocally zegt of er lokaal een aanroep is gedaan die met prefix begint.
func ranLocally(calls []string, prefix string) bool {
	for _, call := range localCalls(calls) {
		if strings.HasPrefix(call, prefix) {
			return true
		}
	}

	return false
}

func hasCall(calls []string, part string) bool {
	for _, call := range calls {
		if strings.Contains(call, part) {
			return true
		}
	}

	return false
}

func (r *remote) sentFiles() []string {
	r.t.Helper()

	out, err := exec.CommandContext(r.t.Context(), "tar", "-tzf", r.tar).CombinedOutput()
	if err != nil {
		r.t.Fatalf("de verstuurde tar is niet te lezen: %v\n%s", err, out)
	}

	return strings.Fields(string(out))
}

func TestARemoteRunSendsTheSourceAndReturnsTheResult(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	output, calls, err := r.run()
	if err != nil {
		t.Fatalf("het script faalde: %v\n%s", err, output)
	}

	// Het draaide op de server: niets lokaal.
	if len(localCalls(calls)) != 0 {
		t.Errorf("een run op de server draaide ook lokaal: %q", calls)
	}
	if !strings.Contains(output, "hier draaien de tests") {
		t.Errorf("de uitvoer van de server komt niet terug:\n%s", output)
	}

	// De bron is gestuurd, zonder wat de server zelf bewaart of niet nodig heeft.
	files := r.sentFiles()
	for _, want := range []string{"./scripts/queue-test.sh", "./frontend/src/app/a.ts", "./frontend/bindings/service.ts", "./internal/services/x.go"} {
		if !contains(files, want) {
			t.Errorf("%s ontbreekt in wat naar de server ging: %q", want, files)
		}
	}
	for _, unwanted := range []string{"node_modules", ".angular", "frontend/dist", ".git/"} {
		for _, file := range files {
			if strings.Contains(file, unwanted) {
				t.Errorf("%s hoort niet naar de server: %s", unwanted, file)
			}
		}
	}

	// Het log van de queue krijgt één regel in dezelfde vorm als bij een lokale run, met waar het draaide.
	log := r.log()
	if !strings.Contains(log, "mode=full") || !strings.Contains(log, "key=abc123def456") || !strings.Contains(log, "exit=0") || !strings.Contains(log, "where=thuisserver") {
		t.Errorf("het log klopt niet:\n%s", log)
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}

	return false
}

// Na de bron blijft de pijp open met een teken van leven: daaraan merkt de container dat er nog iemand op hem wacht. Het script zelf is daarna gewoon klaar.
func TestTheSourceIsFollowedByAHeartbeat(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	output, calls, err := r.run()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}

	if beat, err := os.ReadFile(r.heartbeat); err != nil || string(beat) != ".\n" {
		t.Errorf("geen teken van leven na de bron: %q, %v", beat, err)
	}
	for _, want := range []string{"-e QUEUE_HEARTBEAT_GRACE=60", "kill -KILL -1"} {
		if !hasCall(dockerCalls(calls), want) {
			t.Errorf("de run mist %q: %q", want, calls)
		}
	}
}

// Een test die op de server faalt, is een echte fout: de exitcode komt terug en er is GEEN terugval op lokaal. Anders zou een rode run groen kunnen worden.
func TestAFailingTestOnTheServerIsNeverRetriedLocally(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	output, calls, err := r.run("QT_RUN=fail")

	var exit *exec.ExitError
	if err == nil || !errors.As(err, &exit) || exit.ExitCode() != 3 {
		t.Fatalf("de exitcode van de tests (3) komt niet terug: %v\n%s", err, output)
	}
	if len(localCalls(calls)) != 0 {
		t.Errorf("na een falende test op de server draaide het toch lokaal: %q", calls)
	}
	if !strings.Contains(output, "EEN TEST FAALDE") || !strings.Contains(r.log(), "exit=3") {
		t.Errorf("de fout staat niet in de uitvoer en het log:\n%s\n%s", output, r.log())
	}
}

// Elke reden om niet op de server te draaien, valt terug op lokaal, met de reden in de uitvoer en in het log.
func TestEveryReasonNotToUseTheServerFallsBackToLocal(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		env    []string
		reason string
		// onlyLocal: er mag helemaal niet met de server gepraat zijn.
		onlyLocal bool
	}{
		"QUEUE_LOCAL=1":                {env: []string{"QUEUE_LOCAL=1"}, reason: "QUEUE_LOCAL=1", onlyLocal: true},
		"er is geen docker":            {env: []string{"QUEUE_DOCKER=bestaat-niet-xyz"}, reason: "de thuisserver is niet bereikbaar"},
		"de server is niet bereikbaar": {env: []string{"QT_VERSION_EXIT=1"}, reason: "de thuisserver is niet bereikbaar"},
		"de image is niet te bouwen":   {env: []string{"QT_IMAGE_EXIT=1", "QT_BUILD_EXIT=1"}, reason: "de image bouwen op de thuisserver mislukte"},
		"de verbinding valt weg":       {env: []string{"QT_RUN=drop"}, reason: "de verbinding met de thuisserver viel weg"},
	} {
		r := newRemote(t)
		output, calls, err := r.run(test.env...)
		if err != nil {
			t.Fatalf("%s: de lokale terugval faalde: %v\n%s", name, err, output)
		}

		// De tests draaiden lokaal, volledig, en het log zegt waarom.
		if !ranLocally(calls, "go test") || !ranLocally(calls, "npm ci") {
			t.Errorf("%s: de terugval draaide niet lokaal: %q", name, calls)
		}
		if !strings.Contains(output, "tests lokaal in WSL: "+test.reason) {
			t.Errorf("%s: de reden staat niet in de uitvoer:\n%s", name, output)
		}
		if !strings.Contains(r.log(), "where=local:"+test.reason) {
			t.Errorf("%s: het log noemt de reden niet:\n%s", name, r.log())
		}
		if test.onlyLocal && len(dockerCalls(calls)) != 0 {
			t.Errorf("%s: er is toch met docker gepraat: %q", name, dockerCalls(calls))
		}
	}
}

// De image wordt eenmalig gebouwd, met het Dockerfile uit de repository, onder een tag die bij de inhoud hoort.
func TestTheImageIsBuiltOnceFromTheDockerfile(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	if _, calls, err := r.run("QT_IMAGE_EXIT=1"); err != nil || !hasCall(calls, "docker --context thuisserver build -t git-client-mx-queue:") {
		t.Fatalf("de image werd niet gebouwd: %v\n%q", err, calls)
	}
	got, err := os.ReadFile(r.buildStdin)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("..", "..", "scripts", "queue-remote", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Error("de image is niet uit het Dockerfile van de repository gebouwd")
	}

	// Bestaat de image al, dan wordt hij niet opnieuw gebouwd.
	again := newRemote(t)
	if _, calls, err := again.run(); err != nil || hasCall(calls, " build ") {
		t.Errorf("een bestaande image werd opnieuw gebouwd: %v\n%q", err, calls)
	}
}

// Wat een run op de server wel en niet mag: de grenzen die de server beschermen tegen een run, en geen toegang tot de rest van de machine.
func TestTheContainerIsLimitedAndTouchesOnlyItsOwnVolumes(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	_, calls, err := r.run()
	if err != nil {
		t.Fatal(err)
	}

	var run string
	for _, call := range dockerCalls(calls) {
		if strings.Contains(call, " run --rm -i ") {
			run = call
		}
	}
	if run == "" {
		t.Fatalf("de run staat niet in de aanroepen: %q", calls)
	}

	for _, want := range []string{
		"--name git-client-mx-queue", "--cpus 8", "--memory 10g", "--memory-swap 10g", "--oom-score-adj 500", "--pids-limit 8192",
		"-v git-client-mx-queue-work:/work", "-v git-client-mx-queue-cache:/cache", "-e QUEUE_WHERE=thuisserver",
	} {
		if !strings.Contains(run, want) {
			t.Errorf("de run mist %q:\n%s", want, run)
		}
	}

	// Geen toegang tot de rest van de machine: geen bindmounts, geen privileged, de socket niet, geen hostnetwerk of host-pid.
	// Alleen de opties van docker: wat na de naam van de image komt, is het script dat in de container draait. Hele argumenten, geen delen van een tekst:
	// --pid is een deelstring van de eigen --pids-limit.
	fields := strings.Fields(run)
	for i, argument := range fields {
		if strings.HasPrefix(argument, "git-client-mx-queue:") {
			break
		}

		name, _, _ := strings.Cut(argument, "=")
		switch name {
		case "--privileged", "--network", "--net", "--pid", "--ipc", "--uts", "--cap-add", "--device", "--volumes-from", "--userns", "--security-opt":
			t.Errorf("de run bevat %q, en dat geeft de container meer toegang dan nodig:\n%s", argument, run)
		}
		if strings.Contains(argument, "docker.sock") {
			t.Errorf("de run noemt de socket van de host: %q", argument)
		}

		// Elk volume heeft een naam als bron. Een pad (/, ./ of ~) is een bindmount van de host.
		if argument == "-v" && i+1 < len(fields) {
			source, _, _ := strings.Cut(fields[i+1], ":")
			if source != "git-client-mx-queue-work" && source != "git-client-mx-queue-cache" {
				t.Errorf("een volume met een andere bron dan de twee eigen: %q", fields[i+1])
			}
		}
	}
	if got := strings.Count(run, " -v "); got != 2 {
		t.Errorf("%d volumes, verwacht precies de twee eigen:\n%s", got, run)
	}

	// Een achtergebleven container van een afgebroken run gaat eerst weg, en dat is dezelfde naam als die van de run.
	removed, started := -1, -1
	for i, call := range calls {
		if strings.Contains(call, " rm -f git-client-mx-queue") {
			removed = i
		}
		if strings.Contains(call, " run --rm -i ") {
			started = i
		}
	}
	if removed < 0 || removed > started {
		t.Errorf("de oude container wordt niet vóór de run opgeruimd (rm op %d, run op %d)", removed, started)
	}
}

// Het script wacht op een rustige server, maar niet eindeloos: een druk geworden server houdt de queue niet tegen.
func TestItWaitsForAQuietServerButNotForever(t *testing.T) {
	t.Parallel()

	// Even druk, dan rustig: één keer wachten, dan de run op de server.
	r := newRemote(t)
	output, calls, err := r.run("QT_LOAD_HIGH_CALLS=1", "QUEUE_LOAD_WAIT=60", "QUEUE_LOAD_POLL=1")
	if err != nil || !strings.Contains(output, "de thuisserver is druk") || len(localCalls(calls)) != 0 {
		t.Errorf("wachten en dan op de server: %v\n%s\n%q", err, output, calls)
	}

	// Altijd druk: na de wachttijd gaat hij toch door, op de server en niet terug naar lokaal.
	always := newRemote(t)
	output, calls, err = always.run("QT_LOAD_HIGH_CALLS=999", "QUEUE_LOAD_WAIT=2", "QUEUE_LOAD_POLL=1")
	if err != nil || len(localCalls(calls)) != 0 || !strings.Contains(output, "hier draaien de tests") {
		t.Errorf("een altijd drukke server: %v\n%s\n%q", err, output, calls)
	}
}

// De instellingen waarmee de queue zelf draait, komen niet bij de scripts onder test. Niet parallel: Setenv geldt voor het hele proces.
func TestTheSettingsOfTheRunningQueueDoNotReachTheScripts(t *testing.T) {
	t.Setenv("QUEUE_SLOTS", "2")
	t.Setenv("QUEUE_MEMORY", "12g")
	t.Setenv("QUEUE_CPUS", "2")

	_, calls, err := newRemote(t).run()
	if err != nil {
		t.Fatal(err)
	}
	if !hasCall(calls, "--cpus 8 --memory 10g --memory-swap 10g") {
		t.Errorf("de instellingen van buiten komen door: %q", calls)
	}
}

// De grenzen en de tijd zijn aan te passen zonder het script te wijzigen.
func TestTheLimitsCanBeChanged(t *testing.T) {
	t.Parallel()

	r := newRemote(t)
	_, calls, err := r.run("QUEUE_CPUS=4", "QUEUE_MEMORY=6g", "QUEUE_CONTEXT=anders")
	if err != nil {
		t.Fatal(err)
	}
	if !hasCall(calls, "docker --context anders run --rm -i") || !hasCall(calls, "--cpus 4") || !hasCall(calls, "--memory 6g --memory-swap 6g") {
		t.Errorf("de aangepaste grenzen komen niet door: %q", calls)
	}
}
