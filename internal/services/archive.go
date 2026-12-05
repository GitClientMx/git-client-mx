package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Een kopie om mee te geven: de bestanden van een commit als archief (git archive), of geschiedenis in
// één bestand (git bundle). Beide schrijven eerst naar een tijdelijke map naast het doel, zodat een
// mislukte export een bestaand bestand niet half overschrijft.

// archiveFormats zijn de extensies van een archief met het formaat van git; langste eerst.
var archiveFormats = []struct{ suffix, format string }{
	{".tar.gz", "tar.gz"}, {".tgz", "tar.gz"}, {".tar", "tar"}, {".zip", "zip"},
}

// SaveArchive schrijft de bestanden van rev (een hash, branch of tag) naar file; de extensie bepaalt het
// formaat: .zip, .tar, .tar.gz of .tgz.
func (s *PatchService) SaveArchive(ctx context.Context, root, rev, file string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if err := validExportFile(file); err != nil {
		return err
	}
	lower := strings.ToLower(file)
	at := slices.IndexFunc(archiveFormats, func(f struct{ suffix, format string }) bool { return strings.HasSuffix(lower, f.suffix) })
	if at < 0 {
		return invalidArgument("an archive ends in .zip, .tar, .tar.gz or .tgz")
	}

	commit, err := s.workspace.git.ResolveCommit(ctx, root, rev)
	if err != nil {
		return toError(err)
	}

	return writeBeside(file, func(temp string) error {
		return s.workspace.git.Archive(ctx, root, commit, archiveFormats[at].format, temp)
	})
}

// SaveBundle schrijft een bundle naar file (.bundle): met een lege ref alle lokale branches en tags,
// anders alleen die ref, voluit (refs/heads/…, refs/tags/… of refs/remotes/…).
func (s *PatchService) SaveBundle(ctx context.Context, root, ref, file string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if err := validExportFile(file); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(file), ".bundle") {
		return invalidArgument("a bundle ends in .bundle")
	}
	if ref != "" {
		known := slices.ContainsFunc([]string{"refs/heads/", "refs/tags/", "refs/remotes/"}, func(p string) bool { return strings.HasPrefix(ref, p) })
		if !known || !s.workspace.git.RefExists(ctx, root, ref) {
			return invalidArgument("not a branch or tag: " + ref)
		}
	}

	return writeBeside(file, func(temp string) error {
		return s.workspace.git.Bundle(ctx, root, ref, temp)
	})
}

// validExportFile controleert waar een export komt: een absoluut pad buiten .git.
func validExportFile(file string) error {
	if file == "" || strings.ContainsRune(file, 0) || !filepath.IsAbs(file) {
		return invalidArgument("choose an absolute file path")
	}
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(file)), "/") {
		if strings.EqualFold(part, ".git") {
			return invalidArgument("do not save inside a .git folder")
		}
	}

	return nil
}

// writeBeside laat write een bestand maken in een tijdelijke map naast file en zet het dan op zijn
// plaats.
func writeBeside(file string, write func(temp string) error) error {
	dir, err := os.MkdirTemp(filepath.Dir(file), ".git-client-mx-export-*")
	if err != nil {
		return toError(err)
	}
	defer func() { _ = os.RemoveAll(dir) }() // Leeg na het verplaatsen; anders de mislukte poging.

	temp := filepath.Join(dir, filepath.Base(file))
	if err := write(temp); err != nil {
		return toError(err)
	}

	return toError(os.Rename(temp, file))
}
