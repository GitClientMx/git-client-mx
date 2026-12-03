package services

import (
	"context"
	"slices"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// De intentie boven een conflict (roadmap 88): per kant van het conflict wat die kant wilde. Een
// conflict toont anders alleen twee stukken tekst, en wie het oplost moet raden waarom ze zo zijn.
//
// Per kant de eerste die iets oplevert, nooit een verzonnen tekst:
//  1. de intent-notes (record_intent) van de commits van die kant die het bestand raakten: de vraag
//     en de aanpak;
//  2. anders de opdracht van de agent: die van de agent-groep (Best-of-N) waar de kant een poging van is, en anders
//     die uit de promptbibliotheek (roadmap 63) voor de branch van een losse agent;
//  3. anders het commitbericht (de onderwerpregel);
//  4. anders niets.
//
// Bij een rebase staan de notes op de originele commits, niet op de commits die de rebase al opnieuw heeft gemaakt: die
// hebben een nieuwe hash. Voor "ons" zoekt de app daarom de originele commit erbij (git.Runner.RewrittenCommits) en leest
// de note daarvan.

const (
	// IntentFromNote is de vraag en aanpak uit een note van record_intent.
	IntentFromNote = "note"
	// IntentFromTask is de opdracht waarmee de agent van die branch begon.
	IntentFromTask = "task"
	// IntentFromMessage is de onderwerpregel van een commit.
	IntentFromMessage = "message"

	// maxSideIntents is hoeveel regels per kant; wat er meer is, telt de kant als More.
	maxSideIntents = 3
	// maxIntentCommits is hoeveel commits per kant we bekijken.
	maxIntentCommits = 10
)

// ConflictIntent is één regel intentie bij een kant van een conflict.
type ConflictIntent struct {
	// Source is IntentFromNote, IntentFromTask of IntentFromMessage.
	Source string `json:"source"`
	// Text is de vraag, de opdracht of de onderwerpregel.
	Text string `json:"text"`
	// Approach is de aanpak van de agent; alleen bij een note, en dan mag hij leeg zijn.
	Approach string `json:"approach"`
	// Commit is de korte hash van de commit waar het vandaan komt; leeg bij een opdracht.
	Commit string `json:"commit"`
}

// SideIntents zijn de intenties van één kant.
type SideIntents struct {
	Entries []ConflictIntent `json:"entries"`
	// More is hoeveel regels er nog meer waren dan Entries toont.
	More int `json:"more"`
}

// ConflictIntents zijn de intenties van beide kanten van de conflicten in één bestand. Een kant
// zonder iets heeft geen Entries.
type ConflictIntents struct {
	Ours   SideIntents `json:"ours"`
	Theirs SideIntents `json:"theirs"`
}

// KeepConflictGroupsIn laat conflicts de opdrachten van agent-groepen (Best-of-N) in groups
// opzoeken, zoals de instellingen van de app; zonder zijn er geen opdrachten. Een functie en geen
// methode: Wails maakt van elke methode van een service een binding voor de frontend.
func KeepConflictGroupsIn(conflicts *ConflictService, groups AgentGroups) {
	conflicts.groups = groups
}

// PromptRecordLookup zoekt de opdrachten van de promptbibliotheek op; de instellingen van de app zijn er een.
type PromptRecordLookup interface {
	PromptRecords(repository string) ([]settings.PromptRecord, error)
}

// KeepConflictPromptsIn laat conflicts de opdracht van een losse agent opzoeken in de promptbibliotheek in prompts
// (roadmap 63, die de opdracht per branch bewaart); zonder is er alleen de opdracht van een agent-groep. Een functie en
// geen methode: Wails maakt van elke methode van een service een binding voor de frontend.
func KeepConflictPromptsIn(conflicts *ConflictService, prompts PromptRecordLookup) {
	conflicts.prompts = prompts
}

// Intents geeft per kant van de conflicten in path wat die kant wilde. Zonder bewerking die
// halverwege stopte (bijvoorbeeld na `git stash pop`) is alleen "ons" bekend. Lukt het opzoeken
// niet, dan is er geen intentie: de merge-editor werkt dan zoals zonder.
func (s *ConflictService) Intents(ctx context.Context, root, path string) (ConflictIntents, error) {
	if _, err := s.stages(ctx, root, path); err != nil {
		return ConflictIntents{}, err
	}

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return ConflictIntents{}, toError(err)
	}
	op, err := s.workspace.operation(ctx, root)
	if err != nil {
		return ConflictIntents{}, toError(err)
	}

	oursCommit, theirsCommit := head.Commit, ""
	if git.ValidHash(op.Incoming) && op.Kind != git.OperationBisect {
		theirsCommit = op.Incoming
	}

	// Bij een merge de commits sinds het afsplitspunt die dit bestand raakten; bij een rebase voor "ons" dezelfde
	// soort lijst sinds het afsplitspunt van de branch, en voor "hun" de commit die wordt toegepast; bij de rest
	// (cherry-pick, revert, geen bewerking) alleen de commit zelf: de ene die wordt toegepast, en HEAD.
	oursCommits, theirsCommits := s.sideCommits(ctx, root, path, op, oursCommit, theirsCommit)

	// Bij een rebase hebben de commits die al opnieuw zijn gemaakt een nieuwe hash; hun note staat op het origineel.
	var origins map[string]string
	if op.Kind == git.OperationRebase {
		origins = runner.RewrittenCommits(ctx, root)
	}

	hashes := make([]string, 0, 2*(len(oursCommits)+len(theirsCommits)))
	for _, commit := range slices.Concat(oursCommits, theirsCommits) {
		hashes = append(hashes, commit.Hash)
		if original, ok := origins[commit.Hash]; ok {
			hashes = append(hashes, original)
		}
	}
	notes := s.workspace.intents(ctx, root, hashes)
	if notes == nil {
		notes = map[string]string{}
	}
	for rewritten, original := range origins {
		if _, has := notes[rewritten]; !has {
			if note, ok := notes[original]; ok {
				notes[rewritten] = note
			}
		}
	}

	oursBranch, theirsBranch := head.Branch, ""
	switch op.Kind {
	case git.OperationMerge:
		theirsBranch, _ = runner.RefNameFor(ctx, root, theirsCommit)
	case git.OperationRebase:
		theirsBranch, oursBranch = op.HeadName, ""
	}

	return ConflictIntents{
		Ours:   sideIntents(oursCommits, notes, s.agentTask(ctx, root, oursBranch)),
		Theirs: sideIntents(theirsCommits, notes, s.agentTask(ctx, root, theirsBranch)),
	}, nil
}

// sideCommits geeft de commits waarvan de intenties bij "ons" en "hun" horen, de nieuwste eerst.
func (s *ConflictService) sideCommits(ctx context.Context, root, path string, op git.Operation, ours, theirs string) (oursCommits, theirsCommits []git.Commit) {
	runner := s.workspace.git

	switch {
	case op.Kind == git.OperationMerge && git.ValidHash(ours) && theirs != "":
		if base, _ := runner.MergeBase(ctx, root, ours, theirs); base != "" {
			oursCommits, _ = runner.CommitsTouching(ctx, root, ours, base, path, maxIntentCommits)
			theirsCommits, _ = runner.CommitsTouching(ctx, root, theirs, base, path, maxIntentCommits)

			return oursCommits, theirsCommits
		}
	case op.Kind == git.OperationRebase && git.ValidHash(ours) && git.ValidHash(op.Onto) && git.ValidHash(op.OrigHead):
		// "Ons" is de basis waarop wordt opgebouwd, plus wat de rebase al opnieuw maakte: alles sinds het afsplitspunt
		// van de branch. "Hun" is de ene commit die nu wordt toegepast.
		if base, _ := runner.MergeBase(ctx, root, op.Onto, op.OrigHead); base != "" {
			if commits, _ := runner.CommitsTouching(ctx, root, ours, base, path, maxIntentCommits); len(commits) > 0 {
				return commits, s.singleCommit(ctx, root, theirs)
			}
		}
	}

	return s.singleCommit(ctx, root, ours), s.singleCommit(ctx, root, theirs)
}

// singleCommit geeft de commit met hash als lijst van één, of niets als die er niet is.
func (s *ConflictService) singleCommit(ctx context.Context, root, hash string) []git.Commit {
	if !git.ValidHash(hash) || hash == git.UncommittedHash {
		return nil
	}
	commit, err := s.workspace.git.CommitDetails(ctx, root, hash)
	if err != nil {
		return nil
	}

	return []git.Commit{commit}
}

// agentTask is de opdracht van de agent van branch: die van de agent-groep waar de branch een poging van is, en anders
// de opdracht uit de promptbibliotheek voor een losse agent. Leeg als er geen is.
func (s *ConflictService) agentTask(ctx context.Context, root, branch string) string {
	if (s.groups == nil && s.prompts == nil) || branch == "" {
		return ""
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil || len(worktrees) == 0 {
		return ""
	}
	main := worktrees[0].Path

	if s.groups != nil {
		if groups, err := s.groups.AgentGroups(main); err == nil {
			for _, group := range groups {
				if slices.Contains(group.Branches, branch) {
					if task := strings.TrimSpace(group.Task); task != "" {
						return task
					}
				}
			}
		}
	}

	return s.libraryTask(main, branch)
}

// libraryTask is de nieuwste opdracht die de promptbibliotheek voor branch bewaarde; leeg als er geen is. De bibliotheek
// bewaart de opdracht van elke agent-branch die New agent of de taakrij maakte, en de opdracht is al door redact gegaan.
func (s *ConflictService) libraryTask(main, branch string) string {
	if s.prompts == nil {
		return ""
	}
	records, err := s.prompts.PromptRecords(main)
	if err != nil {
		return ""
	}

	// De lijst loopt van oud naar nieuw: een branch die opnieuw is gemaakt, telt met zijn laatste opdracht.
	for _, record := range slices.Backward(records) {
		if record.Branch == branch {
			if task := strings.TrimSpace(record.Task); task != "" {
				return task
			}
		}
	}

	return ""
}

// sideIntents kiest wat bij één kant staat: de notes, anders de opdracht, anders de onderwerpen.
// commits zijn de nieuwste eerst.
func sideIntents(commits []git.Commit, notes map[string]string, task string) SideIntents {
	var entries []ConflictIntent
	for _, commit := range commits {
		for _, in := range parseIntents(notes[commit.Hash]) {
			if slices.ContainsFunc(entries, func(e ConflictIntent) bool { return e.Text == in.request && e.Approach == in.approach }) {
				continue
			}
			entries = append(entries, ConflictIntent{Source: IntentFromNote, Text: in.request, Approach: in.approach, Commit: git.ShortHash(commit.Hash)})
		}
	}

	if len(entries) == 0 && task != "" {
		entries = []ConflictIntent{{Source: IntentFromTask, Text: task}}
	}

	if len(entries) == 0 {
		for _, commit := range commits {
			if subject := strings.TrimSpace(commit.Subject); subject != "" {
				entries = append(entries, ConflictIntent{Source: IntentFromMessage, Text: subject, Commit: git.ShortHash(commit.Hash)})
			}
		}
	}

	side := SideIntents{Entries: []ConflictIntent{}}
	if len(entries) > maxSideIntents {
		side.More = len(entries) - maxSideIntents
		entries = entries[:maxSideIntents]
	}
	side.Entries = append(side.Entries, entries...)

	return side
}
