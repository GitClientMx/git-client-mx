package services

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/textutil"
)

// Een agent die de gebruiker iets vraagt (report_status met waiting, eventueel met options), krijgt
// het antwoord uit het question-dossier van de werkbak. Dat gaat zoals Send to agent bij de
// wachtrij: in zijn terminal in de app als hij daar draait, en anders via het klembord.

// Answer geeft de agent in de worktree op path het antwoord van de gebruiker op zijn vraag. Draait
// die agent in een terminal van de app, dan dient de app het antwoord daar in, en meldt de app voor
// hem dat hij verder werkt; anders, of als Claude Code het niet aannam, is er alleen de tekst, voor
// het klembord. De vraag zelf komt uit de laatste melding van de agent, als die nog waiting of
// blocked is.
func (s *WorktreeService) Answer(ctx context.Context, root, path, answer string) (FeedbackDelivery, error) {
	answer, err := validAnswer(answer)
	if err != nil {
		return FeedbackDelivery{}, err
	}
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return FeedbackDelivery{}, err
	}

	question := ""
	if s.statuses != nil {
		if status, ok := s.statuses.get(wt.Path); ok && (status.State == AgentWaiting || status.State == AgentBlocked) {
			question = status.Message
		}
	}

	delivery := s.terminals.deliver(wt.Path, "answer", func(id string) string { return answerPrompt(question, answer, id) })
	if delivery.Sent && s.statuses != nil {
		s.statuses.set(wt.Path, AgentWorking, "Got your answer")
	}

	return delivery, nil
}

// validAnswer controleert het antwoord van de gebruiker: niet leeg, hoogstens MaxAgentAnswer
// tekens, en geen stuurtekens behalve regeleinden en tabs. Een Windows-regeleinde wordt \n, en
// onzichtbare opmaaktekens worden zichtbaar (textutil.Reveal): wat de gebruiker plakte, kan ze
// bevatten, en de agent leest wat de gebruiker niet zag.
func validAnswer(answer string) (string, error) {
	answer = strings.TrimSpace(strings.ReplaceAll(answer, "\r\n", "\n"))
	switch {
	case answer == "":
		return "", invalidArgument("the answer is empty")
	case !utf8.ValidString(answer) || utf8.RuneCountInString(answer) > MaxAgentAnswer:
		return "", invalidArgument("the answer must be valid text of at most 2000 characters")
	case strings.IndexFunc(answer, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) >= 0:
		return "", invalidArgument("the answer must not contain control characters")
	}

	return textutil.Reveal(answer), nil
}

// answerPrompt is de tekst voor de agent: zijn vraag, het antwoord, en dat hij verder kan. Met id
// staat dat kenmerk achteraan, zodat de terminal de echo herkent (zie TerminalService.submit).
func answerPrompt(question, answer, id string) string {
	var b strings.Builder
	if question != "" {
		b.WriteString("You asked: " + question + "\n")
	}
	b.WriteString("The user answered:\n" + answer + "\n\nContinue with the task with this answer.")
	if id != "" {
		b.WriteString(" (answer " + id + ")")
	}

	return b.String()
}
