package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// De herhaalset (agent-setup, stap 8 van de infographic: "20 real past examples with correct answers"). De gebruiker markeert afgeronde
// taken uit de promptbibliotheek die goed afliepen. Na een wijziging aan CLAUDE.md, het model of de MCP-tools laat de app de hele set
// opnieuw door wegwerp-agents doen, vanaf de commit waarop de oorspronkelijke agent begon, en zegt hoeveel er slaagden (golden_run.go).
//
// Een taak komt alleen in aanmerking als de app weet waar hij begon (Base), hij via de merge-wachtrij landde en geen herstelronde
// kostte: alleen dan is wat destijds landde een redelijk "goed antwoord". Dat antwoord (de bestanden en de diff) wordt bij het markeren
// bevroren, want de branch kan later weg zijn.

const (
	// MaxGoldenTasks is hoeveel taken de set hoogstens heeft: elke run start al deze agents tegelijk.
	MaxGoldenTasks = 10
	// MaxGoldenRuns is hoeveel uitslagen een repository houdt; de oudste vallen weg.
	MaxGoldenRuns = 30
	// DefaultGoldenBar is de standaarddrempel in procenten: zoveel van de taken moet slagen.
	DefaultGoldenBar = 80
	// MinGoldenOverlap is het deel van de bestanden van de referentie, in procenten, dat een herhaling minstens moet raken.
	MinGoldenOverlap = 50

	// maxGoldenRefDiff is hoeveel tekens van de referentie-diff bewaard blijven, en meegaan naar Claude.
	maxGoldenRefDiff = 48 << 10
	// maxGoldenFiles is hoeveel bestanden de referentie en een uitslag onthouden.
	maxGoldenFiles = 200
	// maxGoldenTaskLabel is hoeveel tekens van de opdracht in een uitslag staan.
	maxGoldenTaskLabel = 140
)

// GoldenStore bewaart de set en de uitslagen, en leest de promptbibliotheek waaruit taken komen; in de desktop-app de instellingen.
type GoldenStore interface {
	GoldenTasks(repository string) ([]settings.GoldenTask, error)
	SetGoldenTasks(repository string, tasks []settings.GoldenTask) error
	GoldenRuns(repository string) ([]settings.GoldenRun, error)
	SetGoldenRuns(repository string, runs []settings.GoldenRun) error
	GoldenBar(repository string) (int, error)
	SetGoldenBar(repository string, bar int) error
	PromptRecords(repository string) ([]settings.PromptRecord, error)
}

// GoldenTaskInfo is een taak van de set, zonder de diff.
type GoldenTaskInfo struct {
	ID       string    `json:"id"`
	PromptID string    `json:"promptId"`
	Task     string    `json:"task"`
	Label    string    `json:"label"`
	Added    time.Time `json:"added"`
	// RefFiles zijn de bestanden van wat destijds landde.
	RefFiles []string `json:"refFiles"`
}

// GoldenCandidate is een opdracht uit de promptbibliotheek die in de set kan.
type GoldenCandidate struct {
	PromptID string    `json:"promptId"`
	Task     string    `json:"task"`
	Label    string    `json:"label"`
	Finished time.Time `json:"finished"`
}

// GoldenSet is wat het bord toont: de taken, wat erbij kan, de uitslagen (de nieuwste eerst) en de drempel.
type GoldenSet struct {
	Tasks      []GoldenTaskInfo     `json:"tasks"`
	Candidates []GoldenCandidate    `json:"candidates"`
	Runs       []settings.GoldenRun `json:"runs"`
	// Bar is de drempel in procenten.
	Bar int `json:"bar"`
}

// goldenEligible zegt of een opdracht in de set kan: via de wachtrij gemerged zonder herstelronde, met een bekende beginstand.
func goldenEligible(record settings.PromptRecord) bool {
	return record.Outcome == PromptMerged && record.Rounds == 0 && !record.Outside && git.ValidHash(record.Base) && strings.TrimSpace(record.Task) != ""
}

// goldenTaskLabel is het begin van een opdracht, op één regel.
func goldenTaskLabel(task string) string {
	return textutil.Cut(strings.Join(strings.Fields(task), " "), maxGoldenTaskLabel)
}

// goldenBar geeft de drempel van de repository, of de standaard.
func (s *GoldenService) goldenBar(main string) (int, error) {
	bar, err := s.store.GoldenBar(main)
	if err != nil {
		return 0, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if bar < 1 || bar > 100 {
		return DefaultGoldenBar, nil
	}

	return bar, nil
}

// List geeft de set van de repository in root.
func (s *GoldenService) List(ctx context.Context, root string) (GoldenSet, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return GoldenSet{}, err
	}

	tasks, err := s.store.GoldenTasks(main)
	if err != nil {
		return GoldenSet{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	runs, err := s.store.GoldenRuns(main)
	if err != nil {
		return GoldenSet{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	records, err := s.store.PromptRecords(main)
	if err != nil {
		return GoldenSet{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	bar, err := s.goldenBar(main)
	if err != nil {
		return GoldenSet{}, err
	}

	set := GoldenSet{Tasks: []GoldenTaskInfo{}, Candidates: []GoldenCandidate{}, Runs: slices.Clone(runs), Bar: bar}
	slices.Reverse(set.Runs)
	if set.Runs == nil {
		set.Runs = []settings.GoldenRun{}
	}

	marked := map[string]bool{}
	for _, task := range tasks {
		marked[task.PromptID] = true
		set.Tasks = append(set.Tasks, GoldenTaskInfo{
			ID: task.ID, PromptID: task.PromptID, Task: task.Task, Label: task.Label, Added: task.Added, RefFiles: task.RefFiles,
		})
	}
	// De nieuwste opdracht eerst: de records staan met de oudste eerst.
	for i := len(records) - 1; i >= 0; i-- {
		record := records[i]
		if goldenEligible(record) && !marked[record.ID] {
			set.Candidates = append(set.Candidates, GoldenCandidate{PromptID: record.ID, Task: record.Task, Label: record.Label, Finished: record.Finished})
		}
	}

	return set, nil
}

// Mark zet de opdracht met promptID in de set, met als referentie wat destijds landde. Het weigert een opdracht die niet in aanmerking komt,
// een volle set, en een opdracht waarvan de wijzigingen niet meer te vinden zijn (de branch is weg en er staat geen merge van in main).
func (s *GoldenService) Mark(ctx context.Context, root, promptID string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	records, err := s.store.PromptRecords(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	index := slices.IndexFunc(records, func(r settings.PromptRecord) bool { return r.ID == promptID })
	if index < 0 {
		return &Error{Code: CodeNotFound, Detail: promptID}
	}
	record := records[index]
	if !goldenEligible(record) {
		return invalidArgument("only a task that landed through the merge queue without repair rounds, from a branch this app started, can be in the set")
	}

	files, diff, err := s.reference(ctx, main, record)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tasks, err := s.store.GoldenTasks(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	switch {
	case slices.ContainsFunc(tasks, func(t settings.GoldenTask) bool { return t.PromptID == promptID }):
		return nil
	case len(tasks) >= MaxGoldenTasks:
		return invalidArgument("the set is full: take a task out first")
	}

	tasks = append(tasks, settings.GoldenTask{
		ID: lessonID(), PromptID: promptID, Task: record.Task, Label: record.Label, Base: record.Base,
		Added: time.Now().UTC(), RefFiles: files, RefDiff: diff,
	})
	if err := s.store.SetGoldenTasks(main, tasks); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// Unmark haalt de taak met id uit de set. De uitslagen van eerdere runs blijven staan.
func (s *GoldenService) Unmark(ctx context.Context, root, id string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tasks, err := s.store.GoldenTasks(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	kept := slices.DeleteFunc(slices.Clone(tasks), func(t settings.GoldenTask) bool { return t.ID == id })
	if len(kept) == len(tasks) {
		return &Error{Code: CodeNotFound, Detail: id}
	}
	if err := s.store.SetGoldenTasks(main, kept); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// SetBar bewaart de drempel in procenten, 1 tot en met 100.
func (s *GoldenService) SetBar(ctx context.Context, root string, bar int) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}
	if bar < 1 || bar > 100 {
		return invalidArgument("give a percentage from 1 to 100")
	}

	if err := s.store.SetGoldenBar(main, bar); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// reference zoekt wat de opdracht destijds opleverde: de wijzigingen van de branch sinds Base, of als de branch weg is de eerste-ouder-
// diff van de merge ervan in main. Het geeft de bestanden en de diff, ingekort en door redact.
func (s *GoldenService) reference(ctx context.Context, main string, record settings.PromptRecord) ([]string, string, error) {
	runner := s.workspace.git

	rng := ""
	if tip, err := runner.ResolveCommit(ctx, main, "refs/heads/"+record.Branch); err == nil && tip != record.Base {
		rng = record.Base + ".." + tip
	} else if out, err := runner.Read(ctx, main, "log", "--first-parent", "--merges", "-n", "1", "--format=%H", "--fixed-strings", "--grep=Merge branch '"+record.Branch+"'", "HEAD"); err == nil {
		if merge := strings.TrimSpace(string(out)); git.ValidHash(merge) {
			rng = merge + "^1.." + merge
		}
	}
	if rng == "" {
		return nil, "", invalidArgument("the changes of this task can no longer be found: its branch is gone and no merge of it is in main")
	}

	names, err := runner.Read(ctx, main, "diff", "--name-only", "-z", "--no-renames", rng, "--")
	if err != nil {
		return nil, "", toError(err)
	}
	files := []string{}
	for _, name := range strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00") {
		if name != "" && len(files) < maxGoldenFiles {
			files = append(files, name)
		}
	}
	if len(files) == 0 {
		return nil, "", invalidArgument("this task changed no files, so there is nothing to compare a repeat with")
	}

	diff, err := runner.Read(ctx, main, "diff", "--no-color", "--no-ext-diff", "--no-renames", rng, "--")
	if err != nil {
		return nil, "", toError(err)
	}

	return files, textutil.Cut(redact.Secrets(strings.ToValidUTF8(string(diff), "�")), maxGoldenRefDiff), nil
}
