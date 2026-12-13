package services

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/forge"
)

// Een lokale repository publiceren op een forge (H9, Publish to…). De gebruiker kiest een host waarvoor een token in de
// kluis staat, een eigenaar, een naam, of de repository privé is en een beschrijving. De app maakt de lege repository aan,
// zet daarna origin en pusht de huidige branch met upstream. Lukt de push niet, dan blijft de lege repository op de forge
// staan en blijft origin gezet: de app verwijdert niets op de forge, de gebruiker pusht opnieuw.

const (
	// publishTimeout is hoe lang het aanmaken van de repository samen met het opvragen van de eigenaren mag duren.
	publishTimeout = 30 * time.Second
	// maxPublishDescription is de grootste beschrijving die GitHub aanneemt.
	maxPublishDescription = 350
	// PublishRemote is de naam van de remote die Publish zet.
	PublishRemote = "origin"
)

var (
	// publishName is wat alle forges als naam van een repository aannemen: letters, cijfers, punten, streepjes en
	// underscores, niet beginnend met een leesteken.
	publishName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	// ownerPattern is een gebruikersnaam, organisatie, een groepspad met subgroepen of een project van Azure DevOps,
	// dat ook spaties en letters buiten ASCII mag hebben. publishOwner neemt alleen wat de forge zelf noemde.
	ownerPattern = regexp.MustCompile(`^[\p{L}\p{N}_]([\p{L}\p{N}_. -]*)(/[\p{L}\p{N}_][\p{L}\p{N}_.-]*)*$`)
)

// PublishHost is een host waarvoor een token in de kluis staat, met wat Publish to… er mee kan.
type PublishHost struct {
	Host string `json:"host"`
	// Kind is "github", "gitlab", "forgejo", "bitbucket" of "azure"; leeg als de app de forge niet kent.
	Kind string `json:"kind"`
	// Supported: de app kan hier een repository aanmaken. Anders zegt Note waarom niet.
	Supported bool `json:"supported"`
	// OwnerName is hoe deze forge een plek voor meer mensen noemt: "organization", "group", "workspace" of "project".
	OwnerName string `json:"ownerName"`
	Note      string `json:"note"`
}

// PublishOwner is een plek waar de gebruiker een repository mag aanmaken.
type PublishOwner struct {
	// Path is de gebruikersnaam, de organisatie of het groepspad.
	Path string `json:"path"`
	// Group: een organisatie of groep, niet de gebruiker zelf.
	Group bool `json:"group"`
}

// PublishInput is wat de gebruiker invult.
type PublishInput struct {
	Host        string `json:"host"`
	Owner       string `json:"owner"`
	Name        string `json:"name"`
	Description string `json:"description"`
	// Private: niet voor iedereen te lezen.
	Private bool `json:"private"`
	// Readme en Gitignore vragen om een README.md en een .gitignore (het id van een sjabloon uit StarterTemplates; leeg is
	// geen): de app schrijft ze lokaal, maakt er een commit van en pusht die mee. Een bestand dat er al staat, blijft zoals het is.
	Readme    bool   `json:"readme"`
	Gitignore string `json:"gitignore"`
}

// PublishResult zegt wat er gebeurde. Een repository die wel is aangemaakt maar niet gepusht, is geen fout: Created is waar,
// Pushed onwaar en PushError zegt waarom.
type PublishResult struct {
	// Name is eigenaar/naam zoals de forge hem noemt.
	Name string `json:"name"`
	// URL is de pagina van de repository op de forge.
	URL string `json:"url"`
	// RemoteURL is het adres dat origin kreeg.
	RemoteURL string `json:"remoteUrl"`
	Private   bool   `json:"private"`
	Branch    string `json:"branch"`
	Created   bool   `json:"created"`
	// RemoteSet: origin staat in de repository. Onwaar als alleen het aanmaken op de forge lukte.
	RemoteSet bool `json:"remoteSet"`
	Pushed    bool `json:"pushed"`
	// PushError is de melding van de push als die mislukte.
	PushError string `json:"pushError"`
	// Added zijn de bestanden die de app schreef en in een commit zette; Skipped de bestanden die er al stonden en dus bleven.
	Added   []string `json:"added"`
	Skipped []string `json:"skipped"`
}

// PublishHosts geeft de hosts waarvoor een token in de kluis staat. Een host waarvan de app de forge niet kent of waar hij
// geen repository kan aanmaken, staat er ook, met een Note, zodat de gebruiker ziet waarom hij ontbreekt in de keuze.
func (s *ForgeService) PublishHosts(ctx context.Context) ([]PublishHost, error) {
	if s.vault == nil {
		return []PublishHost{}, nil
	}

	names := s.vault.Names()
	slices.Sort(names)

	hosts := make([]PublishHost, 0, len(names))
	for _, name := range names {
		if s.vault.Get(name) == "" {
			continue
		}

		host := PublishHost{Host: name}
		target := s.hostTarget(ctx, name)
		switch {
		case name == "dev.azure.com":
			host.Kind = string(forge.Azure)
			host.Note = "To create a repository, add a token under dev.azure.com/your-organization in Settings, Credentials, Forge tokens."
		case target.adapter == nil:
			host.Note = "The app does not know what kind of forge this is. Choose it under Settings, Credentials, Forge tokens."
		default:
			host.Kind = string(target.kind)
			host.OwnerName = ownerName(target.kind)
			if _, ok := target.adapter.(forge.RepositoryCreator); ok {
				host.Supported = true
			} else {
				host.Note = "The app cannot create repositories on this forge yet."
			}
		}
		hosts = append(hosts, host)
	}

	return hosts, nil
}

// ownerName is hoe de forge een plek voor meer mensen noemt.
func ownerName(kind forge.Kind) string {
	switch kind {
	case forge.GitLab:
		return "group"
	case forge.Bitbucket:
		return "workspace"
	case forge.Azure:
		return "project"
	default:
		return "organization"
	}
}

// PublishOwners geeft de plekken waar de gebruiker bij host een repository mag aanmaken, hijzelf eerst.
func (s *ForgeService) PublishOwners(ctx context.Context, host string) ([]PublishOwner, error) {
	host, err := forgeHost(host)
	if err != nil {
		return nil, err
	}

	creator, err := s.creator(ctx, host)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()

	owners, err := creator.RepositoryOwners(ctx)
	if err != nil {
		return nil, forgeRequestError(err)
	}

	list := make([]PublishOwner, 0, len(owners))
	for _, owner := range owners {
		list = append(list, PublishOwner{Path: owner.Path, Group: owner.Group})
	}

	return list, nil
}

// creator geeft de adapter van host als hij repositories kan aanmaken, met het token uit de kluis. Zonder token in de kluis is
// de fout CodeForgeNoToken, bij een forge die de app niet kent of niet kan aanmaken CodeForgeUnsupported.
func (s *ForgeService) creator(ctx context.Context, host string) (forge.RepositoryCreator, error) {
	if s.vault == nil || s.vault.Get(host) == "" {
		return nil, &Error{Code: CodeForgeNoToken}
	}

	target := s.hostTarget(ctx, host)
	if target.adapter == nil || !target.hasToken {
		return nil, &Error{Code: CodeForgeUnsupported}
	}

	creator, ok := target.adapter.(forge.RepositoryCreator)
	if !ok {
		return nil, &Error{Code: CodeForgeUnsupported}
	}

	return creator, nil
}

// PublishRepository maakt de repository aan op de forge, zet origin en pusht de huidige branch met upstream. Het kan alleen
// bij een repository zonder remote, met een branch (niet detached) en minstens één commit. De volgorde is vast: eerst de
// forge, dan origin, dan de push; zo staat er nooit een origin zonder dat de repository bestaat. Mislukt de push, dan is er
// geen fout maar Pushed onwaar en PushError gevuld: de lege repository blijft op de forge staan en origin blijft gezet.
func (s *ForgeService) PublishRepository(ctx context.Context, root string, input PublishInput) (PublishResult, error) {
	host, name, description, err := s.checkPublish(root, input)
	if err != nil {
		return PublishResult{}, err
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return PublishResult{}, err
	}
	defer release()

	runner := s.workspace.git
	remotes, err := runner.Remotes(ctx, root)
	if err != nil {
		return PublishResult{}, toError(err)
	}
	if len(remotes) > 0 {
		return PublishResult{}, invalidArgument("this repository already has a remote; publish only works without one")
	}
	head, err := runner.Head(ctx, root)
	switch {
	case err != nil:
		return PublishResult{}, toError(err)
	case head.Detached:
		return PublishResult{}, invalidArgument("check out a branch first: there is nothing to push from a detached HEAD")
	case head.Unborn:
		return PublishResult{}, invalidArgument("make a commit first: the branch has nothing to push")
	}

	creator, err := s.creator(ctx, host)
	if err != nil {
		return PublishResult{}, err
	}

	owner, err := s.publishOwner(ctx, creator, input.Owner)
	if err != nil {
		return PublishResult{}, err
	}

	createCtx, cancel := context.WithTimeout(ctx, publishTimeout)
	created, err := creator.CreateRepository(createCtx, forge.RepositoryRequest{Owner: owner, Name: name, Description: description, Private: input.Private})
	cancel()
	if err != nil {
		return PublishResult{}, forgeRequestError(err)
	}

	address := cloneAddress(created)
	result := PublishResult{Name: created.FullName, URL: created.WebURL, RemoteURL: address, Private: created.Private, Branch: head.Branch, Created: true}
	if err := runner.AddRemote(ctx, root, PublishRemote, address); err != nil {
		// De repository bestaat al op de forge; zeg dat, want dit blijft staan.
		converted := remoteError(err)
		result.PushError = "the repository was created on " + host + " but origin could not be set: " + converted.Error()

		return result, nil
	}

	result.RemoteSet = true

	// De bestanden komen na het aanmaken en voor de push: een forge die de naam weigert, laat zo geen commit achter.
	added, skipped, err := s.commitStarterFiles(ctx, root, input, name, description)
	result.Added, result.Skipped = added, skipped
	if err != nil {
		result.PushError = "the starter files could not be committed: " + toError(err).Error()

		return result, nil
	}

	if err := runner.Push(ctx, root, PublishRemote, true, progressEvents(s.notifier, root, SyncPush)); err != nil {
		result.PushError = toError(err).Error()

		return result, nil
	}
	result.Pushed = true

	return result, nil
}

// commitStarterFiles schrijft de README.md en de .gitignore die de gebruiker vroeg, voor zover ze er nog niet zijn, en commit
// alleen die bestanden: wat de gebruiker al in de index had, gaat niet mee. Het geeft de namen die het committe en die het liet
// staan.
func (s *ForgeService) commitStarterFiles(ctx context.Context, root string, input PublishInput, name, description string) (added, skipped []string, err error) {
	output, err := starterOutput(StarterFiles{Gitignore: input.Gitignore})
	if err != nil {
		return nil, nil, err
	}
	if input.Readme {
		text := "# " + name + "\n"
		if description != "" {
			text += "\n" + description + "\n"
		}
		output["README.md"] = text
	}
	if len(output) == 0 {
		return nil, nil, nil
	}

	skipped, err = writeStarterFiles(root, output)
	if err != nil {
		return nil, skipped, err
	}

	for file := range output {
		if !slices.Contains(skipped, file) {
			added = append(added, file)
		}
	}
	slices.Sort(added)
	slices.Sort(skipped)
	if len(added) == 0 {
		return nil, skipped, nil
	}

	runner := s.workspace.git
	if err := runner.Stage(ctx, root, added); err != nil {
		return nil, skipped, err
	}

	args := append([]string{"commit", "--quiet", "--only", "-m", "Add " + strings.Join(added, " and "), "--"}, added...)
	if _, err := runner.Run(ctx, root, args...); err != nil {
		return nil, skipped, err
	}

	return added, skipped, nil
}

// cloneAddress is het adres dat origin krijgt: dat van de forge, of bij een forge die er geen noemt de webpagina met ".git"
// erachter, wat Forgejo, GitHub en GitLab allemaal als https-adres aannemen.
func cloneAddress(created forge.Repository) string {
	if address := strings.TrimSpace(created.CloneURL); address != "" {
		return address
	}
	if web := strings.TrimRight(strings.TrimSpace(created.WebURL), "/"); web != "" {
		return web + ".git"
	}

	return ""
}

// checkPublish controleert wat de gebruiker invulde, voor er iets gebeurt.
func (s *ForgeService) checkPublish(root string, input PublishInput) (host, name, description string, err error) {
	if err := s.workspace.require(root); err != nil {
		return "", "", "", err
	}

	host, err = forgeHost(input.Host)
	if err != nil {
		return "", "", "", err
	}

	name = strings.TrimSpace(input.Name)
	description = strings.TrimSpace(input.Description)
	switch {
	case !publishName.MatchString(name) || strings.HasSuffix(name, ".git"):
		return "", "", "", invalidArgument("a name has letters, digits, dots, dashes and underscores, and starts with a letter or digit")
	case len(description) > maxPublishDescription:
		return "", "", "", invalidArgument("the description is too long")
	case strings.ContainsFunc(description, func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' || r == 0x7f }):
		return "", "", "", invalidArgument("the description contains a control character")
	case !ownerPattern.MatchString(strings.TrimSpace(input.Owner)):
		return "", "", "", invalidArgument("choose who owns the repository")
	}

	// Een onbekend sjabloon weigert de app voordat er iets op de forge is aangemaakt.
	if _, err := starterOutput(StarterFiles{Gitignore: input.Gitignore}); err != nil {
		return "", "", "", err
	}

	return host, name, description, nil
}

// publishOwner zoekt de eigenaar die de gebruiker koos tussen wat de forge zelf geeft: de app stuurt geen eigenaar naar de
// forge die de forge niet noemde, en bij GitLab geeft dit het nummer van de groep.
func (s *ForgeService) publishOwner(ctx context.Context, creator forge.RepositoryCreator, path string) (forge.RepositoryOwner, error) {
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()

	owners, err := creator.RepositoryOwners(ctx)
	if err != nil {
		return forge.RepositoryOwner{}, forgeRequestError(err)
	}

	path = strings.TrimSpace(path)
	for _, owner := range owners {
		if strings.EqualFold(owner.Path, path) {
			return owner, nil
		}
	}

	return forge.RepositoryOwner{}, invalidArgument("you cannot create repositories under " + path + " with this token")
}
