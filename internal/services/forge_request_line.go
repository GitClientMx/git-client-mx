package services

import (
	"context"
	"strings"
	"unicode/utf8"

	"git-client-mx/internal/forge"
)

// Een reactie bij een regel op de forge zetten (H1, deel 4): vanuit Compare, of een lokaal gesprek uit "Your review". De frontend
// vraagt eerst om een bevestiging die zegt bij welk bestand en welke regel de reactie komt, en op welke request.

// CommentOnLine zet een reactie bij de regels line tot en met endLine (0 voor één regel) van path in de diff van request number, aan
// de kant side ("new" of "old"). expectedSHA is de tip van de bronbranch waar de gebruiker naar keek; de forge hangt de reactie
// daaraan. Staat de regel niet in de diff van de forge (de branch is lokaal verder of anders), dan weigert de forge en komt zijn
// reden terug.
func (s *ForgeService) CommentOnLine(ctx context.Context, root string, number int, path string, line, endLine int, side, body, expectedSHA string) (PostedComment, error) {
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

	switch {
	case path == "" || utf8.RuneCountInString(path) > maxLocalPath || strings.ContainsRune(path, 0):
		return PostedComment{}, invalidArgument("the comment needs a file")
	case line < 1 || endLine < 0 || (endLine != 0 && endLine < line):
		return PostedComment{}, invalidArgument("the comment needs a line number")
	case side != "new" && side != "old":
		return PostedComment{}, invalidArgument(`side is "new" or "old"`)
	case len(expectedSHA) > 64 || strings.ContainsAny(expectedSHA, " \t\r\n"):
		return PostedComment{}, invalidArgument("not a valid commit")
	}

	target, commenter, err := requestAdapter[forge.LineCommenter](ctx, s, root)
	if err != nil {
		return PostedComment{}, err
	}

	// De forge telt één regel (of de laatste van een bereik) als de plek; het begin van een bereik is StartLine.
	comment := forge.LineComment{Path: path, Line: line, Side: forge.ThreadSide(side), Body: text, HeadSHA: expectedSHA}
	if endLine > line {
		comment.StartLine, comment.Line = line, endLine
	}

	ctx, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	placed, err := commenter.CommentOnLine(ctx, number, comment)
	if err != nil {
		return PostedComment{}, actionError(err, target.kind, "comment on this "+forge.RequestName(target.kind), rightRequest)
	}
	s.activityChanged(root, target.url)

	return posted(placed, forge.RequestName(target.kind)), nil
}
