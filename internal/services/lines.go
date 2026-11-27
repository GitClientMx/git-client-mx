package services

import (
	"context"
	"io"
	"os"
	"path/filepath"

	"git-client-mx/internal/git"
)

// LineSelection kiest regels uit één hunk van de diff die de frontend toont.
type LineSelection struct {
	// Hunk is de index van de hunk in de diff.
	Hunk int `json:"hunk"`
	// Header is de kop van die hunk; past die niet meer, dan is de diff intussen veranderd en is
	// de fout stale_diff.
	Header string `json:"header"`
	// Lines zijn indexen in de regels van die hunk; contextregels tellen niet.
	Lines []int `json:"lines"`
}

// DiffVerifier controleert de diff waarmee StageLinesVerified of UnstageLinesVerified een patch bouwt, vlak voor er iets
// verandert; zie git.DiffVerifier. Een fout stopt de handeling en komt ongewijzigd terug, met zijn eigen type: dat is
// anders dan bij de fouten van git, die in een *Error veranderen.
type DiffVerifier func(FileDiff) error

// StageLines zet de gekozen regels van path in de index.
func (s *ChangesService) StageLines(ctx context.Context, root, path string, selection []LineSelection) error {
	return s.StageLinesVerified(ctx, root, path, selection, nil)
}

// StageLinesVerified is StageLines met een controle van de diff vóór er iets verandert (verify mag nil zijn). Voor een
// aanroeper die moet aantonen dat de regels die iemand goedkeurde, nog precies zo in de diff staan. De GUI gebruikt
// StageLines.
func (s *ChangesService) StageLinesVerified(ctx context.Context, root, path string, selection []LineSelection, verify DiffVerifier) error {
	file, err := s.fileWithChanges(ctx, root, path)
	if err != nil {
		return err
	}
	if file.Unstaged == git.ChangeNone {
		return invalidArgument("no unstaged changes: " + path)
	}

	verified := newVerification(verify)
	err = s.workspace.git.StageLinesVerified(ctx, root, path, file.Unstaged == git.ChangeUntracked, toGitSelection(selection), verified.check)

	return verified.result(err)
}

// UnstageLines haalt de gekozen regels van path uit de index.
func (s *ChangesService) UnstageLines(ctx context.Context, root, path string, selection []LineSelection) error {
	return s.UnstageLinesVerified(ctx, root, path, selection, nil)
}

// UnstageLinesVerified is UnstageLines met een controle van de diff vóór er iets verandert (verify mag nil zijn); zie
// StageLinesVerified. verify krijgt de diff van de index tegen HEAD.
func (s *ChangesService) UnstageLinesVerified(ctx context.Context, root, path string, selection []LineSelection, verify DiffVerifier) error {
	file, err := s.fileWithChanges(ctx, root, path)
	if err != nil {
		return err
	}
	if file.Staged == git.ChangeNone {
		return invalidArgument("no staged changes: " + path)
	}
	// Een hernoemd of gekopieerd bestand heeft een diff over twee paden; dat kan alleen in zijn
	// geheel terug.
	if file.OrigPath != "" {
		return &Error{Code: CodePartial}
	}

	verified := newVerification(verify)
	err = s.workspace.git.UnstageLinesVerified(ctx, root, path, toGitSelection(selection), verified.check)

	return verified.result(err)
}

// verification zet een DiffVerifier van de service om in een git.DiffVerifier, en onthoudt wat die zei: wat git teruggeeft,
// gaat door toError, maar een fout van de verifier moet ongewijzigd terug naar wie hem gaf.
type verification struct {
	verify DiffVerifier
	failed error
}

func newVerification(verify DiffVerifier) *verification {
	return &verification{verify: verify}
}

// check is de git.DiffVerifier; nil als er niets te controleren valt, zodat git niets omzet.
func (v *verification) check(diff git.FileDiff) error {
	if v.verify == nil {
		return nil
	}
	if err := v.verify(toFileDiff(diff)); err != nil {
		v.failed = err

		return err
	}

	return nil
}

// result is de uitkomst van de handeling: de fout van de verifier zelf, anders die van git als service-fout.
func (v *verification) result(err error) error {
	if v.failed != nil {
		return v.failed
	}

	return toError(err)
}

// DiscardLines zet de gekozen regels van path in de werkmap terug naar de index. Het hele bestand
// zoals het nu is, gaat eerst als kopie naar de prullenbak; lukt dat niet, dan verandert er niets.
// Omvat de keuze alle wijzigingen, dan is dit hetzelfde als Discard.
func (s *ChangesService) DiscardLines(ctx context.Context, root, path string, selection []LineSelection) error {
	file, err := s.fileWithChanges(ctx, root, path)
	if err != nil {
		return err
	}
	if file.Unstaged == git.ChangeNone {
		return invalidArgument("no unstaged changes: " + path)
	}

	untracked := file.Unstaged == git.ChangeUntracked
	runner := s.workspace.git

	var diff git.FileDiff
	if untracked {
		diff, err = runner.DiffUntracked(ctx, root, path)
	} else {
		diff, err = runner.DiffWorktree(ctx, root, path)
	}
	if err != nil {
		return toError(err)
	}
	if git.CoversAll(diff, toGitSelection(selection)) {
		return s.Discard(ctx, root, []string{path})
	}

	if err := s.trashCopy(filepath.Join(root, filepath.FromSlash(path))); err != nil {
		return toError(err)
	}

	files, snapErr := s.workspace.snapshot(ctx, root, []string{path})
	if err := runner.DiscardLines(ctx, root, path, untracked, toGitSelection(selection)); err != nil {
		return toError(err)
	}
	if snapErr == nil {
		s.workspace.afterSnapshot(ctx, root, files)
		s.workspace.record(ctx, root, undoRecord{Kind: UndoDiscard, Title: "Discarded lines in \"" + path + "\"", Files: files})
	}

	return nil
}

// fileWithChanges controleert root en path en geeft de status van het bestand.
func (s *ChangesService) fileWithChanges(ctx context.Context, root, path string) (git.FileStatus, error) {
	if err := s.check(root, []string{path}); err != nil {
		return git.FileStatus{}, err
	}

	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return git.FileStatus{}, toError(err)
	}
	for _, f := range status.Files {
		if f.Path == path {
			if f.Submodule || f.Conflict != git.ConflictNone {
				return git.FileStatus{}, &Error{Code: CodePartial}
			}

			return f, nil
		}
	}

	return git.FileStatus{}, invalidArgument("no changes: " + path)
}

// trashCopy zet een kopie van het bestand op path in de prullenbak, onder dezelfde naam. Zo is de
// versie van voor het weggooien van een paar regels terug te halen.
func (s *ChangesService) trashCopy(path string) error {
	return trashCopy(s.trash, path)
}

// trashCopy legt een kopie van path in de prullenbak. Het bestand zelf blijft staan, zodat er
// niets verloren is als wat erna komt mislukt.
func trashCopy(trash func(paths []string) error, path string) error {
	dir, err := os.MkdirTemp("", "git-client-mx-discard-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // Een achtergebleven lege tijdelijke map is geen probleem.

	copyPath := filepath.Join(dir, filepath.Base(path))
	if err := copyFile(path, copyPath); err != nil {
		return err
	}

	return trash([]string{copyPath})
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close() //nolint:errcheck // Alleen gelezen.

	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close() //nolint:errcheck,gosec // De kopieerfout is de fout die telt.
		return err
	}

	return out.Close()
}

func toGitSelection(selection []LineSelection) []git.LineSelection {
	result := make([]git.LineSelection, 0, len(selection))
	for _, s := range selection {
		result = append(result, git.LineSelection{Hunk: s.Hunk, Header: s.Header, Lines: s.Lines})
	}

	return result
}
