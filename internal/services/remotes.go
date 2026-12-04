package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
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
	// Default: de standaard-remote, waar push en checkout heen gaan voor een branch zonder upstream.
	Default bool `json:"default"`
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

// SetDefault maakt name de standaard-remote van de repository: Push en het uitchecken van een remote branch gaan daarheen
// voor een branch zonder upstream (remote.pushDefault en checkout.defaultRemote). Leeg haalt de standaard weg.
func (s *RemoteService) SetDefault(ctx context.Context, root, name string) ([]Remote, error) {
	return s.change(ctx, root, func(runner *git.Runner) error { return runner.SetDefaultRemote(ctx, root, name) })
}

// SetPushURL geeft een remote een eigen adres om naartoe te pushen; leeg haalt het weg, zodat hij naar zijn gewone adres pusht.
func (s *RemoteService) SetPushURL(ctx context.Context, root, name, address string) ([]Remote, error) {
	return s.change(ctx, root, func(runner *git.Runner) error { return runner.SetRemotePushURL(ctx, root, name, address) })
}

// Follow laat lokale branch branch de remote branch upstream volgen (zoals "upstream/main"): na Add remote, om van het
// origineel van een fork te pullen in plaats van van de fork.
func (s *RemoteService) Follow(ctx context.Context, root, branch, upstream string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	return toError(s.workspace.git.SetUpstream(ctx, root, branch, upstream))
}

// RemoteCheck is wat de server achter een adres zegt, voor Add remote.
type RemoteCheck struct {
	// Reachable: de server antwoordde, zonder om een wachtwoord te vragen dat de app niet heeft.
	Reachable bool `json:"reachable"`
	// Branches is het aantal branches op de server.
	Branches int `json:"branches"`
	// DefaultBranch is de branch waar HEAD op de server naar wijst; leeg als de server het niet zegt.
	DefaultBranch string `json:"defaultBranch"`
	// Problem zegt in één regel waarom het niet lukte; leeg als het lukte.
	Problem string `json:"problem"`
}

// checkTimeout is hoe lang Check op de server wacht.
const checkTimeout = 20 * time.Second

// Check vraagt de server achter address welke branches er zijn (git ls-remote), zonder iets toe te voegen of op te halen. Een
// adres dat niet veilig is of een wachtwoord bevat, is een fout; een server die niet antwoordt niet: dan zegt Problem waarom.
func (s *RemoteService) Check(ctx context.Context, root, address string) (RemoteCheck, error) {
	if err := s.workspace.require(root); err != nil {
		return RemoteCheck{}, err
	}
	if err := git.CheckRemoteURL(address); err != nil {
		return RemoteCheck{}, remoteError(err)
	}

	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	probe, err := s.workspace.git.ProbeRemote(ctx, root, address)
	if err != nil {
		return RemoteCheck{Problem: checkProblem(ctx, err)}, nil
	}

	return RemoteCheck{Reachable: true, Branches: probe.Branches, DefaultBranch: probe.DefaultBranch}, nil
}

// checkProblem is de eerste regel die git over een mislukte ls-remote zei, zonder "fatal:" en zonder geheimen.
func checkProblem(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "no answer within 20 seconds"
	}

	var gitErr *git.Error
	if errors.As(err, &gitErr) {
		for line := range strings.Lines(gitErr.Stderr) {
			if text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "fatal:")); text != "" {
				return redact.Secrets(text)
			}
		}
	}

	return redact.Secrets(err.Error())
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
		list = append(list, remoteFromInfo(info))
	}

	return list, nil
}

// remoteFromInfo zet een remote van git om voor de frontend.
func remoteFromInfo(info git.RemoteInfo) Remote {
	return Remote{Name: info.Name, URL: info.URL, PushURL: info.PushURL, Default: info.Default}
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
