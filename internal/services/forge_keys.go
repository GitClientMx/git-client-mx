package services

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/sshkeys"
)

// De publieke SSH-sleutel als signing key bij de forge (roadmap 37 met 26): de forge toont commits
// en tags die ermee ondertekend zijn dan als verified. Alleen de publieke sleutel gaat over de lijn,
// en pas als de gebruiker erom vraagt.

// keyTimeout is hoe lang het zetten van de sleutel mag duren.
const keyTimeout = 30 * time.Second

// SigningKeySupport zegt of de app voor de remote van een repository een signing key bij de forge
// kan zetten.
type SigningKeySupport struct {
	// Supported: de forge is er een die de app kent en die sleutels aanneemt.
	Supported bool `json:"supported"`
	// Host is de naam van de forge zoals de gebruiker hem kent (github.com, codeberg.org).
	Host string `json:"host"`
	// HasToken: de app heeft een token voor de forge. Zonder kan de sleutel niet gezet worden.
	HasToken bool `json:"hasToken"`
	// Page is de pagina op de forge waar de sleutels van de gebruiker staan; leeg als de app hem niet
	// kent.
	Page string `json:"page"`
}

// SigningKeyResult is wat het zetten van een sleutel opleverde.
type SigningKeyResult struct {
	Host string `json:"host"`
	// Existing: de forge kende de sleutel al; er is niets veranderd.
	Existing bool `json:"existing"`
	// Page: zie SigningKeySupport.
	Page string `json:"page"`
}

// SigningKeySupport zegt of de forge achter de remote van root een signing key kan aannemen. Een
// remote zonder forge die de app kent, geeft Supported onwaar, geen fout.
func (s *ForgeService) SigningKeySupport(ctx context.Context, root string) (SigningKeySupport, error) {
	if err := s.workspace.require(root); err != nil {
		return SigningKeySupport{}, err
	}

	target := s.target(ctx, root)
	if target == nil {
		return SigningKeySupport{}, nil
	}
	support := SigningKeySupport{HasToken: target.hasToken}
	if remote, ok := forge.ParseRemote(target.url); ok {
		support.Host = remote.WebHost()
		support.Page = forge.SigningKeyPage(target.kind, remote)
	}
	_, support.Supported = target.adapter.(forge.SigningKeyUploader)

	return support, nil
}

// AddSigningKey zet de publieke sleutel keyName (de naam van een sleutel in ~/.ssh, zoals
// "id_ed25519") als signing key bij de forge achter de remote van root. Zonder token is de fout
// CodeForgeNoToken. Kent de forge de sleutel al, dan is dat geen fout: Existing is waar.
func (s *ForgeService) AddSigningKey(ctx context.Context, root, keyName string) (SigningKeyResult, error) {
	if err := s.workspace.require(root); err != nil {
		return SigningKeyResult{}, err
	}

	target := s.target(ctx, root)
	if target == nil {
		return SigningKeyResult{}, &Error{Code: CodeForgeUnsupported}
	}
	uploader, ok := target.adapter.(forge.SigningKeyUploader)
	if !ok {
		return SigningKeyResult{}, &Error{Code: CodeForgeUnsupported}
	}
	if !target.hasToken {
		return SigningKeyResult{}, &Error{Code: CodeForgeNoToken}
	}

	key, err := s.publicKey(keyName)
	if err != nil {
		return SigningKeyResult{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, keyTimeout)
	defer cancel()

	result := SigningKeyResult{}
	if remote, ok := forge.ParseRemote(target.url); ok {
		result.Host = remote.WebHost()
		result.Page = forge.SigningKeyPage(target.kind, remote)
	}

	switch err := uploader.AddSigningKey(ctx, "Git Client MX ("+keyName+")", key); {
	case err == nil:
	case errors.Is(err, forge.ErrKeyExists):
		result.Existing = true
	default:
		return SigningKeyResult{}, forgeRequestError(err)
	}

	return result, nil
}

// publicKey leest de publieke sleutel van de SSH-sleutel met deze naam in de map met SSH-sleutels.
// De naam moet een sleutel zijn die de app daar kent: geen pad.
func (s *ForgeService) publicKey(name string) (string, error) {
	if s.sshDir == nil {
		return "", &Error{Code: CodeNotFound, Detail: "no SSH keys here"}
	}
	dir, err := s.sshDir()
	if err != nil {
		return "", toError(err)
	}
	keys, err := sshkeys.List(dir)
	if err != nil {
		return "", toError(err)
	}
	if strings.ContainsAny(name, `/\`) || !slices.ContainsFunc(keys, func(key sshkeys.Key) bool { return key.Name == name }) {
		return "", &Error{Code: CodeNotFound, Detail: "this key does not exist"}
	}

	key, err := sshkeys.ReadSigningKey(filepath.Join(dir, name+".pub"), "")
	if err != nil {
		return "", &Error{Code: CodeSigningKeyMissing, Detail: err.Error()}
	}

	return key.PublicKey, nil
}
