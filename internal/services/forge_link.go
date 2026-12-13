package services

import (
	"context"
	"slices"
	"strings"
)

// Een lokale repository zonder remote koppelen aan een repository die al op de forge staat (bijvoorbeeld buiten de app
// aangemaakt). Publish to… maakt een nieuwe repository aan; dit zet alleen origin en haalt de branches op.

// LinkResult zegt wat LinkRepository deed. Een mislukte fetch is geen fout: origin staat dan wel, FetchError zegt waarom niet
// is opgehaald.
type LinkResult struct {
	// Name is eigenaar/naam zoals de forge hem noemt.
	Name string `json:"name"`
	// RemoteURL is het adres dat origin kreeg.
	RemoteURL string `json:"remoteUrl"`
	Fetched   bool   `json:"fetched"`
	// FetchError is de melding van de fetch als die mislukte.
	FetchError string `json:"fetchError"`
}

// LinkRepository koppelt een repository zonder remote aan een repository die al op de forge staat: origin krijgt het
// https-adres dat de forge zelf geeft, daarna haalt de app de branches op. Er wordt niets op de forge aangemaakt of veranderd
// en niets gepusht. Het kan alleen bij een repository zonder remote; name is eigenaar/naam zoals Repositories hem geeft.
func (s *ForgeService) LinkRepository(ctx context.Context, root, host, name string) (LinkResult, error) {
	if err := s.workspace.require(root); err != nil {
		return LinkResult{}, err
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return LinkResult{}, invalidArgument("choose a repository on the forge")
	}

	// Eerst de forge vragen: zonder token of zonder deze repository verandert er niets lokaal.
	repositories, err := s.Repositories(ctx, host)
	if err != nil {
		return LinkResult{}, err
	}

	index := slices.IndexFunc(repositories, func(repository ForgeRepository) bool { return strings.EqualFold(repository.Name, name) })
	if index < 0 || repositories[index].CloneURL == "" {
		return LinkResult{}, invalidArgument("that repository was not found on " + strings.TrimSpace(host) + " for your token")
	}
	found := repositories[index]

	release, err := s.workspace.acquire(root)
	if err != nil {
		return LinkResult{}, err
	}
	defer release()

	runner := s.workspace.git
	remotes, err := runner.Remotes(ctx, root)
	if err != nil {
		return LinkResult{}, toError(err)
	}
	if len(remotes) > 0 {
		return LinkResult{}, invalidArgument("this repository already has a remote; linking only works without one")
	}

	if err := runner.AddRemote(ctx, root, PublishRemote, found.CloneURL); err != nil {
		return LinkResult{}, remoteError(err)
	}

	result := LinkResult{Name: found.Name, RemoteURL: found.CloneURL}
	if err := runner.Fetch(ctx, root, progressEvents(s.notifier, root, SyncFetch)); err != nil {
		result.FetchError = toError(err).Error()

		return result, nil
	}
	result.Fetched = true

	return result, nil
}
