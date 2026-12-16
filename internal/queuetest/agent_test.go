//go:build unix

package queuetest

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// De agentrol van scripts/queue-remote.sh (QUEUE_ROLE=agent) en scripts/agent-test-run.sh, het deel van scripts/agent-test.sh dat in de container draait
// (docs/PLAN-test-wachtrij.md, fase 2). Het echte script, met de nepversie van docker uit remote_test.go.

// planB64 is het plan zoals scripts/agent-test.sh het doorgeeft.
func planB64(lines ...string) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n") + "\n"))
}

// containerNames zijn de namen van de containers van runs in results.
func containerNames(t *testing.T, results ...result) map[string]bool {
	t.Helper()

	names := map[string]bool{}
	for _, r := range results {
		names[valueAfter(runLine(t, r.calls), "--name")] = true
	}

	return names
}

// Een agentrun krijgt een eigen container, volume en budget, en het plan gaat mee. Anders deelde hij ze met de queue en brak hij zijn run af.
func TestAnAgentRunHasItsOwnContainerVolumeBudgetAndPlan(t *testing.T) {
	t.Parallel()
	needFlock(t)

	plan := planB64("GO_PKGS git-client-mx/internal/textutil")
	output, calls, err := newRemote(t).run("QUEUE_ROLE=agent", "AGENT_PLAN_B64="+plan)
	if err != nil {
		t.Fatalf("het script faalde: %v\n%s", err, output)
	}

	line := runLine(t, calls)
	for _, want := range []string{
		"--name git-client-mx-queue-agent-0",
		"--cpus 3",
		"--memory 6g",
		"-v git-client-mx-queue-work-agent-0:/work",
		"-e QUEUE_CMD=bash scripts/agent-test-run.sh",
		"-e AGENT_PLAN_B64=" + plan,
	} {
		if !strings.Contains(line, want) {
			t.Errorf("de run mist %q:\n%s", want, line)
		}
	}
	if len(localCalls(calls)) != 0 {
		t.Errorf("er draaide lokaal iets: %q", localCalls(calls))
	}
}

// De pool van de agents en die van de queue delen niets: een queue-run draait gewoon, ook als beide agentslots bezet zijn, en andersom.
func TestAgentsAndTheQueueHaveSeparatePools(t *testing.T) {
	t.Parallel()
	needFlock(t)

	shared := "XDG_CACHE_HOME=" + t.TempDir()
	var group sync.WaitGroup
	var agents [2]result
	for i := range agents {
		start(&group, newRemote(t), &agents[i], shared, "QUEUE_ROLE=agent", "QUEUE_AGENT_SLOTS=2", "QT_RUN_SLEEP=3", "AGENT_PLAN_B64="+planB64("FE_ALL"))
	}
	time.Sleep(time.Second)

	// Beide agentslots zijn nu bezet; de queue (zonder slots) draait er naast.
	output, calls, err := newRemote(t).run(shared)
	group.Wait()

	if err != nil || !hasCall(calls, " run --rm -i ") {
		t.Fatalf("de queue-run werd door de agents gehinderd: %v\n%s\n%q", err, output, calls)
	}
	if name := valueAfter(runLine(t, calls), "--name"); name != "git-client-mx-queue" {
		t.Errorf("de queue gebruikte %q", name)
	}

	names := containerNames(t, agents[0], agents[1])
	if !names["git-client-mx-queue-agent-0"] || !names["git-client-mx-queue-agent-1"] || len(names) != 2 {
		t.Errorf("de agents kregen deze namen: %v", names)
	}
	for _, r := range agents {
		if r.err != nil {
			t.Errorf("een agentrun faalde: %v\n%s", r.err, r.output)
		}
	}
}

// Zijn alle slots van de agents bezet, dan doet dit script niets lokaal maar zegt "de server kan niet" (76): lokaal verdergaan is aan agent-test.sh, achter de lock.
func TestAnAgentRunWithoutAFreeSlotLeavesTheLocalRunToTheCaller(t *testing.T) {
	t.Parallel()
	needFlock(t)

	r := newRemote(t)
	dir := filepath.Join(r.cache, "git-client-mx")
	holdFile(t, filepath.Join(dir, "queue-remote-agent-slot-0.lock"), busyForever)
	holdFile(t, filepath.Join(dir, "queue-remote-agent-slot-1.lock"), busyForever)

	output, calls, err := r.run("QUEUE_ROLE=agent", "QUEUE_AGENT_SLOTS=2", "QUEUE_SLOT_WAIT=2", "QUEUE_SLOT_POLL=1", "AGENT_PLAN_B64="+planB64("FE_ALL"))

	if code := exitCode(err); code != 76 {
		t.Fatalf("exitcode %d, verwacht 76:\n%s", code, output)
	}
	if !strings.Contains(output, "DE THUISSERVER KAN NIET") || !strings.Contains(output, "bezet") {
		t.Errorf("de reden ontbreekt:\n%s", output)
	}
	if len(localCalls(calls)) != 0 || hasCall(calls, " run --rm -i ") {
		t.Errorf("er draaide iets: %q", calls)
	}
}

func TestAnAgentRunWithoutAServerLeavesTheLocalRunToTheCaller(t *testing.T) {
	t.Parallel()

	output, calls, err := newRemote(t).run("QUEUE_ROLE=agent", "QT_VERSION_EXIT=1", "AGENT_PLAN_B64="+planB64("FE_ALL"))

	if code := exitCode(err); code != 76 {
		t.Fatalf("exitcode %d, verwacht 76:\n%s", code, output)
	}
	if !strings.Contains(output, "DE THUISSERVER KAN NIET: de thuisserver is niet bereikbaar") {
		t.Errorf("de reden ontbreekt:\n%s", output)
	}
	if len(localCalls(calls)) != 0 {
		t.Errorf("er draaide lokaal iets: %q", localCalls(calls))
	}
}

// QUEUE_LOCAL_FALLBACK=0 geldt ook voor agents: 75 en "GEEN TESTS GEDRAAID", dus geen stille lokale run door agent-test.sh.
func TestAnAgentRunCanForbidTheLocalFallback(t *testing.T) {
	t.Parallel()

	output, _, err := newRemote(t).run("QUEUE_ROLE=agent", "QT_VERSION_EXIT=1", "QUEUE_LOCAL_FALLBACK=0", "AGENT_PLAN_B64="+planB64("FE_ALL"))

	if code := exitCode(err); code != 75 {
		t.Fatalf("exitcode %d, verwacht 75:\n%s", code, output)
	}
	if !strings.Contains(output, "GEEN TESTS GEDRAAID") {
		t.Errorf("de reden ontbreekt:\n%s", output)
	}
}

// Een test die faalt op de server is een echte fout: de exitcode van de tests, nooit 76 en nooit een stille lokale run.
func TestAFailingAgentTestIsReportedAndNeverFallsBack(t *testing.T) {
	t.Parallel()

	output, calls, err := newRemote(t).run("QUEUE_ROLE=agent", "QT_RUN=fail", "AGENT_PLAN_B64="+planB64("FE_ALL"))

	if code := exitCode(err); code != 3 {
		t.Fatalf("exitcode %d, verwacht 3 (die van de tests):\n%s", code, output)
	}
	if len(localCalls(calls)) != 0 {
		t.Errorf("er draaide lokaal iets: %q", localCalls(calls))
	}
}

// De rest gaat over scripts/agent-test-run.sh: het plan uitvoeren, met de nepversies van go en npm.

func (p *project) runPlan(plan []string, extraEnv ...string) (output string, calls []string, err error) {
	p.t.Helper()

	return p.runScript("agent-test-run.sh", append([]string{"AGENT_PLAN_B64=" + planB64(plan...), "QUEUE_WHERE=thuisserver"}, extraEnv...)...)
}

func TestThePlanRunsExactlyWhatItNames(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	output, calls, err := p.runPlan([]string{
		"GO_PKGS  git-client-mx/internal/git git-client-mx/internal/repo",
		"GO_RUN ^(TestA|TestB)$ git-client-mx/internal/services",
		"FE_SPECS src/app/a.spec.ts src/app/b.spec.ts",
	})
	if err != nil {
		t.Fatalf("het plan faalde: %v\n%s", err, output)
	}

	for _, want := range []string{
		"go test -tags purego -timeout 15m -parallel 8 git-client-mx/internal/git git-client-mx/internal/repo",
		"go test -tags purego -timeout 15m -parallel 8 -run ^(TestA|TestB)$ git-client-mx/internal/services",
		"npm ci --no-audit --no-fund",
		"npm test -- --watch=false --include src/app/a.spec.ts --include src/app/b.spec.ts",
	} {
		if !hasCall(calls, want) {
			t.Errorf("de aanroep ontbreekt: %q\n%q", want, calls)
		}
	}
	if hasCall(calls, "golangci-lint") || hasCall(calls, "ng build") {
		t.Errorf("een plan draait geen lint of build: %q", calls)
	}
	if !strings.Contains(output, "QUEUE_TEST_RESULT mode=agent") {
		t.Errorf("de eindregel ontbreekt:\n%s", output)
	}
}

// node_modules blijft in het volume staan: npm ci alleen als package-lock.json veranderd is. Anders kostte elke run een installatie.
func TestTheFrontendIsOnlyInstalledAgainWhenTheLockfileChanged(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	plan := []string{"FE_ALL"}

	_, first, err := p.runPlan(plan)
	if err != nil || !hasCall(first, "npm ci") {
		t.Fatalf("de eerste run installeerde niet: %v\n%q", err, first)
	}

	_, second, err := p.runPlan(plan)
	if err != nil || hasCall(second, "npm ci") {
		t.Fatalf("de tweede run installeerde opnieuw: %v\n%q", err, second)
	}
	if !hasCall(second, "npm test -- --watch=false") {
		t.Fatalf("de tests draaiden niet: %q", second)
	}

	p.write("frontend/package-lock.json", `{"lockfileVersion":3,"packages":{"x":{}}}`)
	_, third, err := p.runPlan(plan)
	if err != nil || !hasCall(third, "npm ci") {
		t.Fatalf("een andere package-lock.json gaf geen installatie: %v\n%q", err, third)
	}
}

// Een onderdeel dat faalt stopt de rest niet: een agent wil in één run alles weten. De exitcode is wel 1.
func TestAFailingPartDoesNotStopTheRestOfThePlan(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	output, calls, err := p.runPlan([]string{"GO_PKGS git-client-mx/internal/git", "FE_ALL"}, "QT_FAIL=go test")

	if code := exitCode(err); code != 1 {
		t.Fatalf("exitcode %d, verwacht 1:\n%s", code, output)
	}
	if !hasCall(calls, "npm test -- --watch=false") {
		t.Errorf("de frontend draaide niet meer na de Go-fout: %q", calls)
	}
	if !strings.Contains(output, "QUEUE_TEST_RESULT mode=agent key= seconds=") || !strings.Contains(output, "exit=1") {
		t.Errorf("de eindregel noemt de fout niet:\n%s", output)
	}
}

// FULL is de hele queue-run, zoals hij op de merge queue gaat, met lint.
func TestAFullPlanRunsTheWholeQueueRun(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	output, calls, err := p.runPlan([]string{"FULL"})
	if err != nil {
		t.Fatalf("het plan faalde: %v\n%s", err, output)
	}

	if !hasCall(calls, callGoTest) || !hasCall(calls, callGolangci) {
		t.Errorf("de queue-run draaide niet helemaal: %q", calls)
	}
}

func TestAnEmptyPlanRunsNothing(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	output, calls, err := p.runScript("agent-test-run.sh", "QUEUE_WHERE=thuisserver", "AGENT_PLAN_B64=")
	if err != nil {
		t.Fatalf("het script faalde: %v\n%s", err, output)
	}
	if len(localCalls(calls)) != 0 {
		t.Errorf("er draaide iets: %q", calls)
	}
}

// De rest gaat over de lokale terugval van scripts/agent-test.sh op Windows (er is een wsl.exe): die voert het plan zelf uit, zonder agent-test-run.sh.

// runLocalAll draait `agent-test.sh --all --local` alsof het op Windows is: met een nepversie van wsl.exe en van scripts/test-linux.sh, en zonder de lokale lock.
func (p *project) runLocalAll(extraEnv ...string) (output string, calls []string, err error) {
	p.t.Helper()

	p.copy(filepath.Join("..", "..", "scripts", "agent-test.sh"), "scripts/agent-test.sh")
	p.copy(filepath.Join("..", "..", "scripts", "lock-from-windows.sh"), "scripts/lock-from-windows.sh")
	p.write("scripts/test-linux.sh", shim)
	p.write("bin/wsl.exe", shim)
	p.write("scripts/local-all.sh", "#!/usr/bin/env bash\nexec bash \"$(dirname \"$0\")/agent-test.sh\" --all --local\n")

	return p.runScript("local-all.sh", append([]string{"QUEUE_LOCAL_LOCK=0"}, extraEnv...)...)
}

// --all belooft alles wat de merge queue draait. Lokaal waren dat alleen de tests: lint en build vielen stil weg (issue 115, punt 3).
func TestALocalAllRunAlsoLintsAndBuilds(t *testing.T) {
	t.Parallel()

	p := newProject(t)
	output, calls, err := p.runLocalAll()
	if err != nil {
		t.Fatalf("de lokale run faalde: %v\n%s", err, output)
	}

	for _, want := range []string{"test-linux.sh", callLint, "npm test -- --watch=false", callNgBuild, callGolangci} {
		if !hasCall(calls, want) {
			t.Errorf("de aanroep ontbreekt: %q\n%q", want, calls)
		}
	}

	// De root embedt frontend/dist: golangci-lint heeft het bestand nodig.
	if _, err := os.Stat(filepath.Join(p.dir, "frontend", "dist", "index.html")); err != nil {
		t.Errorf("er is geen frontend/dist/index.html voor de root van de repository: %v", err)
	}
}

// Een rode lint of build maakt de lokale run rood, en de rest draait nog: een agent wil in één run alles weten.
func TestALocalAllRunFailsOnLintOrBuild(t *testing.T) {
	t.Parallel()

	for name, failing := range map[string]string{"ESLint": callLint, "ng build": callNgBuild, "golangci-lint": callGolangci} {
		p := newProject(t)
		output, calls, err := p.runLocalAll("QT_FAIL=" + failing)

		if code := exitCode(err); code != 1 {
			t.Errorf("%s faalde, maar de exitcode is %d:\n%s", name, code, output)
		}
		if !hasCall(calls, callGolangci) || !hasCall(calls, "npm test -- --watch=false") {
			t.Errorf("%s: de rest draaide niet meer: %q", name, calls)
		}
	}
}
