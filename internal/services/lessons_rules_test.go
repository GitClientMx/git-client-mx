package services

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// ruleDay is het moment waarop de regels in deze tests aan CLAUDE.md werden toegevoegd.
var ruleDay = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// eventAt is een afwijzing met woorden, op moment at.
func eventAt(id string, at time.Time, smells []string, files ...string) settings.LessonEvent {
	event := lessonEvent(id, smells, files...)
	event.At = at

	return event
}

func TestRuleEffectsOfCountsBeforeAndAfter(t *testing.T) {
	t.Parallel()

	events := []settings.LessonEvent{
		eventAt("1", ruleDay.Add(-72*time.Hour), []string{"skipped-test"}),
		eventAt("2", ruleDay.Add(-48*time.Hour), []string{"skipped-test"}, "a.go"),
		eventAt("3", ruleDay.Add(-24*time.Hour), []string{"skipped-test", "suppressed"}),
		eventAt("4", ruleDay.Add(24*time.Hour), []string{"skipped-test"}),
		eventAt("5", ruleDay.Add(48*time.Hour), []string{"suppressed"}),
	}
	adopted := []settings.AdoptedRule{{ID: "r", At: ruleDay, Rule: "Fix tests.", Patterns: []string{"smell:skipped-test"}}}

	got := RuleEffectsOf(adopted, events, ruleDay.Add(30*24*time.Hour))[0]

	if got.Before != 3 || got.After != 1 || got.Verdict != RuleRecurring {
		t.Errorf("effect = %+v, wil 3 vóór, 1 erna en recurring", got)
	}
}

func TestRuleEffectsOfVerdicts(t *testing.T) {
	t.Parallel()

	before := []settings.LessonEvent{eventAt("1", ruleDay.Add(-time.Hour), []string{"suppressed"})}
	rule := settings.AdoptedRule{ID: "r", At: ruleDay, Rule: "Fix, do not silence.", Patterns: []string{"smell:suppressed"}}

	for name, test := range map[string]struct {
		rule   settings.AdoptedRule
		events []settings.LessonEvent
		now    time.Time
		want   string
	}{
		"nog geen week":            {rule, before, ruleDay.Add(MinRuleAge - time.Minute), RuleEarly},
		"precies een week, rustig": {rule, before, ruleDay.Add(MinRuleAge), RuleQuiet},
		"terug na de regel": {
			rule, append(slices.Clone(before), eventAt("2", ruleDay.Add(time.Hour), []string{"suppressed"})), ruleDay.Add(MinRuleAge), RuleRecurring,
		},
		"zonder patroon": {settings.AdoptedRule{ID: "r", At: ruleDay, Rule: "By hand."}, before, ruleDay.Add(MinRuleAge), RuleUnmeasured},
	} {
		got := RuleEffectsOf([]settings.AdoptedRule{test.rule}, test.events, test.now)[0]
		if got.Verdict != test.want {
			t.Errorf("%s: oordeel = %q, wil %q", name, got.Verdict, test.want)
		}
		if got.Patterns == nil {
			t.Errorf("%s: Patterns hoort een lege lijst te zijn, geen nil", name)
		}
	}
}

func TestRuleEffectsOfCountsFilesOnlyWhereTheUserSaidSomething(t *testing.T) {
	t.Parallel()

	silent := settings.LessonEvent{ID: "s", Kind: LessonSmell, At: ruleDay.Add(time.Hour), Files: []string{"go.sum"}}
	spoke := eventAt("w", ruleDay.Add(2*time.Hour), nil, "go.sum")
	adopted := []settings.AdoptedRule{{ID: "r", At: ruleDay, Rule: "Leave go.sum alone.", Patterns: []string{"file:go.sum"}}}

	got := RuleEffectsOf(adopted, []settings.LessonEvent{silent, spoke}, ruleDay.Add(MinRuleAge))[0]

	if got.After != 1 {
		t.Errorf("na = %d, wil 1: een woordloze merge zegt niets over het bestand", got.After)
	}
}

func TestRuleEffectsOfPutsTheNewestRuleFirst(t *testing.T) {
	t.Parallel()

	adopted := []settings.AdoptedRule{{ID: "old", At: ruleDay, Rule: "A."}, {ID: "new", At: ruleDay.Add(time.Hour), Rule: "B."}}

	got := RuleEffectsOf(adopted, nil, ruleDay)

	if len(got) != 2 || got[0].ID != "new" || adopted[0].ID != "old" {
		t.Errorf("volgorde = %v, invoer = %v", got, adopted)
	}
	if empty := RuleEffectsOf(nil, nil, ruleDay); empty == nil || len(empty) != 0 {
		t.Errorf("RuleEffectsOf(nil) = %#v, wil een lege lijst", empty)
	}
}

func TestAdoptKeepsThePatternsOfTheSources(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()

	for _, branch := range []string{"agent/one", "agent/two", "agent/three"} {
		if err := lessons.NoteScopeRejection(ctx, q.root, branch, []string{"go.sum"}, "Not this file"); err != nil {
			t.Fatal(err)
		}
	}
	events, err := lessons.Events(ctx, q.root)
	if err != nil || len(events) != 3 {
		t.Fatalf("events = %+v, %v", events, err)
	}
	sources := []string{events[0].ID, events[1].ID, events[2].ID}

	rules := []AdoptedRule{
		{Rule: "  Leave   go.sum alone.  ", Sources: sources},
		{Rule: "LEAVE GO.SUM ALONE.", Sources: sources},
		{Rule: "   ", Sources: sources},
		{Rule: "No pattern.", Sources: []string{"missing"}},
	}
	if err := lessons.Adopt(ctx, q.root, rules); err != nil {
		t.Fatal(err)
	}
	// Dezelfde regel nog eens toevoegen verandert de eerste telling niet.
	if err := lessons.Adopt(ctx, q.root, rules[:1]); err != nil {
		t.Fatal(err)
	}

	list, err := lessons.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Rules) != 2 {
		t.Fatalf("regels = %+v, wil er twee: de dubbele en de lege vallen weg", list.Rules)
	}

	measured, unmeasured := list.Rules[1], list.Rules[0]
	if measured.Rule != "Leave go.sum alone." || !slices.Equal(measured.Patterns, []string{"file:go.sum"}) || measured.Before != 3 || measured.After != 0 {
		t.Errorf("meetbare regel = %+v", measured)
	}
	if measured.Verdict != RuleEarly || unmeasured.Verdict != RuleUnmeasured || len(unmeasured.Patterns) != 0 {
		t.Errorf("oordelen = %q en %q", measured.Verdict, unmeasured.Verdict)
	}
}

func TestAdoptCapsTheStoreAndTheText(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	lessons := withLessons(q)
	ctx := context.Background()

	rules := make([]AdoptedRule, 0, MaxAdoptedRules+3)
	for i := range MaxAdoptedRules + 3 {
		rules = append(rules, AdoptedRule{Rule: strconv.Itoa(i) + strings.Repeat("é", MaxAdoptedRule+10)})
	}
	if err := lessons.Adopt(ctx, q.root, rules); err != nil {
		t.Fatal(err)
	}

	list, err := lessons.List(ctx, q.root)
	if err != nil || len(list.Rules) != MaxAdoptedRules {
		t.Fatalf("%d regels, %v", len(list.Rules), err)
	}
	// De nieuwste eerst; de drie oudste vielen weg.
	if !strings.HasPrefix(list.Rules[0].Rule, strconv.Itoa(MaxAdoptedRules+2)) || !strings.HasPrefix(list.Rules[len(list.Rules)-1].Rule, "3é") {
		t.Errorf("eerste = %.8q, laatste = %.8q", list.Rules[0].Rule, list.Rules[len(list.Rules)-1].Rule)
	}
	if n := len([]rune(list.Rules[0].Rule)); n != MaxAdoptedRule {
		t.Errorf("tekst is %d tekens, wil %d", n, MaxAdoptedRule)
	}
}
