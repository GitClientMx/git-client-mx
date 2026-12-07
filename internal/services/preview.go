package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// De voorvertoning van een actie: wat merge, rebase, cherry-pick of reset zou opleveren, voor de
// grijze schaduwcommits in de graph. Er verandert geen ref, index, werkmap of reflog (zie
// git/preview.go). Wat niet te voorspellen is, zegt de uitkomst; raden doet hij niet.

// PreviewKind is de actie die voorvertoond wordt.
type PreviewKind string

// De acties met een voorvertoning.
const (
	PreviewMerge      PreviewKind = "merge"
	PreviewRebase     PreviewKind = "rebase"
	PreviewCherryPick PreviewKind = "cherryPick"
	PreviewReset      PreviewKind = "reset"
)

// PreviewRequest is wat de gebruiker van plan is.
type PreviewRequest struct {
	Kind PreviewKind `json:"kind"`
	// Ref is de branch, tag of hash: wat gemerged of gecherry-pickt wordt, of waar de rebase of
	// reset heen gaat.
	Ref string `json:"ref"`
	// NoFF, Squash en Favor zijn de keuzes uit de merge-dialoog.
	NoFF   bool   `json:"noFF"`
	Squash bool   `json:"squash"`
	Favor  string `json:"favor"`
}

// PreviewOutcome is hoe de actie afloopt.
type PreviewOutcome string

// De uitkomsten.
const (
	// OutcomeCommits: er komen nieuwe commits, zonder conflicten.
	OutcomeCommits PreviewOutcome = "commits"
	// OutcomeNothing: er verandert niets.
	OutcomeNothing PreviewOutcome = "nothing"
	// OutcomeFastForward: de branch schuift op naar Tip, zonder nieuwe commits.
	OutcomeFastForward PreviewOutcome = "fastForward"
	// OutcomeMove: een reset; de branch gaat naar Tip.
	OutcomeMove PreviewOutcome = "move"
	// OutcomeConflict: git stopt voor conflicten in Files.
	OutcomeConflict PreviewOutcome = "conflict"
	// OutcomeEmpty: een cherry-pick die niets toevoegt; git stopt dan.
	OutcomeEmpty PreviewOutcome = "empty"
	// OutcomeRefused: git zou weigeren (geen gedeelde geschiedenis, of merge.ff=only).
	OutcomeRefused PreviewOutcome = "refused"
	// OutcomeUnknown: niet te voorspellen; zie Reason.
	OutcomeUnknown PreviewOutcome = "unknown"
)

// Waarom een uitkomst niet te voorspellen is.
const (
	// reasonKeepsMerges: rebase.rebaseMerges bouwt merges opnieuw op.
	reasonKeepsMerges = "merges_kept"
	// reasonFavors: met -X ours of theirs kiest git regels; dat doet de voorvertoning niet na.
	reasonFavors = "favor"
	// reasonTooLong: meer commits dan de voorvertoning naspeelt.
	reasonTooLong = "too_long"
)

// PreviewState is wat een schaduwcommit voorstelt.
type PreviewState string

// De soorten schaduwcommits.
const (
	// StateNew wordt een nieuwe commit.
	StateNew PreviewState = "new"
	// StateArrives is een bestaande commit die op de branch komt.
	StateArrives PreviewState = "arrives"
	// StateConflict is de commit waarbij git stopt.
	StateConflict PreviewState = "conflict"
	// StateUnknown komt na een conflict: dat hangt af van de oplossing.
	StateUnknown PreviewState = "unknown"
)

// ShadowCommit is een regel in de voorvertoning.
type ShadowCommit struct {
	// Source is de commit waar deze uit voortkomt; leeg bij een nieuwe merge- of squash-commit.
	Source  string       `json:"source"`
	Subject string       `json:"subject"`
	State   PreviewState `json:"state"`
}

// ActionPreview is de voorvertoning van een actie.
type ActionPreview struct {
	Outcome PreviewOutcome `json:"outcome"`
	// Branch is de branch die verandert, of "HEAD".
	Branch string `json:"branch"`
	// Base is de commit waar de nieuwe commits bovenop komen.
	Base string `json:"base"`
	// Tip is de bestaande commit waar de branch heen gaat, bij een fast-forward of reset.
	Tip string `json:"tip"`
	// Commits zijn de schaduwcommits, de nieuwste eerst; More telt wat er niet bij staat.
	Commits []ShadowCommit `json:"commits"`
	More    int            `json:"more"`
	// Leaving zijn de commits die van de branch verdwijnen.
	Leaving []string `json:"leaving"`
	// Files zijn de bestanden die botsen.
	Files []string `json:"files"`
	// Skipped telt de commits die een rebase overslaat: al aan de andere kant, leeg geworden of merges.
	Skipped int    `json:"skipped"`
	Reason  string `json:"reason"`
}

const (
	// maxReplay is hoeveel commits een rebase-voorvertoning naspeelt; elke stap kost een paar git-aanroepen.
	maxReplay = 50
	// maxShadows is hoeveel schaduwcommits van bestaande commits er meegaan.
	maxShadows = 50
)

// Preview zegt wat de actie in req op de huidige branch zou opleveren, zonder iets te veranderen.
func (s *OperationService) Preview(ctx context.Context, root string, req PreviewRequest) (ActionPreview, error) {
	if err := s.workspace.require(root); err != nil {
		return ActionPreview{}, err
	}

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return ActionPreview{}, toError(err)
	}
	current, err := runner.ResolveCommit(ctx, root, "HEAD")
	if err != nil {
		return ActionPreview{}, toError(err)
	}
	target, err := runner.ResolveCommit(ctx, root, req.Ref)
	if err != nil {
		return ActionPreview{}, toError(err)
	}

	preview := ActionPreview{Branch: "HEAD", Base: current, Commits: []ShadowCommit{}, Leaving: []string{}, Files: []string{}}
	if head.Branch != "" {
		preview.Branch = head.Branch
	}

	switch req.Kind {
	case PreviewMerge:
		err = s.previewMerge(ctx, root, current, target, req, &preview)
	case PreviewRebase:
		err = s.previewRebase(ctx, root, current, target, &preview)
	case PreviewCherryPick:
		err = s.previewCherryPick(ctx, root, current, target, &preview)
	case PreviewReset:
		err = s.previewReset(ctx, root, current, target, &preview)
	default:
		return ActionPreview{}, invalidArgument("unknown preview: " + string(req.Kind))
	}
	if err != nil {
		return ActionPreview{}, toError(err)
	}

	return preview, nil
}

// previewReset: de branch gaat naar target; wat alleen op de branch stond, valt eraf.
func (s *OperationService) previewReset(ctx context.Context, root, head, target string, p *ActionPreview) error {
	p.Base, p.Tip, p.Outcome = target, target, OutcomeMove
	if head == target {
		p.Outcome = OutcomeNothing

		return nil
	}

	leaving, err := s.workspace.git.PreviewCommits(ctx, root, head, "^"+target)
	if err != nil {
		return err
	}
	p.Leaving = hashesOf(leaving)

	return s.arriving(ctx, root, head, target, p)
}

// arriving zet de commits die met target op de branch komen in de voorvertoning, de nieuwste eerst.
func (s *OperationService) arriving(ctx context.Context, root, head, target string, p *ActionPreview) error {
	commits, err := s.workspace.git.PreviewCommits(ctx, root, target, "^"+head)
	if err != nil {
		return err
	}
	slices.Reverse(commits)
	if len(commits) > maxShadows {
		p.More = len(commits) - maxShadows
		commits = commits[:maxShadows]
	}
	for _, c := range commits {
		p.Commits = append(p.Commits, ShadowCommit{Source: c.Hash, Subject: c.Subject, State: StateArrives})
	}

	return nil
}

func (s *OperationService) previewMerge(ctx context.Context, root, head, other string, req PreviewRequest, p *ActionPreview) error {
	runner := s.workspace.git
	merged, err := runner.IsAncestor(ctx, root, other, head)
	if err != nil {
		return err
	}
	if merged {
		p.Outcome = OutcomeNothing

		return nil
	}

	forward, err := runner.IsAncestor(ctx, root, head, other)
	if err != nil {
		return err
	}
	ff, err := runner.ConfigValue(ctx, root, "merge.ff")
	if err != nil {
		return err
	}
	if !req.NoFF && !req.Squash {
		switch {
		case forward && !strings.EqualFold(ff, "false"):
			p.Outcome, p.Tip = OutcomeFastForward, other

			return s.arriving(ctx, root, head, other, p)
		case !forward && strings.EqualFold(ff, "only"):
			p.Outcome = OutcomeRefused

			return nil
		}
	}

	_, err = runner.MergeBase(ctx, root, head, other)
	if errors.Is(err, git.ErrNoMergeBase) {
		p.Outcome = OutcomeRefused

		return nil
	}
	if err != nil {
		return err
	}
	_, conflicts, err := runner.MergeTrees(ctx, root, "", head, other)
	if err != nil {
		return err
	}

	subject := "Merge " + req.Ref + " into " + p.Branch
	if req.Squash {
		subject = "Squash of " + req.Ref
	}
	shadow := ShadowCommit{Subject: subject, State: StateNew}
	p.Outcome = OutcomeCommits
	if len(conflicts) > 0 {
		p.Outcome, p.Files, shadow.State = OutcomeConflict, conflicts, StateConflict
		if req.Favor != "" && !req.Squash {
			p.Outcome, p.Reason, shadow.State = OutcomeUnknown, reasonFavors, StateUnknown
		}
	}
	p.Commits = []ShadowCommit{shadow}

	return nil
}

func (s *OperationService) previewCherryPick(ctx context.Context, root, head, hash string, p *ActionPreview) error {
	runner := s.workspace.git
	picked, err := s.previewCommit(ctx, root, hash)
	if err != nil {
		return err
	}
	// Een merge vraagt eerst welke kant, en de eerste commit heeft niets om tegen te vergelijken.
	if len(picked.Parents) != 1 {
		return invalidArgument("only a commit with one parent can be previewed")
	}

	tree, conflicts, err := runner.MergeTrees(ctx, root, picked.Parents[0], head, hash)
	if err != nil {
		return err
	}
	shadow := ShadowCommit{Source: hash, Subject: picked.Subject, State: StateNew}
	p.Outcome = OutcomeCommits
	if len(conflicts) > 0 {
		p.Outcome, p.Files, shadow.State = OutcomeConflict, conflicts, StateConflict
	} else {
		tip, err := s.previewCommit(ctx, root, head)
		if err != nil {
			return err
		}
		if tip.Tree == tree {
			p.Outcome = OutcomeEmpty

			return nil
		}
	}
	p.Commits = []ShadowCommit{shadow}

	return nil
}

// previewCommit leest een enkele commit.
func (s *OperationService) previewCommit(ctx context.Context, root, hash string) (git.PreviewCommit, error) {
	commits, err := s.workspace.git.PreviewCommits(ctx, root, "--max-count=1", hash)
	if err != nil {
		return git.PreviewCommit{}, err
	}
	if len(commits) != 1 {
		return git.PreviewCommit{}, git.ErrInvalidRevision
	}

	return commits[0], nil
}

// previewRebase speelt `git rebase onto` na: de commits die onto nog niet heeft, een voor een.
func (s *OperationService) previewRebase(ctx context.Context, root, head, onto string, p *ActionPreview) error {
	runner := s.workspace.git

	forward, err := runner.IsAncestor(ctx, root, head, onto)
	if err != nil {
		return err
	}
	if forward {
		if head == onto {
			p.Outcome = OutcomeNothing

			return nil
		}
		p.Outcome, p.Base, p.Tip = OutcomeFastForward, onto, onto

		return s.arriving(ctx, root, head, onto, p)
	}

	all, err := runner.PreviewCommits(ctx, root, head, "^"+onto)
	if err != nil {
		return err
	}
	merges := slices.ContainsFunc(all, func(c git.PreviewCommit) bool { return len(c.Parents) > 1 })
	onTop, err := runner.IsAncestor(ctx, root, onto, head)
	if err != nil {
		return err
	}
	if onTop && !merges {
		p.Outcome = OutcomeNothing

		return nil
	}

	p.Base = onto
	if merges {
		keep, err := runner.ConfigValue(ctx, root, "rebase.rebaseMerges")
		if err != nil {
			return err
		}
		if keep != "" && !strings.EqualFold(keep, "false") {
			p.Outcome, p.Reason = OutcomeUnknown, reasonKeepsMerges

			return nil
		}
	}

	// Wat al met dezelfde wijziging aan de andere kant staat, slaat git over.
	todo, err := runner.PreviewCommits(ctx, root, "--right-only", "--cherry-pick", "--no-merges", onto+"..."+head)
	if err != nil {
		return err
	}
	p.Skipped = len(all) - len(todo)
	if len(todo) > maxReplay {
		p.Outcome, p.Reason, p.More, p.Leaving = OutcomeUnknown, reasonTooLong, len(todo), hashesOf(all)

		return nil
	}

	return s.replay(ctx, root, onto, all, todo, p)
}

// replay past todo een voor een toe op onto. Na een conflict is de rest onbekend.
func (s *OperationService) replay(ctx context.Context, root, onto string, all, todo []git.PreviewCommit, p *ActionPreview) error {
	runner := s.workspace.git
	base, err := s.previewCommit(ctx, root, onto)
	if err != nil {
		return err
	}
	tip, tree := onto, base.Tree
	kept := map[string]bool{}
	p.Outcome = OutcomeCommits

	for _, c := range todo {
		state := StateUnknown
		if p.Outcome == OutcomeCommits {
			// Een commit zonder ouder (een andere geschiedenis in de branch) speelt dit niet na.
			if len(c.Parents) != 1 {
				p.Outcome, p.Commits = OutcomeRefused, []ShadowCommit{}

				return nil
			}
			// Staat de commit al precies op zijn plek, dan houdt git hem zoals hij is.
			if c.Parents[0] == tip {
				tip, tree, p.Base, kept[c.Hash] = c.Hash, c.Tree, c.Hash, true

				continue
			}

			next, conflicts, err := runner.MergeTrees(ctx, root, c.Parents[0], tip, c.Hash)
			if err != nil {
				return err
			}
			switch {
			case len(conflicts) > 0:
				p.Outcome, p.Files, state = OutcomeConflict, conflicts, StateConflict
			case next == tree && !s.startedEmpty(ctx, root, c):
				// Leeg geworden: git laat hem vallen.
				p.Skipped++

				continue
			default:
				if tip, err = runner.PreviewTip(ctx, root, next, tip); err != nil {
					return err
				}
				tree, state = next, StateNew
			}
		}
		p.Commits = append(p.Commits, ShadowCommit{Source: c.Hash, Subject: c.Subject, State: state})
	}
	slices.Reverse(p.Commits)
	p.Leaving = slices.DeleteFunc(hashesOf(all), func(hash string) bool { return kept[hash] })

	return nil
}

// startedEmpty zegt of c zelf al niets veranderde; zo'n commit houdt een rebase.
func (s *OperationService) startedEmpty(ctx context.Context, root string, c git.PreviewCommit) bool {
	parent, err := s.previewCommit(ctx, root, c.Parents[0])

	return err == nil && parent.Tree == c.Tree
}

func hashesOf(commits []git.PreviewCommit) []string {
	hashes := make([]string, 0, len(commits))
	for _, c := range commits {
		hashes = append(hashes, c.Hash)
	}

	return hashes
}
