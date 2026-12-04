package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"
)

// ListRuns geeft de laatste runs van Forgejo Actions. De API geeft taken, één per job; taken met dezelfde run-URL horen bij
// één run, en de nieuwste staan vooraan. Een forge zonder Actions-API (404) geeft geen runs; een weigering (ErrNoAccess) blijft een fout.
func (f *ForgejoAdapter) ListRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = DefaultRunLimit
	}

	base := fmt.Sprintf("%s/repos/%s/%s/actions/tasks", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))

	var (
		runs     []Run
		index    = map[string]int{}
		state    = map[string][]CIState{}
		attempts = map[string]bool{}
	)

	for page := 1; page <= maxActionPages && len(runs) <= limit; page++ {
		var reply struct {
			Tasks []actionTask `json:"workflow_runs"`
		}
		if err := f.Client.getJSON(ctx, fmt.Sprintf("%s?limit=%d&page=%d", base, actionTaskPage, page), nil, &reply); err != nil {
			if errors.Is(err, errNotFound) {
				break
			}

			return nil, err
		}

		for _, task := range reply.Tasks {
			// Na Re-run staat een job twee keer in de lijst: de nieuwe poging bovenaan. Alleen die telt, anders blijft een
			// run rood terwijl hij op de forge allang groen is.
			// Een taak zonder naam is altijd een eigen job.
			if task.Name != "" {
				if attempts[task.jobKey()] {
					continue
				}
				attempts[task.jobKey()] = true
			}

			key := task.runKey()
			if at, seen := index[key]; seen {
				state[key] = append(state[key], actionState(task.Status))
				runs[at].State = combine(state[key]...)

				continue
			}

			index[key] = len(runs)
			state[key] = []CIState{actionState(task.Status)}
			runs = append(runs, task.run())
		}

		if len(reply.Tasks) < actionTaskPage {
			break
		}
	}

	// De laatste run kan halverwege een pagina zijn afgekapt; die telt alleen mee als er één meer was dan gevraagd.
	if len(runs) > limit {
		runs = runs[:limit]
	}

	return runs, nil
}

// jobKey is waaraan pogingen van dezelfde job te herkennen zijn: de run en de naam van de job.
func (t actionTask) jobKey() string {
	return t.runKey() + "\x00" + t.Name
}

// runKey is waaraan taken van dezelfde run te herkennen zijn: de pagina van de run, anders commit en workflow.
func (t actionTask) runKey() string {
	if t.URL != "" {
		return t.URL
	}

	return t.HeadSHA + "/" + t.WorkflowID
}

// run maakt van een taak de run waar hij bij hoort; de uitslag is voorlopig die van deze ene taak.
func (t actionTask) run() Run {
	name := t.WorkflowID
	if name == "" {
		name = t.Name
	}

	started, _ := time.Parse(time.RFC3339, t.RunStartedAt)

	return Run{
		Name:    name,
		Title:   t.DisplayTitle,
		Branch:  t.HeadBranch,
		SHA:     t.HeadSHA,
		Event:   t.Event,
		State:   actionState(t.Status),
		URL:     t.URL,
		Started: started,
	}
}
