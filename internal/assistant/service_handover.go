package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/services"
)

// CodeNoHandoverSummary betekent dat er niets is om samen te vatten, of dat het antwoord van Claude niets bruikbaars had.
const CodeNoHandoverSummary = "assistant_no_handover_summary"

// PreviewHandoverSummary bouwt de tekst die naar Claude zou gaan voor de samenvatting van de overdrachtsnotitie van de
// agent in de worktree op path (roadmap 83, via de preview van 72), en bewaart hem onder een id. SendHandoverSummary
// verstuurt precies dit object.
func (s *Service) PreviewHandoverSummary(ctx context.Context, root, path string) (PromptPreview, error) {
	prompt, err := s.handoverPrompt(ctx, root, path)
	if err != nil {
		return PromptPreview{}, err
	}

	return s.offer(root, prompt), nil
}

// SendHandoverSummary verstuurt de Prompt van PreviewHandoverSummary, zonder de stukken in excluded, en geeft de
// gecontroleerde samenvatting.
func (s *Service) SendHandoverSummary(ctx context.Context, root, id string, excluded []string) (HandoverSummary, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return HandoverSummary{}, err
	}

	summary, err := CompleteHandoverSummary(ctx, s.options.Runner, prompt, key, excluded, s.options.Client...)

	return summary, handoverSummaryError(err)
}

// SummarizeHandover vat de overdrachtsnotitie van de agent in de worktree op path in één stap samen, zonder preview.
// Vraagt de repository om bevestiging vooraf (roadmap 72), dan weigert dit met CodeConfirmRequired: de frontend gaat dan
// via PreviewHandoverSummary en SendHandoverSummary.
func (s *Service) SummarizeHandover(ctx context.Context, root, path string) (HandoverSummary, error) {
	if !s.options.IsOpen(root) {
		return HandoverSummary{}, &services.Error{Code: services.CodeNotOpen, Detail: root}
	}

	key := s.currentKey()
	if key == "" {
		return HandoverSummary{}, &services.Error{Code: CodeNoKey}
	}

	if err := s.refuseWhileConfirming(root, "summarize a handover"); err != nil {
		return HandoverSummary{}, err
	}

	prompt, err := s.handoverPrompt(ctx, root, path)
	if err != nil {
		return HandoverSummary{}, err
	}

	summary, err := CompleteHandoverSummary(ctx, s.options.Runner, prompt, key, nil, s.options.Client...)

	return summary, handoverSummaryError(err)
}

// handoverPrompt haalt de notitie op en bouwt er de Prompt van.
func (s *Service) handoverPrompt(ctx context.Context, root, path string) (Prompt, error) {
	if !s.options.IsOpen(root) {
		return Prompt{}, &services.Error{Code: services.CodeNotOpen, Detail: root}
	}
	if s.options.Handover == nil {
		return Prompt{}, &services.Error{Code: services.CodeUnsupported, Detail: "summarizing a handover is not available here"}
	}

	handover, err := s.options.Handover(ctx, root, path)
	if err != nil {
		return Prompt{}, err
	}

	prompt, err := BuildHandoverSummaryPrompt(root, handover, s.currentModel())

	return prompt, handoverSummaryError(err)
}

// handoverSummaryError vertaalt de fouten van de samenvatting naar die van de service.
func handoverSummaryError(err error) error {
	if errors.Is(err, ErrNoHandoverSummary) {
		return &services.Error{Code: CodeNoHandoverSummary}
	}

	return promptError(err)
}
