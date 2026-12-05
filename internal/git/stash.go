package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrNothingToStash betekent: er waren geen lokale wijzigingen om op te bergen; git maakte geen stash.
var ErrNothingToStash = errors.New("git: no local changes to stash")

// ErrStaleStash betekent: op de plek in de lijst staat een andere stash dan de aanroeper bedoelde. Iemand
// anders (een terminal, Claude) heeft intussen iets opgeborgen of weggegooid.
var ErrStaleStash = errors.New("git: stash list changed")

// Stash is een stel opgeborgen wijzigingen (`git stash`).
type Stash struct {
	// Index is n in stash@{n}: 0 is de nieuwste.
	Index int
	Hash  string
	Time  time.Time
	// Branch is de branch waarop de wijzigingen opgeborgen zijn; leeg als HEAD los stond.
	Branch string
	// Message is het eigen bericht, of bij een bericht van git zelf de commit waarop het stond
	// ("1a2b3c4 onderwerp").
	Message string
	// Auto zegt of git het bericht maakte ("WIP on main: …").
	Auto bool
	// Untracked zegt of er niet-gevolgde bestanden in zitten.
	Untracked bool
}

// Stashes geeft de stashes, de nieuwste eerst.
func (r *Runner) Stashes(ctx context.Context, root string) ([]Stash, error) {
	out, err := r.Read(ctx, root, "stash", "list", "-z", "--format=%H%x1f%ct%x1f%P%x1f%gs")
	if stashRefGone(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return parseStashes(out)
}

// stashRefGone zegt of git stash list faalde omdat refs/stash net verdween. Git kijkt eerst of
// refs/stash bestaat en leest daarna de reflog; haalt een pop of drop die nog loopt de laatste
// stash daartussen weg, dan meldt git "bad revision". Er zijn dan geen stashes meer. De
// end-to-end-tests troffen dit op Linux, waar de watcher snel genoeg ververst.
func stashRefGone(err error) bool {
	var gitErr *Error

	return errors.As(err, &gitErr) && strings.Contains(gitErr.Stderr, "bad revision 'refs/stash'")
}

// parseStashes leest de uitvoer van Stashes: per stash "hash␟tijd␟ouders␟onderwerp", gescheiden
// door NUL.
func parseStashes(out []byte) ([]Stash, error) {
	var stashes []Stash

	for _, record := range bytes.Split(bytes.TrimRight(out, "\x00\n"), []byte{0}) {
		if len(record) == 0 {
			continue
		}

		fields := strings.SplitN(strings.TrimLeft(string(record), "\n"), "\x1f", 4)
		if len(fields) != 4 {
			return nil, fmt.Errorf("git stash list: unexpected output %q", record)
		}

		seconds, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("git stash list: bad time %q", fields[1])
		}

		stash := Stash{Index: len(stashes), Hash: fields[0], Time: time.Unix(seconds, 0), Untracked: len(strings.Fields(fields[2])) >= 3}
		stash.Branch, stash.Message, stash.Auto = parseStashSubject(fields[3])
		stashes = append(stashes, stash)
	}

	return stashes, nil
}

// parseStashSubject leest het onderwerp van een stash: "WIP on main: 1a2b3c4 onderwerp" (bericht
// van git) of "On main: eigen bericht". Een branchnaam kan geen dubbele punt bevatten.
func parseStashSubject(subject string) (branch, message string, auto bool) {
	rest, auto := strings.CutPrefix(subject, "WIP on ")
	if !auto {
		var ok bool
		if rest, ok = strings.CutPrefix(subject, "On "); !ok {
			return "", subject, false
		}
	}

	branch, message, ok := strings.Cut(rest, ": ")
	if !ok {
		return "", subject, false
	}
	if branch == "(no branch)" {
		branch = ""
	}

	return branch, message, auto
}

// PushStash bergt de lokale wijzigingen op, gestaged en niet gestaged, met untracked ook de
// niet-gevolgde bestanden. Een leeg bericht laat git er een maken. Geeft de hash van de nieuwe
// stash, of ErrNothingToStash als er niets op te bergen was.
func (r *Runner) PushStash(ctx context.Context, root, message string, untracked bool) (string, error) {
	before, err := r.stashTop(ctx, root)
	if err != nil {
		return "", err
	}

	// Met -u ruimt stash de niet-gevolgde bestanden op met `git clean … :/`. Met de letterlijke
	// paden uit de omgeving van de runner is ":/" een bestandsnaam en blijft alles staan. Paden
	// geven we hier niet mee, dus de bescherming is hier niet nodig.
	args := []string{"--no-literal-pathspecs", "stash", "push"}
	if untracked {
		args = append(args, "--include-untracked")
	}
	if message != "" {
		args = append(args, "--message", message)
	}
	if _, err := r.Run(ctx, root, args...); err != nil {
		return "", err
	}

	// Zonder wijzigingen meldt git dat alleen, met exitcode 0.
	after, err := r.stashTop(ctx, root)
	if err != nil {
		return "", err
	}
	if after == "" || after == before {
		return "", ErrNothingToStash
	}

	return after, nil
}

// ApplyStash zet stash@{index} terug in de werkmap, en met pop gooit hij hem daarna weg. hash is
// de stash die de aanroeper bedoelt; staat er intussen een andere op die plek, dan ErrStaleStash.
//
// Wat gestaged was, wordt weer gestaged (--index). Kan dat niet en is er nog niets veranderd, dan
// gaat het opnieuw zonder: de wijzigingen komen dan ongestaged terug. Geeft het conflicten, dan
// blijft de stash bewaard, ook met pop.
func (r *Runner) ApplyStash(ctx context.Context, root string, index int, hash string, pop bool) error {
	ref, err := r.verifyStash(ctx, root, index, hash)
	if err != nil {
		return err
	}

	command := "apply"
	if pop {
		command = "pop"
	}

	return r.applyWithIndex(ctx, root, command, ref)
}

// ApplyStashCommit zet een stash-commit terug die niet in de lijst staat (zie StashCreate), met de
// index als dat kan.
func (r *Runner) ApplyStashCommit(ctx context.Context, root, hash string) error {
	if !ValidHash(hash) {
		return ErrInvalidRevision
	}

	return r.applyWithIndex(ctx, root, "apply", hash)
}

// applyWithIndex probeert `stash <command> --index`; kan dat niet en is er nog niets veranderd,
// dan zonder --index: de wijzigingen komen dan ongestaged terug. Staat er al iets gestaged, dan
// gaat het anders (zie stagedToRestore).
func (r *Runner) applyWithIndex(ctx context.Context, root, command, target string) error {
	staged, err := r.stagedToRestore(ctx, root, target)
	if err != nil {
		return err
	}
	if len(staged) > 0 {
		if err := r.runStash(ctx, root, command, target); err != nil {
			return err
		}

		return r.restoreStaged(ctx, root, staged)
	}

	before, err := r.Read(ctx, root, "status", "--porcelain=v2", "-z", "--untracked-files=all")
	if err != nil {
		return err
	}

	err = r.runStash(ctx, root, command, "--index", target)
	if err == nil {
		return nil
	}

	after, statusErr := r.Read(ctx, root, "status", "--porcelain=v2", "-z", "--untracked-files=all")
	if statusErr != nil || !bytes.Equal(before, after) {
		return err
	}

	return r.runStash(ctx, root, command, target)
}

// DropStash gooit stash@{index} weg; hash zoals bij ApplyStash.
func (r *Runner) DropStash(ctx context.Context, root string, index int, hash string) error {
	ref, err := r.verifyStash(ctx, root, index, hash)
	if err != nil {
		return err
	}

	return r.runStash(ctx, root, "drop", ref)
}

// StashParents geeft de ouders van een stash: HEAD toen hij gemaakt werd, de index, en als hij
// niet-gevolgde bestanden heeft de commit met die bestanden.
func (r *Runner) StashParents(ctx context.Context, root, hash string) (head, untracked string, err error) {
	parents, err := r.Parents(ctx, root, hash)
	if err != nil {
		return "", "", err
	}
	if len(parents) < 2 {
		return "", "", fmt.Errorf("git: %s is not a stash", hash)
	}
	if len(parents) >= 3 {
		untracked = parents[2]
	}

	return parents[0], untracked, nil
}

func (r *Runner) runStash(ctx context.Context, root string, args ...string) error {
	_, err := r.Run(ctx, root, append([]string{"stash"}, args...)...)

	return err
}

// verifyStash controleert dat stash@{index} nog hash is, en geeft die verwijzing.
func (r *Runner) verifyStash(ctx context.Context, root string, index int, hash string) (string, error) {
	if index < 0 || !ValidHash(hash) {
		return "", ErrInvalidRevision
	}

	ref := fmt.Sprintf("stash@{%d}", index)
	out, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", ref)
	if isExit(err, 1) {
		return "", ErrStaleStash
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(out)) != hash {
		return "", ErrStaleStash
	}

	return ref, nil
}

// stashTop is de hash van de nieuwste stash, of leeg als er geen is.
func (r *Runner) stashTop(ctx context.Context, root string) (string, error) {
	out, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", "refs/stash")
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// BlockedByLocalChanges zegt of een melding van git betekent dat lokale wijzigingen in de weg
// staan: wisselen, mergen, rebasen of pullen zou ze overschrijven, of git wil eerst een schone
// werkmap. Alleen voor de Engelse meldingen; een vertaalde git valt terug op een gewone fout.
func BlockedByLocalChanges(stderr string) bool {
	text := strings.ToLower(stderr)

	for _, marker := range []string{"would be overwritten by", "or stash them", "commit or stash"} {
		if strings.Contains(text, marker) {
			return true
		}
	}

	return false
}
