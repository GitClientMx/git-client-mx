package services

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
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

// IssueTracker is een tracker buiten de forge. URL bevat {id}, dat de hele sleutel wordt (PROJ-45). Met Kind leest de app
// ook de titel en de stand (zie TrackerDetails); de sleutel daarvoor staat in de kluis, per host.
type IssueTracker struct {
	Prefix string `json:"prefix"`
	URL    string `json:"url"`
	// Kind is "jira-cloud", "jira-dc" of "linear"; leeg voor alleen een link.
	Kind string `json:"kind"`
	// Base is het adres van Jira, zoals https://acme.atlassian.net; leeg voor Linear.
	Base string `json:"base"`
	// Email hoort bij het API-token van Jira Cloud.
	Email string `json:"email"`
	// AllowPrivate: de gebruiker bevestigde dat deze tracker op een privé-adres staat en de app er mag vragen.
	AllowPrivate bool `json:"allowPrivate"`
	// Key is de API-sleutel van de tracker die de gebruiker nu intikte. Alleen bij SaveTrackers: leeg laat de sleutel in de kluis staan, en
	// de app geeft hem nooit terug.
	Key string `json:"key"`
	// HasKey: er staat een sleutel voor de host van deze tracker in de kluis. Alleen in wat de app teruggeeft.
	HasKey bool `json:"hasKey"`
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
	main, err := s.workspace.mainWorktree(ctx, root)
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
		links.Trackers = append(links.Trackers, s.trackerOf(tracker))
	}

	return links, nil
}

// SaveTrackers bewaart de trackers van de repository in deze volgorde en geeft de lijst terug. Lege regels vallen weg.
// Een voorvoegsel is hoofdletters en cijfers (PROJ), uniek, en de URL is http of https en bevat {id}.
func (s *IssueService) SaveTrackers(ctx context.Context, root string, trackers []IssueTracker) ([]IssueTracker, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, err
	}

	var clean []settings.IssueTracker
	var pending []pendingToken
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

		saved := settings.IssueTracker{Prefix: prefix, URL: link}
		if tracker.Kind != "" {
			host, err := connection(&saved, tracker)
			if err != nil {
				return nil, err
			}
			if typed := strings.TrimSpace(tracker.Key); typed != "" {
				// De sleutel staat per host in de kluis: twee regels met dezelfde host en een andere sleutel zouden elkaar
				// stil overschrijven.
				i := slices.IndexFunc(pending, func(p pendingToken) bool { return p.host == host })

				switch {
				case i < 0:
					pending = append(pending, pendingToken{host: host, token: typed})
				case pending[i].token != typed:
					return nil, invalidArgument("there is one key per server: " + host + " has two different keys")
				}
				// Dezelfde sleutel nog eens: alleen het zetten in de kluis is dubbel, de regel zelf blijft.
			}
		}

		seen[prefix] = true
		clean = append(clean, saved)
	}
	if len(clean) > MaxIssueTrackers {
		return nil, invalidArgument("there are too many trackers")
	}

	// Pas na de controle van alle regels: een geweigerde regel laat de kluis zoals hij was.
	for _, p := range pending {
		if s.forge == nil {
			return nil, &Error{Code: CodeInternal, Detail: "tokens cannot be stored here"}
		}
		if err := s.forge.SetForgeToken(p.host, p.token); err != nil {
			return nil, err
		}
	}

	if err := s.store.SetIssueTrackers(main, clean); err != nil {
		return nil, toError(err)
	}

	return s.trackersOf(clean), nil
}

func (s *IssueService) trackersOf(list []settings.IssueTracker) []IssueTracker {
	out := make([]IssueTracker, 0, len(list))
	for _, tracker := range list {
		out = append(out, s.trackerOf(tracker))
	}

	return out
}

func (s *IssueService) trackerOf(tracker settings.IssueTracker) IssueTracker {
	out := IssueTracker{
		Prefix: tracker.Prefix, URL: tracker.URL, Kind: tracker.Kind, Base: tracker.Base, Email: tracker.Email, AllowPrivate: tracker.AllowPrivate,
	}
	if host, err := trackerHost(tracker); tracker.Kind != "" && err == nil && s.forge != nil && s.forge.vault != nil {
		out.HasKey = s.forge.vault.Get(host) != ""
	}

	return out
}

// pendingToken is een sleutel die na de controle van alle regels in de kluis komt.
type pendingToken struct{ host, token string }

// linearHost is de host van de GraphQL-API van Linear: onder deze naam staat de sleutel in de kluis.
const linearHost = "api.linear.app"

// trackerHost is de host waaronder de sleutel van de tracker in de kluis staat: die van Jira, of die van Linear.
func trackerHost(tracker settings.IssueTracker) (string, error) {
	if forge.TrackerKind(tracker.Kind) == forge.Linear {
		return linearHost, nil
	}

	base, err := url.Parse(tracker.Base)
	if err != nil || base.Host == "" {
		return "", invalidArgument("the Jira address must be an https address")
	}

	return forgeHost(base.Host)
}

// connection controleert de API-koppeling van tracker en zet haar in saved. Geeft de host van de sleutel.
func connection(saved *settings.IssueTracker, tracker IssueTracker) (string, error) {
	kind, prefix := forge.TrackerKind(strings.TrimSpace(tracker.Kind)), saved.Prefix
	if !forge.ValidTrackerKind(kind) {
		return "", invalidArgument("the connection for " + prefix + " must be Jira Cloud, Jira Data Center or Linear")
	}

	saved.Kind = string(kind)
	if kind != forge.Linear {
		saved.Base = strings.TrimRight(strings.TrimSpace(tracker.Base), "/")
		if parsed, err := url.Parse(saved.Base); err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" {
			return "", invalidArgument("the Jira address for " + prefix + " must be an https address, like https://acme.atlassian.net")
		}
		saved.AllowPrivate = tracker.AllowPrivate
	}
	if kind == forge.JiraCloud {
		saved.Email = strings.TrimSpace(tracker.Email)
		if saved.Email == "" || strings.ContainsAny(saved.Email, " \t\r\n") {
			return "", invalidArgument("Jira Cloud needs the e-mail address of your account for " + prefix)
		}
	}

	host, err := trackerHost(*saved)
	if err != nil {
		return "", err
	}
	if saved.Base != "" && forge.IsPrivateHost(host) && !saved.AllowPrivate {
		return "", invalidArgument("the address for " + prefix + " is on a private network: confirm that the app may ask it")
	}

	return host, nil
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
	// Key is de sleutel bij een tracker buiten de forge (PROJ-45); leeg bij een issue van de forge. Number is dan 0.
	Key string `json:"key"`
	// Status is de stand zoals de tracker hem toont ("In Progress"); leeg bij een issue van de forge.
	Status string `json:"status"`
	// Hidden: de titel of de beschrijving had tekens die niets laten zien maar die een model wel leest (textutil.Hidden). In Title en
	// Body staan ze zichtbaar, als ⟦U+202E⟧ of ⟦tags: "…"⟧; New agent waarschuwt de gebruiker.
	Hidden bool `json:"hidden"`
}

// issueText is de titel of de beschrijving van een issue zoals de app hem toont en aan een agent geeft: zonder geheimen, met onzichtbare
// tekens zichtbaar gemaakt, en hoogstens limit tekens.
func issueText(text string, limit int) string {
	return textutil.Clip(textutil.Reveal(redact.Secrets(text)), limit)
}

// trackerKey is een sleutel als PROJ-45.
var trackerKey = regexp.MustCompile(`^([A-Z][A-Z0-9]{1,9})-[0-9]{1,9}$`)

// TrackerDetails leest de issue met sleutel key (PROJ-45) bij de tracker met dat voorvoegsel, als de gebruiker daar een
// API-koppeling voor instelde. Zonder koppeling is Supported onwaar. De tekst gaat door redact.Secrets: hij komt van een
// derde en kan in een opdracht voor een agent terechtkomen. Zonder sleutel in de kluis, of bij een weigering (ook een
// 401), is de fout CodeForgeNoAccess.
func (s *IssueService) TrackerDetails(ctx context.Context, root, key string) (IssueDetails, error) {
	key = strings.ToUpper(strings.TrimSpace(key))
	match := trackerKey.FindStringSubmatch(key)
	if match == nil {
		return IssueDetails{}, invalidArgument("an issue key looks like PROJ-45")
	}

	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return IssueDetails{}, err
	}
	trackers, err := s.store.IssueTrackers(main)
	if err != nil {
		return IssueDetails{}, toError(err)
	}

	index := slices.IndexFunc(trackers, func(t settings.IssueTracker) bool { return t.Prefix == match[1] && t.Kind != "" })
	if index < 0 || s.forge == nil || s.forge.vault == nil {
		return IssueDetails{}, nil
	}
	tracker := trackers[index]

	host, err := trackerHost(tracker)
	if err != nil {
		return IssueDetails{}, err
	}
	linear := forge.TrackerKind(tracker.Kind) == forge.Linear
	connected := forge.Tracker{
		Kind: forge.TrackerKind(tracker.Kind), Base: tracker.Base, Email: tracker.Email, Token: s.forge.vault.Get(host),
		AllowPrivate: tracker.AllowPrivate && !linear, HTTP: s.forge.http, UserAgent: s.forge.userAgent,
	}
	if linear {
		// Het eindpunt van Linear is vast: een Base in de instellingen (met de hand bewerkt) telt niet, anders ging de sleutel
		// naar een andere server.
		connected.Base = ""
	}
	if s.forge.trackerBase != "" && linear {
		// Alleen in tests: een nagebootste server in plaats van api.linear.app, op een loopbackadres.
		connected.Base, connected.AllowPrivate = s.forge.trackerBase, true
	}

	ctx, cancel := context.WithTimeout(ctx, issueTimeout)
	defer cancel()

	issue, found, err := connected.ReadIssue(ctx, key)
	if err != nil {
		return IssueDetails{}, forgeRequestError(err)
	}
	if !found {
		return IssueDetails{Supported: true}, nil
	}

	link := issue.URL
	if link == "" {
		link = strings.Replace(tracker.URL, "{id}", key, 1)
	}
	state := "open"
	if issue.Closed {
		state = "closed"
	}

	return IssueDetails{
		Supported: true, Found: true, Key: key, URL: link, Title: issueText(issue.Title, 300), Body: issueText(issue.Body, maxIssueBody),
		State: state, Status: textutil.Clip(textutil.Reveal(issue.Status), 100), Hidden: textutil.HasHidden(issue.Title + issue.Body),
	}, nil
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
		Supported: true, Found: true, Number: issue.Number, URL: issue.URL, Title: issueText(issue.Title, 300),
		Body: issueText(issue.Body, maxIssueBody), State: string(issue.State), Author: textutil.Reveal(issue.Author),
		Hidden: textutil.HasHidden(issue.Title + issue.Body),
	}, nil
}
