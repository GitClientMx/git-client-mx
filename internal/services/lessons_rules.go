package services

import (
	"context"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Meten of een regel werkt (agent-setup, stap 9 van de infographic: elke fout wordt een nieuwe rij, elke wijziging wordt gemeten).
// Voegt de gebruiker regels uit een voorstel toe aan CLAUDE.md, dan legt de frontend ze hier vast (Adopt): de tekst, het moment en
// de patronen die hun bronnen gemeen hadden. Daarna telt de app per regel hoeveel gebeurtenissen met die patronen er vóór en na
// dat moment kwamen. Een regel die de leerlus niet voorstelde, of met de hand is geschreven, is niet meetbaar: de app weet dan
// niet welk patroon erbij hoort, en raadt dat niet uit de tekst.

const (
	// RuleEarly zegt dat de regel nog geen MinRuleAge in CLAUDE.md staat; er valt nog niets over te zeggen.
	RuleEarly = "early"
	// RuleQuiet zegt dat het patroon niet meer terugkwam sinds de regel erin staat.
	RuleQuiet = "quiet"
	// RuleRecurring zegt dat het patroon ook na de regel nog terugkwam.
	RuleRecurring = "recurring"
	// RuleUnmeasured zegt dat de bronnen van de regel geen patroon gemeen hadden, dus er is niets om te tellen.
	RuleUnmeasured = "unmeasured"

	// MinRuleAge is hoe lang een regel in CLAUDE.md moet staan voordat de app een oordeel geeft: eerder kan een rustig patroon
	// gewoon betekenen dat er nog geen agent aan toe kwam.
	MinRuleAge = 7 * 24 * time.Hour
	// MaxAdoptedRules is hoeveel regels een repository houdt; de oudste vallen weg.
	MaxAdoptedRules = 100
	// MaxAdoptedRule is hoe lang de tekst van een regel mag zijn.
	MaxAdoptedRule = 300
)

// AdoptedRule is een regel zoals de frontend hem bij het toevoegen meldt: de tekst en de bronnen uit het voorstel.
type AdoptedRule struct {
	Rule    string   `json:"rule"`
	Sources []string `json:"sources"`
}

// RuleEffect is wat de app van één toegevoegde regel meet.
type RuleEffect struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	Rule string    `json:"rule"`
	// Patterns zijn de sleutels ("smell:<soort>" of "file:<pad>") waarop geteld wordt; leeg als de regel niet meetbaar is.
	Patterns []string `json:"patterns"`
	// Before telt de gebeurtenissen met een van die patronen vóór het toevoegen (de bronnen horen erbij), After de gebeurtenissen erna.
	Before int `json:"before"`
	After  int `json:"after"`
	// Verdict is een van RuleEarly, RuleQuiet, RuleRecurring en RuleUnmeasured.
	Verdict string `json:"verdict"`
}

// Adopt legt vast dat de gebruiker rules aan CLAUDE.md van de repository in root toevoegde. De patronen komen uit de bronnen: wat
// minstens twee ervan gemeen hebben (dezelfde regel als voor een kandidaat in LessonsOf). Een regel die er al staat (zelfde tekst,
// hoofdletters tellen niet) wordt niet dubbel bewaard: de eerste telling blijft de maatstaf.
func (s *LessonService) Adopt(ctx context.Context, root string, rules []AdoptedRule) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	events, err := s.store.LessonEvents(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	adopted, err := s.store.AdoptedRules(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	now := time.Now().UTC()
	changed := false
	for _, rule := range rules {
		text := textutil.Cut(strings.Join(strings.Fields(rule.Rule), " "), MaxAdoptedRule)
		if text == "" || adoptedHas(adopted, text) {
			continue
		}

		adopted = append(adopted, settings.AdoptedRule{
			ID:       lessonID(),
			At:       now,
			Rule:     text,
			Sources:  slices.Clone(rule.Sources),
			Patterns: sharedPatterns(events, rule.Sources),
		})
		changed = true
	}
	if !changed {
		return nil
	}

	if len(adopted) > MaxAdoptedRules {
		adopted = adopted[len(adopted)-MaxAdoptedRules:]
	}
	if err := s.store.SetAdoptedRules(main, adopted); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// adoptedHas zegt of er al een regel met deze tekst is.
func adoptedHas(adopted []settings.AdoptedRule, text string) bool {
	return slices.ContainsFunc(adopted, func(a settings.AdoptedRule) bool { return strings.EqualFold(a.Rule, text) })
}

// sharedPatterns zijn de sleutels die minstens twee van de gebeurtenissen met een ID in sources gemeen hebben.
func sharedPatterns(events []settings.LessonEvent, sources []string) []string {
	var picked []settings.LessonEvent
	for _, event := range events {
		if slices.Contains(sources, event.ID) {
			picked = append(picked, event)
		}
	}

	patterns := []string{}
	for _, candidate := range LessonsOf(picked).Candidates {
		patterns = append(patterns, candidate.Key)
	}

	return patterns
}

// eventMatches zegt of event een van de patronen heeft. Een bestand telt alleen als de gebruiker erbij iets zei (LessonSpoke).
func eventMatches(event settings.LessonEvent, patterns []string) bool {
	for _, pattern := range patterns {
		kind, name, _ := strings.Cut(pattern, ":")

		switch {
		case kind == "smell" && slices.Contains(event.Smells, name):
			return true
		case kind == "file" && LessonSpoke(event) && slices.Contains(event.Files, name):
			return true
		}
	}

	return false
}

// RuleEffectsOf meet elke regel in adopted tegen events op het moment now: de nieuwste regel eerst.
func RuleEffectsOf(adopted []settings.AdoptedRule, events []settings.LessonEvent, now time.Time) []RuleEffect {
	effects := make([]RuleEffect, 0, len(adopted))

	for _, rule := range adopted {
		effect := RuleEffect{ID: rule.ID, At: rule.At, Rule: rule.Rule, Patterns: slices.Clone(rule.Patterns), Verdict: RuleUnmeasured}
		if effect.Patterns == nil {
			effect.Patterns = []string{}
		}

		for _, event := range events {
			switch {
			case !eventMatches(event, rule.Patterns):
			case event.At.Before(rule.At):
				effect.Before++
			default:
				effect.After++
			}
		}

		switch {
		case len(rule.Patterns) == 0:
		case now.Sub(rule.At) < MinRuleAge:
			effect.Verdict = RuleEarly
		case effect.After == 0:
			effect.Verdict = RuleQuiet
		default:
			effect.Verdict = RuleRecurring
		}

		effects = append(effects, effect)
	}
	slices.Reverse(effects)

	return effects
}
