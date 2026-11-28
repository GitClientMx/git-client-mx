package mcp

import (
	"context"
	"errors"
	"time"

	"git-client-mx/internal/settings"
)

// De events van het endpoint naar de frontend.
const (
	// EventConfirm vraagt de gebruiker om een actie goed te keuren; de data is een ConfirmRequest.
	EventConfirm = "mcp:confirm"
	// EventConfirmClosed sluit een vraag die geen antwoord meer nodig heeft (te laat, of de client
	// ging weg); de data is het id.
	EventConfirmClosed = "mcp:confirm-closed"
	// EventShow laat de app een bestand of commit tonen; de data is een ShowRequest.
	EventShow = "mcp:show"
	// EventActivity meldt een aanroep van een tool, voor Instellingen; de data is een LastCall.
	EventActivity = "mcp:activity"
)

// GuiState is wat de gebruiker in de app ziet; de frontend meldt het bij elke verandering.
type GuiState struct {
	// Root is de repository die open is; leeg zonder.
	Root string `json:"root"`
	// View is de weergave: changes, history, branches of settings.
	View string `json:"view"`
	// File is het gekozen bestand bij Wijzigingen, met de lijst waar het in staat
	// (staged, unstaged of conflicted).
	File *FileSelection `json:"file"`
	// Lines is het aantal gekozen regels in de diff.
	Lines int `json:"lines"`
	// Commit is de gekozen commit bij Historie, CommitFile het gekozen bestand daarin.
	Commit     string `json:"commit"`
	CommitFile string `json:"commitFile"`
}

// FileSelection is een bestand in een van de lijsten bij Wijzigingen.
type FileSelection struct {
	Path string `json:"path"`
	Area string `json:"area"`
}

// ShowRequest laat de app iets tonen: een bestand bij Wijzigingen, of een commit bij Historie.
type ShowRequest struct {
	Root string `json:"root"`
	// Kind is "file" of "commit".
	Kind string `json:"kind"`
	Path string `json:"path"`
	// Area is bij een bestand de lijst: staged, unstaged of conflicted.
	Area string `json:"area"`
	Hash string `json:"hash"`
}

// ConfirmRequest vraagt de gebruiker een actie van een MCP-client goed te keuren. De teksten zijn
// voor de gebruiker, en Engels zoals de rest van de app.
type ConfirmRequest struct {
	ID string `json:"id"`
	// Client is de naam die de client opgaf, of leeg.
	Client     string `json:"client"`
	Tool       string `json:"tool"`
	Repository string `json:"repository"`
	// Title is wat er gebeurt, zoals "Commit to main".
	Title string `json:"title"`
	// Details zijn de regels eronder: paden, het commitbericht.
	Details []string `json:"details"`
	// Danger: na de actie is het niet zomaar terug te draaien (een push).
	Danger bool `json:"danger"`
}

// Uitkomsten van een actie in het auditlog.
const (
	OutcomeDone     = "done"
	OutcomeFailed   = "failed"
	OutcomeRefused  = "refused"
	OutcomeNoAnswer = "noAnswer"
	OutcomeDisabled = "disabled"
)

// AuditEntry is één actie van een MCP-client: wat er gevraagd werd en hoe het afliep.
type AuditEntry struct {
	At         time.Time `json:"at"`
	Client     string    `json:"client"`
	Tool       string    `json:"tool"`
	Repository string    `json:"repository"`
	Title      string    `json:"title"`
	Outcome    string    `json:"outcome"`
	// Detail is bij een mislukte actie de fout.
	Detail string `json:"detail"`
	// Count is hoe vaak dit dezelfde aanvraag was: dezelfde aanvragen die niet doorgingen (uit, geweigerd, geen antwoord, mislukt), achter elkaar, zijn één
	// regel met een teller (zie audit.go); At is dan de tijd van de laatste. In een log van vóór de teller is het 0, en dat telt als 1.
	Count int `json:"count"`
}

// ErrNoAnswer betekent dat de gebruiker een actie niet op tijd goed- of afkeurde.
var ErrNoAnswer = errors.New("mcp: the user did not answer")

// App is wat de tools van de app zelf nodig hebben, naast de services: wat de gebruiker ziet,
// iets tonen, en voor acties: welke aan staan, de bevestiging en het auditlog.
type App interface {
	State() GuiState
	Show(request ShowRequest)
	Actions() settings.MCPActions
	// Confirm vraagt de gebruiker om toestemming. Zonder antwoord is de fout ErrNoAnswer, of die
	// van ctx.
	Confirm(ctx context.Context, request ConfirmRequest) (bool, error)
	Audit(entry AuditEntry)
}
