package git

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Is dit al binnen? (roadmap 85): dezelfde wijziging onder een andere hash, na een rebase of een
// cherry-pick. Git herkent die aan de patch-id: een hash over de inhoud van de wijziging. We gebruiken
// `git cherry` en `git patch-id` en bouwen geen eigen vergelijking.

// CherryCommit is één commit van `git cherry`: of de basis dezelfde wijziging al heeft.
type CherryCommit struct {
	Hash string
	// Equivalent is waar als de basis een commit met dezelfde patch-id heeft ("-" bij git cherry).
	Equivalent bool
}

// Cherry geeft de commits van head die niet in upstream zitten, en per commit of upstream dezelfde
// wijziging al heeft (`git cherry upstream head`). Git slaat merge-commits over: wie de uitkomst als
// bewijs wil gebruiken, controleert met HasMerges dat er geen zijn.
func (r *Runner) Cherry(ctx context.Context, root, upstream, head string) ([]CherryCommit, error) {
	out, err := r.Read(ctx, root, "cherry", "--end-of-options", upstream, head)
	if err != nil {
		return nil, err
	}

	var commits []CherryCommit
	for line := range strings.Lines(string(out)) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		mark, hash, ok := strings.Cut(line, " ")
		if !ok || (mark != "+" && mark != "-") {
			return nil, fmt.Errorf("git cherry: unexpected output %q", line)
		}
		commits = append(commits, CherryCommit{Hash: hash, Equivalent: mark == "-"})
	}

	return commits, nil
}

// HasMerges zegt of er merge-commits in upstream..head zitten. `git cherry` kijkt daar niet naar, dus
// zonder deze controle zou een branch met een merge (en een handmatig opgelost conflict) te veilig lijken.
func (r *Runner) HasMerges(ctx context.Context, root, upstream, head string) (bool, error) {
	out, err := r.Read(ctx, root, "rev-list", "--count", "--merges", head, "--not", upstream)
	if err != nil {
		return false, err
	}

	count, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return false, fmt.Errorf("git rev-list: unexpected output %q", strings.TrimSpace(string(out)))
	}

	return count > 0, nil
}

// PatchID geeft de stabiele patch-id van commit hash: dezelfde wijziging geeft dezelfde id, ook onder een
// andere hash. Een commit zonder wijziging (leeg, of een merge) heeft er geen; dan is het resultaat "".
func (r *Runner) PatchID(ctx context.Context, root, hash string) (string, error) {
	diff, err := r.Read(ctx, root, "diff-tree", "--patch", "--root", "--no-commit-id", "--no-ext-diff", "--end-of-options", hash)
	if err != nil {
		return "", err
	}
	if len(bytes.TrimSpace(diff)) == 0 {
		return "", nil
	}

	out, err := r.RunInput(ctx, root, diff, "patch-id", "--stable")
	if err != nil {
		return "", err
	}

	id, _, _ := strings.Cut(strings.TrimSpace(string(out)), " ")

	return id, nil
}

// ChangedFiles geeft de paden die van from tot to zijn veranderd (`git diff --name-only from...to`, dus
// vanaf de gemeenschappelijke voorouder). Zonder rename-detectie: een hernoemd bestand telt met zijn oude én zijn nieuwe pad.
func (r *Runner) ChangedFiles(ctx context.Context, root, from, to string) ([]string, error) {
	out, err := r.Read(ctx, root, "diff", "--name-only", "-z", "--no-ext-diff", "--no-renames", from+"..."+to, "--")
	if err != nil {
		return nil, err
	}

	var files []string
	for _, path := range strings.Split(string(out), "\x00") {
		if path != "" {
			files = append(files, path)
		}
	}

	return files, nil
}

// SameAuthorCommit is een commit met zijn auteur en auteursdatum: wat een cherry-pick of rebase behoudt.
type SameAuthorCommit struct {
	Hash       string
	AuthorTime int64
	Email      string
}

// RecentAuthored geeft hoogstens limit niet-merge-commits uit alle refs, de nieuwste eerst, met auteur en
// auteursdatum. Het zijn de kandidaten voor de tweeling van een commit: een cherry-pick of rebase laat die twee
// ongemoeid.
func (r *Runner) RecentAuthored(ctx context.Context, root string, limit int) ([]SameAuthorCommit, error) {
	out, err := r.Read(ctx, root, "log", "--all", "--no-merges", "--max-count="+strconv.Itoa(limit), "--format=%H %at %ae")
	if err != nil {
		return nil, err
	}

	var commits []SameAuthorCommit
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		at, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		commits = append(commits, SameAuthorCommit{Hash: fields[0], AuthorTime: at, Email: fields[2]})
	}

	return commits, nil
}

// RefsContaining geeft de korte namen van de lokale en remote branches die commit hash bevatten.
func (r *Runner) RefsContaining(ctx context.Context, root, hash string) ([]string, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--contains", hash, "--format=%(refname:short)", "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}

	var refs []string
	for line := range strings.Lines(string(out)) {
		line = strings.TrimSpace(line)
		// origin/HEAD is een alias, geen branch.
		if line != "" && !strings.HasSuffix(line, "/HEAD") && line != "origin" {
			refs = append(refs, line)
		}
	}

	return refs, nil
}
