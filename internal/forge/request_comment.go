package forge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Reageren op een pull of merge request (H1, deel 2): een algemene reactie onder de request, en een antwoord op een gesprek
// dat er al staat. Lezen staat in request_threads.go; hier staat wat terugschrijft.

// RequestCommenter is een Adapter die ook kan reageren op een request. Een forge die dat niet kan, levert hem niet.
type RequestCommenter interface {
	Adapter
	// CommentOnRequest zet een reactie onder request number. ErrNoAccess zonder token, RejectedError als de forge weigert
	// (status 403: het token mag het niet).
	CommentOnRequest(ctx context.Context, number int, body string) (RequestComment, error)
	// ReplyToThread antwoordt op een gesprek van request number, zoals ReadThreads het gaf (ID, Path, Line en Side). Een
	// gesprek onder de request (zonder Path) krijgt een nieuwe reactie onder de request, want die forges kennen daar geen
	// antwoorden op.
	ReplyToThread(ctx context.Context, number int, thread RequestThread, body string) (RequestComment, error)
}

// githubCommentReply is een opmerking zoals GitHub, Forgejo en Gitea hem teruggeven na het plaatsen.
type githubCommentReply struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	URL       string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

func (c githubCommentReply) comment() RequestComment {
	return RequestComment{ID: strconv.FormatInt(c.ID, 10), Author: c.User.Login, Body: c.Body, URL: c.URL, Created: parseTime(c.CreatedAt)}
}

// isConversation zegt of een gesprek onder de request staat en niet op een regel.
func isConversation(thread RequestThread) bool {
	return thread.Path == ""
}

// CommentOnRequest zet een reactie onder een pull request op GitHub. Een pull request is daar ook een issue.
func (g *GitHubAdapter) CommentOnRequest(ctx context.Context, number int, body string) (RequestComment, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), number)

	var reply githubCommentReply
	if err := g.Client.sendAction(ctx, http.MethodPost, target, githubHeader, map[string]any{"body": body}, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}

// ReplyToThread antwoordt op een gesprek op GitHub: bij een regel als antwoord op de eerste opmerking, onder de request als
// nieuwe reactie.
func (g *GitHubAdapter) ReplyToThread(ctx context.Context, number int, thread RequestThread, body string) (RequestComment, error) {
	if isConversation(thread) {
		return g.CommentOnRequest(ctx, number, body)
	}

	target := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/comments/%s/replies", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo), number, url.PathEscape(thread.ID))

	var reply githubCommentReply
	if err := g.Client.sendAction(ctx, http.MethodPost, target, githubHeader, map[string]any{"body": body}, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}

// CommentOnRequest zet een reactie onder een pull request op Forgejo of Gitea, bij de issue met hetzelfde nummer.
func (f *ForgejoAdapter) CommentOnRequest(ctx context.Context, number int, body string) (RequestComment, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/issues/%d/comments", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), number)

	var reply githubCommentReply
	if err := f.Client.sendAction(ctx, http.MethodPost, target, nil, map[string]any{"body": body}, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}

// ReplyToThread antwoordt op een gesprek op Forgejo of Gitea. Die kennen geen antwoord op een opmerking: een antwoord is een
// nieuwe opmerking op dezelfde regel in een review, en ReadThreads voegt opmerkingen op dezelfde regel samen tot één gesprek.
func (f *ForgejoAdapter) ReplyToThread(ctx context.Context, number int, thread RequestThread, body string) (RequestComment, error) {
	if isConversation(thread) {
		return f.CommentOnRequest(ctx, number, body)
	}

	return f.reviewComment(ctx, number, thread.Path, thread.Line, thread.Side, body, "")
}

// reviewComment zet een opmerking op een regel, als een review van het soort "alleen opmerkingen". Een negatieve plek is de oude
// kant van de diff; zo schrijft Forgejo het zelf ook (zie forgejoThreads).
func (f *ForgejoAdapter) reviewComment(ctx context.Context, number int, path string, line int, side ThreadSide, body, headSHA string) (RequestComment, error) {
	target := fmt.Sprintf("%s/repos/%s/%s/pulls/%d/reviews", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo), number)

	comment := map[string]any{"path": path, "body": body}
	if side == SideOld {
		comment["old_position"] = line
	} else {
		comment["new_position"] = line
	}

	payload := map[string]any{"event": "COMMENT", "comments": []any{comment}}
	if headSHA != "" {
		payload["commit_id"] = headSHA
	}

	var reply struct {
		ID        int64  `json:"id"`
		URL       string `json:"html_url"`
		CreatedAt string `json:"submitted_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
	}
	if err := f.Client.sendAction(ctx, http.MethodPost, target, nil, payload, &reply); err != nil {
		return RequestComment{}, err
	}

	return RequestComment{ID: strconv.FormatInt(reply.ID, 10), Author: reply.User.Login, Body: body, URL: reply.URL, Created: parseTime(reply.CreatedAt)}, nil
}

// gitlabNote is een opmerking zoals GitLab hem teruggeeft na het plaatsen.
type gitlabNote struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	Author    struct {
		Username string `json:"username"`
	} `json:"author"`
}

func (n gitlabNote) comment() RequestComment {
	return RequestComment{ID: strconv.FormatInt(n.ID, 10), Author: n.Author.Username, Body: n.Body, Created: parseTime(n.CreatedAt)}
}

// CommentOnRequest zet een opmerking onder een merge request op GitLab.
func (g *GitLabAdapter) CommentOnRequest(ctx context.Context, number int, body string) (RequestComment, error) {
	target := fmt.Sprintf("%s/projects/%s/merge_requests/%d/notes", g.API, url.PathEscape(g.Project), number)

	var reply gitlabNote
	if err := g.Client.sendAction(ctx, http.MethodPost, target, nil, map[string]any{"body": body}, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}

// ReplyToThread antwoordt op een discussie van een merge request op GitLab: bij een gesprek op een regel en bij een gesprek onder de
// request.
func (g *GitLabAdapter) ReplyToThread(ctx context.Context, number int, thread RequestThread, body string) (RequestComment, error) {
	if strings.TrimSpace(thread.ID) == "" {
		return RequestComment{}, &RejectedError{Status: http.StatusBadRequest, Message: "the conversation has no id"}
	}

	target := fmt.Sprintf("%s/projects/%s/merge_requests/%d/discussions/%s/notes", g.API, url.PathEscape(g.Project), number, url.PathEscape(thread.ID))

	var reply gitlabNote
	if err := g.Client.sendAction(ctx, http.MethodPost, target, nil, map[string]any{"body": body}, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}
