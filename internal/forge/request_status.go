package forge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Een bestaande pull of merge request volgen (roadmap 55): bij een branch de request die erbij hoort, met zijn status.
// Alleen lezen. Elke forge heeft een eigen model (reviews, threads, conceptstatus); RequestStatus is het deel dat ze
// delen, en een forge levert alleen wat hij kan.

// RequestState is waar een request staat.
type RequestState string

// De standen van een request.
const (
	RequestOpen   RequestState = "open"
	RequestMerged RequestState = "merged"
	RequestClosed RequestState = "closed"
)

// Mergeability zegt of een open request nu te mergen is.
type Mergeability string

// De uitkomsten. MergeUnknown is ook wat een forge zegt zolang hij het nog uitrekent.
const (
	MergeUnknown   Mergeability = ""
	MergeReady     Mergeability = "ready"
	MergeConflicts Mergeability = "conflicts"
	// MergeBlocked is: te mergen zonder conflict, maar iets houdt het tegen (een check, een review, een concept).
	MergeBlocked Mergeability = "blocked"
)

// Verdict is wat een reviewer vond.
type Verdict string

// De oordelen van een reviewer.
const (
	// VerdictPending: gevraagd, nog niet gereageerd.
	VerdictPending   Verdict = "pending"
	VerdictApproved  Verdict = "approved"
	VerdictChanges   Verdict = "changes"
	VerdictCommented Verdict = "commented"
)

// Reviewer is iemand die om review gevraagd is of al reageerde.
type Reviewer struct {
	Name    string
	Verdict Verdict
}

// RequestStatus is de stand van een pull of merge request.
type RequestStatus struct {
	Number int
	// URL is de pagina op de forge.
	URL   string
	Title string
	State RequestState
	// Draft: nog niet klaar voor review.
	Draft  bool
	Author string
	// Head en Base zijn de branches; HeadSHA is de commit waarop de checks draaien.
	Head    string
	Base    string
	HeadSHA string
	// Reviewers zijn de gevraagde en de reagerende reviewers, elk één keer.
	Reviewers []Reviewer
	// Comments is het aantal opmerkingen op de request (zonder de reviews zelf).
	Comments int
	// Mergeable zegt of de request te mergen is; alleen zinvol bij RequestOpen.
	Mergeable Mergeability
	// CI is de uitslag van de checks op HeadSHA.
	CI CIState
}

// RequestReader is een Adapter die ook de request bij een branch kan lezen. Een forge die dat niet kan (Azure DevOps),
// levert hem niet.
type RequestReader interface {
	Adapter
	// ReadPullRequest geeft de request waarvan head de bronbranch is: de open als die er is, anders de laatst
	// bijgewerkte. false als er geen is. ErrNoAccess bij een weigering.
	ReadPullRequest(ctx context.Context, head string) (RequestStatus, bool, error)
}

// maxReviews is hoeveel reviews of opmerkingen per request gelezen worden.
const maxReviews = 100

// addVerdict zet een reviewer in de lijst, of verandert zijn oordeel als dat zwaarder weegt: een goedkeuring of
// verzoek om wijzigingen gaat voor een opmerking, en een opmerking voor "gevraagd".
func addVerdict(list []Reviewer, name string, verdict Verdict) []Reviewer {
	if name == "" {
		return list
	}

	weight := func(v Verdict) int {
		switch v {
		case VerdictApproved, VerdictChanges:
			return 3
		case VerdictCommented:
			return 2
		default:
			return 1
		}
	}

	if index := slices.IndexFunc(list, func(r Reviewer) bool { return strings.EqualFold(r.Name, name) }); index >= 0 {
		if weight(verdict) >= weight(list[index].Verdict) {
			list[index].Verdict = verdict
		}

		return list
	}

	return append(list, Reviewer{Name: name, Verdict: verdict})
}

// latestVerdicts leest reviews in de volgorde van de forge (oud naar nieuw): het laatste oordeel van een reviewer
// telt, behalve dat een opmerking een eerder oordeel niet wegneemt. Ingetrokken reviews tellen niet.
func latestVerdicts(list []Reviewer, reviews []reviewReply) []Reviewer {
	for _, review := range reviews {
		var verdict Verdict
		switch strings.ToUpper(review.State) {
		case "APPROVED":
			verdict = VerdictApproved
		case "CHANGES_REQUESTED", "REQUEST_CHANGES":
			verdict = VerdictChanges
		case "COMMENTED", "COMMENT":
			verdict = VerdictCommented
		default:
			continue
		}
		if review.Dismissed {
			continue
		}

		index := slices.IndexFunc(list, func(r Reviewer) bool { return strings.EqualFold(r.Name, review.User) })
		switch {
		case index < 0:
			list = append(list, Reviewer{Name: review.User, Verdict: verdict})
		case verdict != VerdictCommented || list[index].Verdict == VerdictPending || list[index].Verdict == VerdictCommented:
			list[index].Verdict = verdict
		}
	}

	return list
}

// reviewReply is één review zoals GitHub en Forgejo hem geven, zonder hun verschillen.
type reviewReply struct {
	User      string
	State     string
	Dismissed bool
}

// pickRequest kiest uit de lijst van de forge (nieuwste eerst) de open request, of anders de eerste.
func pickRequest[T any](list []T, open func(T) bool) (T, bool) {
	var zero T
	if len(list) == 0 {
		return zero, false
	}
	if index := slices.IndexFunc(list, open); index >= 0 {
		return list[index], true
	}

	return list[0], true
}

// ReadPullRequest leest de pull request van head op GitHub. De forge zoekt op "eigenaar:branch", dus een request
// vanuit een fork van iemand anders is niet te vinden.
func (g *GitHubAdapter) ReadPullRequest(ctx context.Context, head string) (RequestStatus, bool, error) {
	base := fmt.Sprintf("%s/repos/%s/%s", g.API, url.PathEscape(g.Owner), url.PathEscape(g.Repo))
	query := url.Values{"state": {"all"}, "head": {g.Owner + ":" + head}, "sort": {"updated"}, "direction": {"desc"}, "per_page": {"10"}}

	var list []struct {
		Number int `json:"number"`
	}
	if err := g.Client.getJSON(ctx, base+"/pulls?"+query.Encode(), githubHeader, &list); err != nil {
		return RequestStatus{}, false, err
	}
	if len(list) == 0 {
		return RequestStatus{}, false, nil
	}

	// De lijst geeft de open niet eerst: de enkele pull geeft ook mergeable_state en het aantal opmerkingen.
	var chosen *githubPull
	for _, item := range list {
		var pull githubPull
		if err := g.Client.getJSON(ctx, fmt.Sprintf("%s/pulls/%d", base, item.Number), githubHeader, &pull); err != nil {
			return RequestStatus{}, false, err
		}
		if chosen == nil {
			chosen = &pull
		}
		if pull.State == "open" {
			chosen = &pull

			break
		}
	}
	state := *chosen

	status := RequestStatus{
		Number: state.Number, URL: state.URL, Title: state.Title, Draft: state.Draft, Author: state.User.Login,
		Head: state.Head.Ref, Base: state.Base.Ref, HeadSHA: state.Head.SHA, Comments: state.Comments + state.ReviewComments,
	}
	switch {
	case state.Merged:
		status.State = RequestMerged
	case state.State == "open":
		status.State = RequestOpen
		status.Mergeable = githubMergeability(state.MergeableState)
	default:
		status.State = RequestClosed
	}

	for _, reviewer := range state.RequestedReviewers {
		status.Reviewers = addVerdict(status.Reviewers, reviewer.Login, VerdictPending)
	}

	var reviews []struct {
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		State string `json:"state"`
	}
	if err := g.Client.getJSON(ctx, fmt.Sprintf("%s/pulls/%d/reviews?per_page=%d", base, state.Number, maxReviews), githubHeader, &reviews); err == nil {
		replies := make([]reviewReply, 0, len(reviews))
		for _, review := range reviews {
			replies = append(replies, reviewReply{User: review.User.Login, State: review.State, Dismissed: strings.EqualFold(review.State, "DISMISSED")})
		}
		status.Reviewers = latestVerdicts(status.Reviewers, replies)
	}

	status.CI = readCI(ctx, g, status.HeadSHA)

	return status, true, nil
}

// githubPull is de pull request zoals GitHub hem geeft.
type githubPull struct {
	Number         int    `json:"number"`
	URL            string `json:"html_url"`
	Title          string `json:"title"`
	State          string `json:"state"`
	Draft          bool   `json:"draft"`
	Merged         bool   `json:"merged"`
	MergeableState string `json:"mergeable_state"`
	Comments       int    `json:"comments"`
	ReviewComments int    `json:"review_comments"`
	User           struct {
		Login string `json:"login"`
	} `json:"user"`
	Head struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
	RequestedReviewers []struct {
		Login string `json:"login"`
	} `json:"requested_reviewers"`
}

// githubMergeability vertaalt mergeable_state: clean en has_hooks zijn klaar, dirty is een conflict, de rest houdt het
// tegen. "unknown" betekent dat GitHub het nog uitrekent.
func githubMergeability(state string) Mergeability {
	switch state {
	case "clean", "has_hooks":
		return MergeReady
	case "dirty":
		return MergeConflicts
	case "blocked", "behind", "unstable", "draft":
		return MergeBlocked
	default:
		return MergeUnknown
	}
}

// ReadPullRequest leest de merge request van head op GitLab.
func (g *GitLabAdapter) ReadPullRequest(ctx context.Context, head string) (RequestStatus, bool, error) {
	base := fmt.Sprintf("%s/projects/%s/merge_requests", g.API, url.PathEscape(g.Project))
	query := url.Values{"state": {"all"}, "source_branch": {head}, "order_by": {"updated_at"}, "sort": {"desc"}, "per_page": {"10"}}

	var list []struct {
		IID   int    `json:"iid"`
		State string `json:"state"`
	}
	if err := g.Client.getJSON(ctx, base+"?"+query.Encode(), nil, &list); err != nil {
		return RequestStatus{}, false, err
	}
	chosen, found := pickRequest(list, func(item struct {
		IID   int    `json:"iid"`
		State string `json:"state"`
	}) bool {
		return item.State == "opened"
	})
	if !found {
		return RequestStatus{}, false, nil
	}

	var mr struct {
		IID                 int    `json:"iid"`
		URL                 string `json:"web_url"`
		Title               string `json:"title"`
		State               string `json:"state"`
		Draft               bool   `json:"draft"`
		SHA                 string `json:"sha"`
		SourceBranch        string `json:"source_branch"`
		TargetBranch        string `json:"target_branch"`
		Notes               int    `json:"user_notes_count"`
		DetailedMergeStatus string `json:"detailed_merge_status"`
		HasConflicts        bool   `json:"has_conflicts"`
		Author              struct {
			Username string `json:"username"`
		} `json:"author"`
		Reviewers []struct {
			Username string `json:"username"`
		} `json:"reviewers"`
	}
	if err := g.Client.getJSON(ctx, fmt.Sprintf("%s/%d", base, chosen.IID), nil, &mr); err != nil {
		return RequestStatus{}, false, err
	}

	status := RequestStatus{
		Number: mr.IID, URL: mr.URL, Title: mr.Title, Draft: mr.Draft, Author: mr.Author.Username,
		Head: mr.SourceBranch, Base: mr.TargetBranch, HeadSHA: mr.SHA, Comments: mr.Notes,
	}
	switch mr.State {
	case "opened":
		status.State = RequestOpen
		status.Mergeable = gitlabMergeability(mr.DetailedMergeStatus, mr.HasConflicts)
	case "merged":
		status.State = RequestMerged
	default:
		status.State = RequestClosed
	}

	for _, reviewer := range mr.Reviewers {
		status.Reviewers = addVerdict(status.Reviewers, reviewer.Username, VerdictPending)
	}

	var approvals struct {
		ApprovedBy []struct {
			User struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"approved_by"`
	}
	if err := g.Client.getJSON(ctx, fmt.Sprintf("%s/%d/approvals", base, mr.IID), nil, &approvals); err == nil {
		for _, approval := range approvals.ApprovedBy {
			status.Reviewers = addVerdict(status.Reviewers, approval.User.Username, VerdictApproved)
		}
	}

	status.CI = readCI(ctx, g, status.HeadSHA)

	return status, true, nil
}

// gitlabMergeability vertaalt detailed_merge_status: mergeable is klaar, conflict een conflict, checking en unchecked
// zijn nog onbekend, en al het andere (een pipeline, een goedkeuring, een concept, open discussies) houdt het tegen.
func gitlabMergeability(status string, conflicts bool) Mergeability {
	switch {
	case conflicts || status == "conflict":
		return MergeConflicts
	case status == "mergeable":
		return MergeReady
	case status == "" || status == "checking" || status == "unchecked":
		return MergeUnknown
	default:
		return MergeBlocked
	}
}

// ReadPullRequest leest de pull request van head op Forgejo of Gitea. Die API kent geen filter op bronbranch: de app
// leest de laatst bijgewerkte requests en kiest er één.
func (f *ForgejoAdapter) ReadPullRequest(ctx context.Context, head string) (RequestStatus, bool, error) {
	base := fmt.Sprintf("%s/repos/%s/%s", f.API, url.PathEscape(f.Owner), url.PathEscape(f.Repo))

	type pull struct {
		Number    int    `json:"number"`
		URL       string `json:"html_url"`
		Title     string `json:"title"`
		State     string `json:"state"`
		Draft     bool   `json:"draft"`
		Merged    bool   `json:"merged"`
		Mergeable bool   `json:"mergeable"`
		Comments  int    `json:"comments"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
			// Label is "branch" voor een request uit dezelfde repository en "eigenaar:branch" uit een fork.
			Label string `json:"label"`
			SHA   string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
		RequestedReviewers []struct {
			Login string `json:"login"`
		} `json:"requested_reviewers"`
	}

	var list []pull
	if err := f.Client.getJSON(ctx, base+"/pulls?state=all&sort=recentupdate&limit=50", nil, &list); err != nil {
		return RequestStatus{}, false, err
	}
	// Is een request gemerged en de branch weggehaald, dan zet Forgejo ref op "refs/pull/N/head"; de naam van de branch staat
	// dan alleen nog in label (zo gezien op Codeberg).
	headName := func(p pull) string {
		if strings.HasPrefix(p.Head.Ref, "refs/pull/") && p.Head.Label != "" && !strings.Contains(p.Head.Label, ":") {
			return p.Head.Label
		}

		return p.Head.Ref
	}
	list = slices.DeleteFunc(list, func(p pull) bool { return headName(p) != head })

	chosen, found := pickRequest(list, func(p pull) bool { return p.State == "open" })
	if !found {
		return RequestStatus{}, false, nil
	}

	status := RequestStatus{
		Number: chosen.Number, URL: chosen.URL, Title: chosen.Title, Author: chosen.User.Login, Head: headName(chosen), Base: chosen.Base.Ref,
		HeadSHA: chosen.Head.SHA, Comments: chosen.Comments,
		// Forgejo en Gitea maken een concept van het voorvoegsel "WIP:" of "Draft:" in de titel.
		Draft: chosen.Draft || hasDraftPrefix(chosen.Title),
	}
	switch {
	case chosen.Merged:
		status.State = RequestMerged
	case chosen.State == "open":
		status.State = RequestOpen
		status.Mergeable = MergeConflicts
		if chosen.Mergeable {
			status.Mergeable = MergeReady
			if status.Draft {
				status.Mergeable = MergeBlocked
			}
		}
	default:
		status.State = RequestClosed
	}

	for _, reviewer := range chosen.RequestedReviewers {
		status.Reviewers = addVerdict(status.Reviewers, reviewer.Login, VerdictPending)
	}

	type verdict struct {
		User struct {
			Login string `json:"login"`
		} `json:"user"`
		State     string `json:"state"`
		Dismissed bool   `json:"dismissed"`
	}
	// Van oud naar nieuw, dus alle pagina's: bij afkappen vallen juist de laatste oordelen weg.
	reviews, err := pagedJSON[verdict](ctx, f.Client, fmt.Sprintf("%s/pulls/%d/reviews?limit=%d", base, chosen.Number, listPageSize), nil, listPageSize)
	if err == nil {
		replies := make([]reviewReply, 0, len(reviews))
		for _, review := range reviews {
			replies = append(replies, reviewReply{User: review.User.Login, State: review.State, Dismissed: review.Dismissed})
		}
		status.Reviewers = latestVerdicts(status.Reviewers, replies)
	}

	status.CI = readCI(ctx, f, status.HeadSHA)

	return status, true, nil
}

// hasDraftPrefix zegt of een titel met "WIP:" of "Draft:" begint, hoe de forges die een concept maken het schrijven.
func hasDraftPrefix(title string) bool {
	lower := strings.ToLower(strings.TrimSpace(title))

	return strings.HasPrefix(lower, "wip:") || strings.HasPrefix(lower, "draft:") || strings.HasPrefix(lower, "[wip]")
}

// readCI geeft de CI-uitslag van sha, of CINone als de forge hem niet gaf: een request zonder CI of een tijdelijke
// fout mag de rest van de status niet wegnemen.
func readCI(ctx context.Context, adapter Adapter, sha string) CIState {
	if sha == "" {
		return CINone
	}

	state, err := adapter.CIStatus(ctx, sha)
	if err != nil && !errors.Is(err, ErrNoAccess) {
		return CINone
	}

	return state
}
