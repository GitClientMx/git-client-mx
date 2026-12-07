package assistant

import (
	"context"
	"errors"
	"strings"

	"git-client-mx/internal/chatlog"
	"git-client-mx/internal/services"
)

// Bewaarde gesprekken (roadmap 106): wat de gebruiker in het paneel las (vragen, antwoorden, welke commando's er
// liepen, plannen en problemen) blijft in de map van de app staan, buiten de repository. De uitvoer van commando's niet:
// die is groot en kan inhoud van bestanden zijn. Een bewaard gesprek is om terug te lezen; verdergaan kan niet.

// record verzamelt van een event wat bewaard wordt. Antwoordtekst komt in stukken en wordt aaneengeplakt.
func (m *Manager) record(event Event) {
	var entry chatlog.Entry

	switch event.Type {
	case EventText:
		entry = chatlog.Entry{Kind: "answer", Text: event.Text}
	case EventCommand:
		if event.Command == nil {
			return
		}
		entry = chatlog.Entry{Kind: "command", Text: commandText(*event.Command)}
	case EventPlan:
		if event.Plan == nil {
			return
		}
		entry = chatlog.Entry{Kind: "plan", Text: planText(*event.Plan)}
	case EventStopped:
		entry = chatlog.Entry{Kind: "note", Text: "Stopped."}
	case EventError:
		entry = chatlog.Entry{Kind: "note", Text: strings.TrimSpace("Problem: " + event.Problem + " " + event.Detail)}
	default:
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	turn := m.turns[event.Conversation]
	if last := len(turn) - 1; entry.Kind == "answer" && last >= 0 && turn[last].Kind == "answer" {
		turn[last].Text += entry.Text

		return
	}
	m.turns[event.Conversation] = append(turn, entry)
}

// flush geeft wat er van dit antwoord verzameld is aan de opslag.
func (m *Manager) flush(c *conversation) {
	m.mu.Lock()
	turn := m.turns[c.id]
	delete(m.turns, c.id)
	m.mu.Unlock()

	m.keep(c, false, turn...)
}

func (m *Manager) keep(c *conversation, create bool, entries ...chatlog.Entry) {
	if m.options.Record != nil && len(entries) > 0 {
		m.options.Record(c.id, c.root, create, entries)
	}
}

func commandText(command Command) string {
	line := "git " + strings.Join(command.Args, " ")
	if command.Tool != "" {
		line = command.Tool + " " + strings.Join(command.Args, " ")
	}
	if command.Refused != "" {
		line += " (not run: " + command.Refused + ")"
	}

	return line
}

func planText(plan Plan) string {
	var b strings.Builder
	b.WriteString("Plan: " + plan.Summary)
	for _, step := range plan.Steps {
		line := step.Title
		if step.Tool == "" {
			line = "git " + strings.Join(step.Args, " ")
		} else if line == "" {
			line = step.Tool
		}
		b.WriteString("\n- " + line)
	}

	return b.String()
}

// SavedConversations zoekt in de bewaarde gesprekken, van alle repositories; zonder query alle, de nieuwste eerst.
func (s *Service) SavedConversations(_ context.Context, query string) ([]chatlog.Summary, error) {
	found, err := s.saved.Search(query)

	return found, savedError(err)
}

// SavedConversation geeft één bewaard gesprek.
func (s *Service) SavedConversation(_ context.Context, id string) (chatlog.Conversation, error) {
	conversation, err := s.saved.Get(id)

	return conversation, savedError(err)
}

// DeleteSavedConversation wist één bewaard gesprek.
func (s *Service) DeleteSavedConversation(_ context.Context, id string) error {
	return savedError(s.saved.Delete(id))
}

// DeleteSavedConversations wist alle bewaarde gesprekken.
func (s *Service) DeleteSavedConversations(_ context.Context) error {
	return savedError(s.saved.DeleteAll())
}

func savedError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, chatlog.ErrNotFound):
		return &services.Error{Code: CodeNoConversation}
	default:
		return &services.Error{Code: services.CodeInternal, Detail: err.Error()}
	}
}
