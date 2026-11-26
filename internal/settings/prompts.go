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
	// Base is de tip van de branch toen de opdracht werd bewaard; leeg bij een branch buiten de app. Een
	// branch waarvan de tip nog Base is, heeft geen eigen werk en telt niet als "in main gemerged".
	Base string `json:"base,omitempty"`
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
	// Outside zegt dat de branch buiten de merge-wachtrij in main belandde: de app zag het achteraf, en weet
	// niet hoeveel herstelrondes er waren. Zo'n opdracht telt als afgerond maar niet als "zonder herstelronde".
	Outside bool `json:"outside,omitempty"`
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

// PromptMinSample is de drempel van de promptbibliotheek van de repository; 0 als de gebruiker hem niet
// instelde (dan geldt de standaard van de aanroeper).
func (s *Store) PromptMinSample(repository string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return 0, err
	}

	return d.PromptSamples[repositoryKey(repository)], nil
}

// SetPromptMinSample bewaart de drempel van de repository; 0 haalt hem weg.
func (s *Store) SetPromptMinSample(repository string, n int) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}
	key := repositoryKey(repository)
	if n <= 0 {
		delete(d.PromptSamples, key)
	} else {
		if d.PromptSamples == nil {
			d.PromptSamples = map[string]int{}
		}
		d.PromptSamples[key] = n
	}

	return s.save(d)
}
