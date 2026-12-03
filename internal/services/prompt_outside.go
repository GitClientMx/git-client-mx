package services

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Branches buiten de app (docs/ONTWIKKELEN.md, 63 en 64, vervolg). Twee gaten in de promptbibliotheek:
//   - een branch die zonder de wachtrij in main belandde bleef "open" tot hij vergeten werd. reconcile
//     ziet dat achteraf en zet de uitkomst op "merged", met de vlag Outside: het aantal herstelrondes is
//     dan onbekend, dus het telt niet als "zonder herstelronde".
//   - een branch die niet via New agent of de taakrij ontstond, had geen opdracht en dus geen label.
//     AddBranch zet hem met een label in de bibliotheek; de opdracht zijn de commitberichten.

// maxOutsideSubjects is hoeveel commitberichten de opdracht van een branch buiten de app bevat.
const maxOutsideSubjects = 5

// reconcile zet de open opdrachten waarvan de branch intussen in main zit op "merged" (Outside), en geeft
// de bijgewerkte lijst terug. Een branch telt alleen als zijn tip niet meer de Base is: een verse
// agent-branch staat ook "in main", zolang hij nog geen eigen commit heeft. Een fout laat de
// lijst ongewijzigd; main is de hoofdwerkmap, root de repository waarin de gebruiker kijkt.
func (s *PromptService) reconcile(ctx context.Context, main, root string, records []settings.PromptRecord) []settings.PromptRecord {
	if !slices.ContainsFunc(records, func(r settings.PromptRecord) bool { return r.Outcome == PromptOpen && r.Branch != "" }) {
		return records
	}
	head, err := s.workspace.git.Head(ctx, main)
	if err != nil || head.Commit == "" {
		return records
	}

	landed := map[string]bool{}
	for _, r := range records {
		if r.Outcome != PromptOpen || r.Branch == "" || r.Branch == head.Branch {
			continue
		}
		tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+r.Branch)
		if err != nil {
			continue
		}
		// Een opdracht van de app zonder Base (van voor dit veld) kan een verse branch zijn, die ook "in main"
		// staat: die laten we open. Een branch van AddBranch heeft geen Path; zijn Base is leeg als hij eigen
		// commits had die nog moesten landen.
		if tip == r.Base || r.Base == "" && r.Path != "" {
			continue
		}
		if merged, err := s.workspace.git.IsAncestor(ctx, root, tip, head.Commit); err == nil && merged {
			landed[r.ID] = true
		}
	}
	if len(landed) == 0 {
		return records
	}

	var updated []settings.PromptRecord
	err = s.update(main, func(current []settings.PromptRecord) ([]settings.PromptRecord, error) {
		now := time.Now().UTC()
		for i := range current {
			if landed[current[i].ID] && current[i].Outcome == PromptOpen {
				current[i].Outcome, current[i].Rounds, current[i].Outside, current[i].Finished = PromptMerged, 0, true, now
			}
		}
		updated = current

		return current, nil
	})
	if err != nil {
		slog.Warn("prompt library", "action", "reconcile", "error", err)

		return records
	}

	return updated
}

// commitTime is het tijdstip van de commit; false als git het niet geeft.
func (s *PromptService) commitTime(ctx context.Context, root, commit string) (time.Time, bool) {
	out, err := s.workspace.git.Read(ctx, root, "log", "-1", "--format=%ct", commit, "--")
	if err != nil {
		return time.Time{}, false
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return time.Time{}, false
	}

	return time.Unix(seconds, 0).UTC(), true
}

// AddBranch zet de lokale branch uit de repository in root in de bibliotheek, met een label (mag leeg
// zijn), voor een branch die niet via de app werd gemaakt. De opdracht zijn de commitberichten van de
// branch (zonder wat al in HEAD zit; voor een gemergede branch het bericht van de tip). Staat de branch
// er al in, dan krijgt die regel het label.
func (s *PromptService) AddBranch(ctx context.Context, root, branch, label string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return invalidArgument("choose a branch")
	}
	label = NormalizeLabel(label)

	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return toError(err)
	}
	created, ok := s.commitTime(ctx, root, tip)
	if !ok {
		created = time.Now().UTC()
	}
	// Zit de tip al in main, dan is er niets te landen: Base is de tip, en pas na een nieuwe commit die landt
	// telt de branch als gemerged. Anders is Base leeg en betekent "tip in main" echt dat hij landde.
	base := ""
	if head, err := s.workspace.git.Head(ctx, main); err == nil && head.Commit != "" {
		if inMain, err := s.workspace.git.IsAncestor(ctx, root, tip, head.Commit); err == nil && inMain {
			base = tip
		}
	}
	task := s.branchTask(ctx, root, main, branch, tip)

	return s.update(main, func(records []settings.PromptRecord) ([]settings.PromptRecord, error) {
		if i := slices.IndexFunc(records, func(r settings.PromptRecord) bool { return r.Branch == branch }); i >= 0 {
			records[i].Label = label

			return records, nil
		}
		records = append(records, settings.PromptRecord{
			ID: lessonID(), Branch: branch, Base: base, Task: task, Label: label, Created: created, Outcome: PromptOpen,
		})
		if len(records) > MaxPromptRecords {
			records = records[len(records)-MaxPromptRecords:]
		}

		return records, nil
	})
}

// branchTask is de opdracht van een branch buiten de app: de commitberichten die niet in HEAD van de
// hoofdwerkmap zitten (de oudste eerst), of het bericht van de tip als de branch al in HEAD zit.
func (s *PromptService) branchTask(ctx context.Context, root, main, branch, tip string) string {
	var subjects []string
	if head, err := s.workspace.git.Head(ctx, main); err == nil && head.Commit != "" {
		out, err := s.workspace.git.Read(ctx, root, "log", "--reverse", "--format=%s", "-n", strconv.Itoa(maxOutsideSubjects), head.Commit+".."+tip, "--")
		if err == nil {
			subjects = nonEmptyLines(string(out))
		}
	}
	if len(subjects) == 0 {
		if out, err := s.workspace.git.Read(ctx, root, "log", "-1", "--format=%s", tip, "--"); err == nil {
			subjects = nonEmptyLines(string(out))
		}
	}
	if len(subjects) == 0 {
		subjects = []string{branch}
	}

	return textutil.Cut(redact.Secrets(strings.Join(subjects, "\n")), MaxPromptText)
}

// nonEmptyLines zijn de regels van text die niet leeg zijn.
func nonEmptyLines(text string) []string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}

	return lines
}
