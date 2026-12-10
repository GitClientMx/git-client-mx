package git

import (
	"context"
	"errors"
	"fmt"
	"maps"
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
	// Default: dit is de standaard-remote (remote.pushDefault).
	Default bool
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

	standard, err := r.DefaultRemote(ctx, root)
	if err != nil {
		return nil, err
	}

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

		info := RemoteInfo{Name: name, URL: StripCredentials(strings.TrimSpace(string(fetch))), Default: name == standard}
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

	standard, err := r.DefaultRemote(ctx, root)
	if err != nil {
		return err
	}

	if _, err := r.Run(ctx, root, "remote", "rename", "--", oldName, newName); err != nil {
		return err
	}

	// De standaard verhuist mee: niet elke git doet dat, en checkout.defaultRemote doet hij nooit.
	if standard == oldName {
		return r.SetDefaultRemote(ctx, root, newName)
	}

	return nil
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

	standard, err := r.DefaultRemote(ctx, root)
	if err != nil {
		return err
	}

	if _, err := r.Run(ctx, root, "remote", "remove", "--", name); err != nil {
		return err
	}

	// Een standaard die er niet meer is, laat push en checkout naar een remote zoeken die weg is.
	if standard == name {
		return r.SetDefaultRemote(ctx, root, "")
	}

	return nil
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

// SetRemotePushURL geeft een remote een eigen adres om naartoe te pushen; leeg haalt het weg, zodat hij weer naar zijn
// gewone adres pusht.
func (r *Runner) SetRemotePushURL(ctx context.Context, root, name, address string) error {
	if err := CheckRemoteName(name); err != nil {
		return err
	}
	if address != "" {
		if err := CheckRemoteURL(address); err != nil {
			return err
		}
	}
	if err := r.requireRemote(ctx, root, name, true); err != nil {
		return err
	}

	if address == "" {
		// Exitcode 5: er was geen push-adres; dan is er niets te doen.
		if _, err := r.Run(ctx, root, "config", "--unset-all", "remote."+name+".pushurl"); err != nil && !isExit(err, 5) {
			return err
		}

		return nil
	}

	_, err := r.Run(ctx, root, "remote", "set-url", "--push", "--", name, address)

	return err
}

// RemotePushURLs geeft de eigen push-adressen van een remote zoals ze in de config staan, zonder wachtwoord of token;
// leeg als hij naar zijn gewone adres pusht.
func (r *Runner) RemotePushURLs(ctx context.Context, root, name string) ([]string, error) {
	if err := CheckRemoteName(name); err != nil {
		return nil, err
	}

	out, err := r.Read(ctx, root, "config", "--get-all", "remote."+name+".pushurl")
	if isExit(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var addresses []string
	for line := range strings.Lines(string(out)) {
		addresses = append(addresses, StripCredentials(strings.TrimRight(line, "\r\n")))
	}

	return addresses, nil
}

// AddRemotePushURL geeft een remote er een push-adres bij.
func (r *Runner) AddRemotePushURL(ctx context.Context, root, name, address string) error {
	if err := CheckRemoteName(name); err != nil {
		return err
	}
	if err := CheckRemoteURL(address); err != nil {
		return err
	}
	if err := r.requireRemote(ctx, root, name, true); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "remote", "set-url", "--add", "--push", "--", name, address)

	return err
}

// FetchEveryBranch haalt elke branch van remote op, ook als hij maar een deel volgt, voor hij verhuist. Er wordt niet
// geprunet: wat daar niet (meer) staat, blijft hier. Git mag om een wachtwoord vragen, zoals bij de push erna.
func (r *Runner) FetchEveryBranch(ctx context.Context, root, remote string) error {
	if err := CheckRemoteName(remote); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "fetch", "--no-prune", "--no-recurse-submodules", "--quiet", "--end-of-options",
		remote, "+refs/heads/*:refs/remotes/"+remote+"/*")

	return err
}

// RemoteProbe is wat de server achter een adres zegt, zonder dat er iets opgehaald is.
type RemoteProbe struct {
	// Branches is het aantal branches op de server.
	Branches int
	// DefaultBranch is de branch waar HEAD op de server naar wijst; leeg als de server het niet zegt.
	DefaultBranch string
}

// ProbeRemote vraagt de server achter address welke branches er zijn en welke de standaard is (git ls-remote). Er wordt niets
// gevraagd: een server die een wachtwoord wil dat de app niet heeft, geeft een fout. Het adres gaat eerst door CheckRemoteURL.
func (r *Runner) ProbeRemote(ctx context.Context, root, address string) (RemoteProbe, error) {
	if err := CheckRemoteURL(address); err != nil {
		return RemoteProbe{}, err
	}

	out, err := r.RunQuietly(ctx, root, "ls-remote", "--symref", "--end-of-options", address, "HEAD", "refs/heads/*")
	if err != nil {
		return RemoteProbe{}, err
	}

	return parseProbe(string(out)), nil
}

// parseProbe leest de uitvoer van ls-remote --symref: "ref: refs/heads/main<TAB>HEAD" en "<hash><TAB>refs/heads/<naam>".
func parseProbe(out string) RemoteProbe {
	var probe RemoteProbe

	for line := range strings.Lines(out) {
		left, ref, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		switch {
		case !ok:
		case ref == "HEAD" && strings.HasPrefix(left, "ref: "):
			probe.DefaultBranch = strings.TrimPrefix(strings.TrimPrefix(left, "ref: "), "refs/heads/")
		case strings.HasPrefix(ref, "refs/heads/"):
			probe.Branches++
		}
	}

	return probe
}

// DefaultRemote geeft de standaard-remote van de repository (remote.pushDefault); leeg als er geen is.
func (r *Runner) DefaultRemote(ctx context.Context, root string) (string, error) {
	out, err := r.Read(ctx, root, "config", "--get", "remote.pushDefault")
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// SetDefaultRemote maakt name de standaard-remote: waar push en checkout heen gaan voor een branch zonder upstream
// (remote.pushDefault en checkout.defaultRemote, in de config van de repository). Leeg haalt de standaard weg.
func (r *Runner) SetDefaultRemote(ctx context.Context, root, name string) error {
	if name != "" {
		if err := CheckRemoteName(name); err != nil {
			return err
		}
		if err := r.requireRemote(ctx, root, name, true); err != nil {
			return err
		}
	}

	for _, key := range []string{"remote.pushDefault", "checkout.defaultRemote"} {
		if err := r.SetScopedConfig(ctx, root, "local", key, name); err != nil {
			return err
		}
	}

	return nil
}

// PushAllResult is wat PushAll deed.
type PushAllResult struct {
	// Branches en Tags tellen wat er nu op de server staat zoals hier: nieuw gepusht, vooruitgezet of al gelijk.
	Branches int
	Tags     int
	// Rejected zijn de branches en tags die de server weigerde, meestal omdat ze daar anders zijn; nooit geforceerd.
	Rejected []string
	// Diverged zijn de branches die hier en op de oude remote elk eigen commits hebben; alleen die van hier is gepusht.
	Diverged []string
}

// PushAll pusht elke branch en tag naar address, zonder te forceren en zonder iets op de server weg te halen: om een
// repository naar een andere host te verhuizen. Een ref die daar anders is, staat in Rejected; dat is geen fout. Ook wat alleen
// op de oude remote from staat gaat mee: een branch zonder lokale tegenhanger, of een die hier achterloopt.
func (r *Runner) PushAll(ctx context.Context, root, address, from string) (PushAllResult, error) {
	if err := CheckRemoteURL(address); err != nil {
		return PushAllResult{}, err
	}

	behind, extra, diverged, err := r.remoteOnlyRefspecs(ctx, root, from)
	if err != nil {
		return PushAllResult{}, err
	}

	push := []string{"push", "--porcelain", "--end-of-options", address}
	// De aanvullingen gaan in een eigen push, want een "^" sluit ook een refspec met hetzelfde doel uit. Ze gaan eerst: loopt
	// elke branch hier achter, dan houdt de andere push niets over, en dat weigert git bij een lege repository.
	var out []byte
	if len(extra) > 0 {
		out, err = r.Run(ctx, root, slices.Concat(push, extra)...)
	}
	if err == nil || len(parsePushAll(string(out)).Rejected) > 0 {
		var more []byte
		more, err = r.Run(ctx, root, slices.Concat(push, []string{"refs/heads/*:refs/heads/*", "refs/tags/*:refs/tags/*"}, behind)...)
		out = append(out, more...)
	}

	result := parsePushAll(string(out))
	result.Diverged = diverged
	if len(result.Rejected) > 0 {
		return result, nil
	}

	return result, err
}

// remoteOnlyRefspecs geeft de refspecs voor wat remote heeft en de lokale branches niet: een ontbrekende branch, en een branch
// die hier achterloopt (excludes houdt dan de lokale uit de eerste push). diverged zijn de branches
// waar beide kanten eigen commits hebben.
func (r *Runner) remoteOnlyRefspecs(ctx context.Context, root, remote string) (excludes, refspecs, diverged []string, err error) {
	if err := CheckRemoteName(remote); err != nil {
		return nil, nil, nil, err
	}

	prefix := "refs/remotes/" + remote + "/"
	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(symref)", "refs/heads/", prefix)
	if err != nil {
		return nil, nil, nil, err
	}

	local, there := map[string]string{}, map[string]string{}
	for line := range strings.Lines(string(out)) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\x00")
		// Een symref zoals origin/HEAD is geen branch.
		if len(fields) < 3 || fields[2] != "" {
			continue
		}
		if name, ok := strings.CutPrefix(fields[0], "refs/heads/"); ok {
			local[name] = fields[1]
		} else if name, ok := strings.CutPrefix(fields[0], prefix); ok {
			there[name] = fields[1]
		}
	}

	for _, name := range slices.Sorted(maps.Keys(there)) {
		push := prefix + name + ":refs/heads/" + name
		here, exists := local[name]
		if !exists {
			refspecs = append(refspecs, push)

			continue
		}

		contained, err := r.IsAncestor(ctx, root, there[name], here)
		if err != nil {
			return nil, nil, nil, err
		}
		if contained {
			continue
		}

		behind, err := r.IsAncestor(ctx, root, here, there[name])
		if err != nil {
			return nil, nil, nil, err
		}
		if behind {
			excludes = append(excludes, "^refs/heads/"+name)
			refspecs = append(refspecs, push)
		} else {
			diverged = append(diverged, name)
		}
	}

	return excludes, refspecs, diverged, nil
}

// parsePushAll leest de regels van push --porcelain: "<teken>\t<van>:<naar>\t<samenvatting>". "!" is geweigerd; " ", "*" en
// "=" betekenen dat de ref er nu staat.
func parsePushAll(out string) PushAllResult {
	var result PushAllResult

	for line := range strings.Lines(out) {
		fields := strings.Split(strings.TrimRight(line, "\r\n"), "\t")
		if len(fields) < 2 || len(fields[0]) != 1 {
			continue
		}

		_, to, _ := strings.Cut(fields[1], ":")
		switch fields[0] {
		case "!":
			result.Rejected = append(result.Rejected, strings.TrimPrefix(strings.TrimPrefix(to, "refs/heads/"), "refs/tags/"))
		case " ", "*", "=", "+":
			if strings.HasPrefix(to, "refs/tags/") {
				result.Tags++
			} else if strings.HasPrefix(to, "refs/heads/") {
				result.Branches++
			}
		}
	}

	return result
}
