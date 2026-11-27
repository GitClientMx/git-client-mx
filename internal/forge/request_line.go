package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Een reactie bij een regel van de diff van een request (H1, deel 4): vanuit Compare, of een lokaal gesprek uit "Your review" dat
// de gebruiker op de forge wil zetten. De forge hangt de reactie aan een regel van de versie die hij heeft (de tip van de
// bronbranch); staat de regel daar niet, dan weigert hij en komt zijn melding terug.

// LineComment is een reactie bij een regel.
type LineComment struct {
	// Path is het bestand, Line de regel (bij een reactie over meer regels de laatste) en StartLine de eerste, of 0 voor één regel.
	Path      string
	Line      int
	StartLine int
	// Side zegt of Line in de nieuwe of de oude versie van het bestand telt.
	Side ThreadSide
	Body string
	// HeadSHA is de tip van de bronbranch waar de gebruiker naar keek; leeg neemt de tip van nu.
	HeadSHA string
}

// LineCommenter is een Adapter die ook een reactie bij een regel kan zetten. Een forge die dat niet kan, levert hem niet.
type LineCommenter interface {
	Adapter
	// CommentOnLine zet de reactie bij een regel van request number. ErrNoAccess zonder token; RejectedError met de melding van de
	// forge als de regel niet in de diff staat of het token het niet mag (status 403).
	CommentOnLine(ctx context.Context, number int, comment LineComment) (RequestComment, error)
}

// githubSide is de naam die GitHub aan een kant van de diff geeft.
func githubSide(side ThreadSide) string {
	if side == SideOld {
		return "LEFT"
	}

	return "RIGHT"
}

// CommentOnLine zet een reactie bij een regel op GitHub. GitHub wil de commit weten waar de regel bij hoort: zonder HeadSHA leest
// de app eerst de tip van de pull request.
func (g *GitHubAdapter) CommentOnLine(ctx context.Context, number int, comment LineComment) (RequestComment, error) {
	base := fmt.Sprintf("%s/repos/%s/%s/pulls/%d", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), number)

	sha := comment.HeadSHA
	if sha == "" && g.Client.Token != "" {
		var pull githubPull
		if err := g.Client.getJSON(ctx, base, githubHeader, &pull); err != nil {
			return RequestComment{}, err
		}
		sha = pull.Head.SHA
	}

	body := map[string]any{"body": comment.Body, "commit_id": sha, "path": comment.Path, "line": comment.Line, "side": githubSide(comment.Side)}
	if comment.StartLine > 0 && comment.StartLine < comment.Line {
		body["start_line"], body["start_side"] = comment.StartLine, githubSide(comment.Side)
	}

	var reply githubCommentReply
	if err := g.Client.sendAction(ctx, http.MethodPost, base+"/comments", githubHeader, body, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}

// spanPrefix zet bij een reactie over meer regels waar ze over gaat, voor forges die maar één regel kennen.
func spanPrefix(comment LineComment) string {
	if comment.StartLine > 0 && comment.StartLine < comment.Line {
		return fmt.Sprintf("Lines %d to %d:\n\n%s", comment.StartLine, comment.Line, comment.Body)
	}

	return comment.Body
}

// CommentOnLine zet een reactie bij een regel op Forgejo, Gitea of Codeberg, als review van het soort "alleen opmerkingen". Die
// kennen één regel per opmerking: bij een reactie over meer regels staat het bereik in de tekst.
func (f *ForgejoAdapter) CommentOnLine(ctx context.Context, number int, comment LineComment) (RequestComment, error) {
	return f.reviewComment(ctx, number, comment.Path, comment.Line, comment.Side, spanPrefix(comment), comment.HeadSHA)
}

// CommentOnLine zet een reactie bij een regel op GitLab: een discussie met een positie in de diff, die de drie commits van de
// diff van de merge request nodig heeft.
func (g *GitLabAdapter) CommentOnLine(ctx context.Context, number int, comment LineComment) (RequestComment, error) {
	if g.Client.Token == "" {
		// Zonder token heeft lezen geen zin: de reactie kan toch niet.
		return RequestComment{}, ErrNoAccess
	}

	base := fmt.Sprintf("%s/projects/%s/merge_requests/%d", g.API, url.PathEscape(g.Project), number)

	var mr struct {
		DiffRefs struct {
			Base  string `json:"base_sha"`
			Start string `json:"start_sha"`
			Head  string `json:"head_sha"`
		} `json:"diff_refs"`
	}
	if err := g.Client.getJSON(ctx, base, nil, &mr); err != nil {
		return RequestComment{}, err
	}

	position := map[string]any{
		"position_type": "text", "base_sha": mr.DiffRefs.Base, "start_sha": mr.DiffRefs.Start, "head_sha": mr.DiffRefs.Head,
		"new_path": comment.Path, "old_path": comment.Path,
	}
	if comment.Side == SideOld {
		position["old_line"] = comment.Line
	} else {
		position["new_line"] = comment.Line
	}

	var reply struct {
		Notes []gitlabNote `json:"notes"`
	}
	if err := g.Client.sendAction(ctx, http.MethodPost, base+"/discussions", nil, map[string]any{"body": spanPrefix(comment), "position": position}, &reply); err != nil {
		return RequestComment{}, err
	}
	if len(reply.Notes) == 0 {
		return RequestComment{Body: comment.Body}, nil
	}

	return reply.Notes[0].comment(), nil
}
