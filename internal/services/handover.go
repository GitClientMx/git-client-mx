package services

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// Een overdracht tussen agents (roadmap 83). Loopt een agent vast, of raakt zijn context vol, dan
// stelt de app uit wat ze al weet een notitie samen voor de volgende: de opdracht, de commits tot nu
// toe, de ongecommitte wijzigingen, de laatste opdrachten uit de tijdlijn (41) en de laatste fout
// uit de wachtrij (22). Zonder Claude en zonder iets te verzinnen: wat de app niet weet, ontbreekt.
// De gebruiker ziet de notitie, past hem aan, en plakt hem of start er een nieuwe agent mee, via
// dezelfde route als de taakrij (CreateAgents en StartTaskInApp).

const (
	// maxHandoverCommits en maxHandoverFiles: zoveel commits en bestanden hoogstens; de rest als
	// "and N more".
	maxHandoverCommits = 20
	maxHandoverFiles   = 30
	// maxHandoverPrompts is hoeveel van de laatste opdrachten uit de tijdlijn erin komen.
	maxHandoverPrompts = 5
	// maxHandoverRequests en maxHandoverApproaches houden de opdracht kort.
	maxHandoverRequests   = 5
	maxHandoverApproaches = 3
	// maxHandoverLine is het langste stuk tekst van een opdracht of een aanpak, in tekens.
	maxHandoverLine = 400
	// maxHandoverOutputLines en maxHandoverOutputBytes: zoveel van het eind van de testuitvoer.
	maxHandoverOutputLines = 25
	maxHandoverOutputBytes = 1500
)

// Handover is de overdrachtsnotitie voor een agent.
type Handover struct {
	// Path is de worktree van de agent die overdraagt; Name de naam van de map, Branch zijn branch.
	Path   string `json:"path"`
	Name   string `json:"name"`
	Branch string `json:"branch"`
	// Note is de notitie, in het Engels: hij is bedoeld als eerste opdracht voor een nieuwe agent, en
	// past binnen MaxAgentTask. Leeg als de app niets weet om over te dragen.
	Note string `json:"note"`
	// Sections zijn de titels van de delen die erin staan, in volgorde.
	Sections []string `json:"sections"`
	// Parts zijn die delen met hun tekst, zoals ze in Note staan (ingekort als dat nodig was). De
	// samenvatting door Claude (assistant.BuildHandoverSummaryPrompt) stuurt ze apart, zodat de gebruiker een
	// deel kan doorstrepen; ze splitsen uit Note zou stuk gaan op een regel met "## " in de testuitvoer.
	Parts []HandoverPart `json:"parts"`
	// Truncated zegt dat er delen zijn ingekort of weggelaten om binnen MaxAgentTask te blijven.
	Truncated bool `json:"truncated"`
}

// HandoverPart is één deel van de notitie: de titel en de tekst eronder.
type HandoverPart struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

// HandoverService stelt overdrachtsnotities samen.
type HandoverService struct {
	workspace *Workspace
	worktrees *WorktreeService
	dossiers  *DossierService
	snapshots *SnapshotService
}

// NewHandoverService maakt een HandoverService.
func NewHandoverService(workspace *Workspace, worktrees *WorktreeService, dossiers *DossierService, snapshots *SnapshotService) *HandoverService {
	return &HandoverService{workspace: workspace, worktrees: worktrees, dossiers: dossiers, snapshots: snapshots}
}

// handoverSection is een deel van de notitie. Priority bepaalt wat blijft als de notitie te lang
// wordt: het laagste getal blijft het langst.
type handoverSection struct {
	title    string
	body     string
	priority int
}

// Note stelt de notitie samen voor de agent in de worktree op path. Een deel dat niet te lezen is
// (bijvoorbeeld de commits van een worktree zonder branch) ontbreekt; alleen een onbekende
// worktree is een fout.
func (s *HandoverService) Note(ctx context.Context, root, path string) (Handover, error) {
	wt, err := s.worktrees.find(ctx, root, path)
	if err != nil {
		return Handover{}, err
	}
	if wt.Prunable {
		return Handover{}, &Error{Code: CodeNotFound, Detail: wt.Path}
	}

	result := Handover{Path: wt.Path, Name: filepath.Base(wt.Path), Branch: wt.Branch}

	// Het dossier weigert de hoofdwerkmap en een worktree zonder commits tegenover de basis: dan zijn
	// de commits, de opdracht en de wachtrij er gewoon niet.
	var dossier *MergeDossier
	if found, err := s.dossiers.Dossier(ctx, root, wt.Path); err == nil {
		dossier = &found
	}

	var sections []handoverSection
	add := func(title, body string, priority int) {
		if strings.TrimSpace(body) != "" {
			sections = append(sections, handoverSection{title: title, body: body, priority: priority})
		}
	}

	prompts := s.promptsOf(ctx, root, wt.Path)

	if dossier != nil {
		add("The task", taskPart(*dossier, prompts), 1)
		add("Commits so far", commitsPart(*dossier), 3)
	} else {
		add("The task", taskPart(MergeDossier{}, prompts), 1)
	}
	add("Uncommitted changes", s.changesPart(ctx, wt.Path), 4)
	if dossier != nil {
		add("Last report of the agent", statusPart(*dossier), 5)
		add("What failed", failurePart(*dossier), 2)
	}
	add("Recent prompts to the agent, oldest first", promptsPart(prompts), 6)

	text, kept, truncated := assembleHandover(wt.Branch, dossier, sections)
	result.Note, result.Truncated = redact.Secrets(text), truncated
	result.Sections = make([]string, 0, len(kept))
	result.Parts = make([]HandoverPart, 0, len(kept))
	for _, part := range kept {
		result.Sections = append(result.Sections, part.Title)
		result.Parts = append(result.Parts, HandoverPart{Title: part.Title, Text: redact.Secrets(part.Text)})
	}

	return result, nil
}

// Snapshot maakt een verse snapshot van het ongecommitte werk in de worktree op path, vlak voordat een
// nieuwe agent het overneemt (dezelfde of een andere worktree). De notitie noemt de bestanden, maar niet
// hun inhoud: de snapshot is het punt waar de gebruiker naar terug kan als de nieuwe agent het werk
// verknoeit. Onwaar als er niets te bewaren was: geen ongecommit werk, of hetzelfde als de vorige snapshot.
func (s *HandoverService) Snapshot(ctx context.Context, root, path string) (bool, error) {
	wt, err := s.worktrees.find(ctx, root, path)
	if err != nil {
		return false, err
	}
	if wt.Prunable {
		return false, &Error{Code: CodeNotFound, Detail: wt.Path}
	}

	hash, err := s.workspace.takeSnapshot(ctx, wt.Path, SnapshotHandover)

	return hash != "", toError(err)
}

// promptsOf geeft de opdrachten uit de tijdlijn van de worktree, de oudste eerst.
func (s *HandoverService) promptsOf(ctx context.Context, root, worktree string) []Snapshot {
	list, err := s.snapshots.List(ctx, root)
	if err != nil {
		return nil
	}

	var prompts []Snapshot
	for _, snapshot := range list {
		if snapshot.Reason == SnapshotPrompt && snapshot.Prompt != "" && samePath(snapshot.Worktree, worktree) {
			prompts = append(prompts, snapshot)
		}
	}
	// De lijst is de nieuwste eerst; de notitie leest van oud naar nieuw.
	slices.Reverse(prompts)

	return prompts
}

// taskPart is de opdracht zoals de app hem kent: de vragen uit record_intent. Zijn die er niet, dan
// de eerste opdracht uit de tijdlijn, als die er is.
func taskPart(dossier MergeDossier, prompts []Snapshot) string {
	var b strings.Builder

	for i, request := range dossier.Requests {
		if i == maxHandoverRequests {
			fmt.Fprintf(&b, "- and %d more\n", len(dossier.Requests)-maxHandoverRequests)

			break
		}
		fmt.Fprintf(&b, "- %s\n", oneLine(request.Request, maxHandoverLine))
		for j, approach := range request.Approaches {
			if j == maxHandoverApproaches {
				break
			}
			fmt.Fprintf(&b, "  Approach: %s\n", oneLine(approach, maxHandoverLine))
		}
	}
	if b.Len() == 0 && len(prompts) > 0 {
		fmt.Fprintf(&b, "The first prompt on record, cut short:\n- %s\n", oneLine(prompts[0].Prompt, maxHandoverLine))
	}

	return strings.TrimRight(b.String(), "\n")
}

// commitsPart zijn de commits van de branch sinds de basis, de oudste eerst.
func commitsPart(dossier MergeDossier) string {
	if len(dossier.Commits) == 0 {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "On %s since %s (%s..%s):\n", oneLine(dossier.Branch, 100), oneLine(dossier.Base, 100), git.ShortHash(dossier.BaseCommit), git.ShortHash(dossier.Head))
	writeList(&b, dossier.Commits, maxHandoverCommits, func(commit DossierCommit) string {
		return git.ShortHash(commit.Hash) + " " + oneLine(commit.Subject, maxSubject*2)
	})
	if dossier.More > 0 {
		fmt.Fprintf(&b, "- and %d older or further commits not listed\n", dossier.More)
	}

	return strings.TrimRight(b.String(), "\n")
}

// changesPart zijn de bestanden met wijzigingen die nog niet gecommit zijn.
func (s *HandoverService) changesPart(ctx context.Context, worktree string) string {
	status, err := s.workspace.git.Status(ctx, worktree)
	if err != nil || len(status.Files) == 0 {
		return ""
	}

	var b strings.Builder
	writeList(&b, status.Files, maxHandoverFiles, func(file git.FileStatus) string {
		return changeWord(file) + " " + literalLine(file.Path, 300)
	})

	return strings.TrimRight(b.String(), "\n")
}

// changeWord is één woord voor wat er met het bestand is: een conflict, anders de wijziging in de
// werkmap, anders die in de index.
func changeWord(file git.FileStatus) string {
	switch {
	case file.Conflict != git.ConflictNone:
		return "conflict"
	case file.Unstaged != git.ChangeNone:
		return string(file.Unstaged)
	case file.Staged != git.ChangeNone:
		return string(file.Staged)
	}

	return "changed"
}

// statusPart is de laatste melding van de agent via report_status.
func statusPart(dossier MergeDossier) string {
	status := dossier.Status
	if status == nil {
		return ""
	}

	text := string(status.State)
	if message := oneLine(status.Message, maxHandoverLine); message != "" {
		text += ": " + message
	}

	return text
}

// failurePart is wat de wachtrij zei over de branch: conflicten, de tests, de smells en de review.
// Het eind van de testuitvoer is korter dan in de opdracht die Send to agent geeft: de notitie heeft
// meer te dragen.
func failurePart(dossier MergeDossier) string {
	item := dossier.Queue
	if item == nil || (item.State != QueueConflict && item.State != QueueFailed && item.State != QueueReady) {
		return ""
	}

	base := dossier.Base
	if base == "" {
		base = "the base branch"
	}

	var parts []string
	for _, part := range []feedbackPart{conflictFeedback, handoverTestFeedback, smellFeedback, reviewFeedback} {
		if text := part(*item, base); text != "" {
			parts = append(parts, text)
		}
	}
	if item.Error != "" {
		parts = append(parts, "The merge queue itself hit a problem: "+oneLine(item.Error, maxHandoverLine))
	}

	return strings.Join(parts, "\n\n")
}

// handoverTestFeedback is testFeedback met een korter eind van de uitvoer.
func handoverTestFeedback(item QueueItem, base string) string {
	test := item.Test
	// Zoals testFeedback: een voorlopig rood achter een voorganger telt nog niet.
	if test == nil || test.Passed || (test.ExitCode < 0 && !test.TimedOut) || len(item.Behind) > 0 {
		return ""
	}

	var b strings.Builder
	if test.TimedOut {
		fmt.Fprintf(&b, "The tests did not finish on the trial merge into %s.", base)
	} else {
		fmt.Fprintf(&b, "The tests failed on the trial merge into %s (exit code %d).", base, test.ExitCode)
	}
	fmt.Fprintf(&b, " %s: %s", testCommandLabel(*test), literalLine(test.Command, MaxTestCommand))

	output, cut := lastLines(cleanTerminalText(test.Output), maxHandoverOutputLines, maxHandoverOutputBytes)
	if output == "" {
		return b.String() + "\nIt wrote no output."
	}
	if cut {
		b.WriteString("\nThe end of its output:\n")
	} else {
		b.WriteString("\nIts output:\n")
	}
	fence := codeFence(output)
	b.WriteString(fence + "\n" + output + "\n" + fence)

	return b.String()
}

// promptsPart zijn de laatste opdrachten uit de tijdlijn.
func promptsPart(prompts []Snapshot) string {
	if len(prompts) == 0 {
		return ""
	}

	prompts = prompts[max(0, len(prompts)-maxHandoverPrompts):]

	var b strings.Builder
	for _, prompt := range prompts {
		fmt.Fprintf(&b, "- %s %s\n", prompt.Time.Local().Format("2006-01-02 15:04"), oneLine(prompt.Prompt, maxHandoverLine))
	}

	return strings.TrimRight(b.String(), "\n")
}

const (
	handoverIntro = "You take over work that a previous agent started in this worktree. This note was put together by " +
		"Git Client MX from what it recorded; the previous agent did not write it, so check it against the code."
	handoverOutro = "Start by reading the commits and the uncommitted changes above. Do not redo what is already " +
		"committed, and do not repeat an approach that is listed as failing: look for another one."
)

// assembleHandover zet de delen achter elkaar, in de volgorde waarin ze binnenkomen, en houdt de
// notitie binnen MaxAgentTask: past een deel niet meer, dan wordt het ingekort of laat het los,
// het deel met het hoogste getal als eerste. Zonder delen is de notitie leeg.
func assembleHandover(branch string, dossier *MergeDossier, sections []handoverSection) (note string, kept []HandoverPart, truncated bool) {
	if len(sections) == 0 {
		return "", []HandoverPart{}, false
	}

	header := "# Handover from a previous agent\n\n" + handoverIntro
	if branch != "" {
		header += "\n\nBranch: " + oneLine(branch, 100)
		if dossier != nil && dossier.Base != "" {
			header += " (base " + oneLine(dossier.Base, 100) + ")"
		}
	}

	budget := MaxAgentTask - utf8.RuneCountInString(header) - utf8.RuneCountInString(handoverOutro) - 8
	body := make([]string, len(sections))
	keep := make([]bool, len(sections))

	order := make([]int, len(sections))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return sections[a].priority - sections[b].priority })

	for _, i := range order {
		text := "## " + sections[i].title + "\n" + sections[i].body
		size := utf8.RuneCountInString(text) + 2

		switch {
		case size <= budget:
			body[i], keep[i], budget = text, true, budget-size
		case budget > 300:
			body[i], keep[i], truncated = textutil.Clip(text, budget-2), true, true
			budget = 0
		default:
			truncated = true
		}
	}

	parts := []string{header}
	kept = []HandoverPart{}
	for i := range sections {
		if keep[i] {
			parts = append(parts, body[i])
			kept = append(kept, HandoverPart{Title: sections[i].title, Text: strings.TrimPrefix(body[i], "## "+sections[i].title+"\n")})
		}
	}
	parts = append(parts, handoverOutro)

	return strings.Join(parts, "\n\n"), kept, truncated
}
