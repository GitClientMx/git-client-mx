package forge

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// De opmerkingen op een pull request van Azure DevOps. Alles is daar een thread, op een regel of onder de request; de
// threads bevatten ook meldingen van Azure zelf, en die toont de app niet.

type azurePosition struct {
	Line   int `json:"line"`
	Offset int `json:"offset"`
}

// azureContext zegt bij welke regels een thread staat: Right in de nieuwe versie, Left in de oude.
type azureContext struct {
	Path       string         `json:"filePath"`
	RightStart *azurePosition `json:"rightFileStart,omitempty"`
	RightEnd   *azurePosition `json:"rightFileEnd,omitempty"`
	LeftStart  *azurePosition `json:"leftFileStart,omitempty"`
	LeftEnd    *azurePosition `json:"leftFileEnd,omitempty"`
}

type azureComment struct {
	ID        int64       `json:"id"`
	Content   string      `json:"content"`
	Type      string      `json:"commentType"`
	Deleted   bool        `json:"isDeleted"`
	Published time.Time   `json:"publishedDate"`
	Author    azurePerson `json:"author"`
}

type azureThread struct {
	ID       int64          `json:"id"`
	Status   string         `json:"status"`
	Deleted  bool           `json:"isDeleted"`
	Context  *azureContext  `json:"threadContext"`
	Comments []azureComment `json:"comments"`
}

func (a *AzureAdapter) comment(number int, thread int64, c azureComment) RequestComment {
	return RequestComment{
		ID: strconv.FormatInt(thread, 10) + "." + strconv.FormatInt(c.ID, 10), Author: c.Author.Name, Body: c.Content,
		URL: a.pullPage(number) + "?discussionId=" + strconv.FormatInt(thread, 10), Created: c.Published,
	}
}

// ReadThreads geeft de gesprekken van een pull request.
func (a *AzureAdapter) ReadThreads(ctx context.Context, number int) ([]RequestThread, error) {
	var reply struct {
		Value []azureThread `json:"value"`
	}
	if err := a.Client.getJSON(ctx, a.pullURL(number)+"/threads?api-version="+azureVersion, nil, &reply); err != nil {
		return nil, err
	}

	var threads []RequestThread
	for _, raw := range reply.Value {
		raw.Comments = slices.DeleteFunc(raw.Comments, func(c azureComment) bool { return c.Deleted || c.Type != "text" })
		if raw.Deleted || len(raw.Comments) == 0 {
			continue
		}

		thread := RequestThread{
			ID:       strconv.FormatInt(raw.ID, 10),
			Resolved: raw.Status != "" && raw.Status != "unknown" && raw.Status != "active" && raw.Status != "pending",
		}
		if at := raw.Context; at != nil {
			thread.Path, thread.Side = strings.TrimPrefix(at.Path, "/"), SideNew
			switch {
			case at.RightEnd != nil:
				thread.Line = at.RightEnd.Line
			case at.LeftEnd != nil:
				thread.Line, thread.Side = at.LeftEnd.Line, SideOld
			}
		}
		for _, comment := range raw.Comments {
			thread.Comments = append(thread.Comments, a.comment(number, raw.ID, comment))
		}
		threads = append(threads, thread)
	}
	sortThreads(threads)

	return threads, nil
}

func (a *AzureAdapter) startThread(ctx context.Context, number int, body string, extra map[string]any) (RequestComment, error) {
	payload := map[string]any{"comments": []map[string]any{{"parentCommentId": 0, "content": body, "commentType": "text"}}}
	for key, value := range extra {
		payload[key] = value
	}

	var reply azureThread
	if err := a.change(ctx, http.MethodPost, a.pullURL(number)+"/threads", payload, &reply); err != nil {
		return RequestComment{}, err
	}
	var first azureComment
	if len(reply.Comments) > 0 {
		first = reply.Comments[0]
	}

	return a.comment(number, reply.ID, first), nil
}

// CommentOnRequest zet een reactie onder een pull request. Zonder status: een policy die om opgeloste opmerkingen
// vraagt, houdt de merge er niet om tegen.
func (a *AzureAdapter) CommentOnRequest(ctx context.Context, number int, body string) (RequestComment, error) {
	return a.startThread(ctx, number, body, nil)
}

// ReplyToThread antwoordt op een gesprek.
func (a *AzureAdapter) ReplyToThread(ctx context.Context, number int, thread RequestThread, body string) (RequestComment, error) {
	id, err := strconv.ParseInt(thread.ID, 10, 64)
	if err != nil {
		return a.CommentOnRequest(ctx, number, body)
	}

	var reply azureComment
	payload := map[string]any{"parentCommentId": 1, "content": body, "commentType": "text"}
	target := a.pullURL(number) + "/threads/" + strconv.FormatInt(id, 10) + "/comments"
	if err := a.change(ctx, http.MethodPost, target, payload, &reply); err != nil {
		return RequestComment{}, err
	}

	return a.comment(number, id, reply), nil
}

// CommentOnLine zet een reactie bij een of meer regels. Is de branch verschoven sinds de gebruiker keek, dan staat de
// regel mogelijk ergens anders: dan weigert de app.
func (a *AzureAdapter) CommentOnLine(ctx context.Context, number int, comment LineComment) (RequestComment, error) {
	if comment.HeadSHA != "" {
		if _, err := a.unmovedPull(ctx, number, comment.HeadSHA); err != nil {
			return RequestComment{}, err
		}
	}

	first := comment.Line
	if comment.StartLine > 0 && comment.StartLine < comment.Line {
		first = comment.StartLine
	}
	start, end := &azurePosition{Line: first, Offset: 1}, &azurePosition{Line: comment.Line, Offset: 1}
	at := azureContext{Path: "/" + comment.Path, RightStart: start, RightEnd: end}
	if comment.Side == SideOld {
		at = azureContext{Path: at.Path, LeftStart: start, LeftEnd: end}
	}

	return a.startThread(ctx, number, comment.Body, map[string]any{"status": "active", "threadContext": at})
}
