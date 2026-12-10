package forge

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Pull requests op Azure DevOps: maken, de request bij een branch lezen en de lijst van open requests.

// azureMaxDescription is de langste beschrijving die Azure bij een pull request aanneemt.
const azureMaxDescription = 4000

const azureHeads = "refs/heads/"

// azurePull is een pull request zoals Azure hem geeft. Een adres van de webpagina en een tijd van de laatste wijziging
// staan er niet in.
type azurePull struct {
	ID          int       `json:"pullRequestId"`
	Title       string    `json:"title"`
	Status      string    `json:"status"`
	Draft       bool      `json:"isDraft"`
	Created     time.Time `json:"creationDate"`
	Closed      time.Time `json:"closedDate"`
	Source      string    `json:"sourceRefName"`
	Target      string    `json:"targetRefName"`
	MergeStatus string    `json:"mergeStatus"`
	LastSource  struct {
		ID string `json:"commitId"`
	} `json:"lastMergeSourceCommit"`
	// LastMerge is de commit die na het afronden in de doelbranch staat.
	LastMerge struct {
		ID string `json:"commitId"`
	} `json:"lastMergeCommit"`
	MergeFailure string `json:"mergeFailureMessage"`
	// Fork is er alleen bij een request uit een fork.
	Fork      *struct{}   `json:"forkSource"`
	Author    azurePerson `json:"createdBy"`
	Reviewers []struct {
		azurePerson
		// Vote is 10 (goedgekeurd), 5 (goed, met suggesties), 0 (niets), -5 (wacht op de auteur) of -10 (afgewezen).
		Vote int `json:"vote"`
	} `json:"reviewers"`
}

type azurePerson struct {
	Name string `json:"displayName"`
}

func (a *AzureAdapter) pulls() string {
	return a.repositories() + "/" + url.PathEscape(a.Repo) + "/pullrequests"
}

func (a *AzureAdapter) pullPage(id int) string {
	return a.API + "/" + url.PathEscape(a.Project) + "/_git/" + url.PathEscape(a.Repo) + "/pullrequest/" + strconv.Itoa(id)
}

func (a *AzureAdapter) searchPulls(ctx context.Context, query url.Values) ([]azurePull, error) {
	query.Set("api-version", azureVersion)

	var reply struct {
		Value []azurePull `json:"value"`
	}
	err := a.Client.getJSON(ctx, a.pulls()+"?"+query.Encode(), nil, &reply)

	return reply.Value, err
}

// CreatePullRequest maakt een pull request. Bestaat er al een voor deze branches, dan weigert Azure en is het
// ErrRequestExists.
func (a *AzureAdapter) CreatePullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	var warnings []string

	description := []rune(req.Body)
	if len(description) > azureMaxDescription {
		description = description[:azureMaxDescription]
		warnings = append(warnings, "The description was cut off: Azure DevOps allows 4000 characters.")
	}
	body := map[string]any{
		"title":         req.Title,
		"description":   string(description),
		"sourceRefName": azureHeads + req.Head,
		"targetRefName": azureHeads + req.Base,
		"isDraft":       req.Draft,
	}
	if len(req.Labels) > 0 {
		labels := make([]map[string]string, 0, len(req.Labels))
		for _, label := range req.Labels {
			labels = append(labels, map[string]string{"name": label})
		}
		body["labels"] = labels
	}
	reviewers, missing := a.reviewers(ctx, req.Reviewers)
	warnings = append(warnings, missing...)
	if len(reviewers) > 0 {
		body["reviewers"] = reviewers
	}

	var reply azurePull
	if err := a.Client.postJSON(ctx, a.pulls()+"?api-version="+azureVersion, nil, body, &reply); err != nil {
		return PullRequest{}, err
	}

	return PullRequest{URL: a.pullPage(reply.ID), Number: reply.ID, Warnings: warnings}, nil
}

// FindPullRequest zoekt de open pull request van head naar base.
func (a *AzureAdapter) FindPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, bool, error) {
	list, err := a.searchPulls(ctx, url.Values{
		"searchCriteria.sourceRefName": {azureHeads + req.Head},
		"searchCriteria.targetRefName": {azureHeads + req.Base},
		"searchCriteria.status":        {"active"},
	})
	if err != nil {
		return PullRequest{}, false, err
	}
	for _, pull := range list {
		if pull.Fork == nil {
			return PullRequest{URL: a.pullPage(pull.ID), Number: pull.ID}, true, nil
		}
	}

	return PullRequest{}, false, nil
}

// ReadPullRequest leest de pull request van head: de open als die er is, anders de nieuwste.
func (a *AzureAdapter) ReadPullRequest(ctx context.Context, head string) (RequestStatus, bool, error) {
	list, err := a.searchPulls(ctx, url.Values{
		"searchCriteria.sourceRefName": {azureHeads + head},
		"searchCriteria.status":        {"all"},
	})
	if err != nil {
		return RequestStatus{}, false, err
	}
	list = slices.DeleteFunc(list, func(p azurePull) bool { return p.Fork != nil })
	pull, found := pickRequest(list, func(p azurePull) bool { return p.Status == "active" })
	if !found {
		return RequestStatus{}, false, nil
	}

	status := RequestStatus{
		Number: pull.ID, URL: a.pullPage(pull.ID), Title: pull.Title, Draft: pull.Draft, Author: pull.Author.Name,
		Head: strings.TrimPrefix(pull.Source, azureHeads), Base: strings.TrimPrefix(pull.Target, azureHeads),
		HeadSHA: pull.LastSource.ID, Comments: a.commentCount(ctx, pull.ID),
	}
	rejected := false
	for _, reviewer := range pull.Reviewers {
		verdict := VerdictPending
		switch {
		case reviewer.Vote > 0:
			verdict = VerdictApproved
		case reviewer.Vote < 0:
			verdict, rejected = VerdictChanges, true
		}
		status.Reviewers = addVerdict(status.Reviewers, reviewer.Name, verdict)
	}

	switch pull.Status {
	case "active":
		status.State = RequestOpen
		status.Mergeable = azureMergeability(pull.MergeStatus, pull.Draft || rejected)
	case "completed":
		status.State = RequestMerged
	default:
		status.State = RequestClosed
	}
	status.CI = readCI(ctx, a, status.HeadSHA)

	return status, true, nil
}

// azureMergeability vertaalt mergeStatus. Die gaat over de proefmerge; een branch policy die nog niet voldaan is,
// staat er niet in.
func azureMergeability(status string, held bool) Mergeability {
	switch status {
	case "conflicts":
		return MergeConflicts
	case "rejectedByPolicy", "failure":
		return MergeBlocked
	case "succeeded":
		if held {
			return MergeBlocked
		}
		return MergeReady
	default:
		return MergeUnknown
	}
}

// commentCount telt de opmerkingen van mensen. Lukt het niet, dan is het nul: de rest van de status blijft staan.
func (a *AzureAdapter) commentCount(ctx context.Context, id int) int {
	threads, err := a.ReadThreads(ctx, id)
	if err != nil {
		return 0
	}

	count := 0
	for _, thread := range threads {
		count += len(thread.Comments)
	}

	return count
}

// reviewers zoekt bij elke naam een lid van een team van het project, op weergavenaam of aanmeldnaam. Wie niet of niet
// eenduidig te vinden is, komt als waarschuwing terug.
func (a *AzureAdapter) reviewers(ctx context.Context, names []string) (found []map[string]string, warnings []string) {
	if len(names) == 0 {
		return nil, nil
	}

	// De teams vragen het recht op projecten; zonder dat gaat de pull request nog wel.
	ctx = optionalScope(ctx)
	teams := a.API + "/_apis/projects/" + url.PathEscape(a.Project) + "/teams"
	var list struct {
		Value []struct {
			ID string `json:"id"`
		} `json:"value"`
	}
	if err := a.Client.getJSON(ctx, teams+"?api-version="+azureVersion, nil, &list); err != nil {
		return nil, []string{extraWarning("ask the reviewers", err)}
	}

	type identity struct {
		ID     string `json:"id"`
		Name   string `json:"displayName"`
		Unique string `json:"uniqueName"`
	}
	members := map[string]identity{}
	for _, team := range list.Value {
		var reply struct {
			Value []struct {
				Identity identity `json:"identity"`
			} `json:"value"`
		}
		target := teams + "/" + url.PathEscape(team.ID) + "/members?api-version=" + azureVersion
		if err := a.Client.getJSON(ctx, target, nil, &reply); err != nil {
			return nil, []string{extraWarning("ask the reviewers", err)}
		}
		for _, member := range reply.Value {
			members[member.Identity.ID] = member.Identity
		}
	}

	for _, name := range names {
		var matches []string
		for id, member := range members {
			if strings.EqualFold(member.Name, name) || strings.EqualFold(member.Unique, name) {
				matches = append(matches, id)
			}
		}
		if len(matches) != 1 {
			warnings = append(warnings, "Could not find the reviewer "+name+".")

			continue
		}
		found = append(found, map[string]string{"id": matches[0]})
	}

	return found, warnings
}

// ListPullRequests geeft hoogstens limit open pull requests, de nieuwste eerst.
func (a *AzureAdapter) ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error) {
	requests, _, err := a.ListPullRequestsAt(ctx, 0, limit)

	return requests, err
}

// ListPullRequestsAt geeft hoogstens limit open pull requests na de eerste offset, en of er meer volgen.
func (a *AzureAdapter) ListPullRequestsAt(ctx context.Context, offset, limit int) ([]RequestSummary, bool, error) {
	return pagedList(ctx, offset, limit, func(ctx context.Context, page int) ([]azurePull, error) {
		list, err := a.searchPulls(ctx, url.Values{
			"searchCriteria.status": {"active"},
			"$top":                  {strconv.Itoa(listPageSize)},
			"$skip":                 {strconv.Itoa((page - 1) * listPageSize)},
		})
		if errors.Is(err, errNotFound) {
			return nil, nil
		}

		return list, err
	}, func(pull azurePull) (RequestSummary, bool) {
		summary := RequestSummary{
			Number: pull.ID, URL: a.pullPage(pull.ID), Title: pull.Title, Author: pull.Author.Name, Draft: pull.Draft,
			Head: strings.TrimPrefix(pull.Source, azureHeads), Base: strings.TrimPrefix(pull.Target, azureHeads),
			Updated: pull.Created,
		}
		for _, reviewer := range pull.Reviewers {
			summary.Reviewers = append(summary.Reviewers, reviewer.Name)
		}

		return summary, true
	})
}
