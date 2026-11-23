package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// ListRuns geeft de laatste workflow-runs van GitHub Actions, de nieuwste eerst. Een repository zonder Actions (404) geeft
// geen runs; een weigering (ErrNoAccess) blijft een fout.
func (g *GitHubAdapter) ListRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = DefaultRunLimit
	}

	target := fmt.Sprintf("%s/repos/%s/%s/actions/runs?per_page=%d", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), limit)

	var reply struct {
		Runs []struct {
			Name         string    `json:"name"`
			DisplayTitle string    `json:"display_title"`
			HeadBranch   string    `json:"head_branch"`
			HeadSHA      string    `json:"head_sha"`
			Event        string    `json:"event"`
			Status       string    `json:"status"`
			Conclusion   string    `json:"conclusion"`
			HTMLURL      string    `json:"html_url"`
			RunStartedAt time.Time `json:"run_started_at"`
		} `json:"workflow_runs"`
	}
	if err := g.Client.getJSON(ctx, target, githubHeader, &reply); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, nil
		}

		return nil, err
	}

	runs := make([]Run, 0, len(reply.Runs))
	for _, run := range reply.Runs {
		runs = append(runs, Run{
			Name:    run.Name,
			Title:   run.DisplayTitle,
			Branch:  run.HeadBranch,
			SHA:     run.HeadSHA,
			Event:   run.Event,
			State:   githubCheck(run.Status, run.Conclusion),
			URL:     run.HTMLURL,
			Started: run.RunStartedAt,
		})
	}

	return runs[:min(len(runs), limit)], nil
}

// ListRuns geeft de laatste pipelines van het project, de nieuwste eerst. Een pipeline heeft op GitLab geen naam of titel in
// de lijst; de naam is "Pipeline" met het nummer, en de aanleiding (push, merge request, schedule) staat in Event.
func (g *GitLabAdapter) ListRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = DefaultRunLimit
	}

	target := fmt.Sprintf("%s/projects/%s/pipelines?order_by=id&sort=desc&per_page=%d", g.API, url.PathEscape(g.Project), limit)

	var pipelines []struct {
		ID        int       `json:"id"`
		SHA       string    `json:"sha"`
		Ref       string    `json:"ref"`
		Status    string    `json:"status"`
		Source    string    `json:"source"`
		WebURL    string    `json:"web_url"`
		CreatedAt time.Time `json:"created_at"`
	}
	if err := g.Client.getJSON(ctx, target, nil, &pipelines); err != nil {
		if errors.Is(err, errNotFound) {
			return nil, nil
		}

		return nil, err
	}

	runs := make([]Run, 0, len(pipelines))
	for _, pipeline := range pipelines {
		name, branch := fmt.Sprintf("Pipeline #%d", pipeline.ID), pipeline.Ref
		if number, ok := mergeRequestOfRef(pipeline.Ref); ok {
			name, branch = fmt.Sprintf("Pipeline #%d (merge request !%s)", pipeline.ID, number), "!"+number
		}

		runs = append(runs, Run{
			Name:    name,
			Branch:  branch,
			SHA:     pipeline.SHA,
			Event:   pipeline.Source,
			State:   gitlabStatus(pipeline.Status),
			URL:     pipeline.WebURL,
			Started: pipeline.CreatedAt,
		})
	}

	return runs[:min(len(runs), limit)], nil
}

// mergeRequestOfRef haalt het nummer uit de ref van een merge-requestpipeline ("refs/merge-requests/3/head"); GitLab
// zet die ref op de pipeline in plaats van een branchnaam.
func mergeRequestOfRef(ref string) (string, bool) {
	rest, ok := strings.CutPrefix(ref, "refs/merge-requests/")
	if !ok {
		return "", false
	}

	number, _, found := strings.Cut(rest, "/")

	return number, found && number != ""
}
