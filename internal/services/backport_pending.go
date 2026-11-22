package services

import (
	"context"
	"path/filepath"
	"strings"

	"git-client-mx/internal/git"
)

// Backports die niet in één keer af waren (roadmap 86, het conflictgeval). Zo'n backport laat een
// wegwerp-worktree onder de trials-map achter met de backport-branch erin, de cherry-pick halverwege.
// Pending vindt ze terug, ook na een herstart van de app; Finish rondt een opgeloste af en Abort breekt er
// een af. De app verwijdert er nooit een uit zichzelf: de dialoog toont ze en de gebruiker kiest.

// backportDirPrefix begint de mapnaam van de worktree van een backport, zodat de opruiming van oude
// proeven (RemoveStaleTrials) hem laat staan.
const backportDirPrefix = "backport-"

// BackportPendingState is hoe ver een achtergebleven backport is.
type BackportPendingState string

// De standen van een achtergebleven backport.
const (
	// BackportPendingConflict: de cherry-pick staat halverwege, er is een conflict op te lossen.
	BackportPendingConflict BackportPendingState = "conflict"
	// BackportPendingReady: er loopt niets meer; de commits staan op de branch. Afronden kan.
	BackportPendingReady BackportPendingState = "ready"
	// BackportPendingMissing: de map van de worktree is weg; alleen opruimen kan nog.
	BackportPendingMissing BackportPendingState = "missing"
)

// PendingBackport is een backport waarvan de worktree nog bestaat.
type PendingBackport struct {
	// Worktree is het pad van de wegwerp-worktree; dat is wat de app als tab opent.
	Worktree string `json:"worktree"`
	// Branch is de backport-branch, Target de doeltak waar hij op begon (uit de naam van de branch).
	Branch string               `json:"branch"`
	Target string               `json:"target"`
	State  BackportPendingState `json:"state"`
	// Files zijn de bestanden in conflict, bij de stand conflict.
	Files []string `json:"files"`
}

// Pending geeft de achtergebleven backports van de repository root: de worktrees onder de trials-map met
// een backport-branch erin. Het verandert niets.
func (s *BackportService) Pending(ctx context.Context, root string) ([]PendingBackport, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	list, err := s.pending(ctx, root)
	if err != nil {
		return nil, err
	}

	return list, nil
}

// Finish rondt een opgeloste backport af: de worktree gaat weg, de branch blijft. Het kan alleen als de
// cherry-pick klaar is en er niets onopgeslagen in de worktree staat. Zoals bij een schone backport komt er
// een regel in Ongedaan maken. Een tab die de worktree open heeft, moet de frontend eerst sluiten.
func (s *BackportService) Finish(ctx context.Context, root, worktree string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	item, err := s.findPending(ctx, root, worktree)
	if err != nil {
		return err
	}
	if item.State != BackportPendingReady {
		return invalidArgument("the cherry-pick is not finished yet")
	}
	if !s.workspace.worktreeIsClean(ctx, item.Worktree) {
		return invalidArgument("the backport worktree has changes that are not committed")
	}

	tip, err := s.workspace.git.Head(ctx, item.Worktree)
	if err != nil {
		return toError(err)
	}

	removeTrialWorktree(s.workspace.git, root, item.Worktree)

	s.workspace.record(ctx, root, undoRecord{
		Kind:  UndoBackport,
		Title: "Backport to \"" + item.Target + "\" on \"" + item.Branch + "\"",
		Name:  item.Branch,
		Hash:  tip.Commit,
	})

	return nil
}

// Abort breekt een achtergebleven backport af: een cherry-pick die nog loopt wordt afgebroken, en de
// worktree en de branch gaan weg. De doeltak en de werkmap van de gebruiker blijven zoals ze waren. Een tab
// die de worktree open heeft, moet de frontend eerst sluiten.
func (s *BackportService) Abort(ctx context.Context, root, worktree string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	item, err := s.findPending(ctx, root, worktree)
	if err != nil {
		return err
	}

	if item.State == BackportPendingConflict {
		// Mislukt het afbreken, dan gaat de worktree er toch af.
		_ = s.workspace.git.AbortOperation(ctx, item.Worktree, git.OperationCherryPick) //nolint:errcheck // Zie hierboven.
	}

	removeTrialWorktree(s.workspace.git, root, item.Worktree)

	if err := s.workspace.git.DeleteBranch(ctx, root, item.Branch, true); err != nil {
		return toError(err)
	}

	return nil
}

// pending zoekt de achtergebleven backports; root moet al gecontroleerd zijn.
func (s *BackportService) pending(ctx context.Context, root string) ([]PendingBackport, error) {
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	list := []PendingBackport{}
	for _, wt := range worktrees {
		if wt.Bare || !isTrial(wt.Path, s.trials) || !strings.HasPrefix(filepath.Base(wt.Path), backportDirPrefix) {
			continue
		}
		rest, ok := strings.CutPrefix(wt.Branch, backportPrefix)
		if !ok {
			continue
		}
		target := rest
		if i := strings.LastIndex(rest, "/"); i >= 0 {
			target = rest[:i]
		}

		item := PendingBackport{Worktree: wt.Path, Branch: wt.Branch, Target: target, State: BackportPendingReady, Files: []string{}}
		switch op, opErr := s.workspace.git.Operation(ctx, wt.Path); {
		case wt.Prunable:
			item.State = BackportPendingMissing
		case opErr == nil && op.Kind != git.OperationNone:
			item.State = BackportPendingConflict
			item.Files = nonNil(s.conflictFiles(ctx, wt.Path))
		}

		list = append(list, item)
	}

	return list, nil
}

// findPending zoekt de achtergebleven backport met deze worktree. Het pad komt van de frontend, die niet
// vertrouwd wordt: alleen een worktree uit Pending is goed.
func (s *BackportService) findPending(ctx context.Context, root, worktree string) (PendingBackport, error) {
	list, err := s.pending(ctx, root)
	if err != nil {
		return PendingBackport{}, err
	}

	for _, item := range list {
		if samePath(item.Worktree, worktree) {
			return item, nil
		}
	}

	return PendingBackport{}, &Error{Code: CodeNotFound, Detail: worktree}
}
