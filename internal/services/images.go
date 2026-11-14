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
		pair.addFile(root, path)
	case AreaUntracked:
		pair.contents = append(pair.contents, nil)
		pair.addFile(root, path)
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
	contents [][]byte
	tooLarge bool
	err      error
}

func (l *imageLoader) add(runner *git.Runner, ctx context.Context, root, spec string) {
	content, err := runner.BlobAt(ctx, root, spec, maxImageBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		l.tooLarge = true
	case err != nil && l.err == nil:
		l.err = err
	}
	l.contents = append(l.contents, content)
}

func (l *imageLoader) addFile(root, path string) {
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
	l.contents = append(l.contents, content)
}

func (l *imageLoader) result(mime string) (ImagePair, error) {
	if l.err != nil {
		return ImagePair{}, toError(l.err)
	}

	pair := ImagePair{TooLarge: l.tooLarge}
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
