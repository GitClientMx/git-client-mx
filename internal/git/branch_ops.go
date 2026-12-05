package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrNotMerged betekent dat een branch commits heeft die nergens anders staan: niet in HEAD en
// niet in zijn upstream. Verwijderen gooit die commits weg.
var ErrNotMerged = errors.New("git: branch is not fully merged")

// Switch wisselt naar lokale branch name. Ongecommitte wijzigingen gaan mee als dat zonder
// conflict kan; anders weigert git en blijft alles zoals het was.
func (r *Runner) Switch(ctx context.Context, root, name string) error {
	_, err := r.Run(ctx, root, "switch", "--no-guess", "--end-of-options", name)

	return err
}

// SwitchToRemote maakt een lokale branch die remote branch remote (zoals "origin/feature")
// volgt, en wisselt ernaartoe. local is de naam van de nieuwe lokale branch.
func (r *Runner) SwitchToRemote(ctx context.Context, root, remote, local string) error {
	_, err := r.Run(ctx, root, "switch", "--create", local, "--track", "--end-of-options", "refs/remotes/"+remote)

	return err
}

// CreateBranch maakt branch name op startPoint (een branch of hash; leeg is HEAD), en wisselt er
// met checkout direct naartoe.
func (r *Runner) CreateBranch(ctx context.Context, root, name, startPoint string, checkout bool) error {
	args := []string{"branch", "--end-of-options", name}
	if checkout {
		args = []string{"switch", "--create", name, "--no-track", "--end-of-options"}
	}
	if startPoint != "" {
		args = append(args, startPoint)
	} else if checkout {
		args = append(args, "HEAD")
	}

	_, err := r.Run(ctx, root, args...)

	return err
}

// RenameBranch hernoemt lokale branch from naar to.
func (r *Runner) RenameBranch(ctx context.Context, root, from, to string) error {
	_, err := r.Run(ctx, root, "branch", "--move", "--end-of-options", from, to)

	return err
}

// DeleteBranch verwijdert lokale branch name. Zonder force alleen als zijn commits ook in HEAD of
// in zijn upstream staan; anders is de fout ErrNotMerged.
func (r *Runner) DeleteBranch(ctx context.Context, root, name string, force bool) error {
	if !force {
		merged, err := r.IsMergedSomewhere(ctx, root, name)
		if err != nil {
			return err
		}
		if !merged {
			return ErrNotMerged
		}
	}

	// Na de eigen controle altijd -D: -d kijkt naar iets andere dingen dan wij en zou alsnog
	// kunnen weigeren met een melding die we dan weer moeten lezen.
	_, err := r.Run(ctx, root, "branch", "--delete", "--force", "--end-of-options", name)

	return err
}

// IsMergedSomewhere zegt of de commits van lokale branch name ook in HEAD of zijn upstream staan.
func (r *Runner) IsMergedSomewhere(ctx context.Context, root, name string) (bool, error) {
	// Op een branch zonder commits (orphan) is er geen HEAD om in te zitten.
	head, err := r.Head(ctx, root)
	if err != nil {
		return false, err
	}
	var targets []string
	if head.Commit != "" {
		targets = append(targets, "HEAD")
	}

	upstream, err := r.upstreamOf(ctx, root, name)
	if err != nil {
		return false, err
	}
	if upstream != "" {
		targets = append(targets, "refs/remotes/"+upstream)
	}

	for _, target := range targets {
		ok, err := r.IsAncestor(ctx, root, "refs/heads/"+name, target)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}

	return false, nil
}

// UniqueCommits telt de commits van lokale branch name die nergens anders staan: niet in HEAD en niet
// op een remote branch. Is dat nul, dan verliest het verwijderen van de branch geen commits.
func (r *Runner) UniqueCommits(ctx context.Context, root, name string) (int, error) {
	head, err := r.Head(ctx, root)
	if err != nil {
		return 0, err
	}
	args := []string{"rev-list", "--count", "refs/heads/" + name, "--not", "--remotes"}
	if head.Commit != "" {
		args = append(args, "HEAD")
	}

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return 0, err
	}

	count, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, fmt.Errorf("git rev-list: unexpected output %q", strings.TrimSpace(string(out)))
	}

	return count, nil
}

// IsAncestor zegt of commit ancestor in de geschiedenis van descendant zit.
func (r *Runner) IsAncestor(ctx context.Context, root, ancestor, descendant string) (bool, error) {
	_, err := r.Read(ctx, root, "merge-base", "--is-ancestor", "--end-of-options", ancestor, descendant)
	switch {
	case err == nil:
		return true, nil
	case isExit(err, 1):
		return false, nil
	default:
		return false, err
	}
}
