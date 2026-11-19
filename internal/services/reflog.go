package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Lost & found: de reflog van HEAD en de lokale branches, met de commits die op geen branch of tag
// meer staan. Ongedaan maken dekt wat je in de app deed; de reflog ook wat je in de terminal deed.
// Terugzetten gaat met de bestaande acties: een branch maken (BranchService.Create) of een reset
// (BranchService.Reset, met Ongedaan maken).

// Hoe ver Lost & found terugkijkt: de laatste ReflogDays dagen, en daarvan de nieuwste
// MaxReflogEntries regels.
const (
	ReflogDays       = 30
	MaxReflogEntries = 500
)

// ReflogEntry is een regel in Lost & found: waar HEAD of een branch stond, wanneer en waarom.
type ReflogEntry struct {
	// Ref is "HEAD" of de naam van een lokale branch ("main").
	Ref  string `json:"ref"`
	Hash string `json:"hash"`
	// Time is wanneer de ref hierheen verschoof.
	Time time.Time `json:"time"`
	// Action is wat git deed ("commit", "commit (amend)", "reset", "checkout", "merge feature",
	// …), Message de rest van het reflog-bericht ("moving to HEAD~1"); beide kunnen leeg zijn.
	Action  string `json:"action"`
	Message string `json:"message"`
	// Subject is het onderwerp van de commit.
	Subject string `json:"subject"`
	// Lost betekent: de commit staat op geen enkele branch (lokaal of remote) of tag meer; alleen
	// de reflog weet nog waar hij is, tot git hem opruimt.
	Lost bool `json:"lost"`
}

// Reflog is wat Lost & found toont.
type Reflog struct {
	// Entries zijn de regels, de nieuwste eerst.
	Entries []ReflogEntry `json:"entries"`
	// Limited betekent dat er meer dan MaxReflogEntries regels waren; de oudste ontbreken.
	Limited bool `json:"limited"`
}

// Reflog geeft de regels uit de reflog van HEAD en van elke lokale branch van de laatste
// ReflogDays dagen, de nieuwste eerst en hoogstens MaxReflogEntries, met bij elke regel of de
// commit verloren is.
func (s *HistoryService) Reflog(ctx context.Context, root string) (Reflog, error) {
	if err := s.workspace.require(root); err != nil {
		return Reflog{}, err
	}

	runner := s.workspace.git
	since := time.Now().AddDate(0, 0, -ReflogDays)

	found, err := runner.Reflog(ctx, root, since)
	if err != nil {
		return Reflog{}, toError(err)
	}

	// git geeft per ref de nieuwste eerst, maar de refs door elkaar. Stabiel sorteren houdt de
	// volgorde binnen een ref als twee stappen in dezelfde seconde vielen.
	slices.SortStableFunc(found, func(a, b git.ReflogEntry) int { return b.Time.Compare(a.Time) })

	reflog := Reflog{Limited: len(found) > MaxReflogEntries}
	found = found[:min(len(found), MaxReflogEntries)]

	hashes := make([]string, 0, len(found))
	for _, entry := range found {
		hashes = append(hashes, entry.Hash)
	}
	slices.Sort(hashes)

	lost, err := runner.Unreachable(ctx, root, slices.Compact(hashes))
	if err != nil {
		return Reflog{}, toError(err)
	}

	reflog.Entries = make([]ReflogEntry, 0, len(found))
	for _, entry := range found {
		reflog.Entries = append(reflog.Entries, ReflogEntry{
			Ref:     strings.TrimPrefix(entry.Ref, "refs/heads/"),
			Hash:    entry.Hash,
			Time:    entry.Time,
			Action:  entry.Action,
			Message: entry.Message,
			Subject: entry.Subject,
			Lost:    lost[entry.Hash],
		})
	}

	return reflog, nil
}
