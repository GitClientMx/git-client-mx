// Package assistant laat Claude een git-probleem oplossen in de repository die open is in de app.
// Claude onderzoekt zelf met git-commando's die alleen lezen, stelt een plan voor, en voert dat na
// één goedkeuring uit; vlak daarvoor legt de app een herstelpunt vast. Wat naar buiten gaat (push)
// of niet terug te zetten is, vraagt elke keer opnieuw. Zoals de assistent van docker-swarm-mx.
//
// Weet niets van Wails: main geeft de runner, de sleutel, het model en een Emit voor de events.
package assistant

import "slices"

// Model is een model van Claude dat de app aanbiedt.
type Model struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// DefaultModel is Opus, tot de instellingen iets anders zeggen: een vastgelopen merge of rebase
// ontwarren is werk waar het verschil zit.
const DefaultModel = "claude-opus-5-5"

// Models in de volgorde van de keuzelijst: Opus bovenaan, dan sneller en goedkoper, en Fable als
// sterkste en duurste.
var Models = []Model{
	{ID: "claude-opus-5-5", Name: "Claude Opus 5.5"},
	{ID: "claude-sonnet-5-5", Name: "Claude Sonnet 5.5"},
	{ID: "claude-haiku-5-5", Name: "Claude Haiku 5.5"},
	{ID: "claude-fable-5-2", Name: "Claude Fable 5.2"},
}

// KnownModel zegt of de app dit model aanbiedt.
func KnownModel(id string) bool {
	return slices.ContainsFunc(Models, func(model Model) bool { return model.ID == id })
}

// ModelOr is het bewaarde model, of de standaard als het leeg of onbekend is.
func ModelOr(stored string) string {
	if KnownModel(stored) {
		return stored
	}

	return DefaultModel
}

// withFallback zegt of de API bij een weigering zelf een ander model mag laten antwoorden. Haiku
// kent die fallback niet.
func withFallback(model string) bool {
	return model != "claude-haiku-5-5"
}
