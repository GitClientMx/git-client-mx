package services

import (
	"context"
	"fmt"

	"git-client-mx/internal/forge"
)

// Open issues en open pull of merge requests als lijst met een eigen aantal, voor wie meer wil dan de tab Repository toont (die
// toont er activityLimit van elk, samen met de runs). Het gaat langs dezelfde forge, dezelfde bescherming tegen een rate limit of een
// weigering (target.blocked, activityReason) en dezelfde tijdgrens als RepositoryActivity, zodat een agent die een lijst in een lus
// vraagt, de forge niet kan overspoelen: na een weigering of rate limit wacht ook deze lijst. Alleen lezen.

const (
	// DefaultOpenList is het aantal items van een lijst als de aanroeper niets kiest.
	DefaultOpenList = 30
	// MaxOpenList is het grootste aantal items van een lijst: één pagina. Verder kijken is bladeren, met een offset.
	MaxOpenList = 50
	// MaxOpenOffset is hoe ver een offset mag wijzen: zo diep reikt de forge-laag (forge.MaxListDepth). Dieper bladeren kost meer verzoeken aan de forge,
	// en een agent die de hele lijst wil lezen, kan beter de forge zelf vragen.
	MaxOpenOffset = forge.MaxListDepth
)

// OpenIssues zijn de open issues van de forge achter de remote.
type OpenIssues struct {
	// Supported: er is een forge die de app kent en die een lijst met issues kan geven. Onwaar is geen fout.
	Supported bool `json:"supported"`
	// Reason is leeg, "no-forge", "no-access", "rate-limited" of "unreachable", zoals bij RepositoryActivity: een lege lijst kan
	// betekenen dat er niets is, of dat de app er niet bij kon.
	Reason string `json:"reason"`
	// Issues zijn de laatst bijgewerkte eerst, hoogstens het gevraagde aantal, na de eerste offset. Pull requests horen er niet bij.
	Issues []IssueItem `json:"issues"`
	// More zegt dat de forge nog meer issues heeft na deze.
	More bool `json:"more"`
}

// OpenRequests zijn de open pull of merge requests van de forge achter de remote.
type OpenRequests struct {
	Supported bool `json:"supported"`
	// Name is "pull request" of "merge request".
	Name     string        `json:"name"`
	Reason   string        `json:"reason"`
	Requests []RequestItem `json:"requests"`
	// More zegt dat de forge nog meer requests heeft na deze.
	More bool `json:"more"`
}

// openListLimit maakt van limit een bruikbaar aantal: 0 of lager is DefaultOpenList, en meer dan MaxOpenList wordt MaxOpenList.
func openListLimit(limit int) int {
	switch {
	case limit <= 0:
		return DefaultOpenList
	default:
		return min(limit, MaxOpenList)
	}
}

// checkOpenOffset weigert een offset die niet kan.
func checkOpenOffset(offset int) error {
	if offset < 0 || offset > MaxOpenOffset {
		return invalidArgument(fmt.Sprintf("offset must be between 0 and %d", MaxOpenOffset))
	}

	return nil
}

// OpenIssues geeft de laatst bijgewerkte open issues van de forge achter de remote van root, hoogstens limit (zie openListLimit), na de eerste
// offset. Fouten van de forge geven geen fout maar een Reason, zoals bij RepositoryActivity.
func (s *ForgeService) OpenIssues(ctx context.Context, root string, offset, limit int) (OpenIssues, error) {
	if err := checkOpenOffset(offset); err != nil {
		return OpenIssues{}, err
	}

	result := OpenIssues{Issues: []IssueItem{}}

	err := s.listOpen(ctx, root, &result.Supported, &result.Reason, func(ctx context.Context, adapter forge.Adapter, _ string) (bool, error) {
		pager, ok := adapter.(forge.IssuePager)
		if !ok {
			return false, nil
		}

		issues, more, err := pager.ListIssuesAt(ctx, offset, openListLimit(limit))
		for _, issue := range issues {
			result.Issues = append(result.Issues, issueItem(issue))
		}
		result.More = more

		return true, err
	})

	return result, err
}

// OpenRequests geeft de laatst bijgewerkte open pull of merge requests van de forge achter de remote van root, hoogstens limit, na de eerste offset.
func (s *ForgeService) OpenRequests(ctx context.Context, root string, offset, limit int) (OpenRequests, error) {
	if err := checkOpenOffset(offset); err != nil {
		return OpenRequests{}, err
	}

	result := OpenRequests{Requests: []RequestItem{}}

	err := s.listOpen(ctx, root, &result.Supported, &result.Reason, func(ctx context.Context, adapter forge.Adapter, name string) (bool, error) {
		pager, ok := adapter.(forge.RequestPager)
		if !ok {
			return false, nil
		}
		result.Name = name

		requests, more, err := pager.ListPullRequestsAt(ctx, offset, openListLimit(limit))
		for _, request := range requests {
			result.Requests = append(result.Requests, requestItem(request))
		}
		result.More = more

		return true, err
	})

	return result, err
}

// listOpen is wat beide lijsten delen: de forge van de remote zoeken, wachten als hij ons afremde, de lijst vragen binnen de tijdgrens, en
// een fout van de forge omzetten in een reden. fetch geeft terug of de forge de lijst kent (supported) en wat hij vond.
func (s *ForgeService) listOpen(
	ctx context.Context, root string, supported *bool, reason *string,
	fetch func(ctx context.Context, adapter forge.Adapter, name string) (bool, error),
) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	target := s.target(ctx, root)
	if target == nil {
		*reason = ActivityNoForge

		return nil
	}

	s.mu.Lock()
	blocked := s.now().Before(target.blocked)
	s.mu.Unlock()

	// De forge wil even niets horen (een rate limit, of een weigering): we vragen hem niet opnieuw.
	if blocked {
		*supported, *reason = true, ActivityRateLimited

		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	known, err := fetch(ctx, target.adapter, forge.RequestName(target.kind))
	*supported = known
	if err != nil {
		*reason = s.activityReason(target, []error{err})
	}

	return nil
}
