package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestAnswerGivesTheAgentItsQuestionAndTheAnswer(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	w.statuses.set(one, AgentWaiting, "RFC 9457 or { error }?", "RFC 9457", "Keep { error }")

	got, err := w.service.Answer(ctx, w.root, one, "  RFC 9457\r\nwith an error field for one release  ")
	if err != nil {
		t.Fatal(err)
	}
	// Geen Claude Code in een terminal van de app: alleen de tekst, voor het klembord.
	if got.Sent || got.Terminal != "" {
		t.Errorf("zonder terminal: %+v", got)
	}
	want := "You asked: RFC 9457 or { error }?\nThe user answered:\nRFC 9457\nwith an error field for one release\n\nContinue with the task with this answer."
	if got.Prompt != want {
		t.Errorf("Prompt = %q", got.Prompt)
	}
	// Niet verstuurd: de agent wacht nog, tot hij zelf iets anders meldt.
	if status, _ := w.statuses.get(one); status.State != AgentWaiting {
		t.Errorf("status = %+v", status)
	}
}

func TestAnswerWithoutAQuestionAndForAWorktreeThatIsNotThere(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	got, err := w.service.Answer(ctx, w.root, one, "Go on")
	if err != nil || got.Prompt != "The user answered:\nGo on\n\nContinue with the task with this answer." {
		t.Errorf("Answer = %+v, %v", got, err)
	}

	if _, err := w.service.Answer(ctx, w.root, t.TempDir(), "Go on"); err == nil {
		t.Error("een map buiten de repository: geen fout")
	}
}

func TestAnswerRefusesWhatIsNoAnswer(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	for _, answer := range []string{"", "   ", "a\x1b[31mb", strings.Repeat("a", MaxAgentAnswer+1)} {
		if _, err := w.service.Answer(ctx, w.root, one, answer); !isCode(err, CodeInvalidArgument) {
			t.Errorf("Answer(%.20q) = %v", answer, err)
		}
	}
}

func TestReportKeepsTheOptionsOfAQuestion(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	reporter := NewAgentReporter(w.workspace, w.statuses)

	if _, err := reporter.Report(ctx, one, AgentWaiting, "Which one?", " RFC 9457 ", "Keep { error }", "RFC 9457", ""); err != nil {
		t.Fatal(err)
	}
	if status, _ := w.statuses.get(one); !slices.Equal(status.Options, []string{"RFC 9457", "Keep { error }"}) {
		t.Errorf("Options = %q", status.Options)
	}

	// Zonder opties een lege lijst, geen nil: de frontend leest de lengte.
	if _, err := reporter.Report(ctx, one, AgentDone, ""); err != nil {
		t.Fatal(err)
	}
	if status, _ := w.statuses.get(one); status.Options == nil || len(status.Options) != 0 {
		t.Errorf("Options na done = %#v", status.Options)
	}

	for name, options := range map[string][]string{
		"bij working": {"A"},
		"te veel":     {"1", "2", "3", "4", "5"},
		"te lang":     {strings.Repeat("a", MaxAgentOption+1)},
		"twee regels": {"a\nb"},
		"stuurtekens": {"a\x07"},
	} {
		state := AgentWaiting
		if name == "bij working" {
			state = AgentWorking
		}
		if _, err := reporter.Report(ctx, one, state, "x", options...); !isCode(err, CodeInvalidArgument) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// isCode meldt of err een *Error met de gegeven code is, zonder de test te stoppen.
func isCode(err error, code string) bool {
	var serviceErr *Error

	return errors.As(err, &serviceErr) && serviceErr.Code == code
}

func TestReportKeepsThePlanOfTheAgent(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	reporter := NewAgentReporter(w.workspace, w.statuses)
	plan := []string{"Read the handler", " Add the limiter ", "", "Write tests"}

	if _, err := reporter.ReportPlan(ctx, one, AgentWorking, "Starting", nil, plan, 1); err != nil {
		t.Fatal(err)
	}
	status, _ := w.statuses.get(one)
	if !slices.Equal(status.Plan, []string{"Read the handler", "Add the limiter", "Write tests"}) || status.Step != 1 {
		t.Errorf("Plan = %q, Step = %d", status.Plan, status.Step)
	}

	// Een melding zonder plan houdt het plan, en zet de stap erbij.
	if _, err := reporter.ReportPlan(ctx, one, AgentWaiting, "Which limiter?", []string{"Token bucket"}, nil, 2); err != nil {
		t.Fatal(err)
	}
	status, _ = w.statuses.get(one)
	if len(status.Plan) != 3 || status.Step != 2 {
		t.Errorf("na de vraag: Plan = %q, Step = %d", status.Plan, status.Step)
	}

	// Report (de oude aanroep) laat het plan staan en zegt niets over de stap.
	if _, err := reporter.Report(ctx, one, AgentWorking, "Continuing"); err != nil {
		t.Fatal(err)
	}
	status, _ = w.statuses.get(one)
	if len(status.Plan) != 3 || status.Step != 0 {
		t.Errorf("na Report: Plan = %q, Step = %d", status.Plan, status.Step)
	}

	// Een lege lijst haalt het plan weg; zonder plan is het een lege lijst, geen nil.
	if _, err := reporter.ReportPlan(ctx, one, AgentWorking, "New plan follows", nil, []string{}, 0); err != nil {
		t.Fatal(err)
	}
	if status, _ = w.statuses.get(one); status.Plan == nil || len(status.Plan) != 0 {
		t.Errorf("na een lege lijst: Plan = %#v", status.Plan)
	}
}

func TestReportRefusesAnInvalidPlan(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")
	reporter := NewAgentReporter(w.workspace, w.statuses)

	for name, call := range map[string]struct {
		plan []string
		step int
	}{
		"te veel stappen":  {plan: make([]string, MaxAgentPlanSteps+1), step: 0},
		"te lange stap":    {plan: []string{strings.Repeat("a", MaxAgentPlanStep+1)}},
		"twee regels":      {plan: []string{"a\nb"}},
		"stap te hoog":     {plan: []string{"a", "b"}, step: 3},
		"stap negatief":    {plan: []string{"a"}, step: -1},
		"stap zonder plan": {step: 2},
	} {
		if name == "te veel stappen" {
			for i := range call.plan {
				call.plan[i] = "stap"
			}
		}
		if _, err := reporter.ReportPlan(ctx, one, AgentWorking, "", nil, call.plan, call.step); !isCode(err, CodeInvalidArgument) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
