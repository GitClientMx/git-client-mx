package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Promptbibliotheek per repository (docs/ONTWIKKELEN.md, 63) met het model erbij (64, eerste stap).
// Bij elke agent-branch die New agent of de taakrij maakt, bewaart de app de opdracht. Later komen
// het model (uit de sessie van Claude Code) en de uitkomst erbij: gemerged via de wachtrij (met het
// aantal herstelrondes), afgewezen met Reject, of nog open. Dit is alleen bewaren en tonen: de app
// zegt niet welke opdracht goed is, en kent hier geen Claude.
//
// De lijst staat lokaal in de instellingen van de app, per repository. De opdracht gaat bij het
// bewaren door redact.Secrets.

const (
	// PromptOpen is een opdracht waarvan de branch nog niet landde en niet is afgewezen.
	PromptOpen = "open"
	// PromptMerged is een opdracht waarvan de branch via de merge-wachtrij landde.
	PromptMerged = "merged"
	// PromptRejected is een opdracht waarvan de branch in de wachtrij is afgewezen.
	PromptRejected = "rejected"

	// MaxPromptRecords is hoeveel opdrachten een repository houdt; de oudste vallen weg.
	MaxPromptRecords = 200
	// MaxPromptText is hoe lang een bewaarde opdracht mag zijn, in tekens.
	MaxPromptText = 2000
	// MinPromptSample is hoeveel afgeronde opdrachten (gemerged of afgewezen) de bibliotheek minstens
	// moet hebben voordat de aantallen iets zeggen; eronder zegt de lijst "te weinig gegevens".
	MinPromptSample = 5
)

// PromptStore bewaart per repository de opdrachten; in de desktop-app de instellingen.
type PromptStore interface {
	PromptRecords(repository string) ([]settings.PromptRecord, error)
	SetPromptRecords(repository string, records []settings.PromptRecord) error
}

// PromptSampleStore is de store die ook de drempel per repository bewaart. Het is een aparte interface:
// een store zonder deze methoden houdt de standaard MinPromptSample.
type PromptSampleStore interface {
	PromptMinSample(repository string) (int, error)
	SetPromptMinSample(repository string, n int) error
}

const (
	// MaxPromptMinSample is de hoogste drempel die de gebruiker kan instellen.
	MaxPromptMinSample = 100
)

// PromptCounts telt de opdrachten per uitkomst.
type PromptCounts struct {
	Open int `json:"open"`
	// Clean zijn de gemergede opdrachten zonder herstelronde, Repaired die met een of meer.
	Clean    int `json:"clean"`
	Repaired int `json:"repaired"`
	Rejected int `json:"rejected"`
	// Outside zijn de opdrachten waarvan de branch buiten de wachtrij in main belandde: gemerged, maar het
	// aantal herstelrondes is onbekend, dus ze tellen niet als Clean en niet als Repaired.
	Outside int `json:"outside"`
}

// PromptLibrary is de bibliotheek van een repository.
type PromptLibrary struct {
	// Records staan met de nieuwste eerst.
	Records []settings.PromptRecord `json:"records"`
	Counts  PromptCounts            `json:"counts"`
	// Finished is het aantal afgeronde opdrachten; Enough zegt of dat MinSample haalt. Eronder zijn
	// de aantallen te klein om iets uit af te leiden.
	Finished  int  `json:"finished"`
	MinSample int  `json:"minSample"`
	Enough    bool `json:"enough"`
	// Labels is het overzicht per soort taak (zie prompt_labels.go), Suggestions de suggesties voor
	// New agent van de labels met genoeg gegevens.
	Labels      []PromptLabel      `json:"labels"`
	Suggestions []PromptSuggestion `json:"suggestions"`
}

// PromptService bewaart en toont de opdrachten per repository.
type PromptService struct {
	workspace *Workspace
	store     PromptStore

	mu sync.Mutex
}

// NewPromptService maakt een PromptService, en geeft hem aan worktrees (die de opdracht bij het maken
// van een agent doorgeeft) en queue (die de uitkomst doorgeeft). Het gedrag van beide verandert er
// niet door.
func NewPromptService(workspace *Workspace, store PromptStore, worktrees *WorktreeService, queue *MergeQueue) *PromptService {
	s := &PromptService{workspace: workspace, store: store}
	if worktrees != nil {
		worktrees.prompts = s
	}
	if queue != nil {
		queue.prompts = s
	}

	return s
}

// RecordModels laat de bibliotheek het model onthouden waarmee Claude Code in een agent-worktree
// begon. Een functie en geen methode van een service: zo wordt hij geen binding voor de frontend.
func RecordModels(terminals *TerminalService, prompts *PromptService) {
	terminals.onSession(func(terminal Terminal, model string) {
		prompts.recordModel(terminal.Path, model)
	})
}

// List geeft de bibliotheek van de repository in root.
func (s *PromptService) List(ctx context.Context, root string) (PromptLibrary, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return PromptLibrary{}, err
	}

	records, err := s.store.PromptRecords(main)
	if err != nil {
		return PromptLibrary{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	records = s.reconcile(ctx, main, root, records)

	return PromptLibraryWith(records, s.minSample(main)), nil
}

// MinSample is de drempel van de repository in root: hoeveel afgeronde opdrachten de aantallen minstens
// nodig hebben. Zonder eigen instelling is dat MinPromptSample.
func (s *PromptService) MinSample(ctx context.Context, root string) (int, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return 0, err
	}

	return s.minSample(main), nil
}

// SetMinSample stelt de drempel van de repository in root in, van 1 tot MaxPromptMinSample; 0 zet hem
// terug op de standaard.
func (s *PromptService) SetMinSample(ctx context.Context, root string, n int) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}
	if n < 0 || n > MaxPromptMinSample {
		return invalidArgument(fmt.Sprintf("the threshold is 1 to %d, or 0 for the default", MaxPromptMinSample))
	}
	store, ok := s.store.(PromptSampleStore)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "the threshold can only be changed in the desktop app"}
	}
	if err := store.SetPromptMinSample(main, n); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// minSample is de drempel van de repository met hoofdwerkmap main; de standaard als er geen is.
func (s *PromptService) minSample(main string) int {
	if store, ok := s.store.(PromptSampleStore); ok {
		if n, err := store.PromptMinSample(main); err == nil && n > 0 {
			return min(n, MaxPromptMinSample)
		}
	}

	return MinPromptSample
}

// Remove haalt de opdracht met id uit de bibliotheek.
func (s *PromptService) Remove(ctx context.Context, root, id string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	return s.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) {
		kept := slices.DeleteFunc(slices.Clone(records), func(r settings.PromptRecord) bool { return r.ID == id })
		if len(kept) == len(records) {
			return nil, &Error{Code: CodeNotFound, Detail: id}
		}

		return kept, nil
	})
}

// PromptLibraryOf zet records (de oudste eerst) om naar de bibliotheek voor de gebruiker: de nieuwste
// eerst, met de aantallen per uitkomst. Vaste telling, geen oordeel.
func PromptLibraryOf(records []settings.PromptRecord) PromptLibrary {
	return PromptLibraryWith(records, MinPromptSample)
}

// PromptLibraryWith is PromptLibraryOf met een eigen drempel minSample (minstens 1).
func PromptLibraryWith(records []settings.PromptRecord, minSample int) PromptLibrary {
	minSample = max(minSample, 1)
	library := PromptLibrary{Records: slices.Clone(records), MinSample: minSample}
	slices.Reverse(library.Records)
	if library.Records == nil {
		library.Records = []settings.PromptRecord{}
	}

	for _, r := range records {
		switch {
		case r.Outcome == PromptRejected:
			library.Counts.Rejected++
		case r.Outcome == PromptMerged && r.Outside:
			library.Counts.Outside++
		case r.Outcome == PromptMerged && r.Rounds == 0:
			library.Counts.Clean++
		case r.Outcome == PromptMerged:
			library.Counts.Repaired++
		default:
			library.Counts.Open++
		}
	}
	library.Finished = library.Counts.Clean + library.Counts.Repaired + library.Counts.Rejected + library.Counts.Outside
	library.Enough = library.Finished >= minSample
	library.Labels, library.Suggestions = labelsOf(records, minSample)
	if library.Suggestions == nil {
		library.Suggestions = []PromptSuggestion{}
	}

	return library
}

// recordTask bewaart de opdracht van de agent-branches met paden paths (in dezelfde volgorde): voor
// elke poging een eigen regel. Een fout houdt het maken van de agent niet tegen; hij komt in het log.
func (s *PromptService) recordTask(ctx context.Context, root, task, label string, branches, paths []string) {
	task = textutil.Cut(redact.Secrets(strings.TrimSpace(task)), MaxPromptText)
	label = NormalizeLabel(label)
	if s == nil || task == "" {
		return
	}

	main, err := s.workspace.mainWorktree(ctx, root)
	if err == nil {
		now := time.Now().UTC()
		err = s.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) {
			for i, branch := range branches {
				// Zonder Base (git faalde) blijft de opdracht open: reconcile laat zo'n regel met rust.
				base, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
				if err != nil {
					slog.Warn("prompt library", "action", "resolve base", "branch", branch, "error", err)
					base = ""
				}
				// Een branch die er opnieuw met dezelfde naam komt, vervangt zijn oude regel.
				records = slices.DeleteFunc(records, func(r settings.PromptRecord) bool { return r.Branch == branch })
				records = append(records, settings.PromptRecord{
					ID: lessonID(), Branch: branch, Path: paths[i], Base: base, Task: task, Label: label, Created: now, Outcome: PromptOpen,
				})
			}
			if len(records) > MaxPromptRecords {
				records = records[len(records)-MaxPromptRecords:]
			}

			return records, nil
		})
	}
	if err != nil {
		slog.Warn("prompt library", "action", "record task", "error", err)
	}
}

// recordModel onthoudt het model bij de opdracht van de agent in de worktree op path.
func (s *PromptService) recordModel(path, model string) {
	model = strings.TrimSpace(model)
	if s == nil || model == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	root, worktree := s.workspace.worktreeOf(ctx, path)
	if root == "" {
		return
	}
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return
	}

	_ = s.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) { //nolint:errcheck // Zonder model blijft de regel gewoon staan.
		if i := lastOpen(records, func(r settings.PromptRecord) bool { return samePath(r.Path, worktree) }); i >= 0 {
			records[i].Model = textutil.Cut(model, 100)
		}

		return records, nil
	})
}

// finish geeft de open opdracht van branch in de repository met hoofdwerkmap main zijn uitkomst.
// Een branch zonder opdracht in de bibliotheek (niet via de app gemaakt) doet niets.
func (s *PromptService) finish(main, branch, outcome string, rounds int) {
	if s == nil {
		return
	}

	err := s.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) {
		if i := lastOpen(records, func(r settings.PromptRecord) bool { return r.Branch == branch }); i >= 0 {
			records[i].Outcome = outcome
			records[i].Rounds = max(rounds, 0)
			records[i].Finished = time.Now().UTC()
		}

		return records, nil
	})
	if err != nil {
		slog.Warn("prompt library", "action", "finish", "branch", branch, "error", err)
	}
}

// lastOpen is de index van de laatste open regel waarvoor match waar is; -1 als er geen is.
func lastOpen(records []settings.PromptRecord, match func(settings.PromptRecord) bool) int {
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].Outcome == PromptOpen && match(records[i]) {
			return i
		}
	}

	return -1
}

// update past de opdrachten van de repository met hoofdwerkmap main aan onder het slot.
// forget haalt de opdrachten van deze branches uit de bibliotheek: wegwerp-agents, zoals de herhalingen van de herhaalset, horen er niet in.
// Zonder PromptService, of zonder dat er iets te vergeten valt, doet het niets; een fout komt in het log.
func (s *PromptService) forget(main string, branches []string) {
	if s == nil || len(branches) == 0 {
		return
	}

	err := s.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) {
		return slices.DeleteFunc(slices.Clone(records), func(r settings.PromptRecord) bool { return slices.Contains(branches, r.Branch) }), nil
	})
	if err != nil {
		slog.Warn("prompt library", "action", "forget", "error", err)
	}
}

func (s *PromptService) update(main string, edit func([]settings.PromptRecord) ([]settings.PromptRecord, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.store.PromptRecords(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	records, err = edit(records)
	if err != nil {
		return err
	}
	if err := s.store.SetPromptRecords(main, records); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}
