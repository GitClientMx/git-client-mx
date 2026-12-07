package services

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/chatlog"
	"git-client-mx/internal/git"
)

// Transcripten van Claude Code bij commits (roadmap 106). Claude Code ruimt oude transcripten zelf op; de app kopieert
// daarom, als de gebruiker dat aanzet, het stuk gesprek waarin een commit ontstond naar zijn eigen map. Niet naar git:
// een note kan gepusht worden. Standaard uit.
//
// Een commit hoort bij een gesprek als git in dat transcript zijn hash toonde en de commit rond dat moment gemaakt is.
// Wie de commit later herschrijft (amend, rebase) krijgt een andere hash en dus geen gesprek.

// commitSlack is hoeveel de tijd van de commit en die van de regel in het transcript mogen verschillen.
const commitSlack = 10 * time.Minute

// TranscriptSettings bewaart of de gebruiker het kopiëren aanzette.
type TranscriptSettings interface {
	CopyTranscripts() (bool, error)
	SetCopyTranscripts(on bool) error
}

// TranscriptStatus is wat Instellingen toont.
type TranscriptStatus struct {
	Enabled bool `json:"enabled"`
	// Count is hoeveel uittreksels er bewaard zijn.
	Count int `json:"count"`
}

// TranscriptService kopieert en toont de uittreksels.
type TranscriptService struct {
	workspace *Workspace
	settings  TranscriptSettings
	excerpts  *chatlog.Excerpts
	// projects is de map met transcripten van Claude Code; daarbuiten leest de app niets.
	projects string

	// mu laat één keer tegelijk zoeken; read is van elk gelezen transcript de grootte en tijd, per repository.
	mu   sync.Mutex
	read map[string]chatlog.Transcript
}

// NewTranscriptService maakt de service. dir is de map voor de uittreksels, projects die van Claude Code.
func NewTranscriptService(workspace *Workspace, settings TranscriptSettings, dir, projects string) *TranscriptService {
	return &TranscriptService{workspace: workspace, settings: settings, excerpts: chatlog.NewExcerpts(dir), projects: projects, read: map[string]chatlog.Transcript{}}
}

// KeepCopyingTranscripts kopieert om de zoveel tijd van elke open repository, zodat een gesprek er staat voordat Claude
// Code het opruimt. Een functie en geen methode: Wails maakt van elke methode van een service een binding.
func KeepCopyingTranscripts(ctx context.Context, service *TranscriptService, every time.Duration) {
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				service.copyOpen(ctx)
			}
		}
	}()
}

// Status zegt of het kopiëren aanstaat en hoeveel er bewaard is.
func (s *TranscriptService) Status(_ context.Context) (TranscriptStatus, error) {
	enabled, err := s.settings.CopyTranscripts()
	if err != nil {
		return TranscriptStatus{}, toError(err)
	}

	count, err := s.excerpts.Count()
	if err != nil {
		return TranscriptStatus{}, toError(err)
	}

	return TranscriptStatus{Enabled: enabled, Count: count}, nil
}

// SetEnabled zet het kopiëren aan of uit. Aanzetten kopieert meteen van de open repositories; uitzetten laat wat er al
// is staan.
func (s *TranscriptService) SetEnabled(ctx context.Context, enabled bool) (TranscriptStatus, error) {
	if err := s.settings.SetCopyTranscripts(enabled); err != nil {
		return TranscriptStatus{}, toError(err)
	}
	s.copyOpen(ctx)

	return s.Status(ctx)
}

// Excerpt geeft het gesprek bij commit, of nil. Staat het er nog niet en staat het kopiëren aan, dan zoekt de app eerst.
func (s *TranscriptService) Excerpt(ctx context.Context, root, commit string) (*chatlog.Excerpt, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if !git.ValidHash(commit) || commit == git.UncommittedHash {
		return nil, nil
	}

	excerpt, err := s.excerpts.Get(commit)
	if errors.Is(err, chatlog.ErrNotFound) {
		if err := s.copy(ctx, root); err != nil {
			return nil, toError(err)
		}
		excerpt, err = s.excerpts.Get(commit)
	}
	if errors.Is(err, chatlog.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, toError(err)
	}

	return &excerpt, nil
}

// Delete wist het uittreksel van een commit.
func (s *TranscriptService) Delete(_ context.Context, commit string) error {
	if err := s.excerpts.Delete(commit); err != nil {
		return toError(err)
	}

	return nil
}

// DeleteAll wist alle uittreksels.
func (s *TranscriptService) DeleteAll(ctx context.Context) (TranscriptStatus, error) {
	if err := s.excerpts.DeleteAll(); err != nil {
		return TranscriptStatus{}, toError(err)
	}

	return s.Status(ctx)
}

func (s *TranscriptService) copyOpen(ctx context.Context) {
	s.workspace.mu.Lock()
	var roots []string
	for root := range s.workspace.open {
		roots = append(roots, root)
	}
	s.workspace.mu.Unlock()

	for _, root := range roots {
		if err := s.copy(ctx, root); err != nil {
			slog.Warn("transcripts: not copied", "error", err)
		}
	}
}

// copy leest de nieuwe en gewijzigde transcripten van de repository en bewaart de gesprekken bij zijn commits. Zonder
// toestemming leest het niets.
func (s *TranscriptService) copy(ctx context.Context, root string) error {
	enabled, err := s.settings.CopyTranscripts()
	if err != nil || !enabled {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil || len(worktrees) == 0 {
		return err
	}
	paths := make([]string, 0, len(worktrees))
	for _, worktree := range worktrees {
		paths = append(paths, worktree.Path)
	}

	// De hoofdwerkmap staat vooraan.
	transcripts, err := chatlog.Transcripts(s.projects, paths[0], slices.Clip(paths[1:]))
	if err != nil {
		return err
	}

	for _, transcript := range transcripts {
		if err := ctx.Err(); err != nil {
			return err
		}

		key := root + "\x00" + transcript.Name
		if before, ok := s.read[key]; ok && before.Size == transcript.Size && before.Modified.Equal(transcript.Modified) {
			continue
		}
		if err := s.copyOne(ctx, root, transcript); err != nil {
			// Een transcript dat niet te lezen is, hoort de rest niet tegen te houden.
			slog.Warn("transcripts: not read", "error", err)

			continue
		}
		s.read[key] = transcript
	}

	return nil
}

func (s *TranscriptService) copyOne(ctx context.Context, root string, transcript chatlog.Transcript) (err error) {
	file, err := chatlog.OpenTranscript(s.projects, transcript.Name)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()

	found, err := chatlog.ReadTranscript(file, transcript.Subagent)
	if err != nil {
		return err
	}

	for _, commit := range found {
		hash, ok := s.committed(ctx, root, commit)
		if !ok {
			continue
		}
		if err := s.excerpts.Add(hash, commit); err != nil {
			return err
		}
	}

	return nil
}

// committed geeft de volledige hash als de commit in de repository staat en rond het moment in het transcript gemaakt is.
// Een oude hash die alleen ter sprake kwam, valt zo af.
func (s *TranscriptService) committed(ctx context.Context, root string, found chatlog.Found) (string, bool) {
	result, err := s.workspace.git.Exec(ctx, root, true, "show", "--no-patch", "--format=%H %ct", found.Hash+"^{commit}", "--")
	if err != nil || result.ExitCode != 0 {
		return "", false
	}

	hash, seconds, ok := strings.Cut(strings.TrimSpace(string(result.Stdout)), " ")
	if !ok || !strings.HasPrefix(hash, found.Hash) {
		return "", false
	}
	unix, err := strconv.ParseInt(seconds, 10, 64)
	if err != nil || found.Time.Sub(time.Unix(unix, 0)).Abs() > commitSlack {
		return "", false
	}

	return hash, true
}
