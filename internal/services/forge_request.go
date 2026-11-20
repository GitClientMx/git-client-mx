package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"git-client-mx/internal/forge"
)

// Een pull of merge request vanuit de app (roadmap 26, fase 2): de branch (van een agent-worktree)
// naar de remote pushen en bij de forge aanbieden voor review, met het merge-dossier als
// beschrijving. Voor teams die niet lokaal mergen. De forge heet pull request of merge request,
// naar wat hij zelf zegt.

const (
	// maxRequestTitle en maxRequestBody: wat de app aanneemt; forges hebben eigen, vaak ruimere grenzen.
	maxRequestTitle = 256
	maxRequestBody  = 60000
	// requestTimeout is hoe lang pushen en de forge samen mogen duren.
	requestTimeout = 10 * time.Minute
)

// PullRequestSupport zegt of de app voor de remote van een repository een pull of merge request
// kan maken, en hoe de forge het noemt.
type PullRequestSupport struct {
	// Supported: de forge is er een die de app kent en die requests kan maken (GitHub, GitLab,
	// Forgejo en Gitea).
	Supported bool `json:"supported"`
	// Name is "pull request" of "merge request".
	Name string `json:"name"`
	// Host is de naam van de forge zoals de gebruiker hem kent (github.com, codeberg.org).
	Host string `json:"host"`
	// HasToken: de app heeft een token voor de forge. Zonder kan de request niet gemaakt worden.
	HasToken bool `json:"hasToken"`
}

// PullRequestInput is de request die de gebruiker wil.
type PullRequestInput struct {
	// Branch is de lokale branch met de wijzigingen, Base de branch waarin ze moeten komen.
	Branch string `json:"branch"`
	Base   string `json:"base"`
	Title  string `json:"title"`
	Body   string `json:"body"`
}

// PullRequestResult is wat de forge maakte.
type PullRequestResult struct {
	URL    string `json:"url"`
	Number int    `json:"number"`
	// Name is "pull request" of "merge request".
	Name string `json:"name"`
	// Existing: de forge had al een open request voor deze branch en basis; de app maakte er geen
	// nieuwe en geeft de bestaande.
	Existing bool `json:"existing"`
}

// PullRequestSupport zegt wat de forge achter de remote van root kan. Een remote zonder forge die de
// app kent, geeft Supported onwaar, geen fout.
func (s *ForgeService) PullRequestSupport(ctx context.Context, root string) (PullRequestSupport, error) {
	if err := s.workspace.require(root); err != nil {
		return PullRequestSupport{}, err
	}

	target := s.target(ctx, root)
	if target == nil {
		return PullRequestSupport{}, nil
	}
	support := PullRequestSupport{Name: forge.RequestName(target.kind), HasToken: target.hasToken}
	if remote, ok := forge.ParseRemote(target.url); ok {
		support.Host = remote.WebHost()
	}
	_, support.Supported = target.adapter.(forge.PullRequester)

	return support, nil
}

// CreatePullRequest pusht de branch naar de remote en maakt daar een pull of merge request van, naar
// de basis. Een branch die op de remote al verder staat, geeft push_rejected: de app forceert niet.
// Zonder token is de fout CodeForgeNoToken, nog voor er iets gepusht wordt.
func (s *ForgeService) CreatePullRequest(ctx context.Context, root string, input PullRequestInput) (PullRequestResult, error) {
	if err := s.workspace.require(root); err != nil {
		return PullRequestResult{}, err
	}

	title := strings.TrimSpace(input.Title)
	body := strings.TrimSpace(input.Body)
	switch {
	case title == "":
		return PullRequestResult{}, invalidArgument("a title is required")
	case len(title) > maxRequestTitle:
		return PullRequestResult{}, invalidArgument("the title is too long")
	case len(body) > maxRequestBody:
		return PullRequestResult{}, invalidArgument("the description is too long")
	case strings.ContainsRune(title+body, 0):
		return PullRequestResult{}, invalidArgument("the text contains a NUL character")
	case input.Branch == input.Base:
		return PullRequestResult{}, invalidArgument("the branch and the base are the same")
	}

	runner := s.workspace.git
	for _, name := range []string{input.Branch, input.Base} {
		if _, err := runner.CheckBranchName(ctx, root, name); err != nil {
			return PullRequestResult{}, toError(err)
		}
	}
	target := s.target(ctx, root)
	if target == nil {
		return PullRequestResult{}, &Error{Code: CodeForgeUnsupported}
	}
	requester, ok := target.adapter.(forge.PullRequester)
	if !ok {
		return PullRequestResult{}, &Error{Code: CodeForgeUnsupported}
	}
	if !target.hasToken {
		return PullRequestResult{}, &Error{Code: CodeForgeNoToken}
	}

	if !runner.BranchExists(ctx, root, input.Branch) {
		return PullRequestResult{}, &Error{Code: CodeNotFound, Detail: input.Branch}
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	remote, err := runner.RemoteName(ctx, root)
	if err != nil {
		return PullRequestResult{}, toError(err)
	}
	if remote == "" {
		return PullRequestResult{}, &Error{Code: CodeNoRemote}
	}
	if err := runner.PushBranch(ctx, root, remote, input.Branch, nil); err != nil {
		return PullRequestResult{}, toError(err)
	}

	request := forge.PullRequestRequest{Title: title, Body: body, Head: input.Branch, Base: input.Base}
	created, err := requester.CreatePullRequest(ctx, request)
	existing := false
	if errors.Is(err, forge.ErrRequestExists) {
		// De push zette de branch al bij de bestaande request: die is wat de gebruiker zoekt.
		if found, ok, findErr := requester.FindPullRequest(ctx, request); findErr == nil && ok {
			created, err, existing = found, nil, true
		}
	}
	if err != nil {
		return PullRequestResult{}, forgeRequestError(err)
	}

	return PullRequestResult{URL: created.URL, Number: created.Number, Name: forge.RequestName(target.kind), Existing: existing}, nil
}

// forgeRequestError zet een fout van de forge om in een foutcode met, waar het kan, zijn melding.
func forgeRequestError(err error) error {
	var rejected *forge.RejectedError
	var limit *forge.RateLimitError
	switch {
	case errors.Is(err, forge.ErrNoAccess):
		return &Error{Code: CodeForgeNoAccess}
	case errors.Is(err, forge.ErrRequestExists):
		return &Error{Code: CodeForgeRequestExists}
	case errors.As(err, &rejected):
		return &Error{Code: CodeForgeRejected, Detail: cutText(rejected.Message, 500)}
	case errors.As(err, &limit):
		return &Error{Code: CodeForgeRejected, Detail: "the forge asks for a pause until " + limit.Until.Format("15:04")}
	default:
		return &Error{Code: CodeForgeRejected, Detail: cutText(err.Error(), 500)}
	}
}
