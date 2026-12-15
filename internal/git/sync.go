package git

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// ErrNoUpstream betekent dat de huidige branch geen upstream heeft om mee te synchroniseren.
var ErrNoUpstream = errors.New("git: branch has no upstream")

// ErrPushRejected betekent dat de remote de push weigerde, meestal omdat er daar commits staan
// die lokaal nog ontbreken.
var ErrPushRejected = errors.New("git: push rejected")

// ErrDetached betekent dat HEAD losgekoppeld is; pull en push hebben dan geen branch.
var ErrDetached = errors.New("git: HEAD is detached")

// Remotes geeft de namen van de remotes, zoals "origin".
func (r *Runner) Remotes(ctx context.Context, root string) ([]string, error) {
	out, err := r.Read(ctx, root, "remote")
	if err != nil {
		return nil, err
	}

	return strings.Fields(string(out)), nil
}

// RemoteURL geeft het adres van de remote van de repository, om te tonen: die van de upstream van
// de huidige branch, anders origin, anders de enige remote. Leeg als er geen remote is, of als er
// geen te kiezen valt. Een wachtwoord of token in het adres (`https://jan:token@host/…`) blijft
// er niet in staan.
func (r *Runner) RemoteURL(ctx context.Context, root string) (string, error) {
	name, err := r.displayRemote(ctx, root)
	if err != nil || name == "" {
		return "", err
	}

	out, err := r.Read(ctx, root, "remote", "get-url", "--", name)
	if err != nil {
		return "", err
	}

	return StripCredentials(strings.TrimSpace(string(out))), nil
}

func (r *Runner) displayRemote(ctx context.Context, root string) (string, error) {
	// Zonder upstream (of zonder branch) valt hij terug op de namen van de remotes.
	if _, remote, err := r.Upstream(ctx, root); err == nil && remote != "" && remote != "." {
		return remote, nil
	}

	remotes, err := r.Remotes(ctx, root)
	if err != nil {
		return "", err
	}

	switch {
	case slices.Contains(remotes, "origin"):
		return "origin", nil
	case len(remotes) == 1:
		return remotes[0], nil
	default:
		return "", nil
	}
}

// StripCredentials haalt het wachtwoord of token uit een adres. Bij http en https verdwijnt de hele
// userinfo (daar staat een token vaak als gebruikersnaam); bij ssh blijft de gebruikersnaam staan,
// want die hoort bij het adres ("ssh://git@host/…"). Een adres in scp-stijl (`git@host:pad`) heeft
// geen wachtwoord en blijft zoals het is.
func StripCredentials(raw string) string {
	if !strings.Contains(raw, "://") {
		return raw
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}

	if parsed.Scheme == "http" || parsed.Scheme == "https" {
		parsed.User = nil
	} else {
		parsed.User = url.User(parsed.User.Username())
	}

	return parsed.String()
}

// Fetch haalt alle remotes op en ruimt remote branches op die op de server weg zijn.
func (r *Runner) Fetch(ctx context.Context, root string, onProgress func(Progress)) error {
	_, err := r.RunProgress(ctx, root, onProgress, "fetch", "--all", "--prune", "--progress")

	return err
}

// FetchRemoteQuietly haalt één remote op zonder iets te vragen: vraagt hij om een wachtwoord of
// passphrase, dan mislukt het. Voor ophalen op de achtergrond.
func (r *Runner) FetchRemoteQuietly(ctx context.Context, root, remote string) error {
	_, err := r.RunQuietly(ctx, root, "fetch", "--prune", "--quiet", "--end-of-options", remote)

	return err
}

// FetchRemoteKeeping haalt één remote op zonder te prunen: remote branches die daar niet (meer) staan, blijven. Voor na het
// verhuizen van een remote.
func (r *Runner) FetchRemoteKeeping(ctx context.Context, root, remote string) error {
	_, err := r.RunQuietly(ctx, root, "fetch", "--no-prune", "--quiet", "--end-of-options", remote)

	return err
}

// FetchAllRemotes geeft de remotes die fetch --all ophaalt: alle, behalve die met
// remote.<naam>.skipFetchAll.
func (r *Runner) FetchAllRemotes(ctx context.Context, root string) ([]string, error) {
	remotes, err := r.Remotes(ctx, root)
	if err != nil || len(remotes) == 0 {
		return remotes, err
	}

	// Zonder één skipFetchAll in de config is de exitcode 1; dan doen ze allemaal mee.
	out, err := r.Read(ctx, root, "config", "--type=bool", "--get-regexp", `^remote\..*\.skipfetchall$`)
	if err != nil {
		return remotes, nil
	}

	skip := map[string]bool{}
	for line := range strings.Lines(string(out)) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		name := strings.TrimSuffix(strings.TrimPrefix(key, "remote."), ".skipfetchall")
		skip[name] = value == "true"
	}

	return slices.DeleteFunc(remotes, func(name string) bool { return skip[name] }), nil
}

// Upstream geeft de upstream van de huidige branch, zoals "origin/main", en de remote ervan.
func (r *Runner) Upstream(ctx context.Context, root string) (upstream, remote string, err error) {
	branch, err := r.currentBranch(ctx, root)
	if err != nil {
		return "", "", err
	}

	upstream, err = r.upstreamOf(ctx, root, branch)
	if err != nil {
		return "", "", err
	}
	if upstream == "" {
		return "", "", ErrNoUpstream
	}

	out, err := r.Read(ctx, root, "config", "--get", "branch."+branch+".remote")
	if err != nil {
		return "", "", ErrNoUpstream
	}

	return upstream, strings.TrimSpace(string(out)), nil
}

// AheadBehind telt de commits die HEAD voor en achter loopt op upstream.
func (r *Runner) AheadBehind(ctx context.Context, root, upstream string) (ahead, behind int, err error) {
	out, err := r.Read(ctx, root, "rev-list", "--left-right", "--count", "--end-of-options", "HEAD..."+upstream)
	if err != nil {
		return 0, 0, err
	}

	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return 0, 0, errors.New("git rev-list: unexpected output")
	}

	ahead, err1 := strconv.Atoi(fields[0])
	behind, err2 := strconv.Atoi(fields[1])
	if err := errors.Join(err1, err2); err != nil {
		return 0, 0, fmt.Errorf("git rev-list: unexpected output: %w", err)
	}

	return ahead, behind, nil
}

// FetchRemote haalt één remote op.
func (r *Runner) FetchRemote(ctx context.Context, root, remote string, onProgress func(Progress)) error {
	_, err := r.RunProgress(ctx, root, onProgress, "fetch", "--prune", "--progress", "--end-of-options", remote)

	return err
}

// FastForward zet de huidige branch vooruit naar upstream, als dat zonder merge kan.
func (r *Runner) FastForward(ctx context.Context, root, upstream string) error {
	_, err := r.Run(ctx, root, "merge", "--ff-only", "--end-of-options", upstream)

	return err
}

// Merge voegt rev samen in de huidige branch, met het standaardbericht van git. Met noFF komt er
// altijd een merge-commit, ook als een fast-forward kan; anders beslist git (en merge.ff in de
// config). Bij conflicten stopt git halverwege; Operation meldt dan de merge.
func (r *Runner) Merge(ctx context.Context, root, rev string, noFF bool) error {
	return r.merge(ctx, root, rev, noFF)
}

// MergeSide is de kant die wint waar beide branches dezelfde regels veranderden.
type MergeSide string

// De kanten van MergeFavoring: de huidige branch, of de branch die erin gaat.
const (
	MergeOurs   MergeSide = "ours"
	MergeTheirs MergeSide = "theirs"
)

// MergeFavoring is Merge waarbij botsende regels van side komen (-X ours of -X theirs). Andere
// conflicten, zoals verwijderd tegen gewijzigd, houden de merge nog steeds op.
func (r *Runner) MergeFavoring(ctx context.Context, root, rev string, noFF bool, side MergeSide) error {
	if side != MergeOurs && side != MergeTheirs {
		return fmt.Errorf("git merge: unknown side %q", side)
	}

	return r.merge(ctx, root, rev, noFF, "-X", string(side))
}

func (r *Runner) merge(ctx context.Context, root, rev string, noFF bool, extra ...string) error {
	args := append([]string{"merge", "--no-edit"}, extra...)
	if noFF {
		args = append(args, "--no-ff")
	}
	_, err := r.Run(ctx, root, append(args, "--end-of-options", rev)...)

	return err
}

// MergeWithMessage voegt rev samen in de huidige branch, altijd met een merge-commit, met message
// als bericht. Bij conflicten stopt git halverwege, met message in MERGE_MSG: afronden gebruikt
// het dan.
func (r *Runner) MergeWithMessage(ctx context.Context, root, rev, message string) error {
	// -m met de waarde als eigen argument: ook een bericht dat met "-" begint, is dan een bericht.
	_, err := r.Run(ctx, root, "merge", "--no-ff", "--no-edit", "-m", message, "--end-of-options", rev)

	return err
}

type linearRebaseKey struct{}

// WithLinearRebase zegt dat een Rebase met deze context merges laat vallen, ook als de gebruiker
// rebase.rebaseMerges aan heeft: voor een vraag die dat zo aankondigt.
func WithLinearRebase(ctx context.Context) context.Context {
	return context.WithValue(ctx, linearRebaseKey{}, true)
}

// Rebase zet de eigen commits van de huidige branch bovenop upstream, zonder interactie. Andere branches
// blijven staan, ook met rebase.updateRefs: de app noemt ze niet en Undo zet ze niet terug.
// rebase.rebaseMerges van de gebruiker geldt, behalve met WithLinearRebase.
func (r *Runner) Rebase(ctx context.Context, root, upstream string) error {
	args := []string{"rebase", "--no-update-refs"}
	if linear, _ := ctx.Value(linearRebaseKey{}).(bool); linear {
		args = append(args, "--no-rebase-merges")
	}
	_, err := r.Run(ctx, root, append(args, "--end-of-options", upstream)...)

	return err
}

// PullRebase leest pull.rebase uit de config: "true", "false", "merges", "interactive", of leeg
// als de gebruiker het niet zelf ingesteld heeft.
//
// De systeemconfig telt niet mee: de installer van Git for Windows zet daar pull.rebase=false als
// standaard, en dan zou de app nooit vragen. Alleen een keuze in de repository of in de globale
// config van de gebruiker geldt als bewuste keuze.
func (r *Runner) PullRebase(ctx context.Context, root string) (string, error) {
	out, err := r.Read(ctx, root, "config", "--show-scope", "--get", "pull.rebase")
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	// "<scope>\t<waarde>", zoals "system\tfalse".
	scope, value, _ := strings.Cut(strings.TrimSpace(string(out)), "\t")
	if scope == "system" {
		return "", nil
	}

	return value, nil
}

// SetPullRebase zet pull.rebase in de config van deze repository.
func (r *Runner) SetPullRebase(ctx context.Context, root string, rebase bool) error {
	value := "false"
	if rebase {
		value = "true"
	}
	_, err := r.Run(ctx, root, "config", "--local", "pull.rebase", value)

	return err
}

// Push pusht de huidige branch naar zijn upstream. Zonder upstream pusht hij naar remote en stelt
// hem daar als upstream in. Een weigering van de server is ErrPushRejected.
func (r *Runner) Push(ctx context.Context, root, remote string, setUpstream bool, onProgress func(Progress)) error {
	// Geen tags erbij, wat push.followTags ook zegt.
	args := []string{"-c", "push.followTags=false", "push", "--progress", "--porcelain"}
	if !setUpstream {
		// Naar waar git zelf zou pushen (branch.<x>.pushRemote, remote.pushDefault, de upstream), maar met een expliciete refspec: een
		// remote.<x>.push of push.default=matching in de config kan er anders meer of geforceerd mee laten gaan dan de gebruiker zag.
		if target, err := r.pushTarget(ctx, root); err == nil && target != nil {
			args = append(args, "--end-of-options", target[0], "refs/heads/"+target[1]+":"+target[2])
		}
	}
	if setUpstream {
		branch, err := r.currentBranch(ctx, root)
		if err != nil {
			return err
		}
		args = append(args, "--set-upstream", "--end-of-options", remote, "refs/heads/"+branch)
	}

	out, err := r.RunProgress(ctx, root, onProgress, args...)

	// Met --porcelain staat per ref een regel op stdout; "!" vooraan betekent geweigerd. Dat is
	// betrouwbaarder dan de (vertaalbare) melding op stderr.
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "!\t") {
			return ErrPushRejected
		}
	}

	return err
}

// pushTarget geeft de huidige branch, de remote en de ref waar `git push` hem heen zou sturen, of nil als dat niet te bepalen is.
func (r *Runner) pushTarget(ctx context.Context, root string) ([]string, error) {
	branch, err := r.currentBranch(ctx, root)
	if err != nil {
		return nil, err
	}

	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(push:remotename)%00%(push:remoteref)", "refs/heads/"+branch)
	if err != nil {
		return nil, err
	}

	remote, ref, _ := strings.Cut(strings.TrimSpace(string(out)), "\x00")
	if remote == "" || strings.HasPrefix(remote, "-") || !strings.HasPrefix(ref, "refs/heads/") {
		return nil, nil
	}

	return []string{remote, branch, ref}, nil
}

func (r *Runner) currentBranch(ctx context.Context, root string) (string, error) {
	head, err := r.Head(ctx, root)
	if err != nil {
		return "", err
	}
	if head.Detached {
		return "", ErrDetached
	}

	return head.Branch, nil
}

// RemoteName is de remote waar de app mee praat voor root: die van de upstream van de huidige
// branch, anders origin, anders de enige remote. Leeg als er geen te kiezen valt (zie RemoteURL).
func (r *Runner) RemoteName(ctx context.Context, root string) (string, error) {
	return r.displayRemote(ctx, root)
}

// PushBranch pusht de lokale branch naar remote, ook als hij niet de huidige is (een branch van
// een andere worktree), en zet daar zijn upstream. Een branch met die naam die op de remote
// verder staat, geeft ErrPushRejected: de app forceert nooit.
func (r *Runner) PushBranch(ctx context.Context, root, remote, branch string, onProgress func(Progress)) error {
	if remote == "" || strings.HasPrefix(remote, "-") || branch == "" || strings.HasPrefix(branch, "-") {
		return ErrInvalidRevision
	}

	out, err := r.RunProgress(ctx, root, onProgress, "push", "--progress", "--porcelain", "--set-upstream", "--end-of-options", remote, "refs/heads/"+branch+":refs/heads/"+branch)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "!\t") {
			return ErrPushRejected
		}
	}

	return err
}

// PushTag pusht de lokale tag naar remote, zonder te forceren: staat er onder die naam al een andere
// tag, dan geeft het ErrPushRejected.
func (r *Runner) PushTag(ctx context.Context, root, remote, tag string, onProgress func(Progress)) error {
	if remote == "" || strings.HasPrefix(remote, "-") || tag == "" || strings.HasPrefix(tag, "-") {
		return ErrInvalidRevision
	}

	out, err := r.RunProgress(ctx, root, onProgress, "push", "--progress", "--porcelain", "--end-of-options", remote, "refs/tags/"+tag+":refs/tags/"+tag)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "!\t") {
			return ErrPushRejected
		}
	}

	return err
}

// TagsMerged geeft de namen van de tags die vanaf HEAD te bereiken zijn: de releases die in deze
// branch zitten.
func (r *Runner) TagsMerged(ctx context.Context, root string) ([]string, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--merged", "HEAD", "--format=%(refname:short)", "refs/tags")
	if err != nil {
		return nil, err
	}

	return strings.Fields(string(out)), nil
}

// CountSince telt de commits die vanaf HEAD te bereiken zijn en niet vanaf rev (rev..HEAD).
func (r *Runner) CountSince(ctx context.Context, root, rev string) (int, error) {
	if !ValidRevision(rev) {
		return 0, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "rev-list", "--count", rev+"..HEAD", "--")
	if err != nil {
		return 0, err
	}

	return strconv.Atoi(strings.TrimSpace(string(out)))
}
