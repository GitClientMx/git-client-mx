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
	if opts.Regex {
		args = append(args, "-E")
	} else {
		args = append(args, "-F")
	}
	if !opts.CaseSensitive {
		args = append(args, "-i")
	}
	if opts.PerFile > 0 {
		args = append(args, "--max-count="+strconv.Itoa(opts.PerFile))
	}
	// -e: ook een patroon dat met "-" begint, is een patroon en nooit een optie.
	args = append(args, "-e", opts.Pattern, "--")

	out, err := r.Read(ctx, dir, args...)
	if isExit(err, 1) {
		return nil, false, nil
	}
	if isExit(err, 128) && opts.Regex {
		return nil, false, &RegexError{Reason: grepReason(err)}
	}
	if err != nil {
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
