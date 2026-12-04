package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// Forgejo Actions zonder commit-statussen. Op Codeberg zet Forgejo Actions voor een push geen status bij de commit (de
// lijst met statussen is leeg, en de combined status heeft geen statussen), terwijl de Actions-API de run wel kent. Dan
// leest de app de uitslag uit de taken van die API: één taak per job, met de commit waarop hij draaide.

const (
	// actionTaskPage is hoeveel taken één verzoek geeft, en maxActionPages hoeveel verzoeken er hoogstens zijn: de nieuwste staan
	// vooraan, en de commit waar het om gaat is bijna altijd recent.
	actionTaskPage = 50
	maxActionPages = 3
)

// actionTask is één job van Forgejo Actions.
type actionTask struct {
	Name         string `json:"name"`
	Status       string `json:"status"`
	HeadSHA      string `json:"head_sha"`
	URL          string `json:"url"`
	WorkflowID   string `json:"workflow_id"`
	Event        string `json:"event"`
	DisplayTitle string `json:"display_title"`
	HeadBranch   string `json:"head_branch"`
	RunStartedAt string `json:"run_started_at"`
}

// actionTasks geeft de taken van Forgejo Actions voor commit sha. Een forge zonder Actions-API (404) geeft geen taken.
func (f *ForgejoAdapter) actionTasks(ctx context.Context, sha string) ([]actionTask, error) {
	if sha == "" {
		return nil, nil
	}

	base := fmt.Sprintf("%s/repos/%s/%s/actions/tasks", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))

	var found []actionTask
	for page := 1; page <= maxActionPages; page++ {
		var reply struct {
			Runs []actionTask `json:"workflow_runs"`
		}
		if err := f.Client.getJSON(ctx, fmt.Sprintf("%s?limit=%d&page=%d", base, actionTaskPage, page), nil, &reply); err != nil {
			if errors.Is(err, errNotFound) || errors.Is(err, ErrNoAccess) {
				return found, nil
			}

			return nil, err
		}

		for _, task := range reply.Runs {
			if strings.EqualFold(task.HeadSHA, sha) {
				found = append(found, task)
			}
		}
		if len(reply.Runs) < actionTaskPage || len(found) > 0 {
			break
		}
	}

	return found, nil
}

// actionState zet de stand van een taak om: geannuleerd en overgeslagen tellen niet mee.
func actionState(status string) CIState {
	switch status {
	case "success":
		return CIPassed
	case "failure":
		return CIFailed
	case "running", "waiting", "blocked", "queued":
		return CIRunning
	default:
		return CINone
	}
}

// actionsState is de uitslag van de Actions-taken van sha, of CINone zonder taken.
func (f *ForgejoAdapter) actionsState(ctx context.Context, sha string) (CIState, error) {
	tasks, err := f.actionTasks(ctx, sha)
	if err != nil {
		return CINone, err
	}

	states := make([]CIState, 0, len(tasks))
	for _, task := range latestAttempts(tasks) {
		states = append(states, actionState(task.Status))
	}

	return combine(states...), nil
}

// failedAction geeft de eerste falende Actions-taak van sha. De API geeft geen log; er zijn de naam, de omschrijving en de
// link naar de run.
func (f *ForgejoAdapter) failedAction(ctx context.Context, sha string) (Failure, error) {
	tasks, err := f.actionTasks(ctx, sha)
	if err != nil {
		return Failure{}, err
	}

	for _, task := range latestAttempts(tasks) {
		if task.Status == "failure" {
			summary := strings.TrimSpace(task.DisplayTitle)
			if task.WorkflowID != "" {
				summary = strings.TrimSpace(task.WorkflowID + " " + summary)
			}

			return Failure{Name: task.Name, URL: task.URL, Summary: summary}, nil
		}
	}

	return Failure{}, ErrNoFailure
}

// latestAttempts laat van elke job alleen de nieuwste poging over: na Re-run staat een job meer dan eens in de lijst, de
// nieuwste vooraan. Een taak zonder naam blijft altijd staan.
func latestAttempts(tasks []actionTask) []actionTask {
	seen := map[string]bool{}
	latest := make([]actionTask, 0, len(tasks))

	for _, task := range tasks {
		if task.Name != "" {
			if seen[task.jobKey()] {
				continue
			}
			seen[task.jobKey()] = true
		}
		latest = append(latest, task)
	}

	return latest
}
