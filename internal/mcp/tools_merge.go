package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// merge: een branch, remote branch of tag in de huidige branch mergen. Elke merge begint met een proefmerge (de voorstap van predict_merge),
// waarvan de uitkomst in de bevestiging staat; vlak voor het uitvoeren wordt die proef herhaald, en is de uitkomst veranderd (een branch
// verschoof, of de conflicten zijn anders), dan gebeurt er niets.
//
// Besluiten:
//   - Een merge met conflicten mag, net als cherry_pick: de bevestiging noemt de bestanden en markeert de vraag als gevaarlijk. De
//     conflicten lost de gebruiker op in de app; de merge blijft dan lopen.
//   - Niets te mergen (up_to_date) is een fout vóór de vraag: de gebruiker hoeft niets goed te keuren dat niets doet.
//   - Er is geen vlag om de merge-guard van de app te omzeilen: die weigert zelf wat nog niet mag.

const groupMerge = "merge"

// mergeTools zijn er alleen met een OperationService en een HistoryService.
func (t *Tools) mergeTools() []tool {
	if t.services.Operations == nil || t.services.History == nil {
		return nil
	}

	return []tool{{
		Tool: Tool{
			Name: "merge",
			Description: "Merge a branch, remote branch or tag into the current branch. It starts with a trial merge, like predict_merge, and the user sees the outcome " +
				"(fast-forward, clean, or the files that would conflict) in the question; if the outcome changes before they answer, nothing is done. " +
				"Nothing to merge is an error. With conflicts the merge stays in progress; resolve them in the app, or in the files followed by stage_files and continue_operation. " +
				"Needs the user's approval in the app, and must be turned on in its settings.",
			InputSchema: schema(map[string]any{
				"ref":   stringProperty("The branch, remote branch or tag to merge into the current branch"),
				"no_ff": map[string]any{"type": "boolean", "description": "Always make a merge commit, even when a fast-forward is possible"},
				"squash": map[string]any{"type": "boolean", "description": "Put all changes in one ordinary commit instead (git merge --squash). " +
					"All or nothing: with conflicts or staged changes nothing happens. Git does not see the branch as merged afterwards"},
				"message": stringProperty("The commit message for squash; made from the commits if left out"),
				"favor": map[string]any{"type": "string", "enum": []string{"ours", "theirs"}, "description": "Where both sides changed the same lines, take them " +
					"from the current branch (ours) or from ref (theirs) instead of stopping (-X). The other side's lines are dropped. Not with squash"},
			}, "ref"),
			Destructive: true,
		},
		group: groupMerge,
		run:   t.merge,
	}}
}

func (t *Tools) merge(ctx context.Context, c call) (any, error) {
	var in struct {
		Ref     string `json:"ref"`
		NoFF    bool   `json:"no_ff"`
		Squash  bool   `json:"squash"`
		Message string `json:"message"`
		Favor   string `json:"favor"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	ref := strings.TrimSpace(in.Ref)
	if ref == "" {
		return nil, toolError("Give ref: the branch, remote branch or tag to merge.")
	}

	status, err := t.services.Changes.Status(ctx, c.root)
	if err != nil {
		return nil, err
	}
	if status.Operation.Kind != services.OperationNone {
		return nil, toolError(fmt.Sprintf("A %s is in progress; the user continues it in the app.", status.Operation.Kind))
	}
	into := status.Head.Branch
	if into == "" {
		return nil, &services.Error{Code: services.CodeDetached}
	}

	// De voorstap. De service valideert de naam: geen opties, geen bereiken, en de ref moet bestaan.
	trial, err := t.services.History.PredictMergeOf(ctx, c.root, "HEAD", ref)
	if err != nil {
		return nil, err
	}
	kind := trial.Outlook.Kind
	if kind == services.MergeUpToDate {
		return nil, toolError(fmt.Sprintf("Nothing to merge: %s already holds everything of %s.", into, ref))
	}

	message := strings.TrimSpace(in.Message)
	switch {
	case in.Favor != "" && in.Favor != "ours" && in.Favor != "theirs":
		return nil, toolError("favor must be ours or theirs.")
	case in.Favor != "" && in.Squash:
		return nil, toolError("favor and squash exclude each other.")
	case in.Squash && in.NoFF:
		return nil, toolError("squash and no_ff exclude each other: a squash is one ordinary commit.")
	case !in.Squash && message != "":
		return nil, toolError("message is only for squash.")
	case in.Squash && kind == services.MergeConflicts:
		return nil, toolError("The squash merge would conflict; merge without squash, or bring the branch up to date first.")
	case in.Squash && message == "":
		if message, err = t.services.Operations.SquashMessage(ctx, c.root, ref, ""); err != nil {
			return nil, err
		}
	}

	request := ConfirmRequest{
		Title:   fmt.Sprintf("Merge %s into %s", safeText(ref), into),
		Details: mergeDetails(trial, in.NoFF),
		Danger:  kind == services.MergeConflicts,
	}

	// Dezelfde proef nog eens, vlak voor het uitvoeren.
	sameBranch := t.stateGuard(c.root, branchFingerprint, status)
	guard := func(ctx context.Context) error {
		if err := sameBranch(ctx); err != nil {
			return err
		}
		again, err := t.services.History.PredictMergeOf(ctx, c.root, "HEAD", ref)
		if err != nil {
			return err
		}
		if !sameOutlook(trial, again) {
			return errChangedDuringConfirm
		}

		return nil
	}

	if in.Favor != "" {
		side := into
		if in.Favor == "theirs" {
			side = safeText(ref)
		}
		request.Title = fmt.Sprintf("Merge %s into %s, taking %s where they conflict", safeText(ref), into, side)
		if kind == services.MergeConflicts {
			// De proefmerge kent -X niet: de lijst zijn de bestanden waar het om gaat.
			request.Details = append([]string{"Where both changed the same lines, the lines of " + side + " are kept and the others are dropped.",
				"A file that one side deleted or renamed can still stop the merge.", "", "Without this choice the merge would conflict in:"},
				listPaths(trial.Outlook.Files)...)
		}
	}

	if in.Squash {
		request.Title = fmt.Sprintf("Squash merge %s into %s", safeText(ref), into)
		request.Details = append([]string{"One commit with all changes, with this message:"}, strings.Split(message, "\n")...)
	}

	return t.actGuarded(ctx, c, groupMerge, "merge", request, guard, func() (any, error) {
		if in.Squash {
			if err := t.services.Operations.SquashMerge(ctx, c.root, ref, message); err != nil {
				return nil, err
			}

			return fmt.Sprintf("Done: squash merged %s into %s as one commit. The user can undo it with undo_action.", safeText(ref), into), nil
		}

		var err error
		if in.Favor == "" {
			err = t.services.Operations.Merge(ctx, c.root, ref, in.NoFF)
		} else {
			err = t.services.Operations.MergeFavoring(ctx, c.root, ref, in.NoFF, in.Favor)
		}
		if err != nil {
			return nil, err
		}

		how := "a merge commit"
		if kind == services.MergeFastForward && !in.NoFF {
			how = "a fast-forward"
		}

		return fmt.Sprintf("Done: merged %s into %s with %s. The user can undo it with undo_action.", safeText(ref), into, how), nil
	})
}

// mergeDetails is wat de proefmerge opleverde, in woorden voor de gebruiker.
func mergeDetails(trial services.MergeTrial, noFF bool) []string {
	var details []string

	switch trial.Outlook.Kind {
	case services.MergeFastForward:
		if noFF {
			details = append(details, "The branch is behind, so git could simply move it; a merge commit is made anyway.")
		} else {
			details = append(details, "A fast-forward: the branch only moves up, no merge commit.")
		}
	case services.MergeClean:
		details = append(details, "Both sides have new commits, and they merge without conflicts.")
	case services.MergeConflicts:
		details = append(details, fmt.Sprintf("The merge would conflict in %s. It stays in progress and you resolve it in the app:", countFiles(len(trial.Outlook.Files))))
		details = append(details, listPaths(trial.Outlook.Files)...)
	}

	return append(details, "", "Merges "+git.ShortHash(trial.Ref.Hash)+" into "+git.ShortHash(trial.Into.Hash)+".")
}

// sameOutlook: dezelfde twee commits en dezelfde uitkomst, met dezelfde botsende bestanden.
func sameOutlook(a, b services.MergeTrial) bool {
	return a.Into.Hash == b.Into.Hash && a.Ref.Hash == b.Ref.Hash && a.Outlook.Kind == b.Outlook.Kind &&
		slices.Equal(a.Outlook.Files, b.Outlook.Files)
}
