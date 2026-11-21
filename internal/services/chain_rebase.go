package services

import "context"

// Rebase onto voor een agent-keten (roadmap 44): agent B bouwt voort op agent A (zie agent_chains.go). Landt A op een manier
// waarbij zijn commits niet in de geschiedenis van de basis komen (een squash- of rebase-merge op de forge), dan blijft B voor
// altijd geblokkeerd met parent_not_merged. Rebase onto speelt alleen de eigen commits van B opnieuw af op de basis
// (`git rebase --onto <basis> <oude basis van B> B`, in de worktree van B) en wist daarna de koppeling met A.
//
// DIT BESTAND IS EEN STUB: de typen en de handtekeningen zijn het contract tussen Go en de frontend en veranderen niet; de
// methoden geven nog CodeUnsupported.

// ChainRebaseCommit is een eigen commit van de agent die opnieuw wordt afgespeeld.
type ChainRebaseCommit struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	// Pushed betekent dat de commit al op een remote branch staat: opnieuw afspelen herschrijft hem.
	Pushed bool `json:"pushed"`
}

// ChainRebasePlan is wat Rebase onto zal doen.
type ChainRebasePlan struct {
	// Branch is de agent-branch, Parent de branch waarop hij voortbouwde, en Base de branch waarop hij wordt afgespeeld: de
	// branch van de hoofdwerkmap van de repository.
	Branch string `json:"branch"`
	Parent string `json:"parent"`
	Base   string `json:"base"`
	// Head is de top van Branch; hoort terug te komen in ChainRebase: is de branch intussen verschoven, dan weigert de app.
	Head string `json:"head"`
	// Commits zijn de eigen commits van Branch die worden afgespeeld, de oudste eerst (niet die van Parent).
	Commits []ChainRebaseCommit `json:"commits"`
	// Blockers zijn de redenen waarom het nu niet kan, voor de gebruiker; leeg betekent dat het kan.
	Blockers []string `json:"blockers"`
}

// ChainRebasePlan zegt wat Rebase onto voor de agent-worktree op path zou doen en of het nu kan. De worktree moet een branch
// hebben waarvan de app weet op welke agent-branch hij voortbouwt.
func (s *WorktreeService) ChainRebasePlan(ctx context.Context, root, path string) (ChainRebasePlan, error) {
	_, _, _, _ = s, ctx, root, path

	return ChainRebasePlan{}, &Error{Code: CodeUnsupported, Detail: "rebase onto is not implemented yet"}
}

// ChainRebase speelt de eigen commits van de agent-branch in de worktree op path opnieuw af op de basis en wist de
// koppeling met de ouder. head is Head uit ChainRebasePlan. Zijn er gepushte commits bij, dan herschrijft dit ze, en dat mag
// alleen met allowPushed. Stopt git voor een conflict, dan is de fout conflict en loopt de rebase nog in de worktree van de
// agent; de koppeling blijft dan staan tot hij af is.
func (s *WorktreeService) ChainRebase(ctx context.Context, root, path, head string, allowPushed bool) error {
	_, _, _, _, _, _ = s, ctx, root, path, head, allowPushed

	return &Error{Code: CodeUnsupported, Detail: "rebase onto is not implemented yet"}
}
