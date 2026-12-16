package forge

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Een issue lezen (roadmap 56): de titel en de status voor een tooltip, en de beschrijving voor New agent from issue.
// Alleen lezen. GitHub, GitLab en Forgejo (en Gitea, dus ook Codeberg) hebben elk een eigen vorm; Issue is wat ze delen.

// IssueState is waar een issue staat.
type IssueState string

// De standen van een issue.
const (
	IssueOpen   IssueState = "open"
	IssueClosed IssueState = "closed"
)

// Issue is een issue zoals de forge hem geeft.
type Issue struct {
	Number int
	// URL is de pagina op de forge.
	URL    string
	Title  string
	Body   string
	State  IssueState
	Author string
	// Assignees zijn de gebruikersnamen aan wie de issue is toegewezen; leeg als niemand.
	Assignees []string
}

// IssueReader is een Adapter die ook een issue kan lezen. Een forge die dat niet kan (Bitbucket), levert
// hem niet: een verwijzing blijft dan een gewone link.
type IssueReader interface {
	Adapter
	// ReadIssue geeft de issue met dit nummer. false als er geen is (of de forge hem verbergt). ErrNoAccess bij een
	// weigering.
	ReadIssue(ctx context.Context, number int) (Issue, bool, error)
}

// issueState zet de stand van een forge om: GitLab zegt "opened", de andere "open".
func issueState(state string) IssueState {
	if state == "open" || state == "opened" {
		return IssueOpen
	}

	return IssueClosed
}

// githubStyleIssue is de issue zoals GitHub, Forgejo en Gitea hem geven.
type githubStyleIssue struct {
	Number int    `json:"number"`
	URL    string `json:"html_url"`
	Title  string `json:"title"`
	Body   string `json:"body"`
	State  string `json:"state"`
	User   struct {
		Login string `json:"login"`
	} `json:"user"`
	Assignees []struct {
		Login string `json:"login"`
	} `json:"assignees"`
}

func (i githubStyleIssue) issue() Issue {
	issue := Issue{Number: i.Number, URL: i.URL, Title: i.Title, Body: i.Body, State: issueState(i.State), Author: i.User.Login}
	for _, user := range i.Assignees {
		issue.Assignees = append(issue.Assignees, user.Login)
	}

	return issue
}

// ReadIssue leest een issue van GitHub. Een pull request heeft ook een nummer in dezelfde reeks en komt hier als
// issue terug: de titel en de beschrijving zijn er ook.
func (g *GitHubAdapter) ReadIssue(ctx context.Context, number int) (Issue, bool, error) {
	return g.style().readIssue(ctx, number)
}

// ReadIssue leest een issue van Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) ReadIssue(ctx context.Context, number int) (Issue, bool, error) {
	return f.style().readIssue(ctx, number)
}

// ReadIssue leest een issue van GitLab; number is het nummer binnen het project (de iid).
func (g *GitLabAdapter) ReadIssue(ctx context.Context, number int) (Issue, bool, error) {
	var reply struct {
		IID         int    `json:"iid"`
		URL         string `json:"web_url"`
		Title       string `json:"title"`
		Description string `json:"description"`
		State       string `json:"state"`
		Author      struct {
			Username string `json:"username"`
		} `json:"author"`
	}

	target := fmt.Sprintf("%s/projects/%s/issues/%s", g.API, url.PathEscape(g.Project), strconv.Itoa(number))
	if err := g.Client.getJSON(ctx, target, nil, &reply); err != nil {
		return orMissing(err, Issue{})
	}

	return Issue{Number: reply.IID, URL: reply.URL, Title: reply.Title, Body: reply.Description, State: issueState(reply.State), Author: reply.Author.Username}, true, nil
}
