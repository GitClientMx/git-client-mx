package services

import (
	"context"
	"strings"

	"git-client-mx/internal/forge"
)

// Een issue aanmaken vanuit de tab Repository. Alleen een titel en een beschrijving: labels, toewijzing en
// mijlpalen blijven bij de forge zelf, waar ze horen.

// IssueInput is de issue die de gebruiker wil.
type IssueInput struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

// IssueResult is wat de forge maakte.
type IssueResult struct {
	URL    string `json:"url"`
	Number int    `json:"number"`
}

// CreateIssue maakt een issue op de forge achter de remote van root. Zonder token is de fout CodeForgeNoToken, voor er iets
// gevraagd wordt; een forge die het niet kan (Bitbucket, Azure DevOps) geeft CodeForgeUnsupported. De lijst in de tab
// toont de nieuwe issue bij het volgende antwoord: het antwoord in de cache geldt niet meer.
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

	created, err := creator.CreateIssue(ctx, forge.IssueRequest{Title: title, Body: body})
	if err != nil {
		return IssueResult{}, forgeRequestError(err)
	}

	// Het antwoord in de cache kent de issue nog niet. Laten staan als terugval, maar niet meer als vers antwoord.
	s.mu.Lock()
	if cached, ok := s.activity[target.url]; ok {
		cached.expires = s.now()
		s.activity[target.url] = cached
	}
	s.mu.Unlock()

	return IssueResult{URL: created.URL, Number: created.Number}, nil
}
