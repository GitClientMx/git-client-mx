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

	"git-client-mx/internal/git"
	"git-client-mx/internal/trash"
)

// Foutcodes. Ze zijn stabiel: de frontend vertaalt ze naar een melding voor de gebruiker.
const (
	CodeInvalidArgument = "invalid_argument"
	CodeGitNotFound     = "git_not_found"
	CodeNotFound        = "not_found"
	CodeNotRepository   = "not_repository"
	CodeNotOpen         = "not_open"
	CodeNothingToCommit = "nothing_to_commit"
	CodeInvalidBranch   = "invalid_branch_name"
	CodeNotMerged       = "not_merged"
	CodeNoUpstream      = "no_upstream"
	CodeNoRemote        = "no_remote"
	CodeDetached        = "detached"
	CodeNeedsStrategy   = "needs_strategy"
	CodePushRejected    = "push_rejected"
	CodeConflict        = "conflict"
	CodeBusy            = "busy"
	CodeStaleDiff       = "stale_diff"
	CodePartial         = "partial_not_supported"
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
	// CodeStaleStash: de lijst met stashes is intussen veranderd; laad hem opnieuw.
	CodeStaleStash  = "stale_stash"
	CodeGitFailed   = "git_failed"
	CodeUnsupported = "unsupported"
	CodeAborted     = "aborted"
	CodeCancelled   = "cancelled"
	CodeInternal    = "internal"
)

// Error is een fout zoals de frontend hem krijgt. Wails zet hem als JSON in `cause` van de
// afgewezen promise.
type Error struct {
	// Code is bedoeld om op te reageren; zie de constanten hierboven.
	Code string `json:"code"`
	// Detail is voor wie wil weten wat er precies misging, zoals de melding van git.
	Detail string `json:"detail,omitempty"`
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

// toError zet een fout uit de lagen eronder om naar een *Error voor de frontend.
func toError(err error) error {
	if err == nil {
		return nil
	}

	var serviceErr *Error
	if errors.As(err, &serviceErr) {
		return serviceErr
	}

	var gitErr *git.Error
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
	case errors.Is(err, git.ErrStaleStash):
		return &Error{Code: CodeStaleStash}
	case errors.Is(err, trash.ErrUnsupported):
		return &Error{Code: CodeUnsupported, Detail: err.Error()}
	case errors.Is(err, trash.ErrAborted):
		return &Error{Code: CodeAborted}
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodeNotFound, Detail: err.Error()}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return &Error{Code: CodeCancelled}
	case errors.As(err, &gitErr) && git.BlockedByLocalChanges(gitErr.Stderr):
		return &Error{Code: CodeLocalChanges, Detail: gitErr.Stderr}
	case errors.As(err, &gitErr):
		return &Error{Code: CodeGitFailed, Detail: gitErr.Stderr}
	default:
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
}
