package forge

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// De opmerkingen op een pull of merge request (roadmap 55): de gesprekken op een regel van de diff, en de losse opmerkingen
// onder de request. Alleen lezen. Elke forge heeft een eigen vorm; RequestThread is wat ze delen.

// ThreadSide zegt op welke kant van de diff een opmerking staat.
type ThreadSide string

// De kanten van een diff.
const (
	// SideNew is de nieuwe versie van het bestand (de regel zoals hij na de wijziging is).
	SideNew ThreadSide = "new"
	// SideOld is de oude versie (een verwijderde regel).
	SideOld ThreadSide = "old"
)

// RequestComment is één opmerking in een gesprek.
type RequestComment struct {
	ID      string
	Author  string
	Body    string
	URL     string
	Created time.Time
}

// RequestThread is een gesprek: een opmerking met de antwoorden erop, op een regel van een bestand, of (zonder Path)
// onder de request zelf.
type RequestThread struct {
	// ID is het kenmerk bij de forge; de aanroeper geeft het terug om een gesprek te kiezen.
	ID string
	// Path en Line zeggen waar het gesprek staat; leeg en 0 voor een opmerking onder de request.
	Path string
	Line int
	Side ThreadSide
	// Resolved: de forge zegt dat het gesprek is afgehandeld. GitHub geeft dat niet in zijn REST-API: daar is het altijd
	// onwaar, zonder dat het iets zegt.
	Resolved bool
	// Outdated: de regel staat er niet meer zoals de opmerking hem zag. Alleen GitHub zegt dat.
	Outdated bool
	// Comments zijn de opmerkingen, de oudste eerst; de eerste is de opmerking zelf.
	Comments []RequestComment
}

// CommentReader is een Adapter die ook de gesprekken van een request kan lezen. Een forge die dat niet kan, levert hem niet.
type CommentReader interface {
	Adapter
	// ReadThreads geeft de gesprekken van request number: eerst die op een bestand (op pad en regel), dan de losse
	// opmerkingen onder de request, op tijd. ErrNoAccess bij een weigering.
	ReadThreads(ctx context.Context, number int) ([]RequestThread, error)
}

const (
	// threadPageSize en maxThreadPages begrenzen hoeveel opmerkingen één lijst levert: 300 is ruim voor een gewone request.
	threadPageSize = 100
	maxThreadPages = 3
)

// sortThreads zet de gesprekken op een bestand eerst, op pad en regel, en daarna de opmerkingen onder de request, op tijd.
func sortThreads(threads []RequestThread) {
	slices.SortStableFunc(threads, func(a, b RequestThread) int {
		switch {
		case a.Path == "" && b.Path != "":
			return 1
		case a.Path != "" && b.Path == "":
			return -1
		case a.Path != "":
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line))
		default:
			return a.first().Created.Compare(b.first().Created)
		}
	})
}

func (t RequestThread) first() RequestComment {
	if len(t.Comments) == 0 {
		return RequestComment{}
	}

	return t.Comments[0]
}

// parseTime leest een tijd van een forge; een tijd die niet te lezen is, blijft de nul-tijd.
func parseTime(text string) time.Time {
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return time.Time{}
	}

	return parsed
}

// pagedJSON haalt pagina's van target op (met &page=N) tot er minder dan size terugkomen, hoogstens maxThreadPages. size is wat target
// per pagina vraagt, en hoogstens wat de forge geeft: anders lijkt een volle pagina de laatste.
func pagedJSON[T any](ctx context.Context, client *Client, target string, header map[string][]string, size int) ([]T, error) {
	var all []T

	for page := 1; page <= maxThreadPages; page++ {
		var batch []T
		if err := client.getJSON(ctx, fmt.Sprintf("%s&page=%d", target, page), header, &batch); err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < size {
			break
		}
	}

	return all, nil
}

// githubReview is een opmerking op een regel zoals GitHub hem geeft.
type githubReview struct {
	ID         int64  `json:"id"`
	InReplyTo  int64  `json:"in_reply_to_id"`
	Path       string `json:"path"`
	Line       *int   `json:"line"`
	OriginalLn *int   `json:"original_line"`
	Side       string `json:"side"`
	Body       string `json:"body"`
	URL        string `json:"html_url"`
	CreatedAt  string `json:"created_at"`
	User       struct {
		Login string `json:"login"`
	} `json:"user"`
}

// ReadThreads leest de gesprekken van pull request number op GitHub: de opmerkingen op een regel (die als antwoord op
// elkaar één gesprek zijn) en de opmerkingen onder de request.
func (g *GitHubAdapter) ReadThreads(ctx context.Context, number int) ([]RequestThread, error) {
	base := fmt.Sprintf("%s/repos/%s/%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo))

	inline, err := pagedJSON[githubReview](ctx, g.Client, fmt.Sprintf("%s/pulls/%d/comments?per_page=%d", base, number, threadPageSize), githubHeader, threadPageSize)
	if err != nil {
		return nil, err
	}

	threads := githubThreads(inline)

	conversation, err := pagedJSON[githubIssueComment](ctx, g.Client, fmt.Sprintf("%s/issues/%d/comments?per_page=%d", base, number, threadPageSize), githubHeader, threadPageSize)
	if err != nil {
		return nil, err
	}
	threads = append(threads, conversationThreads(conversation)...)

	sortThreads(threads)

	return threads, nil
}

// githubThreads maakt van de lijst opmerkingen op een regel gesprekken: een opmerking met in_reply_to_id hoort bij het
// gesprek van de opmerking waarop hij antwoordt, ook als dat zelf een antwoord is.
func githubThreads(comments []githubReview) []RequestThread {
	root := map[int64]int64{}
	index := map[int64]int{}
	var threads []RequestThread

	for _, c := range comments {
		parent := c.InReplyTo
		if top, known := root[parent]; known {
			parent = top
		}

		reply := RequestComment{ID: strconv.FormatInt(c.ID, 10), Author: c.User.Login, Body: c.Body, URL: c.URL, Created: parseTime(c.CreatedAt)}

		if at, found := index[parent]; found && parent != 0 {
			root[c.ID] = parent
			threads[at].Comments = append(threads[at].Comments, reply)

			continue
		}

		thread := RequestThread{ID: reply.ID, Path: c.Path, Side: SideNew, Comments: []RequestComment{reply}}
		switch {
		case c.Line != nil:
			thread.Line = *c.Line
		case c.OriginalLn != nil:
			// De regel is weg of verschoven: de opmerking wijst naar waar hij stond.
			thread.Line, thread.Outdated = *c.OriginalLn, true
		}
		if strings.EqualFold(c.Side, "LEFT") {
			thread.Side = SideOld
		}

		root[c.ID] = c.ID
		index[c.ID] = len(threads)
		threads = append(threads, thread)
	}

	return threads
}

// githubIssueComment is een opmerking onder een request, zoals GitHub, Forgejo en Gitea hem geven.
type githubIssueComment struct {
	ID        int64  `json:"id"`
	Body      string `json:"body"`
	URL       string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
}

// conversationThreads maakt van elke opmerking onder een request een eigen gesprek, zonder pad.
func conversationThreads(comments []githubIssueComment) []RequestThread {
	threads := make([]RequestThread, 0, len(comments))

	for _, c := range comments {
		id := strconv.FormatInt(c.ID, 10)
		threads = append(threads, RequestThread{
			ID:       "c" + id,
			Comments: []RequestComment{{ID: id, Author: c.User.Login, Body: c.Body, URL: c.URL, Created: parseTime(c.CreatedAt)}},
		})
	}

	return threads
}

// ReadThreads leest de gesprekken van pull request number op Forgejo, Gitea of Codeberg: de opmerkingen op een regel
// staan per review, en de losse opmerkingen onder de request bij de issue met hetzelfde nummer.
func (f *ForgejoAdapter) ReadThreads(ctx context.Context, number int) ([]RequestThread, error) {
	base := fmt.Sprintf("%s/repos/%s/%s", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))

	type reviewHead struct {
		ID            int64 `json:"id"`
		CommentsCount int   `json:"comments_count"`
	}
	reviews, err := pagedJSON[reviewHead](ctx, f.Client, fmt.Sprintf("%s/pulls/%d/reviews?limit=%d", base, number, listPageSize), nil, listPageSize)
	if err != nil {
		return nil, err
	}

	var inline []forgejoReview
	for _, review := range reviews {
		if review.CommentsCount == 0 {
			continue
		}

		var batch []forgejoReview
		if err := f.Client.getJSON(ctx, fmt.Sprintf("%s/pulls/%d/reviews/%d/comments", base, number, review.ID), nil, &batch); err != nil {
			return nil, err
		}
		inline = append(inline, batch...)
	}

	threads := forgejoThreads(inline)

	// Dit endpoint bladert niet: het kent geen page of limit en geeft alle reacties in één antwoord.
	var conversation []githubIssueComment
	if err := f.Client.getJSON(ctx, fmt.Sprintf("%s/issues/%d/comments", base, number), nil, &conversation); err != nil {
		return nil, err
	}
	threads = append(threads, conversationThreads(conversation)...)

	sortThreads(threads)

	return threads, nil
}

// forgejoReview is een opmerking op een regel zoals Forgejo en Gitea hem geven.
type forgejoReview struct {
	ID        int64  `json:"id"`
	Path      string `json:"path"`
	Position  int    `json:"position"`
	Body      string `json:"body"`
	URL       string `json:"html_url"`
	CreatedAt string `json:"created_at"`
	User      struct {
		Login string `json:"login"`
	} `json:"user"`
	Resolver *struct {
		Login string `json:"login"`
	} `json:"resolver"`
}

// forgejoThreads maakt gesprekken van de opmerkingen op een regel: Forgejo geeft een antwoord als een opmerking op
// dezelfde regel, dus opmerkingen met hetzelfde pad en dezelfde regel zijn één gesprek. Position is het regelnummer, negatief
// aan de oude kant. Het gesprek is afgehandeld als de eerste opmerking een resolver heeft.
func forgejoThreads(comments []forgejoReview) []RequestThread {
	slices.SortStableFunc(comments, func(a, b forgejoReview) int { return cmp.Compare(a.ID, b.ID) })

	index := map[string]int{}
	var threads []RequestThread

	for _, c := range comments {
		line, side := c.Position, SideNew
		if line < 0 {
			line, side = -line, SideOld
		}

		comment := RequestComment{ID: strconv.FormatInt(c.ID, 10), Author: c.User.Login, Body: c.Body, URL: c.URL, Created: parseTime(c.CreatedAt)}
		key := fmt.Sprintf("%s\x00%d\x00%s", c.Path, line, side)

		if at, found := index[key]; found {
			threads[at].Comments = append(threads[at].Comments, comment)

			continue
		}

		index[key] = len(threads)
		threads = append(threads, RequestThread{ID: comment.ID, Path: c.Path, Line: line, Side: side, Resolved: c.Resolver != nil, Comments: []RequestComment{comment}})
	}

	return threads
}

// ReadThreads leest de gesprekken van merge request number op GitLab: elke discussie is een gesprek, op een regel of onder
// de request. De opmerkingen die GitLab zelf maakt ("added 1 commit") tellen niet.
func (g *GitLabAdapter) ReadThreads(ctx context.Context, number int) ([]RequestThread, error) {
	target := fmt.Sprintf("%s/projects/%s/merge_requests/%d/discussions?per_page=%d", g.API, url.PathEscape(g.Project), number, threadPageSize)

	type note struct {
		ID         int64  `json:"id"`
		Body       string `json:"body"`
		System     bool   `json:"system"`
		CreatedAt  string `json:"created_at"`
		Resolvable bool   `json:"resolvable"`
		Resolved   bool   `json:"resolved"`
		Author     struct {
			Username string `json:"username"`
		} `json:"author"`
		Position *struct {
			NewPath string `json:"new_path"`
			OldPath string `json:"old_path"`
			NewLine *int   `json:"new_line"`
			OldLine *int   `json:"old_line"`
		} `json:"position"`
	}
	type discussion struct {
		ID    string `json:"id"`
		Notes []note `json:"notes"`
	}

	discussions, err := pagedJSON[discussion](ctx, g.Client, target, nil, threadPageSize)
	if err != nil {
		return nil, err
	}

	var threads []RequestThread
	for _, d := range discussions {
		var thread RequestThread

		resolvable, resolved := false, true
		for _, n := range d.Notes {
			if n.System {
				continue
			}
			if len(thread.Comments) == 0 {
				thread.ID = d.ID
				if n.Position != nil {
					switch {
					case n.Position.NewLine != nil:
						thread.Path, thread.Line, thread.Side = n.Position.NewPath, *n.Position.NewLine, SideNew
					case n.Position.OldLine != nil:
						thread.Path, thread.Line, thread.Side = n.Position.OldPath, *n.Position.OldLine, SideOld
					default:
						// Een opmerking op een bestand als geheel.
						thread.Path, thread.Side = cmp.Or(n.Position.NewPath, n.Position.OldPath), SideNew
					}
				}
			}
			if n.Resolvable {
				resolvable, resolved = true, resolved && n.Resolved
			}
			thread.Comments = append(thread.Comments, RequestComment{
				ID: strconv.FormatInt(n.ID, 10), Author: n.Author.Username, Body: n.Body, Created: parseTime(n.CreatedAt),
			})
		}

		if len(thread.Comments) > 0 {
			thread.Resolved = resolvable && resolved
			threads = append(threads, thread)
		}
	}

	sortThreads(threads)

	return threads, nil
}
