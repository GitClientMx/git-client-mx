package services

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Wat je met een bestand of map in Browse files kunt (canvas D14): zien waar de commit staat en wat er met het pad
// gebeurde, een versie terugzetten in de werkmap, en een kopie opslaan.

// MaxSaveCopyBytes is het grootste bestand dat SaveCopy schrijft.
const MaxSaveCopyBytes = 512 << 20

// browseInfoCommits is hoeveel commits BrowseInfo bij een pad noemt.
const browseInfoCommits = 3

// PathCommit is een commit in de geschiedenis van een bestand of map.
type PathCommit struct {
	Hash    string    `json:"hash"`
	Subject string    `json:"subject"`
	When    time.Time `json:"when"`
}

// BrowseInfo zegt waar een commit staat ten opzichte van HEAD, en wat er met een bestand of map gebeurde.
type BrowseInfo struct {
	// Latest is waar als de commit die van HEAD is.
	Latest bool `json:"latest"`
	// Branch is de branch van HEAD; leeg als HEAD detached is.
	Branch string `json:"branch"`
	// Behind is het aantal commits op HEAD die niet in de commit zitten.
	Behind int `json:"behind"`
	// Commit is de commit zelf: het onderwerp en wanneer.
	Commit PathCommit `json:"commit"`
	// Commits zijn de nieuwste commits tot en met de commit die het pad raakten (hoogstens drie), de nieuwste eerst;
	// Total is hoeveel het er zijn.
	Commits []PathCommit `json:"commits"`
	Total   int          `json:"total"`
	// Since telt de commits na de commit (tot HEAD) die het pad raakten; Added en Deleted de regels die er sindsdien
	// in het pad bij kwamen en af gingen.
	Since   int `json:"since"`
	Added   int `json:"added"`
	Deleted int `json:"deleted"`
}

// Info zegt waar commit hash staat ten opzichte van HEAD, en wat er met item gebeurde (een bestand of map; "" is de hele boom): de laatste
// commits tot en met hash, en wat er sindsdien veranderde.
func (s *BrowseService) Info(ctx context.Context, root, hash, item string) (BrowseInfo, error) {
	if err := s.workspace.require(root); err != nil {
		return BrowseInfo{}, err
	}
	if !git.ValidHash(hash) {
		return BrowseInfo{}, invalidArgument("invalid revision")
	}
	item = strings.Trim(item, "/")
	if item != "" {
		if err := validPath(item); err != nil {
			return BrowseInfo{}, err
		}
	}

	runner := s.workspace.git
	info := BrowseInfo{Commits: []PathCommit{}}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return BrowseInfo{}, toError(err)
	}
	info.Branch = head.Branch
	info.Latest = head.Commit == hash

	own, err := runner.PathLog(ctx, root, hash, "", 1)
	if err != nil {
		return BrowseInfo{}, toError(err)
	}
	if len(own) == 1 {
		info.Commit = toPathCommit(own[0])
	}

	commits, err := runner.PathLog(ctx, root, hash, item, browseInfoCommits)
	if err != nil {
		return BrowseInfo{}, toError(err)
	}
	for _, commit := range commits {
		info.Commits = append(info.Commits, toPathCommit(commit))
	}
	if info.Total, err = runner.CountPath(ctx, root, hash, item); err != nil {
		return BrowseInfo{}, toError(err)
	}

	if info.Latest || head.Commit == "" {
		return info, nil
	}

	if info.Behind, err = runner.CountSince(ctx, root, hash); err != nil {
		return BrowseInfo{}, toError(err)
	}
	if info.Behind > 0 {
		if info.Since, err = runner.CountPath(ctx, root, hash+"..HEAD", item); err != nil {
			return BrowseInfo{}, toError(err)
		}
		if info.Since > 0 {
			if info.Added, info.Deleted, err = runner.LinesChanged(ctx, root, hash, "HEAD", item); err != nil {
				return BrowseInfo{}, toError(err)
			}
		}
	}

	return info, nil
}

func toPathCommit(commit git.PathCommit) PathCommit {
	return PathCommit{Hash: commit.Hash, Subject: commit.Subject, When: commit.When}
}

// Restore zet het bestand path in de werkmap terug zoals het in commit hash stond; de index blijft zoals hij was. Net
// als Discard is het ongedaan te maken, en bewaart het vangnet de werkmap ervoor.
func (s *BrowseService) Restore(ctx context.Context, root, hash, file string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if !git.ValidHash(hash) {
		return invalidArgument("invalid revision")
	}
	if err := validPath(file); err != nil {
		return err
	}
	if err := s.requireFile(ctx, root, hash, file); err != nil {
		return err
	}

	files, snapErr := s.workspace.snapshot(ctx, root, []string{file})
	s.workspace.safetySnapshot(ctx, root, SnapshotDiscard)

	if err := s.workspace.git.RestoreFrom(ctx, root, hash, []string{file}); err != nil {
		return toError(err)
	}

	if snapErr == nil {
		s.workspace.afterSnapshot(ctx, root, files)
		s.workspace.record(ctx, root, undoRecord{Kind: UndoDiscard, Title: "Restored \"" + file + "\" from " + git.ShortHash(hash), Files: files})
	}

	return nil
}

// SaveCopy schrijft het bestand path zoals het in commit hash stond naar target (uit de opslaan-dialoog): een absoluut
// pad, niet in een .git-map. Een bestaand bestand wordt overschreven (de dialoog vroeg daar al om).
func (s *BrowseService) SaveCopy(ctx context.Context, root, hash, file, target string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if !git.ValidHash(hash) {
		return invalidArgument("invalid revision")
	}
	if err := validPath(file); err != nil {
		return err
	}
	if err := validCopyTarget(file, target); err != nil {
		return err
	}

	data, err := s.workspace.git.BlobAt(ctx, root, hash+":"+file, MaxSaveCopyBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		return invalidArgument("the file is too large to save a copy of")
	case err != nil:
		return toError(err)
	case data == nil:
		return &Error{Code: CodeNotFound, Detail: file}
	}

	return toError(os.WriteFile(target, data, 0o644)) //nolint:gosec // Een kopie die de gebruiker zelf ergens neerzet.
}

// requireFile geeft not_found als path in commit hash geen bestand (of symlink) is.
func (s *BrowseService) requireFile(ctx context.Context, root, hash, file string) error {
	dir := path.Dir(file)
	if dir == "." {
		dir = ""
	}
	entries, err := s.workspace.git.ListBrowse(ctx, root, hash, dir)
	if err != nil {
		return toError(err)
	}
	for _, entry := range entries {
		if entry.Path == file && (entry.Kind == git.BrowseFile || entry.Kind == git.BrowseSymlink) {
			return nil
		}
	}

	return &Error{Code: CodeNotFound, Detail: file}
}

// validCopyTarget controleert het doel van SaveCopy. De extensie van target moet die van het bestand in de repository zijn
// (de opslaan-dialoog stelt die voor): zo kan een aanroep geen `.bat` of `.lnk` schrijven uit een tekstbestand, en is dit
// de allowlist van PatchService.Save voor kopieën van willekeurige bestanden.
func validCopyTarget(file, target string) error {
	if target == "" || strings.ContainsRune(target, 0) || !filepath.IsAbs(target) {
		return invalidArgument("choose an absolute file path")
	}
	// Windows laat afsluitende punten en spaties weg en kent alternatieve datastromen: `x.txt.` en `x.txt:y.bat`.
	if base := filepath.Base(target); strings.HasSuffix(base, ".") || strings.HasSuffix(base, " ") || strings.Contains(base, ":") {
		return invalidArgument("choose a plain file name")
	}
	if !strings.EqualFold(filepath.Ext(target), path.Ext(file)) {
		return invalidArgument("save the copy with the extension of the file (" + path.Ext(file) + ")")
	}
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(target)), "/") {
		if strings.EqualFold(part, ".git") {
			return invalidArgument("do not save a copy inside a .git folder")
		}
	}

	return nil
}
