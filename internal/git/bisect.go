package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// ErrBisectTerm betekent dat BISECT_TERMS een woord bevat dat de app niet als subcommando van
// `git bisect` wil doorgeven.
var ErrBisectTerm = errors.New("git: unexpected bisect term")

// De subcommando's van `git bisect`: die kunnen geen eigen term zijn (zie check_term_format in
// git).
var bisectCommands = []string{"help", "start", "skip", "next", "reset", "visualize", "view", "replay", "log", "run", "terms"}

// bisectTermPattern is wat de app als term accepteert: een gewoon woord, zoals bad, new of broken.
var bisectTermPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Bisect is de stand van een lopende bisect, gelezen uit de bestanden in de git-map van de
// worktree (BISECT_START en verder) en de refs onder refs/bisect/.
type Bisect struct {
	// Start is waar `git bisect reset` naar teruggaat: een branch zonder "refs/heads/", of een hash
	// als HEAD los stond toen de bisect begon.
	Start string
	// TermBad en TermGood zijn de woorden voor fout en goed: bad en good, of wat
	// `--term-new` en `--term-old` kozen. Daarmee heten ook de refs.
	TermBad, TermGood string
	// Bad is de foute commit (de nieuwste die het probleem heeft); leeg zolang die er niet is.
	Bad string
	// Good en Skipped zijn de goede en de overgeslagen commits.
	Good, Skipped []string
	// Current is de commit die nu getest wordt: HEAD, of BISECT_HEAD bij `--no-checkout`.
	Current string
	// NoCheckout betekent `git bisect start --no-checkout`: de werkmap blijft staan, alleen
	// BISECT_HEAD verschuift.
	NoCheckout bool
	// FirstParent betekent `git bisect start --first-parent`.
	FirstParent bool
	// Paths beperkt de bisect tot commits die deze paden raken (`git bisect start … -- <paden>`).
	Paths []string
}

// BisectRange is wat er tussen de foute en de goede commits nog over is.
type BisectRange struct {
	// Left is het aantal commits dat nog de eerste foute kan zijn, de foute zelf en de
	// overgeslagen meegeteld. Bij 1 is de foute commit de eerste.
	Left int
	// Steps is hoeveel commits er ongeveer nog getest moeten worden na de volgende, zoals git het
	// schat ("roughly N steps").
	Steps int
	// Candidates zijn, als er naast de foute commit alleen overgeslagen commits over zijn, al die
	// commits: één ervan is de eerste foute. Anders leeg.
	Candidates []string
}

// ReadBisect leest de bisect uit gitDir, zonder git aan te roepen: alleen de bestanden. De refs
// en de huidige commit vult Runner.Bisect. Zonder bisect is ok false.
func ReadBisect(gitDir string) (b Bisect, ok bool) {
	data, err := os.ReadFile(filepath.Join(gitDir, "BISECT_START"))
	if err != nil {
		return Bisect{}, false
	}

	b = Bisect{Start: strings.TrimSpace(string(data)), TermBad: "bad", TermGood: "good"}
	// BISECT_TERMS heeft twee regels: eerst de term voor fout, dan die voor goed.
	if data, err := os.ReadFile(filepath.Join(gitDir, "BISECT_TERMS")); err == nil {
		lines := strings.Fields(string(data))
		if len(lines) == 2 {
			b.TermBad, b.TermGood = lines[0], lines[1]
		}
	}
	if data, err := os.ReadFile(filepath.Join(gitDir, "BISECT_NAMES")); err == nil {
		b.Paths = sqWords(string(data))
		// Nieuwere versies van git schrijven de "--" voor de paden mee.
		if len(b.Paths) > 0 && b.Paths[0] == "--" {
			b.Paths = b.Paths[1:]
		}
	}
	_, err = os.Stat(filepath.Join(gitDir, "BISECT_FIRST_PARENT"))
	b.FirstParent = err == nil
	_, err = os.Stat(filepath.Join(gitDir, "BISECT_HEAD"))
	b.NoCheckout = err == nil

	return b, true
}

// Bisect leest de lopende bisect in root, met de gemarkeerde commits en de huidige. Zonder bisect
// is ok false.
func (r *Runner) Bisect(ctx context.Context, root string) (b Bisect, ok bool, err error) {
	gitDir, _, err := r.GitDirs(ctx, root)
	if err != nil {
		return Bisect{}, false, err
	}
	b, ok = ReadBisect(gitDir)
	if !ok {
		return Bisect{}, false, nil
	}

	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(objectname) %(refname)", "refs/bisect/")
	if err != nil {
		return Bisect{}, false, err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		hash, ref, found := strings.Cut(line, " ")
		name, isBisect := strings.CutPrefix(ref, "refs/bisect/")
		if !found || !isBisect || !ValidHash(hash) {
			continue
		}
		switch {
		case name == b.TermBad:
			b.Bad = hash
		case strings.HasPrefix(name, b.TermGood+"-"):
			b.Good = append(b.Good, hash)
		case strings.HasPrefix(name, "skip-"):
			b.Skipped = append(b.Skipped, hash)
		}
	}

	current := "HEAD"
	if b.NoCheckout {
		current = "BISECT_HEAD"
	}
	// Zonder commit (een lege branch) is er niets te testen; dan blijft Current leeg.
	if out, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", current+"^{commit}"); err == nil {
		b.Current = strings.TrimSpace(string(out))
	}

	return b, true, nil
}

// BisectRange rekent uit wat er van de bisect over is, zoals git dat zelf doet: de commits die
// de foute commit bereikt en de goede niet, met dezelfde paden en --first-parent. Zolang er geen
// foute of geen goede commit is, is het resultaat leeg.
func (r *Runner) BisectRange(ctx context.Context, root string, b Bisect) (BisectRange, error) {
	if b.Bad == "" || len(b.Good) == 0 {
		return BisectRange{}, nil
	}
	if !ValidHash(b.Bad) || slices.ContainsFunc(b.Good, func(h string) bool { return !ValidHash(h) }) {
		return BisectRange{}, ErrInvalidRevision
	}

	revs := []string{b.Bad, "--not"}
	revs = append(revs, b.Good...)
	revs = append(revs, "--")
	revs = append(revs, b.Paths...)
	options := []string{"rev-list"}
	if b.FirstParent {
		options = append(options, "--first-parent")
	}

	out, err := r.Read(ctx, root, append(append(options, "--bisect-vars"), revs...)...)
	if err != nil {
		return BisectRange{}, err
	}
	vars := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			vars[key] = strings.Trim(value, "'")
		}
	}
	result := BisectRange{Left: number(vars["bisect_all"]), Steps: max(number(vars["bisect_steps"]), 0)}

	// Zijn er naast de foute commit alleen overgeslagen commits over, dan kan git niet verder: één
	// van die commits is de eerste foute. Dat zijn er hoogstens zoveel als er overgeslagen zijn.
	if result.Left > 1 && result.Left-1 <= len(b.Skipped) {
		out, err := r.Read(ctx, root, append(options, revs...)...)
		if err != nil {
			return BisectRange{}, err
		}
		left := strings.Fields(string(out))
		if !slices.ContainsFunc(left, func(hash string) bool { return hash != b.Bad && !slices.Contains(b.Skipped, hash) }) {
			result.Candidates = left
		}
	}

	return result, nil
}

// ResolveCommit geeft de volledige hash van de commit die rev aanduidt: een (verkorte) hash, of de
// naam van een branch, remote branch of tag. Iets anders, zoals een optie of een uitdrukking als
// HEAD~3, weigert hij met ErrInvalidRevision, net als een naam die niet bestaat.
func (r *Runner) ResolveCommit(ctx context.Context, root, rev string) (string, error) {
	if !ValidHash(rev) && !safeRefName(rev) {
		return "", ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")
	if isExit(err, 1) || isExit(err, 128) {
		return "", ErrInvalidRevision
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// safeRefName zegt of name een gewone naam van een branch, remote branch of tag is, met de regels van git-check-ref-format:
// geen revisie-uitdrukking (~, ^, @{, :), geen spaties of jokertekens. Hij begint ook nooit als een optie (-) of als een
// geforceerde refspec (+).
func safeRefName(name string) bool {
	if name == "" || name == "@" || name[0] == '-' || name[0] == '+' {
		return false
	}
	if strings.ContainsFunc(name, func(c rune) bool { return c <= ' ' || c == 0x7f || strings.ContainsRune(`~^:?*[\`, c) }) {
		return false
	}
	if strings.Contains(name, "..") || strings.Contains(name, "@{") || strings.HasSuffix(name, ".") {
		return false
	}

	return !slices.ContainsFunc(strings.Split(name, "/"), func(part string) bool {
		return part == "" || part[0] == '.' || strings.HasSuffix(part, ".lock")
	})
}

// BranchExists zegt of er een lokale branch name is. name komt van git zelf (zoals uit
// BISECT_START); onder refs/heads/ kan hij nooit een optie zijn.
func (r *Runner) BranchExists(ctx context.Context, root, name string) bool {
	if name == "" {
		return false
	}

	_, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", "refs/heads/"+name+"^{commit}")

	return err == nil
}

// BisectStart begint een bisect. bad is de foute commit en good de goede; zonder bad (en dus
// zonder good) begint hij zonder markeringen, en markeert de aanroeper daarna met BisectMark.
// Met beide zet git meteen de eerste commit om te testen klaar.
func (r *Runner) BisectStart(ctx context.Context, root, bad string, good ...string) error {
	args := []string{"bisect", "start"}
	if bad == "" && len(good) > 0 {
		return ErrInvalidRevision
	}
	for _, hash := range append([]string{bad}, good...) {
		if hash == "" {
			continue
		}
		if !ValidHash(hash) {
			return ErrInvalidRevision
		}
		args = append(args, hash)
	}

	_, err := r.Run(ctx, root, append(args, "--")...)

	return err
}

// BisectMark markeert commit met term: de term voor fout of goed van de bisect, of "skip". Daarna
// zet git de volgende commit klaar, of meldt het de eerste foute. Blijven er alleen overgeslagen
// commits over, dan is dat geen fout: BisectRange geeft dan de kandidaten.
func (r *Runner) BisectMark(ctx context.Context, root, term, commit string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}
	if !validBisectTerm(term) {
		return ErrBisectTerm
	}

	_, err := r.Run(ctx, root, "bisect", term, commit)
	// git eindigt met 2 (BISECT_ONLY_SKIPPED_LEFT) als alleen overgeslagen commits over zijn.
	if isExit(err, 2) {
		return nil
	}

	return err
}

// BisectReset stopt de bisect. Zonder stay gaat git terug naar waar de bisect begon (Bisect.Start);
// met stay blijft HEAD waar hij is, voor als die branch er niet meer is.
func (r *Runner) BisectReset(ctx context.Context, root string, stay bool) error {
	args := []string{"bisect", "reset"}
	if stay {
		args = append(args, "HEAD")
	}

	_, err := r.Run(ctx, root, args...)

	return err
}

// validBisectTerm zegt of term als subcommando naar `git bisect` mag: skip, of een gewoon woord
// dat geen ander subcommando is.
func validBisectTerm(term string) bool {
	if term == "skip" {
		return true
	}

	return bisectTermPattern.MatchString(term) && !slices.Contains(bisectCommands, term)
}

// sqWords leest woorden zoals git ze met sq_quote_argv schrijft (zoals in BISECT_NAMES): elk
// tussen enkele aanhalingstekens. Een apostrof of uitroepteken in een woord staat buiten de
// aanhalingstekens, met een backslash ervoor.
func sqWords(text string) []string {
	var (
		words   []string
		word    strings.Builder
		quoted  bool
		started bool
	)
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case quoted && c == '\'':
			quoted = false
		case quoted:
			word.WriteByte(c)
		case c == '\'':
			quoted, started = true, true
		case c == '\\' && i+1 < len(text):
			i++
			word.WriteByte(text[i])
			started = true
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteByte(c)
			started = true
		}
	}
	if started {
		words = append(words, word.String())
	}

	return words
}

// BisectBranch is de branch uit Bisect.Start, of leeg als de bisect op een losse HEAD begon: git
// schrijft dan de volledige hash.
func BisectBranch(start string) string {
	if ValidHash(start) && len(start) >= 40 {
		return ""
	}

	return start
}

// CheckoutDetached zet de werkmap in dir op commit, zonder branch en zonder wijzigingen mee te
// nemen; voor een werkmap die de app zelf maakte om te testen.
func (r *Runner) CheckoutDetached(ctx context.Context, dir, commit string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, dir, "checkout", "--quiet", "--force", "--detach", commit, "--")

	return err
}

// CleanWorktree zet de werkmap in dir terug op wat gevolgd is en haalt al het andere weg, ook wat
// genegeerd wordt: voor een werkmap die de app zelf maakte, waarin een script bestanden aanmaakte.
func (r *Runner) CleanWorktree(ctx context.Context, dir string) error {
	if _, err := r.Run(ctx, dir, "reset", "--quiet", "--hard"); err != nil {
		return err
	}
	_, err := r.Run(ctx, dir, "clean", "--quiet", "-d", "--force", "--force", "-x")

	return err
}
