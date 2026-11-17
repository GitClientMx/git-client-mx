package git

import (
	"context"
	"strings"
)

// IdentityValue is user.name of user.email, met waar git hem vandaan haalt.
type IdentityValue struct {
	Value string
	// Scope is "global", "local", "system", "worktree" of "command"; leeg als hij nergens staat.
	// Een waarde uit een includeIf telt voor de scope van het bestand dat hem invoegt.
	Scope string
}

// IdentityKey geeft user.name of user.email zoals git hem in dir gebruikt; dir mag ook buiten een
// repository liggen.
func (r *Runner) IdentityKey(ctx context.Context, dir, key string) (IdentityValue, error) {
	out, err := r.Read(ctx, dir, "config", "--show-scope", "-z", "--get", key)
	if isExit(err, 1) {
		return IdentityValue{}, nil
	}
	if err != nil {
		return IdentityValue{}, err
	}

	// "<scope>\0<waarde>\0"
	scope, value, _ := strings.Cut(strings.TrimSuffix(string(out), "\x00"), "\x00")

	return IdentityValue{Value: value, Scope: scope}, nil
}

// ScopedConfig geeft een waarde uit één scope ("global" of "local"); leeg als hij daar niet staat.
func (r *Runner) ScopedConfig(ctx context.Context, dir, scope, key string) (string, error) {
	out, err := r.Read(ctx, dir, "config", "--"+scope, "-z", "--get", key)
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSuffix(string(out), "\x00"), nil
}

// SetScopedConfig zet een waarde in één scope; leeg haalt hem daar weg.
func (r *Runner) SetScopedConfig(ctx context.Context, dir, scope, key, value string) error {
	if value == "" {
		_, err := r.Run(ctx, dir, "config", "--"+scope, "--unset-all", key)
		// 5: de sleutel stond er niet; dan is hij al weg.
		if isExit(err, 5) {
			return nil
		}

		return err
	}

	// Na "--" is een waarde die met een streepje begint geen optie.
	_, err := r.Run(ctx, dir, "config", "--"+scope, "--replace-all", "--", key, value)

	return err
}
