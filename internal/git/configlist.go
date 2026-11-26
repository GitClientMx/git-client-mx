package git

import (
	"bytes"
	"context"
	"strings"
)

// ConfigSetting is één regel uit `git config --list --show-origin --show-scope -z`.
type ConfigSetting struct {
	// Scope is system, global, local, worktree of command.
	Scope string
	// Origin is waar de regel vandaan komt, zoals git hem geeft: "file:/pad/naar/config", "command line:" of "blob:…".
	Origin string
	Key    string
	Value  string
	// HasValue is onwaar bij een sleutel zonder "=" (een boolean die aan staat).
	HasValue bool
}

// File is het pad van het configbestand, of leeg als de regel niet uit een bestand komt (de opdrachtregel).
func (e ConfigSetting) File() string {
	return strings.TrimPrefix(e.Origin, "file:")
}

// IsRiskyConfigKey zegt of de sleutel een commando kan starten (core.editor, credential.helper, *.textconv, …).
func IsRiskyConfigKey(key string) bool {
	return isRiskyKey(key) || isAliasKey(key)
}

// isAliasKey: een alias kan met "!" een shellcommando zijn, dus ook alle aliassen tellen als riskant.
func isAliasKey(key string) bool {
	return strings.HasPrefix(strings.ToLower(key), "alias.")
}

// ParseConfigList leest de uitvoer van `git config --list --show-origin --show-scope -z`. Elk record is
// "scope\0origin\0sleutel\nwaarde\0", of "scope\0origin\0sleutel\0" als de sleutel geen waarde heeft. Een record dat
// afgekapt is, valt weg.
func ParseConfigList(raw []byte) []ConfigSetting {
	entries := []ConfigSetting{}
	parts := bytes.Split(raw, []byte{0})

	for i := 0; i+2 < len(parts); i += 3 {
		key, value, hasValue := strings.Cut(string(parts[i+2]), "\n")
		if key == "" {
			continue
		}

		entries = append(entries, ConfigSetting{Scope: string(parts[i]), Origin: string(parts[i+1]), Key: key, Value: value, HasValue: hasValue})
	}

	return entries
}

// ConfigSettings geeft alle instellingen die voor deze repository gelden, in de volgorde van git (system, global, local,
// worktree, command): wat later komt, wint bij een sleutel die één waarde heeft.
func (r *Runner) ConfigSettings(ctx context.Context, root string) ([]ConfigSetting, error) {
	out, err := r.Read(ctx, root, "config", "--list", "--show-origin", "--show-scope", "-z")
	if err != nil {
		return nil, err
	}

	return ParseConfigList(out), nil
}
