// Package services is de API van de app: de methodes hier worden via Wails-bindings aan de
// frontend gegeven en zijn later ook de basis voor de MCP-server.
//
// Het package weet niets van Wails. Wat wel Wails nodig heeft (dialogen, vensters) staat in
// internal/desktop.
package services

import (
	"context"
	"errors"
	"io/fs"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/trash"
)

// Foutcodes. Ze zijn stabiel: de frontend vertaalt ze naar een melding voor de gebruiker.
const (
	CodeInvalidArgument = "invalid_argument"
	// CodeUnknownRevision: geen commit, branch of tag met de naam die de gebruiker typte.
	CodeUnknownRevision = "unknown_revision"
	CodeGitNotFound     = "git_not_found"
	CodeNotFound        = "not_found"
	CodeNotRepository   = "not_repository"
	CodeFolderRemoved   = "folder_removed"
	CodeNotOpen         = "not_open"
	CodeNothingToCommit = "nothing_to_commit"
	CodeInvalidBranch   = "invalid_branch_name"
	CodeNotMerged       = "not_merged"
	CodeNoUpstream      = "no_upstream"
	CodeNoRemote        = "no_remote"
	CodeDetached        = "detached"
	CodeNeedsStrategy   = "needs_strategy"
	CodePushRejected    = "push_rejected"
	// CodeStalePush: de lokale of de remote branch is veranderd sinds het voorbeeld van de force push.
	CodeStalePush = "stale_push"
	// CodePushElsewhere: een gewone push gaat niet naar de upstream, dus forceren daarheen mag niet.
	CodePushElsewhere = "push_elsewhere"
	// CodeTagOnRemote: de remote heeft onder die naam al een andere tag. CodeTagRejected: de remote weigerde de tag of
	// het verwijderen ervan, zoals bij een beschermde tag.
	CodeTagOnRemote = "tag_on_remote"
	CodeTagRejected = "tag_rejected"
	CodeConflict    = "conflict"
	CodeBusy        = "busy"
	CodeStaleDiff   = "stale_diff"
	CodePartial     = "partial_not_supported"
	// CodeStaleFile: het bestand is op schijf veranderd sinds de editor het las.
	CodeStaleFile = "stale_file"
	// CodeOperationInProgress: er loopt al een merge, rebase, cherry-pick of revert.
	CodeOperationInProgress = "operation_in_progress"
	CodeNoOperation         = "no_operation"
	// CodeEmptyStep: na het oplossen voegt de huidige commit van een rebase niets meer toe.
	CodeEmptyStep        = "empty_step"
	CodeNotConflicted    = "not_conflicted"
	CodeMarkersRemaining = "markers_remaining"
	// CodeLocalChanges: git weigert omdat lokale wijzigingen overschreven zouden worden. Opbergen
	// (StashService.Push) en opnieuw proberen lost het op.
	CodeLocalChanges   = "local_changes"
	CodeNothingToStash = "nothing_to_stash"
	// CodeStashNeedsStaged: de gekozen regels bouwen voort op gestagede wijzigingen.
	CodeStashNeedsStaged = "stash_needs_staged"
	// CodeStaleStash: de lijst met stashes is intussen veranderd; laad hem opnieuw.
	CodeStaleStash  = "stale_stash"
	CodeGitFailed   = "git_failed"
	CodeUnsupported = "unsupported"
	CodeAborted     = "aborted"
	CodeCancelled   = "cancelled"
	CodeInternal    = "internal"
	// CodeInUse: een ander programma heeft een bestand of map open (een terminal, editor of agent
	// die erin werkt), dus het kon niet naar de prullenbak. Sluiten en opnieuw proberen lost het op.
	CodeInUse = "in_use"
)

// CodeInvalidRegex betekent dat git de reguliere expressie van een zoekopdracht in de historie
// niet kon lezen (HistoryQuery.ContentRegex); Detail zegt waarom, zoals "Unmatched ( or \(".
const CodeInvalidRegex = "invalid_regex"

// Foutcodes rond logins, SSH-sleutels en identiteit.
const (
	// CodeAuthFailed: de remote liet de gebruiker niet binnen (een login of SSH-sleutel). Remote
	// in de fout zegt welke; CredentialService.Forget en opnieuw proberen lost het vaak op.
	CodeAuthFailed = "auth_failed"
	// CodeNoIdentity: committen kan niet zonder user.name en user.email (IdentityService).
	CodeNoIdentity     = "no_identity"
	CodeKeyExists      = "key_exists"
	CodeInvalidKeyName = "invalid_key_name"
)

// Foutcodes rond het adres van een remote, en van clone en init (CloneService).
const (
	// CodeHostUnknown: de host uit het adres is niet te vinden (een typfout, of geen netwerk).
	CodeHostUnknown = "host_unknown"
	// CodeRemoteNotFound: op het adres staat geen repository, of je hebt er geen toegang toe.
	CodeRemoteNotFound = "remote_not_found"
	// CodeRemoteUnreachable: de server van de remote antwoordde niet (hij staat uit, of er is geen
	// netwerk). Remote in de fout is de host, als git die noemde; later opnieuw proberen lost het op.
	CodeRemoteUnreachable = "remote_unreachable"
	// CodeDestinationExists: de map voor de nieuwe repository bestaat al en is niet leeg, of is
	// geen map.
	CodeDestinationExists = "destination_exists"
	// CodeAlreadyRepository: in de map staat al een repository; open hem in plaats van init.
	CodeAlreadyRepository = "already_repository"
	CodeInvalidFolderName = "invalid_folder_name"
	// CodeGeneratorFailed: de generator van een nieuw project (ng new, dotnet new, ...) eindigde met een fout. Detail is
	// het einde van zijn uitvoer.
	CodeGeneratorFailed = "generator_failed"
)

// Foutcodes van de cockpit voor worktrees en agents (WorktreeService).
const (
	// CodeWorktreeLocked: er draait nog een agent in de worktree (git worktree lock).
	CodeWorktreeLocked = "worktree_locked"
	// CodeWorktreeDirty: de worktree heeft wijzigingen die niet gecommit zijn; met Force gaan ze
	// naar de prullenbak.
	CodeWorktreeDirty       = "worktree_dirty"
	CodeWorktreeExists      = "worktree_exists"
	CodeInvalidWorktreeName = "invalid_worktree_name"
	// CodeClaudeNotFound: Claude Code staat niet op het PATH.
	CodeClaudeNotFound = "claude_not_found"
	// CodeAgentNotFound: het programma van een andere agent dan Claude Code (Mistral Vibe, …) staat niet op het PATH;
	// Detail is de naam en het programma.
	CodeAgentNotFound = "agent_not_found"
	// CodeClaudeDesktopNotFound: Windows kent geen app voor claude://-links. Claude Desktop is er
	// niet, of registreert die links pas als hij een keer gestart is.
	CodeClaudeDesktopNotFound = "claude_desktop_not_found"
	// CodeClaudeScript: Claude Code is een batchbestand (claude.cmd) dat de app niet naar een
	// programma kon herleiden. Een opdracht gaat dan niet mee: daarvoor zou cmd.exe hem lezen.
	CodeClaudeScript = "claude_script"
	// CodeEditorNotFound: de editor uit de instellingen staat er niet (niet op het PATH, of een pad dat niet bestaat).
	CodeEditorNotFound = "editor_not_found"
	// CodeToolNotFound: de diff- of merge-tool uit de instellingen staat er niet (niet op het PATH, of een pad dat niet bestaat).
	CodeToolNotFound = "tool_not_found"
	// CodeToolFailed: de merge-tool sloot met een foutcode; er is niets veranderd. Detail is de melding van het systeem.
	CodeToolFailed = "tool_failed"
	// CodeNothingToMerge: de branch heeft geen eigen commits die nog niet in de basis zitten.
	CodeNothingToMerge = "nothing_to_merge"
	// CodeMergeAddsNothing: de branch (Detail) heeft eigen commits, maar hun inhoud staat al in de
	// basis; een merge zou een lege merge-commit zijn.
	CodeMergeAddsNothing = "merge_adds_nothing"
	// CodeSquashConflict: de squash merge zou conflicten geven; er is niets veranderd.
	CodeSquashConflict = "squash_conflict"
	// CodeSubmoduleRefused: een submodule is niet toegevoegd of verwijderd; Detail zegt waarom.
	CodeSubmoduleRefused = "submodule_refused"
	// CodeLFSRefused: Git LFS veranderde niet wat het bewaart; Detail zegt waarom.
	CodeLFSRefused = "lfs_refused"
	// CodeQueueNotReady: de branch staat in de merge-wachtrij, maar is nog niet klaar om te mergen.
	CodeQueueNotReady = "queue_not_ready"
	// CodeQueueStale: de basis of de branch verschoof sinds de test; de wachtrij test opnieuw.
	CodeQueueStale = "queue_stale"
	// CodeQueueAdversary: een tegenspeler vond een test die op deze branch faalt; Land weigert, LandAnyway niet (queue_adversary_gate.go).
	CodeQueueAdversary = "queue_adversary"
	// CodeNoQueueFeedback: de wachtrij vond (niet meer) iets dat de agent moet herstellen.
	CodeNoQueueFeedback = "no_queue_feedback"
	// CodeNoCIFailure: de forge meldt voor de commit van de agent geen falende CI-job.
	CodeNoCIFailure = "no_ci_failure"
	// CodeCommitHookFailed: de commit mislukte en er is een hook die hem kan tegenhouden; Detail is de uitvoer
	// van de hook, Remote de hooks die bestaan (pre-commit, commit-msg, …).
	CodeCommitHookFailed = "commit_hook_failed"
	// CodeParentNotMerged: de branch bouwt voort op een agent-branch die nog niet in de basis zit (Detail); merge die eerst.
	CodeParentNotMerged = "parent_not_merged"
	// CodeRewindHeadMoved: de worktree heeft sinds de snapshot een andere HEAD (een commit, reset of
	// checkout); terugspoelen zou de bestanden van twee stappen mengen. Zet de branch eerst terug met Reset.
	CodeRewindHeadMoved = "rewind_head_moved"
	// CodeGreenPublished: Back to last green zou de branch terugzetten over een commit die al op een remote staat (Detail).
	CodeGreenPublished = "green_published"
	// CodeSplitMismatch: de nieuwe commits leveren niet precies de oude boom op; de branch is niet verschoven.
	CodeSplitMismatch = "split_mismatch"
	// CodeForgeUnsupported: de forge achter de remote kan de app geen pull of merge request laten
	// maken (geen forge die de app kent, of Bitbucket).
	CodeForgeUnsupported = "forge_unsupported"
	// CodeForgeNoToken: er is geen token voor de forge, zoals bij een SSH-remote of zonder login
	// in de credential helper.
	CodeForgeNoToken = "forge_no_token"
	// CodeForgeNoAccess: de forge weigerde het token, of het token mag dit niet.
	CodeForgeNoAccess = "forge_no_access"
	// CodeForgeRequestExists: voor deze branch en basis is er al een open request.
	CodeForgeRequestExists = "forge_request_exists"
	// CodeForgeRejected: de forge weigerde de request met een eigen melding (Detail), zoals een
	// basis die niet bestaat.
	CodeForgeRejected = "forge_rejected"
)

// Error is een fout zoals de frontend hem krijgt. Wails zet hem als JSON in `cause` van de
// afgewezen promise.
type Error struct {
	// Code is bedoeld om op te reageren; zie de constanten hierboven.
	Code string `json:"code"`
	// Detail is voor wie wil weten wat er precies misging, zoals de melding van git.
	Detail string `json:"detail,omitempty"`
	// Remote is bij auth_failed de remote die weigerde: een URL, of "gebruiker@host" bij SSH. Bij
	// remote_unreachable is het de host die niet antwoordde.
	Remote string `json:"remote,omitempty"`
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Code
	}

	return e.Code + ": " + e.Detail
}

func invalidArgument(detail string) *Error {
	return &Error{Code: CodeInvalidArgument, Detail: detail}
}

// toError zet een fout uit de lagen eronder om naar een *Error voor de frontend. Detail en Remote gaan door
// redact: de stderr van git kan een remote-URL met een wachtwoord of token bevatten, en MCP geeft hem aan een agent.
func toError(err error) error {
	if err == nil {
		return nil
	}

	converted := convertError(err)

	var serviceErr *Error
	if !errors.As(converted, &serviceErr) {
		return converted
	}

	clean := *serviceErr
	clean.Detail = redact.Secrets(clean.Detail)
	clean.Remote = redact.Secrets(clean.Remote)

	return &clean
}

func convertError(err error) error {

	var serviceErr *Error
	if errors.As(err, &serviceErr) {
		return serviceErr
	}

	var gitErr *git.Error
	var regexErr *git.RegexError
	switch {
	case errors.Is(err, git.ErrGitNotFound):
		return &Error{Code: CodeGitNotFound}
	case errors.Is(err, git.ErrNotRepository):
		return &Error{Code: CodeNotRepository}
	case errors.Is(err, git.ErrNothingToCommit):
		return &Error{Code: CodeNothingToCommit}
	case errors.Is(err, git.ErrInvalidRevision):
		return &Error{Code: CodeInvalidArgument, Detail: err.Error()}
	case errors.Is(err, git.ErrInvalidBranchName):
		return &Error{Code: CodeInvalidBranch}
	case errors.Is(err, git.ErrNotMerged):
		return &Error{Code: CodeNotMerged}
	case errors.Is(err, git.ErrNoUpstream):
		return &Error{Code: CodeNoUpstream}
	case errors.Is(err, git.ErrDetached):
		return &Error{Code: CodeDetached}
	case errors.Is(err, git.ErrPushRejected):
		return &Error{Code: CodePushRejected}
	case errors.Is(err, git.ErrStaleDiff):
		return &Error{Code: CodeStaleDiff}
	case errors.Is(err, git.ErrPartialNotSupported):
		return &Error{Code: CodePartial}
	case errors.Is(err, git.ErrNoOperation):
		return &Error{Code: CodeNoOperation}
	case errors.Is(err, git.ErrOperationUnsupported):
		return &Error{Code: CodeUnsupported, Detail: err.Error()}
	case errors.Is(err, git.ErrNotConflicted):
		return &Error{Code: CodeNotConflicted}
	case errors.Is(err, git.ErrNothingToStash):
		return &Error{Code: CodeNothingToStash}
	case errors.Is(err, git.ErrStashNeedsStaged):
		return &Error{Code: CodeStashNeedsStaged}
	case errors.Is(err, git.ErrConflictedFiles):
		return &Error{Code: CodeConflict}
	case errors.Is(err, git.ErrSubmodulePath), errors.Is(err, git.ErrUnchangedPath), errors.Is(err, git.ErrStashWouldOverwrite):
		return &Error{Code: CodeInvalidArgument, Detail: strings.TrimPrefix(err.Error(), "git: ")}
	case errors.Is(err, git.ErrStaleStash):
		return &Error{Code: CodeStaleStash}
	case errors.As(err, &regexErr):
		return &Error{Code: CodeInvalidRegex, Detail: regexErr.Reason}
	case errors.Is(err, git.ErrNoMergeBase):
		return &Error{Code: CodeGitFailed, Detail: "the branches have no common history"}
	case errors.Is(err, trash.ErrUnsupported):
		return &Error{Code: CodeUnsupported, Detail: err.Error()}
	case errors.Is(err, trash.ErrAborted):
		return &Error{Code: CodeAborted}
	case errors.Is(err, trash.ErrInUse):
		return &Error{Code: CodeInUse}
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodeNotFound, Detail: err.Error()}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return &Error{Code: CodeCancelled}
	case errors.As(err, &gitErr) && git.BlockedByLocalChanges(gitErr.Stderr):
		return &Error{Code: CodeLocalChanges, Detail: gitErr.Stderr}
	case errors.As(err, &gitErr) && git.MissingIdentity(gitErr.Stderr):
		return &Error{Code: CodeNoIdentity, Detail: gitErr.Stderr}
	case errors.As(err, &gitErr):
		// Vóór de logins: ook een SSH-sleutel die niet laadt, kan "Permission denied" geven.
		if problem, ok := git.FindSigningProblem(gitErr.Stderr); ok {
			return signingError(problem, gitErr.Stderr)
		}
		if problem, ok := git.FindAuthProblem(gitErr.Stderr); ok {
			return &Error{Code: CodeAuthFailed, Detail: gitErr.Stderr, Remote: problem.Remote}
		}
		switch {
		case git.HostUnknown(gitErr.Stderr):
			return &Error{Code: CodeHostUnknown, Detail: gitErr.Stderr}
		case git.RemoteNotFound(gitErr.Stderr):
			return &Error{Code: CodeRemoteNotFound, Detail: gitErr.Stderr}
		}
		if host, ok := git.Unreachable(gitErr.Stderr); ok {
			return &Error{Code: CodeRemoteUnreachable, Detail: gitErr.Stderr, Remote: host}
		}
		return &Error{Code: CodeGitFailed, Detail: gitErr.Stderr}
	default:
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
}
