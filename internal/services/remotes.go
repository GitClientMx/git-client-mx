package services

import (
	"context"
	"errors"

	"git-client-mx/internal/git"
)

// Remotes beheren (roadmap 48): de remotes van de repository met hun adressen, en toevoegen, hernoemen, het adres
// wijzigen en verwijderen. Bij een fork staan naast origin ook upstream en vaak nog een. Een adres met een wachtwoord
// of token wordt geweigerd: dat zou leesbaar in .git/config komen; logins horen bij Manage logins.

// Remote is een remote met zijn adressen.
type Remote struct {
	Name string `json:"name"`
	// URL is het adres om van op te halen, zonder wachtwoord of token.
	URL string `json:"url"`
	// PushURL is het adres om naartoe te pushen als dat een ander is; anders leeg.
	PushURL string `json:"pushUrl"`
}

// RemoteService beheert de remotes van een repository.
type RemoteService struct {
	workspace *Workspace
}

// NewRemoteService maakt een RemoteService.
func NewRemoteService(workspace *Workspace) *RemoteService {
	return &RemoteService{workspace: workspace}
}

// List geeft de remotes op naam.
func (s *RemoteService) List(ctx context.Context, root string) ([]Remote, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	return s.list(ctx, root)
}

// Add voegt een remote toe, zonder iets op te halen. Een fetch daarna haalt zijn branches binnen.
func (s *RemoteService) Add(ctx context.Context, root, name, address string) ([]Remote, error) {
	return s.change(ctx, root, func(runner *git.Runner) error { return runner.AddRemote(ctx, root, name, address) })
}

// Rename geeft een remote een andere naam. Git hernoemt zijn remote branches en de upstreams die erop wijzen mee.
func (s *RemoteService) Rename(ctx context.Context, root, oldName, newName string) ([]Remote, error) {
	return s.change(ctx, root, func(runner *git.Runner) error { return runner.RenameRemote(ctx, root, oldName, newName) })
}

// SetURL wijzigt het adres van een remote. Een apart push-adres blijft zoals het was.
func (s *RemoteService) SetURL(ctx context.Context, root, name, address string) ([]Remote, error) {
	return s.change(ctx, root, func(runner *git.Runner) error { return runner.SetRemoteURL(ctx, root, name, address) })
}

// Remove verwijdert een remote met zijn remote branches en de upstreams die erop wijzen. Op de server verandert niets.
func (s *RemoteService) Remove(ctx context.Context, root, name string) ([]Remote, error) {
	return s.change(ctx, root, func(runner *git.Runner) error { return runner.RemoveRemote(ctx, root, name) })
}

// change voert een wijziging uit onder het slot van de repository en geeft de lijst daarna.
func (s *RemoteService) change(ctx context.Context, root string, apply func(*git.Runner) error) ([]Remote, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return nil, err
	}
	defer release()

	if err := apply(s.workspace.git); err != nil {
		return nil, remoteError(err)
	}

	return s.list(ctx, root)
}

func (s *RemoteService) list(ctx context.Context, root string) ([]Remote, error) {
	infos, err := s.workspace.git.RemoteList(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	list := make([]Remote, 0, len(infos))
	for _, info := range infos {
		list = append(list, Remote{Name: info.Name, URL: info.URL, PushURL: info.PushURL})
	}

	return list, nil
}

// remoteError zet wat git weigert om in een melding die zegt wat er mis is.
func remoteError(err error) error {
	switch {
	case errors.Is(err, git.ErrInvalidRemoteName):
		return invalidArgument(err.Error())
	case errors.Is(err, git.ErrRemoteExists):
		return invalidArgument(err.Error())
	case errors.Is(err, git.ErrNoSuchRemote):
		return &Error{Code: CodeNotFound, Detail: err.Error()}
	case errors.Is(err, git.ErrCredentialsInURL):
		return invalidArgument("the address must not contain a password or token; add a login with Manage logins instead")
	case errors.Is(err, git.ErrUnsafeURL):
		return invalidArgument(err.Error())
	default:
		return toError(err)
	}
}
