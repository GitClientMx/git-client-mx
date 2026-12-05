package git

import (
	"context"
	"strings"
)

// Replacement is een vervanging uit refs/replace: git leest Replacement waar Original staat.
type Replacement struct {
	Original    string
	Replacement string
}

// Replacements geeft de vervangingen van de repository.
func (r *Runner) Replacements(ctx context.Context, root string) ([]Replacement, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname:lstrip=2)%00%(objectname)", "refs/replace/")
	if err != nil {
		return nil, err
	}

	var list []Replacement
	for _, line := range strings.Split(string(out), "\n") {
		if original, replacement, found := strings.Cut(line, "\x00"); found {
			list = append(list, Replacement{Original: original, Replacement: replacement})
		}
	}

	return list, nil
}

// CommitSummary geeft de hash en het onderwerp van de commit rev zelf, zonder vervangingen; als rev
// geen commit aanwijst is de fout ErrInvalidRevision.
func (r *Runner) CommitSummary(ctx context.Context, root, rev string) (hash, subject string, err error) {
	out, err := r.Read(ctx, root, "--no-replace-objects", "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if isExit(err, 1) {
		return "", "", ErrInvalidRevision
	}
	if err != nil {
		return "", "", err
	}
	hash = strings.TrimSpace(string(out))

	out, err = r.Read(ctx, root, "--no-replace-objects", "log", "-1", "--format=%s", hash, "--")
	if err != nil {
		return "", "", err
	}

	return hash, strings.TrimRight(string(out), "\r\n"), nil
}

// Replace laat git de commit replacement lezen waar original staat (git replace). Bestaat er al een
// vervanging voor original, dan weigert git.
func (r *Runner) Replace(ctx context.Context, root, original, replacement string) error {
	if !ValidHash(original) || !ValidHash(replacement) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "replace", original, replacement)

	return err
}

// DeleteReplacement haalt de vervanging van original weg.
func (r *Runner) DeleteReplacement(ctx context.Context, root, original string) error {
	if !ValidHash(original) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "replace", "--delete", original)

	return err
}
