package services

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/settings"
)

// Issues koppelen (roadmap 56): een verwijzing als #123 of PROJ-45 in een commitbericht is een link naar de issue. De
// app maakt er een link van, en haalt de titel en de beschrijving van #123 pas op als iemand erom vraagt. #123 hoort bij de forge van de remote; PROJ-45 bij een
// tracker die de gebruiker met een URL-sjabloon instelt, zoals Jira of Linear.

const (
	// MaxIssueTrackers is hoeveel trackers een repository hoogstens heeft.
	MaxIssueTrackers = 20
	maxTrackerURL    = 500
)

// issuePrefix is het deel voor het streepje van een sleutel zoals PROJ-45: hoofdletters en cijfers.
var issuePrefix = regexp.MustCompile(`^[A-Z][A-Z0-9]{1,9}$`)

// IssueTrackerStore bewaart per repository de trackers; in de desktop-app de instellingen.
type IssueTrackerStore interface {
	IssueTrackers(repository string) ([]settings.IssueTracker, error)
	SetIssueTrackers(repository string, trackers []settings.IssueTracker) error
}

// IssueTracker is een tracker buiten de forge. URL bevat {id}, dat de hele sleutel wordt (PROJ-45).
type IssueTracker struct {
	Prefix string `json:"prefix"`
	URL    string `json:"url"`
}

// IssueLinks is wat de weergave nodig heeft om verwijzingen in tekst klikbaar te maken.
type IssueLinks struct {
	// ForgeURL is het sjabloon voor #123 bij de forge van de remote, met {id} voor het nummer; leeg zonder forge.
	ForgeURL string `json:"forgeUrl"`
	// Trackers zijn de ingestelde trackers voor sleutels als PROJ-45.
	Trackers []IssueTracker `json:"trackers"`
}

// IssueService geeft de links van issues en bewaart de trackers per repository.
type IssueService struct {
	workspace *Workspace
	forge     *ForgeService
	store     IssueTrackerStore
}

// NewIssueService maakt een IssueService. forge mag nil zijn: dan is er geen sjabloon voor #123.
func NewIssueService(workspace *Workspace, forge *ForgeService, store IssueTrackerStore) *IssueService {
	return &IssueService{workspace: workspace, forge: forge, store: store}
}

// Links geeft de sjablonen voor de repository in root: voor #123 de issues van de forge, en de ingestelde trackers.
func (s *IssueService) Links(ctx context.Context, root string) (IssueLinks, error) {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return IssueLinks{}, err
	}

	links := IssueLinks{Trackers: []IssueTracker{}}
	if s.forge != nil {
		if target := s.forge.target(ctx, root); target != nil {
			if remote, ok := forge.ParseRemote(target.url); ok {
				links.ForgeURL = forge.IssueURL(target.kind, remote, "{id}")
			}
		}
	}

	trackers, err := s.store.IssueTrackers(main)
	if err != nil {
		return IssueLinks{}, toError(err)
	}
	for _, tracker := range trackers {
		links.Trackers = append(links.Trackers, IssueTracker{Prefix: tracker.Prefix, URL: tracker.URL})
	}

	return links, nil
}

// SaveTrackers bewaart de trackers van de repository in deze volgorde en geeft de lijst terug. Lege regels vallen weg.
// Een voorvoegsel is hoofdletters en cijfers (PROJ), uniek, en de URL is http of https en bevat {id}.
func (s *IssueService) SaveTrackers(ctx context.Context, root string, trackers []IssueTracker) ([]IssueTracker, error) {
	main, err := s.mainOf(ctx, root)
	if err != nil {
		return nil, err
	}

	var clean []settings.IssueTracker
	seen := map[string]bool{}
	for _, tracker := range trackers {
		prefix, link := strings.ToUpper(strings.TrimSpace(tracker.Prefix)), strings.TrimSpace(tracker.URL)
		if prefix == "" && link == "" {
			continue
		}

		switch {
		case !issuePrefix.MatchString(prefix):
			return nil, invalidArgument("the prefix " + prefix + " must be capital letters and digits, like PROJ")
		case seen[prefix]:
			return nil, invalidArgument("the prefix " + prefix + " is there twice")
		case len(link) > maxTrackerURL || strings.Count(link, "{id}") != 1:
			return nil, invalidArgument("the address for " + prefix + " must contain {id} once")
		}
		if parsed, err := url.Parse(strings.Replace(link, "{id}", "X", 1)); err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return nil, invalidArgument("the address for " + prefix + " must be an http or https address")
		}

		seen[prefix] = true
		clean = append(clean, settings.IssueTracker{Prefix: prefix, URL: link})
	}
	if len(clean) > MaxIssueTrackers {
		return nil, invalidArgument("there are too many trackers")
	}

	if err := s.store.SetIssueTrackers(main, clean); err != nil {
		return nil, toError(err)
	}

	return s.trackersOf(clean), nil
}

func (s *IssueService) trackersOf(list []settings.IssueTracker) []IssueTracker {
	out := make([]IssueTracker, 0, len(list))
	for _, tracker := range list {
		out = append(out, IssueTracker{Prefix: tracker.Prefix, URL: tracker.URL})
	}

	return out
}

// mainOf geeft de hoofdwerkmap van de repository van root: de plek waar de instellingen bij horen.
func (s *IssueService) mainOf(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", &Error{Code: CodeNotFound, Detail: root}
	}

	return worktrees[0].Path, nil
}

// maxIssueBody is hoeveel tekens van de beschrijving van een issue meekomen.
const (
	maxIssueBody   = 20000
	maxIssueNumber = 9_999_999
	issueTimeout   = 20 * time.Second
)

// IssueDetails is een issue zoals de forge hem geeft (roadmap 56): voor de tooltip bij #123 en voor New agent from issue.
type IssueDetails struct {
	// Supported: de forge achter de remote kan de app een issue laten lezen. Onwaar is geen fout: een remote zonder
	// forge die de app kent, of een forge zonder dit; de verwijzing blijft dan een gewone link.
	Supported bool `json:"supported"`
	// Found: er is een issue met dit nummer.
	Found  bool   `json:"found"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	// Body is de beschrijving, afgekapt als hij erg lang is.
	Body string `json:"body"`
	// State is "open" of "closed".
	State  string `json:"state"`
	Author string `json:"author"`
}

// Details leest issue number bij de forge van de remote van root: GitHub, GitLab, en Forgejo of Gitea (ook Codeberg).
// Er is geen token nodig voor een publieke repository; zonder toegang is de fout CodeForgeNoAccess. Een issue die er
// niet is, geeft Found onwaar.
func (s *IssueService) Details(ctx context.Context, root string, number int) (IssueDetails, error) {
	if err := s.workspace.require(root); err != nil {
		return IssueDetails{}, err
	}
	if number < 1 || number > maxIssueNumber {
		return IssueDetails{}, invalidArgument("an issue number is a positive number")
	}
	if s.forge == nil {
		return IssueDetails{}, nil
	}

	target := s.forge.target(ctx, root)
	if target == nil {
		return IssueDetails{}, nil
	}
	reader, ok := target.adapter.(forge.IssueReader)
	if !ok {
		return IssueDetails{}, nil
	}

	ctx, cancel := context.WithTimeout(ctx, issueTimeout)
	defer cancel()

	issue, found, err := reader.ReadIssue(ctx, number)
	if err != nil {
		return IssueDetails{}, forgeRequestError(err)
	}
	if !found {
		return IssueDetails{Supported: true}, nil
	}

	return IssueDetails{
		Supported: true, Found: true, Number: issue.Number, URL: issue.URL, Title: cutText(issue.Title, 300),
		Body: cutText(issue.Body, maxIssueBody), State: string(issue.State), Author: issue.Author,
	}, nil
}
