package services

import (
	"context"
	"errors"
	"slices"

	"git-client-mx/internal/git"
)

// EventSyncProgress meldt voortgang van fetch, pull of push; de data is een SyncProgress.
const EventSyncProgress = "sync:progress"

// SyncOperation is wat er gesynchroniseerd wordt.
type SyncOperation string

// De synchronisaties.
const (
	SyncFetch SyncOperation = "fetch"
	SyncPull  SyncOperation = "pull"
	SyncPush  SyncOperation = "push"
	// SyncClone is een clone van CloneService; Root is dan de nieuwe map.
	SyncClone SyncOperation = "clone"
	// SyncSubmodules is het ophalen en bijwerken van submodules (SubmoduleService.Update).
	SyncSubmodules SyncOperation = "submodules"
	// SyncSubtree is een `git subtree` die iets ophaalt of verstuurt (SyncService.Subtree). Alle waarden staan in dit blok:
	// over twee bestanden verdeeld wisselt hun volgorde in de bindings per build.
	SyncSubtree SyncOperation = "subtree"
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
}

// NewSyncService maakt een SyncService. notifier mag nil zijn; dan is er geen voortgang.
func NewSyncService(workspace *Workspace, notifier Notifier) *SyncService {
	return &SyncService{workspace: workspace, notifier: notifierOrSilent(notifier)}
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

// FetchRemote haalt één remote op en ruimt zijn remote branches op die op de server weg zijn. Annuleren stopt git.
func (s *SyncService) FetchRemote(ctx context.Context, root, remote string) error {
	if err := git.CheckRemoteName(remote); err != nil {
		return invalidArgument(err.Error())
	}

	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	return toError(s.workspace.git.FetchRemote(ctx, root, remote, s.progress(root, SyncFetch)))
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

	// Om ongedaan te kunnen maken: HEAD ervoor.
	before, _ := runner.Head(ctx, root)
	title := "Pull from \"" + upstream + "\""

	if ahead == 0 {
		err := toError(runner.FastForward(ctx, root, upstream))
		s.workspace.afterOperation(ctx, root, UndoPull, title, before, err)

		return PullFastForward, err
	}

	strategy, err = s.resolveStrategy(ctx, root, strategy, remember)
	if err != nil {
		return "", err
	}

	outcome := PullMerged
	if strategy == PullRebase {
		outcome = PullRebased
		err = s.mergeError(ctx, root, runner.Rebase(ctx, root, upstream))
	} else {
		err = s.mergeError(ctx, root, runner.Merge(ctx, root, upstream, false))
	}
	s.workspace.afterOperation(ctx, root, UndoPull, title, before, err)

	return outcome, err
}

// BackgroundFetch is wat vanzelf ophalen deed.
type BackgroundFetch struct {
	// Fetched: minstens één remote is opgehaald. Onwaar zonder remotes, of als er geen antwoordde.
	Fetched bool `json:"fetched"`
	// Offline zijn de remotes waarvan de server niet antwoordde of niet te vinden was: hij staat uit,
	// of er is geen netwerk. Dat is geen fout; de volgende ronde probeert het weer.
	Offline []string `json:"offline"`
	// Untrusted: de repository heeft risicovolle config (zie RepositoryService.ConfigRisks) die de gebruiker nog niet
	// vertrouwt; er is niets opgehaald.
	Untrusted bool `json:"untrusted"`
}

// FetchInBackground haalt alle remotes op zonder iets te vragen, voor vanzelf ophalen, en zegt
// wat er opgehaald is: zonder remotes doet hij niets. Elke remote gaat apart, zodat een server die
// uit staat de andere niet tegenhoudt; zo'n remote komt in Offline, zonder fout. Loopt er al iets
// in de repository, dan is de fout busy; vraagt een remote om een wachtwoord, dan mislukt hij
// (auth_failed of git_failed) in plaats van een dialoog te tonen.
func (s *SyncService) FetchInBackground(ctx context.Context, root string) (BackgroundFetch, error) {
	release, err := s.acquire(root)
	if err != nil {
		return BackgroundFetch{Offline: []string{}}, err
	}
	defer release()

	return s.fetchQuietly(ctx, root)
}

// fetchQuietly is FetchInBackground zonder de claim op de repository: de aanroeper zorgt ervoor dat er niets anders in loopt
// (of dat de repository niet open is, zoals bij het ophalen van een hele groep).
func (s *SyncService) fetchQuietly(ctx context.Context, root string) (BackgroundFetch, error) {
	result := BackgroundFetch{Offline: []string{}}

	// Vanzelf ophalen start git zonder dat de gebruiker iets doet: met een niet-vertrouwde sshCommand of
	// credential.helper in de config zou dat een programma uit de repository starten.
	risks, err := s.workspace.untrustedConfig(ctx, root)
	if err != nil {
		return result, toError(err)
	}
	if len(risks) > 0 {
		result.Untrusted = true

		return result, nil
	}

	runner := s.workspace.git

	remotes, err := runner.FetchAllRemotes(ctx, root)
	if err != nil {
		return result, toError(err)
	}

	var failed error
	for _, remote := range remotes {
		err := toError(runner.FetchRemoteQuietly(ctx, root, remote))

		switch code := errorCode(err); code {
		case "":
			result.Fetched = true
		case CodeRemoteUnreachable, CodeHostUnknown:
			result.Offline = append(result.Offline, remote)
		case CodeCancelled:
			return result, err
		default:
			// Zoals fetch --all: de andere remotes nog wel, en daarna de eerste fout.
			if failed == nil {
				failed = err
			}
		}
	}

	return result, failed
}

// errorCode is de code van een fout uit toError; leeg zonder fout.
func errorCode(err error) string {
	var serviceErr *Error
	if errors.As(err, &serviceErr) {
		return serviceErr.Code
	}

	return ""
}

// Push pusht de huidige branch. Zonder upstream gaat hij naar de standaard-remote, anders origin (of de enige remote), en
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

	// De standaard-remote eerst (remote.pushDefault), dan origin, dan de enige.
	standard, err := runner.DefaultRemote(ctx, root)
	if err != nil {
		return toError(err)
	}

	var remote string
	switch {
	case standard != "" && slices.Contains(remotes, standard):
		remote = standard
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
	return s.workspace.conflictOr(ctx, root, err)
}

func (s *SyncService) progress(root string, operation SyncOperation) func(git.Progress) {
	return progressEvents(s.notifier, root, operation)
}

// acquire zorgt dat er per repository maar één synchronisatie (of merge of rebase) tegelijk loopt.
func (s *SyncService) acquire(root string) (func(), error) {
	return s.workspace.acquire(root)
}
