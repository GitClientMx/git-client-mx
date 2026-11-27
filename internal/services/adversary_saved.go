package services

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// De uitkomst van een tegenspeler-ronde overleeft een herstart (nice 68), en een gevonden test kan als commit op een voorstel-branch
// komen. Beide zonder dat er iets landt: de voorstel-branch is een gewone lokale branch die de gebruiker zelf bekijkt en merget, en
// nooit de branch van de agent.
//
// De uitkomst staat in .git/git-client-mx/results/adversary.json (zie results_store.go), per agent-branch. Hij hoort bij de tip van
// de branch toen de ronde begon (Head): is de branch sindsdien verder gegaan, dan zegt de app dat de uitkomst over een eerdere stand
// gaat, en telt hij niet als poort in de wachtrij.

const (
	// proposalPrefix is het begin van de naam van een voorstel-branch.
	proposalPrefix = "adversary/"
	// maxProposalAttempts is hoeveel namen (naam, naam-2, ...) we proberen voor een voorstel-branch.
	maxProposalAttempts = 20
)

// savedAdversary is wat er over een ronde bewaard wordt.
type savedAdversary struct {
	Result  AdversaryResult `json:"result"`
	Started time.Time       `json:"started"`
	// Head is de tip van de agent-branch toen de ronde begon: de commit waarop de gevonden test faalt.
	Head string `json:"head"`
	// Proposal is de voorstel-branch als de gebruiker er een maakte; leeg anders.
	Proposal string `json:"proposal"`
}

func adversaryKey(branch string) string { return "adversary:" + branch }

// AdversaryProposal is de voorstel-branch met de gevonden test.
type AdversaryProposal struct {
	Branch string `json:"branch"`
	Commit string `json:"commit"`
}

// saveRun bewaart de uitkomst van een ronde. Dat het niet lukt, hoort de uitkomst zelf niet te verliezen: hij staat nog in het geheugen.
func (s *AdversaryService) saveRun(ctx context.Context, run *adversaryRun) {
	if run.result == nil || run.targetBranch == "" {
		return
	}
	path, err := resultsPath(ctx, s.workspace, run.root, "adversary")
	if err != nil {
		return
	}
	value := savedAdversary{Result: *run.result, Started: run.started, Head: run.head, Proposal: run.proposal}
	if err := saveResult(path, adversaryKey(run.targetBranch), value); err != nil {
		slog.Warn("tegenspeler: uitkomst niet bewaard", "branch", run.targetBranch, "error", err)
	}
}

// loadSaved geeft wat er voor de agent-branch bewaard is, en of de branch nog op die stand staat; found is onwaar als er niets is.
func (s *AdversaryService) loadSaved(ctx context.Context, root, path string) (value savedAdversary, current, found bool) {
	wt, err := s.worktrees.find(ctx, root, path)
	if err != nil || wt.Branch == "" {
		return savedAdversary{}, false, false
	}
	file, err := resultsPath(ctx, s.workspace, root, "adversary")
	if err != nil {
		return savedAdversary{}, false, false
	}
	if _, ok := loadResult(file, adversaryKey(wt.Branch), &value); !ok {
		return savedAdversary{}, false, false
	}

	return value, wt.Head == value.Head, true
}

// restored is de stand van een branch zonder ronde in het geheugen: de bewaarde uitkomst van een eerdere sessie, of niets.
func (s *AdversaryService) restored(ctx context.Context, root, path string) AdversaryState {
	value, current, found := s.loadSaved(ctx, root, path)
	if !found {
		return AdversaryState{Phase: AdversaryIdle}
	}

	return AdversaryState{
		Phase: AdversaryFinished, Started: value.Started, Result: &value.Result,
		Restored: true, Head: value.Head, Current: current, Proposal: value.Proposal,
	}
}

// forgetSaved haalt de bewaarde uitkomst van de agent-branch weg.
func (s *AdversaryService) forgetSaved(ctx context.Context, root, path string) {
	wt, err := s.worktrees.find(ctx, root, path)
	if err != nil || wt.Branch == "" {
		return
	}
	file, err := resultsPath(ctx, s.workspace, root, "adversary")
	if err != nil {
		return
	}
	deleteResult(file, adversaryKey(wt.Branch))
}

// Propose zet de test die de tegenspeler vond als commit op een nieuwe voorstel-branch (adversary/<naam>): de tip van de agent-branch
// zoals hij was toen de ronde begon, met de nieuwe testbestanden erbij. De branch van de agent verandert niet, en er wordt niets
// gemerged; de gebruiker bekijkt de voorstel-branch en doet ermee wat hij wil.
//
// Alleen bij de uitkomst "found", met volledige bestanden: een afgekapt bestand zou een kapotte test op een branch zetten.
func (s *AdversaryService) Propose(ctx context.Context, root, path string) (AdversaryProposal, error) {
	state, err := s.State(ctx, root, path)
	if err != nil {
		return AdversaryProposal{}, err
	}
	switch {
	case state.Phase != AdversaryFinished || state.Result == nil:
		return AdversaryProposal{}, invalidArgument("the adversary has no result yet")
	case state.Result.Verdict != VerdictFound:
		return AdversaryProposal{}, invalidArgument("only a test that was shown to fail on the branch can be proposed")
	case state.Proposal != "":
		return AdversaryProposal{}, invalidArgument("this test already has a proposal branch: " + state.Proposal)
	case state.Head == "":
		return AdversaryProposal{}, invalidArgument("the commit the test belongs to is unknown")
	}

	files := map[string][]byte{}
	for _, file := range state.Result.Files {
		if file.Truncated {
			return AdversaryProposal{}, invalidArgument(file.Path + " is too long to be kept in full, so it cannot be committed")
		}
		if !isTestSupport(file.Path) {
			return AdversaryProposal{}, invalidArgument(file.Path + " is not a test file")
		}
		files[file.Path] = []byte(file.Content)
	}

	wt, err := s.worktrees.find(ctx, root, path)
	if err != nil {
		return AdversaryProposal{}, err
	}
	runner := s.workspace.git
	name, err := s.freeProposalName(ctx, root, wt.Branch)
	if err != nil {
		return AdversaryProposal{}, err
	}

	commit, err := runner.CommitWithFiles(ctx, root, state.Head, files, proposalMessage(wt.Branch, state.Result))
	if err != nil {
		return AdversaryProposal{}, toError(err)
	}
	if _, err := runner.Run(ctx, root, "branch", "--no-track", "--", name, commit); err != nil {
		return AdversaryProposal{}, toError(err)
	}

	s.rememberProposal(ctx, root, path, wt.Branch, name)

	return AdversaryProposal{Branch: name, Commit: commit}, nil
}

// freeProposalName is de eerste naam adversary/<naam>, adversary/<naam>-2, ... die als lokale branch nog niet bestaat.
func (s *AdversaryService) freeProposalName(ctx context.Context, root, branch string) (string, error) {
	branches, err := s.workspace.git.Branches(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	taken := map[string]bool{}
	for _, b := range branches {
		taken[b.Name] = true
	}

	base := proposalPrefix + strings.TrimPrefix(branch, agentBranchPrefix)
	for i := 1; i <= maxProposalAttempts; i++ {
		name := base
		if i > 1 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		if !taken[name] {
			return name, nil
		}
	}

	return "", invalidArgument("there are too many proposal branches for " + branch + "; delete some first")
}

// rememberProposal zet de naam van de voorstel-branch bij de ronde in het geheugen en bij de bewaarde uitkomst.
func (s *AdversaryService) rememberProposal(ctx context.Context, root, path, branch, name string) {
	s.mu.Lock()
	run := s.byTarget[pathKey(path)]
	if run != nil {
		run.proposal = name
	}
	s.mu.Unlock()

	file, err := resultsPath(ctx, s.workspace, root, "adversary")
	if err != nil {
		return
	}
	var value savedAdversary
	if _, found := loadResult(file, adversaryKey(branch), &value); !found {
		return
	}
	value.Proposal = name
	if err := saveResult(file, adversaryKey(branch), value); err != nil {
		slog.Warn("tegenspeler: voorstel-branch niet bewaard", "branch", branch, "error", err)
	}
}

// proposalMessage is het commitbericht van een voorstel: wat het is, voor welke branch, en hoe de app het controleerde. Geen tekst
// van de tegenspeler zelf: wat hij meldde, staat in het dossier.
func proposalMessage(branch string, result *AdversaryResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "test: proposal by the adversary reviewer for %s\n\n", branch)
	b.WriteString("Added by Git Client MX after an adversary round: a test that failed on the branch and passed on its base.\n")
	if result.Check != nil && result.Check.Command != "" {
		fmt.Fprintf(&b, "Checked with: %s\n", literalLine(result.Check.Command, 300))
	}
	b.WriteString("\nFiles:\n")
	for _, file := range result.Files {
		fmt.Fprintf(&b, "- %s\n", literalLine(file.Path, 300))
	}

	return b.String()
}

// currentOf zegt of de agent-branch van de worktree op path nog op commit head staat.
func (s *AdversaryService) currentOf(ctx context.Context, root, path, head string) bool {
	wt, err := s.worktrees.find(ctx, root, path)

	return err == nil && head != "" && wt.Head == head
}
