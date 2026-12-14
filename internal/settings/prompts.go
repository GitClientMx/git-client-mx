package settings

import (
	"time"
)

// De opdrachten van de agent-branches, per repository. Lokaal in de instellingen van de app, niet in de
// repository: wat er staat, kan nooit in een commit komen. De conflicthulp leest ze om te zeggen wat
// een agent wilde.

// PromptRecord is de opdracht van één agent-branch.
type PromptRecord struct {
	Branch string `json:"branch"`
	// Task is de opdracht, door internal/redact en ingekort.
	Task    string    `json:"task"`
	Created time.Time `json:"created"`
}

// PromptRecords zijn de opdrachten van de repository met hoofdwerkmap repository, de oudste eerst.
func (s *Store) PromptRecords(repository string) ([]PromptRecord, error) {
	return read(s, func(d data) []PromptRecord { return d.Prompts[repositoryKey(repository)] })
}

// SetPromptRecords bewaart de opdrachten van de repository; een lege lijst haalt ze weg.
func (s *Store) SetPromptRecords(repository string, records []PromptRecord) error {
	return s.update(func(d *data) { setEntry(&d.Prompts, repositoryKey(repository), records, len(records) == 0) })
}
