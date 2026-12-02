package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Bitbucket Pipelines: de laatste runs voor de tab Repository, en de log van de eerste falende stap.

const bitbucketWeb = "https://bitbucket.org"

type bitbucketResult struct {
	// Name is PENDING, IN_PROGRESS of COMPLETED.
	Name string `json:"name"`
	// Stage staat bij een lopende pipeline: RUNNING, of PAUSED als hij op iemand wacht.
	Stage struct {
		Name string `json:"name"`
	} `json:"stage"`
	// Result staat bij een afgeronde pipeline of stap.
	Result struct {
		Name  string `json:"name"`
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"result"`
}

func (s bitbucketResult) ci() CIState {
	switch s.Name {
	case "PENDING", "IN_PROGRESS", "BUILDING":
		if s.Stage.Name == "PAUSED" || s.Stage.Name == "HALTED" {
			// Wacht op een handmatige stap: er draait niets.
			return CINone
		}

		return CIRunning
	}

	switch s.Result.Name {
	case "SUCCESSFUL":
		return CIPassed
	case "FAILED", "ERROR":
		return CIFailed
	default:
		// STOPPED, EXPIRED, NOT_RUN: geen oordeel.
		return CINone
	}
}

type bitbucketPipeline struct {
	UUID   string          `json:"uuid"`
	Number int             `json:"build_number"`
	State  bitbucketResult `json:"state"`
	Target struct {
		// Type is pipeline_ref_target, pipeline_pullrequest_target of pipeline_commit_target.
		Type    string `json:"type"`
		RefType string `json:"ref_type"`
		RefName string `json:"ref_name"`
		// Source is de branch bij een pipeline van een pull request.
		Source string `json:"source"`
		Commit struct {
			Hash string `json:"hash"`
		} `json:"commit"`
		Selector struct {
			Type    string `json:"type"`
			Pattern string `json:"pattern"`
		} `json:"selector"`
	} `json:"target"`
	Trigger struct {
		Name string `json:"name"`
	} `json:"trigger"`
	Created time.Time `json:"created_on"`
}

func (p bitbucketPipeline) name() string {
	name := "Pipeline"
	if p.Target.Selector.Type == "custom" && p.Target.Selector.Pattern != "" {
		name = p.Target.Selector.Pattern
	}

	return name + " #" + strconv.Itoa(p.Number)
}

// pipelineURL is de pagina van een pipeline; de API geeft die niet.
func (b *BitbucketAdapter) pipelineURL(number int) string {
	return fmt.Sprintf("%s/%s/%s/pipelines/results/%d", bitbucketWeb, url.PathEscape(b.Owner), url.PathEscape(b.Repo), number)
}

func (b *BitbucketAdapter) pipelines(ctx context.Context, query url.Values) ([]bitbucketPipeline, error) {
	query.Set("sort", "-created_on")

	var page bitbucketPage[bitbucketPipeline]
	err := b.Client.getJSON(ctx, b.repository()+"/pipelines?"+query.Encode(), nil, &page)

	return page.Values, err
}

// ListRuns geeft de laatste pipelines, de nieuwste eerst. Staat Pipelines uit, of mist het token
// 'read:pipeline:bitbucket', dan zijn er geen runs: een weigering als fout zou de app ook de pull requests en de
// CI-status van de commits een tijd niet meer laten vragen.
func (b *BitbucketAdapter) ListRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = DefaultRunLimit
	}

	pipelines, err := b.pipelines(ctx, url.Values{"pagelen": {strconv.Itoa(min(limit, bitbucketPageSize))}})
	if err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, ErrNoAccess) {
			return nil, nil
		}

		return nil, err
	}

	runs := make([]Run, 0, len(pipelines))
	for _, pipeline := range pipelines {
		run := Run{
			Name: pipeline.name(), SHA: pipeline.Target.Commit.Hash, Event: strings.ToLower(pipeline.Trigger.Name),
			State: pipeline.State.ci(), URL: b.pipelineURL(pipeline.Number), Started: pipeline.Created,
		}
		switch {
		case pipeline.Target.Type == "pipeline_pullrequest_target":
			run.Branch, run.Event = pipeline.Target.Source, "pull_request"
		case pipeline.Target.RefType == "branch":
			run.Branch = pipeline.Target.RefName
		}
		runs = append(runs, run)
	}

	return runs[:min(len(runs), limit)], nil
}

// FailedJob geeft de eerste falende stap van de nieuwste mislukte pipeline van sha. Zonder zo'n pipeline, of zonder
// toegang tot Pipelines, is er wat een falende commit status zegt: die komt dan van andere CI.
func (b *BitbucketAdapter) FailedJob(ctx context.Context, sha string) (Failure, error) {
	pipelines, err := b.pipelines(ctx, url.Values{"target.commit.hash": {sha}, "pagelen": {"50"}})
	if err != nil && !errors.Is(err, errNotFound) && !errors.Is(err, ErrNoAccess) {
		return Failure{}, err
	}

	for _, pipeline := range pipelines {
		// Het filter nog eens zelf: een onbekende parameter slaat Bitbucket stil over.
		if pipeline.State.ci() == CIFailed && sameCommit(pipeline.Target.Commit.Hash, sha) {
			return b.failedStep(ctx, pipeline)
		}
	}

	return b.failedCommitStatus(ctx, sha)
}

func (b *BitbucketAdapter) failedStep(ctx context.Context, pipeline bitbucketPipeline) (Failure, error) {
	base := b.repository() + "/pipelines/" + url.PathEscape(pipeline.UUID) + "/steps"

	var steps bitbucketPage[struct {
		UUID  string          `json:"uuid"`
		Name  string          `json:"name"`
		State bitbucketResult `json:"state"`
	}]
	if err := b.Client.getJSON(ctx, base+"?pagelen=100", nil, &steps); err != nil {
		return Failure{}, err
	}

	failure := Failure{Name: pipeline.name(), URL: b.pipelineURL(pipeline.Number)}
	for _, step := range steps.Values {
		if step.State.ci() != CIFailed {
			continue
		}

		if step.Name != "" {
			failure.Name += ": " + step.Name
		}
		failure.Summary = step.State.Result.Error.Message

		log, err := b.Client.getDownload(ctx, base+"/"+url.PathEscape(step.UUID)+"/log", textHeader)
		switch {
		case err == nil:
			failure.Log = log
		case errors.Is(err, ErrNoAccess), errors.Is(err, errNotFound):
			// Geen log: de naam en de pagina blijven.
		default:
			return Failure{}, err
		}

		return failure, nil
	}

	// Mislukt zonder falende stap, bijvoorbeeld een fout in bitbucket-pipelines.yml.
	failure.Summary = pipeline.State.Result.Error.Message

	return failure, nil
}

func (b *BitbucketAdapter) failedCommitStatus(ctx context.Context, sha string) (Failure, error) {
	var page bitbucketPage[struct {
		State       string `json:"state"`
		Key         string `json:"key"`
		Name        string `json:"name"`
		Description string `json:"description"`
		URL         string `json:"url"`
	}]
	if err := b.Client.getJSON(ctx, b.repository()+"/commit/"+url.PathEscape(sha)+"/statuses?pagelen=100", nil, &page); err != nil {
		if errors.Is(err, errNotFound) {
			return Failure{}, ErrNoFailure
		}

		return Failure{}, err
	}

	for _, status := range page.Values {
		if bitbucketStatus(status.State) != CIFailed {
			continue
		}

		name := status.Name
		if name == "" {
			name = status.Key
		}

		return Failure{Name: name, URL: status.URL, Summary: status.Description}, nil
	}

	return Failure{}, ErrNoFailure
}
