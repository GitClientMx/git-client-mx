package services

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Labels per opdracht (docs/ONTWIKKELEN.md, 64): de gebruiker geeft een opdracht een soort taak
// (refactor, test, UI, migration, bugfix, docs, ...) en de bibliotheek telt per label hoe het ervan
// afliep, per model waar dat bekend is. Dat is tellen en tonen: geen Claude, geen automatisch
// raden, en onder MinPromptSample afgeronde opdrachten zegt het overzicht "te weinig gegevens".

// MaxPromptLabel is hoe lang een label mag zijn, in tekens.
const MaxPromptLabel = 30

// PromptLabelModel telt de afgeronde opdrachten van een label voor één model.
type PromptLabelModel struct {
	Model string `json:"model"`
	// Finished zijn de afgeronde opdrachten (gemerged of afgewezen), Clean de gemergede zonder
	// herstelronde. Enough zegt of Finished de drempel haalt.
	Finished int  `json:"finished"`
	Clean    int  `json:"clean"`
	Enough   bool `json:"enough"`
}

// PromptLabel is het overzicht van één label.
type PromptLabel struct {
	Label string `json:"label"`
	// Total is het aantal opdrachten met dit label, ook de open.
	Total    int `json:"total"`
	Open     int `json:"open"`
	Clean    int `json:"clean"`
	Repaired int `json:"repaired"`
	Rejected int `json:"rejected"`
	// Outside zijn de opdrachten die buiten de wachtrij landden (aantal herstelrondes onbekend).
	Outside  int `json:"outside"`
	Finished int `json:"finished"`
	// Enough zegt of Finished de drempel van de repository haalt (standaard MinPromptSample); zo niet, dan zijn de aantallen te klein.
	Enough bool `json:"enough"`
	// Models zijn de modellen die bij dit label bekend zijn, de meest gebruikte eerst. Opdrachten
	// zonder bekend model tellen wel in het label maar staan hier niet.
	Models []PromptLabelModel `json:"models"`
}

// PromptSuggestion is de suggestie bij New agent voor een label: het model waarmee de meeste
// opdrachten zonder herstelronde landden, mits er genoeg gegevens zijn. Het is een telling, nooit een
// voorschrift: de aanroeper toont altijd Clean en Finished erbij.
type PromptSuggestion struct {
	Label    string `json:"label"`
	Model    string `json:"model"`
	Clean    int    `json:"clean"`
	Finished int    `json:"finished"`
}

// NormalizeLabel maakt van wat de gebruiker typde een label: zonder overtollige witruimte, in kleine
// letters, door redact.Secrets en ingekort. Zo vallen "Refactor" en "refactor " samen.
func NormalizeLabel(label string) string {
	label = strings.ToLower(strings.Join(strings.Fields(label), " "))

	return strings.TrimSpace(textutil.Cut(redact.Secrets(label), MaxPromptLabel))
}

// SetLabel geeft de opdracht met id een ander label; een leeg label haalt het weg.
func (s *PromptService) SetLabel(ctx context.Context, root, id, label string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}
	label = NormalizeLabel(label)

	return s.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) {
		i := slices.IndexFunc(records, func(r settings.PromptRecord) bool { return r.ID == id })
		if i < 0 {
			return nil, &Error{Code: CodeNotFound, Detail: id}
		}
		records[i].Label = label

		return records, nil
	})
}

// labelsOf telt de opdrachten per label, en geeft de suggesties voor de labels die er genoeg
// gegevens voor hebben. Opdrachten zonder label doen niet mee.
func labelsOf(records []settings.PromptRecord, minSample int) ([]PromptLabel, []PromptSuggestion) {
	byLabel := map[string]*PromptLabel{}
	byModel := map[string]map[string]*PromptLabelModel{}

	for _, r := range records {
		if r.Label == "" {
			continue
		}
		l := byLabel[r.Label]
		if l == nil {
			l = &PromptLabel{Label: r.Label}
			byLabel[r.Label] = l
			byModel[r.Label] = map[string]*PromptLabelModel{}
		}
		l.Total++

		clean := r.Outcome == PromptMerged && r.Rounds == 0 && !r.Outside
		switch {
		case r.Outcome == PromptRejected:
			l.Rejected++
		case r.Outcome == PromptMerged && r.Outside:
			l.Outside++
		case clean:
			l.Clean++
		case r.Outcome == PromptMerged:
			l.Repaired++
		default:
			l.Open++
		}

		if r.Model == "" || r.Outcome == PromptOpen {
			continue
		}
		m := byModel[r.Label][r.Model]
		if m == nil {
			m = &PromptLabelModel{Model: r.Model}
			byModel[r.Label][r.Model] = m
		}
		m.Finished++
		if clean {
			m.Clean++
		}
	}

	labels := make([]PromptLabel, 0, len(byLabel))
	var suggestions []PromptSuggestion
	for name, l := range byLabel {
		l.Finished = l.Clean + l.Repaired + l.Rejected + l.Outside
		l.Enough = l.Finished >= minSample
		l.Models = []PromptLabelModel{}
		for _, m := range byModel[name] {
			m.Enough = m.Finished >= minSample
			l.Models = append(l.Models, *m)
		}
		slices.SortFunc(l.Models, func(a, b PromptLabelModel) int {
			return cmp.Or(cmp.Compare(b.Finished, a.Finished), strings.Compare(a.Model, b.Model))
		})
		if s, ok := suggest(*l); ok {
			suggestions = append(suggestions, s)
		}
		labels = append(labels, *l)
	}

	slices.SortFunc(labels, func(a, b PromptLabel) int {
		return cmp.Or(cmp.Compare(b.Total, a.Total), strings.Compare(a.Label, b.Label))
	})
	slices.SortFunc(suggestions, func(a, b PromptSuggestion) int { return strings.Compare(a.Label, b.Label) })

	return labels, suggestions
}

// suggest kiest uit de modellen van het label die de drempel halen het model met het hoogste
// aandeel zonder herstelronde (bij gelijk: de meeste afgeronde opdrachten, dan de naam). Zonder zo'n
// model, of als het geen enkele opdracht zonder herstelronde heeft, is er geen suggestie.
func suggest(l PromptLabel) (PromptSuggestion, bool) {
	var best *PromptLabelModel
	for i := range l.Models {
		m := &l.Models[i]
		if !m.Enough || m.Clean == 0 {
			continue
		}
		// Breuken vergelijken zonder te delen: m.Clean/m.Finished tegenover best.Clean/best.Finished.
		if best == nil || m.Clean*best.Finished > best.Clean*m.Finished {
			best = m
		}
	}
	if !l.Enough || best == nil {
		return PromptSuggestion{}, false
	}

	return PromptSuggestion{Label: l.Label, Model: best.Model, Clean: best.Clean, Finished: best.Finished}, true
}
