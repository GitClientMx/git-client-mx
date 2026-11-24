package git

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
)

// GrepMatch is een regel in een bestand die past bij wat er gezocht werd.
type GrepMatch struct {
	// Path is het pad vanaf de root van de repository, met "/".
	Path string
	Line int
	// Text is de regel zelf, zonder regeleinde.
	Text string
}

// GrepOptions zijn de keuzes van een zoekopdracht in de bestanden van een repository.
type GrepOptions struct {
	Pattern string
	// Regex leest Pattern als uitgebreide reguliere expressie (-E); anders is het gewone tekst (-F).
	Regex bool
	// CaseSensitive onderscheidt hoofd- en kleine letters; anders niet (-i).
	CaseSensitive bool
	// WholeWord laat alleen hele woorden passen (-w): "cockpit" en niet "cockpits".
	WholeWord bool
	// Paths beperkt de zoekopdracht tot deze pathspecs (na "--"), zoals "docs/", "*.ts" of
	// ":(exclude)*.spec.ts". Leeg is de hele werkmap. De aanroeper controleert ze.
	Paths []string
	// PerFile is het aantal treffers per bestand waarna git dat bestand laat rusten (--max-count).
	PerFile int
	// Limit is het aantal treffers in totaal; meer valt weg en Truncated is dan waar.
	Limit int
}

// Grep zoekt Pattern in de gevolgde bestanden van de werkmap in dir (git grep): geen binaire bestanden, geen
// bestanden buiten git. Het leest alleen. Is er geen treffer, dan is de lijst leeg en is er geen fout. Een reguliere
// expressie die git niet kan lezen, is een *RegexError.
func (r *Runner) Grep(ctx context.Context, dir string, opts GrepOptions) (matches []GrepMatch, truncated bool, err error) {
	args := []string{"grep", "--no-color", "--line-number", "--null", "-I"}
	if opts.PerFile > 0 {
		args = append(args, "--max-count="+strconv.Itoa(opts.PerFile))
	}

	out, err := r.grep(ctx, dir, args, opts)
	if err != nil || out == nil {
		return nil, false, err
	}

	for _, line := range bytes.Split(out, []byte("\n")) {
		match, ok := parseGrepLine(line)
		if !ok {
			continue
		}
		if opts.Limit > 0 && len(matches) >= opts.Limit {
			return matches, true, nil
		}
		matches = append(matches, match)
	}

	return matches, false, nil
}

// GrepCount is het aantal regels dat past in één bestand.
type GrepCount struct {
	Path  string
	Count int
}

// GrepCounts telt per bestand hoeveel regels passen (git grep -c), met dezelfde keuzes als Grep maar zonder
// PerFile en Limit: zo zegt de uitslag hoeveel er echt is, ook als Grep de lijst inkortte. In de volgorde van git.
func (r *Runner) GrepCounts(ctx context.Context, dir string, opts GrepOptions) ([]GrepCount, error) {
	out, err := r.grep(ctx, dir, []string{"grep", "--no-color", "--count", "--null", "-I"}, opts)
	if err != nil || out == nil {
		return nil, err
	}

	var counts []GrepCount
	for _, line := range bytes.Split(out, []byte("\n")) {
		path, number, found := bytes.Cut(line, []byte{0})
		if !found {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(number)))
		if err != nil {
			continue
		}
		counts = append(counts, GrepCount{Path: string(path), Count: n})
	}

	return counts, nil
}

// grep draait git grep met args en daarachter de keuzes van opts: het patroon en de paden. Geen treffer geeft
// nil zonder fout; een reguliere expressie die git niet kan lezen, is een *RegexError.
func (r *Runner) grep(ctx context.Context, dir string, args []string, opts GrepOptions) ([]byte, error) {
	if opts.Regex {
		args = append(args, "-E")
	} else {
		args = append(args, "-F")
	}
	if !opts.CaseSensitive {
		args = append(args, "-i")
	}
	if opts.WholeWord {
		args = append(args, "-w")
	}
	// -e: ook een patroon dat met "-" begint, is een patroon en nooit een optie.
	args = append(args, "-e", opts.Pattern, "--")
	args = append(args, opts.Paths...)

	// De Runner zet GIT_LITERAL_PATHSPECS=1 voor de paden van de app zelf; deze zijn patronen ("*.ts") met
	// eventueel ":(exclude)", dus hier gewoon als pathspec.
	var env []string
	if len(opts.Paths) > 0 {
		env = []string{"GIT_LITERAL_PATHSPECS=0"}
	}
	out, err := r.runEnv(ctx, dir, true, nil, args, env)
	switch {
	case isExit(err, 1):
		return nil, nil
	case isExit(err, 128) && opts.Regex:
		return nil, &RegexError{Reason: grepReason(err)}
	case err != nil:
		return nil, err
	}
	if out == nil {
		out = []byte{}
	}

	return out, nil
}

// parseGrepLine leest "<pad>\0<regel>\0<tekst>"; git zet bij --null en --line-number een NUL na het pad en na het
// regelnummer, zodat een ":" in het pad of de tekst niets verwart.
func parseGrepLine(line []byte) (GrepMatch, bool) {
	path, rest, found := bytes.Cut(line, []byte{0})
	if !found {
		return GrepMatch{}, false
	}
	number, text, found := bytes.Cut(rest, []byte{0})
	if !found {
		return GrepMatch{}, false
	}
	n, err := strconv.Atoi(string(number))
	if err != nil {
		return GrepMatch{}, false
	}

	return GrepMatch{Path: string(path), Line: n, Text: strings.ToValidUTF8(strings.TrimRight(string(text), "\r"), "�")}, true
}

// grepReason is de uitleg van git bij een reguliere expressie die niet klopt, zonder "fatal: ".
func grepReason(err error) string {
	var gitErr *Error
	if !errors.As(err, &gitErr) {
		return err.Error()
	}

	_, reason, _ := strings.Cut(gitErr.Stderr, "fatal: ")
	reason, _, _ = strings.Cut(reason, "\n")

	return strings.TrimSpace(reason)
}
