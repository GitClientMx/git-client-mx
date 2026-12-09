package services

import (
	"context"
	"errors"
	"strings"
	"sync"

	"git-client-mx/internal/git"
	"git-client-mx/internal/repo"
)

// Bladeren door de boom van een commit (roadmap 53): de mappen en bestanden zoals ze er op een commit stonden, zonder
// uit te checken. Alleen lezen.

// MaxBrowseFileBytes is het grootste bestand waarvan BrowseService de tekst geeft; groter is te veel voor een
// weergave en staat als TooLarge.
const MaxBrowseFileBytes = 2 << 20

// TreeItem is een bestand of map in een commit.
type TreeItem struct {
	Name string `json:"name"`
	// Path is het pad vanaf de root van de repository, met "/".
	Path string `json:"path"`
	// Kind is "file", "directory", "submodule" of "symlink".
	Kind string `json:"kind"`
	Size int64  `json:"size"`
}

// TreeListing is de inhoud van één map in een commit.
type TreeListing struct {
	Hash string `json:"hash"`
	// Dir is de map ("" voor de root).
	Dir     string     `json:"dir"`
	Entries []TreeItem `json:"entries"`
}

// FileContent is een bestand zoals het in een commit stond.
type FileContent struct {
	Hash string `json:"hash"`
	Path string `json:"path"`
	Size int64  `json:"size"`
	// Text is de inhoud; leeg bij een binair of te groot bestand.
	Text string `json:"text"`
	// Binary en TooLarge leggen uit waarom er geen tekst is.
	Binary   bool `json:"binary"`
	TooLarge bool `json:"tooLarge"`
}

// ImageContent is een afbeelding om te tonen, als data-URL.
type ImageContent struct {
	// DataURL is leeg als de afbeelding te groot is of niet gedownload.
	DataURL string `json:"dataUrl"`
	Mime    string `json:"mime"`
	// Size is de grootte van het bestand in bytes; bij Git LFS die van het echte bestand.
	Size     int64 `json:"size"`
	TooLarge bool  `json:"tooLarge"`
	// LFSMissing: de afbeelding staat in Git LFS en is niet gedownload.
	LFSMissing bool `json:"lfsMissing"`
}

// BrowseService laat de boom van een commit zien.
type BrowseService struct {
	workspace *Workspace
	opener    FileOpener
	notifier  Notifier
	places    Places

	// Het ene bestand dat voor de editor gevolgd wordt; zie WatchFile.
	watchMu sync.Mutex
	watcher *repo.FileWatcher
	watched FileChanged
}

// NewBrowseService maakt een BrowseService. opener opent een bestand in de editor van de gebruiker; nil (de servermodus) laat
// OpenInEditor weigeren.
func NewBrowseService(workspace *Workspace, opener FileOpener, options ...BrowseOption) *BrowseService {
	service := &BrowseService{workspace: workspace, opener: opener}
	for _, option := range options {
		option(service)
	}

	return service
}

// List geeft wat er in map dir van commit hash staat (volledige hash; dir "" is de root): mappen eerst, dan op naam.
// Een map die er niet is, geeft not_found.
func (s *BrowseService) List(ctx context.Context, root, hash, dir string) (TreeListing, error) {
	if err := s.workspace.require(root); err != nil {
		return TreeListing{}, err
	}
	if !git.ValidHash(hash) {
		return TreeListing{}, invalidArgument("invalid revision")
	}
	dir = strings.Trim(dir, "/")
	if dir != "" {
		if err := validPath(dir); err != nil {
			return TreeListing{}, err
		}
	}

	entries, err := s.workspace.git.ListBrowse(ctx, root, hash, dir)
	if err != nil {
		return TreeListing{}, toError(err)
	}
	if entries == nil && dir != "" {
		return TreeListing{}, &Error{Code: CodeNotFound, Detail: dir}
	}

	listing := TreeListing{Hash: hash, Dir: dir, Entries: make([]TreeItem, 0, len(entries))}
	for _, entry := range entries {
		listing.Entries = append(listing.Entries, TreeItem{Name: entry.Name, Path: entry.Path, Kind: string(entry.Kind), Size: entry.Size})
	}

	return listing, nil
}

// File geeft de tekst van het bestand path in commit hash. Een binair bestand of een bestand groter dan
// MaxBrowseFileBytes komt zonder tekst, met de reden; een bestand dat er niet is, geeft not_found.
func (s *BrowseService) File(ctx context.Context, root, hash, path string) (FileContent, error) {
	if err := s.workspace.require(root); err != nil {
		return FileContent{}, err
	}
	if !git.ValidHash(hash) {
		return FileContent{}, invalidArgument("invalid revision")
	}
	if err := validPath(path); err != nil {
		return FileContent{}, err
	}

	content := FileContent{Hash: hash, Path: path}

	data, err := s.workspace.git.BlobAt(ctx, root, hash+":"+path, MaxBrowseFileBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		content.TooLarge = true

		return content, nil
	case err != nil:
		return FileContent{}, toError(err)
	case data == nil:
		return FileContent{}, &Error{Code: CodeNotFound, Detail: path}
	}

	content.Size = int64(len(data))
	if git.IsBinaryContent(data) {
		content.Binary = true

		return content, nil
	}
	content.Text = strings.ToValidUTF8(string(data), "�")

	return content, nil
}

// Image geeft de afbeelding path zoals die in commit hash stond. Alleen voor de soorten die
// imageType kent; een bestand dat er niet is, geeft not_found.
func (s *BrowseService) Image(ctx context.Context, root, hash, path string) (ImageContent, error) {
	if err := s.workspace.require(root); err != nil {
		return ImageContent{}, err
	}
	if !git.ValidHash(hash) {
		return ImageContent{}, invalidArgument("invalid revision")
	}
	if err := validPath(path); err != nil {
		return ImageContent{}, err
	}
	mime, ok := imageType(path)
	if !ok {
		return ImageContent{}, invalidArgument("not an image: " + path)
	}

	side, err := readImageBlob(ctx, s.workspace.git, root, hash+":"+path)

	return imageContent(mime, path, side, err)
}

// WorkingImage geeft de afbeelding path zoals die nu in de werkmap staat. Net als WorkingFile alleen
// voor een gewoon bestand dat git volgt, zonder link in het pad.
func (s *BrowseService) WorkingImage(ctx context.Context, root, path string) (ImageContent, error) {
	if err := s.workspace.require(root); err != nil {
		return ImageContent{}, err
	}
	if err := validPath(path); err != nil {
		return ImageContent{}, err
	}
	mime, ok := imageType(path)
	if !ok {
		return ImageContent{}, invalidArgument("not an image: " + path)
	}
	if _, _, err := s.editable(ctx, root, path); err != nil {
		return ImageContent{}, err
	}

	side, err := readImageFile(ctx, s.workspace.git, root, path)

	return imageContent(mime, path, side, err)
}

func imageContent(mime, path string, side imageSide, err error) (ImageContent, error) {
	switch {
	case err != nil:
		return ImageContent{}, toError(err)
	case side.missing:
		return ImageContent{}, &Error{Code: CodeNotFound, Detail: path}
	}

	content := ImageContent{Mime: mime, Size: side.size, TooLarge: side.tooLarge, LFSMissing: side.lfsMissing}
	if !side.tooLarge && !side.lfsMissing {
		content.DataURL = dataURL(mime, side.content)
	}

	return content, nil
}
