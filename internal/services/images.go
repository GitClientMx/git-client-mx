package services

import (
	"context"
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"git-client-mx/internal/git"
)

// ImagePair is een afbeelding voor en na een wijziging, als data-URL; leeg als die kant er niet
// is. TooLarge: een van de twee is te groot om te tonen.
type ImagePair struct {
	Before   string `json:"before"`
	After    string `json:"after"`
	TooLarge bool   `json:"tooLarge"`
	// LFSMissing: een kant staat in Git LFS en is niet gedownload; er is dan alleen de pointer, en
	// die kant ontbreekt hier. De weergave wijst naar Pull LFS files.
	LFSMissing bool `json:"lfsMissing"`
}

// maxImageBytes is de grootste afbeelding die als data-URL naar de frontend gaat.
const maxImageBytes = 8 << 20

var imageTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".ico":  "image/x-icon",
	// Als <img> voert een browser geen scripts in een SVG uit.
	".svg": "image/svg+xml",
}

func imageType(path string) (string, bool) {
	mime, ok := imageTypes[strings.ToLower(filepath.Ext(path))]

	return mime, ok
}

// Images geeft een gewijzigde afbeelding voor en na, zoals Diff dat voor tekst doet.
func (s *ChangesService) Images(ctx context.Context, root, path, origPath string, area DiffArea) (ImagePair, error) {
	if err := s.check(root, []string{path}); err != nil {
		return ImagePair{}, err
	}
	if origPath != "" {
		if err := validPath(origPath); err != nil {
			return ImagePair{}, err
		}
	}
	mime, ok := imageType(path)
	if !ok {
		return ImagePair{}, invalidArgument("not an image: " + path)
	}

	old := path
	if origPath != "" {
		old = origPath
	}

	var pair imageLoader
	switch area {
	case AreaStaged:
		pair.add(s.workspace.git, ctx, root, "HEAD:"+old)
		pair.add(s.workspace.git, ctx, root, ":"+path)
	case AreaUnstaged:
		pair.add(s.workspace.git, ctx, root, ":"+path)
		pair.addFile(s.workspace.git, ctx, root, path)
	case AreaUntracked:
		pair.contents = append(pair.contents, nil)
		pair.addFile(s.workspace.git, ctx, root, path)
	default:
		return ImagePair{}, invalidArgument("unknown area: " + string(area))
	}

	return pair.result(mime)
}

// CommitImages geeft een afbeelding voor en na een commit (ten opzichte van de eerste ouder).
func (s *HistoryService) CommitImages(ctx context.Context, root, hash, path, origPath string) (ImagePair, error) {
	if err := s.workspace.require(root); err != nil {
		return ImagePair{}, err
	}
	if err := validPath(path); err != nil {
		return ImagePair{}, err
	}
	if origPath != "" {
		if err := validPath(origPath); err != nil {
			return ImagePair{}, err
		}
	}
	mime, ok := imageType(path)
	if !ok {
		return ImagePair{}, invalidArgument("not an image: " + path)
	}

	parents, err := s.workspace.git.Parents(ctx, root, hash)
	if err != nil {
		return ImagePair{}, toError(err)
	}

	old := path
	if origPath != "" {
		old = origPath
	}

	var pair imageLoader
	if len(parents) > 0 {
		pair.add(s.workspace.git, ctx, root, parents[0]+":"+old)
	} else {
		pair.contents = append(pair.contents, nil)
	}
	pair.add(s.workspace.git, ctx, root, hash+":"+path)

	return pair.result(mime)
}

// imageLoader verzamelt de twee kanten; de eerste fout blijft bewaard.
type imageLoader struct {
	contents   [][]byte
	tooLarge   bool
	lfsMissing bool
	err        error
}

func (l *imageLoader) add(runner *git.Runner, ctx context.Context, root, spec string) {
	content, err := runner.BlobAt(ctx, root, spec, maxImageBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		l.tooLarge = true
	case err != nil && l.err == nil:
		l.err = err
	}
	l.contents = append(l.contents, l.resolveLFS(runner, ctx, root, content))
}

// resolveLFS vervangt een LFS-pointer door het object uit de lokale opslag van git-lfs. Is dat er
// niet, dan ontbreekt die kant en onthoudt de loader dat. Elke andere inhoud blijft zoals hij is.
func (l *imageLoader) resolveLFS(runner *git.Runner, ctx context.Context, root string, content []byte) []byte {
	if len(content) == 0 || len(content) > git.MaxLFSPointerSize {
		return content
	}
	pointer, ok := git.ParseLFSPointer(string(content))
	if !ok {
		return content
	}

	object, found, err := runner.LFSObject(ctx, root, pointer.Oid, maxImageBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		l.tooLarge = true

		return nil
	case err != nil:
		if l.err == nil {
			l.err = err
		}

		return nil
	case !found:
		l.lfsMissing = true

		return nil
	}

	return object
}

func (l *imageLoader) addFile(runner *git.Runner, ctx context.Context, root, path string) {
	full := filepath.Join(root, filepath.FromSlash(path))
	info, err := os.Stat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		l.contents = append(l.contents, nil)

		return
	case err != nil:
		l.err = err
		l.contents = append(l.contents, nil)

		return
	case info.Size() > maxImageBytes:
		l.tooLarge = true
		l.contents = append(l.contents, nil)

		return
	}

	content, err := os.ReadFile(full)
	if err != nil && l.err == nil {
		l.err = err
	}
	// Zonder git-lfs of voor het ophalen staat in de werkmap de pointer.
	l.contents = append(l.contents, l.resolveLFS(runner, ctx, root, content))
}

func (l *imageLoader) result(mime string) (ImagePair, error) {
	if l.err != nil {
		return ImagePair{}, toError(l.err)
	}

	pair := ImagePair{TooLarge: l.tooLarge, LFSMissing: l.lfsMissing}
	if len(l.contents) > 0 && l.contents[0] != nil {
		pair.Before = dataURL(mime, l.contents[0])
	}
	if len(l.contents) > 1 && l.contents[1] != nil {
		pair.After = dataURL(mime, l.contents[1])
	}

	return pair, nil
}

func dataURL(mime string, content []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(content)
}
