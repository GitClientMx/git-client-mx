package git

import (
	"context"
	"strings"
)

// Archive schrijft de bestanden van commit als zip, tar of tar.gz naar file (git archive), zonder
// geschiedenis. Wat .gitattributes met export-ignore uitsluit, zit er niet in.
func (r *Runner) Archive(ctx context.Context, root, commit, format, file string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "archive", "--format="+format, "--output="+file, "--end-of-options", commit)

	return err
}

// RefExists zegt of ref precies zo bestaat (refs/…).
func (r *Runner) RefExists(ctx context.Context, root, ref string) bool {
	if !strings.HasPrefix(ref, "refs/") {
		return false
	}
	_, err := r.Read(ctx, root, "show-ref", "--verify", "--quiet", ref)

	return err == nil
}

// Bundle schrijft geschiedenis in één bestand dat te klonen en te fetchen is (git bundle). Zonder ref
// alle lokale branches, tags en HEAD; anders alleen die ref, voluit (refs/heads/…, refs/tags/…).
func (r *Runner) Bundle(ctx context.Context, root, ref, file string) error {
	args := []string{"bundle", "create", file}
	switch {
	case ref == "":
		args = append(args, "--branches", "--tags", "HEAD")
	case r.RefExists(ctx, root, ref):
		args = append(args, ref)
	default:
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, args...)

	return err
}
