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
// Een item dat alleen documentatie of gegenereerde bindings raakt (zie quietDirs), valt weg: voor wie de
// app gebruikt verandert er niets. Dat geldt voor een merge en voor een losse commit.
//
// De vragen uit `refs/notes/agents` komen er alleen in met Options.AgentNotes, en dan alleen de vraag,
// niet de aanpak: onder het item staat "Why: <vraag>". Dat staat standaard uit, want een vraag kan
// gevoelig zijn en de notes worden standaard niet meegepusht (een CI-run heeft ze dan ook niet).
package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// ErrInvalidRevision betekent dat de vorige tag of de tag zelf geen bruikbare naam is.
var ErrInvalidRevision = errors.New("invalid revision")

const (
	// maxDetail: een eerste alinea die langer is, hoort niet in een lijst met één regel per verandering.
	maxDetail = 300
)

// quietDirs zijn de mappen waarvan een wijziging op zichzelf geen regel in de notes waard is.
var quietDirs = []string{"docs/", "frontend/bindings/"}

var (
	// whyMerge: het bericht dat de app maakt: de branch, een dubbele punt en waarom.
	whyMerge = regexp.MustCompile(`^Merge branch '[^']+': (\S.*)$`)
	// structured: een alinea die het sjabloon van de app zelf is, geen verhaal.
	structured = regexp.MustCompile(`^(?:Why:|Agent reported|Commits \()`)
)

// Options zijn de keuzes bij het maken van de notes.
type Options struct {
	// AgentNotes zet bij elk item de vragen uit de notes van agents (git.IntentNotes) van de commits
	// erin. Alleen de vraag, niet de aanpak. Zonder de ref, of zonder notes bij die commits, verandert er niets.
	AgentNotes bool
}

const (
	// maxWhyPerEntry is hoeveel vragen een item krijgt; maxWhy hoe lang er één mag zijn.
	maxWhyPerEntry = 3
	maxWhy         = 200
)

// Entry is één regel in de notes, met eventueel een toelichting eronder.
type Entry struct {
	Subject string
	Detail  string
	// Why zijn de vragen van agents bij de commits van dit item (zie Options.AgentNotes).
	Why []string
	// commits zijn de commits die dit item uitmaakt, om hun notes te zoeken.
	commits []string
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
	return BuildWith(ctx, runner, dir, previous, ref, Options{})
}

// BuildWith is Build met keuzes.
func BuildWith(ctx context.Context, runner *git.Runner, dir, previous, ref string, options Options) (string, error) {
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
		quiet, err := onlyQuiet(ctx, runner, dir, item)
		if err != nil {
			return "", err
		}
		if quiet {
			continue
		}

		switch {
		case item.parents < 2:
			entries = append(entries, Entry{Subject: item.subject, commits: []string{item.hash}})
		default:
			brought, err := runner.Read(ctx, dir, "log", "--no-merges", "--format=%H%x00%s", item.hash+"^1.."+item.hash, "--")
			if err != nil {
				return "", err
			}

			if whyMerge.MatchString(item.subject) {
				entry := whyEntry(item)
				for line := range strings.SplitSeq(strings.TrimSpace(string(brought)), "\n") {
					if hash, _, ok := strings.Cut(line, "\x00"); ok {
						entry.commits = append(entry.commits, hash)
					}
				}
				entries = append(entries, entry)

				continue
			}

			for line := range strings.SplitSeq(strings.TrimSpace(string(brought)), "\n") {
				if hash, subject, ok := strings.Cut(line, "\x00"); ok && strings.TrimSpace(subject) != "" {
					entries = append(entries, Entry{Subject: strings.TrimSpace(subject), commits: []string{hash}})
				}
			}
		}
	}

	if options.AgentNotes {
		if err := addWhy(ctx, runner, dir, entries); err != nil {
			return "", err
		}
	}

	return Render(previous, entries), nil
}

// onlyQuiet zegt of alles wat item op de eerste-ouder-lijn veranderde in quietDirs staat. De eerste commit
// van een repository en een item zonder gewijzigde bestanden blijven staan.
func onlyQuiet(ctx context.Context, runner *git.Runner, dir string, item logEntry) (bool, error) {
	if item.parents == 0 {
		return false, nil
	}

	// Zonder rename-detectie telt ook de oude plek van een bestand dat naar zo'n map verhuisde.
	out, err := runner.Read(ctx, dir, "diff", "--name-only", "--no-renames", "-z", item.hash+"^1", item.hash, "--")
	if err != nil {
		return false, err
	}

	paths := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	loud := slices.ContainsFunc(paths, func(path string) bool {
		return !slices.ContainsFunc(quietDirs, func(quiet string) bool { return strings.HasPrefix(path, quiet) })
	})

	return len(paths) > 0 && !loud, nil
}

// addWhy zet bij elk item de vragen uit de notes van zijn commits. Een repository zonder notes-ref,
// of commits zonder note, laten de items zoals ze zijn.
func addWhy(ctx context.Context, runner *git.Runner, dir string, entries []Entry) error {
	if !runner.NotesRefExists(ctx, dir, git.IntentNotes) {
		return nil
	}

	var hashes []string
	for _, entry := range entries {
		hashes = append(hashes, entry.commits...)
	}
	notes, err := runner.Notes(ctx, dir, git.IntentNotes, hashes)
	if err != nil {
		return err
	}

	for i := range entries {
		for _, hash := range entries[i].commits {
			for _, request := range git.IntentRequests(notes[hash]) {
				request = cut(request, maxWhy)
				if len(entries[i].Why) < maxWhyPerEntry && !slices.Contains(entries[i].Why, request) {
					entries[i].Why = append(entries[i].Why, request)
				}
			}
		}
	}

	return nil
}

// cut kort text in tot hoogstens n tekens, op een woordgrens, met een beletselteken.
func cut(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}

	short := string(runes[:n])
	if space := strings.LastIndex(short, " "); space > n/2 {
		short = short[:space]
	}

	return strings.TrimRight(short, " ,;:.") + "…"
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

		for _, why := range entry.Why {
			b.WriteString("  Why: " + why + "\n")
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

	if paragraph != "" && !structured.MatchString(paragraph) {
		entry.Detail = leadingSentences(paragraph, maxDetail)
	}

	return entry
}

// leadingSentences geeft de eerste hele zinnen van text die samen niet langer zijn dan limit. Past al de eerste
// zin niet, dan is er geen korte uitleg en blijft het leeg.
func leadingSentences(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	end := 0

	for index := 0; index+1 < len(text) && index < limit; index++ {
		if text[index] == '.' && text[index+1] == ' ' {
			end = index + 1
		}
	}

	return text[:end]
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
