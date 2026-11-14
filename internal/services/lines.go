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

// StageLines zet de gekozen regels van path in de index.
func (s *ChangesService) StageLines(ctx context.Context, root, path string, selection []LineSelection) error {
	file, err := s.fileWithChanges(ctx, root, path)
	if err != nil {
		return err
	}
	if file.Unstaged == git.ChangeNone {
		return invalidArgument("no unstaged changes: " + path)
	}

	return toError(s.workspace.git.StageLines(ctx, root, path, file.Unstaged == git.ChangeUntracked, toGitSelection(selection)))
}

// UnstageLines haalt de gekozen regels van path uit de index.
func (s *ChangesService) UnstageLines(ctx context.Context, root, path string, selection []LineSelection) error {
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

	return toError(s.workspace.git.UnstageLines(ctx, root, path, toGitSelection(selection)))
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
		s.workspace.record(ctx, root, undoRecord{Kind: UndoDiscard, Title: "Regels weggegooid in \"" + path + "\"", Files: files})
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
