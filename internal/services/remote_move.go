package services

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/git"
)

// Een remote naar een andere host verhuizen (canvas D36): eerst de oude remote ophalen, de repository op de nieuwe host aanmaken
// met het token van de app, elke branch en tag erheen pushen, en pas als dat lukte het adres omzetten. Er wordt nooit geforceerd: een branch die daar anders is, houdt
// de verhuizing tegen en staat in het resultaat. Het oude adres kan als tweede remote blijven, zodat er niets verdwijnt.

// moveProbeTimeout is hoe lang de app wacht op de vraag of de repository op de nieuwe host al bestaat.
const moveProbeTimeout = 20 * time.Second

// MoveInput is een verhuizing van één remote.
type MoveInput struct {
	// Remote is de naam van de remote die verhuist.
	Remote string `json:"remote"`
	// Host is de nieuwe host, zoals codeberg.org.
	Host string `json:"host"`
	// Owner is de gebruiker, organisatie of groep op de nieuwe host.
	Owner string `json:"owner"`
	// Private: een nieuwe repository is niet voor iedereen te lezen.
	Private bool `json:"private"`
	// Create: de repository aanmaken als hij er nog niet is. Daarvoor is een token voor de host nodig.
	Create bool `json:"create"`
	// Push: elke branch en tag erheen pushen voor het adres omgaat.
	Push bool `json:"push"`
	// Keep is de naam van een remote die het oude adres houdt; leeg vervangt het adres.
	Keep string `json:"keep"`
}

// MoveResult is wat een verhuizing deed.
type MoveResult struct {
	// Address is het nieuwe adres.
	Address string `json:"address"`
	// Created: de app maakte de repository aan. Existed: hij was er al.
	Created bool `json:"created"`
	Existed bool `json:"existed"`
	// Branches en Tags tellen wat er nu op de nieuwe host staat.
	Branches int `json:"branches"`
	Tags     int `json:"tags"`
	// Rejected zijn de branches en tags die daar anders zijn; dan is het adres niet omgezet.
	Rejected []string `json:"rejected"`
	// Switched: het adres van de remote wijst nu naar de nieuwe host.
	Switched bool `json:"switched"`
	// Problem zegt in één zin waarom het stopte; leeg als alles lukte.
	Problem string `json:"problem"`
}

// MoveRemote verhuist een remote van de repository in de tab naar een andere host.
func (s *ForgeService) MoveRemote(ctx context.Context, root string, input MoveInput) (MoveResult, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return MoveResult{}, err
	}
	defer release()

	return s.moveRemote(ctx, root, input)
}

// moveRemote doet de verhuizing; de aanroeper heeft het slot. Een fout is invoer die niet kan; wat onderweg misgaat (de host
// weigert, een branch is daar anders) staat in Problem, met wat er al gebeurd was.
func (s *ForgeService) moveRemote(ctx context.Context, root string, input MoveInput) (MoveResult, error) {
	runner := s.workspace.git

	host, err := forgeHost(input.Host)
	if err != nil {
		return MoveResult{}, err
	}
	owner := strings.Trim(strings.TrimSpace(input.Owner), "/")
	if host == "dev.azure.com" {
		return MoveResult{}, invalidArgument("name the organization too: dev.azure.com/your-organization")
	}
	if !ownerPattern.MatchString(owner) || (isAzureHost(host) && strings.Contains(owner, "/")) {
		return MoveResult{}, invalidArgument("choose who owns the repository on " + host)
	}
	if err := git.CheckRemoteName(input.Remote); err != nil {
		return MoveResult{}, invalidArgument(err.Error())
	}
	if input.Keep != "" {
		if err := git.CheckRemoteName(input.Keep); err != nil {
			return MoveResult{}, invalidArgument(err.Error())
		}
	}

	old, err := addressOfRemote(ctx, runner, root, input.Remote)
	if err != nil {
		return MoveResult{}, err
	}
	name := projectName(old)
	if !publishName.MatchString(name) {
		return MoveResult{}, invalidArgument("the address of " + input.Remote + " has no project name the app can use")
	}

	ssh := isSSHAddress(old)
	result := MoveResult{Address: addressOn(host, owner+"/"+name, ssh), Rejected: []string{}}

	// Een eigen push-adres wijst nog naar de oude host: dat gaat weg, en alleen de remote die het oude adres houdt, neemt
	// het mee.
	pushURLs, err := runner.RemotePushURLs(ctx, root, input.Remote)
	if err != nil {
		return MoveResult{}, toError(err)
	}
	elsewhere := func(address string) bool { return address != old && address != result.Address }
	if input.Keep == "" && slices.ContainsFunc(pushURLs, elsewhere) {
		result.Problem = input.Remote + " has its own push address (" + strings.Join(pushURLs, ", ") +
			"); keep the old address as a second remote, or remove the push address first, then move again"

		return result, nil
	}

	// Voor de push: wat anderen op de oude host zetten sinds de laatste fetch, moet mee.
	if input.Push {
		if err := runner.FetchEveryBranch(ctx, root, input.Remote); err != nil {
			result.Problem = "fetching from " + input.Remote + " failed, so nothing was moved: " + toError(err).Error()

			return result, nil
		}
	}

	if input.Create || input.Push {
		if !s.moveTarget(ctx, root, input, host, owner, name, ssh, &result) {
			return result, nil
		}
	}

	if input.Push {
		pushed, err := runner.PushAll(ctx, root, result.Address, input.Remote)
		result.Branches, result.Tags = pushed.Branches, pushed.Tags
		switch {
		case len(pushed.Rejected) > 0:
			result.Rejected = pushed.Rejected
			result.Problem = strconv.Itoa(len(pushed.Rejected)) + " on " + host + " differ from here (" + strings.Join(pushed.Rejected, ", ") +
				"); fetch and merge first, then move again"

			return result, nil
		case err != nil:
			result.Problem = "pushing to " + host + " failed: " + toError(err).Error()

			return result, nil
		case len(pushed.Diverged) > 0 && input.Keep == "":
			result.Problem = strings.Join(pushed.Diverged, ", ") + " differ between here and " + input.Remote +
				"; keep the old address as a second remote, or pull first, then move again"

			return result, nil
		}
	}

	if input.Keep != "" {
		if err := keepRemote(ctx, runner, root, input.Keep, old, result.Address, pushURLs); err != nil {
			result.Problem = "the old address could not be kept as " + input.Keep + ": " + remoteError(err).Error()

			return result, nil
		}
	}
	if err := runner.SetRemoteURL(ctx, root, input.Remote, result.Address); err != nil {
		result.Problem = "the address could not be changed: " + remoteError(err).Error()

		return result, nil
	}
	result.Switched = true
	if len(pushURLs) > 0 {
		if err := runner.SetRemotePushURL(ctx, root, input.Remote, ""); err != nil {
			result.Problem = "the address changed, but " + input.Remote + " still has its old push address: " + remoteError(err).Error()

			return result, nil
		}
	}

	// De remote branches komen nog van de oude host; ophalen zet ze goed, zonder te prunen: wat de nieuwe host niet heeft, blijft
	// zichtbaar. Lukt het niet, dan doet de volgende fetch het.
	_ = runner.FetchRemoteKeeping(ctx, root, input.Remote)

	return result, nil
}

// keepRemote maakt remote name met het oude adres en de oude push-adressen; een push-adres dat al naar de nieuwe host
// wijst, hoort daar niet bij.
func keepRemote(ctx context.Context, runner *git.Runner, root, name, old, moved string, pushURLs []string) error {
	if err := runner.AddRemote(ctx, root, name, old); err != nil {
		return err
	}
	for _, address := range pushURLs {
		if address == moved {
			continue
		}
		if err := runner.AddRemotePushURL(ctx, root, name, address); err != nil {
			return err
		}
	}

	return nil
}

// moveTarget zorgt dat de repository op de nieuwe host er is: bestaat hij al, dan is dat goed; anders maakt hij hem aan als dat
// gevraagd is. `false` als de verhuizing hier stopt (Problem zegt waarom).
func (s *ForgeService) moveTarget(ctx context.Context, root string, input MoveInput, host, owner, name string, ssh bool, result *MoveResult) bool {
	probeCtx, cancel := context.WithTimeout(ctx, moveProbeTimeout)
	_, err := s.workspace.git.ProbeRemote(probeCtx, root, result.Address)
	cancel()

	if err == nil {
		result.Existed = true

		return true
	}

	if !input.Create {
		result.Problem = "there is no repository at " + result.Address + " that the app can read; tick Create to make it"

		return false
	}

	created, err := s.createOn(ctx, host, owner, name, input.Private)
	if err != nil {
		result.Problem = "could not create it on " + host + ": " + err.Error()

		return false
	}

	result.Created = true
	// De forge weet het adres het best: Bitbucket zet de naam bijvoorbeeld in kleine letters.
	switch {
	case ssh && created.SSHURL != "":
		result.Address = created.SSHURL
	case !ssh && created.CloneURL != "":
		result.Address = created.CloneURL
	}

	return true
}

// createOn maakt een lege repository op host, onder een eigenaar die de forge zelf noemt.
func (s *ForgeService) createOn(ctx context.Context, host, owner, name string, private bool) (forge.Repository, error) {
	creator, err := s.creator(ctx, host)
	if err != nil {
		return forge.Repository{}, err
	}

	chosen, err := s.publishOwner(ctx, creator, owner)
	if err != nil {
		return forge.Repository{}, err
	}

	createCtx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()

	created, err := creator.CreateRepository(createCtx, forge.RepositoryRequest{Owner: chosen, Name: name, Private: private})
	if err != nil {
		return forge.Repository{}, forgeRequestError(err)
	}

	return created, nil
}

// addressOfRemote geeft het adres van remote name, of een fout als die er niet is.
func addressOfRemote(ctx context.Context, runner *git.Runner, root, name string) (string, error) {
	infos, err := runner.RemoteList(ctx, root)
	if err != nil {
		return "", toError(err)
	}

	for _, info := range infos {
		if info.Name == name {
			return info.URL, nil
		}
	}

	return "", remoteError(fmt.Errorf("%w: %s", git.ErrNoSuchRemote, name))
}

// projectName is het laatste deel van het pad van een adres, zonder ".git": "app" uit git@host:me/app.git.
func projectName(address string) string {
	path := strings.TrimRight(pathOf(address), "/")
	if slash := strings.LastIndexAny(path, "/:"); slash >= 0 {
		path = path[slash+1:]
	}

	return strings.TrimSuffix(path, ".git")
}

// pathOf is het pad van een adres na de host: "me/app.git" uit https://host/me/app.git en uit git@host:me/app.git.
func pathOf(address string) string {
	if _, rest, ok := strings.Cut(address, "://"); ok {
		if _, path, found := strings.Cut(rest, "/"); found {
			return path
		}

		return ""
	}

	if _, path, ok := strings.Cut(address, ":"); ok {
		return strings.TrimPrefix(path, "/")
	}

	return address
}

// isSSHAddress: ssh://… of scp-stijl (git@host:pad); een map of https is het niet.
func isSSHAddress(address string) bool {
	if scheme, _, ok := strings.Cut(address, "://"); ok {
		return strings.EqualFold(scheme, "ssh") || strings.EqualFold(scheme, "git+ssh")
	}

	colon := strings.IndexByte(address, ':')
	slash := strings.IndexAny(address, `/\`)

	return colon > 1 && (slash < 0 || colon < slash)
}

// isAzureHost: host is "dev.azure.com/organisatie" of het oude organisatie.visualstudio.com.
func isAzureHost(host string) bool {
	return strings.HasPrefix(host, "dev.azure.com/") || strings.HasSuffix(host, ".visualstudio.com")
}

// addressOn is het adres van project (eigenaar/naam) op host, via SSH of HTTPS.
func addressOn(host, project string, ssh bool) string {
	if isAzureHost(host) {
		return azureAddress(host, project, ssh)
	}
	if ssh {
		return "git@" + host + ":" + project + ".git"
	}

	return "https://" + host + "/" + project + ".git"
}

// azureAddress is addressOn voor Azure DevOps, waar de eigenaar een project is: https met _git ertussen, ssh in de vorm
// v3/organisatie/project/repository.
func azureAddress(host, project string, ssh bool) string {
	owner, name, _ := strings.Cut(project, "/")
	owner, name = url.PathEscape(owner), url.PathEscape(name)
	if !ssh {
		return "https://" + host + "/" + owner + "/_git/" + name
	}

	organization, old := strings.CutSuffix(host, ".visualstudio.com")
	server := "vs-ssh.visualstudio.com"
	if !old {
		organization, server = strings.TrimPrefix(host, "dev.azure.com/"), "ssh.dev.azure.com"
	}

	return "git@" + server + ":v3/" + organization + "/" + owner + "/" + name
}
