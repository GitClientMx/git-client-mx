package services

import (
	"context"
	"regexp"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
)

// Config met herkomst (Config…): alle instellingen die voor deze repository gelden, met per regel de scope (system,
// global, local, worktree, command) en het bestand. Alleen lezen; bewerken blijft in git zelf of in de terminal.
// Geheimen komen er niet uit: een wachtwoord in een URL en een sleutel die naar een geheim klinkt gaan door
// internal/redact, zodat een screenshot of een log niets lekt.

// ConfigValueHidden staat op de plek van een waarde die de app niet toont.
const ConfigValueHidden = redact.Marker

// ConfigLine is een instelling met haar herkomst.
type ConfigLine struct {
	// Key zoals git hem geeft (sectie en naam in kleine letters).
	Key string `json:"key"`
	// Value is de waarde met geheimen weggepoetst; leeg als de sleutel geen waarde heeft (HasValue is dan onwaar).
	Value    string `json:"value"`
	HasValue bool   `json:"hasValue"`
	// Hidden: de waarde klinkt als een geheim en is niet getoond.
	Hidden bool `json:"hidden"`
	// Scope is system, global, local, worktree of command.
	Scope string `json:"scope"`
	// File is het configbestand; leeg bij de opdrachtregel.
	File string `json:"file"`
	// Origin is de herkomst zoals git hem geeft ("file:…", "command line:", "blob:…").
	Origin string `json:"origin"`
	// Risky: de waarde kan een programma starten (core.editor, credential.helper, een alias). Voor het label in de lijst.
	Risky bool `json:"risky"`
	// Overridden: een latere regel met dezelfde sleutel wint, dus deze waarde geldt niet (alleen bij sleutels die één
	// waarde hebben; een sleutel als remote.origin.fetch mag er meer hebben en wordt nooit overschreven genoemd).
	Overridden bool `json:"overridden"`
}

// ConfigReport is de hele lijst.
type ConfigReport struct {
	Lines []ConfigLine `json:"lines"`
}

// ConfigService toont de config van een repository.
type ConfigService struct {
	workspace *Workspace
}

// NewConfigService maakt een ConfigService.
func NewConfigService(workspace *Workspace) *ConfigService {
	return &ConfigService{workspace: workspace}
}

// secretConfigKey zegt of een sleutel naar een geheim klinkt: de waarde gaat dan niet naar de frontend.
var secretConfigKey = regexp.MustCompile(`(?i)(password|passwd|passphrase|secret|token|extraheader|apikey|api-key|authorization)`)

// multiValued zijn de sleutels die in git meer dan één waarde mogen hebben; een latere regel overschrijft er niets.
func multiValued(key string) bool {
	last := key[strings.LastIndex(key, ".")+1:]

	switch last {
	case "fetch", "push", "pushurl", "url", "insteadof", "pushinsteadof", "path", "helper", "gitproxy", "hookspath", "exclude",
		"include", "includeif", "directory", "mergeoptions", "proxy", "extraheader", "sparsecheckout":
		return true
	}

	return strings.HasPrefix(key, "include.") || strings.HasPrefix(key, "includeif.")
}

// List geeft de config van de repository op root, in de volgorde van git: wat later komt, wint.
func (s *ConfigService) List(ctx context.Context, root string) (ConfigReport, error) {
	if err := s.workspace.require(root); err != nil {
		return ConfigReport{}, err
	}

	settings, err := s.workspace.git.ConfigSettings(ctx, root)
	if err != nil {
		return ConfigReport{}, toError(err)
	}

	lines := make([]ConfigLine, 0, len(settings))
	last := map[string]int{}
	for i, setting := range settings {
		line := ConfigLine{
			Key:      setting.Key,
			HasValue: setting.HasValue,
			Scope:    setting.Scope,
			File:     setting.File(),
			Origin:   redact.Secrets(setting.Origin),
			Risky:    git.IsRiskyConfigKey(setting.Key),
		}
		if line.File != "" {
			line.File = redact.Secrets(line.File)
		}

		switch {
		case !setting.HasValue:
		case secretConfigKey.MatchString(setting.Key):
			line.Value, line.Hidden = ConfigValueHidden, true
		default:
			// Een URL met een wachtwoord of token, en een waarde die er zelf als een geheim uitziet.
			line.Value = redact.Secrets(setting.Value)
			line.Hidden = line.Value != setting.Value
		}

		lines = append(lines, line)
		if !multiValued(setting.Key) {
			if previous, ok := last[setting.Key]; ok {
				lines[previous].Overridden = true
			}
			last[setting.Key] = i
		}
	}

	return ConfigReport{Lines: lines}, nil
}
