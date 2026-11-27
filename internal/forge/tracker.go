package forge

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Een issue lezen bij een tracker buiten de forge (roadmap H12): Jira Cloud, Jira Data Center en Linear. Alleen lezen, met
// een eigen sleutel per host. Elk verzoek gaat door een Client met de bescherming van safe.go: geen redirect naar een andere
// host, en geen privé-adres tenzij de gebruiker dat voor deze tracker toestond.

// TrackerKind is welke tracker het is.
type TrackerKind string

// De trackers die de app kan lezen.
const (
	// JiraCloud is Jira Cloud: REST API 3, met e-mail en API-token (Basic).
	JiraCloud TrackerKind = "jira-cloud"
	// JiraDataCenter is Jira Data Center of Server: REST API 2, met een persoonlijk token (Bearer).
	JiraDataCenter TrackerKind = "jira-dc"
	// Linear is Linear: een GraphQL-vraag met een API-sleutel.
	Linear TrackerKind = "linear"
)

// LinearEndpoint is het adres van de GraphQL-API van Linear.
const LinearEndpoint = "https://api.linear.app/graphql"

// ValidTrackerKind zegt of kind een tracker is die de app kan lezen.
func ValidTrackerKind(kind TrackerKind) bool {
	return kind == JiraCloud || kind == JiraDataCenter || kind == Linear
}

// TrackerIssue is een issue zoals een tracker hem geeft.
type TrackerIssue struct {
	Key   string
	Title string
	// Body is de beschrijving als platte tekst; leeg als de tracker hem niet als tekst geeft (Jira Cloud).
	Body string
	// Status is de naam van de stand zoals de tracker hem toont, zoals "In Progress".
	Status string
	// Closed: de stand hoort bij een afgeronde issue.
	Closed bool
	// URL is de pagina bij de tracker; leeg als de tracker er geen geeft.
	URL string
}

// Tracker is de verbinding met één tracker.
type Tracker struct {
	Kind TrackerKind
	// Base is het adres van Jira, zoals https://acme.atlassian.net. Voor Linear is het leeg (dan geldt LinearEndpoint);
	// tests zetten hier het adres van een nagebootste server.
	Base string
	// Email hoort bij het API-token van Jira Cloud.
	Email string
	// Token is het API-token, het persoonlijke token of de API-sleutel. Het komt in geen foutmelding.
	Token string
	// AllowPrivate: de gebruiker liet een privé- of loopbackadres voor deze tracker toe.
	AllowPrivate bool
	HTTP         *http.Client
	UserAgent    string
}

// errTrackerSetup is de fout als de verbinding niet klopt: geen https, geen host, geen sleutel.
var errTrackerSetup = errors.New("tracker: needs an https address and a key")

// client maakt de Client voor deze tracker. Het token gaat als eigen Authorization-kop mee (Basic of de ruwe sleutel),
// niet als Bearer van de Client, dus Client.Token blijft leeg.
func (t Tracker) client() *Client {
	return &Client{HTTP: guardPrivate(t.HTTP, func(string) bool { return t.AllowPrivate }), UserAgent: t.UserAgent}
}

// ReadIssue leest de issue met sleutel key (PROJ-45). false als er geen is; ErrNoAccess bij een weigering.
func (t Tracker) ReadIssue(ctx context.Context, key string) (TrackerIssue, bool, error) {
	if t.Token == "" {
		return TrackerIssue{}, false, ErrNoAccess
	}

	switch t.Kind {
	case JiraCloud, JiraDataCenter:
		return t.readJira(ctx, key)
	case Linear:
		return t.readLinear(ctx, key)
	default:
		return TrackerIssue{}, false, errTrackerSetup
	}
}

func (t Tracker) readJira(ctx context.Context, key string) (TrackerIssue, bool, error) {
	base, err := url.Parse(strings.TrimRight(strings.TrimSpace(t.Base), "/"))
	if err != nil || base.Scheme != "https" || base.Host == "" {
		return TrackerIssue{}, false, errTrackerSetup
	}

	header := http.Header{}
	api, fields := "/rest/api/2/issue/", "summary,status,description"
	if t.Kind == JiraCloud {
		if t.Email == "" {
			return TrackerIssue{}, false, errTrackerSetup
		}
		// De beschrijving van API 3 is ADF, geen tekst: alleen titel en stand.
		api, fields = "/rest/api/3/issue/", "summary,status"
		header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(t.Email+":"+t.Token)))
	} else {
		header.Set("Authorization", "Bearer "+t.Token)
	}

	target := base.String() + api + url.PathEscape(key) + "?fields=" + url.QueryEscape(fields)

	var reply struct {
		Key    string `json:"key"`
		Fields struct {
			Summary     string `json:"summary"`
			Description any    `json:"description"`
			Status      struct {
				Name     string `json:"name"`
				Category struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"status"`
		} `json:"fields"`
	}
	if err := t.client().getJSON(ctx, target, header, &reply); err != nil {
		return trackerMissing(err)
	}

	issue := TrackerIssue{Key: reply.Key, Title: reply.Fields.Summary, Status: reply.Fields.Status.Name, Closed: reply.Fields.Status.Category.Key == "done"}
	if text, ok := reply.Fields.Description.(string); ok {
		issue.Body = text
	}
	if issue.Key == "" {
		issue.Key = key
	}

	return issue, true, nil
}

const linearQuery = `query($id: String!) { issue(id: $id) { identifier title description url state { name type } } }`

func (t Tracker) readLinear(ctx context.Context, key string) (TrackerIssue, bool, error) {
	body, err := json.Marshal(map[string]any{"query": linearQuery, "variables": map[string]string{"id": key}})
	if err != nil {
		return TrackerIssue{}, false, err
	}

	endpoint := t.Base
	if endpoint == "" {
		endpoint = LinearEndpoint
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return TrackerIssue{}, false, err
	}
	if req.URL.Scheme != "https" {
		return TrackerIssue{}, false, errTrackerSetup
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// Linear wil de sleutel zonder "Bearer".
	req.Header.Set("Authorization", t.Token)
	if t.UserAgent != "" {
		req.Header.Set("User-Agent", t.UserAgent)
	}

	client := t.client()
	resp, err := safeClient(client.HTTP).Do(req)
	if err != nil {
		return TrackerIssue{}, false, err
	}
	defer closeBody(resp.Body)

	if limit := client.rateLimit(resp); limit != nil {
		return TrackerIssue{}, false, limit
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return TrackerIssue{}, false, fmt.Errorf("tracker: het antwoord is half aangekomen: %w", err)
	}

	var reply struct {
		Data struct {
			Issue *struct {
				Identifier  string `json:"identifier"`
				Title       string `json:"title"`
				Description string `json:"description"`
				URL         string `json:"url"`
				State       struct {
					Name string `json:"name"`
					Type string `json:"type"`
				} `json:"state"`
			} `json:"issue"`
		} `json:"data"`
		Errors []struct {
			Message    string `json:"message"`
			Extensions struct {
				Code string `json:"code"`
				Type string `json:"type"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	// Linear antwoordt op een fout vaak met 400 en een body met "errors": die eerst lezen. Geen geldige JSON is bij een
	// fout van de server of een weigering niet erg (de statuscode beslist hieronder), bij een 200 wel.
	if err := json.Unmarshal(data, &reply); err != nil && resp.StatusCode == http.StatusOK {
		return TrackerIssue{}, false, fmt.Errorf("tracker: het antwoord is geen geldige JSON: %w", err)
	}

	for _, e := range reply.Errors {
		code := strings.ToUpper(e.Extensions.Code + " " + e.Extensions.Type)
		switch {
		case strings.Contains(code, "AUTHENTICATION") || strings.Contains(code, "FORBIDDEN"):
			return TrackerIssue{}, false, ErrNoAccess
		case strings.Contains(strings.ToLower(e.Message), "not found") || strings.Contains(code, "NOT_FOUND"):
			return TrackerIssue{}, false, nil
		}
	}

	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return TrackerIssue{}, false, ErrNoAccess
	case resp.StatusCode != http.StatusOK:
		return TrackerIssue{}, false, fmt.Errorf("tracker: HTTP %d", resp.StatusCode)
	case len(reply.Errors) > 0:
		return TrackerIssue{}, false, &RejectedError{Status: resp.StatusCode, Message: reply.Errors[0].Message}
	case reply.Data.Issue == nil:
		return TrackerIssue{}, false, nil
	}

	found := reply.Data.Issue

	return TrackerIssue{
		Key: found.Identifier, Title: found.Title, Body: found.Description, URL: found.URL, Status: found.State.Name,
		Closed: found.State.Type == "completed" || found.State.Type == "canceled",
	}, true, nil
}

// trackerMissing maakt van "niet gevonden" geen fout: een sleutel die er niet is, is gewoon een link.
func trackerMissing(err error) (TrackerIssue, bool, error) {
	if errors.Is(err, errNotFound) {
		return TrackerIssue{}, false, nil
	}

	return TrackerIssue{}, false, err
}

// closeBody sluit een antwoord dat al gelezen is. Een fout bij het sluiten verandert niets aan wat er gelezen is.
func closeBody(body io.Closer) {
	if err := body.Close(); err != nil {
		return
	}
}
