package forge

import (
	"context"
	"time"
)

// De activiteit van een repository op de forge: de laatste runs van CI, en (later) de open issues en pull requests. Dit is
// het forge-neutrale contract van de tab Repository; elke forge vult het in met zijn eigen API.

// DefaultRunLimit is hoeveel runs de tab Repository toont. Een commit heeft vaak een paar workflows, dus 30 runs is grofweg de
// laatste tien tot vijftien commits.
const DefaultRunLimit = 30

// DefaultListLimit is hoeveel open issues en pull requests een lijst in één keer toont.
const DefaultListLimit = 15

// Run is één run van CI op een forge: een workflow op GitHub en Forgejo, een pipeline op GitLab. Een run heeft meestal meer
// jobs; de uitslag is die van alle jobs samen.
type Run struct {
	// Name is de naam van de workflow, of van de pipeline.
	Name string
	// Title is de omschrijving van de aanleiding, bijvoorbeeld het commitbericht; kan leeg zijn.
	Title string
	// Branch is de branch waarop de run draaide; leeg als de forge die niet geeft.
	Branch string
	// SHA is de commit waarop de run draaide.
	SHA string
	// Event is wat de run startte, bijvoorbeeld push of pull_request; kan leeg zijn.
	Event string
	// State is de uitslag van alle jobs samen, volgens combine.
	State CIState
	// URL is de pagina van de run op de forge.
	URL string
	// Started is wanneer de run begon; de nulwaarde als de forge dat niet geeft.
	Started time.Time
}

// RunLister is een Adapter die de laatste runs kan geven, de nieuwste eerst.
type RunLister interface {
	// ListRuns geeft hoogstens limit runs. Een forge zonder CI, of zonder toegang tot de API ervan, geeft geen runs.
	ListRuns(ctx context.Context, limit int) ([]Run, error)
}

// IssueSummary is een open issue in een lijst: net genoeg om te herkennen en te openen. De beschrijving staat er niet bij;
// die leest ReadIssue als iemand een issue opent.
type IssueSummary struct {
	Number int
	// URL is de pagina op de forge.
	URL    string
	Title  string
	Author string
	// Comments is het aantal reacties.
	Comments int
	// Updated is wanneer er voor het laatst iets mee gebeurde.
	Updated time.Time
	// Assignees zijn de gebruikersnamen aan wie het issue is toegewezen; leeg als niemand.
	Assignees []string
}

// IssueLister is een Adapter die de open issues kan geven.
type IssueLister interface {
	// ListIssues geeft hoogstens limit open issues, de laatst bijgewerkte eerst. Pull requests horen er niet bij.
	ListIssues(ctx context.Context, limit int) ([]IssueSummary, error)
}

// IssuePager is een IssueLister die ook vanaf een plek in de lijst kan geven. ListIssuesAt geeft hoogstens limit issues na de eerste offset, en of er
// meer volgen. Een offset boven MaxListDepth is niet te bereiken: de lijst is dan leeg.
type IssuePager interface {
	ListIssuesAt(ctx context.Context, offset, limit int) ([]IssueSummary, bool, error)
}

// RequestSummary is een open pull of merge request in een lijst. De stand van één request (reviewers, mergeability, CI)
// geeft ReadPullRequest; dat is per request een extra vraag en hoort niet in een lijst.
type RequestSummary struct {
	Number int
	// URL is de pagina op de forge.
	URL    string
	Title  string
	Author string
	// Draft: nog niet klaar voor review.
	Draft bool
	// Head en Base zijn de branches.
	Head string
	Base string
	// Updated is wanneer er voor het laatst iets mee gebeurde.
	Updated time.Time
	// Reviewers zijn de gebruikersnamen van wie om een review gevraagd is; leeg als van niemand.
	Reviewers []string
}

// RequestLister is een Adapter die de open pull of merge requests kan geven.
type RequestLister interface {
	// ListPullRequests geeft hoogstens limit open requests, de laatst bijgewerkte eerst.
	ListPullRequests(ctx context.Context, limit int) ([]RequestSummary, error)
}

// RequestPager is een RequestLister die ook vanaf een plek in de lijst kan geven, zoals IssuePager.
type RequestPager interface {
	ListPullRequestsAt(ctx context.Context, offset, limit int) ([]RequestSummary, bool, error)
}

// UserLooker is een Adapter die kan zeggen wie de gebruiker van het token is. "Jij" verschilt per host: een lijst als "aan mij
// toegewezen" filtert op deze naam, en de naam komt alleen van het token van die host.
type UserLooker interface {
	// CurrentUser geeft de gebruikersnaam (login) bij het token van de adapter. Zonder geldig token is het een fout.
	CurrentUser(ctx context.Context) (string, error)
}
