package services

import (
	"context"
	"fmt"
	"strings"
)

// maxSentMutations is hoeveel overlevende mutaties de opdracht aan de agent hoogstens noemt.
const maxSentMutations = 20

// SendMutations geeft de agent in de worktree op worktree de mutaties die zijn tests overleefden (120): de regels die
// draaien, maar die geen test controleert. Zoals Ask the agent for tests bij de dekking; alleen voor de laatste run, als
// die voor deze worktree was en klaar is.
func (s *MutationService) SendMutations(ctx context.Context, root, worktree string) (FeedbackDelivery, error) {
	run, err := s.Status(ctx, root)
	if err != nil {
		return FeedbackDelivery{}, err
	}
	if run == nil || run.Running || !samePath(run.Worktree, worktree) || run.Survived == 0 {
		return FeedbackDelivery{}, &Error{Code: CodeNoQueueFeedback, Detail: "no surviving mutations for this worktree"}
	}

	var terminals *TerminalService
	if s.queue != nil {
		terminals = s.queue.worktrees.agentTerminals()
	}

	return terminals.deliver(run.Worktree, "request", func(id string) string {
		return mutationPrompt(*run, id)
	}), nil
}

// mutationPrompt is de opdracht: per overlevende mutatie de plaats en wat er veranderde, en de tests sterker maken in
// plaats van de code aan te passen.
func mutationPrompt(run MutationRun, id string) string {
	header := "Git Client MX mutation check"
	if id != "" {
		header += " (request " + id + ")"
	}

	var survived []MutationResult
	for _, result := range run.Results {
		if result.Outcome == MutationSurvived {
			survived = append(survived, result)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s: your tests still pass when the code of your branch %s is changed on purpose, %d of %d times. "+
		"Each change below survived: the line runs, but no test checks what it does.\n\n", header, run.Branch, run.Survived, run.Killed+run.Survived)
	writeList(&b, survived, maxSentMutations, func(result MutationResult) string {
		line := fmt.Sprintf("%s:%d: %s became %s", literalLine(result.File, 300), result.Line, oneLine(result.Original, 60), oneLine(result.Replacement, 60))
		if snippet := strings.TrimSpace(result.Snippet); snippet != "" {
			line += " in `" + oneLine(snippet, 160) + "`"
		}

		return line
	})
	b.WriteString("\nStrengthen the tests so that each of these changes makes a test fail: check the exact result, also at the boundary " +
		"(for a < that became >=, test the value right at the limit). Do not change the code to make a mutation go away. " +
		"If a change cannot be told apart by any test, or the line is dead code, say so instead.")
	if run.SafetyNet {
		b.WriteString(" This is a safety net: change only tests.")
	}
	b.WriteString(" Commit, then call the git-client-mx tool report_status with state done.")

	return b.String()
}
