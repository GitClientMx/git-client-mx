package services

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"git-client-mx/internal/forge"
)

// Tokens en keuzes per host (roadmap 26): voor een SSH-remote, die geen token heeft in de credential
// helpers van git, en voor GitHub, dat zonder token maar 60 verzoeken per uur geeft. Een token dat de
// gebruiker hier zet, gaat voor op wat git al heeft, en blijft in een versleutelde kluis op dit
// account. Het verlaat de app nooit: de frontend kan alleen zien dát er een is.

// TokenVault bewaart de tokens, op host. De waarden gaan alleen naar de forge zelf.
type TokenVault interface {
	Get(name string) string
	Set(name, value string) error
	// Names geeft de hosts waarvoor een token is, nooit de tokens.
	Names() []string
}

// HostLister geeft de hosts waarvoor de app een forge onthield; een Memory die het kan, mag het
// aanbieden.
type HostLister interface {
	ForgeHosts() ([]string, error)
}

// maxForgeToken is de grootste token die de app aanneemt; echte tokens zijn tientallen tot een paar
// honderd tekens.
const maxForgeToken = 1024

// forgeHostPattern is wat de app als hostnaam aanneemt: een naam of adres met eventueel een poort.
// Geen pad, geen schema, geen gebruikersnaam.
var forgeHostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?(:[0-9]{1,5})?$`)

// azureOrganization is de naam van een organisatie van Azure DevOps.
var azureOrganization = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,49}$`)

// ForgeAccount is een forge-host zoals Instellingen hem toont.
type ForgeAccount struct {
	// Host is de naam van de webserver, met poort als die niet de standaard is; bij een token voor één organisatie van
	// Azure DevOps "dev.azure.com/organisatie".
	Host string `json:"host"`
	// Kind is welke forge de app er voor gebruikt: "github", "gitlab", "forgejo", "none" (de server
	// is er geen die de app kent) of leeg (nog niet herkend).
	Kind string `json:"kind"`
	// Fixed: de app kent de host zelf (github.com), dus kiezen heeft geen zin.
	Fixed bool `json:"fixed"`
	// HasToken: er staat een token voor deze host in de kluis.
	HasToken bool `json:"hasToken"`
	// InRepository: dit is de host van de remote van de geopende repository.
	InRepository bool `json:"inRepository"`
}

// ForgeAccounts geeft de hosts die Instellingen toont: die van de remote van root (als er een
// repository open is), die waarvoor de app een forge onthield en die met een token.
func (s *ForgeService) ForgeAccounts(ctx context.Context, root string) ([]ForgeAccount, error) {
	if root != "" {
		if err := s.workspace.require(root); err != nil {
			return nil, err
		}
	}

	var hosts []string
	current := ""
	if root != "" {
		if remote, ok := forge.ParseRemote(s.remoteURL(ctx, root)); ok {
			current = remote.WebHost()
			hosts = append(hosts, current)
		}
	}
	if lister, ok := s.memory.(HostLister); ok {
		if known, err := lister.ForgeHosts(); err == nil {
			hosts = append(hosts, known...)
		}
	}
	if s.vault != nil {
		hosts = append(hosts, s.vault.Names()...)
	}
	slices.Sort(hosts)
	hosts = slices.Compact(hosts)

	accounts := make([]ForgeAccount, 0, len(hosts))
	for _, host := range hosts {
		account := ForgeAccount{Host: host, InRepository: host == current, HasToken: s.vault != nil && s.vault.Get(host) != ""}
		name, _, _ := strings.Cut(host, "/")
		if kind := forge.KnownKind(strings.SplitN(name, ":", 2)[0]); kind != forge.Unknown {
			account.Kind, account.Fixed = string(kind), true
		} else if s.memory != nil {
			account.Kind, _ = s.memory.ForgeKind(host) //nolint:errcheck // Zonder antwoord is de forge niet herkend.
		}
		accounts = append(accounts, account)
	}

	return accounts, nil
}

// ChooseForge zet de forge van host: "github", "gitlab" of "forgejo" (ook Gitea), of leeg om de app
// hem weer zelf te laten herkennen. Een host die de app zelf kent (github.com) is altijd zijn eigen forge:
// die kiezen, of Automatic, verandert niets en is geen fout; een andere forge wel.
func (s *ForgeService) ChooseForge(host, kind string) error {
	host, err := forgeHost(host)
	if err != nil {
		return err
	}
	switch forge.Kind(kind) {
	case forge.Unknown, forge.GitHub, forge.GitLab, forge.Forgejo:
	default:
		return invalidArgument("the forge is github, gitlab or forgejo")
	}
	if known := forge.KnownKind(strings.SplitN(host, ":", 2)[0]); known != forge.Unknown {
		if kind == "" || forge.Kind(kind) == known {
			return nil
		}

		return invalidArgument("the app knows this host already: it is " + string(known))
	}
	if s.memory == nil {
		return invalidArgument("the app cannot remember a choice here")
	}

	if err := s.memory.SetForgeKind(host, kind); err != nil {
		return toError(err)
	}
	s.reset()

	return nil
}

// SetForgeToken bewaart het token voor host, of haalt het weg als token leeg is. Het token wordt
// nooit teruggegeven. Zonder versleutelde kluis (buiten Windows) weigert het.
func (s *ForgeService) SetForgeToken(host, token string) error {
	host, err := forgeHost(host)
	if err != nil {
		return err
	}
	token = strings.TrimSpace(token)
	if strings.ContainsFunc(token, func(r rune) bool { return r < ' ' || r == 0x7f || r == ' ' }) {
		return invalidArgument("a token has no spaces or control characters")
	}
	if len(token) > maxForgeToken {
		return invalidArgument("the token is too long")
	}
	if s.vault == nil {
		return &Error{Code: CodeInternal, Detail: "tokens cannot be stored here"}
	}

	if err := s.vault.Set(host, token); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	s.reset()

	return nil
}

// forgeHost controleert een hostnaam van de gebruiker en zet hem in kleine letters.
func forgeHost(host string) (string, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	// Azure DevOps heeft een token per organisatie.
	if organization, ok := strings.CutPrefix(host, "dev.azure.com/"); ok && azureOrganization.MatchString(organization) {
		return host, nil
	}
	if !forgeHostPattern.MatchString(host) || len(host) > 253 {
		return "", invalidArgument("not a host name: use the name of the server, such as git.example.org")
	}

	return host, nil
}

// reset vergeet de gekozen adapters en de statussen: na een ander token of een andere forge klopt
// wat de app onthield niet meer.
func (s *ForgeService) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	clear(s.targets)
	clear(s.statuses)
	clear(s.remotes)
}
