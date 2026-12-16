package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Regels (het bord Rules): wat onder RulesHeading in CLAUDE.md staat. De app leest dat bestand, en onthoudt van elke
// regel die de gebruiker via de app toevoegde wanneer dat was en uit welke notitie hij kwam. Een notitie waar een regel
// uit kwam, staat niet meer op het bord.

const (
	// RulesFile is het bestand met de regels.
	RulesFile = "CLAUDE.md"
	// RulesHeading is de kop waaronder de regels uit de app staan.
	RulesHeading = "## Rules from rejected agent work"
	// MaxAdoptedRules is hoeveel toegevoegde regels een repository onthoudt; de oudste vallen weg.
	MaxAdoptedRules = 100
	// MaxAdoptedRule is hoe lang een regel mag zijn.
	MaxAdoptedRule = 300
)

// Rule is één regel in CLAUDE.md.
type Rule struct {
	Text string `json:"text"`
	// Added is wanneer de gebruiker hem via de app toevoegde; nul voor een regel die er anders in kwam of daarna veranderde.
	Added time.Time `json:"added"`
}

// RulesSection geeft de regel in lines waarvóór nieuwe regels horen: na de laatste niet-lege regel onder RulesHeading.
// start is de regel van de kop; zonder die kop is start -1 en at het eind van het bestand.
func RulesSection(lines []string) (start, at int) {
	start = slices.IndexFunc(lines, func(line string) bool { return strings.TrimSpace(line) == RulesHeading })
	if start < 0 {
		return -1, len(lines)
	}

	at = start + 1
	for i := start + 1; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "# ") || strings.HasPrefix(lines[i], "## ") {
			break
		}
		if strings.TrimSpace(lines[i]) != "" {
			at = i + 1
		}
	}

	return start, at
}

// OneRule maakt van text één regel zoals hij in CLAUDE.md komt: zonder opsommingsteken en op één regel.
func OneRule(text string) string {
	return strings.Join(strings.Fields(strings.TrimPrefix(strings.TrimSpace(text), "- ")), " ")
}

// rulesOf zijn de regels onder RulesHeading in content, met wanneer ze volgens adopted zijn toegevoegd.
func rulesOf(content string, adopted []settings.AdoptedRule) []Rule {
	rules := []Rule{}
	lines := strings.Split(content, "\n")
	start, end := RulesSection(lines)
	if start < 0 {
		return rules
	}

	for _, line := range lines[start+1 : end] {
		text, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
		if !ok {
			continue
		}

		rule := Rule{Text: text}
		if i := slices.IndexFunc(adopted, func(a settings.AdoptedRule) bool { return strings.EqualFold(a.Rule, text) }); i >= 0 {
			rule.Added = adopted[i].At
		}
		rules = append(rules, rule)
	}

	return rules
}

// readRules leest de regels uit CLAUDE.md in root; zonder bestand zijn het er geen.
func readRules(root string, adopted []settings.AdoptedRule) []Rule {
	content, err := os.ReadFile(filepath.Join(root, RulesFile))
	if err != nil {
		content = nil
	}

	return rulesOf(string(content), adopted)
}

// openNotes zijn de gebeurtenissen die op het bord staan (de nieuwste eerst, zoals events): met woorden van de gebruiker
// of de uitslag van een testronde, of een bestand buiten de opdracht, en nog niet tot een regel gemaakt. Een regel wijst
// zijn notitie aan met haar ID; een bestand buiten de opdracht heeft geen eigen woorden om op te vergelijken. Dezelfde
// woorden bij een andere gebeurtenis gaan mee: daar is die regel ook het antwoord op.
func openNotes(events []settings.LessonEvent, adopted []settings.AdoptedRule) []settings.LessonEvent {
	return slices.DeleteFunc(slices.Clone(events), func(e settings.LessonEvent) bool {
		if e.Note == "" && e.Kind != LessonScope {
			return true
		}

		return slices.ContainsFunc(adopted, func(a settings.AdoptedRule) bool {
			return (a.Event != "" && a.Event == e.ID) || (e.Note != "" && a.Note == e.Note)
		})
	})
}

// lessonNote is de tekst van een notitie zoals hij bewaard wordt.
func lessonNote(text string) string {
	return textutil.Cut(strings.TrimSpace(text), MaxLessonNote)
}

// Adopt legt vast dat de gebruiker rule aan CLAUDE.md van de repository in root toevoegde, en uit welke notitie: note is
// haar tekst en event haar ID (beide mogen leeg zijn: een regel zonder notitie). Een regel die er al staat (zelfde tekst,
// hoofdletters tellen niet) houdt zijn eerste moment.
func (s *LessonService) Adopt(ctx context.Context, root, rule, note, event string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}
	text := textutil.Cut(OneRule(rule), MaxAdoptedRule)
	if text == "" {
		return invalidArgument("write the rule")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	adopted, err := s.store.AdoptedRules(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if slices.ContainsFunc(adopted, func(a settings.AdoptedRule) bool { return strings.EqualFold(a.Rule, text) }) {
		return nil
	}

	adopted = append(adopted, settings.AdoptedRule{ID: lessonID(), At: time.Now().UTC(), Rule: text, Note: lessonNote(note), Event: event})
	if len(adopted) > MaxAdoptedRules {
		adopted = adopted[len(adopted)-MaxAdoptedRules:]
	}
	if err := s.store.SetAdoptedRules(main, adopted); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}
