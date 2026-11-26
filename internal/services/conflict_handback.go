package services

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/git"
)

// Hand back to <agent> (Conflict-dossier, B3): een merge, rebase, cherry-pick of revert in de worktree van een agent
// stopte op conflicten. In plaats van het zelf op te lossen geeft de gebruiker het conflict als opdracht aan de agent,
// zoals Send back in de merge-wachtrij (queue_feedback.go): in de terminal van de app als Claude Code daar draait,
// anders als tekst voor het klembord. De app lost niets op en breekt niets af; de agent doet dat in zijn worktree.

const (
	// maxHandBackFiles is hoeveel bestanden met een conflict in de opdracht staan; de rest staat als "and N more".
	maxHandBackFiles = 50
)

// ConflictHandBackService geeft een conflict terug aan de agent die in de worktree werkt.
type ConflictHandBackService struct {
	workspace *Workspace
	worktrees *WorktreeService
}

// NewConflictHandBackService maakt de service; worktrees levert de terminals van de app.
func NewConflictHandBackService(workspace *Workspace, worktrees *WorktreeService) *ConflictHandBackService {
	return &ConflictHandBackService{workspace: workspace, worktrees: worktrees}
}

// HandBack geeft het conflict in root als opdracht aan de agent daar. Zonder lopende bewerking, bij een bisect of `git am`
// (die de app niet voortzet) en zonder bestanden met een conflict is er niets terug te geven: dat is een ongeldig verzoek.
func (s *ConflictHandBackService) HandBack(ctx context.Context, root string) (FeedbackDelivery, error) {
	if err := s.workspace.require(root); err != nil {
		return FeedbackDelivery{}, err
	}

	op, err := s.workspace.operation(ctx, root)
	if err != nil {
		return FeedbackDelivery{}, toError(err)
	}
	if op.Kind == git.OperationNone || op.Kind == git.OperationBisect || op.Kind == git.OperationApply {
		return FeedbackDelivery{}, invalidArgument("no merge, rebase, cherry-pick or revert is waiting for a conflict")
	}

	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return FeedbackDelivery{}, toError(err)
	}

	var files []string
	for _, file := range status.Files {
		if file.Conflict != git.ConflictNone {
			files = append(files, file.Path)
		}
	}
	if len(files) == 0 {
		return FeedbackDelivery{}, invalidArgument("there are no files with a conflict")
	}

	delivery := FeedbackDelivery{Prompt: handBackPrompt(op, status.Head.Branch, files, "")}
	if s.worktrees == nil || s.worktrees.terminals == nil {
		return delivery, nil
	}

	id := feedbackID()
	terminal, sent := s.worktrees.terminals.submit(root, handBackPrompt(op, status.Head.Branch, files, id), "conflict "+id)
	delivery.Terminal, delivery.Sent = terminal.ID, sent

	return delivery, nil
}

// handBackPrompt is de opdracht: wat stopte, in welke bestanden, en hoe het af te maken. id is een kenmerk in de eerste
// regel, waaraan de app ziet dat Claude Code de tekst in zijn invoer heeft (zie TerminalService.submit).
func handBackPrompt(op git.Operation, branch string, files []string, id string) string {
	header := "Git Client MX"
	if id != "" {
		header += " (request " + id + ")"
	}

	where := "your worktree"
	if branch != "" {
		where = "your branch " + branch
	}
	header += fmt.Sprintf(": a %s stopped on conflicts in %s.", op.Kind, where)

	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n\nFiles with a conflict:\n")
	writeList(&b, files, maxHandBackFiles, func(file string) string { return literalLine(file, maxFeedbackMessage) })

	fmt.Fprintf(&b, "\nResolve every conflict so that the intent of both sides stays. Run the tests that cover these files, "+
		"then `git add` the files and %s. Do not abort the %s or throw away either side. Then call the git-client-mx "+
		"tool report_status with state done.", handBackFinish(op.Kind), op.Kind)

	return b.String()
}

// handBackFinish zegt hoe de agent de bewerking afrondt.
func handBackFinish(kind git.OperationKind) string {
	if kind == git.OperationMerge {
		return "commit the merge"
	}

	return fmt.Sprintf("run `git %s --continue`", kind)
}
