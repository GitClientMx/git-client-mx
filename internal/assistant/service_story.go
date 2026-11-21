package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// CodeNoStoryCommits betekent dat er geen commits zijn om een verhaal van te maken (een bestand zonder geschiedenis, een lege branch).
const CodeNoStoryCommits = "assistant_no_story_commits"

// PreviewStory bouwt de tekst die naar Claude zou gaan voor het verhaal van een bestand (path, op rev, met --follow) of
// van een branch (base..rev), en bewaart hem onder een id (roadmap 78, via de preview van 72). SendStory verstuurt
// precies dit object.
func (s *Service) PreviewStory(ctx context.Context, root, path, rev, base string) (PromptPreview, error) {
	if !s.options.IsOpen(root) {
		return PromptPreview{}, &services.Error{Code: services.CodeNotOpen, Detail: root}
	}

	prompt, err := BuildStoryPrompt(ctx, s.options.Runner, root, StoryTarget{Path: path, Rev: rev, Base: base}, s.currentModel())
	if err != nil {
		return PromptPreview{}, storyError(err)
	}

	prompt.ID = s.keepPrompt(prompt)

	return PromptPreview{Prompt: prompt, Confirm: s.confirmSetting(root)}, nil
}

// SendStory verstuurt de Prompt van PreviewStory, zonder de stukken in excluded, en geeft het gecontroleerde verhaal:
// elke zin met commits uit de lijst die meeging, zonder zin zonder bron. Zonder zin is de fout CodeNoSources.
func (s *Service) SendStory(ctx context.Context, root, id string, excluded []string) (Story, error) {
	if !s.options.IsOpen(root) {
		return Story{}, &services.Error{Code: services.CodeNotOpen, Detail: root}
	}

	key := s.currentKey()
	if key == "" {
		return Story{}, &services.Error{Code: CodeNoKey}
	}

	prompt, ok := s.takePrompt(id, root)
	if !ok {
		return Story{}, &services.Error{Code: CodeNoPreview}
	}

	story, err := CompleteStory(ctx, s.options.Runner, prompt, key, excluded, s.options.Client...)

	return story, storyError(err)
}

// storyError vertaalt de fouten van een verhaal naar die van de service.
func storyError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNoStoryCommits), errors.Is(err, ErrNothingSelected):
		return &services.Error{Code: CodeNoStoryCommits}
	case errors.Is(err, ErrNoSources):
		return &services.Error{Code: CodeNoSources}
	case errors.Is(err, git.ErrInvalidRevision):
		return &services.Error{Code: services.CodeInvalidArgument, Detail: err.Error()}
	}

	return commitMessageError(err)
}
