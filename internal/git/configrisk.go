package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// RiskyConfig is een instelling in de config van een repository waarmee git een programma start. Een repository die
// met zijn eigen .git binnenkomt (zip, gedeelde schijf), kan zo code laten draaien zodra de app git aanroept.
type RiskyConfig struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// riskyDirect zijn de sleutels zonder subsectie (kleine letters) waarvan de waarde een commando is of er een start.
var riskyDirect = []string{
	"core.sshcommand", "core.hookspath", "core.editor", "core.pager", "core.askpass", "core.gitproxy",
	"core.alternaterefscommand", "credential.helper", "gpg.program", "gpg.defaultkeycommand", "diff.external",
	"sequence.editor", "ssh.program",
	// lfs en subtree zijn geen ingebouwde commando's: een alias met die naam wint van git-lfs en git-subtree.
	"alias.lfs", "alias.subtree",
	// Met protocol.ext.allow=always kan een remote-URL een commando zijn.
	"protocol.ext.allow",
}

// riskySub zijn de variabelen onder een subsectie (credential.<url>.helper, diff.<driver>.textconv), per sectie.
var riskySub = map[string][]string{
	"credential": {"helper"},
	"gpg":        {"program"},
	"diff":       {"command", "textconv"},
	"difftool":   {"cmd", "path"},
	"merge":      {"driver"},
	"mergetool":  {"cmd", "path"},
	"filter":     {"clean", "smudge", "process"},
	"remote":     {"uploadpack", "receivepack", "uploadarchive"},
}

// isRiskyKey zegt of de configsleutel (zoals "core.sshCommand" of "credential.https://x.helper") een commando kan zijn.
func isRiskyKey(key string) bool {
	key = strings.ToLower(key)
	if slices.Contains(riskyDirect, key) {
		return true
	}

	// Het eerste punt scheidt de sectie, het laatste de variabele; wat ertussen staat is de subsectie.
	first, last := strings.Index(key, "."), strings.LastIndex(key, ".")
	if first < 0 || first == last {
		return false
	}

	return slices.Contains(riskySub[key[:first]], key[last+1:])
}

// riskyConfigLines haalt de risicovolle regels uit de uitvoer van `git config --list -z`: elke regel is "sleutel\nwaarde",
// gescheiden door een NUL; een sleutel zonder waarde staat zonder regeleinde.
func riskyConfigLines(out []byte) []RiskyConfig {
	var found []RiskyConfig

	for _, entry := range bytes.Split(out, []byte{0}) {
		if len(entry) == 0 {
			continue
		}

		key, value, _ := strings.Cut(string(entry), "\n")
		if !isRiskyKey(key) {
			continue
		}

		item := RiskyConfig{Key: key, Value: value}
		if !slices.Contains(found, item) {
			found = append(found, item)
		}
	}

	return found
}

// RiskyConfig geeft de instellingen in de config van de repository zelf (.git/config, de config van de worktree en
// wat daarin met include.path binnenkomt) waarmee git een programma start. De globale config van de gebruiker telt
// niet: die heeft de gebruiker zelf gezet.
func (r *Runner) RiskyConfig(ctx context.Context, root string) ([]RiskyConfig, error) {
	var found []RiskyConfig

	for _, scope := range []string{"--local", "--worktree"} {
		out, err := r.Read(ctx, root, "config", scope, "--includes", "--list", "-z")
		if err != nil {
			// --worktree kent een git zonder extensions.worktreeConfig soms niet; de --local-ronde dekt dan alles.
			if scope == "--worktree" {
				continue
			}

			return nil, err
		}

		for _, item := range riskyConfigLines(out) {
			if !slices.Contains(found, item) {
				found = append(found, item)
			}
		}
	}

	slices.SortFunc(found, func(a, b RiskyConfig) int {
		if c := strings.Compare(a.Key, b.Key); c != 0 {
			return c
		}

		return strings.Compare(a.Value, b.Value)
	})

	return found, nil
}

// RiskyConfigFingerprint is een korte vingerafdruk van de risicovolle instellingen. Wie een repository vertrouwt,
// vertrouwt precies deze set: komt er later een instelling bij of verandert er een, dan is de afdruk anders. Leeg
// zonder risicovolle instellingen.
func RiskyConfigFingerprint(items []RiskyConfig) string {
	if len(items) == 0 {
		return ""
	}

	sum := sha256.New()
	for _, item := range items {
		sum.Write([]byte(strings.ToLower(item.Key) + "\x00" + item.Value + "\x00"))
	}

	return hex.EncodeToString(sum.Sum(nil))
}

// safeDiffOptions zijn per subcommando de opties die voorkomen dat git een programma uit de config of .gitattributes van de
// repository start: diff.external (--no-ext-diff) en de textconv-filters (--no-textconv). Blame en grep kennen alleen
// --no-textconv. Een subcommando dat hier niet staat, toont geen diff of leest geen bestandsinhoud door een filter.
var safeDiffOptions = map[string][]string{
	"diff":        {"--no-ext-diff", "--no-textconv"},
	"show":        {"--no-ext-diff", "--no-textconv"},
	"log":         {"--no-ext-diff", "--no-textconv"},
	"whatchanged": {"--no-ext-diff", "--no-textconv"},
	"blame":       {"--no-textconv"},
	"grep":        {"--no-textconv"},
}

// withSafeDiff zet de opties van safeDiffOptions achter het subcommando (diff, show, log, blame, grep, …): zonder die
// opties start git het programma uit diff.external en de textconv-filters uit de config van de repository. Bij range-diff
// komen ze achteraan, na "--": range-diff kent --no-textconv zelf niet en geeft alleen wat na "--" staat door aan de git log
// die de patches maakt. Andere subcommando's blijven zoals ze zijn.
func withSafeDiff(args []string) []string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-c" || arg == "-C":
			// Twee argumenten: de optie en zijn waarde.
			i++
		case strings.HasPrefix(arg, "-"):
			// Een globale optie als --literal-pathspecs of --no-pager.
		case arg == "range-diff":
			// range-diff leest --no-textconv zelf niet; het geeft alleen de opties na "--" door aan de git log die de patches maakt.
			out := slices.Clone(args)
			if !slices.Contains(args[i+1:], "--") {
				out = append(out, "--")
			}

			return append(out, "--no-ext-diff", "--no-textconv")
		case safeDiffOptions[arg] != nil:
			return slices.Concat(args[:i+1], safeDiffOptions[arg], args[i+1:])
		default:
			return args
		}
	}

	return args
}
