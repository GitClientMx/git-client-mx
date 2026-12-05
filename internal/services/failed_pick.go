package services

import (
	"context"
	"errors"
	"strings"
	"sync"

	"git-client-mx/internal/git"
)

// Een cherry-pick of revert waarvan de ondertekening mislukte. Git past de wijzigingen dan toe en
// laat ze gestaged staan, maar maakt de commit niet: HEAD blijft, er loopt geen bewerking (geen
// CHERRY_PICK_HEAD of REVERT_HEAD) en de fout is een van de signing_*-codes. Wat daar gestaged
// staat, is dus de wijziging van de actie, mits de werkmap er vóór lag al schoon was. Alleen dan
// biedt de app aan het weg te gooien of het opnieuw te proberen: in een werkmap met eigen
// wijzigingen weet hij niet meer wat van wie is.

// FailedPickKind is welke actie het was.
type FailedPickKind string

// De acties waarvan de ondertekening kan mislukken zonder dat er een bewerking blijft lopen.
const (
	FailedPickCherryPick FailedPickKind = "cherryPick"
	FailedPickRevert     FailedPickKind = "revert"
)

// FailedPick is wat de app onthield van een cherry-pick of revert die niet ondertekend kon worden.
type FailedPick struct {
	Kind FailedPickKind `json:"kind"`
	// Hash is de commit die toegepast of teruggedraaid werd.
	Hash string `json:"hash"`
	// Subject is het onderwerp van die commit, voor in de vraag.
	Subject string `json:"subject"`
}

type failedPick struct {
	FailedPick
	// head is waar HEAD stond; staat hij er niet meer, dan is er intussen iets anders gebeurd.
	head string
	// mainline is de gekozen ouder bij een merge-commit, anders 0.
	mainline int
}

// failedPicks onthoudt per repository de laatste mislukte ondertekening. Alleen in het geheugen: na
// een herstart staan de wijzigingen er nog, als gewone gestagede wijzigingen.
type failedPicks struct {
	mu    sync.Mutex
	picks map[string]failedPick
}

func (f *failedPicks) set(root string, pick failedPick) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.picks == nil {
		f.picks = map[string]failedPick{}
	}
	f.picks[root] = pick
}

func (f *failedPicks) get(root string) (failedPick, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	pick, ok := f.picks[root]

	return pick, ok
}

func (f *failedPicks) drop(root string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.picks, root)
}

// isSigningError is waar als err een mislukte ondertekening is.
func isSigningError(err error) bool {
	var serviceErr *Error

	return errors.As(err, &serviceErr) && strings.HasPrefix(serviceErr.Code, "signing_")
}

// worktreeIsClean is waar als er geen gevolgd bestand gewijzigd is, gestaged of niet. Niet-gevolgde
// bestanden tellen niet mee: een harde reset raakt ze niet.
func (w *Workspace) worktreeIsClean(ctx context.Context, root string) bool {
	status, err := w.git.Status(ctx, root)
	if err != nil {
		return false
	}

	for _, file := range status.Files {
		if file.Staged != git.ChangeNone || (file.Unstaged != git.ChangeNone && file.Unstaged != git.ChangeUntracked) || file.Conflict != git.ConflictNone {
			return false
		}
	}

	return true
}

// rememberFailedPick onthoudt een mislukte ondertekening als de situatie ernaar is: HEAD is niet
// verschoven, er loopt geen bewerking en de werkmap was vooraf schoon. Anders vergeet hij een
// eerdere.
func (s *OperationService) rememberFailedPick(
	ctx context.Context,
	root string,
	kind FailedPickKind,
	hash string,
	mainline int,
	before git.Head,
	cleanBefore bool,
	err error,
) {
	s.failed.drop(root)

	if !cleanBefore || !isSigningError(err) || before.Commit == "" {
		return
	}

	if after, headErr := s.workspace.git.Head(ctx, root); headErr != nil || after.Commit != before.Commit {
		return
	}
	if s.requireIdle(ctx, root) != nil {
		return
	}

	s.failed.set(root, failedPick{
		FailedPick: FailedPick{Kind: kind, Hash: hash, Subject: subject(s.commitSubject(ctx, root, hash))},
		head:       before.Commit,
		mainline:   mainline,
	})
}

// FailedPick geeft de cherry-pick of revert waarvan de ondertekening net mislukte en waarvan de
// wijzigingen nog gestaged staan, of een lege waarde (Hash is leeg) als er geen is, of als de
// repository er intussen anders voorstaat: HEAD verschoven, een bewerking bezig of nieuwe
// wijzigingen erbij.
func (s *OperationService) FailedPick(ctx context.Context, root string) (FailedPick, error) {
	if err := s.workspace.require(root); err != nil {
		return FailedPick{}, err
	}

	pick, ok := s.stillValid(ctx, root)
	if !ok {
		return FailedPick{}, nil
	}

	return pick.FailedPick, nil
}

// stillValid geeft de onthouden mislukte actie als de repository nog precies zo staat: HEAD op
// dezelfde commit, geen bewerking, en geen bestand met een andere wijziging dan een gestagede. Wat
// daarbuiten valt is van de gebruiker, en een harde reset zou het meenemen.
func (s *OperationService) stillValid(ctx context.Context, root string) (failedPick, bool) {
	pick, ok := s.failed.get(root)
	if !ok {
		return failedPick{}, false
	}

	head, err := s.workspace.git.Head(ctx, root)
	if err != nil || head.Commit != pick.head || s.requireIdle(ctx, root) != nil {
		s.failed.drop(root)

		return failedPick{}, false
	}

	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return failedPick{}, false
	}
	for _, file := range status.Files {
		if (file.Unstaged != git.ChangeNone && file.Unstaged != git.ChangeUntracked) || file.Conflict != git.ConflictNone {
			s.failed.drop(root)

			return failedPick{}, false
		}
	}

	return pick, true
}

// DiscardFailedPick gooit de gestagede wijzigingen van de mislukte cherry-pick of revert weg:
// een harde reset naar HEAD, na een snapshot. Zonder onthouden mislukte actie, of als de
// repository er intussen anders voorstaat, is de fout not_found en gebeurt er niets.
func (s *OperationService) DiscardFailedPick(ctx context.Context, root string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	_, err = s.discardFailedPick(ctx, root)

	return err
}

func (s *OperationService) discardFailedPick(ctx context.Context, root string) (failedPick, error) {
	pick, ok := s.stillValid(ctx, root)
	if !ok {
		return failedPick{}, &Error{Code: CodeNotFound, Detail: "no failed cherry-pick or revert"}
	}

	s.workspace.safetySnapshot(ctx, root, SnapshotDiscard)
	if err := s.workspace.git.Reset(ctx, root, git.ResetHard, pick.head); err != nil {
		return failedPick{}, toError(err)
	}
	s.failed.drop(root)

	return pick, nil
}

// RetryFailedPick gooit de gestagede wijzigingen weg (zie DiscardFailedPick) en doet de cherry-pick
// of revert opnieuw, voor als de ondertekening intussen is hersteld. Mislukt het weer, dan staat
// alles er weer zoals na de eerste keer.
func (s *OperationService) RetryFailedPick(ctx context.Context, root string) error {
	pick, err := func() (failedPick, error) {
		release, err := s.workspace.acquire(root)
		if err != nil {
			return failedPick{}, err
		}
		defer release()

		return s.discardFailedPick(ctx, root)
	}()
	if err != nil {
		return err
	}

	return s.commitAction(ctx, root, pick.Hash, pick.mainline, pick.Kind)
}
