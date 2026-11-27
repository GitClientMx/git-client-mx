package services

import (
	"context"
	"slices"
	"strings"

	"git-client-mx/internal/forge"
)

// Wat de forge van één repository zegt voor de pagina Across repositories: de CI van de hoofdbranch, de pull requests waar om
// jouw review gevraagd wordt of die van jou zijn, en de issues die aan jou toegewezen zijn. "Jij" is de gebruiker van het token van
// de host van die repository: dat verschilt per host, en komt van de forge zelf (forge.UserLooker), niet van de zoek-API.

// De redenen waarom er geen forge-deel is (AcrossForge.Reason), naast ActivityNoAccess, ActivityRateLimited en ActivityUnreachable.
const (
	// AcrossNoToken: er is geen token voor de host, dus de app weet niet wie "jij" bent.
	AcrossNoToken = "no-token"
)

// AcrossForge is wat de forge van een repository laat zien voor de gebruiker van het token.
type AcrossForge struct {
	// Reason is leeg als alles gelukt is, anders "no-forge", "no-token", "no-access", "rate-limited" of "unreachable". Bij
	// "rate-limited" en "unreachable" kunnen de lijsten uit een eerder antwoord komen.
	Reason string `json:"reason"`
	// Host is de naam van de forge; leeg zonder forge.
	Host string `json:"host"`
	// Name is "pull request" of "merge request".
	Name string `json:"name"`
	// User is de gebruikersnaam van het token op deze host; leeg als die niet bekend is.
	User string `json:"user"`
	// Base is de hoofdbranch waarvan de CI getoond wordt; leeg als de repository er geen heeft.
	Base string `json:"base"`
	// CI is de nieuwste run op de hoofdbranch, of null als er geen is.
	CI *RunInfo `json:"ci"`
	// Review zijn de open requests waar om jouw review gevraagd wordt; Mine de open requests die van jou zijn; Issues de open
	// issues die aan jou toegewezen zijn.
	Review []RequestItem `json:"review"`
	Mine   []RequestItem `json:"mine"`
	Issues []IssueItem   `json:"issues"`
}

// acrossForge vraagt de forge achter root, uit de cache tenzij fresh. De fouten komen als Reason terug, niet als fout.
func (s *ForgeService) acrossForge(ctx context.Context, root, base string, fresh bool) AcrossForge {
	result := AcrossForge{Base: base, Review: []RequestItem{}, Mine: []RequestItem{}, Issues: []IssueItem{}}

	target := s.target(ctx, root)
	if target == nil {
		result.Reason = ActivityNoForge

		return result
	}

	if remote, ok := forge.ParseRemote(target.url); ok {
		result.Host = remote.WebHost()
	}
	result.Name = forge.RequestName(target.kind)

	if !target.hasToken {
		result.Reason = AcrossNoToken

		return result
	}

	user, reason := s.userOf(ctx, target)
	if reason != "" {
		result.Reason = reason

		return result
	}
	result.User = user

	empty := RepositoryActivity{Runs: []RunInfo{}, Issues: []IssueItem{}, Requests: []RequestItem{}}
	activity := s.activityOf(ctx, target, empty, fresh)
	result.Reason = activity.Reason

	for _, run := range activity.Runs {
		if base != "" && run.Branch == base {
			// De runs staan met de nieuwste eerst.
			result.CI = &run

			break
		}
	}
	for _, request := range activity.Requests {
		switch {
		case sameUser(request.Author, user):
			result.Mine = append(result.Mine, request)
		case slices.ContainsFunc(request.Reviewers, func(reviewer string) bool { return sameUser(reviewer, user) }):
			result.Review = append(result.Review, request)
		}
	}
	for _, issue := range activity.Issues {
		if slices.ContainsFunc(issue.Assignees, func(assignee string) bool { return sameUser(assignee, user) }) {
			result.Issues = append(result.Issues, issue)
		}
	}

	return result
}

// sameUser: gebruikersnamen zijn op GitHub, GitLab en Forgejo niet hoofdlettergevoelig.
func sameUser(a, b string) bool {
	return a != "" && strings.EqualFold(a, b)
}

// userOf geeft de gebruiker van het token van target, en onthoudt hem bij de target (die verloopt met het token). Is er geen
// naam, dan zegt reason waarom.
func (s *ForgeService) userOf(ctx context.Context, target *ciTarget) (user, reason string) {
	s.mu.Lock()
	known, blocked := target.user, s.now().Before(target.blocked)
	s.mu.Unlock()

	switch {
	case known != "":
		return known, ""
	case blocked:
		return "", ActivityRateLimited
	}

	looker, ok := target.adapter.(forge.UserLooker)
	if !ok {
		return "", ActivityNoForge
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	name, err := looker.CurrentUser(ctx)
	if err != nil {
		return "", s.activityReason(target, []error{err})
	}

	s.mu.Lock()
	target.user = name
	s.mu.Unlock()

	return name, ""
}
