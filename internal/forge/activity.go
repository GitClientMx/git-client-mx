package forge

import (
	"context"
	"time"
)

// De activiteit van een repository op de forge: de laatste runs van CI, en (later) de open issues en pull requests. Dit is
// het forge-neutrale contract van de tab Repository; elke forge vult het in met zijn eigen API.

// DefaultRunLimit is hoeveel runs de tab Repository toont.
const DefaultRunLimit = 15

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
