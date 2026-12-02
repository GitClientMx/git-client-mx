package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Pull requests op Bitbucket Cloud: maken, de request bij een branch lezen en de lijst van open requests.

// bitbucketUser is een gebruiker zoals Bitbucket hem geeft. Gebruikersnamen heeft Bitbucket niet meer: een persoon heet
// naar zijn nickname, en de API wil zijn UUID.
type bitbucketUser struct {
	UUID     string `json:"uuid"`
	Nickname string `json:"nickname"`
	Display  string `json:"display_name"`
}

func (u bitbucketUser) name() string {
	if u.Nickname != "" {
		return u.Nickname
	}

	return u.Display
}

// bitbucketBranch is de bron of het doel van een pull request.
type bitbucketBranch struct {
	Branch struct {
		Name string `json:"name"`
		// Strategies staat bij de doelbranch: hoe daarin gemerged mag worden.
		Strategies []string `json:"merge_strategies"`
	} `json:"branch"`
	Commit struct {
		Hash string `json:"hash"`
	} `json:"commit"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

// bitbucketPull is een pull request zoals Bitbucket hem geeft; participants staan alleen bij de enkele request.
type bitbucketPull struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	State    string    `json:"state"`
	Draft    bool      `json:"draft"`
	Comments int       `json:"comment_count"`
	Updated  time.Time `json:"updated_on"`
	Links    struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
	} `json:"links"`
	Author       bitbucketUser   `json:"author"`
	Source       bitbucketBranch `json:"source"`
	Destination  bitbucketBranch `json:"destination"`
	Reviewers    []bitbucketUser `json:"reviewers"`
	Participants []struct {
		User     bitbucketUser `json:"user"`
		Approved bool          `json:"approved"`
		State    string        `json:"state"`
		// Participated is leeg voor wie alleen om een review gevraagd is.
		Participated string `json:"participated_on"`
	} `json:"participants"`
}

// bitbucketPage is de envelop om elke lijst van Bitbucket. De link naar de volgende pagina volgt de app niet: hij
// vraagt zelf om een paginanummer, aan dezelfde host.
type bitbucketPage[T any] struct {
	Values []T `json:"values"`
	// Next is het adres van de volgende pagina; leeg op de laatste.
	Next string `json:"next"`
}

func (b *BitbucketAdapter) repository() string {
	return fmt.Sprintf("%s/repositories/%s/%s", b.API, url.PathEscape(b.Owner), url.PathEscape(b.Repo))
}

// own zegt of branch in deze repository staat: een request uit een fork kan een branch met dezelfde naam hebben.
func (b *BitbucketAdapter) own(branch bitbucketBranch) bool {
	full := branch.Repository.FullName

	return full == "" || strings.EqualFold(full, b.Owner+"/"+b.Repo)
}

// bitbucketQuote zet value tussen aanhalingstekens voor de zoektaal van Bitbucket.
func bitbucketQuote(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

// CreatePullRequest maakt een pull request. Eerst zoekt hij of er al een open request voor deze branches is: zo
// verandert een tweede keer nooit ongemerkt de titel of beschrijving van de bestaande. Labels kent Bitbucket niet.
func (b *BitbucketAdapter) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	if _, found, err := b.FindPullRequest(ctx, req); err != nil {
		return PullRequest{}, err
	} else if found {
		return PullRequest{}, ErrRequestExists
	}

	body := map[string]any{
		"title":       req.Title,
		"description": req.Body,
		"source":      map[string]any{"branch": map[string]string{"name": req.Head}},
		"destination": map[string]any{"branch": map[string]string{"name": req.Base}},
	}
	if req.Draft {
		body["draft"] = true
	}

	var warnings []string
	if len(req.Labels) > 0 {
		warnings = append(warnings, "Could not add the labels: Bitbucket has no labels on pull requests.")
	}
	reviewers, missing := b.reviewers(ctx, req.Reviewers)
	warnings = append(warnings, missing...)
	if len(reviewers) > 0 {
		body["reviewers"] = reviewers
	}

	var reply bitbucketPull
	err := b.Client.postJSON(ctx, b.repository()+"/pullrequests", nil, body, &reply)

	// Een reviewer die Bitbucket niet aanneemt (zoals de auteur zelf), weigert de hele request. Dan zonder.
	var rejected *RejectedError
	if len(reviewers) > 0 && errors.As(err, &rejected) && rejected.Status == http.StatusBadRequest {
		delete(body, "reviewers")
		warnings = append(warnings, extraWarning("ask the reviewers", err))
		err = b.Client.postJSON(ctx, b.repository()+"/pullrequests", nil, body, &reply)
	}
	if err != nil {
		return PullRequest{}, err
	}

	return PullRequest{URL: reply.Links.HTML.Href, Number: reply.ID, Warnings: warnings}, nil
}

// reviewers zoekt bij elke naam het lid van de workspace: op nickname of weergavenaam, zonder hoofdletters en spaties.
// Wie niet of niet eenduidig te vinden is, komt als waarschuwing terug.
func (b *BitbucketAdapter) reviewers(ctx context.Context, names []string) (found []map[string]string, warnings []string) {
	if len(names) == 0 {
		return nil, nil
	}

	var members bitbucketPage[struct {
		User bitbucketUser `json:"user"`
	}]
	target := fmt.Sprintf("%s/workspaces/%s/members?pagelen=100", b.API, url.PathEscape(b.Owner))
	if err := b.Client.getJSON(ctx, target, nil, &members); err != nil {
		return nil, []string{extraWarning("ask the reviewers", err)}
	}

	plain := func(name string) string { return strings.ToLower(strings.ReplaceAll(name, " ", "")) }
	for _, name := range names {
		var matches []string
		for _, member := range members.Values {
			user := member.User
			if plain(user.Nickname) == plain(name) || plain(user.Display) == plain(name) {
				matches = append(matches, user.UUID)
			}
		}
		if len(matches) != 1 {
			warnings = append(warnings, "Could not find the reviewer "+name+".")

			continue
		}
		found = append(found, map[string]string{"uuid": matches[0]})
	}

	return found, warnings
}

// FindPullRequest zoekt de open pull request van head naar base.
func (b *BitbucketAdapter) FindPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, bool, error) {
	query := url.Values{
		"q": {"source.branch.name=" + bitbucketQuote(req.Head) + " AND destination.branch.name=" + bitbucketQuote(req.Base) +
			` AND state="OPEN"`},
		"pagelen": {"10"},
	}

	var page bitbucketPage[bitbucketPull]
	if err := b.Client.getJSON(ctx, b.repository()+"/pullrequests?"+query.Encode(), nil, &page); err != nil {
		return PullRequest{}, false, err
	}
	for _, pull := range page.Values {
		if b.own(pull.Source) {
			return PullRequest{URL: pull.Links.HTML.Href, Number: pull.ID}, true, nil
		}
	}

	return PullRequest{}, false, nil
}

// ReadPullRequest leest de pull request van head: de open als die er is, anders de laatst bijgewerkte.
func (b *BitbucketAdapter) ReadPullRequest(ctx context.Context, head string) (RequestStatus, bool, error) {
	query := url.Values{
		"q": {"source.branch.name=" + bitbucketQuote(head) +
			` AND (state="OPEN" OR state="MERGED" OR state="DECLINED" OR state="SUPERSEDED")`},
		"sort":    {"-updated_on"},
		"pagelen": {"10"},
	}

	var page bitbucketPage[bitbucketPull]
	if err := b.Client.getJSON(ctx, b.repository()+"/pullrequests?"+query.Encode(), nil, &page); err != nil {
		return RequestStatus{}, false, err
	}
	list := slices.DeleteFunc(page.Values, func(p bitbucketPull) bool { return !b.own(p.Source) })
	chosen, found := pickRequest(list, func(p bitbucketPull) bool { return p.State == "OPEN" })
	if !found {
		return RequestStatus{}, false, nil
	}

	var pull bitbucketPull
	if err := b.Client.getJSON(ctx, b.repository()+"/pullrequests/"+strconv.Itoa(chosen.ID), nil, &pull); err != nil {
		return RequestStatus{}, false, err
	}

	status := RequestStatus{
		Number: pull.ID, URL: pull.Links.HTML.Href, Title: pull.Title, Draft: pull.Draft, Author: pull.Author.name(),
		Head: pull.Source.Branch.Name, Base: pull.Destination.Branch.Name, HeadSHA: pull.Source.Commit.Hash, Comments: pull.Comments,
	}
	switch pull.State {
	case "OPEN":
		// Of hij te mergen is, zegt Bitbucket niet; alleen een concept staat zeker in de weg.
		status.State = RequestOpen
		if pull.Draft {
			status.Mergeable = MergeBlocked
		}
	case "MERGED":
		status.State = RequestMerged
	default:
		status.State = RequestClosed
	}

	for _, reviewer := range pull.Reviewers {
		status.Reviewers = addVerdict(status.Reviewers, reviewer.name(), VerdictPending)
	}
	for _, participant := range pull.Participants {
		var verdict Verdict
		switch {
		case participant.Approved:
			verdict = VerdictApproved
		case participant.State == "changes_requested":
			verdict = VerdictChanges
		case participant.Participated != "" && participant.User.UUID != pull.Author.UUID:
			verdict = VerdictCommented
		default:
			continue
		}
		status.Reviewers = addVerdict(status.Reviewers, participant.User.name(), verdict)
	}

	status.CI = readCI(ctx, b, status.HeadSHA)

	return status, true, nil
}

// ListPullRequests geeft hoogstens limit open pull requests, de laatst bijgewerkte eerst.
func (b *BitbucketAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	requests, _, err := b.ListPullRequestsAt(ctx, 0, limit)

	return requests, err
}

// ListPullRequestsAt geeft hoogstens limit open pull requests na de eerste offset, en of er meer volgen.
func (b *BitbucketAdapter) ListPullRequestsAt(ctx context.Context, offset, limit int) ([]RequestSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]bitbucketPull, error) {
		query := url.Values{
			"state":   {"OPEN"},
			"sort":    {"-updated_on"},
			"pagelen": {strconv.Itoa(listPageSize)},
			"page":    {strconv.Itoa(page)},
			// De lijst laat de reviewers weg als de app er niet om vraagt.
			"fields": {"+values.reviewers"},
		}

		var reply bitbucketPage[bitbucketPull]
		if err := b.Client.getJSON(ctx, b.repository()+"/pullrequests?"+query.Encode(), nil, &reply); err != nil {
			if errors.Is(err, errNotFound) {
				return nil, nil
			}

			return nil, err
		}

		return reply.Values, nil
	}, func(pull bitbucketPull) (RequestSummary, bool) {
		summary := RequestSummary{
			Number: pull.ID, URL: pull.Links.HTML.Href, Title: pull.Title, Author: pull.Author.name(), Draft: pull.Draft,
			Head: pull.Source.Branch.Name, Base: pull.Destination.Branch.Name, Updated: pull.Updated,
		}
		for _, reviewer := range pull.Reviewers {
			summary.Reviewers = append(summary.Reviewers, reviewer.name())
		}

		return summary, true
	})
}
