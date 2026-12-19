package assistant

import (
	"context"
	"errors"

	"git-client-mx/internal/services"
)

// CodeInvalidTasks betekent dat Claude geen bruikbaar voorstel van taken gaf.
const CodeInvalidTasks = "assistant_invalid_tasks"

// PreviewTasks bouwt de tekst die naar Claude zou gaan om een spec in taken te splitsen (roadmap 101), en bewaart hem
// onder een id. SendTasks verstuurt precies dit object.
func (s *Service) PreviewTasks(ctx context.Context, root, spec string) (PromptPreview, error) {
	if err := s.requireOpen(root); err != nil {
		return PromptPreview{}, err
	}

	prompt, err := BuildTasksPrompt(ctx, s.options.Runner, root, spec, s.currentModel())
	if err != nil {
		return PromptPreview{}, tasksError(err)
	}

	prompt, err = s.aimHeavy(prompt)
	if err != nil {
		return PromptPreview{}, tasksError(err)
	}

	return s.offer(root, prompt), nil
}

// SendTasks verstuurt de Prompt van PreviewTasks, zonder de stukken in excluded, en geeft de gecontroleerde taken. Het
// verandert niets in de repository en start niets.
func (s *Service) SendTasks(ctx context.Context, root, id string, excluded []string) (TaskProposal, error) {
	prompt, key, err := s.sendable(root, id)
	if err != nil {
		return TaskProposal{}, err
	}

	proposal, err := CompleteTasks(ctx, s.commandLog(), prompt, key, excluded, s.options.Client...)

	return proposal, tasksError(err)
}

// tasksError vertaalt de fouten van een voorstel van taken naar die van de service.
func tasksError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrInvalidTasks):
		return &services.Error{Code: CodeInvalidTasks}
	case errors.Is(err, ErrTasksInput):
		return &services.Error{Code: services.CodeInvalidArgument, Detail: err.Error()}
	}

	return promptError(err)
}
