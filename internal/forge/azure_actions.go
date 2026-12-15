package forge

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Wat de app op Azure DevOps aan een pull request verandert: mergen, de bronbranch weghalen, goedkeuren of om
// wijzigingen vragen, en het doel of de beschrijving omzetten.

const (
	// azureMergeChecks is hoe vaak de app na het mergen kijkt of Azure klaar is.
	azureMergeChecks = 5
	// azureNoCommit is de hash waarmee Azure een ref weghaalt.
	azureNoCommit = "0000000000000000000000000000000000000000"
	// Stemmen van een reviewer: goedgekeurd, en wachten op de auteur.
	azureVoteApprove = 10
	azureVoteWait    = -5
)

// azureMergeWait is de pauze tussen twee keer kijken; in tests korter.
var azureMergeWait = time.Second

func (a *AzureAdapter) repository() string {
	return a.repositories() + "/" + url.PathEscape(a.Repo)
}

func (a *AzureAdapter) pullURL(number int) string {
	return a.repository() + "/pullRequests/" + strconv.Itoa(number)
}

func (a *AzureAdapter) readPull(ctx context.Context, number int) (azurePull, error) {
	var pull azurePull
	err := a.Client.getJSON(ctx, a.pullURL(number)+"?api-version="+azureVersion, nil, &pull)
	if errors.Is(err, errNotFound) {
		return pull, &RejectedError{Status: http.StatusNotFound, Message: "Azure DevOps does not know this pull request."}
	}

	return pull, err
}

// unmovedPull leest de request en weigert als de bronbranch niet meer op expected staat.
func (a *AzureAdapter) unmovedPull(ctx context.Context, number int, expected string) (azurePull, error) {
	pull, err := a.readPull(ctx, number)
	if err == nil && expected != "" && !sameCommit(pull.LastSource.ID, expected) {
		err = &RejectedError{Status: http.StatusConflict, Message: "The head branch was modified since you looked at it."}
	}

	return pull, err
}

func (a *AzureAdapter) change(ctx context.Context, method, target string, body, into any) error {
	return a.Client.sendAction(ctx, method, target+"?api-version="+azureVersion, nil, body, into)
}

// MergeChoices biedt alle manieren aan: welke een branch policy toestaat, zegt Azure pas bij het mergen.
func (a *AzureAdapter) MergeChoices(context.Context) (MergeChoices, error) {
	return MergeChoices{
		Methods: orderedMethods(true, true, true),
		Note:    "A branch policy can limit the merge type; Azure DevOps then refuses the merge.",
	}, nil
}

// MergePullRequest rondt een pull request af. Azure doet de merge na het antwoord: de app kijkt even of hij klaar is.
func (a *AzureAdapter) MergePullRequest(ctx context.Context, number int, options MergeOptions) (MergeResult, error) {
	pull, err := a.unmovedPull(ctx, number, options.ExpectedSHA)
	if err != nil {
		return MergeResult{}, err
	}

	completion := map[string]any{"mergeStrategy": "noFastForward"}
	switch options.Method {
	case MergeSquash:
		completion["mergeStrategy"] = "squash"
	case MergeRebase:
		completion["mergeStrategy"] = "rebase"
	}
	if message := strings.TrimSpace(options.Title + "\n\n" + options.Message); message != "" {
		completion["mergeCommitMessage"] = message
	}
	body := map[string]any{
		"status":                "completed",
		"lastMergeSourceCommit": map[string]string{"commitId": pull.LastSource.ID},
		"completionOptions":     completion,
	}

	var reply azurePull
	if err := a.change(ctx, http.MethodPatch, a.pullURL(number), body, &reply); err != nil {
		return MergeResult{}, err
	}
	for check := 0; ; check++ {
		switch {
		case reply.Status == "completed":
			return MergeResult{Merged: true, SHA: reply.LastMerge.ID}, nil
		case reply.MergeStatus == "conflicts":
			return MergeResult{}, &RejectedError{Status: http.StatusConflict, Message: "The pull request has merge conflicts."}
		case reply.MergeStatus == "rejectedByPolicy" || reply.MergeStatus == "failure":
			return MergeResult{}, &RejectedError{Status: http.StatusMethodNotAllowed, Message: reply.MergeFailure}
		case check == azureMergeChecks:
			return MergeResult{}, nil
		}

		select {
		case <-ctx.Done():
			return MergeResult{}, nil
		case <-time.After(azureMergeWait):
		}
		// Lukt het nakijken niet, dan geldt het vorige antwoord: de opdracht is al aangenomen.
		if next, readErr := a.readPull(ctx, number); readErr == nil {
			reply = next
		}
	}
}

// DeleteRemoteBranch haalt een branch weg. Azure wil de commit waarop hij nu staat.
func (a *AzureAdapter) DeleteRemoteBranch(ctx context.Context, branch string) error {
	query := url.Values{"filter": {"heads/" + branch}, "api-version": {azureVersion}}
	var refs struct {
		Value []struct {
			Name string `json:"name"`
			ID   string `json:"objectId"`
		} `json:"value"`
	}
	if err := a.Client.getJSON(ctx, a.repository()+"/refs?"+query.Encode(), nil, &refs); err != nil {
		return err
	}

	for _, ref := range refs.Value {
		// Het filter is een voorvoegsel: alleen de branch met precies deze naam.
		if ref.Name != azureHeads+branch {
			continue
		}
		body := []map[string]string{{"name": ref.Name, "oldObjectId": ref.ID, "newObjectId": azureNoCommit}}
		var reply struct {
			Value []struct {
				Success bool   `json:"success"`
				Status  string `json:"updateStatus"`
			} `json:"value"`
		}
		if err := a.change(ctx, http.MethodPost, a.repository()+"/refs", body, &reply); err != nil {
			return err
		}
		if len(reply.Value) > 0 && !reply.Value[0].Success {
			return &RejectedError{Status: http.StatusConflict, Message: "Azure DevOps did not delete the branch: " + reply.Value[0].Status}
		}
	}

	return nil
}

type azureUser struct {
	ID   string `json:"id"`
	Name string `json:"providerDisplayName"`
	// Properties.Account is de unieke naam van het account (meestal het e-mailadres): een weergavenaam kan dubbel zijn.
	Properties struct {
		Account struct {
			Value string `json:"$value"`
		} `json:"Account"`
	} `json:"properties"`
}

// connectedUser is de gebruiker van het token.
func (a *AzureAdapter) connectedUser(ctx context.Context) (azureUser, error) {
	var connection struct {
		User azureUser `json:"authenticatedUser"`
	}
	err := a.Client.getJSON(ctx, a.API+"/_apis/connectionData", nil, &connection)

	return connection.User, err
}

// CurrentUser geeft de weergavenaam van de gebruiker van het token: zo noemt Azure ook auteurs, reviewers en wie een
// work item heeft.
func (a *AzureAdapter) CurrentUser(ctx context.Context) (string, error) {
	user, err := a.connectedUser(ctx)
	if err == nil && user.Name == "" {
		err = ErrNoAccess
	}

	return user.Name, err
}

// ReviewVerdicts zijn de oordelen op Azure DevOps.
func (a *AzureAdapter) ReviewVerdicts() []ReviewVerdictAction {
	return []ReviewVerdictAction{ReviewApprove, ReviewRequestChanges}
}

// SubmitReview stemt als de gebruiker van het token; om wijzigingen vragen is "waiting for the author". Een
// toelichting wordt een reactie onder de request, na de stem.
func (a *AzureAdapter) SubmitReview(ctx context.Context, number int, verdict ReviewVerdictAction, body, headSHA string) error {
	if _, err := a.unmovedPull(ctx, number, headSHA); err != nil {
		return err
	}

	user, err := a.connectedUser(ctx)
	if err != nil {
		return err
	}

	vote := azureVoteApprove
	if verdict == ReviewRequestChanges {
		vote = azureVoteWait
	}
	target := a.pullURL(number) + "/reviewers/" + url.PathEscape(user.ID)
	if err := a.change(ctx, http.MethodPut, target, map[string]int{"vote": vote}, nil); err != nil {
		return err
	}
	if body == "" {
		return nil
	}

	if _, err := a.CommentOnRequest(ctx, number, body); err != nil {
		return &RejectedError{Status: http.StatusBadRequest, Message: extraWarning("add your explanation (the verdict itself was given)", err)}
	}

	return nil
}

// RetargetPullRequest zet de doelbranch van een pull request om.
func (a *AzureAdapter) RetargetPullRequest(ctx context.Context, number int, base string) error {
	return a.change(ctx, http.MethodPatch, a.pullURL(number), map[string]string{"targetRefName": azureHeads + base}, nil)
}

// SetPullRequestBody vervangt de beschrijving. Een te lange wordt geweigerd in plaats van afgekapt: hier vervangt hij
// een bestaande tekst.
func (a *AzureAdapter) SetPullRequestBody(ctx context.Context, number int, body string) error {
	if len([]rune(body)) > azureMaxDescription {
		return &RejectedError{Status: http.StatusBadRequest, Message: "Azure DevOps allows 4000 characters in a description."}
	}

	return a.change(ctx, http.MethodPatch, a.pullURL(number), map[string]string{"description": body}, nil)
}
