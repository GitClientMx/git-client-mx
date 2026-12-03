package mcp

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// Het merge-dossier voor agents (roadmap 24): wat de gebruiker te zien krijgt voor hij de branch
// van de agent mergt. Een agent leest het om te controleren dat zijn werk het verhaal vertelt dat
// hij wil: de vragen die hij met record_intent vastlegde, zijn laatste melding, en wat de
// merge-wachtrij ervan vond. Lezen alleen, dus geen groep en geen bevestiging.

// De hoeveelheid tekst die een dossier voor een agent hoogstens krijgt.
const (
	dossierMaxCommits   = 20
	dossierMaxSmells    = 10
	dossierMaxFindings  = 10
	dossierMaxMessage   = 2000
	dossierMaxTestLines = 20
)

// dossierTools zijn er alleen met Services.Dossier.
func (t *Tools) dossierTools() []tool {
	return []tool{
		{
			Tool: Tool{
				Name: "get_merge_dossier",
				Description: "The merge dossier of your branch: what the user sees in Git Client MX before merging it. The commits since " +
					"the base branch, the questions you worked on and how you approached them (from record_intent), your last " +
					"report_status, the size of the change, what the merge queue found (tests, the review of Claude, places where your " +
					"branch skips tests or silences checks) and the merge commit message that will be used. Use it to check that your " +
					"work tells the story you want, for example that every commit has its record_intent. Pass the absolute path of your " +
					"worktree. Changes nothing.",
				InputSchema: schema(map[string]any{
					"worktree": stringProperty("Absolute path of the worktree you work in: your working directory"),
				}, "worktree"),
				ReadOnly: true,
			},
			// Zoals report_status: de agent zegt zelf in welke worktree hij zit.
			noRepository: true,
			run:          t.getMergeDossier,
		},
	}
}

func (t *Tools) getMergeDossier(ctx context.Context, c call) (any, error) {
	var in struct {
		Worktree string `json:"worktree"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	dossier, err := t.services.Dossier.Dossier(ctx, in.Worktree)
	if err != nil {
		return nil, err
	}

	return dossierText(dossier), nil
}

// dossierText schrijft het dossier in gewone zinnen: de agent moet er meteen op kunnen handelen.
func dossierText(d services.MergeDossier) string {
	var b strings.Builder

	base := d.Base
	if base == "" {
		base = "the base branch"
	}
	fmt.Fprintf(&b, "Merge dossier of %s into %s.\n", d.Branch, base)

	writeDossierCommits(&b, d)
	writeDossierRequests(&b, d)

	fmt.Fprintf(&b, "\nChange: %d %s, +%d −%d.\n", d.Files, textutil.Plural(d.Files, "file", "files"), d.Insertions, d.Deletions)

	if d.Status != nil {
		fmt.Fprintf(&b, "Your last report_status: %s", d.Status.State)
		if d.Status.Message != "" {
			fmt.Fprintf(&b, " — %s", textutil.Cut(d.Status.Message, 300))
		}
		b.WriteString(".\n")
	} else {
		b.WriteString("You did not call report_status yet.\n")
	}

	writeDossierQueue(&b, d.Queue)

	if d.Message != "" {
		fmt.Fprintf(&b, "\nMerge commit message:\n%s\n", textutil.Cut(d.Message, dossierMaxMessage))
	}

	return b.String()
}

func writeDossierCommits(b *strings.Builder, d services.MergeDossier) {
	if len(d.Commits) == 0 {
		b.WriteString("\nNo commits yet since the base: commit your work first.\n")

		return
	}

	fmt.Fprintf(b, "\nCommits (%d, oldest first):\n", len(d.Commits)+d.More)

	withoutIntent := 0
	for i, commit := range d.Commits {
		if !commit.Intent {
			withoutIntent++
		}
		if i < dossierMaxCommits {
			fmt.Fprintf(b, "- %s %s%s\n", git.ShortHash(commit.Hash), textutil.Cut(commit.Subject, 120), map[bool]string{true: "", false: " (no record_intent)"}[commit.Intent])
		}
	}
	if len(d.Commits) > dossierMaxCommits {
		fmt.Fprintf(b, "- … and %d more\n", len(d.Commits)-dossierMaxCommits)
	}
	if d.More > 0 {
		fmt.Fprintf(b, "(%d older commits are not listed.)\n", d.More)
	}
	if withoutIntent > 0 {
		fmt.Fprintf(b, "%d of the commits listed have no recorded question: call record_intent after committing so the user sees why.\n", withoutIntent)
	}
}

func writeDossierRequests(b *strings.Builder, d services.MergeDossier) {
	if len(d.Requests) == 0 {
		return
	}

	b.WriteString("\nQuestions you worked on:\n")
	for _, request := range d.Requests {
		fmt.Fprintf(b, "- %s (%d %s)\n", textutil.Cut(request.Request, 300), len(request.Commits), textutil.Plural(len(request.Commits), "commit", "commits"))
		for _, approach := range request.Approaches {
			fmt.Fprintf(b, "    approach: %s\n", textutil.Cut(approach, 300))
		}
	}
}

func writeDossierQueue(b *strings.Builder, item *services.QueueItem) {
	if item == nil {
		b.WriteString("\nYour branch is not in the merge queue: call report_status with state done when your work is committed.\n")

		return
	}

	fmt.Fprintf(b, "\nMerge queue: %s.\n", queueStateText(item))

	if item.Test != nil {
		// Draaide het in WSL, dan staat dat erachter: " in WSL (Ubuntu-24.04)".
		where := ""
		if place := item.Test.Where(); place != "" {
			where = " in " + place
		}
		switch {
		case item.Test.Passed:
			fmt.Fprintf(b, "Tests (%s) passed%s.\n", textutil.Cut(item.Test.Command, 120), where)
		case item.Test.TimedOut:
			fmt.Fprintf(b, "Tests (%s) timed out%s.\n", textutil.Cut(item.Test.Command, 120), where)
		default:
			fmt.Fprintf(b, "Tests (%s) failed%s with exit code %d. End of the output:\n%s\n", textutil.Cut(item.Test.Command, 120), where, item.Test.ExitCode, lastLines(item.Test.Output, dossierMaxTestLines))
		}
	}

	if item.ReviewState == services.ReviewRunning {
		b.WriteString("Claude is still reviewing your branch; findings may follow after the tests.\n")
	}

	if item.Review != nil {
		if item.Review.Summary != "" {
			fmt.Fprintf(b, "Review of Claude: %s\n", textutil.Cut(item.Review.Summary, 500))
		}
		for i, finding := range item.Review.Findings {
			if i == dossierMaxFindings {
				fmt.Fprintf(b, "- … and %d more findings\n", len(item.Review.Findings)-i)

				break
			}
			fmt.Fprintf(b, "- %s %s: %s\n", finding.Severity, findingPlace(finding), textutil.Cut(finding.Message, 300))
		}
	}

	if len(item.Smells) > 0 {
		fmt.Fprintf(b, "%d %s that your branch skips tests or silences checks:\n", len(item.Smells), textutil.Plural(len(item.Smells), "place", "places"))
		for i, smell := range item.Smells {
			if i == dossierMaxSmells {
				fmt.Fprintf(b, "- … and %d more\n", len(item.Smells)-i)

				break
			}
			fmt.Fprintf(b, "- %s %s %s\n", smell.Kind, smell.File, textutil.Cut(smell.Pattern, 80))
			if verdict := smellVerdict(item, i); verdict != nil {
				fmt.Fprintf(b, "  Claude: %s. %s\n", verdictWord(verdict.Warranted), textutil.Cut(verdict.Reason, 300))
			}
		}
	}
}

// queueStateText is de toestand van het item in een zin.
func queueStateText(item *services.QueueItem) string {
	switch item.State {
	case services.QueueWaiting:
		return "waiting, not tested yet"
	case services.QueueTesting:
		return "testing a trial merge right now"
	case services.QueueReady:
		return "ready: the trial merge is clean and the tests passed"
	case services.QueueConflict:
		files := strings.Join(item.Conflicts, ", ")
		if len(item.Behind) > 0 {
			return "conflict on top of " + strings.Join(item.Behind, " and ") + ", which has not landed yet, in " + files
		}

		return "conflict with the base branch in " + files
	case services.QueueFailed:
		return "failed"
	default:
		return string(item.State)
	}
}

func findingPlace(f services.QueueFinding) string {
	switch {
	case f.File == "":
		return ""
	case f.Line > 0:
		return fmt.Sprintf("%s:%d", f.File, f.Line)
	default:
		return f.File
	}
}

// lastLines geeft hoogstens de laatste n regels van text.
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}

	return strings.Join(lines, "\n")
}

// smellVerdict is wat Claude van de smell op plek index van item.Smells vond; nil als er geen oordeel is.
func smellVerdict(item *services.QueueItem, index int) *services.QueueSmellVerdict {
	if item.Review == nil {
		return nil
	}

	for i := range item.Review.Smells {
		if item.Review.Smells[i].Smell == index+1 {
			return &item.Review.Smells[i]
		}
	}

	return nil
}

func verdictWord(warranted bool) string {
	if warranted {
		return "a real concern"
	}

	return "probably fine"
}
