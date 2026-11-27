package forge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Een pull of merge request mergen vanuit de app (H1, deel 1). Elke forge kent eigen manieren om te mergen en laat de
// eigenaar van de repository kiezen welke mogen: MergeChoices zegt welke de forge toestaat, zodat de app alleen die
// aanbiedt. Mergen is niet terug te draaien: de aanroeper vraagt eerst om een bevestiging.

// MergeMethod is hoe de commits van een request in de basis komen.
type MergeMethod string

// De manieren om te mergen.
const (
	// MergeCommit maakt een merge-commit.
	MergeCommit MergeMethod = "merge"
	// MergeSquash maakt van alle commits één commit.
	MergeSquash MergeMethod = "squash"
	// MergeRebase zet de commits een voor een achter de basis, zonder merge-commit.
	MergeRebase MergeMethod = "rebase"
)

// MergeChoices zegt hoe de forge deze repository laat mergen.
type MergeChoices struct {
	// Methods zijn de toegestane manieren, in de volgorde merge, squash, rebase.
	Methods []MergeMethod
	// Default is de manier die de forge zelf voorstelt; leeg als hij dat niet zegt.
	Default MergeMethod
	// Note is wat de gebruiker moet weten als de forge iets anders doet dan hij verwacht, zoals GitLab dat de projectinstelling
	// de manier bepaalt. Leeg als er niets te zeggen is.
	Note string
}

// MergeOptions is wat de gebruiker koos.
type MergeOptions struct {
	Method MergeMethod
	// Title en Message zijn de kop en tekst van de merge-commit (of squash-commit); leeg laat de forge kiezen.
	Title   string
	Message string
	// ExpectedSHA is de tip van de bronbranch zoals de gebruiker hem zag. Is hij intussen verschoven, dan weigert de forge: de
	// gebruiker keurde andere code goed dan er nu staat. Leeg slaat de controle over.
	ExpectedSHA string
}

// MergeResult is wat de forge antwoordde.
type MergeResult struct {
	// Merged: de request is nu gemerged. Onwaar als de forge het aannam maar niet meteen deed (GitLab, wacht op de pipeline).
	Merged bool
	// SHA is de commit die in de basis kwam, als de forge hem geeft.
	SHA string
}

// RequestMerger is een Adapter die ook een request kan mergen. Een forge die dat niet kan, levert hem niet.
type RequestMerger interface {
	Adapter
	// MergeChoices leest welke manieren van mergen de repository toestaat.
	MergeChoices(ctx context.Context) (MergeChoices, error)
	// MergePullRequest merget request number. ErrNoAccess zonder token, en RejectedError met de melding van de forge als die
	// weigert (een beschermde branch, een verplichte review, checks die niet slagen, een conflict). Status 403 betekent dat
	// het token dit niet mag.
	MergePullRequest(ctx context.Context, number int, options MergeOptions) (MergeResult, error)
}

// BranchRemover is een Adapter die ook een branch op de forge kan weghalen, zoals de bronbranch van een gemerged request.
type BranchRemover interface {
	Adapter
	// DeleteRemoteBranch haalt branch weg bij de forge. Een branch die er niet (meer) is, is geen fout.
	DeleteRemoteBranch(ctx context.Context, branch string) error
}

// orderedMethods zet de toegestane manieren in vaste volgorde.
func orderedMethods(merge, squash, rebase bool) []MergeMethod {
	var methods []MergeMethod
	if merge {
		methods = append(methods, MergeCommit)
	}
	if squash {
		methods = append(methods, MergeSquash)
	}
	if rebase {
		methods = append(methods, MergeRebase)
	}

	return methods
}

// allowed zegt of een veld dat de forge niet meegaf (nil: hij toont het alleen aan wie schrijfrechten heeft) toch mag: de
// forge beslist dan zelf bij het mergen.
func allowed(flag *bool) bool {
	return flag == nil || *flag
}

// MergeChoices leest de toegestane manieren op GitHub: de repository zet ze per manier aan of uit.
func (g *GitHubAdapter) MergeChoices(ctx context.Context) (MergeChoices, error) {
	var repo struct {
		Merge  *bool `json:"allow_merge_commit"`
		Squash *bool `json:"allow_squash_merge"`
		Rebase *bool `json:"allow_rebase_merge"`
	}
	if err := g.Client.getJSON(ctx, fmt.Sprintf("%s/repos/%s/%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo)), githubHeader, &repo); err != nil {
		return MergeChoices{}, err
	}

	return MergeChoices{Methods: orderedMethods(allowed(repo.Merge), allowed(repo.Squash), allowed(repo.Rebase))}, nil
}

// MergePullRequest merget een pull request op GitHub. Een beschermde branch of een verplichte review geeft 405; een tip die
// verschoof 409.
func (g *GitHubAdapter) MergePullRequest(ctx context.Context, number int, options MergeOptions) (MergeResult, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/merge", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), number)
	body := map[string]any{"merge_method": string(options.Method)}
	if options.Title != "" {
		body["commit_title"] = options.Title
	}
	if options.Message != "" {
		body["commit_message"] = options.Message
	}
	if options.ExpectedSHA != "" {
		body["sha"] = options.ExpectedSHA
	}

	var reply struct {
		Merged bool   `json:"merged"`
		SHA    string `json:"sha"`
	}
	if err := g.Client.sendAction(ctx, http.MethodPut, target, githubHeader, body, &reply); err != nil {
		return MergeResult{}, err
	}

	return MergeResult{Merged: reply.Merged, SHA: reply.SHA}, nil
}

// DeleteRemoteBranch haalt een branch weg op GitHub.
func (g *GitHubAdapter) DeleteRemoteBranch(ctx context.Context, branch string) error {
	target := fmt.Sprintf("%s/repos/%s/%s/git/refs/heads/%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), escapeRefPath(branch))

	return ignoreMissing(g.Client.sendAction(ctx, http.MethodDelete, target, githubHeader, nil, nil))
}

// MergeChoices leest de toegestane manieren op Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) MergeChoices(ctx context.Context) (MergeChoices, error) {
	var repo struct {
		Merge          *bool  `json:"allow_merge_commits"`
		Squash         *bool  `json:"allow_squash_merge"`
		Rebase         *bool  `json:"allow_rebase"`
		RebaseExplicit *bool  `json:"allow_rebase_explicit"`
		DefaultStyle   string `json:"default_merge_style"`
	}
	if err := f.Client.getJSON(ctx, fmt.Sprintf("%s/repos/%s/%s", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo)), nil, &repo); err != nil {
		return MergeChoices{}, err
	}

	choices := MergeChoices{Methods: orderedMethods(allowed(repo.Merge), allowed(repo.Squash), allowed(repo.Rebase) || allowed(repo.RebaseExplicit))}
	switch repo.DefaultStyle {
	case "merge":
		choices.Default = MergeCommit
	case "squash":
		choices.Default = MergeSquash
	case "rebase", "rebase-merge":
		choices.Default = MergeRebase
	}
	if !slices.Contains(choices.Methods, choices.Default) {
		choices.Default = ""
	}

	return choices, nil
}

// MergePullRequest merget een pull request op Forgejo of Gitea. De API geeft bij succes een leeg antwoord.
func (f *ForgejoAdapter) MergePullRequest(ctx context.Context, number int, options MergeOptions) (MergeResult, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/merge", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), number)
	style := string(options.Method)
	if options.Method == MergeRebase {
		style = "rebase"
	}
	body := map[string]any{"Do": style}
	if options.Title != "" {
		body["MergeTitleField"] = options.Title
	}
	if options.Message != "" {
		body["MergeMessageField"] = options.Message
	}
	if options.ExpectedSHA != "" {
		body["head_commit_id"] = options.ExpectedSHA
	}

	var ignore map[string]any
	if err := f.Client.sendAction(ctx, http.MethodPost, target, nil, body, &ignore); err != nil {
		return MergeResult{}, err
	}

	return MergeResult{Merged: true}, nil
}

// DeleteRemoteBranch haalt een branch weg op Forgejo, Gitea of Codeberg.
func (f *ForgejoAdapter) DeleteRemoteBranch(ctx context.Context, branch string) error {
	target := fmt.Sprintf("%s/repos/%s/%s/branches/%s", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), escapeRefPath(branch))

	return ignoreMissing(f.Client.sendAction(ctx, http.MethodDelete, target, nil, nil, nil))
}

// MergeChoices leest de toegestane manieren op GitLab. GitLab kent geen keuze per merge: de instelling van het project
// bepaalt of er een merge-commit komt, of er herbaseerd wordt of dat het een fast-forward is. De app kan alleen squash erbij
// vragen, en alleen als het project dat toestaat.
func (g *GitLabAdapter) MergeChoices(ctx context.Context) (MergeChoices, error) {
	var project struct {
		MergeMethod string `json:"merge_method"`
		SquashOpt   string `json:"squash_option"`
	}
	if err := g.Client.getJSON(ctx, fmt.Sprintf("%s/projects/%s", g.API, url.PathEscape(g.Project)), nil, &project); err != nil {
		return MergeChoices{}, err
	}

	var choices MergeChoices
	switch project.SquashOpt {
	case "always":
		choices.Methods = []MergeMethod{MergeSquash}
		choices.Note = "This project always squashes."
	case "never":
		choices.Methods = []MergeMethod{MergeCommit}
	default:
		choices.Methods = []MergeMethod{MergeCommit, MergeSquash}
	}

	switch project.MergeMethod {
	case "rebase_merge":
		choices.Note = joinNotes(choices.Note, "GitLab rebases first and then makes a merge commit: the project decides that, not this app.")
	case "ff":
		choices.Note = joinNotes(choices.Note, "GitLab only merges when the branch is already on top of the target (fast-forward): rebase it there first if it is not.")
	}
	if project.SquashOpt == "default_on" {
		choices.Default = MergeSquash
	}

	return choices, nil
}

func joinNotes(first, second string) string {
	if first == "" {
		return second
	}

	return first + " " + second
}

// MergePullRequest merget een merge request op GitLab. Rebase kan hier niet gekozen worden: zie MergeChoices.
func (g *GitLabAdapter) MergePullRequest(ctx context.Context, number int, options MergeOptions) (MergeResult, error) {
	target := fmt.Sprintf("%s/projects/%s/merge_requests/%d/merge", g.API, url.PathEscape(g.Project), number)
	body := map[string]any{"squash": options.Method == MergeSquash}
	if options.Message != "" {
		key := "merge_commit_message"
		if options.Method == MergeSquash {
			key = "squash_commit_message"
		}
		body[key] = options.Message
	}
	if options.ExpectedSHA != "" {
		body["sha"] = options.ExpectedSHA
	}

	var reply struct {
		State  string `json:"state"`
		SHA    string `json:"merge_commit_sha"`
		Squash string `json:"squash_commit_sha"`
	}
	if err := g.Client.sendAction(ctx, http.MethodPut, target, nil, body, &reply); err != nil {
		return MergeResult{}, err
	}

	sha := reply.SHA
	if sha == "" {
		sha = reply.Squash
	}

	return MergeResult{Merged: reply.State == "merged", SHA: sha}, nil
}

// DeleteRemoteBranch haalt een branch weg op GitLab.
func (g *GitLabAdapter) DeleteRemoteBranch(ctx context.Context, branch string) error {
	target := fmt.Sprintf("%s/projects/%s/repository/branches/%s", g.API, url.PathEscape(g.Project), url.PathEscape(branch))

	return ignoreMissing(g.Client.sendAction(ctx, http.MethodDelete, target, nil, nil, nil))
}

// escapeRefPath zet een branchnaam in een pad: de schuine strepen van "feature/x" blijven staan, de rest wordt geëscaped.
func escapeRefPath(name string) string {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}

	return strings.Join(parts, "/")
}

// ignoreMissing maakt van een 404 (de branch is er al niet meer) geen fout.
func ignoreMissing(err error) error {
	var rejected *RejectedError
	if errors.As(err, &rejected) && (rejected.Status == http.StatusNotFound || rejected.Status == http.StatusUnprocessableEntity) {
		return nil
	}

	return err
}
