package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode"

	"git-client-mx/internal/git"
)

// Patterns geeft de patronen die .gitattributes in de root aan Git LFS geeft. Dat werkt ook zonder
// git-lfs.
func (s *LFSService) Patterns(_ context.Context, root string) ([]string, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	patterns, err := s.workspace.git.LFSPatterns(root)
	if errors.Is(err, git.ErrAttributesNotRegular) {
		return nil, refusedLFS(".gitattributes is not a regular file")
	}
	if err != nil {
		return nil, toError(err)
	}

	return append([]string{}, patterns...), nil
}

// Track laat Git LFS pattern bewaren; met literal is het een bestandsnaam. Alleen .gitattributes
// verandert, niet gestaged. Zonder git-lfs is de fout lfs_missing; zonder het filter in de config
// lfs_refused, want dan zou het patroon niets doen.
func (s *LFSService) Track(ctx context.Context, root, pattern string, literal bool) error {
	switch {
	case strings.TrimSpace(pattern) == "":
		return invalidArgument("no pattern")
	case strings.IndexFunc(pattern, unicode.IsControl) >= 0:
		return invalidArgument("a pattern cannot contain control characters")
	case strings.HasPrefix(pattern, "-") || strings.HasPrefix(pattern, "#") || strings.HasPrefix(pattern, "!"):
		return refusedLFS(`a pattern cannot start with "-", "#" or "!"`)
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	version, err := runner.LFSVersion(ctx, root)
	if err != nil {
		return toError(err)
	}
	if version == "" {
		return &Error{Code: CodeLFSMissing}
	}
	// git-lfs schrijft ook door een link heen; dat weigert Patterns.
	if _, err := s.Patterns(ctx, root); err != nil {
		return err
	}
	configured, err := runner.LFSFilterConfigured(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !configured {
		return refusedLFS(`Git LFS is not set up for your account: run "git lfs install" once in a terminal`)
	}

	return toError(runner.LFSTrack(ctx, root, pattern, literal))
}

// Untrack haalt pattern, zoals Patterns het noemt, uit .gitattributes, ook zonder git-lfs. Wat al in
// Git LFS gecommit is, blijft zo tot het opnieuw gestaged wordt.
func (s *LFSService) Untrack(ctx context.Context, root, pattern string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	patterns, err := s.Patterns(ctx, root)
	if err != nil {
		return err
	}
	if !slices.Contains(patterns, pattern) {
		return &Error{Code: CodeNotFound, Detail: pattern + " is not tracked in .gitattributes"}
	}

	return toError(s.workspace.git.LFSUntrack(root, pattern))
}

func refusedLFS(why string) error {
	return &Error{Code: CodeLFSRefused, Detail: why}
}
