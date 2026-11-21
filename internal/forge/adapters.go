package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// GitHubAdapter vraagt de CI-status aan GitHub of GitHub Enterprise Server: de checks (GitHub
// Actions en andere apps) en de oudere commit statuses (externe CI), samen.
type GitHubAdapter struct {
	Client *Client
	// API is https://api.github.com, of https://host/api/v3 bij GitHub Enterprise Server.
	API   string
	Owner string
	Repo  string
}

var githubHeader = http.Header{
	"Accept":               {"application/vnd.github+json"},
	"X-Github-Api-Version": {"2022-11-28"},
}

// CIStatus combineert de check-runs en de combined status van sha.
func (g *GitHubAdapter) CIStatus(ctx context.Context, sha string) (CIState, error) {
	base := fmt.Sprintf("%s/repos/%s/%s/commits/%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), url.PathEscape(sha))

	var checks struct {
		CheckRuns []struct {
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	if err := g.Client.getJSON(ctx, base+"/check-runs?per_page=100", githubHeader, &checks); err != nil && !errors.Is(err, errNotFound) {
		return CINone, err
	}

	states := make([]CIState, 0, len(checks.CheckRuns)+1)
	for _, run := range checks.CheckRuns {
		states = append(states, githubCheck(run.Status, run.Conclusion))
	}
	// Een gefaalde check beslist het al; dan hoeft de tweede vraag niet.
	if combine(states...) == CIFailed {
		return CIFailed, nil
	}

	var status struct {
		State      string `json:"state"`
		TotalCount int    `json:"total_count"`
	}
	if err := g.Client.getJSON(ctx, base+"/status", githubHeader, &status); err != nil && !errors.Is(err, errNotFound) {
		return CINone, err
	}
	// Zonder statuses zegt GitHub "pending"; dat is geen CI die loopt.
	if status.TotalCount > 0 {
		states = append(states, githubStatus(status.State))
	}

	return combine(states...), nil
}

func githubCheck(status, conclusion string) CIState {
	if status != "completed" {
		return CIRunning
	}

	switch conclusion {
	case "success":
		return CIPassed
	case "failure", "timed_out", "action_required", "startup_failure":
		return CIFailed
	default:
		// neutral, skipped, cancelled, stale: geen oordeel.
		return CINone
	}
}

func githubStatus(state string) CIState {
	switch state {
	case "success":
		return CIPassed
	case "failure", "error":
		return CIFailed
	case "pending":
		return CIRunning
	default:
		return CINone
	}
}

// GitLabAdapter vraagt de CI-status aan GitLab: de pipelines van de commit. Statussen van externe
// CI maken bij GitLab ook een pipeline, dus die tellen mee.
type GitLabAdapter struct {
	Client *Client
	// API is https://host/api/v4.
	API string
	// Project is het volledige pad, met subgroepen: "groep/sub/repo".
	Project string
}

// CIStatus combineert per ref de nieuwste pipeline van sha. Een commit kan pipelines hebben voor
// een branch, een tag en een merge request; een oudere, opnieuw gedraaide telt niet meer mee.
func (g *GitLabAdapter) CIStatus(ctx context.Context, sha string) (CIState, error) {
	target := fmt.Sprintf("%s/projects/%s/pipelines?sha=%s&order_by=id&sort=desc&per_page=50", g.API, url.PathEscape(g.Project), url.QueryEscape(sha))

	var pipelines []struct {
		Ref    string `json:"ref"`
		Status string `json:"status"`
	}
	if err := g.Client.getJSON(ctx, target, nil, &pipelines); err != nil {
		if errors.Is(err, errNotFound) {
			return CINone, nil
		}
		return CINone, err
	}

	seen := map[string]bool{}
	var states []CIState
	for _, pipeline := range pipelines {
		if seen[pipeline.Ref] {
			continue
		}
		seen[pipeline.Ref] = true
		states = append(states, gitlabStatus(pipeline.Status))
	}

	return combine(states...), nil
}

func gitlabStatus(status string) CIState {
	switch status {
	case "success":
		return CIPassed
	case "failed":
		return CIFailed
	case "created", "waiting_for_resource", "preparing", "pending", "running", "scheduled", "waiting_for_callback":
		return CIRunning
	default:
		// canceled, canceling, skipped, manual: geen oordeel.
		return CINone
	}
}

// ForgejoAdapter vraagt de CI-status aan Forgejo of Gitea (zoals Codeberg): de combined status
// van de commit, waarin Forgejo Actions en externe CI samen staan.
type ForgejoAdapter struct {
	Client *Client
	// API is https://host/api/v1.
	API   string
	Owner string
	Repo  string
}

// CIStatus geeft de combined status van sha.
func (f *ForgejoAdapter) CIStatus(ctx context.Context, sha string) (CIState, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/commits/%s/status", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), url.PathEscape(sha))

	var status struct {
		State      string     `json:"state"`
		TotalCount int        `json:"total_count"`
		Statuses   []struct{} `json:"statuses"`
	}
	if err := f.Client.getJSON(ctx, target, nil, &status); err != nil {
		if errors.Is(err, errNotFound) {
			return CINone, nil
		}
		return CINone, err
	}
	if status.TotalCount == 0 && len(status.Statuses) == 0 {
		// Geen statussen: Forgejo Actions op Codeberg zet er geen bij een push, maar kent de run wel.
		return f.actionsState(ctx, sha)
	}

	switch status.State {
	case "success", "warning":
		return CIPassed, nil
	case "failure", "error":
		return CIFailed, nil
	case "pending":
		return CIRunning, nil
	default:
		return CINone, nil
	}
}
