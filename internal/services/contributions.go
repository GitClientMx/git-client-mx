package services

import (
	"context"
	"time"
)

// ContributionWeeks is hoeveel weken de grafiek op Dossiers terugkijkt: een jaar, en de week waarin het begint.
const ContributionWeeks = 53

// Contributions zijn de commits van de gebruiker per dag in het laatste jaar, voor de grafiek op Dossiers.
type Contributions struct {
	// Days telt per dag ("2026-11-30") de commits zonder merges, op alle branches, remote branches en tags.
	Days  map[string]int `json:"days"`
	Total int            `json:"total"`
	// Email is van wie ze zijn (user.email); leeg als die niet is ingesteld, en dan telt iedereen.
	Email string `json:"email"`
}

// Contributions telt de commits van de gebruiker per dag over het laatste jaar. Het is lokaal en vraagt de forge niets: wat op
// geen branch, remote branch of tag van deze repository staat, telt niet.
func (s *HistoryService) Contributions(ctx context.Context, root string) (Contributions, error) {
	if err := s.workspace.require(root); err != nil {
		return Contributions{}, err
	}

	identity, _ := s.workspace.git.IdentityKey(ctx, root, "user.email")
	since := time.Now().AddDate(0, 0, -7*ContributionWeeks)

	days, err := s.workspace.git.CommitDays(ctx, root, identity.Value, since)
	if err != nil {
		return Contributions{}, toError(err)
	}

	total := 0
	for _, n := range days {
		total += n
	}

	return Contributions{Days: days, Total: total, Email: identity.Value}, nil
}
