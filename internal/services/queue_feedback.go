package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/textutil"
)

// De wachtrij laat de agent zijn fout herstellen (roadmap 22). Faalt de proef-merge van een
// agent-branch, dan stelt de app een korte opdracht samen: wat er faalde, en de vraag het te
// herstellen, te committen en daarna done te melden. De gebruiker geeft hem door met Send to agent:
// in de terminal van de app als de agent daar draait (TerminalService.submit), anders via het
// klembord. Een agent die elders draait, leest hetzelfde met de MCP-tool get_queue_feedback.

const (
	// maxFeedbackLines en maxFeedbackBytes: zoveel van het eind van de testuitvoer komt in de
	// opdracht. Het eind zegt meestal wat er faalde; meer maakt de opdracht alleen langer.
	maxFeedbackLines = 100
	maxFeedbackBytes = 8 << 10
	// maxFeedbackFindings en maxFeedbackFiles: zoveel bevindingen en conflicterende bestanden
	// hoogstens; de rest als "and N more".
	maxFeedbackFindings = 20
	maxFeedbackFiles    = 50
	// maxFeedbackMessage: zoveel tekens van een bevinding.
	maxFeedbackMessage = 500
)

// feedbackPart is één soort probleem in de opdracht: een stuk tekst, of leeg als het er niet is.
// base is de branch waarin gemerged wordt. Een nieuwe soort bevinding is een functie erbij in
// feedbackParts.
type feedbackPart func(item QueueItem, base string) string

// feedbackParts in de volgorde waarin ze in de opdracht staan: eerst wat de merge tegenhoudt, dan
// de vaste treffers van de smells, en als laatste het oordeel van de review.
var feedbackParts = []feedbackPart{conflictFeedback, testFeedback, smellFeedback, reviewFeedback}

// feedbackPrompt is de opdracht voor de agent van item: wat de wachtrij vond, met de vraag het te
// herstellen. Leeg als er niets te herstellen is, zoals zolang het item wacht of test. id is een
// kenmerk in de eerste regel, waaraan de app ziet dat Claude Code de tekst in zijn invoer heeft
// (zie TerminalService.submit); leeg voor het klembord en voor MCP.
func feedbackPrompt(item QueueItem, base, id string) string {
	if item.State != QueueConflict && item.State != QueueFailed && item.State != QueueReady {
		return ""
	}
	if base == "" {
		base = "the base branch"
	}

	var parts []string
	for _, part := range feedbackParts {
		if text := part(item, base); text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return ""
	}

	header := "Git Client MX merge queue"
	if id != "" {
		header += " (request " + id + ")"
	}
	header += fmt.Sprintf(": your branch %s needs work (tested as a trial merge into %s).", item.Branch, base)

	closing := "Fix this in your worktree and commit. Fix the cause: do not skip tests or silence checks to get " +
		"past the queue. Then call the git-client-mx tool report_status with state done; the merge queue tests " +
		"your branch again. After that, call wait_for_queue_event to hear the result."

	return header + "\n\n" + strings.Join(parts, "\n\n") + "\n\n" + closing
}

// conflictFeedback noemt de bestanden waarin de branch botst met de basis. Achter een voorganger die nog niet geland is
// (Behind) is het conflict voorlopig en kan het aan die voorganger liggen: dan is er niets te vragen, want de basis in de
// branch mergen lost het niet op.
func conflictFeedback(item QueueItem, base string) string {
	if item.State != QueueConflict || len(item.Conflicts) == 0 || len(item.Behind) > 0 {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Your branch conflicts with %s in these files:\n", base)
	writeList(&b, item.Conflicts, maxFeedbackFiles, func(file string) string { return literalLine(file, maxFeedbackMessage) })
	fmt.Fprintf(&b, "\nMerge %s into your branch (git merge %s), resolve the conflicts and commit the merge.", base, base)

	return b.String()
}

// testFeedback zegt hoe het testcommando faalde, met het eind van zijn uitvoer. Kon het niet eens
// starten (exitcode -1 zonder time-out), dan ligt dat niet aan de branch, en zegt het niets.
func testFeedback(item QueueItem, base string) string {
	test := item.Test
	// Achter een voorganger die nog niet geland is (Behind) kan het rood aan die voorganger liggen: dan vraagt het niets.
	if test == nil || test.Passed || (test.ExitCode < 0 && !test.TimedOut) || len(item.Behind) > 0 {
		return ""
	}

	var b strings.Builder
	switch {
	case test.Quick && test.TimedOut:
		fmt.Fprintf(&b, "The quick round (the Go tests related to your change) did not finish on the trial merge of your branch into %s: it was stopped after %d minutes.",
			base, int(testTimeout.Minutes()))
	case test.Quick:
		fmt.Fprintf(&b, "The quick round (the Go tests related to your change) failed on the trial merge of your branch into %s (exit code %d). The full test run did not start.",
			base, test.ExitCode)
	case test.TimedOut:
		fmt.Fprintf(&b, "The tests did not finish on the trial merge of your branch into %s: they were stopped after %d minutes.",
			base, int(testTimeout.Minutes()))
	default:
		fmt.Fprintf(&b, "The tests failed on the trial merge of your branch into %s (exit code %d).", base, test.ExitCode)
	}
	fmt.Fprintf(&b, " %s:\n\n    %s\n", testCommandLabel(*test), literalLine(test.Command, MaxTestCommand))

	output, cut := lastLines(cleanTerminalText(test.Output), maxFeedbackLines, maxFeedbackBytes)
	if output == "" {
		b.WriteString("\nIt wrote no output.")

		return b.String()
	}
	if cut {
		b.WriteString("\nThe end of its output:\n\n")
	} else {
		b.WriteString("\nIts output:\n\n")
	}
	fence := codeFence(output)
	b.WriteString(fence + "\n" + output + "\n" + fence)

	return b.String()
}

// testCommandLabel kondigt het testcommando aan in een opdracht voor een agent. Draaide het in
// WSL, dan staat dat erbij: een agent op Windows die het nadoet in PowerShell, ziet anders iets
// anders dan de wachtrij.
func testCommandLabel(test QueueTest) string {
	if where := test.Where(); where != "" {
		return "The test command, run on Linux in " + where
	}

	return "The test command"
}

// smellNames zijn de soorten smells in de opdracht, met dezelfde woorden als de kaart
// (merge-queue-text.ts).
var smellNames = map[SmellKind]string{
	SmellSkippedTest:    "skipped test",
	SmellRemovedTest:    "removed test file",
	SmellSuppressed:     "suppressed warning",
	SmellEmptyCatch:     "swallowed error",
	SmellBaseline:       "baseline entry",
	SmellLoosenedConfig: "loosened config",
	SmellLintConfig:     "changed lint config",
	SmellSnapshot:       "updated snapshot",
	SmellSecret:         "possible secret",
	SmellDependency:     "new dependency",

	SmellIndirectDependency: "new indirect packages",
	SmellLookalike:          "lookalike package name",
}

// smellFeedback noemt de plekken waar de agent de lat lager lijkt te leggen (roadmap 21), in de
// volgorde van de backend: wat het meest zegt, eerst. Per plek de soort, het patroon als dat niet
// al in de regel staat (zoals "level 8 → 5"), en de regel zelf.
func smellFeedback(item QueueItem, _ string) string {
	if len(item.Smells) == 0 {
		return ""
	}

	var b strings.Builder
	// Een nieuw pakket of een geheim is geen verlaagde lat: de kop en het slot horen bij wat er is.
	lowered := slices.ContainsFunc(item.Smells, lowersTheBar)
	b.WriteString(smellHeader(item.Smells, lowered) + "\n")
	writeList(&b, item.Smells, maxFeedbackFindings, func(smell QueueSmell) string {
		name, ok := smellNames[smell.Kind]
		if !ok {
			name = "other sign"
		}
		line := literalLine(smell.File, 300)
		if smell.Line > 0 {
			line += fmt.Sprintf(":%d", smell.Line)
		}
		line += ", " + name

		text := strings.TrimSpace(literalLine(smell.Text, maxFeedbackMessage))
		if pattern := oneLine(smell.Pattern, 100); pattern != "" && !strings.Contains(text, pattern) {
			line += " (" + pattern + ")"
		}
		if text != "" {
			line += ": " + text
		}

		return line
	})
	if lowered {
		b.WriteString("Undo these and fix the cause instead. If one is really needed, say why in your commit message.")
	} else {
		b.WriteString("Keep only what the task really needs, and say why in your commit message.")
	}
	if slices.ContainsFunc(item.Smells, func(smell QueueSmell) bool { return smell.Kind == SmellDependency }) {
		b.WriteString("\nFor a new dependency: check that the package exists and is the one you meant, and keep it only if the task needs it.")
	}
	if slices.ContainsFunc(item.Smells, func(smell QueueSmell) bool { return smell.Kind == SmellLookalike }) {
		b.WriteString("\nFor a lookalike package name: check the spelling against the package it looks like, and use that one if you meant it.")
	}
	if slices.ContainsFunc(item.Smells, func(smell QueueSmell) bool { return smell.Kind == SmellSecret }) {
		// Alleen de soort en de plek; de waarde staat nergens in deze opdracht.
		b.WriteString("\nFor a possible secret: take it out of the code and read it from the environment or a secret store instead. Do not paste its value anywhere.")
	}

	return b.String()
}

// isPackageSmell zegt of een teken over pakketten gaat (100 en 104).
func isPackageSmell(smell QueueSmell) bool {
	return smell.Kind == SmellDependency || smell.Kind == SmellIndirectDependency || smell.Kind == SmellLookalike
}

// lowersTheBar zegt of een teken op een verlaagde lat wijst; een onbekende soort telt mee.
func lowersTheBar(smell QueueSmell) bool {
	return !isPackageSmell(smell) && smell.Kind != SmellSecret
}

// smellHeader is de eerste regel boven de tekens, zoals de kop op de kaart (merge-queue-text.ts).
func smellHeader(smells []QueueSmell, lowered bool) string {
	packages := slices.ContainsFunc(smells, isPackageSmell)
	secret := slices.ContainsFunc(smells, func(smell QueueSmell) bool { return smell.Kind == SmellSecret })
	switch {
	case lowered:
		return "Your branch may lower the bar to get past the checks:"
	case packages && secret:
		return "Your branch brings in new packages and may contain a secret:"
	case secret:
		return "Your branch may contain a secret:"
	default:
		return "Your branch brings in new packages:"
	}
}

// reviewFeedback noemt de bevindingen van Claude die ertoe doen: fouten en waarschuwingen.
func reviewFeedback(item QueueItem, base string) string {
	if item.Review == nil {
		return ""
	}

	var findings []QueueFinding
	for _, finding := range item.Review.Findings {
		if finding.Severity == "error" || finding.Severity == "warning" {
			findings = append(findings, finding)
		}
	}
	if len(findings) == 0 {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Claude reviewed what your branch brings into %s and found:\n", base)
	writeList(&b, findings, maxFeedbackFindings, func(finding QueueFinding) string {
		place := oneLine(finding.File, 300)
		if place != "" && finding.Line > 0 {
			place += fmt.Sprintf(":%d", finding.Line)
		}
		if place != "" {
			place += " "
		}

		return fmt.Sprintf("%s(%s): %s", place, finding.Severity, oneLine(finding.Message, maxFeedbackMessage))
	})

	return strings.TrimRight(b.String(), "\n")
}

// writeList schrijft hoogstens limit regels "- …", en daarna hoeveel er nog zijn.
func writeList[T any](b *strings.Builder, items []T, limit int, text func(T) string) {
	for i, item := range items {
		if i == limit {
			fmt.Fprintf(b, "- and %d more\n", len(items)-limit)

			break
		}
		fmt.Fprintf(b, "- %s\n", text(item))
	}
}

// terminalCodes zijn de escapecodes van een terminal: CSI (kleuren, de cursor), OSC (titels,
// links) en de korte ESC-reeksen.
var terminalCodes = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[P^_][^\x1b]*\x1b\\\\|\x1b[ -/]*[0-~]")

// cleanTerminalText maakt van wat een programma in een terminal schreef gewone tekst: zonder
// escapecodes, stuurtekens (behalve regeleinden en tabs) en witruimte aan het eind van een regel,
// en met van een regel die met \r overschreven werd, zoals een voortgangsbalk, alleen wat er het
// laatst stond.
// Onzichtbare opmaaktekens worden zichtbaar (textutil.Reveal): de tekst gaat naar een agent.
func cleanTerminalText(text string) string {
	text = strings.ToValidUTF8(text, "")
	text = terminalCodes.ReplaceAllString(text, "")
	text = strings.ReplaceAll(text, "\r\n", "\n")

	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if strings.Contains(line, "\r") {
			segments := strings.Split(line, "\r")
			line = segments[len(segments)-1]
			for j := len(segments) - 1; j >= 0 && strings.TrimSpace(line) == ""; j-- {
				line = segments[j]
			}
		}
		lines[i] = strings.TrimRight(strings.Map(func(r rune) rune {
			if r == '\t' || !unicode.IsControl(r) {
				return r
			}

			return -1
		}, textutil.Reveal(line)), " \t")
	}

	return strings.Join(lines, "\n")
}

// lastLines geeft het eind van text: hoogstens maxLines regels en maxBytes bytes, zonder lege
// regels aan het eind. cut zegt of er iets van het begin wegviel.
func lastLines(text string, maxLines, maxBytes int) (tail string, cut bool) {
	text = strings.TrimRight(text, " \t\n")
	if text == "" {
		return "", false
	}

	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines, cut = lines[len(lines)-maxLines:], true
	}
	tail = strings.Join(lines, "\n")

	if len(tail) > maxBytes {
		tail, cut = tail[len(tail)-maxBytes:], true
		// Niet midden in een teken, en liefst bij het begin van een regel.
		for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
			tail = tail[1:]
		}
		if newline := strings.IndexByte(tail, '\n'); newline >= 0 && newline < len(tail)-1 {
			tail = tail[newline+1:]
		}
	}

	return tail, cut
}

// codeFence is een rij backticks die langer is dan elke rij in text, zodat text er als geheel in
// past (zoals in CommonMark).
func codeFence(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}

	return strings.Repeat("`", max(3, longest+1))
}

// oneLine maakt van text één regel van hoogstens n tekens, zonder stuurtekens en met enkele
// spaties: voor gewone zinnen, zoals een bevinding van de review.
func oneLine(text string, n int) string {
	return textutil.Clip(strings.Join(strings.Fields(literalLine(text, -1)), " "), n)
}

// literalLine is text zoals hij is, maar zonder stuurtekens (die worden een spatie), met
// onzichtbare opmaaktekens zichtbaar (textutil.Reveal) en hoogstens n tekens (zonder grens bij
// n < 0): voor een commando of een pad, waarin elke spatie telt.
func literalLine(text string, n int) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}

		return r
	}, textutil.Reveal(strings.ToValidUTF8(text, "")))
	if n < 0 {
		return text
	}

	return textutil.Clip(text, n)
}

// feedbackID is een kort, willekeurig kenmerk voor een opdracht in de terminal.
func feedbackID() string {
	var random [3]byte
	_, _ = rand.Read(random[:]) //nolint:errcheck // crypto/rand faalt niet (Go 1.24+).

	return hex.EncodeToString(random[:])
}

// FeedbackDelivery zegt wat Send to agent deed.
type FeedbackDelivery struct {
	// Sent: de opdracht staat in de Claude Code van de agent, in een terminal van de app, en is
	// verstuurd.
	Sent bool `json:"sent"`
	// Terminal is de terminal van de app waarin Claude Code in die worktree draait; leeg als die er
	// niet is. Met Sent onwaar nam Claude Code de opdracht daar niet aan, bijvoorbeeld omdat hij
	// de gebruiker iets vraagt.
	Terminal string `json:"terminal"`
	// Prompt is de opdracht, voor het klembord als hij niet verstuurd is.
	Prompt string `json:"prompt"`
}

// agentTerminals zijn de terminals van de app; nil zonder worktrees of terminals.
func (s *WorktreeService) agentTerminals() *TerminalService {
	if s == nil {
		return nil
	}

	return s.terminals
}

// deliver geeft de agent in dir een opdracht. Draait hij in een terminal van de app, dan dient de app haar daar in;
// anders, of als Claude Code haar niet aannam, is er alleen de opdracht voor het klembord. prompt maakt de tekst: met een
// kenmerk, waaraan de terminal de echo herkent ("<kind> <kenmerk>"), en zonder voor het klembord. s mag nil zijn.
func (s *TerminalService) deliver(dir, kind string, prompt func(id string) string) FeedbackDelivery {
	delivery := FeedbackDelivery{Prompt: prompt("")}
	if s == nil {
		return delivery
	}

	id := feedbackID()
	terminal, sent := s.submit(dir, prompt(id), kind+" "+id)
	delivery.Terminal, delivery.Sent = terminal.ID, sent

	return delivery
}

// SendFeedback geeft de agent in de worktree op path de opdracht om te herstellen wat de wachtrij
// vond. Draait die agent in een terminal van de app, dan dient de app de opdracht daar in, zoals
// de gebruiker hem zou plakken en met Enter versturen. Anders, of als Claude Code hem niet
// aannam, is er alleen de opdracht, voor het klembord.
func (q *MergeQueue) SendFeedback(ctx context.Context, root, path string) (FeedbackDelivery, error) {
	list, err := q.List(ctx, root)
	if err != nil {
		return FeedbackDelivery{}, err
	}
	item, ok := findItem(list.Items, path)
	switch {
	case !ok:
		return FeedbackDelivery{}, &Error{Code: CodeNotFound, Detail: path}
	case item.Feedback == "":
		return FeedbackDelivery{}, &Error{Code: CodeNoQueueFeedback, Detail: item.Branch}
	}

	return q.worktrees.agentTerminals().deliver(item.Path, "request", func(id string) string {
		// Voor het klembord de tekst die de kaart toont.
		if id == "" {
			return item.Feedback
		}

		return feedbackPrompt(item, list.Base, id)
	}), nil
}

func findItem(items []QueueItem, path string) (QueueItem, bool) {
	for _, item := range items {
		if samePath(item.Path, path) {
			return item, true
		}
	}

	return QueueItem{}, false
}

// AgentFeedback is wat de wachtrij een agent over zijn eigen branch zegt (get_queue_feedback).
type AgentFeedback struct {
	// Worktree is de worktree van de agent; Base de branch waarin gemerged wordt.
	Worktree string `json:"worktree"`
	Base     string `json:"base"`
	// Queued: de branch staat in de wachtrij. Zonder zijn de velden hieronder leeg.
	Queued bool       `json:"queued"`
	Branch string     `json:"branch"`
	State  QueueState `json:"state"`
	// Position is de plaats in de rij, vanaf 1.
	Position int `json:"position"`
	// Feedback is de opdracht om te herstellen wat de wachtrij vond; leeg als er niets is.
	Feedback string `json:"feedback"`
	// Error is wat er buiten de branch om misging, zoals een git-fout bij de proef-merge.
	Error string `json:"error"`
	// Coverage is de opdracht voor de regels die geen test uitvoert (103, 120); leeg als die er niet zijn.
	Coverage string `json:"coverage"`
}

// AgentQueue geeft agents wat de merge-wachtrij over hun branch vond: de MCP-tool
// get_queue_feedback. Net als AgentReporter hoort hij niet bij de bindings van de frontend.
type AgentQueue struct {
	queue *MergeQueue
}

// NewAgentQueue maakt een AgentQueue voor de wachtrij queue.
func NewAgentQueue(queue *MergeQueue) *AgentQueue {
	return &AgentQueue{queue: queue}
}

// Feedback zegt hoe de branch van de worktree waar path in ligt ervoor staat in de wachtrij, met
// de opdracht als er iets te herstellen is. path is, zoals bij report_status, een absoluut pad in
// een worktree van een repository die in de app open is.
func (a *AgentQueue) Feedback(ctx context.Context, path string) (AgentFeedback, error) {
	if path == "" || !filepath.IsAbs(path) {
		return AgentFeedback{}, invalidArgument("worktree must be an absolute path")
	}
	root, worktree := a.queue.workspace.worktreeOf(ctx, path)
	if root == "" {
		return AgentFeedback{}, invalidArgument("not a worktree of a repository that is open in Git Client MX: " + textutil.Clip(path, 200))
	}

	list, err := a.queue.List(ctx, root)
	if err != nil {
		return AgentFeedback{}, err
	}

	result := AgentFeedback{Worktree: worktree, Base: list.Base}
	for i, item := range list.Items {
		if samePath(item.Path, worktree) {
			result.Queued, result.Branch, result.State, result.Position = true, item.Branch, item.State, i+1
			result.Feedback, result.Error = item.Feedback, item.Error
			if hasUncovered(item) {
				result.Coverage = coveragePrompt(item.Branch, list.Base, "", *item.Coverage)
			}
		}
	}

	return result, nil
}
