package git

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ErrInvalidRevision betekent dat een hash geen hash is. Alles wat als revisie naar git gaat,
// moet langs deze controle: een waarde als "--output=x" zou anders een optie zijn.
var ErrInvalidRevision = errors.New("git: invalid revision")

var hashPattern = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

// ValidHash zegt of s een (verkorte) commit-hash is.
func ValidHash(s string) bool {
	return hashPattern.MatchString(s)
}

// RefKind is het soort ref dat naar een commit wijst.
type RefKind string

// De soorten refs.
const (
	// RefHead is een losgekoppelde HEAD.
	RefHead   RefKind = "head"
	RefBranch RefKind = "branch"
	RefRemote RefKind = "remote"
	RefTag    RefKind = "tag"
)

// Ref is een branch, tag of HEAD die naar een commit wijst.
type Ref struct {
	// Name is de korte naam: "main", "origin/main", "v1.0" of "HEAD".
	Name string
	Kind RefKind
	// Current betekent dat HEAD naar deze branch wijst.
	Current bool
}

// Commit is één commit uit de log.
type Commit struct {
	Hash           string
	Parents        []string
	AuthorName     string
	AuthorEmail    string
	AuthorTime     time.Time
	CommitterName  string
	CommitterEmail string
	CommitTime     time.Time
	Subject        string
	// Body is de rest van het bericht na de onderwerpregel; alleen gevuld door CommitDetails.
	Body string
	Refs []Ref
}

// LogOptions bepaalt welke commits Log geeft.
type LogOptions struct {
	// All toont alle branches, remotes en tags in plaats van alleen HEAD.
	All   bool
	Skip  int
	Limit int
	// Grep zoekt in het bericht, Author in naam en e-mail van de auteur. Beide letterlijk en
	// zonder onderscheid tussen hoofd- en kleine letters.
	Grep   string
	Author string
	// Path beperkt de log tot commits die dit bestand of deze map raken.
	Path string
	// Content zoekt in de wijzigingen zelf, ook zonder onderscheid tussen hoofd- en kleine
	// letters: commits waarin het aantal keer dat de tekst voorkomt verandert, dus waar hij erbij
	// kwam of verdween (-S). Met ContentRegex is het een reguliere expressie (POSIX, uitgebreid)
	// en telt elke commit met een toegevoegde of verwijderde regel die erop past (-G).
	Content      string
	ContentRegex bool
	// Hidden zijn volledige namen van refs ("refs/heads/x", "refs/remotes/origin/x") die niet als
	// startpunt meegaan, alleen bij All. Een commit die ook vanaf een andere ref bereikbaar is, staat er wel.
	Hidden []string
	// Only zijn volledige namen van branches die als enige als startpunt dienen, in plaats van alle branches en remotes
	// (alleen bij All; geen tags en ook niet HEAD, dus de huidige branch telt alleen mee als hij erbij staat). Voor "alleen deze branch" in een repository met zoveel branches dat Hidden niet past.
	Only []string
}

// Filtered zegt of er gefilterd wordt. Een gefilterde log heeft gaten, en dan is een graph
// misleidend.
func (o LogOptions) Filtered() bool {
	return o.Grep != "" || o.Author != "" || o.Path != "" || o.Content != ""
}

// ValidBranchRef zegt of name de volledige naam is van een lokale of remote branch ("refs/heads/x",
// "refs/remotes/origin/x"), veilig om aan git door te geven.
func ValidBranchRef(name string) bool {
	rest, ok := strings.CutPrefix(name, "refs/heads/")
	if !ok {
		rest, ok = strings.CutPrefix(name, "refs/remotes/")
	}

	// De naam wordt in --exclude een patroon: wat daarop lijkt, gaat er niet in, ook al mag git het in een naam.
	return ok && safeRefName(rest) && !strings.ContainsAny(rest, "!{}")
}

// Velden gescheiden door NUL, commits door RS (0x1e): een bericht kan elk ander teken bevatten.
const (
	logFields  = "%H%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%D"
	logFormat  = logFields + "%x00%s%x1e"
	showFormat = logFields + "%x00%B%x1e"
)

// Log geeft commits, de nieuwste eerst, in date-order: kinderen altijd voor hun ouders, en
// verder op datum. Dat houdt de graph rustig en voorspelbaar.
func (r *Runner) Log(ctx context.Context, root string, opt LogOptions) ([]Commit, error) {
	args := []string{"log", "--date-order", "--decorate=full", "--format=" + logFormat}
	if opt.Skip > 0 {
		args = append(args, "--skip="+strconv.Itoa(opt.Skip))
	}
	if opt.Limit > 0 {
		args = append(args, "--max-count="+strconv.Itoa(opt.Limit))
	}
	if opt.Grep != "" {
		args = append(args, "--grep="+opt.Grep)
	}
	if opt.Author != "" {
		args = append(args, "--author="+opt.Author)
	}
	if opt.Content != "" {
		// --no-textconv: zonder start git een diff.<driver>.textconv uit de config van de repository, ook bij zoeken.
		args = append(args, "--no-textconv", pickaxeArg(opt.Content, opt.ContentRegex))
	}
	// --regexp-ignore-case geldt in git ook voor -S en -G, en --fixed-strings alleen voor --grep en
	// --author. Content is daarom altijd zonder onderscheid in hoofdletters: anders zou dat
	// afhangen van of er ook op bericht of auteur gezocht wordt.
	if opt.Grep != "" || opt.Author != "" || opt.Content != "" {
		args = append(args, "--regexp-ignore-case")
	}
	if opt.Grep != "" || opt.Author != "" {
		args = append(args, "--fixed-strings")
	}

	born, err := r.hasHead(ctx, root)
	if err != nil {
		return nil, err
	}
	only := false
	if opt.All {
		// Niet --all: dat neemt ook refs/stash en refs/notes mee, met hun vreemde commits.
		if len(opt.Only) > 0 {
			tips, err := r.onlyTips(ctx, root, opt.Only)
			if err != nil {
				return nil, err
			}
			// Alleen deze branches: geen tags en ook niet HEAD, want die trekken de commits van de huidige branch erbij.
			// Bestaat geen van de branches meer, dan blijft HEAD het enige startpunt.
			args = append(args, tips...)
			only = len(tips) > 0
			if !only {
				args = append(args, "--tags")
			}
		} else {
			args = append(args, excludeArgs(opt.Hidden, "refs/heads/")...)
			args = append(args, "--branches")
			args = append(args, excludeArgs(opt.Hidden, "refs/remotes/")...)
			args = append(args, "--remotes", "--tags")
		}
	} else if !born {
		// Een branch zonder commits heeft geen geschiedenis.
		return nil, nil
	}
	if born {
		// Tijdens een bisect staat HEAD ergens midden in de geschiedenis: de commits van de bisect
		// (de foute erboven) horen er dan bij. Zonder bisect zijn er geen refs/bisect/.
		if !only {
			args = append(args, "HEAD")
		}
		args = append(args, "--glob=refs/bisect/*")
	}

	// De historie van één bestand loopt door over hernoemingen heen; --follow kan alleen bij
	// precies één bestand.
	if opt.Path != "" && born && r.IsFileAtHead(ctx, root, opt.Path) {
		args = append(args, "--follow")
	}

	args = append(args, "--")

	// RootDir is geen map maar de bestanden direct in de root (de Repository tour): het glob-pathspec `*`
	// past niet over een `/` heen. De Runner zet GIT_LITERAL_PATHSPECS=1, dat de magie uitzet.
	var env []string
	switch {
	case opt.Path == RootDir:
		args = append(args, ":(glob)*")
		env = []string{"GIT_LITERAL_PATHSPECS=0"}
	case opt.Path != "":
		args = append(args, opt.Path)
	}

	out, err := r.runEnv(ctx, root, true, nil, args, env)
	if err != nil {
		if opt.Content != "" {
			return nil, asRegexError(err)
		}

		return nil, err
	}

	return parseCommits(out)
}

// CommitDetails geeft één commit met het volledige bericht.
func (r *Runner) CommitDetails(ctx context.Context, root, hash string) (Commit, error) {
	if !ValidHash(hash) {
		return Commit{}, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "show", "--no-patch", "--decorate=full", "--format="+showFormat, "--end-of-options", hash)
	if err != nil {
		return Commit{}, err
	}

	commits, err := parseCommits(out)
	if err != nil {
		return Commit{}, err
	}
	if len(commits) != 1 {
		return Commit{}, fmt.Errorf("git show: expected 1 commit, got %d", len(commits))
	}

	// Het tiende veld was %B: onderwerpregel, lege regel, rest.
	commit := commits[0]
	subject, body, _ := strings.Cut(commit.Subject, "\n")
	commit.Subject = strings.TrimSpace(subject)
	commit.Body = strings.Trim(body, "\n")

	return commit, nil
}

func (r *Runner) hasHead(ctx context.Context, root string) (bool, error) {
	_, err := r.Read(ctx, root, "rev-parse", "--quiet", "--verify", "HEAD^{commit}")
	switch {
	case err == nil:
		return true, nil
	case isExit(err, 1):
		return false, nil
	default:
		return false, err
	}
}

// commitFields is het aantal velden in logFormat en showFormat.
const commitFields = 10

// parseCommits leest records van logFormat of showFormat.
func parseCommits(out []byte) ([]Commit, error) {
	var commits []Commit

	for _, record := range strings.Split(string(out), "\x1e") {
		// git zet na elk record nog een regeleinde.
		record = strings.TrimLeft(record, "\n")
		if record == "" {
			continue
		}

		fields := strings.SplitN(record, "\x00", commitFields)
		if len(fields) != commitFields {
			return nil, fmt.Errorf("git log: unexpected record %q", record)
		}

		authorTime, err1 := unixTime(fields[4])
		commitTime, err2 := unixTime(fields[7])
		if err := errors.Join(err1, err2); err != nil {
			return nil, fmt.Errorf("git log: unexpected record %q: %w", record, err)
		}

		var parents []string
		if fields[1] != "" {
			parents = strings.Split(fields[1], " ")
		}

		commits = append(commits, Commit{
			Hash:           fields[0],
			Parents:        parents,
			AuthorName:     fields[2],
			AuthorEmail:    fields[3],
			AuthorTime:     authorTime,
			CommitterName:  fields[5],
			CommitterEmail: fields[6],
			CommitTime:     commitTime,
			Refs:           ParseRefs(fields[8]),
			Subject:        fields[9],
		})
	}

	return commits, nil
}

func unixTime(s string) (time.Time, error) {
	seconds, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, err
	}

	return time.Unix(seconds, 0).UTC(), nil
}

// ParseRefs leest %D met --decorate=full, zoals
// "HEAD -> refs/heads/main, refs/remotes/origin/main, tag: refs/tags/v1.0".
func ParseRefs(decoration string) []Ref {
	var refs []Ref

	for _, item := range strings.Split(decoration, ", ") {
		current := false
		if rest, ok := strings.CutPrefix(item, "HEAD -> "); ok {
			item, current = rest, true
		}
		item = strings.TrimPrefix(item, "tag: ")

		switch {
		case item == "HEAD":
			refs = append(refs, Ref{Name: "HEAD", Kind: RefHead})
		case strings.HasPrefix(item, "refs/heads/"):
			refs = append(refs, Ref{Name: strings.TrimPrefix(item, "refs/heads/"), Kind: RefBranch, Current: current})
		case strings.HasPrefix(item, "refs/remotes/"):
			name := strings.TrimPrefix(item, "refs/remotes/")
			// origin/HEAD wijst alleen naar de standaardbranch van de remote; die staat er al.
			if !strings.HasSuffix(name, "/HEAD") {
				refs = append(refs, Ref{Name: name, Kind: RefRemote})
			}
		case strings.HasPrefix(item, "refs/tags/"):
			refs = append(refs, Ref{Name: strings.TrimPrefix(item, "refs/tags/"), Kind: RefTag})
		}
		// Andere refs (stash, notes, replace) tonen we niet.
	}

	return refs
}

// onlyTips zijn de commits waar de branches in only op staan, als startpunten voor git log. Een ref die niet (meer) bestaat
// of geen geldige branchnaam is, slaat het over. Niet --glob: zonder glob-teken hangt git daar zelf /* aan.
func (r *Runner) onlyTips(ctx context.Context, root string, only []string) ([]string, error) {
	var patterns []string
	for _, ref := range only {
		if ValidBranchRef(ref) {
			patterns = append(patterns, ref)
		}
	}
	if len(patterns) == 0 {
		return nil, nil
	}

	out, err := r.Read(ctx, root, append([]string{"for-each-ref", "--format=%(refname) %(objectname)"}, patterns...)...)
	if err != nil {
		return nil, err
	}

	var tips []string
	for _, line := range strings.Split(string(out), "\n") {
		// for-each-ref neemt een patroon ook als voorvoegsel van een map (refs/heads/a/b bij refs/heads/a): alleen exacte namen.
		name, hash, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && slices.Contains(patterns, name) && ValidHash(hash) {
			tips = append(tips, hash)
		}
	}

	return tips, nil
}

// excludeArgs zijn de --exclude-opties voor de refs in hidden onder prefix. Git past ze toe op de eerstvolgende
// --branches of --remotes, en daarbij zonder het voorvoegsel van de soort ref. De naam is voor git een glob-patroon:
// alleen een geldige branchnaam gaat mee, zodat een teken als * of [ nooit een patroon wordt.
func excludeArgs(hidden []string, prefix string) []string {
	var args []string
	for _, ref := range hidden {
		if name, ok := strings.CutPrefix(ref, prefix); ok && ValidBranchRef(ref) {
			args = append(args, "--exclude="+name)
		}
	}

	return args
}
