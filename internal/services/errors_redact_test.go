package services

import (
	"errors"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// De stderr van git kan een remote-URL met een wachtwoord bevatten; die mag niet ongemoeid in Error.Detail.
func TestToErrorRedactsDetail(t *testing.T) {
	err := toError(&git.Error{Stderr: "fatal: unable to access 'https://jan:ghp_abcdefghijklmnopqrstuvwxyz0123456789@host.example/r.git/': boom"})

	var serviceErr *Error
	if !errors.As(err, &serviceErr) {
		t.Fatalf("geen *Error: %v", err)
	}
	if strings.Contains(serviceErr.Detail, "ghp_") || !strings.Contains(serviceErr.Detail, "<redacted>") {
		t.Errorf("Detail is niet bewerkt: %q", serviceErr.Detail)
	}
}
