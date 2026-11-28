package forge

import (
	"context"
	"fmt"
	"net/url"
)

// Bladeren door de lijsten van open issues en pull of merge requests: ListIssuesAt en ListPullRequestsAt beginnen na de eerste offset items. De oude
// ListIssues en ListPullRequests (voor de tab Repository) zijn de eerste pagina daarvan.

const (
	// listPageSize is hoeveel items één verzoek vraagt: de grens die Gitea standaard stelt (MAX_RESPONSE_ITEMS is 50; meer wordt stilzwijgend afgekapt), en
	// ruim binnen die van GitHub en GitLab (100).
	listPageSize = 50
	// MaxListPages is hoeveel verzoeken één lijstvraag hoogstens doet. Met listPageSize bepaalt dat hoe diep een lijst te bereiken is, en hoeveel een
	// vraag de forge kost: wie diep bladert, doet meer verzoeken.
	MaxListPages = 5
	// MaxListDepth is hoeveel items vanaf het begin van een lijst bereikbaar zijn: het aantal pagina's maal hun grootte, min het ene item dat nodig is
	// om te zien of er meer volgt.
	MaxListDepth = MaxListPages*listPageSize - 1
)

// pagedList vraagt pagina's van de forge tot er offset+limit+1 bruikbare items zijn, de forge geen volle pagina meer geeft, of MaxListPages verzoeken
// gedaan zijn. Het geeft de items vanaf offset (hoogstens limit) en of er meer volgen. Dat ene extra item is hoe "meer" bekend wordt, zonder een
// Link-header die elke forge anders geeft. convert zegt ook of een item meetelt: de issuelijst van GitHub bevat pull requests, die er niet bij horen,
// en een offset telt dus bruikbare items, niet wat de forge gaf.
//
// Een forge die zo is ingesteld dat hij minder dan listPageSize items per pagina geeft, ziet eruit als een lijst die ophoudt: het is dan de laatste
// pagina, en er komt geen "meer". Een fout van de forge bij een van de pagina's is een fout voor de hele vraag.
func pagedList[Raw, Item any](
	ctx context.Context, offset, limit int, fetch func(ctx context.Context, page int) ([]Raw, error), convert func(Raw) (Item, bool),
) ([]Item, bool, error) {
	limit = listLimit(limit)
	offset = max(offset, 0)
	want := offset + limit + 1

	var all []Item
	capped := false
	for page := 1; ; page++ {
		raw, err := fetch(ctx, page)
		if err != nil {
			return nil, false, err
		}

		for _, entry := range raw {
			if item, usable := convert(entry); usable {
				all = append(all, item)
			}
		}

		if len(all) >= want || len(raw) < listPageSize {
			break
		}
		if page == MaxListPages {
			// De forge gaf nog volle pagina's: hij heeft waarschijnlijk meer, ook al zijn er niet genoeg bruikbare items gezien.
			capped = true

			break
		}
	}

	if offset >= len(all) {
		return []Item{}, false, nil
	}

	end := min(offset+limit, len(all))

	return all[offset:end], len(all) > end || capped, nil
}

// ListIssues geeft hoogstens limit open issues van GitHub, de laatst bijgewerkte eerst. De lijst van GitHub bevat ook pull requests; die blijven eruit.
func (g *GitHubAdapter) ListIssues(ctx context.Context, limit int) ([]IssueSummary, error) {
	issues, _, err := g.ListIssuesAt(ctx, 0, limit)

	return issues, err
}

// ListIssuesAt geeft hoogstens limit open issues na de eerste offset, en of er meer volgen.
func (g *GitHubAdapter) ListIssuesAt(ctx context.Context, offset, limit int) ([]IssueSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]githubStyleListed, error) {
		target := fmt.Sprintf("%s/repos/%s/%s/issues?state=open&sort=updated&direction=desc&per_page=%d&page=%d",
			g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), listPageSize, page)

		return fetchList[githubStyleListed](ctx, g.Client, target, githubHeader)
	}, func(item githubStyleListed) (IssueSummary, bool) {
		return item.issue(), item.PullRequest == nil
	})
}

// ListPullRequests geeft hoogstens limit open pull requests van GitHub.
func (g *GitHubAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	requests, _, err := g.ListPullRequestsAt(ctx, 0, limit)

	return requests, err
}

// ListPullRequestsAt geeft hoogstens limit open pull requests na de eerste offset, en of er meer volgen.
func (g *GitHubAdapter) ListPullRequestsAt(ctx context.Context, offset, limit int) ([]RequestSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]githubStyleListed, error) {
		target := fmt.Sprintf("%s/repos/%s/%s/pulls?state=open&sort=updated&direction=desc&per_page=%d&page=%d",
			g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), listPageSize, page)

		return fetchList[githubStyleListed](ctx, g.Client, target, githubHeader)
	}, func(item githubStyleListed) (RequestSummary, bool) {
		return item.request(), true
	})
}

// ListIssues geeft hoogstens limit open issues van Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) ListIssues(ctx context.Context, limit int) ([]IssueSummary, error) {
	issues, _, err := f.ListIssuesAt(ctx, 0, limit)

	return issues, err
}

// ListIssuesAt geeft hoogstens limit open issues na de eerste offset, en of er meer volgen.
func (f *ForgejoAdapter) ListIssuesAt(ctx context.Context, offset, limit int) ([]IssueSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]githubStyleListed, error) {
		target := fmt.Sprintf("%s/repos/%s/%s/issues?type=issues&state=open&limit=%d&page=%d",
			f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), listPageSize, page)

		return fetchList[githubStyleListed](ctx, f.Client, target, nil)
	}, func(item githubStyleListed) (IssueSummary, bool) {
		return item.issue(), item.PullRequest == nil
	})
}

// ListPullRequests geeft hoogstens limit open pull requests van Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	requests, _, err := f.ListPullRequestsAt(ctx, 0, limit)

	return requests, err
}

// ListPullRequestsAt geeft hoogstens limit open pull requests na de eerste offset, en of er meer volgen.
func (f *ForgejoAdapter) ListPullRequestsAt(ctx context.Context, offset, limit int) ([]RequestSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]githubStyleListed, error) {
		target := fmt.Sprintf("%s/repos/%s/%s/pulls?state=open&sort=recentupdate&limit=%d&page=%d",
			f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), listPageSize, page)

		return fetchList[githubStyleListed](ctx, f.Client, target, nil)
	}, func(item githubStyleListed) (RequestSummary, bool) {
		return item.request(), true
	})
}

// issue en request maken van een item uit een lijst van GitLab wat de tab en de tools tonen.
func (item gitlabListed) issue() IssueSummary {
	summary := IssueSummary{Number: item.IID, URL: item.URL, Title: item.Title, Author: item.Author.Username, Comments: item.Notes, Updated: item.UpdatedAt}
	for _, user := range item.Assignees {
		summary.Assignees = append(summary.Assignees, user.Username)
	}

	return summary
}

func (item gitlabListed) request() RequestSummary {
	summary := RequestSummary{
		Number: item.IID, URL: item.URL, Title: item.Title, Author: item.Author.Username, Draft: item.Draft, Head: item.Source, Base: item.Target, Updated: item.UpdatedAt,
	}
	for _, user := range item.Reviewers {
		summary.Reviewers = append(summary.Reviewers, user.Username)
	}

	return summary
}

// ListIssues geeft hoogstens limit open issues van GitLab.
func (g *GitLabAdapter) ListIssues(ctx context.Context, limit int) ([]IssueSummary, error) {
	issues, _, err := g.ListIssuesAt(ctx, 0, limit)

	return issues, err
}

// ListIssuesAt geeft hoogstens limit open issues na de eerste offset, en of er meer volgen.
func (g *GitLabAdapter) ListIssuesAt(ctx context.Context, offset, limit int) ([]IssueSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]gitlabListed, error) {
		target := fmt.Sprintf("%s/projects/%s/issues?state=opened&order_by=updated_at&sort=desc&per_page=%d&page=%d",
			g.API, url.PathEscape(g.Project), listPageSize, page)

		return fetchList[gitlabListed](ctx, g.Client, target, nil)
	}, func(item gitlabListed) (IssueSummary, bool) {
		return item.issue(), true
	})
}

// ListPullRequests geeft hoogstens limit open merge requests van GitLab.
func (g *GitLabAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	requests, _, err := g.ListPullRequestsAt(ctx, 0, limit)

	return requests, err
}

// ListPullRequestsAt geeft hoogstens limit open merge requests na de eerste offset, en of er meer volgen.
func (g *GitLabAdapter) ListPullRequestsAt(ctx context.Context, offset, limit int) ([]RequestSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]gitlabListed, error) {
		target := fmt.Sprintf("%s/projects/%s/merge_requests?state=opened&order_by=updated_at&sort=desc&per_page=%d&page=%d",
			g.API, url.PathEscape(g.Project), listPageSize, page)

		return fetchList[gitlabListed](ctx, g.Client, target, nil)
	}, func(item gitlabListed) (RequestSummary, bool) {
		return item.request(), true
	})
}
