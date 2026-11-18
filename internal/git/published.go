package git

import (
	"context"
	"errors"
	"strings"
)

// Unpublished geeft de commits uit hashes die nog op geen remote staan: niet te bereiken vanaf een
// remote branch of een tag. Een forge kent die nog niet, dus naar hun CI vragen heeft geen zin.
// De hashes moeten volledig zijn (hexadecimaal); ze gaan als argument naar git.
func (r *Runner) Unpublished(ctx context.Context, root string, hashes []string) (map[string]bool, error) {
	unpublished := map[string]bool{}
	if len(hashes) == 0 {
		return unpublished, nil
	}
	for _, hash := range hashes {
		if !FullHash(hash) {
			return nil, errors.New("git: not a full commit hash: " + hash)
		}
	}

	// Zonder remote branches en tags staat er niets op een remote; rev-list zou dan de hele
	// historie geven.
	refs, err := r.Read(ctx, root, "for-each-ref", "--count=1", "--format=%(refname)", "refs/remotes", "refs/tags")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(refs)) == "" {
		for _, hash := range hashes {
			unpublished[hash] = true
		}
		return unpublished, nil
	}

	// Wat vanaf de hashes te bereiken is en niet vanaf een remote of tag: meestal een handvol.
	args := append([]string{"rev-list"}, hashes...)
	out, err := r.Read(ctx, root, append(args, "--not", "--remotes", "--tags")...)
	if err != nil {
		return nil, err
	}

	wanted := map[string]bool{}
	for _, hash := range hashes {
		wanted[hash] = true
	}
	for _, line := range strings.Fields(string(out)) {
		if wanted[line] {
			unpublished[line] = true
		}
	}

	return unpublished, nil
}

// FullHash zegt of s een volledige commit-hash is: 40 (SHA-1) of 64 (SHA-256) kleine
// hexadecimale tekens.
func FullHash(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}

	return strings.Trim(s, "0123456789abcdef") == ""
}
