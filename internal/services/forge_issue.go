package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"git-client-mx/internal/forge"
)

// Een issue aanmaken vanuit de tab Repository. Alleen een titel en een beschrijving, en de issue gaat naar wie hem
// maakt: de gebruiker van het token. Labels en mijlpalen blijven bij de forge zelf, waar ze horen.

// IssueInput is de issue die de gebruiker wil.
type IssueInput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// IssueResult is wat de forge maakte.
type IssueResult struct {
	URL    string `json:"url"`
	Number int    `json:"number"`
	// Assignee is de gebruiker aan wie de forge de nieuwe issue toewees: die van het token. Leeg als de forge dat niet
	// deed, en bij een gesloten issue.
	Assignee string `json:"assignee,omitempty"`
}

// CreateIssue maakt een issue op de forge achter de remote van root. Zonder token is de fout CodeForgeNoToken, voor er iets
// gevraagd wordt; een forge die het niet kan (Bitbucket) geeft CodeForgeUnsupported. De lijst in de tab
// toont de nieuwe issue bij het volgende antwoord: het antwoord in de cache geldt niet meer.
//
// De issue wordt toegewezen aan de gebruiker van het token. Dat is een gunst: weet de app niet wie dat is, of wil de forge
// de toewijzing niet, dan komt de issue er zonder, en IssueResult.Assignee blijft leeg.
func (s *ForgeService) CreateIssue(ctx context.Context, root string, input IssueInput) (IssueResult, error) {
	if err := s.workspace.require(root); err != nil {
		return IssueResult{}, err
	}

	title := strings.TrimSpace(input.Title)
	body := strings.TrimSpace(input.Body)
	switch {
	case title == "":
		return IssueResult{}, invalidArgument("a title is required")
	case len(title) > maxRequestTitle:
		return IssueResult{}, invalidArgument("the title is too long")
	case len(body) > maxRequestBody:
		return IssueResult{}, invalidArgument("the description is too long")
	case strings.ContainsRune(title+body, 0):
		return IssueResult{}, invalidArgument("the text contains a NUL character")
	}

	target := s.target(ctx, root)
	if target == nil {
		return IssueResult{}, &Error{Code: CodeForgeUnsupported}
	}

	creator, ok := target.adapter.(forge.IssueCreator)
	if !ok {
		return IssueResult{}, &Error{Code: CodeForgeUnsupported}
	}

	if !target.hasToken {
		return IssueResult{}, &Error{Code: CodeForgeNoToken}
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	user, _ := s.userOf(ctx, target)
	created, err := creator.CreateIssue(ctx, forge.IssueRequest{Title: title, Body: body, Assignee: user})

	var rejected *forge.RejectedError
	if user != "" && errors.As(err, &rejected) {
		// De forge maakte niets. Dat kan aan de toewijzing liggen (een gebruiker die de forge daar niet toelaat): nog één
		// keer zonder. Lag het aan iets anders, dan zegt het tweede antwoord dat.
		created, err = creator.CreateIssue(ctx, forge.IssueRequest{Title: title, Body: body})
	}
	if err != nil {
		return IssueResult{}, forgeRequestError(err)
	}
	s.activityChanged(root, target.url)

	result := IssueResult{URL: created.URL, Number: created.Number}
	if slices.ContainsFunc(created.Assignees, func(assignee string) bool { return sameUser(assignee, user) }) {
		result.Assignee = user
	}

	return result, nil
}

// CloseIssue sluit issue number op de forge achter de remote van root, met comment als reactie erbij als die niet leeg is.
// Zonder token is de fout CodeForgeNoToken, voor er iets gevraagd wordt; een forge die het niet kan, geeft
// CodeForgeUnsupported. Mislukt de reactie, dan blijft de issue open.
func (s *ForgeService) CloseIssue(ctx context.Context, root string, number int, comment string) (IssueResult, error) {
	if err := s.workspace.require(root); err != nil {
		return IssueResult{}, err
	}

	comment = strings.TrimSpace(comment)
	switch {
	case number < 1 || number > maxIssueNumber:
		return IssueResult{}, invalidArgument("an issue number is a positive number")
	case len(comment) > maxRequestBody:
		return IssueResult{}, invalidArgument("the comment is too long")
	case strings.ContainsRune(comment, 0):
		return IssueResult{}, invalidArgument("the text contains a NUL character")
	}

	target := s.target(ctx, root)
	if target == nil {
		return IssueResult{}, &Error{Code: CodeForgeUnsupported}
	}

	closer, ok := target.adapter.(forge.IssueCloser)
	if !ok {
		return IssueResult{}, &Error{Code: CodeForgeUnsupported}
	}

	if !target.hasToken {
		return IssueResult{}, &Error{Code: CodeForgeNoToken}
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	closed, err := closer.CloseIssue(ctx, number, comment)
	if err != nil {
		return IssueResult{}, forgeRequestError(err)
	}
	s.activityChanged(root, target.url)

	return IssueResult{URL: closed.URL, Number: number}, nil
}

// CommentOnIssue zet een reactie onder issue number op de forge achter de remote van root; alleen tekst, geen labels of
// toewijzing. Zonder token is de fout CodeForgeNoToken, voor er iets gevraagd wordt; een forge die het niet kan (Bitbucket)
// geeft CodeForgeUnsupported. Het antwoord in de cache van de tab Repository geldt daarna niet meer: het aantal reacties
// verandert.
func (s *ForgeService) CommentOnIssue(ctx context.Context, root string, number int, body string) (PostedComment, error) {
	if err := s.workspace.require(root); err != nil {
		return PostedComment{}, err
	}
	if number < 1 || number > maxIssueNumber {
		return PostedComment{}, invalidArgument("an issue number is a positive number")
	}
	text, err := cleanComment(body)
	if err != nil {
		return PostedComment{}, err
	}

	target := s.target(ctx, root)
	if target == nil {
		return PostedComment{}, &Error{Code: CodeForgeUnsupported}
	}

	commenter, ok := target.adapter.(forge.IssueCommenter)
	if !ok {
		return PostedComment{}, &Error{Code: CodeForgeUnsupported}
	}

	if !target.hasToken {
		return PostedComment{}, &Error{Code: CodeForgeNoToken}
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	comment, err := commenter.CommentOnIssue(ctx, number, text)
	if err != nil {
		return PostedComment{}, forgeRequestError(err)
	}
	s.activityChanged(root, target.url)

	return posted(comment, "issue"), nil
}

// activityChanged is wat een schrijfactie op de forge doet voor de tab Repository van root: het antwoord laten verlopen en de
// poller een tijd lang snel laten vragen. Alleen verlopen is niet genoeg: de forge loopt een paar seconden achter (GitHub
// toonde een nieuwe issue pas na zo'n vijf seconden), dus het antwoord van meteen erna mist de wijziging en komt dan een
// minuut in de cache te staan. Met de boost vraagt de poller elke paar seconden opnieuw en meldt hij het zodra het klopt.
func (s *ForgeService) activityChanged(root, url string) {
	s.expireActivity(url)
	s.BoostActivity(root)
}

// expireActivity laat het antwoord van de tab Repository voor de remote met adres url verlopen: de forge veranderde (een
// nieuwe issue of request, een gesloten issue). Het blijft staan als terugval, maar niet meer als vers antwoord.
func (s *ForgeService) expireActivity(url string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if cached, ok := s.activity[url]; ok {
		cached.expires = s.now()
		s.activity[url] = cached
	}
}
