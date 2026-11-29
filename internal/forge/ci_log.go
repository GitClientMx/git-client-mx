package forge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// De log van een falende CI-job, voor een agent die het moet herstellen (roadmap 54).

// maxLogBytes is hoeveel van het eind van een log de app leest: een log kan megabytes zijn, en de
// opdracht aan de agent kapt hem toch in.
const maxLogBytes = 512 << 10

// ErrNoFailure betekent dat er voor de commit geen falende job te vinden is.
var ErrNoFailure = errors.New("forge: no failed job")

// Failure is de eerste falende job van een commit.
type Failure struct {
	// Name is de naam van de job of check, zoals de forge hem toont.
	Name string
	// URL is de pagina van de job op de forge; leeg als de forge er geen geeft.
	URL string
	// Log is het eind van de log van de job. Leeg als de forge de log niet gaf, bijvoorbeeld omdat
	// er een token voor nodig is; dan is Summary misschien gevuld.
	Log string
	// Summary is wat de forge zelf over de falende check zegt (titel en samenvatting), voor als de
	// log ontbreekt.
	Summary string
}

// LogFetcher is een Adapter die ook de log van een falende job kan geven. Een forge die dat niet
// kan, laat hem weg.
type LogFetcher interface {
	// FailedJob geeft de eerste falende job van commit sha, of ErrNoFailure.
	FailedJob(ctx context.Context, sha string) (Failure, error)
}

// readTail leest r en houdt hoogstens limit bytes over: het eind.
func readTail(r io.Reader, limit int) (string, error) {
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, io.LimitReader(r, 32<<20)); err != nil {
		return "", err
	}

	data := buf.Bytes()
	if len(data) > limit {
		data = data[len(data)-limit:]
	}

	return strings.ToValidUTF8(string(data), ""), nil
}

var textHeader = http.Header{"Accept": {"text/plain, */*"}}

// FailedJob geeft de eerste falende check-run van sha. Voor GitHub Actions is dat een job met een
// log (die GitHub alleen met een token geeft); voor andere apps is er alleen wat de check zelf zegt.
func (g *GitHubAdapter) FailedJob(ctx context.Context, sha string) (Failure, error) {
	base := fmt.Sprintf("%s/repos/%s/%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo))

	var checks struct {
		CheckRuns []struct {
			ID         int64  `json:"id"`
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
			HTMLURL    string `json:"html_url"`
			App        struct {
				Slug string `json:"slug"`
			} `json:"app"`
			Output struct {
				Title   string `json:"title"`
				Summary string `json:"summary"`
				Text    string `json:"text"`
			} `json:"output"`
		} `json:"check_runs"`
	}
	err := g.Client.getJSON(ctx, base+"/commits/"+url.PathEscape(sha)+"/check-runs?per_page=100", githubHeader, &checks)
	if err != nil && !errors.Is(err, errNotFound) {
		return Failure{}, err
	}

	for _, run := range checks.CheckRuns {
		if githubCheck(run.Status, run.Conclusion) != CIFailed {
			continue
		}

		failure := Failure{Name: run.Name, URL: run.HTMLURL, Summary: joinLines(run.Output.Title, run.Output.Summary, run.Output.Text)}
		if run.App.Slug == "github-actions" {
			// De id van een check-run van Actions is ook die van de job.
			log, err := g.Client.getDownload(ctx, base+"/actions/jobs/"+strconv.FormatInt(run.ID, 10)+"/logs", textHeader)
			switch {
			case err == nil:
				failure.Log = log
			case errors.Is(err, ErrNoAccess), errors.Is(err, errNotFound):
				// Zonder token geeft GitHub de log niet; de samenvatting en de pagina blijven.
			default:
				return Failure{}, err
			}
		}

		return failure, nil
	}

	// Externe CI zet een commit status, zonder log: de naam, de omschrijving en de link.
	var statuses []struct {
		State       string `json:"state"`
		Context     string `json:"context"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	err = g.Client.getJSON(ctx, base+"/commits/"+url.PathEscape(sha)+"/statuses?per_page=100", githubHeader, &statuses)
	if err != nil && !errors.Is(err, errNotFound) {
		return Failure{}, err
	}
	for _, status := range statuses {
		if githubStatus(status.State) == CIFailed {
			return Failure{Name: status.Context, URL: status.TargetURL, Summary: status.Description}, nil
		}
	}

	return Failure{}, ErrNoFailure
}

// FailedJob geeft de eerste falende job van de nieuwste mislukte pipeline van sha, met zijn trace.
func (g *GitLabAdapter) FailedJob(ctx context.Context, sha string) (Failure, error) {
	project := url.PathEscape(g.Project)

	var pipelines []struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	target := fmt.Sprintf("%s/projects/%s/pipelines?sha=%s&order_by=id&sort=desc&per_page=50", g.API, project, url.QueryEscape(sha))
	if err := g.Client.getJSON(ctx, target, nil, &pipelines); err != nil {
		if errors.Is(err, errNotFound) {
			return Failure{}, ErrNoFailure
		}

		return Failure{}, err
	}

	for _, pipeline := range pipelines {
		if gitlabStatus(pipeline.Status) != CIFailed {
			continue
		}

		var jobs []struct {
			ID     int64  `json:"id"`
			Name   string `json:"name"`
			WebURL string `json:"web_url"`
		}
		target := fmt.Sprintf("%s/projects/%s/pipelines/%d/jobs?scope[]=failed&per_page=20", g.API, project, pipeline.ID)
		if err := g.Client.getJSON(ctx, target, nil, &jobs); err != nil {
			return Failure{}, err
		}
		if len(jobs) == 0 {
			continue
		}

		failure := Failure{Name: jobs[0].Name, URL: jobs[0].WebURL}
		trace, err := g.Client.getText(ctx, fmt.Sprintf("%s/projects/%s/jobs/%d/trace", g.API, project, jobs[0].ID), textHeader)
		switch {
		case err == nil:
			failure.Log = trace
		case errors.Is(err, ErrNoAccess), errors.Is(err, errNotFound):
			// Een private project zonder token: de naam en de pagina blijven.
		default:
			return Failure{}, err
		}

		return failure, nil
	}

	return Failure{}, ErrNoFailure
}

// FailedJob geeft de eerste falende status van sha. Forgejo Actions geeft via de API geen log, dus
// er is de naam, de omschrijving en de link naar de run.
func (f *ForgejoAdapter) FailedJob(ctx context.Context, sha string) (Failure, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/commits/%s/statuses", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), url.PathEscape(sha))

	var statuses []struct {
		Status      string `json:"status"`
		State       string `json:"state"`
		Context     string `json:"context"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	if err := f.Client.getJSON(ctx, target, nil, &statuses); err != nil {
		if errors.Is(err, errNotFound) {
			return f.failedAction(ctx, sha)
		}

		return Failure{}, err
	}

	for _, status := range statuses {
		state := status.Status
		if state == "" {
			state = status.State
		}
		if state == "failure" || state == "error" {
			return Failure{Name: status.Context, URL: status.TargetURL, Summary: status.Description}, nil
		}
	}

	// Geen falende status: Forgejo Actions op Codeberg zet er geen bij een push, maar kent de run wel.
	return f.failedAction(ctx, sha)
}

// joinLines zet de niet-lege delen onder elkaar.
func joinLines(parts ...string) string {
	var kept []string
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			kept = append(kept, part)
		}
	}

	return strings.Join(kept, "\n\n")
}
