package services

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"

	"git-client-mx/internal/forge"
)

// Reageren op een request (H1, deel 2): een algemene reactie, en een antwoord op een gesprek. Elke reactie is tekst van de
// gebruiker die naar de forge gaat; de frontend vraagt eerst om een bevestiging die zegt waar de reactie komt.

// cleanComment maakt van wat de gebruiker typte de tekst die naar de forge gaat, of een fout als er niets te sturen valt.
func cleanComment(body string) (string, error) {
	body = strings.TrimSpace(strings.ToValidUTF8(body, ""))

	switch {
	case body == "":
		return "", invalidArgument("write a comment")
	case utf8.RuneCountInString(body) > maxRequestBody:
		return "", invalidArgument("the comment is too long")
	case strings.ContainsRune(body, 0):
		return "", invalidArgument("the text contains a NUL character")
	}

	return body, nil
}

// checkRequestNumber weigert een nummer dat geen request kan zijn.
func checkRequestNumber(number int) error {
	if number < 1 || number > maxIssueNumber {
		return invalidArgument("a request number is a positive number")
	}

	return nil
}

// PostedComment is de reactie die de forge nu heeft.
type PostedComment struct {
	// ID is het kenmerk bij de forge; URL de plek ervan, als de forge die geeft.
	ID     string `json:"id"`
	URL    string `json:"url"`
	Author string `json:"author"`
	Body   string `json:"body"`
	// Name is "pull request" of "merge request".
	Name string `json:"name"`
}

func posted(comment forge.RequestComment, name string) PostedComment {
	return PostedComment{ID: comment.ID, URL: comment.URL, Author: comment.Author, Body: comment.Body, Name: name}
}

// CommentOnRequest zet een algemene reactie onder request number op de forge achter de remote van root. Zonder token is de fout
// CodeForgeNoToken, voor er iets gevraagd wordt. De frontend vraagt eerst om een bevestiging.
func (s *ForgeService) CommentOnRequest(ctx context.Context, root string, number int, body string) (PostedComment, error) {
	if err := s.workspace.require(root); err != nil {
		return PostedComment{}, err
	}
	if err := checkRequestNumber(number); err != nil {
		return PostedComment{}, err
	}
	text, err := cleanComment(body)
	if err != nil {
		return PostedComment{}, err
	}

	target, commenter, err := requestAdapter[forge.RequestCommenter](ctx, s, root)
	if err != nil {
		return PostedComment{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	comment, err := commenter.CommentOnRequest(ctx, number, text)
	if err != nil {
		return PostedComment{}, actionError(err, target.kind, "comment on this "+forge.RequestName(target.kind), rightComment)
	}
	s.activityChanged(root, target.url)

	return posted(comment, forge.RequestName(target.kind)), nil
}

// ReplyToThread antwoordt op gesprek threadID van request number, zoals ReviewThreads het gaf. De app zoekt het gesprek zelf
// op de forge op, zodat de plek van het antwoord niet van de frontend komt. Een gesprek dat er niet meer is, is CodeNotFound.
func (s *ForgeService) ReplyToThread(ctx context.Context, root string, number int, threadID, body string) (PostedComment, error) {
	if err := s.workspace.require(root); err != nil {
		return PostedComment{}, err
	}
	if err := checkRequestNumber(number); err != nil {
		return PostedComment{}, err
	}
	text, err := cleanComment(body)
	if err != nil {
		return PostedComment{}, err
	}
	if threadID == "" || len(threadID) > 100 {
		return PostedComment{}, invalidArgument("a conversation is needed")
	}

	target, commenter, err := requestAdapter[forge.RequestCommenter](ctx, s, root)
	if err != nil {
		return PostedComment{}, err
	}
	reader, ok := target.adapter.(forge.CommentReader)
	if !ok {
		return PostedComment{}, &Error{Code: CodeForgeUnsupported}
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	threads, err := reader.ReadThreads(ctx, number)
	if err != nil {
		return PostedComment{}, actionError(err, target.kind, "read the conversations", rightRequest)
	}
	index := slices.IndexFunc(threads, func(thread forge.RequestThread) bool { return thread.ID == threadID })
	if index < 0 {
		return PostedComment{}, &Error{Code: CodeNotFound, Detail: "that conversation is gone"}
	}

	comment, err := commenter.ReplyToThread(ctx, number, threads[index], text)
	if err != nil {
		return PostedComment{}, actionError(err, target.kind, "reply on this "+forge.RequestName(target.kind), rightComment)
	}
	s.activityChanged(root, target.url)

	return posted(comment, forge.RequestName(target.kind)), nil
}
