package services

import (
	"context"
	"errors"
	"slices"
	"sync"

	"git-client-mx/internal/git"
)

// EventSyncProgress meldt voortgang van fetch, pull of push; de data is een SyncProgress.
const EventSyncProgress = "sync:progress"

// Notifier stuurt een event naar de frontend. In de app is dat Wails; in tests een nep-versie.
type Notifier interface {
	Emit(name string, data any)
}

// SyncOperation is wat er gesynchroniseerd wordt.
type SyncOperation string

// De synchronisaties.
const (
	SyncFetch SyncOperation = "fetch"
	SyncPull  SyncOperation = "pull"
	SyncPush  SyncOperation = "push"
)

// SyncProgress is één voortgangsmelding.
type SyncProgress struct {
	Root      string        `json:"root"`
	Operation SyncOperation `json:"operation"`
	// Phase is wat git doet, zoals "Receiving objects"; leeg als de regel geen fase had.
	Phase string `json:"phase"`
	// Percent is 0 tot en met 100, of -1 zonder percentage.
	Percent int    `json:"percent"`
	Text    string `json:"text"`
}

// PullStrategy zegt hoe pull eigen en binnenkomende commits samenvoegt.
type PullStrategy string

// De strategieën.
const (
	// PullAuto volgt pull.rebase uit de config; staat die niet ingesteld en zijn de branches
	// uit elkaar gelopen, dan is de fout needs_strategy.
	PullAuto   PullStrategy = ""
	PullMerge  PullStrategy = "merge"
	PullRebase PullStrategy = "rebase"
)

// PullOutcome is wat een pull deed.
type PullOutcome string

// De uitkomsten.
const (
	PullUpToDate    PullOutcome = "up-to-date"
	PullFastForward PullOutcome = "fast-forward"
	PullMerged      PullOutcome = "merged"
	PullRebased     PullOutcome = "rebased"
)

// SyncService haalt op, pullt en pusht. Per repository loopt er hoogstens één tegelijk.
type SyncService struct {
	workspace *Workspace
	notifier  Notifier

	mu   sync.Mutex
	busy map[string]bool
}

// NewSyncService maakt een SyncService. notifier mag nil zijn; dan is er geen voortgang.
func NewSyncService(workspace *Workspace, notifier Notifier) *SyncService {
	return &SyncService{workspace: workspace, notifier: notifier, busy: map[string]bool{}}
}

// Fetch haalt alle remotes op. Annuleren (via de context) stopt git.
func (s *SyncService) Fetch(ctx context.Context, root string) error {
	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	return toError(s.workspace.git.Fetch(ctx, root, s.progress(root, SyncFetch)))
}

// Pull haalt de upstream op en brengt de huidige branch bij: vooruitzetten als dat kan, anders
// mergen of rebasen volgens strategy. Met remember wordt de gekozen strategie als pull.rebase in
// de config van de repository bewaard.
func (s *SyncService) Pull(ctx context.Context, root string, strategy PullStrategy, remember bool) (PullOutcome, error) {
	release, err := s.acquire(root)
	if err != nil {
		return "", err
	}
	defer release()

	runner := s.workspace.git

	upstream, remote, err := runner.Upstream(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if err := runner.FetchRemote(ctx, root, remote, s.progress(root, SyncPull)); err != nil {
		return "", toError(err)
	}

	ahead, behind, err := runner.AheadBehind(ctx, root, upstream)
	if err != nil {
		return "", toError(err)
	}
	if behind == 0 {
		return PullUpToDate, nil
	}
	if ahead == 0 {
		return PullFastForward, toError(runner.FastForward(ctx, root, upstream))
	}

	strategy, err = s.resolveStrategy(ctx, root, strategy, remember)
	if err != nil {
		return "", err
	}

	if strategy == PullRebase {
		return PullRebased, s.mergeError(ctx, root, runner.Rebase(ctx, root, upstream))
	}

	return PullMerged, s.mergeError(ctx, root, runner.Merge(ctx, root, upstream))
}

// Push pusht de huidige branch. Zonder upstream gaat hij naar origin (of de enige remote) en
// wordt daar de upstream.
func (s *SyncService) Push(ctx context.Context, root string) error {
	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	_, _, err = runner.Upstream(ctx, root)
	switch {
	case err == nil:
		return toError(runner.Push(ctx, root, "", false, s.progress(root, SyncPush)))
	case !errors.Is(err, git.ErrNoUpstream):
		return toError(err)
	}

	remotes, err := runner.Remotes(ctx, root)
	if err != nil {
		return toError(err)
	}

	var remote string
	switch {
	case slices.Contains(remotes, "origin"):
		remote = "origin"
	case len(remotes) == 1:
		remote = remotes[0]
	default:
		return &Error{Code: CodeNoRemote}
	}

	return toError(runner.Push(ctx, root, remote, true, s.progress(root, SyncPush)))
}

func (s *SyncService) resolveStrategy(ctx context.Context, root string, strategy PullStrategy, remember bool) (PullStrategy, error) {
	runner := s.workspace.git

	if strategy != PullAuto {
		if remember {
			if err := runner.SetPullRebase(ctx, root, strategy == PullRebase); err != nil {
				return "", toError(err)
			}
		}

		return strategy, nil
	}

	configured, err := runner.PullRebase(ctx, root)
	if err != nil {
		return "", toError(err)
	}

	switch configured {
	case "":
		return "", &Error{Code: CodeNeedsStrategy}
	case "false":
		return PullMerge, nil
	default:
		// "true", "merges" en "interactive": rebasen. Interactief kan hier niet; dan gewoon.
		return PullRebase, nil
	}
}

// mergeError maakt van een mislukte merge of rebase met conflicten de fout conflict: de repository
// staat dan midden in een merge of rebase, en de gebruiker moet de conflicten oplossen.
func (s *SyncService) mergeError(ctx context.Context, root string, err error) error {
	if err == nil {
		return nil
	}

	status, statusErr := s.workspace.git.Status(ctx, root)
	if statusErr == nil && slices.ContainsFunc(status.Files, func(f git.FileStatus) bool { return f.Conflict != git.ConflictNone }) {
		return &Error{Code: CodeConflict}
	}

	return toError(err)
}

func (s *SyncService) progress(root string, operation SyncOperation) func(git.Progress) {
	if s.notifier == nil {
		return nil
	}

	return func(p git.Progress) {
		s.notifier.Emit(EventSyncProgress, SyncProgress{Root: root, Operation: operation, Phase: p.Phase, Percent: p.Percent, Text: p.Text})
	}
}

// acquire zorgt dat er per repository maar één synchronisatie tegelijk loopt.
func (s *SyncService) acquire(root string) (func(), error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.busy[root] {
		return nil, &Error{Code: CodeBusy}
	}
	s.busy[root] = true

	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, root)
	}, nil
}
