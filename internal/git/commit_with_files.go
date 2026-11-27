package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// CommitWithFiles maakt een commit met parent als ouder, met dezelfde bestanden als parent en daarbij files (pad naar inhoud);
// een pad dat parent al heeft, krijgt de nieuwe inhoud. Het raakt geen werkmap en niet de index van de gebruiker: de bestanden
// gaan in een tijdelijke index, daarvan komt de tree. De commit heeft de vaste identiteit van de app en geen handtekening, zoals
// een snapshot. Het zet geen ref: wie de commit wil bewaren, maakt zelf een branch.
//
// Een pad moet binnen de repository blijven: geen absoluut pad, geen `..`, niet in .git.
func (r *Runner) CommitWithFiles(ctx context.Context, root, parent string, files map[string][]byte, message string) (string, error) {
	if !ValidHash(parent) {
		return "", ErrInvalidRevision
	}
	if len(files) == 0 {
		return "", errors.New("git commit-with-files: no files")
	}

	names := make([]string, 0, len(files))
	for name := range files {
		if !validRepoPath(name) {
			return "", fmt.Errorf("git commit-with-files: invalid path %q", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)

	dir, err := os.MkdirTemp("", "git-client-mx-propose-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)

	// Een lege index die git zelf aanmaakt: een leeg bestand leest git als kapotte index.
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	if _, err := r.runEnv(ctx, root, false, nil, indexArgs("read-tree", parent), env); err != nil {
		return "", err
	}

	var entries bytes.Buffer
	for _, name := range names {
		blob, err := r.runEnv(ctx, root, false, files[name], []string{"hash-object", "-w", "--stdin"}, nil)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&entries, "100644 %s\t%s\x00", strings.TrimSpace(string(blob)), name)
	}
	if _, err := r.runEnv(ctx, root, false, entries.Bytes(), indexArgs("update-index", "-z", "--index-info"), env); err != nil {
		return "", err
	}

	out, err := r.runEnv(ctx, root, false, nil, indexArgs("write-tree"), env)
	if err != nil {
		return "", err
	}

	return r.CommitSnapshot(ctx, root, strings.TrimSpace(string(out)), parent, message)
}

// validRepoPath zegt of name een pad is dat veilig in een tree kan: relatief, schoon, met / als scheidingsteken, zonder `..` en
// niet in .git.
func validRepoPath(name string) bool {
	if name == "" || strings.ContainsAny(name, "\x00\\") || path.IsAbs(name) || path.Clean(name) != name || name == "." {
		return false
	}
	first, _, _ := strings.Cut(name, "/")

	return first != ".." && !strings.EqualFold(first, ".git")
}
