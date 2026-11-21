package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"

	"git-client-mx/internal/desktop"
	"git-client-mx/internal/git"
)

// FileOpener opent file in een editor. editor is de commandoregel uit de instellingen van de gebruiker (het bestand komt als
// laatste argument), of leeg voor het programma dat het systeem voor dit bestandstype kent.
type FileOpener func(editor, file string) error

// OpenInEditor opent het bestand path zoals het in commit hash stond in de editor van de gebruiker (ROADMAP 53). Het bestand
// komt als alleen-lezen kopie in een tijdelijke map, met de volledige hash in het pad: wat de gebruiker daar wijzigt komt
// nergens terug, en twee commits van hetzelfde bestand overschrijven elkaar niet. Een binair of te groot bestand opent hier
// niet.
func (s *BrowseService) OpenInEditor(ctx context.Context, root, hash, path, editor string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if s.opener == nil {
		return &Error{Code: CodeUnsupported, Detail: "opening a file in an editor is only possible in the desktop app"}
	}
	if !git.ValidHash(hash) {
		return invalidArgument("invalid revision")
	}
	if err := validPath(path); err != nil {
		return err
	}

	data, err := s.workspace.git.BlobAt(ctx, root, hash+":"+path, MaxBrowseFileBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		return invalidArgument("the file is too large to open")
	case err != nil:
		return toError(err)
	case data == nil:
		return &Error{Code: CodeNotFound, Detail: path}
	}

	file := filepath.Join(os.TempDir(), "git-client-mx-browse", hash, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	// Een eerdere, alleen-lezen kopie weg: schrijven eroverheen mislukt op Windows.
	_ = os.Remove(file)
	if err := os.WriteFile(file, data, 0o400); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	if err := s.opener(editor, file); err != nil {
		switch {
		case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
			return &Error{Code: CodeEditorNotFound, Detail: editor}
		case errors.Is(err, desktop.ErrEditorCommand):
			return invalidArgument("the editor command is not valid")
		case errors.Is(err, errors.ErrUnsupported):
			return &Error{Code: CodeUnsupported, Detail: err.Error()}
		default:
			return &Error{Code: CodeInternal, Detail: err.Error()}
		}
	}

	return nil
}
