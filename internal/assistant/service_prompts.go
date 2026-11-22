package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// De preview van wat naar Claude gaat (roadmap 72) voor de review, de merge-editor en Suggest rules, naast die van het
// commitbericht (service.go) en het verhaal (service_story.go). Elke functie heeft hier een Preview- en een Send-methode;
// de oude route (SuggestResolution, ReviewStaged, SuggestRules) weigert zolang de repository om bevestiging vraagt.

// CodeNothingSelected betekent: de gebruiker streepte alles door wat Claude zou lezen.
const CodeNothingSelected = "assistant_nothing_selected"

// refuseWhileConfirming weigert een route die de preview niet kan tonen zolang de repository om bevestiging vraagt (roadmap
// 72). Zo is de instelling nooit een leugen: er is geen functie die tekst naar Claude stuurt zonder dat de gebruiker die
// eerst zag, of die de instelling negeert. feature zegt waar het om ging, voor de melding.
func (s *Service) refuseWhileConfirming(root, feature string) error {
	if s.confirmSetting(root) {
		return &services.Error{Code: CodeConfirmRequired, Detail: feature}
	}

	return nil
}

// commandLog is het commandolog waarin wat naar Claude gaat komt; nil als er geen runner is (de tests).
func (s *Service) commandLog() *git.CommandLog {
	if s.options.Runner == nil {
		return nil
	}

	return s.options.Runner.Commands()
}

// offer bewaart de Prompt voor SendX en maakt er de preview van die de frontend toont.
func (s *Service) offer(root string, prompt Prompt) PromptPreview {
	prompt.ID = s.keepPrompt(prompt)

	return PromptPreview{Prompt: prompt, Confirm: s.confirmSetting(root)}
}

// sendable controleert root en sleutel en haalt de bewaarde Prompt op; ok is het antwoord als er iets misging.
func (s *Service) sendable(root, id string) (Prompt, string, error) {
	if !s.options.IsOpen(root) {
		return Prompt{}, "", &services.Error{Code: services.CodeNotOpen, Detail: root}
	}

	key := s.currentKey()
	if key == "" {
		return Prompt{}, "", &services.Error{Code: CodeNoKey}
	}

	prompt, ok := s.takePrompt(id, root)
	if !ok {
		return Prompt{}, "", &services.Error{Code: CodeNoPreview}
	}

	return prompt, key, nil
}

// promptError vertaalt de fouten van een Claude-aanroep die niet bij een functie horen.
func promptError(err error) error {
	if errors.Is(err, ErrNothingSelected) {
		return &services.Error{Code: CodeNothingSelected}
	}

	return commitMessageError(err)
}

// PreviewReview bouwt de tekst die naar Claude zou gaan voor de review van de gestagede wijzigingen, en bewaart hem
// onder een id. SendReview verstuurt precies dit object.
func (s *Service) PreviewReview(ctx context.Context, root string) (PromptPreview, error) {
	if !s.options.IsOpen(root) {
		return PromptPreview{}, &services.Error{Code: services.CodeNotOpen, Detail: root}
	}

	prompt, err := BuildReviewPrompt(ctx, s.options.Runner, root, s.currentModel())
	if err != nil {
		return PromptPreview{}, promptError(err)
	}

	return s.offer(root, prompt), nil
}

// SendReview verstuurt de Prompt van PreviewReview, zonder de stukken in excluded, en geeft de review.
func (s *Service) SendReview(ctx context.Context, root, id string, excluded []string) (Review, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return Review{}, err
	}

	review, err := CompleteReview(ctx, s.options.Runner, prompt, key, excluded, s.options.Client...)

	return review, promptError(err)
}

// PreviewResolution bouwt de tekst die naar Claude zou gaan voor een voorstel voor de conflicten in text (het bestand
// path zoals de merge-editor het toont), en bewaart hem onder een id. SendResolution verstuurt precies dit object.
func (s *Service) PreviewResolution(ctx context.Context, root, path, text, ours, theirs string) (PromptPreview, error) {
	if !s.options.IsOpen(root) {
		return PromptPreview{}, &services.Error{Code: services.CodeNotOpen, Detail: root}
	}

	prompt, err := BuildResolutionPrompt(root, path, text, ours, theirs, s.resolveIntents(ctx, root, path), s.currentModel())
	if err != nil {
		return PromptPreview{}, resolutionError(err)
	}

	return s.offer(root, prompt), nil
}

// SendResolution verstuurt de Prompt van PreviewResolution, zonder de stukken in excluded, en geeft het voorstel per blok.
func (s *Service) SendResolution(ctx context.Context, root, id string, excluded []string) ([]BlockResolution, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return nil, err
	}

	blocks, err := CompleteResolution(ctx, s.commandLog(), prompt, key, excluded, s.options.Client...)

	return blocks, resolutionError(err)
}

// resolutionError vertaalt de fouten van een voorstel voor conflicten naar die van de service.
func resolutionError(err error) error {
	if errors.Is(err, ErrNoConflicts) {
		return &services.Error{Code: CodeNoConflicts}
	}

	return promptError(err)
}

// PreviewRules bouwt de tekst die naar Claude zou gaan voor Suggest rules, en bewaart hem onder een id. SendRules
// verstuurt precies dit object.
func (s *Service) PreviewRules(ctx context.Context, root string) (PromptPreview, error) {
	if !s.options.IsOpen(root) {
		return PromptPreview{}, &services.Error{Code: services.CodeNotOpen, Detail: root}
	}
	if s.options.Lessons == nil {
		return PromptPreview{}, &services.Error{Code: services.CodeUnsupported, Detail: "suggesting rules is only possible in the desktop app"}
	}

	events, err := s.options.Lessons(ctx, root)
	if err != nil {
		return PromptPreview{}, err
	}

	prompt, err := BuildRulesPrompt(root, events, s.currentModel())
	if err != nil {
		return PromptPreview{}, rulesError(err)
	}

	return s.offer(root, prompt), nil
}

// SendRules verstuurt de Prompt van PreviewRules, zonder de stukken in excluded, en geeft het voorstel voor CLAUDE.md.
func (s *Service) SendRules(ctx context.Context, root, id string, excluded []string) (RuleSuggestion, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return RuleSuggestion{}, err
	}

	events, err := s.options.Lessons(ctx, root)
	if err != nil {
		return RuleSuggestion{}, err
	}

	suggestion, err := CompleteRules(ctx, s.commandLog(), prompt, root, events, key, excluded, s.options.Client...)

	return suggestion, rulesError(err)
}

// rulesError vertaalt de fouten van Suggest rules naar die van de service.
func rulesError(err error) error {
	if errors.Is(err, ErrNoRecurring) {
		return &services.Error{Code: CodeNoRecurring}
	}

	return promptError(err)
}
