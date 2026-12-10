package services

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/redact"
)

// Voorgestelde notities: remember laat een agent wachten tot de gebruiker toestemt, en dat doet een agent die even iets wil
// vastleggen dan maar niet. Een voorstel (suggest_note) wacht nergens op. Het staat in notes.json naast de notities, maar recall,
// list_notes en de preambule zien het niet: pas wat de gebruiker goedkeurt, wordt een notitie. Daarom heeft het geen groep of
// bevestiging nodig.
//
// Goedkeuren en afwijzen gaan op id: wat binnenkomt terwijl de gebruiker de lijst leest, gaat niet ongezien mee.

const (
	// EventNotesSuggested meldt dat er een voorstel bij kwam; de data is de root van de repository.
	EventNotesSuggested = "notes:suggested"
	// MaxNoteSuggestions is hoeveel voorstellen een repository hoogstens heeft.
	MaxNoteSuggestions = 20
)

// NoteSuggestion is een notitie die een agent voorstelde.
type NoteSuggestion struct {
	ID    string `json:"id"`
	Topic string `json:"topic"`
	Text  string `json:"text"`
	// Agent is de naam die de MCP-client opgaf.
	Agent   string    `json:"agent"`
	Created time.Time `json:"created"`
	// Replaces is de huidige tekst van de notitie met dit onderwerp, die goedkeuren vervangt; leeg als het een nieuwe is. Alleen
	// in het antwoord, niet in het bestand.
	Replaces string `json:"replaces,omitempty"`
}

// AnnounceNoteSuggestions laat notes een nieuw voorstel via notifier melden. Een functie en geen methode, zoals
// KeepNotesSharingIn.
func AnnounceNoteSuggestions(notes *NotesService, notifier Notifier) {
	notes.mu.Lock()
	defer notes.mu.Unlock()

	notes.notifier = notifier
}

// Suggestions geeft de voorstellen van de repository, het oudste eerst.
func (s *NotesService) Suggestions(ctx context.Context, root string) ([]NoteSuggestion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, _, err := s.read(ctx, root)
	if err != nil {
		return nil, err
	}

	suggestions := make([]NoteSuggestion, 0, len(file.Suggestions))
	for _, suggestion := range file.Suggestions {
		if index := noteIndex(file.Notes, suggestion.Topic); index >= 0 {
			suggestion.Replaces = file.Notes[index].Text
		}
		suggestions = append(suggestions, suggestion)
	}

	return suggestions, nil
}

// Approve maakt van de voorstellen met deze ids notities. Passen ze niet allemaal in het notitieblok, dan verandert er niets. Een
// id dat er niet (meer) is, is geen fout.
func (s *NotesService) Approve(ctx context.Context, root string, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, path, err := s.read(ctx, root)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	var left []NoteSuggestion
	for _, suggestion := range file.Suggestions {
		if !slices.Contains(ids, suggestion.ID) {
			left = append(left, suggestion)

			continue
		}
		if index := noteIndex(file.Notes, suggestion.Topic); index >= 0 {
			note := &file.Notes[index]
			note.Topic, note.Text, note.Agent, note.Updated = suggestion.Topic, suggestion.Text, suggestion.Agent, now

			continue
		}
		if len(file.Notes) >= MaxNotes {
			return invalidArgument(fmt.Sprintf("the notebook is full (%d notes): delete some first", MaxNotes))
		}
		file.Notes = append(file.Notes, AgentNote{
			ID: feedbackID() + feedbackID(), Topic: suggestion.Topic, Text: suggestion.Text, Agent: suggestion.Agent,
			Created: now, Updated: now,
		})
	}
	file.Suggestions = left

	return writeJSONState(path, file)
}

// Dismiss gooit de voorstellen met deze ids weg.
func (s *NotesService) Dismiss(ctx context.Context, root string, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, path, err := s.read(ctx, root)
	if err != nil {
		return err
	}

	file.Suggestions = slices.DeleteFunc(file.Suggestions, func(n NoteSuggestion) bool { return slices.Contains(ids, n.ID) })

	return writeJSONState(path, file)
}

// Suggest bewaart een voorstel van agent. Een voorstel over hetzelfde onderwerp wordt vervangen en krijgt een nieuw id; replaced
// zegt dat het zo was. Alles gaat door redact en de grenzen.
func (a *AgentNotes) Suggest(ctx context.Context, root, agent, topic, text string) (suggestion NoteSuggestion, replaced bool, err error) {
	topic, text, err = checkNote(redact.Secrets(topic), redact.Secrets(text))
	if err != nil {
		return NoteSuggestion{}, false, err
	}
	suggestion = NoteSuggestion{
		ID: feedbackID() + feedbackID(), Topic: topic, Text: text,
		Agent: literalLine(strings.TrimSpace(agent), maxNoteAgent), Created: time.Now().UTC(),
	}

	notifier, replaced, err := a.notes.addSuggestion(ctx, root, suggestion)
	if err != nil {
		return NoteSuggestion{}, false, err
	}
	// Buiten het slot: wie luistert, leest de lijst meteen opnieuw.
	if notifier != nil {
		notifier.Emit(EventNotesSuggested, root)
	}

	return suggestion, replaced, nil
}

func (s *NotesService) addSuggestion(ctx context.Context, root string, suggestion NoteSuggestion) (Notifier, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	file, path, err := s.read(ctx, root)
	if err != nil {
		return nil, false, err
	}

	before := len(file.Suggestions)
	file.Suggestions = slices.DeleteFunc(file.Suggestions, func(n NoteSuggestion) bool { return sameTopic(n.Topic, suggestion.Topic) })
	replaced := len(file.Suggestions) < before
	if len(file.Suggestions) >= MaxNoteSuggestions {
		return nil, false, invalidArgument(fmt.Sprintf("%d suggestions wait for the user: no more until they are approved or dismissed",
			MaxNoteSuggestions))
	}
	file.Suggestions = append(file.Suggestions, suggestion)

	return s.notifier, replaced, writeJSONState(path, file)
}

// noteIndex is de plaats van de notitie met dit onderwerp, of -1.
func noteIndex(notes []AgentNote, topic string) int {
	return slices.IndexFunc(notes, func(n AgentNote) bool { return sameTopic(n.Topic, topic) })
}
