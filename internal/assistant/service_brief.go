package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/services"
)

// CodeInvalidBrief betekent dat Claude geen bruikbare opdracht gaf.
const CodeInvalidBrief = "assistant_invalid_brief"

// PreviewBrief bouwt de tekst die naar Claude zou gaan om een opdracht uit te werken, en bewaart hem onder een id.
// SendBrief verstuurt precies dit object.
func (s *Service) PreviewBrief(_ context.Context, root, text string) (PromptPreview, error) {
	if err := s.requireOpen(root); err != nil {
		return PromptPreview{}, err
	}

	prompt, err := BuildBriefPrompt(root, text, s.currentModel())
	if err != nil {
		return PromptPreview{}, briefError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return PromptPreview{}, briefError(err)
	}

	return s.offer(root, prompt), nil
}

// SendBrief verstuurt de Prompt van PreviewBrief en geeft de gecontroleerde opdracht. Het verandert niets in de repository.
func (s *Service) SendBrief(ctx context.Context, root, id string, excluded []string) (BriefDraft, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return BriefDraft{}, err
	}

	draft, err := CompleteBrief(ctx, s.commandLog(), prompt, key, excluded, s.options.Client...)

	return draft, briefError(err)
}

// briefError vertaalt de fouten van het uitwerken naar die van de service.
func briefError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrInvalidBrief):
		return &services.Error{Code: CodeInvalidBrief}
	case errors.Is(err, ErrBriefInput):
		return &services.Error{Code: services.CodeInvalidArgument, Detail: err.Error()}
	}

	return promptError(err)
}
