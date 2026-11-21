package git

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Remotes beheren (roadmap 48): toevoegen, hernoemen, het adres wijzigen en verwijderen, zoals bij een fork met naast
// origin ook upstream. Elk adres gaat eerst door dezelfde controle als dat van een submodule.

var (
	// ErrInvalidRemoteName betekent dat de naam van een remote niet kan.
	ErrInvalidRemoteName = errors.New("git: invalid remote name")
	// ErrRemoteExists betekent dat er al een remote met die naam is.
	ErrRemoteExists = errors.New("git: remote already exists")
	// ErrNoSuchRemote betekent dat de remote er niet is.
	ErrNoSuchRemote = errors.New("git: no such remote")
	// ErrCredentialsInURL betekent dat het adres een wachtwoord of token bevat; dat zou leesbaar in de config komen.
	ErrCredentialsInURL = errors.New("git: the address contains a password or token")
)

// remoteName: een letter of cijfer, dan letters, cijfers, streepjes en underscores. Strenger dan git, zodat de naam
// nooit als optie of als pad gelezen wordt.
var remoteName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// RemoteInfo is een remote met zijn adressen.
type RemoteInfo struct {
	Name string
	// URL is het adres om van op te halen, zonder wachtwoord of token.
	URL string
	// PushURL is het adres om naartoe te pushen als dat een ander is; anders leeg.
	PushURL string
}

// CheckRemoteName weigert een naam die geen gewone remote-naam is.
func CheckRemoteName(name string) error {
	if !remoteName.MatchString(name) {
		return fmt.Errorf("%w: use letters, digits, - and _ (at most 64)", ErrInvalidRemoteName)
	}

	return nil
}

// CheckRemoteURL weigert een adres dat niet veilig is (zie CheckSubmoduleURL) of een wachtwoord of token bevat.
func CheckRemoteURL(raw string) error {
	if err := CheckSubmoduleURL(raw); err != nil {
		return err
	}

	if strings.Contains(raw, "://") {
		if parsed, err := url.Parse(raw); err == nil && parsed.User != nil {
			if _, hasPassword := parsed.User.Password(); hasPassword {
				return ErrCredentialsInURL
			}
			// Een https-adres met alleen een gebruikersnaam is vaak een token zonder wachtwoord (https://<token>@host).
			if parsed.Scheme == "http" || parsed.Scheme == "https" {
				return ErrCredentialsInURL
			}
		}
	}

	return nil
}

// RemoteList geeft de remotes met hun adressen, op naam.
func (r *Runner) RemoteList(ctx context.Context, root string) ([]RemoteInfo, error) {
	names, err := r.Remotes(ctx, root)
	if err != nil {
		return nil, err
	}

	slices.Sort(names)

	list := make([]RemoteInfo, 0, len(names))
	for _, name := range names {
		fetch, err := r.Read(ctx, root, "remote", "get-url", "--", name)
		if err != nil {
			return nil, err
		}
		push, err := r.Read(ctx, root, "remote", "get-url", "--push", "--", name)
		if err != nil {
			return nil, err
		}

		info := RemoteInfo{Name: name, URL: StripCredentials(strings.TrimSpace(string(fetch)))}
		if pushURL := StripCredentials(strings.TrimSpace(string(push))); pushURL != info.URL {
			info.PushURL = pushURL
		}
		list = append(list, info)
	}

	return list, nil
}

// AddRemote voegt een remote toe, zonder iets op te halen.
func (r *Runner) AddRemote(ctx context.Context, root, name, address string) error {
	if err := CheckRemoteName(name); err != nil {
		return err
	}
	if err := CheckRemoteURL(address); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, root, name, false); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "remote", "add", "--", name, address)

	return err
}

// RenameRemote geeft een remote een andere naam; git hernoemt ook zijn remote branches en de upstreams die erop wijzen.
func (r *Runner) RenameRemote(ctx context.Context, root, oldName, newName string) error {
	if err := CheckRemoteName(oldName); err != nil {
		return err
	}
	if err := CheckRemoteName(newName); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, root, oldName, true); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, root, newName, false); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "remote", "rename", "--", oldName, newName)

	return err
}

// SetRemoteURL wijzigt het adres van een remote om van op te halen (en te pushen, als er geen eigen push-adres is).
func (r *Runner) SetRemoteURL(ctx context.Context, root, name, address string) error {
	if err := CheckRemoteName(name); err != nil {
		return err
	}
	if err := CheckRemoteURL(address); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, root, name, true); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "remote", "set-url", "--", name, address)

	return err
}

// RemoveRemote verwijdert een remote met zijn remote branches en de upstreams die erop wijzen. Op de server verandert
// niets; een volgende `remote add` en fetch halen de branches terug.
func (r *Runner) RemoveRemote(ctx context.Context, root, name string) error {
	if err := CheckRemoteName(name); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, root, name, true); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "remote", "remove", "--", name)

	return err
}

// requireRemote controleert dat de remote er is (want) of niet is (!want).
func (r *Runner) requireRemote(ctx context.Context, root, name string, want bool) error {
	names, err := r.Remotes(ctx, root)
	if err != nil {
		return err
	}

	switch has := slices.Contains(names, name); {
	case want && !has:
		return fmt.Errorf("%w: %s", ErrNoSuchRemote, name)
	case !want && has:
		return fmt.Errorf("%w: %s", ErrRemoteExists, name)
	}

	return nil
}
