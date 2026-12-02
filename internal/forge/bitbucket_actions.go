package forge

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Wat de app op Bitbucket Cloud aan een pull request verandert: mergen, de bronbranch weghalen, reageren, goedkeuren of
// om wijzigingen vragen, en het doel of de beschrijving omzetten.

func (b *BitbucketAdapter) pullURL(number int) string {
	return b.repository() + "/pullrequests/" + strconv.Itoa(number)
}

func (b *BitbucketAdapter) readPull(ctx context.Context, number int) (bitbucketPull, error) {
	var pull bitbucketPull
	err := b.Client.getJSON(ctx, b.pullURL(number), nil, &pull)
	if errors.Is(err, errNotFound) {
		return pull, &RejectedError{Status: http.StatusNotFound, Message: "Bitbucket does not know this pull request."}
	}

	return pull, err
}

// sameCommit vergelijkt twee hashes waarvan er een kort kan zijn: Bitbucket geeft bij een pull request twaalf tekens.
func sameCommit(a, b string) bool {
	length := min(len(a), len(b))

	return length >= 7 && strings.EqualFold(a[:length], b[:length])
}

// unmoved weigert als de bronbranch niet meer op expected staat. De API van Bitbucket kan een merge of oordeel niet aan een
// commit binden: de app kijkt vlak ervoor, en een push in die paar tellen ziet hij niet.
func unmoved(pull bitbucketPull, expected string) error {
	if expected == "" || sameCommit(pull.Source.Commit.Hash, expected) {
		return nil
	}

	return &RejectedError{Status: http.StatusConflict, Message: "The head branch was modified since you looked at it."}
}

// bitbucketStrategy zoekt de naam die Bitbucket aan method geeft, uit wat de doelbranch toestaat. Zonder lijst beslist
// Bitbucket zelf bij het mergen.
func bitbucketStrategy(method MergeMethod, allowed []string) string {
	var names []string
	switch method {
	case MergeSquash:
		names = []string{"squash"}
	case MergeRebase:
		// rebase_fast_forward zet de commits eerst op de basis; fast_forward lukt alleen als ze daar al staan.
		names = []string{"rebase_fast_forward", "fast_forward"}
	default:
		names = []string{"merge_commit"}
	}
	for _, name := range names {
		if slices.Contains(allowed, name) {
			return name
		}
	}
	if len(allowed) == 0 {
		return names[0]
	}

	return ""
}

// MergeChoices leest de toegestane manieren. Bitbucket zet ze per doelbranch; de app kiest hier voor de hoofdbranch, want
// de vraag noemt geen request.
func (b *BitbucketAdapter) MergeChoices(ctx context.Context) (MergeChoices, error) {
	var repo struct {
		Main struct {
			Name string `json:"name"`
		} `json:"mainbranch"`
	}
	if err := b.Client.getJSON(ctx, b.repository(), nil, &repo); err != nil {
		return MergeChoices{}, err
	}
	var branch struct {
		Strategies []string `json:"merge_strategies"`
		Default    string   `json:"default_merge_strategy"`
	}
	if err := b.Client.getJSON(ctx, b.repository()+"/refs/branches/"+escapeRefPath(repo.Main.Name), nil, &branch); err != nil {
		return MergeChoices{}, err
	}

	has := func(method MergeMethod) bool {
		return len(branch.Strategies) == 0 || bitbucketStrategy(method, branch.Strategies) != ""
	}
	choices := MergeChoices{
		Methods: orderedMethods(has(MergeCommit), has(MergeSquash), has(MergeRebase)),
		Note:    "Bitbucket cannot tie the merge to the commit you saw: the app checks the branch right before merging.",
	}
	for _, method := range choices.Methods {
		if branch.Default != "" && bitbucketStrategy(method, []string{branch.Default}) == branch.Default {
			choices.Default = method
		}
	}

	return choices, nil
}

// MergePullRequest merget een pull request. Doet Bitbucket er langer over, dan antwoordt hij met 202 en is er nog niets
// gemerged.
func (b *BitbucketAdapter) MergePullRequest(ctx context.Context, number int, options MergeOptions) (MergeResult, error) {
	pull, err := b.readPull(ctx, number)
	if err != nil {
		return MergeResult{}, err
	}
	if err := unmoved(pull, options.ExpectedSHA); err != nil {
		return MergeResult{}, err
	}

	strategy := bitbucketStrategy(options.Method, pull.Destination.Branch.Strategies)
	if strategy == "" {
		return MergeResult{}, &RejectedError{Status: http.StatusBadRequest, Message: "The target branch does not allow merging that way."}
	}
	body := map[string]any{"merge_strategy": strategy}
	if message := strings.TrimSpace(options.Title + "\n\n" + options.Message); message != "" {
		body["message"] = message
	}

	var reply struct {
		State  string `json:"state"`
		Commit struct {
			Hash string `json:"hash"`
		} `json:"merge_commit"`
	}
	err = b.Client.sendAction(ctx, http.MethodPost, b.pullURL(number)+"/merge", nil, body, &reply)
	var rejected *RejectedError
	if errors.As(err, &rejected) && rejected.Status == http.StatusAccepted {
		return MergeResult{}, nil
	}
	if err != nil {
		return MergeResult{}, err
	}

	return MergeResult{Merged: true, SHA: reply.Commit.Hash}, nil
}

// DeleteRemoteBranch haalt een branch weg op Bitbucket.
func (b *BitbucketAdapter) DeleteRemoteBranch(ctx context.Context, branch string) error {
	return ignoreMissing(b.Client.sendAction(ctx, http.MethodDelete, b.repository()+"/refs/branches/"+escapeRefPath(branch), nil, nil, nil))
}

// ReviewVerdicts zijn de oordelen op Bitbucket.
func (b *BitbucketAdapter) ReviewVerdicts() []ReviewVerdictAction {
	return []ReviewVerdictAction{ReviewApprove, ReviewRequestChanges}
}

// SubmitReview geeft een oordeel. Bitbucket neemt er geen tekst bij aan: een toelichting wordt een reactie onder de
// request, na het oordeel.
func (b *BitbucketAdapter) SubmitReview(ctx context.Context, number int, verdict ReviewVerdictAction, body, headSHA string) error {
	if headSHA != "" {
		pull, err := b.readPull(ctx, number)
		if err != nil {
			return err
		}
		if err := unmoved(pull, headSHA); err != nil {
			return err
		}
	}

	action := "/approve"
	if verdict == ReviewRequestChanges {
		action = "/request-changes"
	}
	if err := b.Client.sendAction(ctx, http.MethodPost, b.pullURL(number)+action, nil, nil, nil); err != nil {
		return err
	}
	if body == "" {
		return nil
	}

	if _, err := b.CommentOnRequest(ctx, number, body); err != nil {
		return &RejectedError{Status: http.StatusBadRequest, Message: extraWarning("add your explanation (the verdict itself was given)", err)}
	}

	return nil
}

// RetargetPullRequest zet de doelbranch van een pull request om.
func (b *BitbucketAdapter) RetargetPullRequest(ctx context.Context, number int, base string) error {
	return b.editPullRequest(ctx, number, map[string]any{"destination": map[string]any{"branch": map[string]string{"name": base}}})
}

// SetPullRequestBody vervangt de beschrijving van een pull request.
func (b *BitbucketAdapter) SetPullRequestBody(ctx context.Context, number int, body string) error {
	return b.editPullRequest(ctx, number, map[string]any{"description": body})
}

// editPullRequest verandert een pull request. Bitbucket wil de titel erbij en kan weglaten wat niet meegaat: de titel, de
// reviewers en of het een concept is gaan daarom mee zoals ze zijn.
func (b *BitbucketAdapter) editPullRequest(ctx context.Context, number int, fields map[string]any) error {
	pull, err := b.readPull(ctx, number)
	if err != nil {
		return err
	}

	reviewers := make([]map[string]string, 0, len(pull.Reviewers))
	for _, reviewer := range pull.Reviewers {
		reviewers = append(reviewers, map[string]string{"uuid": reviewer.UUID})
	}
	body := map[string]any{"title": pull.Title, "reviewers": reviewers, "draft": pull.Draft}
	for key, value := range fields {
		body[key] = value
	}

	return b.Client.sendAction(ctx, http.MethodPut, b.pullURL(number), nil, body, nil)
}
