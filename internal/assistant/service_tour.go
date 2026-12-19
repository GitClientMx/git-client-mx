package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/services"
)

// CodeNoTour betekent dat er geen mappen zijn om samen te vatten, of dat het antwoord van Claude er geen noemde.
const CodeNoTour = "assistant_no_tour"

// PreviewTour bouwt de tekst die naar Claude zou gaan voor de samenvatting van de Repository tour (roadmap 79, via de
// preview van 72), en bewaart hem onder een id. SendTour verstuurt precies dit object.
func (s *Service) PreviewTour(ctx context.Context, root string) (PromptPreview, error) {
	if err := s.requireOpen(root); err != nil {
		return PromptPreview{}, err
	}
	if s.options.Tour == nil {
		return PromptPreview{}, &services.Error{Code: services.CodeUnsupported, Detail: "summarizing the tour is not available here"}
	}

	tour, err := s.options.Tour(ctx, root)
	if err != nil {
		return PromptPreview{}, err
	}

	prompt, err := BuildTourPrompt(root, tour, s.currentModel())
	if err != nil {
		return PromptPreview{}, tourError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return PromptPreview{}, tourError(err)
	}

	return s.offer(root, prompt), nil
}

// SendTour verstuurt de Prompt van PreviewTour, zonder de stukken in excluded, en geeft de gecontroleerde samenvatting.
func (s *Service) SendTour(ctx context.Context, root, id string, excluded []string) (TourSummary, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return TourSummary{}, err
	}

	summary, err := CompleteTour(ctx, s.options.Runner, prompt, key, excluded, s.options.Client...)

	return summary, tourError(err)
}

// tourError vertaalt de fouten van de samenvatting naar die van de service.
func tourError(err error) error {
	if errors.Is(err, ErrNoTourFolders) {
		return &services.Error{Code: CodeNoTour}
	}

	return promptError(err)
}
