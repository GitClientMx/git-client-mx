package services

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Zo controleer je het zelf (98): een agent geeft bij done een paar stappen in gewone taal waarmee de
// gebruiker het werk uitprobeert (report_status met checks). Een afgekeurde stap gaat met de
// opmerking van de gebruiker terug, zoals een antwoord op een vraag (zie Answer).

const (
	// MaxAgentChecks is het hoogste aantal controlestappen.
	MaxAgentChecks = 8
	// MaxAgentCheck is de langste stap in tekens.
	MaxAgentCheck = 200
)

// FailedCheck is een stap die de gebruiker afkeurde, met zijn opmerking (mag leeg zijn).
type FailedCheck struct {
	Step string `json:"step"`
	Note string `json:"note"`
}

// CleanChecks controleert de stappen van een agent: elk één regel. Lege vallen weg.
func (r *AgentReporter) CleanChecks(checks []string) ([]string, error) {
	clean := make([]string, 0, len(checks))
	for _, check := range checks {
		check = strings.TrimSpace(check)
		if check == "" || slices.Contains(clean, check) {
			continue
		}
		if !utf8.ValidString(check) || utf8.RuneCountInString(check) > MaxAgentCheck || strings.IndexFunc(check, unicode.IsControl) >= 0 {
			return nil, invalidArgument("each check must be a single line of at most 200 characters")
		}
		clean = append(clean, check)
	}
	if len(clean) > MaxAgentChecks {
		return nil, invalidArgument("at most 8 checks")
	}

	return clean, nil
}

// SetChecks bewaart de stappen (uit CleanChecks) bij de melding van de worktree op path, die
// ReportPlan teruggaf.
func (r *AgentReporter) SetChecks(path string, checks []string) {
	r.statuses.setChecks(path, checks)
}

func (s *AgentStatuses) setChecks(path string, checks []string) {
	s.mu.Lock()
	status, ok := s.byPath[pathKey(path)]
	if ok {
		status.Checks = slices.Clone(checks)
		s.byPath[pathKey(path)] = status
	}
	s.mu.Unlock()

	if ok {
		s.changed(path)
	}
}

// SendChecks geeft de agent in de worktree op path de stappen die niet klopten.
func (s *WorktreeService) SendChecks(ctx context.Context, root, path string, failed []FailedCheck) (FeedbackDelivery, error) {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return FeedbackDelivery{}, err
	}
	var known []string
	if s.statuses != nil {
		status, _ := s.statuses.get(wt.Path)
		known = status.Checks
	}
	if len(failed) == 0 {
		return FeedbackDelivery{}, invalidArgument("there is no failed step to send")
	}
	for i := range failed {
		// Alleen stappen die de agent zelf meldde: de tekst gaat ongewijzigd terug.
		if !slices.Contains(known, failed[i].Step) {
			return FeedbackDelivery{}, invalidArgument("this is not a step of the agent; it may have reported new steps")
		}
		if strings.TrimSpace(failed[i].Note) == "" {
			failed[i].Note = ""

			continue
		}
		if failed[i].Note, err = validAnswer(failed[i].Note); err != nil {
			return FeedbackDelivery{}, err
		}
	}

	delivery := FeedbackDelivery{Prompt: checksPrompt(failed, "")}
	if s.terminals == nil {
		return delivery, nil
	}

	id := feedbackID()
	terminal, sent := s.terminals.submit(wt.Path, checksPrompt(failed, id), "checks "+id)
	delivery.Terminal, delivery.Sent = terminal.ID, sent
	if sent && s.statuses != nil {
		s.statuses.set(wt.Path, AgentWorking, "Got the failed checks")
	}

	return delivery, nil
}

// checksPrompt is de tekst voor de agent; met id herkent de terminal de echo.
func checksPrompt(failed []FailedCheck, id string) string {
	var b strings.Builder
	b.WriteString("The user tried your work by hand. These checks failed:\n")
	for i, check := range failed {
		b.WriteString("\n" + strconv.Itoa(i+1) + ". " + check.Step + "\n")
		if check.Note != "" {
			b.WriteString("The user saw: " + check.Note + "\n")
		}
	}
	b.WriteString("\nFix this, and report done again with the checks to try.")
	if id != "" {
		b.WriteString(" (checks " + id + ")")
	}

	return b.String()
}
