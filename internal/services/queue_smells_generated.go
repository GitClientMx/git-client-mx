package services

import (
	"bytes"
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// Een generator zet zijn eigen onderdrukkingen in wat hij schrijft: wails3 begint elk bindingsbestand met eslint-disable en
// @ts-ignore. Die zeggen niets over de agent. Alleen de kop vertrouwen kan niet, want die schrijft een agent zo boven zijn eigen
// bestand. Daarom telt een onderdrukking pas niet mee als het bestand zich gegenereerd noemt én de basis dezelfde regel al in
// een gegenereerd bestand van dezelfde soort heeft.

const (
	// generatedHeaderLines is hoe ver naar beneden de kop van een gegenereerd bestand mag staan.
	generatedHeaderLines = 10
	// maxGeneratedWitnesses is hoeveel bestanden van de basis er hoogstens nagekeken worden voor één regel.
	maxGeneratedWitnesses = 5
)

// generatedMarker is de kop van een gegenereerd bestand: commentaar met "DO NOT EDIT" (Go, Wails, protobuf) of "@generated".
var generatedMarker = regexp.MustCompile(`^\s*(?://|#|/\*|\*|<!--).*?(DO NOT EDIT|@generated\b)`)

// generatedFilter haalt de onderdrukkingen weg die een generator zelf schreef. known onthoudt per regel wat de basis zei.
type generatedFilter struct {
	runner            *git.Runner
	root, base, merge string
	known             map[string]bool
}

// filter geeft smells, de tekens van diff, zonder de onderdrukkingen uit gegenereerde code. Een testbestand valt er nooit onder.
func (f *generatedFilter) filter(ctx context.Context, diff git.FileDiff, smells []QueueSmell) ([]QueueSmell, error) {
	suppressed := func(smell QueueSmell) bool { return smell.Kind == SmellSuppressed }
	file := diff.NewPath
	if !slices.ContainsFunc(smells, suppressed) || isTestFile(file) {
		return smells, nil
	}

	marker, err := f.marker(ctx, f.merge, file)
	if err != nil || marker == "" {
		return smells, err
	}

	lines := map[int]string{}
	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			if line.Kind == git.LineAdded {
				lines[line.NewNumber] = strings.TrimSpace(line.Content)
			}
		}
	}

	kept := make([]QueueSmell, 0, len(smells))
	for _, smell := range smells {
		if suppressed(smell) {
			written, err := f.inBase(ctx, marker, lines[smell.Line], path.Ext(file))
			if err != nil {
				return nil, err
			}
			if written {
				continue
			}
		}
		kept = append(kept, smell)
	}

	return kept, nil
}

// marker is de kop waaraan het bestand in commit rev zich gegenereerd noemt; leeg als het dat niet doet.
func (f *generatedFilter) marker(ctx context.Context, rev, file string) (string, error) {
	content, err := f.runner.Read(ctx, f.root, "cat-file", "blob", rev+":"+file)
	if err != nil {
		return "", err
	}

	for i, line := range bytes.SplitN(content, []byte("\n"), generatedHeaderLines+1) {
		if i == generatedHeaderLines {
			break
		}
		if match := generatedMarker.FindSubmatch(line); match != nil {
			return string(match[1]), nil
		}
	}

	return "", nil
}

// inBase zegt of de basis line al heeft in een gegenereerd bestand met extensie ext.
func (f *generatedFilter) inBase(ctx context.Context, marker, line, ext string) (bool, error) {
	if line == "" {
		return false, nil
	}
	key := ext + "\x00" + line
	if found, ok := f.known[key]; ok {
		return found, nil
	}

	// Zonder pathspec: de Runner neemt paden letterlijk, dus "*.ts" zou niets vinden. De extensie volgt hieronder.
	out, err := f.runner.Read(ctx, f.root, "grep", "-z", "-l", "-I", "-F", "--all-match", "-e", marker, "-e", line, f.base)
	var gitErr *git.Error
	if errors.As(err, &gitErr) && gitErr.ExitCode == 1 {
		// Geen treffer.
		out, err = nil, nil
	}
	if err != nil {
		return false, err
	}

	found := false
	witnesses := slices.DeleteFunc(strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), func(witness string) bool {
		return path.Ext(witness) != ext
	})
	for _, witness := range witnesses[:min(len(witnesses), maxGeneratedWitnesses)] {
		header, err := f.marker(ctx, f.base, strings.TrimPrefix(witness, f.base+":"))
		if err != nil {
			return false, err
		}
		if header != "" {
			found = true

			break
		}
	}
	f.known[key] = found

	return found, nil
}
