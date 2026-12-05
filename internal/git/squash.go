package git

import (
	"context"
	"strings"
)

// `git merge --squash` zet alleen de index en de werkmap klaar: er komt geen MERGE_HEAD, dus bij
// conflicten is er niets om af te breken. De app squasht daarom in één handeling met een commit
// erachter, en zet met UndoSquash alles terug als dat niet lukt.

// squashMessageCommits is hoeveel commits het voorgestelde bericht hoogstens noemt.
const squashMessageCommits = 100

// SquashMerge zet de wijzigingen van rev in de index en de werkmap, zonder te committen. De
// aanroeper zorgt dat er niets gestaged is; anders komt dat in dezelfde commit.
func (r *Runner) SquashMerge(ctx context.Context, root, rev string) error {
	// --ff: merge.ff=false in de config laat --squash anders weigeren.
	_, err := r.Run(ctx, root, "merge", "--squash", "--ff", "--end-of-options", rev)

	return err
}

// UndoSquash zet de index en de bestanden die een SquashMerge veranderde terug naar HEAD. Wijzigingen
// in de werkmap aan andere bestanden blijven staan.
func (r *Runner) UndoSquash(ctx context.Context, root string) error {
	_, err := r.Run(ctx, root, resetArgs("merge", "HEAD")...)

	return err
}

// SquashMessage is het voorgestelde bericht voor een squash van rev in into: bij één commit zijn
// eigen bericht, anders een kop met de onderwerpen. Leeg als er niets te mergen is.
func (r *Runner) SquashMessage(ctx context.Context, root, rev, into string) (string, error) {
	out, err := r.Read(ctx, root, "log", "--no-merges", "--format=%B%x00", "--end-of-options", into+".."+rev, "--")
	if err != nil {
		return "", err
	}

	var messages []string
	for _, message := range strings.Split(string(out), "\x00") {
		if message = strings.TrimSpace(message); message != "" {
			messages = append(messages, message)
		}
	}

	switch len(messages) {
	case 0:
		return "", nil
	case 1:
		return messages[0], nil
	}

	var b strings.Builder
	b.WriteString("Squash merge " + rev + "\n\n")
	// git log geeft de nieuwste eerst; in het bericht lezen ze van oud naar nieuw.
	for i := min(len(messages), squashMessageCommits) - 1; i >= 0; i-- {
		subject, _, _ := strings.Cut(messages[i], "\n")
		b.WriteString("* " + subject + "\n")
	}

	return strings.TrimSpace(b.String()), nil
}
