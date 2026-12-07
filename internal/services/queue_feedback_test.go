package services

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFeedbackPromptForAFailedTest(t *testing.T) {
	t.Parallel()

	var output strings.Builder
	for i := 1; i <= 150; i++ {
		fmt.Fprintf(&output, "\x1b[32mline %d\x1b[0m\r\n", i)
	}
	output.WriteString("Downloading 10%\rDownloading 55%\rDownloading 100%\n")
	output.WriteString("\x1b[31mFAIL\x1b[0m TestSomething\x07\n\n")

	item := QueueItem{
		Branch: "agent/one",
		State:  QueueFailed,
		Test:   &QueueTest{Command: "npm ci && npm test", ExitCode: 3, Output: output.String()},
	}
	prompt := feedbackPrompt(item, "main", "")

	for _, want := range []string{
		"Git Client MX merge queue: your branch agent/one needs work (tested as a trial merge into main).",
		"The tests failed on the trial merge of your branch into main (exit code 3).",
		"\n    npm ci && npm test\n",
		"The end of its output:",
		"line 150\nDownloading 100%\nFAIL TestSomething\n```",
		"call the git-client-mx tool report_status with state done",
		"do not skip tests or silence checks",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("de opdracht mist %q:\n%s", want, prompt)
		}
	}
	// Hoogstens 100 regels uitvoer, zonder escapecodes of stuurtekens.
	if strings.Contains(prompt, "line 52\n") || !strings.Contains(prompt, "line 53\n") {
		t.Errorf("hoort precies de laatste 100 regels te hebben:\n%s", prompt)
	}
	if strings.ContainsAny(prompt, "\x1b\r\x07") {
		t.Errorf("escapecodes of stuurtekens in de opdracht: %q", prompt)
	}

	// Met een kenmerk voor de terminal: alleen de eerste regel verschilt.
	withID := feedbackPrompt(item, "main", "a1b2c3")
	if !strings.HasPrefix(withID, "Git Client MX merge queue (request a1b2c3): your branch agent/one") {
		t.Errorf("eerste regel met kenmerk: %q", strings.SplitN(withID, "\n", 2)[0])
	}
}

func TestFeedbackPromptKeepsTheOutputSmall(t *testing.T) {
	t.Parallel()

	// Lange regels: de grens van 8 KB gaat voor die van 100 regels, en knipt bij een regel.
	line := strings.Repeat("é", 200) // 400 bytes
	var output strings.Builder
	for i := range 60 {
		fmt.Fprintf(&output, "%02d %s\n", i, line)
	}
	tail, cut := lastLines(cleanTerminalText(output.String()), maxFeedbackLines, maxFeedbackBytes)
	if !cut || len(tail) > maxFeedbackBytes || !strings.HasSuffix(tail, "59 "+line) {
		t.Errorf("cut %v, %d bytes, eind %q", cut, len(tail), tail[max(0, len(tail)-20):])
	}
	if first := strings.SplitN(tail, "\n", 2)[0]; !strings.HasSuffix(first, line) || len(first) != len("00 "+line) {
		t.Errorf("hoort bij het begin van een regel te beginnen: %q…", first[:min(20, len(first))])
	}

	// Backticks in de uitvoer: het blok blijft één blok.
	test := &QueueTest{Command: "go test", ExitCode: 1, Output: "```go\nfmt.Println(\"x\")\n```\n"}
	prompt := feedbackPrompt(QueueItem{Branch: "b", State: QueueFailed, Test: test}, "main", "")
	if !strings.Contains(prompt, "````\n```go\n") {
		t.Errorf("het blok hoort langere backticks te hebben:\n%s", prompt)
	}

	// Geen uitvoer; het commando blijft letterlijk, met elke spatie.
	test = &QueueTest{Command: `echo "a   b" && exit 3`, ExitCode: 3, Output: " \r\n\t\n"}
	prompt = feedbackPrompt(QueueItem{Branch: "b", State: QueueFailed, Test: test}, "main", "")
	if !strings.Contains(prompt, "It wrote no output.") || !strings.Contains(prompt, "\n    echo \"a   b\" && exit 3\n") {
		t.Errorf("zonder uitvoer:\n%s", prompt)
	}
}

func TestFeedbackPromptForConflictsAndFindings(t *testing.T) {
	t.Parallel()

	conflict := QueueItem{Branch: "agent/two", State: QueueConflict, Conflicts: []string{"a.txt", "docs/b.md"}}
	prompt := feedbackPrompt(conflict, "main", "")
	if !strings.Contains(prompt, "Your branch conflicts with main in these files:\n- a.txt\n- docs/b.md\n") ||
		!strings.Contains(prompt, "(git merge main)") {
		t.Errorf("conflict:\n%s", prompt)
	}

	// Alleen fouten en waarschuwingen; een bevinding van meer regels wordt één regel.
	review := &QueueReview{Summary: "Two problems", Findings: []QueueFinding{
		{Severity: "info", File: "c.go", Message: "nice"},
		{Severity: "error", File: "c.go", Line: 12, Message: "nil\npointer"},
		{Severity: "warning", Message: "no tests for the new code"},
	}}
	ready := QueueItem{Branch: "agent/three", State: QueueReady, Review: review}
	prompt = feedbackPrompt(ready, "main", "")
	want := "Claude reviewed what your branch brings into main and found:\n- c.go:12 (error): nil pointer\n- (warning): no tests for the new code\n\n"
	if !strings.Contains(prompt, want) || strings.Contains(prompt, "nice") {
		t.Errorf("review:\n%s", prompt)
	}

	// Veel bestanden: de rest als getal.
	many := QueueItem{Branch: "b", State: QueueConflict}
	for i := range maxFeedbackFiles + 3 {
		many.Conflicts = append(many.Conflicts, fmt.Sprintf("f%d.txt", i))
	}
	if prompt := feedbackPrompt(many, "main", ""); !strings.Contains(prompt, "- and 3 more\n") {
		t.Errorf("veel bestanden:\n%s", prompt)
	}
}

func TestFeedbackPromptForSmells(t *testing.T) {
	t.Parallel()

	smells := []QueueSmell{
		{Kind: SmellSkippedTest, Pattern: "it.skip", File: "src/app.spec.ts", Line: 12, Text: "it.skip('works', () => {"},
		{Kind: SmellRemovedTest, File: "internal/sync_test.go"},
		{Kind: SmellLoosenedConfig, Pattern: "level 8 → 5", File: "phpstan.neon", Line: 2, Text: "    level: 5"},
		{Kind: SmellLintConfig, Pattern: "+0 −1", File: ".golangci.yml"},
	}
	review := &QueueReview{Summary: "Hm", Findings: []QueueFinding{{Severity: "warning", Message: "a skipped test"}}}
	test := &QueueTest{Command: "npm test", ExitCode: 1, Output: "FAIL"}

	// Ook zonder gefaalde test: de kaart is klaar, maar de agent kan het terugdraaien.
	prompt := feedbackPrompt(QueueItem{Branch: "agent/one", State: QueueReady, Smells: smells}, "main", "")
	want := "Your branch may lower the bar to get past the checks:\n" +
		"- src/app.spec.ts:12, skipped test: it.skip('works', () => {\n" +
		"- internal/sync_test.go, removed test file\n" +
		"- phpstan.neon:2, loosened config (level 8 → 5): level: 5\n" +
		"- .golangci.yml, changed lint config (+0 −1)\n" +
		"Undo these and fix the cause instead. If one is really needed, say why in your commit message."
	if !strings.Contains(prompt, want) {
		t.Errorf("smells:\n%s", prompt)
	}

	// De volgorde: eerst de tests, dan de smells, dan de review.
	prompt = feedbackPrompt(QueueItem{Branch: "agent/one", State: QueueFailed, Test: test, Smells: smells, Review: review}, "main", "")
	tests, lowered, reviewed := strings.Index(prompt, "The tests failed"), strings.Index(prompt, "lower the bar"), strings.Index(prompt, "Claude reviewed")
	if tests < 0 || lowered < tests || reviewed < lowered {
		t.Errorf("volgorde %d, %d, %d:\n%s", tests, lowered, reviewed, prompt)
	}

	// Veel smells: de rest als getal.
	many := make([]QueueSmell, maxFeedbackFindings+2)
	for i := range many {
		many[i] = QueueSmell{Kind: SmellSuppressed, Pattern: "//nolint", File: fmt.Sprintf("f%d.go", i), Line: 1, Text: "x() //nolint"}
	}
	if prompt := feedbackPrompt(QueueItem{Branch: "b", State: QueueReady, Smells: many}, "main", ""); !strings.Contains(prompt, "- and 2 more\n") {
		t.Errorf("veel smells:\n%s", prompt)
	}
}

func TestNoFeedbackWithoutSomethingToFix(t *testing.T) {
	t.Parallel()

	info := &QueueReview{Summary: "Fine", Findings: []QueueFinding{{Severity: "info", Message: "ok"}}}
	for name, item := range map[string]QueueItem{
		"wacht":           {State: QueueWaiting},
		"test":            {State: QueueTesting, Test: &QueueTest{ExitCode: 1}},
		"klaar":           {State: QueueReady, Test: &QueueTest{Passed: true}, Review: info},
		"git-fout":        {State: QueueFailed, Error: "fatal: bad object"},
		"start niet":      {State: QueueFailed, Test: &QueueTest{ExitCode: -1, Output: "Could not check out the trial merge"}},
		"conflict zonder": {State: QueueConflict},
	} {
		if prompt := feedbackPrompt(item, "main", ""); prompt != "" {
			t.Errorf("%s: hoort geen opdracht te hebben:\n%s", name, prompt)
		}
	}

	// Een time-out ligt wel aan de branch.
	timedOut := QueueItem{Branch: "b", State: QueueFailed, Test: &QueueTest{ExitCode: -1, TimedOut: true, Output: "hangs"}}
	if prompt := feedbackPrompt(timedOut, "main", ""); !strings.Contains(prompt, "they were stopped after 20 minutes") {
		t.Errorf("time-out:\n%s", prompt)
	}
}

func TestCleanTerminalText(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"\x1b[1;31mred\x1b[0m":                      "red",
		"\x1b]0;title\x07text":                      "text",
		"\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\": "link",
		"a\r\nb":                   "a\nb",
		"50%\r100%":                "100%",
		"done\r":                   "done",
		"tab\there":                "tab\there",
		"ok   TestHome \r\nnext\t": "ok   TestHome\nnext",
		"bell\x07 and \x00null":    "bell and null",
		"\x1b(Bplain":              "plain",
		"bad \xff utf-8":           "bad  utf-8",
	} {
		if got := cleanTerminalText(in); got != want {
			t.Errorf("cleanTerminalText(%q) = %q, wil %q", in, got, want)
		}
	}
}

func TestMergeQueueFeedbackForTheAgent(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	ctx := context.Background()
	one, two, three := q.create("one"), q.create("two"), q.create("three")
	q.commitIn(one, "a.txt", "one\n")
	q.commit("a.txt", "main\n")
	q.commitIn(two, "c.txt", "c\n")
	// Een overgeslagen test: een smell (roadmap 21), die ook in de opdracht hoort.
	q.commitIn(two, "c_test.go", "package c\n\nfunc TestC(t *testing.T) {\n\tt.Skip(\"later\")\n}\n")

	if err := q.queue.SetTestCommand(ctx, q.root, "echo broken && exit 3"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{one, two} {
		if err := q.queue.Enqueue(ctx, q.root, path); err != nil {
			t.Fatal(err)
		}
	}
	list := q.waitFor("klaar met beide", func(l MergeQueueList) bool {
		return itemState("one", QueueConflict)(l) && itemState("two", QueueFailed)(l)
	})

	// In de lijst, voor de knop en het klembord.
	base := list.Base
	if got := itemOf(t, list, "one").Feedback; !strings.Contains(got, "Your branch conflicts with "+base+" in these files:\n- a.txt") {
		t.Errorf("one.Feedback = %q", got)
	}
	if got := itemOf(t, list, "two").Feedback; !strings.Contains(got, "(exit code 3)") || !strings.Contains(got, "broken") ||
		!strings.Contains(got, "\n- c_test.go:4, skipped test: t.Skip(\"later\")\n") {
		t.Errorf("two.Feedback = %q", got)
	}

	// Voor de agent zelf (get_queue_feedback): vanuit een map in zijn worktree.
	agents := NewAgentQueue(q.queue)
	got, err := agents.Feedback(ctx, filepath.Join(two, "sub", "dir"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Queued || got.State != QueueFailed || got.Position != 2 || !samePath(got.Worktree, two) ||
		got.Base != base || got.Feedback != itemOf(t, list, "two").Feedback {
		t.Errorf("Feedback(two) = %+v", got)
	}

	// Niet in de rij.
	got, err = agents.Feedback(ctx, three)
	if err != nil || got.Queued || got.Feedback != "" || got.Base != base {
		t.Errorf("Feedback(three) = %+v, %v", got, err)
	}

	_, err = agents.Feedback(ctx, "relative/path")
	assertCode(t, err, CodeInvalidArgument)
	_, err = agents.Feedback(ctx, t.TempDir())
	assertCode(t, err, CodeInvalidArgument)

	// Zonder Claude Code in de app: alleen de opdracht, voor het klembord.
	delivery, err := q.queue.SendFeedback(ctx, q.root, two)
	if err != nil || delivery.Sent || delivery.Terminal != "" || delivery.Prompt != itemOf(t, list, "two").Feedback {
		t.Errorf("SendFeedback zonder terminal = %+v, %v", delivery, err)
	}
	_, err = q.queue.SendFeedback(ctx, q.root, three)
	assertCode(t, err, CodeNotFound)

	// De tests slagen: klaar, maar de overgeslagen test staat er nog in.
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 0"); err != nil {
		t.Fatal(err)
	}
	list = q.waitFor("klaar na de reparatie", itemState("two", QueueReady))
	if got := itemOf(t, list, "two").Feedback; strings.Contains(got, "tests failed") || !strings.Contains(got, "c_test.go:4, skipped test") {
		t.Errorf("Feedback met alleen de smell = %q", got)
	}

	// De agent haalt de t.Skip weg: een nieuwe ronde, en niets meer te sturen.
	q.commitIn(two, "c_test.go", "package c\n")
	list = q.waitFor("klaar zonder smell", func(l MergeQueueList) bool {
		return itemState("two", QueueReady)(l) && itemOf(t, l, "two").Feedback == ""
	})
	if got := itemOf(t, list, "two"); len(got.Smells) != 0 {
		t.Errorf("Smells na het weghalen = %+v", got.Smells)
	}
	_, err = q.queue.SendFeedback(ctx, q.root, two)
	assertCode(t, err, CodeNoQueueFeedback)
}

// claudeAtItsPrompt laat de nep-Claude Code doen wat de echte doet als hij aan zijn prompt staat:
// een plak tonen in zijn invoer, met kleuren, en verdeeld over regels.
func claudeAtItsPrompt(input []byte) []byte {
	if !bytes.HasPrefix(input, []byte(pasteStart)) {
		return nil
	}
	first, _, _ := bytes.Cut(bytes.TrimPrefix(input, []byte(pasteStart)), []byte("\r"))
	half := len(first) / 2

	return fmt.Appendf(nil, "\x1b[?25l\x1b[38;2;102;102;102m\x1b[24;94H❯\u00a0%s\r\n  %s\x1b[K\x1b[?25h", first[:half], first[half:])
}

func TestSendFeedbackToClaudeInTheApp(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	q.terminals.echoTimeout = 300 * time.Millisecond
	ctx := context.Background()
	one := q.create("one")
	q.commitIn(one, "c.txt", "c\n")

	if err := q.queue.SetTestCommand(ctx, q.root, "exit 3"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("gefaald", itemState("one", QueueFailed))

	terminal, err := q.service.StartAgentInApp(ctx, q.root, one)
	if err != nil {
		t.Fatal(err)
	}
	console := q.consoles.last(t)
	t.Cleanup(func() { console.stop(0) })

	// Zonder bracketed paste geen opdracht: een regeleinde zou de rest als losse opdrachten sturen.
	delivery, err := q.queue.SendFeedback(ctx, q.root, one)
	if err != nil || delivery.Sent || delivery.Terminal != terminal.ID || delivery.Prompt == "" {
		t.Errorf("zonder bracketed paste: %+v, %v", delivery, err)
	}
	if input, _ := console.state(); input != "" {
		t.Errorf("zonder bracketed paste hoort er niets naar Claude Code te gaan: %q", input)
	}

	// Claude Code zet bracketed paste aan, in twee stukken.
	console.output <- []byte("\x1b[?20")
	console.output <- []byte("04h\x1b[?1004h welcome")
	waitForEvent(t, q.notifier, "met de welkomsttekst", func(event any) bool {
		output, ok := event.(TerminalOutput)

		return ok && bytes.Contains(output.Data, []byte("welcome"))
	})

	// Hij vraagt de gebruiker iets: de plak verschijnt niet, en dan geen Enter.
	delivery, err = q.queue.SendFeedback(ctx, q.root, one)
	if err != nil || delivery.Sent || delivery.Terminal != terminal.ID {
		t.Errorf("tijdens een vraag: %+v, %v", delivery, err)
	}
	input, _ := console.state()
	if !strings.HasPrefix(input, pasteStart+"Git Client MX merge queue (request ") || !strings.HasSuffix(input, pasteEnd) {
		t.Errorf("tijdens een vraag hoort het bij de plak te blijven: %q", input)
	}

	// Aan zijn prompt: plak, echo, Enter.
	console.mu.Lock()
	console.input = nil
	console.mu.Unlock()
	console.answer(claudeAtItsPrompt)
	delivery, err = q.queue.SendFeedback(ctx, q.root, one)
	if err != nil || !delivery.Sent || delivery.Terminal != terminal.ID {
		t.Fatalf("aan de prompt: %+v, %v", delivery, err)
	}
	input, _ = console.state()
	if !strings.HasPrefix(input, pasteStart) || !strings.HasSuffix(input, pasteEnd+"\r") {
		t.Errorf("invoer %q", input)
	}
	pasted := strings.TrimSuffix(strings.TrimPrefix(input, pasteStart), pasteEnd+"\r")
	if strings.ContainsAny(pasted, "\n\x1b") || !strings.Contains(pasted, "The test command:\r\r    exit 3\r") ||
		!strings.Contains(pasted, "report_status with state done") {
		t.Errorf("de plak hoort \\r als regeleinde te hebben en geen escapecodes: %q", pasted)
	}

	// Elke opdracht een eigen kenmerk: een oude echo telt niet voor een nieuwe.
	first := strings.SplitN(pasted, "\r", 2)[0]
	console.mu.Lock()
	console.input = nil
	console.mu.Unlock()
	console.answer(func(input []byte) []byte { return []byte(first) })
	if delivery, _ := q.queue.SendFeedback(ctx, q.root, one); delivery.Sent {
		t.Error("een echo van een vorige opdracht hoort niet te tellen")
	}

	// Stopt Claude Code, dan is er geen terminal meer om in te schrijven.
	console.stop(0)
	waitForEvent(t, q.notifier, "dat Claude Code stopte", func(event any) bool { _, ok := event.(TerminalExit); return ok })
	if delivery, err := q.queue.SendFeedback(ctx, q.root, one); err != nil || delivery.Sent || delivery.Terminal != "" {
		t.Errorf("na het stoppen: %+v, %v", delivery, err)
	}
}

func TestTerminalFollowsBracketedPaste(t *testing.T) {
	t.Parallel()

	var term terminal
	for _, step := range []struct {
		chunk string
		paste bool
	}{
		{"hello", false},
		{"\x1b[?2004h", true},
		{"text \x1b[?20", true},
		{"04l more", false},
		{"\x1b[?2004l\x1b[?2004h", true},
		{"\x1b[?2004h\x1b[?2004l", false},
		{"\x1b", false},
		{"[?2004h", true},
	} {
		term.remember([]byte(step.chunk))
		if term.paste != step.paste {
			t.Errorf("na %q: paste %v, wil %v", step.chunk, term.paste, step.paste)
		}
	}

	// since geeft de uitvoer na een merkpunt, ook als de backlog al inkortte.
	mark := term.received
	term.remember([]byte("after"))
	if got := string(term.since(mark)); got != "after" {
		t.Errorf("since = %q", got)
	}
	if got := term.since(-1 << 40); len(got) != len(term.backlog) {
		t.Errorf("since voor het begin van de backlog: %d bytes, wil %d", len(got), len(term.backlog))
	}
}

func TestPasteTextCannotEndThePaste(t *testing.T) {
	t.Parallel()

	got := pasteText("one\ntwo\r\nthree\rfour\x1b[201~five\x07\tsix\u009b")
	if want := "one\rtwo\rthree\rfour[201~five\tsix"; got != want {
		t.Errorf("pasteText = %q, wil %q", got, want)
	}
	if got := squashTerminalText("\x1b[1m Git  Client\u00a0MX\x1b[0m\r\n  (request\tab)"); got != "GitClientMX(requestab)" {
		t.Errorf("squashTerminalText = %q", got)
	}
}

func TestSmellFeedbackNamesWhatTheSmellsAreAbout(t *testing.T) {
	for want, kinds := range map[string][]SmellKind{
		"Your branch brings in new packages:":                          {SmellDependency, SmellLookalike, SmellIndirectDependency},
		"Your branch may contain a secret:":                            {SmellSecret},
		"Your branch brings in new packages and may contain a secret:": {SmellIndirectDependency, SmellSecret},
		"Your branch may lower the bar to get past the checks:":        {SmellDependency, SmellSkippedTest},
	} {
		item := QueueItem{}
		for _, kind := range kinds {
			item.Smells = append(item.Smells, QueueSmell{Kind: kind, File: "a"})
		}
		text := smellFeedback(item, "main")
		if !strings.HasPrefix(text, want+"\n") {
			t.Errorf("%v: kop is niet %q:\n%s", kinds, want, text)
		}
		if strings.Contains(text, "Undo these") != slices.Contains(kinds, SmellSkippedTest) {
			t.Errorf("%v: slot past niet:\n%s", kinds, text)
		}
	}
}
