package services

import (
	"context"

	"git-client-mx/internal/git"
)

// Remotes over repositories heen (canvas D35): per repository van een groep (of van de open tabs) zijn remotes, en het adres
// van een remote wijzigen of hem ophalen, voor veel tegelijk: van GitHub naar Codeberg, of van HTTPS naar SSH. De frontend laat
// eerst elk nieuw adres zien. Er wordt niets op een forge aangemaakt; alleen het adres hier verandert.

// Remotes geeft de remotes van één map van de groep, op naam; leeg als de map er niet (meer) is of geen repository is.
func (s *AcrossService) Remotes(ctx context.Context, group, path string) ([]Remote, error) {
	release, err := s.slot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	_, root, err := s.local(ctx, group, path)
	if err != nil || root == "" {
		return []Remote{}, err
	}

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

// SetRemoteURL wijzigt het adres van remote name van één map van de groep. Een apart push-adres blijft zoals het was.
func (s *AcrossService) SetRemoteURL(ctx context.Context, group, path, name, address string) error {
	root, release, err := s.member(ctx, group, path)
	if err != nil {
		return err
	}
	defer release()

	return remoteError(s.workspace.git.SetRemoteURL(ctx, root, name, address))
}

// FetchRemote haalt remote name van één map van de groep op, zonder iets te vragen: wil de server een wachtwoord dat de app
// niet heeft, dan is het een fout.
func (s *AcrossService) FetchRemote(ctx context.Context, group, path, name string) error {
	if err := git.CheckRemoteName(name); err != nil {
		return invalidArgument(err.Error())
	}

	root, release, err := s.member(ctx, group, path)
	if err != nil {
		return err
	}
	defer release()

	return toError(s.workspace.git.FetchRemoteQuietly(ctx, root, name))
}

// member geeft de root van een map van de groep, met een plek en, als de repository in een tab open is, zijn slot: zo loopt er
// niets tegelijk met een actie in die tab.
func (s *AcrossService) member(ctx context.Context, group, path string) (string, func(), error) {
	freeSlot, err := s.slot(ctx)
	if err != nil {
		return "", nil, err
	}

	_, root, err := s.local(ctx, group, path)
	if err == nil && root == "" {
		err = &Error{Code: CodeNotFound, Detail: "not a repository"}
	}
	if err != nil {
		freeSlot()

		return "", nil, err
	}

	if s.workspace.require(root) != nil {
		return root, freeSlot, nil
	}

	unlock, err := s.workspace.acquire(root)
	if err != nil {
		freeSlot()

		return "", nil, err
	}

	return root, func() { unlock(); freeSlot() }, nil
}
