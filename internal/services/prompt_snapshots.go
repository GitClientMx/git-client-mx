package services

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
)

// Terugspoelen per prompt (roadmap 41). Elke opdracht die een agent in een terminal van de app krijgt,
// krijgt eerst een snapshot van zijn worktree, met het begin van de opdracht als label. De lijst van
// die snapshots is de tijdlijn van de agent; Rewind zet de bestanden terug op een punt ervan.
// Commits draait het niet terug: dat blijft Reset.

// promptSnapshotWait is hoe lang de hook van Claude Code op de snapshot wacht. Een grote worktree kan
// er langer over doen; dan gaat de agent al aan het werk, en de snapshot wordt alsnog afgemaakt.
const promptSnapshotWait = 3 * time.Second

// promptSnapshotLimit is de tijd die de snapshot zelf krijgt.
const promptSnapshotLimit = 2 * time.Minute

// RecordPrompts laat de terminals van terminals bij elke opdracht aan een agent een snapshot maken
// van zijn worktree. Een functie en geen methode van een service: zo wordt hij geen binding voor de
// frontend.
func RecordPrompts(terminals *TerminalService, workspace *Workspace) {
	terminals.onSubmit(func(terminal Terminal, prompt string) {
		done := make(chan struct{})

		go func() {
			defer close(done)

			ctx, cancel := context.WithTimeout(context.Background(), promptSnapshotLimit)
			defer cancel()

			if _, err := workspace.takePromptSnapshot(ctx, terminal.Path, prompt); err != nil {
				slog.Warn("snapshot", "worktree", terminal.Path, "reason", SnapshotPrompt, "error", err)
			}
		}()

		select {
		case <-done:
		case <-time.After(promptSnapshotWait):
		}
	})
}

// takePromptSnapshot maakt de snapshot voor een opdracht aan de agent in worktree. De opdracht komt als
// begin in het bericht, zonder geheimen.
func (w *Workspace) takePromptSnapshot(ctx context.Context, worktree, prompt string) (string, error) {
	state, err := w.snapshotState(ctx, worktree)
	if err != nil {
		return "", err
	}

	return w.saveSnapshotNote(ctx, worktree, state, SnapshotPrompt, redact.Secrets(oneLine(prompt, maxPromptNote)))
}

// Rewind zet de bestanden van de worktree op worktree terug zoals ze waren bij snapshot hash: wat de
// agent sindsdien veranderde, gaat terug, en wat hij toevoegde, gaat weg. Anders dan Restore doet het
// dus ook wat de snapshot zelf niet veranderde. Commits blijven staan, en de index blijft zoals hij is.
//
// Er gaat niets onherstelbaar verloren: eerst bewaart Rewind de huidige stand als snapshot, en het
// terugzetten staat in Ongedaan maken. Heeft de worktree intussen een andere HEAD dan toen (een commit,
// reset of checkout), dan weigert Rewind met rewind_head_moved. Geeft de paden die hij terugzette; leeg
// als alles al zo was.
func (s *SnapshotService) Rewind(ctx context.Context, root, worktree, hash string) ([]string, error) {
	return s.rewind(ctx, root, worktree, hash, false)
}

// BackToGreen is Rewind naar de stand van een groene ronde (115): hash is de snapshot die de app na de beurt maakte
// (SnapshotRound). Committe de agent sindsdien, dan gaat de branch eerst terug naar de commit van toen, met Reset
// mixed: de bestanden blijven daarbij staan, en Ongedaan maken zet de branch terug. Dat alleen als die commits nog
// op geen remote staan (green_published) en de commit van toen in de geschiedenis zit (rewind_head_moved): gepusht
// werk herschrijft de app niet.
func (s *SnapshotService) BackToGreen(ctx context.Context, root, worktree, hash string) ([]string, error) {
	return s.rewind(ctx, root, worktree, hash, true)
}

// rewind doet Rewind; moveHead laat de branch eerst teruggaan als HEAD sindsdien verschoof (zie BackToGreen).
func (s *SnapshotService) rewind(ctx context.Context, root, worktree, hash string, moveHead bool) ([]string, error) {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return nil, err
	}
	defer release()

	if !git.ValidHash(hash) {
		return nil, invalidArgument("not a snapshot: " + hash)
	}

	runner := s.workspace.git
	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return nil, toError(err)
	}
	found, ok := liveWorktree(worktrees, worktree)
	if !ok {
		return nil, notAWorktree(worktree)
	}
	worktree = found.Path

	if op, err := s.workspace.operation(ctx, worktree); err != nil || op.Kind != git.OperationNone {
		if err != nil {
			return nil, toError(err)
		}

		return nil, &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}

	place, err := s.workspace.snapshotPlace(ctx, worktree)
	if err != nil {
		return nil, toError(err)
	}
	entries, err := runner.Snapshots(ctx, root, false)
	if err != nil {
		return nil, toError(err)
	}
	// Alleen een snapshot van deze worktree: de bestanden van een andere horen er niet in.
	j := slices.IndexFunc(entries, func(e git.SnapshotEntry) bool { return e.Hash == hash && e.Ref == place.ref })
	if j < 0 {
		return nil, &Error{Code: CodeNotFound, Detail: hash}
	}
	entry := entries[j]

	current, err := s.workspace.snapshotState(ctx, worktree)
	if err != nil {
		return nil, toError(err)
	}
	if current.head.Commit != entry.Parent {
		if !moveHead {
			return nil, &Error{Code: CodeRewindHeadMoved, Detail: hash}
		}
		if err := s.moveHeadBack(ctx, worktree, current.head, entry.Parent); err != nil {
			return nil, err
		}
		if current, err = s.workspace.snapshotState(ctx, worktree); err != nil {
			return nil, toError(err)
		}
	}

	snapshotTree, err := runner.TreeOf(ctx, root, entry.Hash)
	if err != nil {
		return nil, toError(err)
	}
	changes, err := runner.TreeChanges(ctx, root, current.tree, snapshotTree)
	if err != nil {
		return nil, toError(err)
	}

	plan := restorePlan{tree: snapshotTree, current: current}
	for _, change := range changes {
		switch {
		case isSubmodule(change):
			// Een submodule is een eigen repository; die zet Rewind niet terug.
		case change.New.Hash == "":
			plan.remove = append(plan.remove, change.Path)
		default:
			plan.write = append(plan.write, change.Path)
		}
	}
	if len(plan.write)+len(plan.remove) == 0 {
		return []string{}, nil
	}

	return s.applyRestore(ctx, worktree, entry, plan)
}

// moveHeadBack zet de branch van worktree van head terug naar commit, met Reset mixed (de bestanden blijven staan), en
// legt dat vast in Ongedaan maken. Alleen als commit in de geschiedenis van head zit en wat erna kwam nog op geen remote
// staat.
func (s *SnapshotService) moveHeadBack(ctx context.Context, worktree string, head git.Head, commit string) error {
	runner := s.workspace.git
	if commit == "" || !git.ValidHash(commit) {
		return &Error{Code: CodeRewindHeadMoved, Detail: commit}
	}
	if ancestor, err := runner.IsAncestor(ctx, worktree, commit, head.Commit); err != nil || !ancestor {
		if err != nil {
			return toError(err)
		}

		return &Error{Code: CodeRewindHeadMoved, Detail: commit}
	}

	out, err := runner.Read(ctx, worktree, "rev-list", commit+".."+head.Commit)
	if err != nil {
		return toError(err)
	}
	later := strings.Fields(string(out))
	unpublished, err := runner.Unpublished(ctx, worktree, later)
	if err != nil {
		return toError(err)
	}
	for _, hash := range later {
		if !unpublished[hash] {
			return &Error{Code: CodeGreenPublished, Detail: hash}
		}
	}

	if err := runner.Reset(ctx, worktree, git.ResetMixed, commit); err != nil {
		return toError(err)
	}
	s.workspace.record(ctx, worktree, undoRecord{
		Kind:   UndoReset,
		Title:  "Back to last green: reset " + headLabel(head) + " to " + git.ShortHash(commit) + " (mixed)",
		Branch: head.Branch,
		Before: head.Commit,
		After:  commit,
		Mode:   string(ResetMixed),
	})

	return nil
}
