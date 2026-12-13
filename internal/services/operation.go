package services

import (
	"context"
	"strings"

	"git-client-mx/internal/git"
)

// OperationKind is een bewerking die halverwege kan stoppen voor conflicten.
type OperationKind string

// De bewerkingen. OperationApply (`git am`) kan de app alleen tonen, niet voortzetten. Een bisect
// zet BisectService voort en stopt hem, niet OperationService.
const (
	OperationNone       OperationKind = ""
	OperationMerge      OperationKind = "merge"
	OperationRebase     OperationKind = "rebase"
	OperationCherryPick OperationKind = "cherry-pick"
	OperationRevert     OperationKind = "revert"
	OperationApply      OperationKind = "am"
	OperationBisect     OperationKind = "bisect"
)

// OperationState is de bewerking die bezig is, met namen die de frontend kan tonen.
type OperationState struct {
	Kind OperationKind `json:"kind"`
	// Branch is de branch waar het om gaat: bij een rebase de branch die opnieuw wordt opgebouwd,
	// bij een bisect die waar hij begon, anders de huidige. Leeg als HEAD los staat.
	Branch string `json:"branch"`
	// Ours en Theirs zijn de namen van de twee kanten van een conflict ("ons" is stage 2, "hun"
	// stage 3). Bij een rebase is "ons" de branch waarop opgebouwd wordt, en "hun" de eigen commit.
	Ours   string `json:"ours"`
	Theirs string `json:"theirs"`
	// Commit is de commit die binnenkomt (of bij een rebase nu wordt toegepast), met zijn onderwerp.
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	// Step en Total zijn bij een rebase de huidige stap en het aantal stappen.
	Step  int `json:"step"`
	Total int `json:"total"`
	// Message is bij een merge het voorgestelde commitbericht.
	Message string `json:"message"`
	// Interactive betekent een interactieve rebase (`rebase -i`), zoals de editor in Historie start.
	Interactive bool `json:"interactive"`
	// Edit betekent dat een interactieve rebase stopte om Commit aan te passen (een `edit`-stap).
	Edit bool `json:"edit"`
}

// operationState leest de lopende bewerking en zoekt er leesbare namen bij. head is de huidige
// HEAD, die de aanroeper meestal al heeft.
func (w *Workspace) operationState(ctx context.Context, root string, head git.Head) (OperationState, error) {
	op, err := w.operation(ctx, root)
	if err != nil || op.Kind == git.OperationNone {
		return OperationState{}, err
	}

	state := OperationState{
		Kind:    OperationKind(op.Kind),
		Branch:  head.Branch,
		Ours:    headLabel(head),
		Commit:  op.Incoming,
		Step:    op.Step,
		Total:   op.Total,
		Message: op.Message,

		Interactive: op.Interactive,
		Edit:        op.Edit,
	}
	// Namen zijn een hulp bij het lezen; zonder kunnen we verder met de korte hash.
	state.Subject, _ = w.git.CommitSubject(ctx, root, op.Incoming)

	switch op.Kind {
	case git.OperationMerge:
		state.Theirs = w.commitName(ctx, root, op.Incoming)
	case git.OperationRebase:
		state.Branch = op.HeadName
		state.Ours = w.commitName(ctx, root, op.Onto)
		state.Theirs = git.ShortHash(op.Incoming)
	case git.OperationCherryPick:
		state.Theirs = git.ShortHash(op.Incoming)
	case git.OperationRevert:
		state.Theirs = "revert of " + git.ShortHash(op.Incoming)
	case git.OperationBisect:
		// De branch waar Stop naar teruggaat; Commit is de commit die getest wordt.
		state.Branch = op.HeadName
	}

	return state, nil
}

// commitName is een branch of tag die op commit staat, of anders de korte hash.
func (w *Workspace) commitName(ctx context.Context, root, commit string) string {
	if name, err := w.git.RefNameFor(ctx, root, commit); err == nil && name != "" {
		return name
	}

	return git.ShortHash(commit)
}

func headLabel(head git.Head) string {
	if head.Branch != "" {
		return head.Branch
	}
	if head.Commit != "" {
		return git.ShortHash(head.Commit)
	}

	return "HEAD"
}

// OperationService start merges en rebases, en zet een gestopte bewerking voort of breekt hem af.
type OperationService struct {
	workspace *Workspace
	// failed onthoudt een cherry-pick of revert waarvan de ondertekening mislukte (failed_pick.go).
	failed failedPicks
	// mergeGuard weigert een merge die nog niet mag (zie GuardMerges); nil zonder.
	mergeGuard func(ctx context.Context, root, ref string) error
}

// NewOperationService maakt een OperationService.
func NewOperationService(workspace *Workspace) *OperationService {
	return &OperationService{workspace: workspace}
}

// Merge merget ref (een branch, remote branch of tag) in de huidige branch. Met noFF komt er
// altijd een merge-commit. Stopt git voor conflicten, dan is de fout conflict en loopt de merge
// nog; zie ChangesService.Status. Een lokale branch die aan de bestanden niets toevoegt, weigert hij
// met merge_adds_nothing (zie requireContent).
func (s *OperationService) Merge(ctx context.Context, root, ref string, noFF bool) error {
	if err := s.requireContent(ctx, root, ref, noFF); err != nil {
		return err
	}

	return s.merge(ctx, root, ref, func() error { return s.workspace.git.Merge(ctx, root, ref, noFF) })
}

// MergeFavoring is Merge waarbij botsende regels van side komen: "ours" (de huidige branch) of
// "theirs" (ref). Conflicten die niet over regels gaan, houden de merge nog steeds op.
func (s *OperationService) MergeFavoring(ctx context.Context, root, ref string, noFF bool, side string) error {
	favored := git.MergeSide(side)
	if favored != git.MergeOurs && favored != git.MergeTheirs {
		return invalidArgument("side must be ours or theirs")
	}
	if err := s.requireContent(ctx, root, ref, noFF); err != nil {
		return err
	}

	return s.merge(ctx, root, ref, func() error { return s.workspace.git.MergeFavoring(ctx, root, ref, noFF, favored) })
}

// requireContent weigert met CodeMergeAddsNothing als het mergen van de lokale branch ref een lege
// merge-commit zou opleveren. Een remote branch of tag mag wel: daar kan zo'n merge nodig zijn om
// twee geschiedenissen te verbinden. Wat git zelf al zonder merge-commit afdoet (alles zit er al in,
// of een fast-forward zonder noFF) mag ook. Kan het niet bepaald worden, dan zegt de merge zelf wat
// er mis is.
func (s *OperationService) requireContent(ctx context.Context, root, ref string, noFF bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	runner := s.workspace.git
	branch := strings.TrimPrefix(ref, "refs/heads/")
	if !runner.RefExists(ctx, root, "refs/heads/"+branch) {
		return nil
	}
	if s.mergesEmpty(ctx, root, "refs/heads/"+branch, noFF) {
		return &Error{Code: CodeMergeAddsNothing, Detail: branch}
	}

	return nil
}

// mergesEmpty zegt of het mergen van ref in HEAD een merge-commit zonder wijzigingen zou maken. Bij
// een fout van git is het antwoord nee.
func (s *OperationService) mergesEmpty(ctx context.Context, root, ref string, noFF bool) bool {
	runner := s.workspace.git
	head, headErr := runner.ResolveCommit(ctx, root, "HEAD")
	other, otherErr := runner.ResolveCommit(ctx, root, ref)
	if headErr != nil || otherErr != nil {
		return false
	}

	if contained, err := runner.IsAncestor(ctx, root, other, head); err != nil || contained {
		return false
	}
	if !noFF {
		if behind, err := runner.IsAncestor(ctx, root, head, other); err != nil || behind {
			return false
		}
	}
	empty, err := runner.AddsNothing(ctx, root, head, other)

	return err == nil && empty
}

// merge doet de controles en het bijhouden rond een merge van ref; run voert hem uit.
func (s *OperationService) merge(ctx context.Context, root, ref string, run func() error) error {
	if s.mergeGuard != nil {
		if err := s.mergeGuard(ctx, root, ref); err != nil {
			return err
		}
	}

	release, err := s.start(ctx, root, ref)
	if err != nil {
		return err
	}
	defer release()

	before, _ := s.workspace.git.Head(ctx, root)
	err = s.workspace.conflictOr(ctx, root, run())
	s.workspace.afterOperation(ctx, root, UndoMerge, "Merged \""+ref+"\" into "+headLabel(before), before, err)

	return err
}

// MergeWithMessage merget ref in de huidige branch met een merge-commit met message als bericht,
// zoals Merge into in de cockpit met het bericht uit het dossier. Stopt git voor conflicten, dan
// is de fout conflict en loopt de merge nog, met message klaar voor het afronden.
func (s *OperationService) MergeWithMessage(ctx context.Context, root, ref, message string) error {
	if s.mergeGuard != nil {
		if err := s.mergeGuard(ctx, root, ref); err != nil {
			return err
		}
	}

	message = cleanMergeMessage(message)
	if err := validMergeMessage(message); err != nil {
		return err
	}
	if err := s.requireContent(ctx, root, ref, true); err != nil {
		return err
	}
	release, err := s.start(ctx, root, ref)
	if err != nil {
		return err
	}
	defer release()

	before, _ := s.workspace.git.Head(ctx, root)
	err = s.workspace.conflictOr(ctx, root, s.workspace.git.MergeWithMessage(ctx, root, ref, message))
	s.workspace.afterOperation(ctx, root, UndoMerge, "Merged \""+ref+"\" into "+headLabel(before), before, err)

	return err
}

// Rebase bouwt de huidige branch opnieuw op bovenop onto (een branch, remote branch of tag).
// Stopt git voor conflicten, dan is de fout conflict en loopt de rebase nog.
func (s *OperationService) Rebase(ctx context.Context, root, onto string) error {
	release, err := s.start(ctx, root, onto)
	if err != nil {
		return err
	}
	defer release()

	before, _ := s.workspace.git.Head(ctx, root)
	err = s.workspace.conflictOr(ctx, root, s.workspace.git.Rebase(ctx, root, onto))
	s.workspace.afterOperation(ctx, root, UndoRebase, "Rebased "+headLabel(before)+" onto \""+onto+"\"", before, err)

	return err
}

// Continue zet de lopende bewerking voort: een merge wordt afgerond met het voorgestelde bericht,
// een rebase gaat naar de volgende commit. Zijn er nog conflicten, dan is de fout conflict; levert
// de huidige stap niets meer op, dan empty_step (overslaan is dan de weg).
func (s *OperationService) Continue(ctx context.Context, root string) error {
	release, op, err := s.running(ctx, root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	if conflicted, err := s.workspace.hasConflicts(ctx, root); err != nil || conflicted {
		if err != nil {
			return toError(err)
		}

		return &Error{Code: CodeConflict}
	}

	err = s.continueOperation(ctx, root, op)
	if err == nil {
		s.workspace.finishPending(ctx, root)

		return nil
	}

	// Bij een rebase kan de volgende commit weer conflicten geven.
	if conflicted, statusErr := s.workspace.hasConflicts(ctx, root); statusErr == nil && conflicted {
		return &Error{Code: CodeConflict}
	}
	// Na het oplossen hetzelfde als ervoor: deze commit voegt niets meer toe. git zegt dat in een
	// melding die vertaald kan zijn; daarom kijken we naar de toestand.
	if op.Kind != git.OperationMerge {
		after, opErr := s.workspace.operation(ctx, root)
		staged, stagedErr := runner.HasStagedChanges(ctx, root)
		if opErr == nil && stagedErr == nil && after.Kind == op.Kind && !staged {
			return &Error{Code: CodeEmptyStep}
		}
	}

	return toError(err)
}

// Abort breekt de lopende bewerking af: alles gaat terug naar hoe het ervoor was.
func (s *OperationService) Abort(ctx context.Context, root string) error {
	release, op, err := s.running(ctx, root)
	if err != nil {
		return err
	}
	defer release()

	// Afbreken gooit oplossingen van conflicten weg.
	s.workspace.safetySnapshot(ctx, root, SnapshotAbort)

	if err := s.workspace.git.AbortOperation(ctx, root, op.Kind); err != nil {
		return toError(err)
	}
	s.workspace.dropPending(root)

	return nil
}

// Skip slaat de commit over waarbij een rebase, cherry-pick of revert stopte. Kan de volgende
// commit niet, dan is de fout conflict.
func (s *OperationService) Skip(ctx context.Context, root string) error {
	release, op, err := s.running(ctx, root)
	if err != nil {
		return err
	}
	defer release()

	// Vooraf, anders verstopt conflictOr deze fout achter de conflicten die er nog zijn.
	if op.Kind == git.OperationMerge || op.Kind == git.OperationApply {
		return toError(git.ErrOperationUnsupported)
	}

	err = s.workspace.conflictOr(ctx, root, s.skipOperation(ctx, root, op))
	if err == nil {
		s.workspace.finishPending(ctx, root)
	}

	return err
}

// start controleert dat er niets loopt en dat ref een bekende branch of tag is. Zo komt er nooit
// iets anders bij git terecht dan een naam die git zelf eerder gaf.
func (s *OperationService) start(ctx context.Context, root, ref string) (func(), error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return nil, err
	}

	if err := s.requireIdle(ctx, root); err != nil {
		release()

		return nil, err
	}
	if err := s.requireRef(ctx, root, ref); err != nil {
		release()

		return nil, err
	}

	return release, nil
}

func (s *OperationService) requireIdle(ctx context.Context, root string) error {
	op, err := s.workspace.operation(ctx, root)
	if err != nil {
		return toError(err)
	}
	if op.Kind != git.OperationNone {
		return &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}

	return nil
}

func (s *OperationService) requireRef(ctx context.Context, root, ref string) error {
	runner := s.workspace.git

	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return toError(err)
	}
	for _, b := range branches {
		if b.Name == ref {
			return nil
		}
	}

	tags, err := runner.Tags(ctx, root)
	if err != nil {
		return toError(err)
	}
	for _, t := range tags {
		if t.Name == ref {
			return nil
		}
	}

	return invalidArgument("unknown branch or tag: " + ref)
}

// running geeft de lopende bewerking, met de repository vergrendeld.
func (s *OperationService) running(ctx context.Context, root string) (func(), git.Operation, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return nil, git.Operation{}, err
	}

	op, err := s.workspace.operation(ctx, root)
	if err == nil && op.Kind == git.OperationNone {
		err = git.ErrNoOperation
	}
	if err != nil {
		release()

		return nil, git.Operation{}, toError(err)
	}

	return release, op, nil
}
