package services

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/textutil"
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
	// Draft: maak er een concept van, nog niet klaar voor review.
	Draft bool `json:"draft"`
	// Labels (namen van labels die al bestaan) en Reviewers (gebruikersnamen) zijn optioneel. Wat de
	// forge niet kent of niet aanneemt, komt terug als Warnings; de request wordt dan toch gemaakt.
	Labels    []string `json:"labels"`
	Reviewers []string `json:"reviewers"`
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
	// Warnings zijn de labels of reviewers die niet gelukt zijn.
	Warnings []string `json:"warnings"`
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
	labels, err := cleanNames(input.Labels, "label", labelName)
	if err != nil {
		return PullRequestResult{}, err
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
	// Pas hier, want welke namen kunnen hangt van de forge af; nog voor er iets gepusht wordt.
	reviewers, err := cleanNames(input.Reviewers, "reviewer", reviewerPattern(target.kind))
	if err != nil {
		return PullRequestResult{}, err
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

	request := forge.PullRequestRequest{
		Title: title, Body: body, Head: input.Branch, Base: input.Base, Draft: input.Draft, Labels: labels, Reviewers: reviewers,
	}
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
	// De tab Repository toont de nieuwe request bij het volgende antwoord.
	s.activityChanged(root, target.url)

	return PullRequestResult{
		URL: created.URL, Number: created.Number, Name: forge.RequestName(target.kind), Existing: existing, Warnings: created.Warnings,
	}, nil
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
		return &Error{Code: CodeForgeRejected, Detail: textutil.Clip(rejected.Message, 500)}
	case errors.As(err, &limit):
		return &Error{Code: CodeForgeRejected, Detail: "the forge asks for a pause until " + limit.Until.Format("15:04")}
	default:
		return &Error{Code: CodeForgeRejected, Detail: textutil.Clip(err.Error(), 500)}
	}
}

// maxRequestNames is hoeveel labels of reviewers één request mag krijgen.
const maxRequestNames = 20

var (
	// labelName: een label heeft geen komma (GitLab zet ze er zo aan elkaar) en geen stuurtekens.
	labelName = regexp.MustCompile(`^[^,\x00-\x1f\x7f]{1,100}$`)
	// userName is een gebruikersnaam bij een forge.
	userName = regexp.MustCompile(`^[A-Za-z0-9_.@-]{1,100}$`)
)

// reviewerPattern is wat de app als reviewer aanneemt: een gebruikersnaam, of bij Azure DevOps, dat die niet kent, een
// weergavenaam of aanmeldnaam, met spaties en alle letters.
func reviewerPattern(kind forge.Kind) *regexp.Regexp {
	if kind == forge.Azure {
		return labelName
	}

	return userName
}

// cleanNames maakt van wat de gebruiker typte een lijst: zonder lege namen en dubbele, en elke naam
// moet bij pattern passen. what is "label" of "reviewer", voor de melding.
func cleanNames(names []string, what string, pattern *regexp.Regexp) ([]string, error) {
	var clean []string

	for _, name := range names {
		name = strings.TrimSpace(name)
		switch {
		case name == "" || slices.Contains(clean, name):
			continue
		case !pattern.MatchString(name):
			return nil, invalidArgument("not a valid " + what + ": " + textutil.Clip(name, 40))
		}
		clean = append(clean, name)
	}
	if len(clean) > maxRequestNames {
		return nil, invalidArgument("too many " + what + "s")
	}

	return clean, nil
}
