package settings

import (
	"slices"
	"time"
)

// Promptbibliotheek (docs/nice/leerlus.md, 63 en 64): per repository de opdracht van elke
// agent-branch, met het model en de uitkomst. Lokaal in de instellingen van de app, niet in de
// repository: wat er staat, kan nooit in een commit komen.

// PromptRecord is de opdracht van één agent-branch en wat ervan kwam.
type PromptRecord struct {
	ID string `json:"id"`
	// Branch en Path zijn de branch en de worktree van de agent.
	Branch string `json:"branch"`
	Path   string `json:"path"`
	// Task is de opdracht, door internal/redact en ingekort.
	Task string `json:"task"`
	// Label is de soort taak (refactor, test, UI, ...), door de gebruiker gekozen of getypt; leeg als
	// er geen is. Kleine letters, ingekort en door internal/redact.
	Label string `json:"label"`
	// Model is het model waarmee Claude Code de sessie begon; leeg als dat niet gemeld werd.
	Model   string    `json:"model"`
	Created time.Time `json:"created"`
	// Outcome is "open", "merged" of "rejected".
	Outcome string `json:"outcome"`
	// Rounds is hoeveel herstelrondes er voor de branch landde waren; alleen bij "merged".
	Rounds   int       `json:"rounds"`
	Finished time.Time `json:"finished"`
}

// PromptRecords zijn de opdrachten van de repository met hoofdwerkmap repository, de oudste eerst.
func (s *Store) PromptRecords(repository string) ([]PromptRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return nil, err
	}

	return slices.Clone(d.Prompts[repositoryKey(repository)]), nil
}

// SetPromptRecords bewaart de opdrachten van de repository; een lege lijst haalt ze weg.
func (s *Store) SetPromptRecords(repository string, records []PromptRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}
	key := repositoryKey(repository)
	if len(records) == 0 {
		delete(d.Prompts, key)
	} else {
		if d.Prompts == nil {
			d.Prompts = map[string][]PromptRecord{}
		}
		d.Prompts[key] = slices.Clone(records)
	}

	return s.save(d)
}
