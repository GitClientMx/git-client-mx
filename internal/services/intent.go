package services

import (
	"context"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// De vraag achter een commit van een agent (ROADMAP 18). De agent geeft na het committen via MCP
// (record_intent) op welke vraag hij werkte; de app bewaart dat als git note bij de commit
// (git.IntentNotes). Blame en History tonen het bij de regels en commits van die agent.

const (
	// MaxIntentRequest is hoe lang de vraag mag zijn, in tekens.
	MaxIntentRequest = 500
	// MaxIntentApproach is hoe lang de uitleg van de aanpak mag zijn, in tekens.
	MaxIntentApproach = 2000
)

// RecordedIntent zegt bij welke commit de vraag nu staat.
type RecordedIntent struct {
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	// Worktree is de worktree van de agent.
	Worktree string `json:"worktree"`
}

// RecordIntent bewaart bij een commit op welke vraag de agent hem schreef: request is de vraag van
// de gebruiker, approach (mag leeg) hoe de agent het aanpakte. path ligt in de worktree van de
// agent, zoals bij Report; commit is een hash, of leeg voor de HEAD van die worktree. Heeft de
// commit al een vraag, dan komt deze eronder.
//
// Alleen een eigen commit die nog niet gemerged is: hij zit in de HEAD van de worktree en niet in
// de HEAD van de hoofdmap. Zo kan een agent geen tekst hangen aan commits van de gebruiker of van
// andere agents, die Blame later aan volgende agents laat zien (#143). Geheimen gaan eruit, zoals
// bij reply_to_comment.
func (r *AgentReporter) RecordIntent(ctx context.Context, path, commit, request, approach string) (RecordedIntent, error) {
	request, approach = cleanIntent(redact.Secrets(request)), cleanIntent(redact.Secrets(approach))
	if err := validIntent(request, approach); err != nil {
		return RecordedIntent{}, err
	}
	if path == "" || !filepath.IsAbs(path) {
		return RecordedIntent{}, invalidArgument("worktree must be an absolute path")
	}

	root, worktree := r.workspace.worktreeOf(ctx, path)
	if root == "" {
		return RecordedIntent{}, invalidArgument("not a worktree of a repository that is open in Git Client MX: " + textutil.Clip(path, 200))
	}

	commit = strings.TrimSpace(commit)
	if commit == "" {
		head, err := r.workspace.git.Head(ctx, worktree)
		if err != nil {
			return RecordedIntent{}, toError(err)
		}
		if head.Commit == "" {
			return RecordedIntent{}, invalidArgument("the worktree has no commits yet: commit first")
		}
		commit = head.Commit
	}
	if !git.ValidHash(commit) {
		return RecordedIntent{}, invalidArgument("commit must be a commit hash")
	}

	details, err := r.workspace.git.CommitDetails(ctx, worktree, commit)
	if err != nil {
		return RecordedIntent{}, &Error{Code: CodeNotFound, Detail: "commit " + commit}
	}
	if err := r.ownUnmerged(ctx, root, worktree, details.Hash); err != nil {
		return RecordedIntent{}, err
	}

	text := "Request: " + request
	if approach != "" {
		text += "\nApproach: " + approach
	}
	if err := r.workspace.git.AppendNote(ctx, root, git.IntentNotes, details.Hash, text); err != nil {
		return RecordedIntent{}, toError(err)
	}

	return RecordedIntent{Commit: details.Hash, Subject: details.Subject, Worktree: worktree}, nil
}

// ownUnmerged geeft een fout als commit niet in de HEAD van worktree zit, of al in de HEAD van de
// hoofdmap in root: dan is hij niet van deze agent, of al gemerged.
func (r *AgentReporter) ownUnmerged(ctx context.Context, root, worktree, commit string) error {
	own, err := r.workspace.git.IsAncestor(ctx, worktree, commit, "HEAD")
	if err != nil {
		return toError(err)
	}
	if !own {
		return invalidArgument("commit " + git.ShortHash(commit) + " is not on the branch of your worktree: record_intent is for your own commits")
	}

	main, err := r.workspace.git.Head(ctx, root)
	if err != nil {
		return toError(err)
	}
	if main.Commit == "" {
		return nil
	}
	merged, err := r.workspace.git.IsAncestor(ctx, root, commit, main.Commit)
	if err != nil {
		return toError(err)
	}
	if merged {
		return invalidArgument("commit " + git.ShortHash(commit) + " is already merged: record_intent is for your commits that are not merged yet")
	}

	return nil
}

// cleanIntent haalt witruimte rondom weg en maakt van \r\n een \n.
func cleanIntent(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

// validIntent controleert een vraag en aanpak: de vraag is er, allebei niet te lang, en geen
// stuurtekens behalve regeleinden en tabs.
func validIntent(request, approach string) error {
	if request == "" {
		return invalidArgument("request is required: the question of the user that this commit answers")
	}
	if utf8.RuneCountInString(request) > MaxIntentRequest {
		return invalidArgument("request is longer than 500 characters")
	}
	if utf8.RuneCountInString(approach) > MaxIntentApproach {
		return invalidArgument("approach is longer than 2000 characters")
	}
	control := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }
	if strings.ContainsFunc(request, control) || strings.ContainsFunc(approach, control) {
		return invalidArgument("request and approach cannot contain control characters")
	}

	return nil
}

// intents leest de vragen van commits; zonder vraag ontbreekt een commit. Een fout betekent geen
// vragen: wat de app verder toont, hoort niet stuk te gaan door een note.
func (w *Workspace) intents(ctx context.Context, root string, commits []string) map[string]string {
	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		if commit != git.UncommittedHash && git.ValidHash(commit) {
			hashes = append(hashes, commit)
		}
	}
	if len(hashes) == 0 {
		return map[string]string{}
	}

	notes, err := w.git.Notes(ctx, root, git.IntentNotes, hashes)
	if err != nil {
		return map[string]string{}
	}

	return notes
}
