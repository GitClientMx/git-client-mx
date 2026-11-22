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
