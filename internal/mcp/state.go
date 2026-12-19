package mcp

import (
	"context"
	"errors"
	"time"

	"git-client-mx/internal/events"
	"git-client-mx/internal/settings"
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

// ShowRequest is de data van events.NameMCPShow; het type staat bij de events.
type ShowRequest = events.ShowRequest

// ConfirmRequest is de data van events.NameMCPConfirm; het type staat bij de events.
type ConfirmRequest = events.ConfirmRequest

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
	// QuoteLabel en Quote zijn de tekst die de client schreef (ConfirmRequest.Quote): een reactie, een beschrijving, een commitbericht.
	// Zonder geheimen en ingekort (auditQuote). Details niet: daar kan inhoud van de repository in staan, en die bewaart het log nooit.
	QuoteLabel string `json:"quoteLabel"`
	Quote      string `json:"quote"`
	Outcome    string `json:"outcome"`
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
	// ListsRepositories zegt of list_repositories aan staat (Instellingen > MCP; standaard aan).
	ListsRepositories() bool
	// Confirm vraagt de gebruiker om toestemming. Zonder antwoord is de fout ErrNoAnswer, of die
	// van ctx.
	Confirm(ctx context.Context, request ConfirmRequest) (bool, error)
	Audit(entry AuditEntry)
}
