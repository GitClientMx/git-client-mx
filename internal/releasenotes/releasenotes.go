// Package releasenotes maakt de release-notes van een tag: wat er veranderd is sinds de vorige.
//
// Het loopt langs de eerste-ouder-lijn van de vorige tag naar deze (`git log --first-parent`), want
// dat is wat er op de hoofdbranch kwam, in de volgorde waarin het kwam. Per item:
//
//   - een gewone commit geeft zijn onderwerp;
//   - een merge met een reden in het onderwerp (`Merge branch 'agent/x': <reden>`, zoals de app die
//     maakt) geeft die reden, met eventueel de eerste vrije alinea van het bericht;
//   - een merge zonder reden (`Merge branch 'claude/x-940b3e'`) zegt niets, dus geeft hij de commits die
//     hij binnenbracht (`M^1..M`, zonder merges).
//
// Ook een merge om een branch bij te werken met main (`Merge main in …`) is zo'n merge, en valt dus niet
// weg: heeft iemand intussen rechtstreeks op main gecommit, dan brengt die merge precies die commits mee,
// en na een fast-forward zijn ze alleen nog via die tweede ouder te bereiken. Wat al via de eerste ouder
// bereikbaar is, telt niet mee, dus niets staat er twee keer in.
//
// Bewust niet: de vragen en aanpak uit `refs/notes/agents`. Die worden standaard niet meegepusht (een
// vraag kan gevoelig zijn), dus een CI-run heeft ze niet.
package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"git-client-mx/internal/git"
)

// ErrInvalidRevision betekent dat de vorige tag of de tag zelf geen bruikbare naam is.
var ErrInvalidRevision = errors.New("invalid revision")

const (
	// maxDetail: een eerste alinea die langer is, hoort niet in een lijst met één regel per verandering.
	maxDetail = 300
)

var (
	// whyMerge: het bericht dat de app maakt: de branch, een dubbele punt en waarom.
	whyMerge = regexp.MustCompile(`^Merge branch '[^']+': (\S.*)$`)
	// structured: een alinea die het sjabloon van de app zelf is, geen verhaal.
	structured = regexp.MustCompile(`^(?:Why:|Agent reported|Commits \()`)
)

// Entry is één regel in de notes, met eventueel een toelichting eronder.
type Entry struct {
	Subject string
	Detail  string
}

// logEntry is een commit op de eerste-ouder-lijn.
type logEntry struct {
	hash    string
	parents int
	subject string
	body    string
}

// Build geeft de notes van ref sinds previous (leeg bij de eerste release). dir is de repository.
func Build(ctx context.Context, runner *git.Runner, dir, previous, ref string) (string, error) {
	if !git.ValidRevision(ref) || (previous != "" && !git.ValidRevision(previous)) {
		return "", ErrInvalidRevision
	}

	rng := ref
	if previous != "" {
		rng = previous + ".." + ref
	}

	out, err := runner.Read(ctx, dir, "log", "--first-parent", "--format=%H%x00%P%x00%s%x00%b%x1e", rng, "--")
	if err != nil {
		return "", err
	}

	var entries []Entry
	for _, item := range parseLog(string(out)) {
		switch {
		case item.parents < 2:
			entries = append(entries, Entry{Subject: item.subject})
		case whyMerge.MatchString(item.subject):
			entries = append(entries, whyEntry(item))
		default:
			brought, err := runner.Read(ctx, dir, "log", "--no-merges", "--format=%s", item.hash+"^1.."+item.hash, "--")
			if err != nil {
				return "", err
			}

			for line := range strings.SplitSeq(strings.TrimSpace(string(brought)), "\n") {
				if line = strings.TrimSpace(line); line != "" {
					entries = append(entries, Entry{Subject: line})
				}
			}
		}
	}

	return Render(previous, entries), nil
}

// Render maakt de tekst van de notes: een kopregel en een opsomming, de nieuwste bovenaan.
func Render(previous string, entries []Entry) string {
	var b strings.Builder

	switch {
	case len(entries) == 0 && previous != "":
		fmt.Fprintf(&b, "Geen wijzigingen sinds %s.\n", previous)

		return b.String()
	case len(entries) == 0:
		b.WriteString("Geen wijzigingen.\n")

		return b.String()
	case previous != "":
		fmt.Fprintf(&b, "Wat er veranderd is sinds %s:\n\n", previous)
	default:
		b.WriteString("Wat er veranderd is:\n\n")
	}

	for _, entry := range entries {
		b.WriteString("- " + entry.Subject + "\n")

		if entry.Detail != "" {
			b.WriteString("  " + entry.Detail + "\n")
		}
	}

	return b.String()
}

// whyEntry maakt van een merge met een reden een regel: de reden, en de eerste alinea van het bericht
// als dat een verhaal is en geen sjabloon, en niet langer dan een korte alinea.
func whyEntry(item logEntry) Entry {
	entry := Entry{Subject: whyMerge.FindStringSubmatch(item.subject)[1]}

	paragraph, _, _ := strings.Cut(strings.ReplaceAll(strings.TrimSpace(item.body), "\r\n", "\n"), "\n\n")
	paragraph = strings.Join(strings.Fields(paragraph), " ")

	if paragraph != "" && len(paragraph) <= maxDetail && !structured.MatchString(paragraph) {
		entry.Detail = paragraph
	}

	return entry
}

// parseLog leest de uitvoer van `git log --format=%H%x00%P%x00%s%x00%b%x1e`.
func parseLog(out string) []logEntry {
	var entries []logEntry

	for record := range strings.SplitSeq(out, "\x1e") {
		record = strings.TrimLeft(record, "\r\n")
		if record == "" {
			continue
		}

		fields := strings.SplitN(record, "\x00", 4)
		if len(fields) != 4 {
			continue
		}

		entries = append(entries, logEntry{hash: fields[0], parents: len(strings.Fields(fields[1])), subject: fields[2], body: fields[3]})
	}

	return entries
}
