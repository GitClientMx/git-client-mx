package assistant

import (
	"context"
	"errors"
	"time"

	"git-client-mx/internal/services"
)

// De bevestiging voor routes zonder eigen venster (roadmap 72). De review van de merge-wachtrij, het merge-bericht, de
// scope-check, het gesprek en de vragen aan de geschiedenis lopen niet vanuit een venster dat de gebruiker net opende:
// ze draaien op de achtergrond of vragen zelf door. Vraagt de repository om bevestiging vooraf, dan wacht de backend
// bij elk van die routes op de gebruiker: de app toont de Prompt (event "approval") in hetzelfde venster Show what is
// sent, en ResolveApproval brengt het besluit terug. Bij het gesprek en de vragen aan de geschiedenis gebeurt dat voor
// elke ronde, met alleen wat in die ronde nieuw naar Claude gaat.

// EventApproval vraagt de frontend om een Prompt te tonen; Event.Approval is de preview, Event.Text het id waarmee
// ResolveApproval antwoordt. EventApprovalEnd zegt dat er niet meer op gewacht wordt (afgebroken of verlopen).
const (
	EventApproval    = "approval"
	EventApprovalEnd = "approvalEnd"
)

// CodeDeclined betekent: de gebruiker verstuurde de tekst niet (Cancel, of er kwam geen antwoord).
const CodeDeclined = "assistant_declined"

// ErrDeclined is de fout van een route waarvan de gebruiker de preview niet verstuurde.
var ErrDeclined = errors.New("assistant: the user did not send this")

// approvalWait is hoe lang een route op een besluit wacht voordat hij niets verstuurt.
const approvalWait = 15 * time.Minute

// approvalDecision is het besluit van de gebruiker over een preview.
type approvalDecision struct {
	excluded []string
	send     bool
}

// approve legt prompt voor aan de gebruiker als de repository om bevestiging vraagt, en geeft de doorgestreepte onderdelen.
// Zonder bevestiging geeft het nil, nil: de tekst gaat dan direct. Is er niemand om te vragen (geen Emit), dan is de
// fout CodeConfirmRequired, zodat de instelling nooit omzeild wordt. Een besluit om niet te versturen of een
// afgebroken context geeft ErrDeclined of de fout van de context.
func (s *Service) approve(ctx context.Context, root, conversation string, prompt Prompt) ([]string, error) {
	if !s.confirmSetting(root) {
		return nil, nil
	}

	if s.options.Emit == nil {
		return nil, &services.Error{Code: CodeConfirmRequired, Detail: prompt.Label}
	}

	id := newID()
	prompt.ID = id
	if prompt.Provider == "" {
		prompt.Provider = ProviderClaude
	}
	if prompt.Destination == "" && prompt.Provider == ProviderClaude {
		prompt.Destination = "api.anthropic.com"
	}

	answer := make(chan approvalDecision, 1)

	s.mu.Lock()
	if s.approvals == nil {
		s.approvals = map[string]chan approvalDecision{}
	}
	s.approvals[id] = answer
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.approvals, id)
		s.mu.Unlock()
	}()

	s.options.Emit(Event{Conversation: conversation, Type: EventApproval, Text: id, Approval: &PromptPreview{Prompt: prompt, Confirm: true}})

	timer := time.NewTimer(approvalWait)
	defer timer.Stop()

	select {
	case decision := <-answer:
		if !decision.send {
			return nil, ErrDeclined
		}

		return decision.excluded, nil
	case <-ctx.Done():
		s.options.Emit(Event{Conversation: conversation, Type: EventApprovalEnd, Text: id})

		return nil, ctx.Err()
	case <-timer.C:
		s.options.Emit(Event{Conversation: conversation, Type: EventApprovalEnd, Text: id})

		return nil, ErrDeclined
	}
}

// ResolveApproval is het antwoord van de gebruiker op een preview die de backend liet zien (Event type "approval"): send
// verstuurt, zonder de onderdelen in excluded; anders gaat er niets heen. Een id dat niet meer wacht, doet niets.
func (s *Service) ResolveApproval(_ context.Context, id string, send bool, excluded []string) {
	s.mu.Lock()
	answer, ok := s.approvals[id]
	s.mu.Unlock()

	if !ok {
		return
	}

	select {
	case answer <- approvalDecision{excluded: excluded, send: send}:
	default:
	}
}

// declined vertaalt de fout van approve naar die van de service: ErrDeclined wordt CodeDeclined, een fout van de service
// blijft zoals hij was, en een afgebroken context wordt CodeCancelled.
func declined(err error) error {
	if errors.Is(err, ErrDeclined) {
		return &services.Error{Code: CodeDeclined}
	}
	if errors.Is(err, context.Canceled) {
		return &services.Error{Code: services.CodeCancelled}
	}

	return err
}

// isConfirmRequired zegt of err de fout van approve is zonder dat iemand de preview kon tonen.
func isConfirmRequired(err error) bool {
	serviceErr, ok := errors.AsType[*services.Error](err)

	return ok && serviceErr.Code == CodeConfirmRequired
}
