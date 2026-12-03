package services

import (
	"context"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/git"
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
func (r *AgentReporter) RecordIntent(ctx context.Context, path, commit, request, approach string) (RecordedIntent, error) {
	request, approach = cleanIntent(request), cleanIntent(approach)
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

	text := "Request: " + request
	if approach != "" {
		text += "\nApproach: " + approach
	}
	if err := r.workspace.git.AppendNote(ctx, root, git.IntentNotes, details.Hash, text); err != nil {
		return RecordedIntent{}, toError(err)
	}

	return RecordedIntent{Commit: details.Hash, Subject: details.Subject, Worktree: worktree}, nil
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
