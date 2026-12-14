package services

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Bij elke agent-branch die New agent of de taakrij maakt, bewaart de app de opdracht. De conflicthulp
// leest hem om te zeggen wat de agent wilde (zie conflict_intents.go). De opdracht staat lokaal in de
// instellingen van de app, per repository, en gaat bij het bewaren door redact.Secrets.

const (
	// MaxPromptRecords is hoeveel opdrachten een repository houdt; de oudste vallen weg.
	MaxPromptRecords = 200
	// MaxPromptText is hoe lang een bewaarde opdracht mag zijn, in tekens.
	MaxPromptText = 2000
)

// PromptStore bewaart per repository de opdrachten; in de desktop-app de instellingen.
type PromptStore interface {
	PromptRecords(repository string) ([]settings.PromptRecord, error)
	SetPromptRecords(repository string, records []settings.PromptRecord) error
}

// PromptService bewaart de opdrachten per repository.
type PromptService struct {
	workspace *Workspace
	store     PromptStore

	mu sync.Mutex
}

// NewPromptService maakt een PromptService, en geeft hem aan worktrees, die de opdracht bij het maken
// van een agent doorgeeft. Het gedrag van worktrees verandert er niet door.
func NewPromptService(workspace *Workspace, store PromptStore, worktrees *WorktreeService) *PromptService {
	s := &PromptService{workspace: workspace, store: store}
	if worktrees != nil {
		worktrees.prompts = s
	}

	return s
}

// recordTask bewaart de opdracht van de agent-branches. Een fout houdt het maken van de agent niet tegen;
// hij komt in het log.
func (s *PromptService) recordTask(ctx context.Context, root, task string, branches []string) {
	task = textutil.Cut(redact.Secrets(strings.TrimSpace(task)), MaxPromptText)
	if s == nil || task == "" {
		return
	}

	main, err := s.workspace.mainWorktree(ctx, root)
	if err == nil {
		err = s.add(main, task, branches)
	}
	if err != nil {
		slog.Warn("prompts", "action", "record task", "error", err)
	}
}

// add zet de opdracht bij elke branch in de lijst van de repository met hoofdwerkmap main.
func (s *PromptService) add(main, task string, branches []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	records, err := s.store.PromptRecords(main)
	if err != nil {
		return err
	}

	now := time.Now().UTC()
	for _, branch := range branches {
		// Een branch die er opnieuw met dezelfde naam komt, vervangt zijn oude regel.
		records = slices.DeleteFunc(records, func(r settings.PromptRecord) bool { return r.Branch == branch })
		records = append(records, settings.PromptRecord{Branch: branch, Task: task, Created: now})
	}
	if len(records) > MaxPromptRecords {
		records = records[len(records)-MaxPromptRecords:]
	}

	return s.store.SetPromptRecords(main, records)
}
