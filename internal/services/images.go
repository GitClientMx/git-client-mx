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

// imageSide is één versie van een afbeelding: de inhoud, of waarom die er niet is.
type imageSide struct {
	// content is nil als er niets te tonen is.
	content []byte
	// size is de grootte van het echte bestand, ook als het te groot is; bij Git LFS die uit de
	// pointer.
	size int64
	// missing: er is op die plek geen bestand.
	missing    bool
	tooLarge   bool
	lfsMissing bool
}

// readImageBlob leest de afbeelding spec (zoals "<hash>:pad") uit git, hoogstens maxImageBytes.
func readImageBlob(ctx context.Context, runner *git.Runner, root, spec string) (imageSide, error) {
	content, err := runner.BlobAt(ctx, root, spec, maxImageBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		size, _, err := runner.BlobSize(ctx, root, spec)

		return imageSide{size: size, tooLarge: true}, err
	case err != nil:
		return imageSide{}, err
	case content == nil:
		// Een leeg bestand komt ook zonder inhoud terug.
		_, found, err := runner.BlobSize(ctx, root, spec)

		return imageSide{missing: !found}, err
	}

	return resolveLFSImage(ctx, runner, root, content)
}

// readImageFile leest de afbeelding path uit de werkmap, hoogstens maxImageBytes.
func readImageFile(ctx context.Context, runner *git.Runner, root, path string) (imageSide, error) {
	full, err := joinReadable(root, path)
	if err != nil {
		return imageSide{}, err
	}
	info, err := os.Stat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return imageSide{missing: true}, nil
	case err != nil:
		return imageSide{}, err
	case info.Size() > maxImageBytes:
		return imageSide{size: info.Size(), tooLarge: true}, nil
	}

	content, err := os.ReadFile(full)
	if err != nil {
		return imageSide{}, err
	}

	// Zonder git-lfs of voor het ophalen staat in de werkmap de pointer.
	return resolveLFSImage(ctx, runner, root, content)
}

// resolveLFSImage vervangt een LFS-pointer door het object uit de lokale opslag van git-lfs. Is dat
// er niet, dan is er niets te tonen en zegt de kant dat. Elke andere inhoud blijft zoals hij is.
func resolveLFSImage(ctx context.Context, runner *git.Runner, root string, content []byte) (imageSide, error) {
	plain := imageSide{content: content, size: int64(len(content))}
	if len(content) == 0 || len(content) > git.MaxLFSPointerSize {
		return plain, nil
	}
	pointer, ok := git.ParseLFSPointer(string(content))
	if !ok {
		return plain, nil
	}

	object, found, err := runner.LFSObject(ctx, root, pointer.Oid, maxImageBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		return imageSide{size: pointer.Size, tooLarge: true}, nil
	case err != nil:
		return imageSide{}, err
	case !found:
		return imageSide{size: pointer.Size, lfsMissing: true}, nil
	}

	return imageSide{content: object, size: int64(len(object))}, nil
}

// imageLoader verzamelt de twee kanten; de eerste fout blijft bewaard.
type imageLoader struct {
	contents   [][]byte
	tooLarge   bool
	lfsMissing bool
	err        error
}

func (l *imageLoader) add(runner *git.Runner, ctx context.Context, root, spec string) {
	l.collect(readImageBlob(ctx, runner, root, spec))
}

func (l *imageLoader) addFile(runner *git.Runner, ctx context.Context, root, path string) {
	l.collect(readImageFile(ctx, runner, root, path))
}

func (l *imageLoader) collect(side imageSide, err error) {
	if err != nil && l.err == nil {
		l.err = err
	}
	l.tooLarge = l.tooLarge || side.tooLarge
	l.lfsMissing = l.lfsMissing || side.lfsMissing
	l.contents = append(l.contents, side.content)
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
