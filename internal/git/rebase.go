package git

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// Fouten bij het kiezen van een bereik voor een interactieve rebase.
var (
	// ErrNotInHistory betekent dat de commit niet in de geschiedenis van HEAD staat.
	ErrNotInHistory = errors.New("git: commit is not in the history of HEAD")
	// ErrMergeInRange betekent dat er een merge-commit in het bereik zit. De app bouwt geen
	// merges opnieuw op (`--rebase-merges`): een rebase gaat over een rechte lijn commits.
	ErrMergeInRange = errors.New("git: the range contains a merge commit")
	// ErrRangeTooLong betekent dat het bereik meer commits heeft dan de aanroeper toestaat.
	ErrRangeTooLong = errors.New("git: too many commits")
)

// RebaseCommit is een commit in het bereik van een interactieve rebase.
type RebaseCommit struct {
	Commit
	// Message is het volledige bericht; Subject is de eerste regel ervan.
	Message string
	// Pushed betekent dat de commit al op een remote branch staat: herschrijven vraagt dan om
	// geforceerd pushen.
	Pushed bool
}

// RebaseRange is wat `git rebase -i` vanaf een commit tot HEAD zou herschrijven.
type RebaseRange struct {
	// Base is de ouder van de oudste commit; leeg als dat de eerste commit van de repository is
	// (dan is het `--root`).
	Base string
	// Head is de volledige hash van HEAD.
	Head string
	// Commits zijn de commits van de oudste tot HEAD.
	Commits []RebaseCommit
}

// RebaseRange geeft de commits van from tot en met HEAD, de oudste eerst. from moet in de
// geschiedenis van HEAD staan en het bereik mag geen merge-commit hebben; meer dan limit commits
// is ErrRangeTooLong.
func (r *Runner) RebaseRange(ctx context.Context, root, from string, limit int) (RebaseRange, error) {
	if !ValidHash(from) {
		return RebaseRange{}, ErrInvalidRevision
	}

	head, err := r.verifyCommit(ctx, root, "HEAD")
	if err != nil {
		return RebaseRange{}, err
	}
	oldest, err := r.verifyCommit(ctx, root, from)
	if err != nil {
		return RebaseRange{}, err
	}

	if _, err := r.Read(ctx, root, "merge-base", "--is-ancestor", oldest, head); err != nil {
		if isExit(err, 1) {
			return RebaseRange{}, ErrNotInHistory
		}

		return RebaseRange{}, err
	}

	// De ouders van de oudste commit: geen is de eerste commit, meer dan één een merge.
	out, err := r.Read(ctx, root, "rev-list", "--parents", "--max-count=1", oldest)
	if err != nil {
		return RebaseRange{}, err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return RebaseRange{}, ErrInvalidRevision
	}
	parents := fields[1:]
	if len(parents) > 1 {
		return RebaseRange{}, ErrMergeInRange
	}

	result := RebaseRange{Head: head}
	revisions := []string{head}
	if len(parents) == 1 {
		result.Base = parents[0]
		revisions = []string{"^" + result.Base, head}
	}

	out, err = r.Read(ctx, root, append([]string{"rev-list", "--count"}, revisions...)...)
	if err != nil {
		return RebaseRange{}, err
	}
	if count, err := strconv.Atoi(strings.TrimSpace(string(out))); err != nil || count > limit {
		return RebaseRange{}, ErrRangeTooLong
	}

	out, err = r.Read(ctx, root, append([]string{"log", "--reverse", "--topo-order", "--format=" + showFormat}, append(revisions, "--")...)...)
	if err != nil {
		return RebaseRange{}, err
	}
	commits, err := parseCommits(out)
	if err != nil {
		return RebaseRange{}, err
	}

	// Wat nog op geen remote branch staat. Zonder remotes is dat alles.
	out, err = r.Read(ctx, root, append(append([]string{"rev-list"}, revisions...), "--not", "--remotes")...)
	if err != nil {
		return RebaseRange{}, err
	}
	unpushed := map[string]bool{}
	for _, hash := range strings.Fields(string(out)) {
		unpushed[hash] = true
	}

	for _, c := range commits {
		if len(c.Parents) > 1 {
			return RebaseRange{}, ErrMergeInRange
		}

		// Met showFormat staat het hele bericht in Subject.
		message := strings.TrimRight(c.Subject, "\n")
		c.Subject, _, _ = strings.Cut(message, "\n")
		result.Commits = append(result.Commits, RebaseCommit{Commit: c, Message: message, Pushed: !unpushed[c.Hash]})
	}

	return result, nil
}

// verifyCommit geeft de volledige hash van de commit die rev aanduidt (HEAD of een hash).
func (r *Runner) verifyCommit(ctx context.Context, root, rev string) (string, error) {
	out, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if isExit(err, 1) || isExit(err, 128) {
		return "", ErrInvalidRevision
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// Editor laat git bij een rebase een eigen editor gebruiken (zie package rebaseedit).
type Editor struct {
	// Env zijn de variabelen die git naar de editor laten vragen, zoals GIT_EDITOR.
	Env []string
	// CommentChar is core.commentChar voor deze rebase: git haalt regels die ermee beginnen uit
	// een bericht. Leeg laat de instelling van de gebruiker staan.
	CommentChar string
	// UpdateRefs laat de rebase andere branches verplaatsen zoals de todo-lijst zegt (git 2.38).
	UpdateRefs bool
}

// args zet het commentaarteken voor het subcommando.
func (e Editor) args(args ...string) []string {
	if e.CommentChar == "" {
		return args
	}

	return append([]string{"-c", "core.commentChar=" + e.CommentChar}, args...)
}

// InteractiveRebase start `git rebase -i` vanaf base: de commits na base worden herschreven
// volgens de todo-lijst die de editor geeft. Een lege base is vanaf de eerste commit (`--root`).
//
// Altijd een rechte lijn, zonder wat de config van de gebruiker eraan toevoegt: geen merges
// opnieuw opbouwen, andere branches alleen mee verplaatsen met UpdateRefs, geen fixup!-commits verschuiven en
// geen wijzigingen vanzelf opbergen.
func (r *Runner) InteractiveRebase(ctx context.Context, root, base string, editor Editor) error {
	// Alleen met het plan mee: de update-ref-regels daarin bepalen welke branches verschuiven.
	refs := "--no-update-refs"
	if editor.UpdateRefs {
		refs = "--update-refs"
	}
	args := editor.args("rebase", "--interactive", "--no-rebase-merges", refs, "--no-autosquash", "--no-autostash")
	switch {
	case base == "":
		args = append(args, "--root")
	case ValidHash(base):
		args = append(args, "--end-of-options", base)
	default:
		return ErrInvalidRevision
	}

	_, err := r.runEnv(ctx, root, false, nil, args, editor.Env)

	return err
}

// ContinueRebase zet een rebase voort met editor, zoals ContinueOperation.
func (r *Runner) ContinueRebase(ctx context.Context, root string, editor Editor) error {
	_, err := r.runEnv(ctx, root, false, nil, editor.args("rebase", "--continue"), editor.Env)

	return err
}

// SkipRebase slaat de commit over waarbij een rebase stopte, met editor, zoals SkipOperation.
func (r *Runner) SkipRebase(ctx context.Context, root string, editor Editor) error {
	_, err := r.runEnv(ctx, root, false, nil, editor.args("rebase", "--skip"), editor.Env)

	return err
}
