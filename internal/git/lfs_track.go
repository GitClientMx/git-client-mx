package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Wat Git LFS bewaart, staat als patroon in .gitattributes. De app laat git-lfs dat bestand
// bijwerken bij track, alleen dat in de root.

// ErrAttributesNotRegular betekent dat .gitattributes in de root geen gewoon bestand is.
var ErrAttributesNotRegular = errors.New("git: .gitattributes is not a regular file")

// LFSPatterns geeft de patronen die .gitattributes in de root aan Git LFS geeft, zoals git-lfs ze
// noemt: een spatie als spatie, andere ontsnappingen zoals ze er staan.
func (r *Runner) LFSPatterns(root string) ([]string, error) {
	_, lines, err := attributesLines(root)
	if err != nil {
		return nil, err
	}

	var patterns []string
	for _, line := range lines {
		if pattern, ok := lfsPatternOf(line); ok {
			patterns = append(patterns, pattern)
		}
	}

	return patterns, nil
}

// LFSUntrack haalt de regels van pattern, zoals LFSPatterns het noemt, uit .gitattributes en laat
// de rest staan zoals hij is. De app doet dat zelf: `git lfs untrack` vindt op Windows geen patroon
// met een "\" erin, en die schrijft `git lfs track --filename` bij tekens als "[".
func (r *Runner) LFSUntrack(root, pattern string) error {
	path, lines, err := attributesLines(root)
	if err != nil || lines == nil {
		return err
	}

	kept := slices.DeleteFunc(lines, func(line string) bool {
		found, ok := lfsPatternOf(line)

		return ok && found == pattern
	})

	// Het bestand bestaat al, dus de rechten blijven zoals ze zijn.
	return os.WriteFile(path, []byte(strings.Join(kept, "")), 0o644)
}

// attributesLines geeft het pad van .gitattributes in root en zijn regels met hun regeleinde; geen
// regels als het bestand er niet is.
func attributesLines(root string) (string, []string, error) {
	path := filepath.Join(root, ".gitattributes")
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return path, nil, nil
	case err != nil:
		return path, nil, err
	case !info.Mode().IsRegular():
		return path, nil, ErrAttributesNotRegular
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return path, nil, err
	}

	return path, strings.SplitAfter(string(data), "\n"), nil
}

// lfsPatternOf geeft het patroon van een regel die filter=lfs zet.
func lfsPatternOf(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") || !lfsAttribute.MatchString(line) {
		return "", false
	}

	return strings.ReplaceAll(strings.Fields(line)[0], "[[:space:]]", " "), true
}

// LFSFilterConfigured zegt of git het filter van LFS kent. Zonder doet een patroon in
// .gitattributes niets en komt het hele bestand in de repository.
func (r *Runner) LFSFilterConfigured(ctx context.Context, root string) (bool, error) {
	_, err := r.Read(ctx, root, "config", "--get-regexp", `^filter\.lfs\.(clean|process)$`)
	if isExit(err, 1) {
		return false, nil
	}

	return err == nil, err
}

// LFSTrack geeft pattern aan Git LFS (`git lfs track`). Met literal is het een bestandsnaam, waarin
// tekens als "*" en "[" zichzelf zijn. Zie LFSPull voor GIT_LITERAL_PATHSPECS.
func (r *Runner) LFSTrack(ctx context.Context, root, pattern string, literal bool) error {
	args := []string{"lfs", "track"}
	if literal {
		args = append(args, "--filename")
	}

	if _, err := r.runEnv(ctx, root, false, nil, append(args, "--", pattern), []string{"GIT_LITERAL_PATHSPECS=0"}); err != nil {
		return fmt.Errorf("git lfs track: %w", err)
	}

	return nil
}
