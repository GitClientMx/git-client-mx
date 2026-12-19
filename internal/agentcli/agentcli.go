// Package agentcli kent de terminal-agents die de app start: Claude Code nu, later ook Mistral Vibe, Gemini CLI en Codex.
// Per agent een adapter (CLI) die zegt welk programma het is, welke modellen het mag krijgen en met welke argumenten het
// start; Lookup is de factory. Zoeken en starten van het programma doet internal/desktop; dit pakket is zonder platformcode,
// zodat ook internal/services het kan gebruiken.
package agentcli

import (
	"errors"
	"regexp"
	"slices"
)

// De ids van de agents.
const (
	// Claude is Claude Code, de standaard.
	Claude = "claude"
	// Vibe is Mistral Vibe.
	Vibe = "vibe"
	// Gemini is Gemini CLI.
	Gemini = "gemini"
	// Codex is Codex van OpenAI.
	Codex = "codex"
)

// ErrUnknown betekent dat er geen agent met dat id is.
var ErrUnknown = errors.New("agentcli: unknown agent")

// Start is wat een agent bij het starten meekrijgt.
type Start struct {
	// CLI is het id van de agent; leeg is Claude.
	CLI string
	// Task is de eerste opdracht (leeg: zonder). Hij gaat als één los argument mee, nooit via een shell.
	Task string
	// Model is een van CLI.Models (leeg: de standaard van de agent zelf). De aanroeper controleerde het al.
	Model string
	// Settings is een instellingenbestand voor de hooks (zie CLI.Hooks); leeg zonder.
	Settings string
}

// CLI is een terminal-agent.
type CLI interface {
	// ID is het id, zoals in Start.CLI.
	ID() string
	// Name is de naam voor de gebruiker, zoals "Claude Code".
	Name() string
	// Program is de naam van het programma op het PATH, zoals "claude".
	Program() string
	// Models zijn de modellen om uit te kiezen, de bekendste eerst.
	Models() []string
	// ValidModel zegt of model als argument mee mag (leeg mag altijd: de standaard van de agent). Nooit iets dat de agent
	// als optie kan lezen.
	ValidModel(model string) bool
	// Hooks zegt of de agent met hooks meldt wat hij doet (Start.Settings); zonder valt de app terug op de echo.
	Hooks() bool
	// Args zijn de argumenten voor start, zonder het programma zelf. Zonder opdracht, model en hooks: nil.
	Args(start Start) []string
}

// clis zijn de bekende agents, in de volgorde van All.
var clis = []CLI{claudeCode{}, mistralVibe{}, geminiCLI{}, openAICodex{}}

// modelName is de vorm van een modelnaam voor een agent waarvan de aanbieder de lijst bijwerkt: begint met een letter of
// cijfer, dus nooit als optie te lezen, zonder spaties of tekens die een shell iets zeggen.
var modelName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,79}$`)

// validName: leeg (de standaard van de agent) of een modelnaam.
func validName(model string) bool {
	return model == "" || modelName.MatchString(model)
}

// Lookup geeft de agent met id; leeg is Claude Code.
func Lookup(id string) (CLI, error) {
	if id == "" {
		id = Claude
	}

	index := slices.IndexFunc(clis, func(cli CLI) bool { return cli.ID() == id })
	if index < 0 {
		return nil, ErrUnknown
	}

	return clis[index], nil
}

// All zijn alle bekende agents.
func All() []CLI {
	return slices.Clone(clis)
}
