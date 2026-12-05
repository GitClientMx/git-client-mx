package git

import (
	"context"
	"strconv"
	"strings"
)

// BaseCount is hoeveel commits een branch voor en achter HEAD loopt.
type BaseCount struct {
	// Ahead is hoeveel commits de branch heeft die HEAD niet heeft; Behind andersom.
	Ahead  int
	Behind int
}

// AgainstHead telt voor elke lokale en remote branch hoeveel commits hij voor en achter HEAD loopt, op de korte naam
// ("main", "origin/main"). Eén aanroep van git met %(ahead-behind:HEAD); een git die dat niet kent, telt per branch.
// Zonder commits op HEAD is het resultaat leeg.
func (r *Runner) AgainstHead(ctx context.Context, root string) (map[string]BaseCount, error) {
	head, err := r.Head(ctx, root)
	if err != nil {
		return map[string]BaseCount{}, err
	}
	if head.Commit == "" {
		return r.againstNothing(ctx, root)
	}

	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname)%00%(ahead-behind:HEAD)", "refs/heads", "refs/remotes")
	if err != nil {
		return r.againstHeadOneByOne(ctx, root)
	}

	counts := map[string]BaseCount{}
	for _, line := range strings.Split(string(out), "\n") {
		ref, numbers, found := strings.Cut(line, "\x00")
		if !found {
			continue
		}
		fields := strings.Fields(numbers)
		if len(fields) != 2 {
			continue
		}
		ahead, errAhead := strconv.Atoi(fields[0])
		behind, errBehind := strconv.Atoi(fields[1])
		if errAhead != nil || errBehind != nil {
			continue
		}
		counts[shortRef(ref)] = BaseCount{Ahead: ahead, Behind: behind}
	}

	return counts, nil
}

// againstNothing is AgainstHead op een branch zonder commits (een lege of orphan branch): HEAD heeft
// niets, dus elke commit van een andere branch ontbreekt er. Zonder telling zou alles "gemerged" lijken.
func (r *Runner) againstNothing(ctx context.Context, root string) (map[string]BaseCount, error) {
	branches, err := r.Branches(ctx, root)
	if err != nil {
		return nil, err
	}

	counts := map[string]BaseCount{}
	for _, branch := range branches {
		out, err := r.Read(ctx, root, "rev-list", "--count", "--end-of-options", branch.Commit)
		if err != nil {
			continue
		}
		if ahead, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil {
			counts[branch.Name] = BaseCount{Ahead: ahead}
		}
	}

	return counts, nil
}

// againstHeadOneByOne is AgainstHead voor een git zonder %(ahead-behind): één rev-list per branch.
func (r *Runner) againstHeadOneByOne(ctx context.Context, root string) (map[string]BaseCount, error) {
	branches, err := r.Branches(ctx, root)
	if err != nil {
		return nil, err
	}

	counts := map[string]BaseCount{}
	for _, branch := range branches {
		out, err := r.Read(ctx, root, "rev-list", "--left-right", "--count", "--end-of-options", branch.Commit+"...HEAD")
		if err != nil {
			continue
		}
		fields := strings.Fields(string(out))
		if len(fields) != 2 {
			continue
		}
		ahead, _ := strconv.Atoi(fields[0])
		behind, _ := strconv.Atoi(fields[1])
		counts[branch.Name] = BaseCount{Ahead: ahead, Behind: behind}
	}

	return counts, nil
}

// shortRef maakt van "refs/heads/main" "main" en van "refs/remotes/origin/main" "origin/main".
func shortRef(ref string) string {
	if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok {
		return name
	}

	return strings.TrimPrefix(ref, "refs/remotes/")
}

// DeleteRemoteBranch verwijdert branch name op remote (git push --delete). De remote-tracking branch gaat mee weg.
func (r *Runner) DeleteRemoteBranch(ctx context.Context, root, remote, name string) error {
	if remote == "" || strings.HasPrefix(remote, "-") || name == "" || strings.HasPrefix(name, "-") {
		return ErrInvalidRevision
	}

	out, err := r.RunProgress(ctx, root, nil, "push", "--porcelain", "--end-of-options", remote, ":refs/heads/"+name)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "!\t") {
			return ErrPushRejected
		}
	}

	return err
}
