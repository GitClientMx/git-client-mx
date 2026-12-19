package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/services"
)

// CodeInvalidSpec betekent dat Claude geen bruikbare spec gaf.
const CodeInvalidSpec = "assistant_invalid_spec"

// PreviewSpec bouwt de tekst die naar Claude zou gaan voor een spec (roadmap 101), en bewaart hem onder een id. SendSpec
// verstuurt precies dit object.
func (s *Service) PreviewSpec(_ context.Context, root string, request SpecRequest) (PromptPreview, error) {
	if err := s.requireOpen(root); err != nil {
		return PromptPreview{}, err
	}

	prompt, err := BuildSpecPrompt(root, request, s.currentModel())
	if err != nil {
		return PromptPreview{}, specError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return PromptPreview{}, specError(err)
	}

	return s.offer(root, prompt), nil
}

// SendSpec verstuurt de Prompt van PreviewSpec en geeft de gecontroleerde spec. Het verandert niets in de repository.
func (s *Service) SendSpec(ctx context.Context, root, id string, excluded []string) (SpecDraft, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return SpecDraft{}, err
	}

	draft, err := CompleteSpec(ctx, s.commandLog(), prompt, key, excluded, s.options.Client...)

	return draft, specError(err)
}

// specError vertaalt de fouten van een spec naar die van de service.
func specError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrInvalidSpec):
		return &services.Error{Code: CodeInvalidSpec}
	case errors.Is(err, ErrSpecInput):
		return &services.Error{Code: services.CodeInvalidArgument, Detail: err.Error()}
	}

	return promptError(err)
}
