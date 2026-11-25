package services

import (
	"context"

	"git-client-mx/internal/git"
)

// MergeOutlookKind is wat er zou gebeuren als je een branch of tag in de huidige branch merget.
type MergeOutlookKind string

// De uitkomsten.
const (
	// MergeUpToDate: alles van ref zit al in de huidige branch; er valt niets te mergen.
	MergeUpToDate MergeOutlookKind = "up_to_date"
	// MergeFastForward: de huidige branch ligt achter op ref; git schuift hem gewoon op.
	MergeFastForward MergeOutlookKind = "fast_forward"
	// MergeClean: beide kanten hebben nieuwe commits, en ze botsen niet.
	MergeClean MergeOutlookKind = "clean"
	// MergeConflicts: de merge stopt voor conflicten in Files.
	MergeConflicts MergeOutlookKind = "conflicts"
)

// MergeOutlook is de voorspelling voor een merge, zonder iets aan de werkmap of een branch te veranderen.
type MergeOutlook struct {
	Kind MergeOutlookKind `json:"kind"`
	// Files zijn de bestanden die botsen; leeg behalve bij MergeConflicts.
	Files []string `json:"files"`
}

// MergeTrial is de voorspelling voor het mergen van Ref in Into, twee revisies naar keuze.
type MergeTrial struct {
	Into    CompareSide  `json:"into"`
	Ref     CompareSide  `json:"ref"`
	Outlook MergeOutlook `json:"outlook"`
}

// PredictMerge zegt wat Merge met ref zou doen: niets, een fast-forward, een schone merge, of een
// merge met conflicten (en in welke bestanden). Het gebruikt `git merge-tree`, dat geen werkmap
// nodig heeft; alleen de tree van het resultaat komt als los object in de repository, dat git gc
// later opruimt. Een merge die al loopt, verandert niets aan het antwoord.
func (s *OperationService) PredictMerge(ctx context.Context, root, ref string) (MergeOutlook, error) {
	if err := s.workspace.require(root); err != nil {
		return MergeOutlook{}, err
	}
	if err := s.requireRef(ctx, root, ref); err != nil {
		return MergeOutlook{}, err
	}

	runner := s.workspace.git
	head, err := runner.ResolveCommit(ctx, root, "HEAD")
	if err != nil {
		return MergeOutlook{}, toError(err)
	}
	other, err := runner.ResolveCommit(ctx, root, ref)
	if err != nil {
		return MergeOutlook{}, toError(err)
	}

	return predictMerge(ctx, runner, root, head, other)
}

// PredictMergeOf zegt wat het mergen van ref in into zou doen, zoals PredictMerge dat voor de
// huidige branch doet, maar voor twee revisies naar keuze: branches, remote branches, tags of
// (verkorte) hashes, zoals bij Compare. Zo kun je een agent-branch tegen main houden, of twee
// agent-branches tegen elkaar, zonder dat een van beide uitgecheckt is. Er verandert niets aan een
// werkmap, index of branch. Een naam die niet bestaat, of die geen gewone naam van een ref is
// (zoals "main~3" of een optie), geeft unknown_revision met die naam in Detail.
func (s *HistoryService) PredictMergeOf(ctx context.Context, root, into, ref string) (MergeTrial, error) {
	if err := s.workspace.require(root); err != nil {
		return MergeTrial{}, err
	}

	sideInto, err := s.resolveSide(ctx, root, into)
	if err != nil {
		return MergeTrial{}, err
	}
	sideRef, err := s.resolveSide(ctx, root, ref)
	if err != nil {
		return MergeTrial{}, err
	}

	outlook, err := predictMerge(ctx, s.workspace.git, root, sideInto.Hash, sideRef.Hash)
	if err != nil {
		return MergeTrial{}, err
	}

	return MergeTrial{Into: sideInto, Ref: sideRef, Outlook: outlook}, nil
}

// predictMerge voorspelt het mergen van de commit other in de commit into; beide zijn hashes.
func predictMerge(ctx context.Context, runner *git.Runner, root, into, other string) (MergeOutlook, error) {
	contained, err := runner.IsAncestor(ctx, root, other, into)
	if err != nil {
		return MergeOutlook{}, toError(err)
	}
	if contained {
		return MergeOutlook{Kind: MergeUpToDate, Files: []string{}}, nil
	}

	behind, err := runner.IsAncestor(ctx, root, into, other)
	if err != nil {
		return MergeOutlook{}, toError(err)
	}
	if behind {
		return MergeOutlook{Kind: MergeFastForward, Files: []string{}}, nil
	}

	files, err := runner.MergeConflicts(ctx, root, into, other)
	if err != nil {
		return MergeOutlook{}, toError(err)
	}
	if len(files) > 0 {
		return MergeOutlook{Kind: MergeConflicts, Files: files}, nil
	}

	return MergeOutlook{Kind: MergeClean, Files: []string{}}, nil
}
