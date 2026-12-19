package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/services"
)

const (
	// CodeInvalidSplit betekent dat Claude geen verdeling gaf waarin elke wijziging precies één keer staat.
	CodeInvalidSplit = "assistant_invalid_split"
	// CodeNothingToSplit betekent dat er maar één hunk of bestand is.
	CodeNothingToSplit = "assistant_nothing_to_split"
	// CodeSplitTooLarge betekent dat er te veel wijzigingen zijn voor een voorstel.
	CodeSplitTooLarge = "assistant_split_too_large"
)

// PreviewSplit bouwt de tekst die naar Claude zou gaan voor een verdeling van de commits vanaf from tot HEAD (roadmap
// 105), en bewaart hem onder een id. head is de kop uit het plan van de splitsdialoog. SendSplit verstuurt precies dit
// object.
func (s *Service) PreviewSplit(ctx context.Context, root, from, head string) (PromptPreview, error) {
	if err := s.requireOpen(root); err != nil {
		return PromptPreview{}, err
	}

	prompt, err := BuildSplitPrompt(ctx, s.options.Runner, root, from, head, s.currentModel())
	if err != nil {
		return PromptPreview{}, splitError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return PromptPreview{}, splitError(err)
	}

	return s.offer(root, prompt), nil
}

// SendSplit verstuurt de Prompt van PreviewSplit, zonder de stukken in excluded, en geeft het gecontroleerde voorstel.
// Het verandert niets in de repository.
func (s *Service) SendSplit(ctx context.Context, root, id string, excluded []string) (SplitSuggestion, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return SplitSuggestion{}, err
	}

	suggestion, err := CompleteSplit(ctx, s.commandLog(), prompt, key, excluded, s.options.Client...)

	return suggestion, splitError(err)
}

// splitError vertaalt de fouten van een voorstel voor een verdeling naar die van de service.
func splitError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrSplitPushed):
		return &services.Error{Code: services.CodePushedCommits}
	case errors.Is(err, ErrSplitStale):
		return &services.Error{Code: services.CodeRebaseStale}
	case errors.Is(err, ErrNothingToSplit):
		return &services.Error{Code: CodeNothingToSplit}
	case errors.Is(err, ErrSplitTooLarge):
		return &services.Error{Code: CodeSplitTooLarge}
	case errors.Is(err, ErrInvalidSplit):
		return &services.Error{Code: CodeInvalidSplit, Detail: err.Error()}
	}

	return promptError(err)
}
