package services

import (
	"context"
	"errors"
	"sync"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/textutil"
)

// De activiteit van de repository op de forge voor de tab Repository: de laatste runs van CI, en de open issues en pull
// requests. Alles lezen, niets schrijven.

const (
	// activityRunLimit is hoeveel runs in het antwoord staan, activityLimit hoeveel issues en requests elk.
	activityRunLimit = forge.DefaultRunLimit
	activityLimit    = forge.DefaultListLimit
	// activityRunningTTL is hoe lang een antwoord met een lopende run geldt, activityIdleTTL een zonder: niets loopt, dan
	// verandert er zelden iets.
	activityRunningTTL = 15 * time.Second
	activityIdleTTL    = time.Minute
	// activityTimeout is hoe lang de drie lijsten samen mogen duren. Codeberg doet er voor de pull requests van een grote
	// repository twintig seconden over; wat afbreekt, meldt zich als ActivityUnreachable.
	activityTimeout = 45 * time.Second
)

// De redenen waarom een lijst leeg kan zijn, in RepositoryActivity.Reason.
const (
	ActivityNoForge     = "no-forge"
	ActivityNoAccess    = "no-access"
	ActivityRateLimited = "rate-limited"
	// ActivityUnreachable: de forge antwoordde niet op tijd of met een fout. Een lijst die niet lukte blijft zoals hij was.
	ActivityUnreachable = "unreachable"
)

// RunInfo is één run van CI.
type RunInfo struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Branch string `json:"branch"`
	// SHA is de volledige commit waarop de run draaide.
	SHA   string `json:"sha"`
	Event string `json:"event"`
	// State is "passed", "failed", "running" of leeg zonder oordeel (geannuleerd, overgeslagen).
	State string `json:"state"`
	URL   string `json:"url"`
	// Started is het tijdstip van de start, RFC 3339, of leeg als de forge het niet geeft.
	Started string `json:"started"`
}

// IssueItem is een open issue in de lijst.
type IssueItem struct {
	Number   int    `json:"number"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	Author   string `json:"author"`
	Comments int    `json:"comments"`
	// Updated is RFC 3339, of leeg.
	Updated string `json:"updated"`
	// Assignees zijn de gebruikersnamen aan wie het issue is toegewezen (voor Across repositories).
	Assignees []string `json:"assignees,omitempty"`
}

// RequestItem is een open pull of merge request in de lijst.
type RequestItem struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Author string `json:"author"`
	Draft  bool   `json:"draft"`
	Head   string `json:"head"`
	Base   string `json:"base"`
	// Updated is RFC 3339, of leeg.
	Updated string `json:"updated"`
	// Reviewers zijn de gebruikersnamen van wie om een review gevraagd is (voor Across repositories).
	Reviewers []string `json:"reviewers,omitempty"`
}

// RepositoryActivity is wat de forge achter de remote laat zien. Een lijst kan leeg zijn omdat er niets is, of omdat de app
// er niet bij kan; Reason zegt dan welk van de twee.
type RepositoryActivity struct {
	// Supported: er is een forge die de app kent. Onwaar is geen fout.
	Supported bool `json:"supported"`
	// Name is "pull request" of "merge request".
	Name     string        `json:"name"`
	Runs     []RunInfo     `json:"runs"`
	Issues   []IssueItem   `json:"issues"`
	Requests []RequestItem `json:"requests"`
	// Reason is leeg, "no-forge", "no-access", "rate-limited" of "unreachable". Bij "rate-limited" en "unreachable" kunnen
	// de lijsten van een eerdere vraag zijn.
	Reason string `json:"reason"`
	// Running: minstens één run loopt nog. De tab pollt dan sneller.
	Running bool `json:"running"`
	// Host is de naam van de forge zoals de gebruiker hem kent (github.com, forgejo.example.org), met poort als die niet de
	// standaard is: de naam waaronder een token in Instellingen hoort.
	Host string `json:"host"`
	// HasToken: de app heeft een token voor de forge. Lezen kan bij een publieke repository ook zonder, een issue maken
	// niet: de tab zegt dat vóór de gebruiker er een typt.
	HasToken bool `json:"hasToken"`
	// NoIssues: de forge heeft geen issues (Bitbucket Cloud heeft ze in augustus 2026 verwijderd). De tab laat ze dan
	// weg in plaats van een lege lijst te tonen.
	NoIssues bool `json:"noIssues"`
}

type cachedActivity struct {
	activity RepositoryActivity
	expires  time.Time
}

// RepositoryActivity geeft de laatste runs, en de open issues en pull requests, van de forge achter de remote van root.
// Fouten van de forge geven geen fout maar een Reason: de tab laat dan zien waarom hij leeg is.
func (s *ForgeService) RepositoryActivity(ctx context.Context, root string) (RepositoryActivity, error) {
	return s.repositoryActivity(ctx, root, false)
}

// repositoryActivity is RepositoryActivity; met fresh vraagt het de forge ook als het antwoord in de cache nog geldt. De
// poller doet dat: hij is degene die de cache vers houdt.
func (s *ForgeService) repositoryActivity(ctx context.Context, root string, fresh bool) (RepositoryActivity, error) {
	if err := s.workspace.require(root); err != nil {
		return RepositoryActivity{}, err
	}

	empty := RepositoryActivity{Runs: []RunInfo{}, Issues: []IssueItem{}, Requests: []RequestItem{}}

	target := s.target(ctx, root)
	if target == nil {
		empty.Reason = ActivityNoForge

		return empty, nil
	}

	activity := s.activityOf(ctx, target, empty, fresh)
	// Of er een token is, hoort bij de forge van nu en niet bij het antwoord in de cache: na een token in Instellingen
	// (die de targets vergeet) klopt het meteen, ook als de lijsten nog uit de cache komen.
	activity.HasToken = target.hasToken
	_, hasIssues := target.adapter.(forge.IssueLister)
	activity.NoIssues = !hasIssues
	if remote, ok := forge.ParseRemote(target.url); ok {
		activity.Host = remote.WebHost()
	}

	return activity, nil
}

// activityOf is het antwoord van de forge van target: uit de cache, het laatste antwoord als de forge even niets wil horen,
// of vers gevraagd.
func (s *ForgeService) activityOf(ctx context.Context, target *ciTarget, empty RepositoryActivity, fresh bool) RepositoryActivity {
	s.mu.Lock()
	cached, haveCached := s.activity[target.url]
	blocked := s.now().Before(target.blocked)
	s.mu.Unlock()

	switch {
	case haveCached && !fresh && s.now().Before(cached.expires):
		return cached.activity
	case blocked:
		// De forge wil even niets horen: het laatste antwoord, als er een is, met de reden erbij.
		stale := empty
		if haveCached {
			stale = cached.activity
		}
		stale.Supported, stale.Reason = true, ActivityRateLimited

		return stale
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	var previous *RepositoryActivity
	if haveCached {
		previous = &cached.activity
	}

	activity := s.fetchActivity(ctx, target, empty, previous)

	// Wat afgebroken of te laat was, onthouden we niet: de volgende vraag probeert het opnieuw.
	if ctx.Err() == nil && activity.Reason == "" {
		ttl := activityIdleTTL
		if activity.Running {
			ttl = activityRunningTTL
		}

		s.mu.Lock()
		s.activity[target.url] = cachedActivity{activity: activity, expires: s.now().Add(ttl)}
		s.mu.Unlock()
	}

	return activity
}

// fetchActivity vraagt de drie lijsten tegelijk aan de forge.
// Een lijst die niet lukte, houdt de inhoud van het vorige antwoord (previous), zodat één trage lijst de andere niet leeg maakt.
func (s *ForgeService) fetchActivity(ctx context.Context, target *ciTarget, activity RepositoryActivity, previous *RepositoryActivity) RepositoryActivity {
	activity.Supported = true
	activity.Name = forge.RequestName(target.kind)

	var (
		wg                                       sync.WaitGroup
		mu                                       sync.Mutex
		errs                                     []error
		runsFailed, issuesFailed, requestsFailed bool
	)
	fail := func(failed *bool, err error) {
		mu.Lock()
		errs = append(errs, err)
		*failed = true
		mu.Unlock()
	}

	if lister, ok := target.adapter.(forge.RunLister); ok {
		wg.Go(func() {
			runs, err := lister.ListRuns(ctx, activityRunLimit)
			if err != nil {
				fail(&runsFailed, err)

				return
			}
			for _, run := range runs {
				activity.Runs = append(activity.Runs, runInfo(run))
			}
		})
	}
	if lister, ok := target.adapter.(forge.IssueLister); ok {
		wg.Go(func() {
			issues, err := lister.ListIssues(ctx, activityLimit)
			if err != nil {
				fail(&issuesFailed, err)

				return
			}
			for _, issue := range issues {
				activity.Issues = append(activity.Issues, issueItem(issue))
			}
		})
	}
	if lister, ok := target.adapter.(forge.RequestLister); ok {
		wg.Go(func() {
			requests, err := lister.ListPullRequests(ctx, activityLimit)
			if err != nil {
				fail(&requestsFailed, err)

				return
			}
			for _, request := range requests {
				activity.Requests = append(activity.Requests, requestItem(request))
			}
		})
	}
	wg.Wait()

	if previous != nil {
		if runsFailed {
			activity.Runs = previous.Runs
		}
		if issuesFailed {
			activity.Issues = previous.Issues
		}
		if requestsFailed {
			activity.Requests = previous.Requests
		}
	}

	for _, run := range activity.Runs {
		if run.State == string(forge.CIRunning) {
			activity.Running = true
		}
	}
	activity.Reason = s.activityReason(target, errs)

	return activity
}

// activityReason zet de fouten van de lijsten om in een reden, en laat een forge die hem weigerde of afremde met rust.
func (s *ForgeService) activityReason(target *ciTarget, errs []error) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	reason := ""
	for _, err := range errs {
		var limit *forge.RateLimitError
		switch {
		case errors.As(err, &limit):
			target.blocked = limit.Until

			return ActivityRateLimited
		case errors.Is(err, forge.ErrNoAccess):
			target.blocked = s.now().Add(noAccessWait)
			reason = ActivityNoAccess
		case reason == "":
			reason = ActivityUnreachable
		}
	}

	return reason
}

func runInfo(run forge.Run) RunInfo {
	return RunInfo{
		Name:    textutil.Clip(run.Name, 200),
		Title:   textutil.Clip(run.Title, 300),
		Branch:  run.Branch,
		SHA:     run.SHA,
		Event:   run.Event,
		State:   string(run.State),
		URL:     run.URL,
		Started: timeText(run.Started),
	}
}

func issueItem(issue forge.IssueSummary) IssueItem {
	return IssueItem{Number: issue.Number, URL: issue.URL, Title: textutil.Clip(issue.Title, 300), Author: issue.Author, Comments: issue.Comments, Updated: timeText(issue.Updated), Assignees: issue.Assignees}
}

func requestItem(request forge.RequestSummary) RequestItem {
	return RequestItem{Number: request.Number, URL: request.URL, Title: textutil.Clip(request.Title, 300), Author: request.Author, Draft: request.Draft, Head: request.Head, Base: request.Base, Updated: timeText(request.Updated), Reviewers: request.Reviewers}
}

// timeText is de tijd als RFC 3339; leeg voor de nulwaarde.
func timeText(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.UTC().Format(time.RFC3339)
}
