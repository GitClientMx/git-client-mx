package forge

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
)

// De opmerkingen op een pull request van Bitbucket Cloud: lezen en schrijven. Anders dan de andere forges kent Bitbucket
// antwoorden op elke opmerking, ook op een die niet bij een regel staat.

// bitbucketComment is een opmerking zoals Bitbucket hem geeft.
type bitbucketComment struct {
	ID      int64 `json:"id"`
	Content struct {
		Raw string `json:"raw"`
	} `json:"content"`
	User    bitbucketUser `json:"user"`
	Created string        `json:"created_on"`
	Links   struct {
		HTML struct {
			Href string `json:"href"`
		} `json:"html"`
	} `json:"links"`
	// Inline zegt bij welke regel: To in de nieuwe versie, From in de oude.
	Inline *struct {
		Path string `json:"path"`
		From *int   `json:"from"`
		To   *int   `json:"to"`
	} `json:"inline"`
	Parent *struct {
		ID int64 `json:"id"`
	} `json:"parent"`
	Deleted    bool      `json:"deleted"`
	Resolution *struct{} `json:"resolution"`
}

func (c bitbucketComment) comment() RequestComment {
	return RequestComment{
		ID: strconv.FormatInt(c.ID, 10), Author: c.User.name(), Body: c.Content.Raw, URL: c.Links.HTML.Href, Created: parseTime(c.Created),
	}
}

// ReadThreads geeft de gesprekken van een pull request. Een verwijderde opmerking valt weg; de antwoorden erop blijven.
func (b *BitbucketAdapter) ReadThreads(ctx context.Context, number int) ([]RequestThread, error) {
	var all []bitbucketComment
	for page := 1; page <= maxThreadPages; page++ {
		var reply bitbucketPage[bitbucketComment]
		target := fmt.Sprintf("%s/comments?pagelen=%d&page=%d", b.pullURL(number), threadPageSize, page)
		if err := b.Client.getJSON(ctx, target, nil, &reply); err != nil {
			return nil, err
		}
		all = append(all, reply.Values...)
		if len(reply.Values) < threadPageSize {
			break
		}
	}
	slices.SortStableFunc(all, func(x, y bitbucketComment) int { return parseTime(x.Created).Compare(parseTime(y.Created)) })

	byID := make(map[int64]bitbucketComment, len(all))
	for _, comment := range all {
		byID[comment.ID] = comment
	}
	// root loopt de ouders af; de grens houdt een kring in een vreemd antwoord tegen.
	root := func(comment bitbucketComment) bitbucketComment {
		for range len(all) {
			if comment.Parent == nil {
				break
			}
			parent, ok := byID[comment.Parent.ID]
			if !ok {
				break
			}
			comment = parent
		}

		return comment
	}

	var threads []RequestThread
	index := map[int64]int{}
	for _, comment := range all {
		if comment.Deleted {
			continue
		}
		first := root(comment)
		at, ok := index[first.ID]
		if !ok {
			thread := RequestThread{ID: strconv.FormatInt(first.ID, 10), Resolved: first.Resolution != nil}
			if first.Inline != nil {
				thread.Path, thread.Side = first.Inline.Path, SideNew
				switch {
				case first.Inline.To != nil:
					thread.Line = *first.Inline.To
				case first.Inline.From != nil:
					thread.Line, thread.Side = *first.Inline.From, SideOld
				}
			}
			at = len(threads)
			index[first.ID] = at
			threads = append(threads, thread)
		}
		threads[at].Comments = append(threads[at].Comments, comment.comment())
	}
	sortThreads(threads)

	return threads, nil
}

func (b *BitbucketAdapter) postComment(ctx context.Context, number int, body map[string]any) (RequestComment, error) {
	var reply bitbucketComment
	if err := b.Client.sendAction(ctx, http.MethodPost, b.pullURL(number)+"/comments", nil, body, &reply); err != nil {
		return RequestComment{}, err
	}

	return reply.comment(), nil
}

func bitbucketContent(text string) map[string]any {
	return map[string]any{"content": map[string]string{"raw": text}}
}

// CommentOnRequest zet een reactie onder een pull request.
func (b *BitbucketAdapter) CommentOnRequest(ctx context.Context, number int, body string) (RequestComment, error) {
	return b.postComment(ctx, number, bitbucketContent(body))
}

// ReplyToThread antwoordt op een gesprek, op een regel of onder de request.
func (b *BitbucketAdapter) ReplyToThread(ctx context.Context, number int, thread RequestThread, body string) (RequestComment, error) {
	parent, err := strconv.ParseInt(thread.ID, 10, 64)
	if err != nil {
		return b.CommentOnRequest(ctx, number, body)
	}
	reply := bitbucketContent(body)
	reply["parent"] = map[string]int64{"id": parent}

	return b.postComment(ctx, number, reply)
}

// CommentOnLine zet een reactie bij een regel. Is de branch verschoven sinds de gebruiker keek, dan staat de regel
// mogelijk ergens anders: dan weigert de app.
func (b *BitbucketAdapter) CommentOnLine(ctx context.Context, number int, comment LineComment) (RequestComment, error) {
	if comment.HeadSHA != "" {
		pull, err := b.readPull(ctx, number)
		if err != nil {
			return RequestComment{}, err
		}
		if err := unmoved(pull, comment.HeadSHA); err != nil {
			return RequestComment{}, err
		}
	}

	inline := map[string]any{"path": comment.Path}
	if comment.Side == SideOld {
		inline["from"] = comment.Line
	} else {
		inline["to"] = comment.Line
	}
	body := bitbucketContent(spanPrefix(comment))
	body["inline"] = inline

	return b.postComment(ctx, number, body)
}
