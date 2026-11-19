package git

import (
	"context"
	"errors"
	"strings"
)

// Zoeken in de inhoud van wijzigingen, de "pickaxe" van git: -S telt hoe vaak een tekst voorkomt
// voor en na een commit, -G zoekt een reguliere expressie in de toegevoegde en verwijderde regels.
//
// Bewust niet gebruikt:
//   - --pickaxe-regex: dat maakt van -S een telling van een reguliere expressie. -G is voor een
//     reguliere expressie de duidelijkere vraag ("welke commits raakten regels die hierop passen").
//   - --text: dan zoekt -G ook in binaire bestanden. Dat is traag en geeft treffers in willekeurige
//     bytes; -S zoekt al wel in binaire bestanden.
//   - een maximum aantal commits: het zoeken is af te breken (ctx), en een pad maakt het veel
//     sneller, want git vergelijkt dan alleen dat deel van de boom.

// RegexError is een reguliere expressie die git niet kon lezen (bij -G). Reason is de uitleg van
// git, zoals "Unmatched ( or \(".
type RegexError struct {
	Reason string
}

func (e *RegexError) Error() string {
	return "git: invalid regex: " + e.Reason
}

// pickaxeArg is de optie voor een zoekopdracht in de wijzigingen: "-S<tekst>" of "-G<regex>".
// De waarde zit vast aan de optie, in één argument: zo kan hij nooit zelf een optie worden, ook
// niet als hij met een "-" begint.
func pickaxeArg(content string, regex bool) string {
	if regex {
		return "-G" + content
	}

	return "-S" + content
}

// asRegexError maakt een *RegexError van de fout als git over de reguliere expressie viel
// ("fatal: invalid regex: ..."); andere fouten blijven wat ze zijn. Git vertaalt die melding niet.
func asRegexError(err error) error {
	var gitErr *Error
	if !errors.As(err, &gitErr) {
		return err
	}

	_, reason, found := strings.Cut(gitErr.Stderr, "invalid regex: ")
	if !found {
		return err
	}
	reason, _, _ = strings.Cut(reason, "\n")

	return &RegexError{Reason: strings.TrimSpace(reason)}
}

// ContentFiles geeft de paden van de bestanden in commit hash (ten opzichte van zijn eerste ouder,
// zoals CommitFiles) waarvan de wijziging past bij content, zoals Log met Content en ContentRegex
// ze zoekt. Een hernoemd bestand staat er met zijn nieuwe pad in.
func (r *Runner) ContentFiles(ctx context.Context, root, hash string, parents []string, content string, regex bool) ([]string, error) {
	if content == "" {
		return nil, nil
	}

	options, revisions, err := commitRange(hash, parents)
	if err != nil {
		return nil, err
	}

	args := []string{"diff-tree", "-r", "-z", "--name-status", "--find-renames", "--no-commit-id", "--regexp-ignore-case", pickaxeArg(content, regex)}
	args = append(args, options...)
	args = append(args, "--end-of-options")
	args = append(args, revisions...)

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, asRegexError(err)
	}

	files, err := parseNameStatus(out)
	if err != nil {
		return nil, err
	}

	paths := make([]string, 0, len(files))
	for _, f := range files {
		paths = append(paths, f.Path)
	}

	return paths, nil
}
