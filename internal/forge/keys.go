package forge

import (
	"context"
	"errors"
	"strings"
)

// Een publieke SSH-sleutel als signing key bij de forge zetten (roadmap 37): de forge toont de
// commits en tags die ermee ondertekend zijn dan als verified. Voor GitHub is het een eigen soort
// sleutel (`/user/ssh_signing_keys`), voor GitLab een sleutel met `usage_type: signing`, en Forgejo en
// Gitea gebruiken de gewone sleutels van de gebruiker voor het controleren van handtekeningen.

// SigningKeyUploader is een Adapter die een publieke sleutel als signing key kan zetten. De sleutel
// komt voor rekening van de gebruiker: ErrNoAccess zonder token of bij een weigering, en ErrKeyExists
// als de forge de sleutel al kent.
type SigningKeyUploader interface {
	Adapter
	// AddSigningKey zet publicKey ("ssh-ed25519 AAAA…") onder title.
	AddSigningKey(ctx context.Context, title, publicKey string) error
}

// ErrKeyExists betekent: de forge kent deze sleutel al, bij deze gebruiker of bij een andere.
var ErrKeyExists = errors.New("forge: this key is already registered")

// keyExistsMessage herkent de meldingen waarmee de forges zeggen dat een sleutel er al is.
func keyExistsMessage(message string) bool {
	message = strings.ToLower(message)

	return strings.Contains(message, "already in use") || strings.Contains(message, "already been taken") ||
		strings.Contains(message, "already exists") || strings.Contains(message, "has been used") ||
		strings.Contains(message, "already registered")
}

// keyError zet een weigering met "de sleutel is er al" om in ErrKeyExists.
func keyError(err error) error {
	var rejected *RejectedError
	if errors.As(err, &rejected) && keyExistsMessage(rejected.Message) {
		return ErrKeyExists
	}
	if errors.Is(err, ErrRequestExists) {
		return ErrKeyExists
	}

	return err
}

// AddSigningKey zet de sleutel bij GitHub als signing key.
func (g *GitHubAdapter) AddSigningKey(ctx context.Context, title, publicKey string) error {
	var reply struct{}

	return keyError(g.Client.postJSON(ctx, g.API+"/user/ssh_signing_keys", githubHeader, map[string]string{"title": title, "key": publicKey}, &reply))
}

// AddSigningKey zet de sleutel bij GitLab, alleen om te ondertekenen (niet om mee aan te melden).
func (g *GitLabAdapter) AddSigningKey(ctx context.Context, title, publicKey string) error {
	var reply struct{}
	body := map[string]string{"title": title, "key": publicKey, "usage_type": "signing"}

	return keyError(g.Client.postJSON(ctx, g.API+"/user/keys", nil, body, &reply))
}

// AddSigningKey zet de sleutel bij Forgejo of Gitea, alleen-lezen: de forge gebruikt hem voor het
// controleren van handtekeningen.
func (f *ForgejoAdapter) AddSigningKey(ctx context.Context, title, publicKey string) error {
	var reply struct{}
	body := map[string]any{"title": title, "key": publicKey, "read_only": true}

	return keyError(f.Client.postJSON(ctx, f.API+"/user/keys", nil, body, &reply))
}

// SigningKeyPage is de pagina op de forge waar de sleutels van de gebruiker staan, voor een link na
// afloop; leeg als de app hem niet kent.
func SigningKeyPage(kind Kind, remote Remote) string {
	base := remote.WebURL()

	switch kind {
	case GitHub:
		return base + "/settings/keys"
	case GitLab:
		return base + "/-/user_settings/ssh_keys"
	case Forgejo:
		return base + "/user/settings/keys"
	default:
		return ""
	}
}
