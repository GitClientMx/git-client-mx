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
)

// Foutcodes. Ze zijn stabiel: de frontend vertaalt ze naar een melding voor de gebruiker.
const (
	CodeInvalidArgument = "invalid_argument"
	CodeGitNotFound     = "git_not_found"
	CodeNotFound        = "not_found"
	CodeNotRepository   = "not_repository"
	CodeGitFailed       = "git_failed"
	CodeCancelled       = "cancelled"
	CodeInternal        = "internal"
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

// toError zet een fout uit internal/git om naar een *Error voor de frontend.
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
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodeNotFound, Detail: err.Error()}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return &Error{Code: CodeCancelled}
	case errors.As(err, &gitErr):
		return &Error{Code: CodeGitFailed, Detail: gitErr.Stderr}
	default:
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
}
