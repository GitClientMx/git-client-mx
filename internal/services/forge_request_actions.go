package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/textutil"
)

// Een pull of merge request afhandelen op de forge (H1): mergen, reageren, goedkeuren, een reactie bij een regel. Alles wat
// iets op de forge verandert, gaat via een handeling hieronder; de frontend vraagt eerst om een bevestiging die zegt wat er
// gebeurt en waar (RequestWhere). Het token komt uit de kluis (ForgeService.target) en verlaat de app alleen richting de
// forge zelf.

// requestRight is welk recht een handeling van het token vraagt, zodat een weigering zegt wat er mist.
type requestRight int

const (
	// rightRequest: de request zelf veranderen (mergen, goedkeuren, een reactie bij een regel).
	rightRequest requestRight = iota
	// rightComment: een reactie onder de request, die bij GitHub en Forgejo een reactie op een issue is.
	rightComment
	// rightBranch: een branch weghalen.
	rightBranch
)

// neededRight zegt in woorden welk recht van het token een handeling vraagt, per forge.
func neededRight(kind forge.Kind, right requestRight) string {
	switch kind {
	case forge.GitHub:
		if right == rightBranch {
			return `the "Contents: Read and write" permission (fine-grained token) or the "repo" scope (classic token)`
		}

		return `the "Pull requests: Read and write" permission (fine-grained token) or the "repo" scope (classic token)`
	case forge.GitLab:
		return `the "api" scope, and at least the Developer role in the project`
	case forge.Forgejo:
		if right == rightComment {
			return `the "write:issue" scope`
		}

		return `the "write:repository" scope`
	case forge.Bitbucket:
		if right == rightBranch {
			return `the "write:repository:bitbucket" scope`
		}

		return `the "write:pullrequest:bitbucket" scope`
	case forge.Azure:
		return `the "Code: Read & write" scope`
	default:
		return "write access"
	}
}

// requestWhere is waar een handeling terechtkomt, voor de bevestiging: "codeberg.org/eigenaar/repo".
func requestWhere(target *ciTarget) string {
	remote, ok := forge.ParseRemote(target.url)
	if !ok {
		return ""
	}

	return remote.WebHost() + "/" + remote.Path
}

// actionError zet een fout van de forge bij een handeling om in een melding die zegt wat er aan de hand is: welk recht van
// het token mist (403 en een geweigerd token), of de reden van de forge bij een weigering (een beschermde branch, een
// verplichte review, checks die niet slagen). verb is wat de gebruiker wilde, in de onbepaalde wijs: "merge this pull request".
func actionError(err error, kind forge.Kind, verb string, right requestRight) error {
	var rejected *forge.RejectedError

	switch {
	case errors.Is(err, forge.ErrNoAccess):
		return &Error{Code: CodeForgeRejected, Detail: "The forge did not accept the token (it may have expired or been revoked). To " + verb + ", the token needs " + neededRight(kind, right) + "."}
	case errors.As(err, &rejected) && rejected.Status == 403:
		detail := "The token is not allowed to " + verb + ". It needs " + neededRight(kind, right) + ", and your account needs write access to the repository."
		if rejected.Message != "" {
			detail += " The forge says: " + rejected.Message
		}

		return &Error{Code: CodeForgeRejected, Detail: textutil.Clip(detail, 600)}
	case errors.As(err, &rejected):
		return &Error{Code: CodeForgeRejected, Detail: textutil.Clip(explainRefusal(rejected), 600)}
	default:
		return forgeRequestError(err)
	}
}

// explainRefusal zet voor de melding van de forge wat er in woorden aan de hand is, zodat "Method Not Allowed" niet het enige
// is wat de gebruiker leest. De melding zelf blijft altijd staan.
func explainRefusal(rejected *forge.RejectedError) string {
	message := strings.TrimSpace(rejected.Message)
	lower := strings.ToLower(message)

	var reason string
	switch {
	case strings.Contains(lower, "head branch was modified") || (rejected.Status == 409 && !strings.Contains(lower, "conflict")):
		reason = "The branch changed since you looked at it. Refresh the status and look again."
	case strings.Contains(lower, "protected"):
		reason = "Branch protection stops this."
	case strings.Contains(lower, "approv") || strings.Contains(lower, "review"):
		reason = "A required review is missing."
	case strings.Contains(lower, "status check") || strings.Contains(lower, "pipeline") || strings.Contains(lower, "check") || strings.Contains(lower, "build"):
		reason = "The checks are not green."
	case strings.Contains(lower, "conflict"):
		reason = "The branch has merge conflicts."
	case strings.Contains(lower, "draft") || strings.Contains(lower, "wip"):
		reason = "The request is still a draft."
	case rejected.Status == 405 || rejected.Status == 406:
		reason = "The forge will not do this now, and gave no clear reason: usually the checks have not passed, a review or approval is missing, or the branch is protected."
	}

	switch {
	case reason == "":
		return message
	case message == "":
		return reason
	default:
		return reason + " The forge says: " + message
	}
}

// requestAdapter geeft het deel van de adapter dat een handeling nodig heeft, na de controles die elke handeling deelt: er is een
// forge, hij kan het, en de app heeft een token.
func requestAdapter[T forge.Adapter](ctx context.Context, s *ForgeService, root string) (*ciTarget, T, error) {
	var zero T

	target := s.target(ctx, root)
	if target == nil {
		return nil, zero, &Error{Code: CodeForgeUnsupported}
	}

	adapter, ok := target.adapter.(T)
	if !ok {
		return nil, zero, &Error{Code: CodeForgeUnsupported}
	}

	if !target.hasToken {
		return nil, zero, &Error{Code: CodeForgeNoToken}
	}

	return target, adapter, nil
}

// MergeMethodInfo is een manier om te mergen, voor de keuze in de dialoog.
type MergeMethodInfo struct {
	// ID is "merge", "squash" of "rebase".
	ID string `json:"id"`
	// Label en Description zijn wat de gebruiker leest.
	Label       string `json:"label"`
	Description string `json:"description"`
}

// MergeOptionsInfo zegt hoe de forge achter de remote deze repository laat mergen.
type MergeOptionsInfo struct {
	// Supported: de forge kan de app laten mergen. Onwaar is geen fout.
	Supported bool `json:"supported"`
	// Name is "pull request" of "merge request"; Where is de repository op de forge, voor de bevestiging.
	Name  string `json:"name"`
	Where string `json:"where"`
	// HasToken: de app heeft een token voor de forge. Zonder kan er niet gemerged worden.
	HasToken bool `json:"hasToken"`
	// Methods zijn de manieren die de forge toestaat; Default is de voorkeur van de forge, of leeg. Note is wat de
	// gebruiker nog moet weten (bij GitLab beslist het project de manier).
	Methods []MergeMethodInfo `json:"methods"`
	Default string            `json:"default"`
	Note    string            `json:"note"`
}

// mergeMethodInfo geeft de tekst bij een manier van mergen.
var mergeMethodInfo = map[forge.MergeMethod]MergeMethodInfo{
	forge.MergeCommit: {ID: "merge", Label: "Merge commit", Description: "Keep all commits and add a merge commit."},
	forge.MergeSquash: {ID: "squash", Label: "Squash and merge", Description: "Combine all commits into one."},
	forge.MergeRebase: {ID: "rebase", Label: "Rebase and merge", Description: "Put the commits on top of the target, without a merge commit."},
}

// MergeOptions leest hoe de forge achter de remote van root laat mergen: welke manieren hij toestaat. Een forge die het niet
// kan, geeft Supported onwaar (geen fout). Alleen lezen.
func (s *ForgeService) MergeOptions(ctx context.Context, root string) (MergeOptionsInfo, error) {
	if err := s.workspace.require(root); err != nil {
		return MergeOptionsInfo{}, err
	}

	info := MergeOptionsInfo{Methods: []MergeMethodInfo{}}

	target := s.target(ctx, root)
	if target == nil {
		return info, nil
	}
	merger, ok := target.adapter.(forge.RequestMerger)
	if !ok {
		return info, nil
	}

	info.Supported, info.HasToken = true, target.hasToken
	info.Name, info.Where = forge.RequestName(target.kind), requestWhere(target)

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	choices, err := merger.MergeChoices(ctx)
	if err != nil {
		// Zonder te lezen wat er mag, biedt de app alle manieren aan en beslist de forge bij het mergen.
		choices = forge.MergeChoices{Methods: []forge.MergeMethod{forge.MergeCommit, forge.MergeSquash, forge.MergeRebase}}
		if target.kind == forge.GitLab {
			choices.Methods = choices.Methods[:2]
		}
	}

	for _, method := range choices.Methods {
		info.Methods = append(info.Methods, mergeMethodInfo[method])
	}
	info.Default, info.Note = string(choices.Default), choices.Note

	return info, nil
}

// MergeOutcome is wat het mergen opleverde.
type MergeOutcome struct {
	// Merged: de request is nu gemerged. Onwaar als de forge het aannam maar wacht (GitLab, tot de pipeline slaagt).
	Merged bool   `json:"merged"`
	SHA    string `json:"sha"`
	// Name is "pull request" of "merge request".
	Name string `json:"name"`
}

// MergeRequest merget request number met method ("merge", "squash" of "rebase"), op de forge achter de remote van root.
// expectedSHA is de tip van de branch zoals de gebruiker hem zag: is hij verschoven, dan weigert de forge. De frontend vraagt
// eerst om een bevestiging. Een manier die de forge niet toestaat is een ongeldig argument; een weigering van de forge komt
// terug met zijn reden (CodeForgeRejected, Detail), een token zonder recht met het recht dat mist.
func (s *ForgeService) MergeRequest(ctx context.Context, root string, number int, method, expectedSHA string) (MergeOutcome, error) {
	if err := s.workspace.require(root); err != nil {
		return MergeOutcome{}, err
	}

	picked := forge.MergeMethod(method)
	switch {
	case number < 1 || number > maxIssueNumber:
		return MergeOutcome{}, invalidArgument("a request number is a positive number")
	case !slices.Contains([]forge.MergeMethod{forge.MergeCommit, forge.MergeSquash, forge.MergeRebase}, picked):
		return MergeOutcome{}, invalidArgument(`the method is "merge", "squash" or "rebase"`)
	case len(expectedSHA) > 64 || strings.ContainsAny(expectedSHA, " \t\r\n"):
		return MergeOutcome{}, invalidArgument("not a valid commit")
	}

	target, merger, err := requestAdapter[forge.RequestMerger](ctx, s, root)
	if err != nil {
		return MergeOutcome{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	if choices, err := merger.MergeChoices(ctx); err == nil && !slices.Contains(choices.Methods, picked) {
		return MergeOutcome{}, invalidArgument("this repository does not allow merging that way: " + method)
	}

	result, err := merger.MergePullRequest(ctx, number, forge.MergeOptions{Method: picked, ExpectedSHA: expectedSHA})
	if err != nil {
		return MergeOutcome{}, actionError(err, target.kind, "merge this "+forge.RequestName(target.kind), rightRequest)
	}
	s.activityChanged(root, target.url)

	return MergeOutcome{Merged: result.Merged, SHA: result.SHA, Name: forge.RequestName(target.kind)}, nil
}

// DeleteRequestBranch haalt de bronbranch van de gemergede request van branch weg op de forge: het aanbod na het mergen. Het
// werkt alleen voor een request die gemerged is; een andere branch is een ongeldig argument, zodat dit nooit de basis of een
// branch met open werk wegneemt. De lokale branch laat de frontend apart opruimen (BranchService.DeleteBranches).
func (s *ForgeService) DeleteRequestBranch(ctx context.Context, root, branch string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	info, err := s.PullRequestStatus(ctx, root, branch)
	if err != nil {
		return err
	}
	if !info.Found || info.State != string(forge.RequestMerged) || info.Head != branch {
		return invalidArgument("only the branch of a merged request can be removed here")
	}

	target, remover, err := requestAdapter[forge.BranchRemover](ctx, s, root)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	if err := remover.DeleteRemoteBranch(ctx, branch); err != nil {
		return actionError(err, target.kind, "remove the branch", rightBranch)
	}

	return nil
}
