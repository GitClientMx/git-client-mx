package services

import (
	"context"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/textutil"
)

// RequestReviewer is een reviewer van een request, met wat hij vond: "pending", "approved", "changes" of "commented".
type RequestReviewer struct {
	Name    string `json:"name"`
	Verdict string `json:"verdict"`
}

// RequestInfo is de stand van de pull of merge request bij een branch (roadmap 55). Alleen lezen: reageren op een
// request of hem mergen doet de gebruiker op de forge.
type RequestInfo struct {
	// Supported: de forge achter de remote kan de app de request laten lezen. Onwaar is geen fout: een remote zonder
	// forge die de app kent, of een forge zonder dit.
	Supported bool `json:"supported"`
	// Found: er is een request met deze branch als bron.
	Found bool `json:"found"`
	// Name is "pull request" of "merge request".
	Name   string `json:"name"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	// State is "open", "merged" of "closed".
	State  string `json:"state"`
	Draft  bool   `json:"draft"`
	Author string `json:"author"`
	// Head en Base zijn de branches van de request.
	Head string `json:"head"`
	Base string `json:"base"`
	// HeadSHA is de tip van de bronbranch: wat de gebruiker zag toen hij besloot te mergen of goed te keuren.
	HeadSHA string `json:"headSha"`
	// Where is de repository op de forge ("codeberg.org/eigenaar/repo"), voor de bevestiging bij een handeling.
	Where     string            `json:"where"`
	Reviewers []RequestReviewer `json:"reviewers"`
	// Comments is het aantal opmerkingen op de request.
	Comments int `json:"comments"`
	// Mergeable is "ready", "conflicts", "blocked" of leeg als de forge het niet (of nog niet) zegt.
	Mergeable string `json:"mergeable"`
	// CI is "passed", "failed", "running" of leeg zonder CI.
	CI string `json:"ci"`
}

// PullRequestStatus zoekt de pull of merge request met branch als bron en geeft zijn stand: titel, status, reviewers,
// checks en of hij te mergen is. Er is geen token nodig voor een publieke repository; zonder toegang is de fout
// CodeForgeNoAccess. Staat er geen request, dan is Found onwaar.
func (s *ForgeService) PullRequestStatus(ctx context.Context, root, branch string) (RequestInfo, error) {
	if err := s.workspace.require(root); err != nil {
		return RequestInfo{}, err
	}
	if _, err := s.workspace.git.CheckBranchName(ctx, root, branch); err != nil {
		return RequestInfo{}, toError(err)
	}

	target := s.target(ctx, root)
	if target == nil {
		return RequestInfo{}, nil
	}
	reader, ok := target.adapter.(forge.RequestReader)
	if !ok {
		return RequestInfo{}, nil
	}

	info := RequestInfo{Supported: true, Name: forge.RequestName(target.kind), Reviewers: []RequestReviewer{}}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	status, found, err := reader.ReadPullRequest(ctx, branch)
	if err != nil {
		return RequestInfo{}, forgeRequestError(err)
	}
	if !found {
		return info, nil
	}

	info.Found = true
	info.Number, info.URL, info.Title = status.Number, status.URL, textutil.Clip(status.Title, 300)
	info.State, info.Draft, info.Author = string(status.State), status.Draft, status.Author
	info.Head, info.Base, info.HeadSHA, info.Where = status.Head, status.Base, status.HeadSHA, requestWhere(target)
	info.Comments, info.Mergeable, info.CI = status.Comments, string(status.Mergeable), string(status.CI)
	for _, reviewer := range status.Reviewers {
		info.Reviewers = append(info.Reviewers, RequestReviewer{Name: reviewer.Name, Verdict: string(reviewer.Verdict)})
	}

	return info, nil
}
