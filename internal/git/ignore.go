package git

import (
	"context"
	"slices"
	"strconv"
	"strings"
)

// IgnoreMatch is de regel die een bestand negeert (git check-ignore -v).
type IgnoreMatch struct {
	// Source is het bestand met de regel, zoals git het noemt: ".gitignore", ".git/info/exclude", of het pad van
	// het globale bestand. Line is de regel daarin.
	Source  string
	Line    int
	Pattern string
}

// CheckIgnore zegt welke regel path negeert. found is onwaar als geen enkele regel het doet. --no-index laat
// ook de regel zien voor een bestand dat al gevolgd wordt, dat git dan toch niet negeert.
func (r *Runner) CheckIgnore(ctx context.Context, root, path string) (match IgnoreMatch, found bool, err error) {
	// -z kan alleen met --stdin: het pad gaat als invoer mee, nooit als argument dat een optie kan lijken.
	// check-ignore kent geen pathspec-magie, dus GIT_LITERAL_PATHSPECS=1 van de Runner geeft er een fout;
	// het pad is hier geen pathspec maar een naam.
	args := []string{"check-ignore", "--verbose", "--no-index", "-z", "--stdin"}
	out, err := r.runEnv(ctx, root, false, []byte(path+"\x00"), args, []string{"GIT_LITERAL_PATHSPECS=0"})
	if isExit(err, 1) {
		return IgnoreMatch{}, false, nil
	}
	if err != nil {
		return IgnoreMatch{}, false, err
	}

	// "<bron>\0<regelnummer>\0<patroon>\0<pad>\0"
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(fields) < 4 {
		return IgnoreMatch{}, false, nil
	}
	line, err := strconv.Atoi(fields[1])
	if err != nil {
		return IgnoreMatch{}, false, nil //nolint:nilerr // Een uitvoer die we niet lezen, is geen regel om te tonen.
	}

	return IgnoreMatch{Source: fields[0], Line: line, Pattern: fields[2]}, true, nil
}

// IsTracked zegt of path in de index zit.
func (r *Runner) IsTracked(ctx context.Context, root, path string) (bool, error) {
	out, err := r.Read(ctx, root, "ls-files", "-z", "--end-of-options", path)
	if err != nil {
		return false, err
	}

	return len(out) > 0, nil
}

// TrackedExactly zegt of path zelf een bestand in de index is; IsTracked is ook waar voor een map met gevolgde
// bestanden.
func (r *Runner) TrackedExactly(ctx context.Context, root, path string) (bool, error) {
	out, err := r.Read(ctx, root, "ls-files", "-z", "--end-of-options", path)
	if err != nil {
		return false, err
	}

	return slices.Contains(strings.Split(string(out), "\x00"), path), nil
}

// IgnoredButTracked geeft de bestanden die in de index zitten en die een regel in .gitignore (of een ander
// bestand met regels) zou negeren: ze blijven gevolgd, tot ze uit de index gaan.
func (r *Runner) IgnoredButTracked(ctx context.Context, root string) ([]string, error) {
	out, err := r.Read(ctx, root, "ls-files", "-z", "--cached", "--ignored", "--exclude-standard")
	if err != nil {
		return nil, err
	}

	var files []string
	for _, name := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if name != "" {
			files = append(files, name)
		}
	}

	return files, nil
}

// RemoveFromIndex haalt paths uit de index, zonder de bestanden te verwijderen (git rm --cached).
func (r *Runner) RemoveFromIndex(ctx context.Context, root string, paths []string) error {
	args := append([]string{"rm", "--cached", "-r", "--quiet", "--"}, paths...)
	_, err := r.Run(ctx, root, args...)

	return err
}
