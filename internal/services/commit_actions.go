package services

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Acties op één commit uit de historie. Elke actie controleert dat hash een commit in de
// repository is, en legt vast hoe hij ongedaan kan.

// ResetMode is hoe ver een reset gaat.
type ResetMode string

// De soorten reset: alleen de branch, ook de index, of ook de werkmap.
const (
	ResetSoft  ResetMode = "soft"
	ResetMixed ResetMode = "mixed"
	ResetHard  ResetMode = "hard"
)

// CodeInvalidTagName betekent: git staat deze tagnaam niet toe.
const CodeInvalidTagName = "invalid_tag_name"

// CherryPick past commit hash toe op de huidige branch. Stopt git voor conflicten, dan is de fout
// conflict en loopt de cherry-pick nog. Een merge-commit kan niet: welke kant zou het zijn?
func (s *OperationService) CherryPick(ctx context.Context, root, hash string) error {
	return s.commitAction(ctx, root, hash, 0, FailedPickCherryPick)
}

// Revert maakt een commit die commit hash terugdraait. Bij conflicten loopt de revert nog.
func (s *OperationService) Revert(ctx context.Context, root, hash string) error {
	return s.commitAction(ctx, root, hash, 0, FailedPickRevert)
}

// commitAction is een cherry-pick of revert van hash; mainline is 0 voor een gewone commit (zie
// requireMainline).
func (s *OperationService) commitAction(ctx context.Context, root, hash string, mainline int, pick FailedPickKind) error {
	kind, titlePrefix := UndoCherryPick, "Cherry-pick of "
	if pick == FailedPickRevert {
		kind, titlePrefix = UndoRevert, "Revert of "
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if err := s.requireIdle(ctx, root); err != nil {
		return err
	}
	if err := s.workspace.requireMainline(ctx, root, hash, mainline); err != nil {
		return err
	}

	before, _ := s.workspace.git.Head(ctx, root)
	clean := s.workspace.worktreeIsClean(ctx, root)
	title := titlePrefix + "\"" + subject(s.commitSubject(ctx, root, hash)) + "\""
	err = s.workspace.conflictOr(ctx, root, s.runPick(ctx, root, hash, mainline, pick))
	s.workspace.afterOperation(ctx, root, kind, title, before, err)
	s.rememberFailedPick(ctx, root, pick, hash, mainline, before, clean, err)

	return err
}

// commitSubject is het onderwerp van commit hash, of de korte hash als dat niet te lezen is.
func (s *OperationService) commitSubject(ctx context.Context, root, hash string) string {
	return cmp.Or(subjectOf(ctx, s.workspace, root, hash), git.ShortHash(hash))
}

// requireSingleParent controleert dat hash een commit is met hoogstens één ouder.
func (w *Workspace) requireSingleParent(ctx context.Context, root, hash string) error {
	if !w.git.CommitExists(ctx, root, hash) {
		return &Error{Code: CodeNotFound, Detail: hash}
	}

	parents, err := w.git.Parents(ctx, root, hash)
	if err != nil {
		return toError(err)
	}
	if len(parents) > 1 {
		return invalidArgument("merge commit: " + hash)
	}

	return nil
}

// CheckoutCommit zet HEAD los op commit hash, om hem te bekijken of er een branch op te maken.
// Staan lokale wijzigingen in de weg, dan is de fout local_changes.
func (s *BranchService) CheckoutCommit(ctx context.Context, root, hash string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if !s.workspace.git.CommitExists(ctx, root, hash) {
		return &Error{Code: CodeNotFound, Detail: hash}
	}
	s.workspace.safetySnapshot(ctx, root, SnapshotSwitch)

	return toError(s.workspace.git.SwitchDetach(ctx, root, hash))
}

// Reset zet de huidige branch op commit hash. Soft laat index en werkmap staan, mixed ook de
// werkmap, en hard zet alles terug (de wijzigingen gaan eerst naar een stash-commit, zodat
// ongedaan maken ze terug kan zetten).
func (s *BranchService) Reset(ctx context.Context, root, hash string, mode ResetMode) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	if !runner.CommitExists(ctx, root, hash) {
		return &Error{Code: CodeNotFound, Detail: hash}
	}
	if op, err := s.workspace.operation(ctx, root); err != nil || op.Kind != git.OperationNone {
		if err != nil {
			return toError(err)
		}

		return &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}

	before, err := runner.Head(ctx, root)
	if err != nil {
		return toError(err)
	}

	var snapshot string
	if mode == ResetHard {
		// Het vangnet neemt ook de niet-gevolgde bestanden mee, en blijft een week staan.
		s.workspace.safetySnapshot(ctx, root, SnapshotReset)
		if snapshot, err = runner.StashCreate(ctx, root); err != nil {
			return toError(err)
		}
	}

	if err := runner.Reset(ctx, root, git.ResetMode(mode), hash); err != nil {
		return toError(err)
	}

	// Alleen vastleggen als er iets veranderde: de branch, of bij hard de werkmap.
	after, err := runner.Head(ctx, root)
	if err != nil || (after.Commit == before.Commit && snapshot == "") {
		return nil
	}

	s.workspace.record(ctx, root, undoRecord{
		Kind:   UndoReset,
		Title:  "Reset " + headLabel(before) + " to " + git.ShortHash(hash) + " (" + string(mode) + ")",
		Branch: before.Branch,
		Before: before.Commit,
		After:  after.Commit,
		Mode:   string(mode),
		Hash:   snapshot,
	})

	return nil
}

// maxTagMessage is de langste tekst die de app als bericht van een tag aanneemt.
const maxTagMessage = 10000

// TagRequest is een tag die de app maakt.
type TagRequest struct {
	Name string `json:"name"`
	// Hash is de commit waar de tag op komt.
	Hash string `json:"hash"`
	// Message maakt er een geannoteerde tag van; leeg is een lichte tag.
	Message string `json:"message"`
	// Sign ondertekent de tag met de sleutel uit de git-config (zie SigningService); een bericht is
	// dan verplicht.
	Sign bool `json:"sign"`
}

// SignTag ondertekent een bestaande tag achteraf, met de sleutel uit de git-config. Een tag
// is niet te veranderen: de naam gaat naar een nieuw, ondertekend tag-object op dezelfde commit,
// met bericht message (verplicht; de weergave stelt het oude bericht voor). Heeft de tag al een
// handtekening, dan is er niets te doen. Een mislukte ondertekening laat de tag zoals hij was.
//
// Ongedaan maken zet de naam terug op het oude object. Is de tag al naar een remote gepusht, dan
// heeft die nog de oude: een andere versie onder dezelfde naam pushen moet de gebruiker bewust
// doen, de app pusht geen tags.
func (s *BranchService) SignTag(ctx context.Context, root, name, message string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	message = strings.TrimSpace(message)
	switch {
	case message == "":
		return invalidArgument("a signed tag needs a message")
	case len(message) > maxTagMessage:
		return invalidArgument("the tag message is too long")
	case strings.ContainsRune(message, 0):
		return invalidArgument("the tag message contains a NUL character")
	}

	runner := s.workspace.git
	if err := runner.CheckTagName(ctx, root, name); err != nil {
		if errors.Is(err, git.ErrInvalidTagName) {
			return &Error{Code: CodeInvalidTagName}
		}

		return toError(err)
	}
	object, err := runner.TagObject(ctx, root, name)
	switch {
	case err != nil:
		return toError(err)
	case object == "":
		return &Error{Code: CodeNotFound, Detail: name}
	}
	signed, err := runner.SignedTags(ctx, root)
	if err != nil {
		return toError(err)
	}
	if _, ok := signed[name]; ok {
		return invalidArgument("the tag is already signed")
	}

	before, after, err := runner.SignTag(ctx, root, name, message)
	if err != nil {
		return toError(err)
	}

	s.workspace.record(ctx, root, undoRecord{Kind: UndoSignTag, Title: "Signed tag \"" + name + "\"", Name: name, Before: before, After: after})

	return nil
}

// CreateTag maakt een tag op een commit: licht, geannoteerd of ondertekend. Bij een ondertekende
// tag kan git om de passphrase van de sleutel vragen (askpass), en een mislukte ondertekening krijgt
// dezelfde foutcodes als bij een commit (signing_passphrase en de andere).
func (s *BranchService) CreateTag(ctx context.Context, root string, req TagRequest) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	name, hash := req.Name, req.Hash
	message := strings.TrimSpace(req.Message)
	switch {
	case len(message) > maxTagMessage:
		return invalidArgument("the tag message is too long")
	case strings.ContainsRune(message, 0):
		return invalidArgument("the tag message contains a NUL character")
	case req.Sign && message == "":
		return invalidArgument("a signed tag needs a message")
	}

	runner := s.workspace.git
	if err := runner.CheckTagName(ctx, root, name); err != nil {
		if errors.Is(err, git.ErrInvalidTagName) {
			return &Error{Code: CodeInvalidTagName}
		}

		return toError(err)
	}
	if !runner.CommitExists(ctx, root, hash) {
		return &Error{Code: CodeNotFound, Detail: hash}
	}

	if err := runner.CreateTag(ctx, root, name, hash, git.TagOptions{Message: message, Sign: req.Sign}); err != nil {
		return toError(err)
	}

	s.workspace.record(ctx, root, undoRecord{Kind: UndoCreateTag, Title: "Created tag \"" + name + "\"", Name: name, Hash: hash})

	return nil
}

// TagDetails is de detailweergave van een tag. De handtekening en de uitslag van de controle
// komen van SigningService.TagSignatures (op dezelfde naam).
type TagDetails struct {
	Name string `json:"name"`
	// Commit is de volledige hash van de commit waar de tag naar wijst; Subject het onderwerp daarvan.
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	// Annotated: een tag met bericht; een lichte tag heeft geen bericht en geen tagger.
	Annotated bool `json:"annotated"`
	// Signed is het soort handtekening ("ssh", "openpgp" of "x509"), of leeg zonder.
	Signed      string `json:"signed"`
	Message     string `json:"message"`
	TaggerName  string `json:"taggerName"`
	TaggerEmail string `json:"taggerEmail"`
	// TaggerTime is het nulmoment (0001-01-01) bij een lichte tag.
	TaggerTime time.Time `json:"taggerTime"`
}

// TagDetails geeft wat er over tag name te zien is: de commit, het bericht en wie de tag maakte.
func (s *BranchService) TagDetails(ctx context.Context, root, name string) (TagDetails, error) {
	if err := s.workspace.require(root); err != nil {
		return TagDetails{}, err
	}

	runner := s.workspace.git
	detail, err := runner.TagDetails(ctx, root, name)
	if errors.Is(err, git.ErrTagNotFound) {
		return TagDetails{}, &Error{Code: CodeNotFound, Detail: name}
	}
	if err != nil {
		return TagDetails{}, toError(err)
	}

	details := TagDetails{
		Name: detail.Name, Commit: detail.Commit, Annotated: detail.Annotated, Signed: string(detail.Signed),
		Message: detail.Message, TaggerName: detail.TaggerName, TaggerEmail: detail.TaggerEmail, TaggerTime: detail.TaggerTime,
	}
	if subject, err := runner.Read(ctx, root, "log", "-1", "--format=%s", detail.Commit, "--"); err == nil {
		details.Subject = strings.TrimSpace(string(subject))
	}

	return details, nil
}
