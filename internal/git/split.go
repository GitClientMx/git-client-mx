package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Een bereik commits opnieuw verdelen over andere commits (roadmap 40). Het bouwen gaat zonder de
// werkmap of de index van de gebruiker aan te raken: elke nieuwe commit krijgt zijn boom uit een
// tijdelijke index (GIT_INDEX_FILE), en pas aan het eind gaat de branch met update-ref naar de
// nieuwe keten. Is de boom van de laatste commit gelijk aan die van de oude kop, dan is er niets
// verloren gegaan, en klopt ook de werkmap nog.

// ErrSplitMismatch betekent dat de boom van de nieuwe keten niet gelijk is aan die van de oude: de
// verdeling miste iets, en de branch is niet verschoven.
var ErrSplitMismatch = errors.New("git: the new commits do not add up to the old tree")

// WholeFile is een bestand dat als geheel in een commit gaat: nieuw, verwijderd, hernoemd, binair, of
// met een andere modus. De inhoud komt uit de doelboom.
type WholeFile struct {
	Path string
	// OldPath is het pad voor een hernoeming; dat verdwijnt dan uit de boom.
	OldPath string
}

// TreeAfter maakt een boom uit baseTree met de wijzigingen van patches (patches tegen baseTree, zoals
// BuildPatch ze maakt) en van de bestanden in whole, die uit targetTree komen. Het raakt de index
// en de werkmap van de repository niet aan; de boom staat daarna wel als objecten in de repository.
func (r *Runner) TreeAfter(ctx context.Context, root, baseTree, targetTree string, patches [][]byte, whole []WholeFile) (string, error) {
	if !ValidHash(baseTree) || !ValidHash(targetTree) {
		return "", ErrInvalidRevision
	}

	dir, err := os.MkdirTemp("", "git-client-mx-split-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // Een tijdelijke map.

	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	run := func(input []byte, args ...string) ([]byte, error) {
		return r.runEnv(ctx, root, false, input, indexArgs(args...), env)
	}

	if _, err := run(nil, "read-tree", baseTree); err != nil {
		return "", err
	}

	if len(whole) > 0 {
		info, err := r.indexInfo(ctx, root, targetTree, whole)
		if err != nil {
			return "", err
		}
		if _, err := run(info, "update-index", "-z", "--index-info"); err != nil {
			return "", err
		}
	}

	if len(patches) > 0 {
		if _, err := run(bytes.Join(patches, nil), "apply", "--cached", "--whitespace=nowarn", "-"); err != nil {
			return "", err
		}
	}

	out, err := run(nil, "write-tree")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// indexInfo maakt de invoer voor `update-index -z --index-info`: per bestand zijn regel in targetTree,
// of een verwijdering als het daar niet staat; en een verwijdering van het oude pad bij een hernoeming.
func (r *Runner) indexInfo(ctx context.Context, root, targetTree string, files []WholeFile) ([]byte, error) {
	const zero = "0000000000000000000000000000000000000000"

	var info bytes.Buffer
	for _, file := range files {
		out, err := r.Read(ctx, root, "ls-tree", "-z", "--end-of-options", targetTree, "--", file.Path)
		if err != nil {
			return nil, err
		}

		// "<modus> <soort> <hash>\t<pad>\0", of niets als het bestand er niet is.
		entry := strings.TrimSuffix(string(out), "\x00")
		if meta, _, found := strings.Cut(entry, "\t"); found {
			fields := strings.Fields(meta)
			if len(fields) != 3 {
				return nil, fmt.Errorf("git ls-tree: unexpected output %q", entry)
			}
			fmt.Fprintf(&info, "%s %s\t%s\x00", fields[0], fields[2], file.Path)
		} else {
			fmt.Fprintf(&info, "0 %s\t%s\x00", zero, file.Path)
		}

		if file.OldPath != "" && file.OldPath != file.Path {
			fmt.Fprintf(&info, "0 %s\t%s\x00", zero, file.OldPath)
		}
	}

	return info.Bytes(), nil
}

// CommitTree maakt een commit met deze boom en ouder, met message als bericht, zonder een branch te
// verplaatsen. Een lege parent maakt een eerste commit. Is commit.gpgsign aan, dan ondertekent git hem.
func (r *Runner) CommitTree(ctx context.Context, root, tree, parent, message string) (string, error) {
	if !ValidHash(tree) || (parent != "" && !ValidHash(parent)) {
		return "", ErrInvalidRevision
	}

	args := []string{"commit-tree", "-F", "-"}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	args = append(args, "--end-of-options", tree)

	out, err := r.RunInput(ctx, root, []byte(message), args...)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// MoveBranch zet de branch (een korte naam) op commit to, maar alleen als hij nog op from staat: staat
// hij er intussen anders, dan is er niets gebeurd. Het reflog-bericht is reason.
func (r *Runner) MoveBranch(ctx context.Context, root, branch, to, from, reason string) error {
	if !ValidHash(to) || !ValidHash(from) || !safeRefName(branch) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "update-ref", "-m", reason, "--end-of-options", "refs/heads/"+branch, to, from)

	return err
}
