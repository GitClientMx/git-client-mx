package forge

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Azure Pipelines: de laatste runs voor de tab Repository, en de log van de eerste falende taak.

// ListRuns geeft de laatste builds, de nieuwste eerst. Mist het token 'Build: Read', dan zijn er geen runs: een
// weigering als fout zou de app ook de pull requests een tijd niet meer laten vragen.
func (a *AzureAdapter) ListRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = DefaultRunLimit
	}

	builds, _, err := a.recentBuilds(ctx)
	if err != nil {
		if errors.Is(err, errNotFound) || errors.Is(err, ErrNoAccess) {
			return nil, nil
		}

		return nil, err
	}

	runs := make([]Run, 0, min(len(builds), limit))
	for _, build := range builds[:min(len(builds), limit)] {
		run := Run{
			Name: build.name(), Title: build.TriggerInfo["ci.message"], SHA: build.SourceVersion, Event: build.Reason,
			State: azureBuildState(build.Status, build.Result), URL: build.Links.Web.Href, Started: build.Queued,
		}
		switch {
		case build.Reason == "pullRequest":
			// SourceVersion is de proefmerge; de gebruiker kent de branch en zijn commit.
			run.Event, run.Branch = "pull_request", strings.TrimPrefix(build.TriggerInfo["pr.sourceBranch"], azureHeads)
			run.SHA = cmp.Or(build.TriggerInfo["pr.sourceSha"], run.SHA)
		case strings.HasPrefix(build.SourceBranch, azureHeads):
			run.Branch = strings.TrimPrefix(build.SourceBranch, azureHeads)
		}
		runs = append(runs, run)
	}

	return runs, nil
}

func (b azureBuild) name() string {
	return cmp.Or(b.Definition.Name, "Pipeline") + " #" + b.Number
}

func (b azureBuild) builds(sha string) bool {
	return b.SourceVersion == sha || b.TriggerInfo["pr.sourceSha"] == sha
}

// FailedJob geeft de eerste falende taak van een mislukte build van sha (zie latestBuilds).
// Zonder zo'n build is er wat een falende commit status zegt: die komt van andere CI.
func (a *AzureAdapter) FailedJob(ctx context.Context, sha string) (Failure, error) {
	builds, repoID, err := a.recentBuilds(ctx)
	if errors.Is(err, ErrNoAccess) && repoID != "" {
		// Zonder het recht op builds kan alleen een commit status zeggen wat er faalde.
		failure, statusErr := a.failedCommitStatus(ctx, repoID, sha)
		if errors.Is(statusErr, ErrNoFailure) {
			return Failure{}, err
		}

		return failure, statusErr
	}
	if err != nil {
		if errors.Is(err, errNotFound) {
			return Failure{}, ErrNoFailure
		}

		return Failure{}, err
	}

	for _, build := range latestBuilds(builds, sha) {
		if azureBuildState(build.Status, build.Result) == CIFailed {
			return a.failedTask(ctx, build)
		}
	}

	return a.failedCommitStatus(ctx, repoID, sha)
}

// azureRecord is een onderdeel van een build: een stage, fase, job of taak.
type azureRecord struct {
	ID     string `json:"id"`
	Parent string `json:"parentId"`
	Type   string `json:"type"`
	Name   string `json:"name"`
	Result string `json:"result"`
	Order  int    `json:"order"`
	Log    *struct {
		ID int `json:"id"`
	} `json:"log"`
	Issues []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"issues"`
}

func (r azureRecord) errors() string {
	var messages []string
	for _, issue := range r.Issues {
		if issue.Type == "error" {
			messages = append(messages, issue.Message)
		}
	}

	return joinLines(messages...)
}

func (a *AzureAdapter) failedTask(ctx context.Context, build azureBuild) (Failure, error) {
	base := a.API + "/" + url.PathEscape(a.Project) + "/_apis/build/builds/" + strconv.Itoa(build.ID)
	failure := Failure{Name: build.name(), URL: build.Links.Web.Href}

	var timeline struct {
		Records []azureRecord `json:"records"`
	}
	ctx = optionalScope(ctx)
	if err := a.Client.getJSON(ctx, base+"/timeline?api-version="+azureVersion, nil, &timeline); err != nil {
		// Een build die niet startte (een fout in de YAML) heeft geen timeline: de naam en de pagina blijven.
		if errors.Is(err, errNotFound) {
			return failure, nil
		}

		return Failure{}, err
	}

	records := timeline.Records
	slices.SortStableFunc(records, func(x, y azureRecord) int { return cmp.Compare(x.Order, y.Order) })
	index := slices.IndexFunc(records, func(r azureRecord) bool { return r.Type == "Task" && r.Result == "failed" })
	if index < 0 {
		// Mislukt zonder falende taak, zoals zonder beschikbare agent: dan zeggen de onderdelen zelf waarom.
		var messages []string
		for _, record := range records {
			messages = append(messages, record.errors())
		}
		failure.Summary = joinLines(messages...)

		return failure, nil
	}

	task := records[index]
	if job := slices.IndexFunc(records, func(r azureRecord) bool { return r.ID == task.Parent }); job >= 0 {
		failure.Name += ": " + records[job].Name
	}
	failure.Name += ": " + task.Name
	failure.Summary = task.errors()
	if task.Log == nil {
		return failure, nil
	}

	log, err := a.Client.getText(ctx, base+"/logs/"+strconv.Itoa(task.Log.ID)+"?api-version="+azureVersion, textHeader)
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

func (a *AzureAdapter) failedCommitStatus(ctx context.Context, repoID, sha string) (Failure, error) {
	var page struct {
		Value []struct {
			State       string `json:"state"`
			Description string `json:"description"`
			URL         string `json:"targetUrl"`
			Context     struct {
				Name string `json:"name"`
			} `json:"context"`
		} `json:"value"`
	}
	if err := a.Client.getJSON(ctx, a.statuses(repoID, sha), nil, &page); err != nil {
		if errors.Is(err, errNotFound) {
			return Failure{}, ErrNoFailure
		}

		return Failure{}, err
	}

	for _, status := range page.Value {
		if azureStatus(status.State) == CIFailed {
			return Failure{Name: status.Context.Name, URL: status.URL, Summary: status.Description}, nil
		}
	}

	return Failure{}, ErrNoFailure
}
