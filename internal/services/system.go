package services

import (
	"context"

	"git-client-mx/internal/git"
)

// GitInfo beschrijft de gevonden git-installatie.
type GitInfo struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	// Supported is onwaar als de versie ouder is dan Minimum.
	Supported bool   `json:"supported"`
	Minimum   string `json:"minimum"`
}

// SystemService geeft informatie over de omgeving van de app.
type SystemService struct {
	git *git.Runner
}

// NewSystemService maakt een SystemService.
func NewSystemService(runner *git.Runner) *SystemService {
	return &SystemService{git: runner}
}

// GitInfo zoekt git op en vraagt de versie op.
func (s *SystemService) GitInfo(ctx context.Context) (GitInfo, error) {
	path, err := s.git.Binary()
	if err != nil {
		return GitInfo{}, toError(err)
	}

	version, err := s.git.Version(ctx)
	if err != nil {
		return GitInfo{}, toError(err)
	}

	return GitInfo{
		Path:      path,
		Version:   version.Raw,
		Supported: version.AtLeast(git.MinimumVersion),
		Minimum:   git.MinimumVersion.Raw,
	}, nil
}

// CommandLog geeft de laatste aanroepen van git door de app, de nieuwste eerst: voor het paneel
// Command log. Het log staat alleen in het geheugen en bevat geen wachtwoorden of tokens.
func (s *SystemService) CommandLog() []git.CommandEntry {
	return s.git.Commands().Entries()
}

// ClearCommandLog maakt het commandolog leeg.
func (s *SystemService) ClearCommandLog() {
	s.git.Commands().Clear()
}
