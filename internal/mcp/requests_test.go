package mcp

import (
	"context"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// De geheimen in deze tests worden pas bij het draaien in elkaar gezet, zodat er in de bron geen letterlijke sleutel of token staat: een
// scanner of reviewer ziet daar anders een lek in (ook als de waarde in twee stukken staat), en de test verliest er niets door. Ze hebben
// wel de vorm die redact.Secrets herkent: een voorvoegsel met een vaste lengte.
var (
	testAWSKey      = "AKIA" + strings.Repeat("A", 16)
	testGitHubToken = "ghp_" + strings.Repeat("x", 36)
)

// fakeRequests is de forge voor create_pull_request en comment_on_pull_request: hij onthoudt wat er gepost werd.
type fakeRequests struct {
	mu       sync.Mutex
	support  *services.PullRequestSupport
	existing bool
	err      error
	created  []services.PullRequestInput
	comments []string
}

func (f *fakeRequests) PullRequestSupport(context.Context, string) (services.PullRequestSupport, error) {
	if f.support != nil {
		return *f.support, nil
	}

	return services.PullRequestSupport{Supported: true, Name: "pull request", Host: "forge.example", HasToken: true}, nil
}

func (f *fakeRequests) CreatePullRequest(_ context.Context, _ string, input services.PullRequestInput) (services.PullRequestResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return services.PullRequestResult{}, f.err
	}
	f.created = append(f.created, input)

	return services.PullRequestResult{
		URL: "https://forge.example/team/app/pulls/7", Number: 7, Name: "pull request", Existing: f.existing, Warnings: []string{"label bug does not exist"},
	}, nil
}

func (f *fakeRequests) CommentOnRequest(_ context.Context, _ string, _ int, body string) (services.PostedComment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return services.PostedComment{}, f.err
	}
	f.comments = append(f.comments, body)

	return services.PostedComment{URL: "https://forge.example/team/app/pulls/7#c1"}, nil
}

func requestRepo(t *testing.T, forge *fakeRequests) *repo {
	t.Helper()

	r := newRepo(t)
	svc := r.tools.services
	svc.Requests = forge
	r.tools = NewTools(r.app, svc)

	return r
}

func TestCreatePullRequestTool(t *testing.T) {
	t.Parallel()

	forge := &fakeRequests{}
	r := requestRepo(t, forge)
	args := `{"base":"develop","title":"Add the thing","body":"Why it is needed. Key: ` + testAWSKey + `","draft":true}`

	// Uit is uit, en geweigerd is geweigerd: er gebeurt niets.
	if text, failed := r.call("create_pull_request", args); !failed || !strings.Contains(text, "turned off") || !strings.Contains(text, "Pull requests and comments") {
		t.Errorf("create_pull_request terwijl de groep uit staat: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Forge: true}
	if text, failed := r.call("create_pull_request", args); !failed || !strings.Contains(text, "refused") {
		t.Errorf("create_pull_request geweigerd: %v, %q", failed, text)
	}
	if len(forge.created) != 0 {
		t.Fatalf("een geweigerde actie opende toch een request: %+v", forge.created)
	}

	// Wat niet klopt, komt de gebruiker niet als vraag onder ogen.
	r.app.approve = true
	asked := len(r.app.asked)
	for name, bad := range map[string]string{
		"base ontbreekt":    `{"title":"x"}`,
		"titel leeg":        `{"base":"main","title":"  "}`,
		"titel te lang":     `{"base":"main","title":"` + strings.Repeat("x", maxRequestTitle+1) + `"}`,
		"tekst te lang":     `{"base":"main","title":"x","body":"` + strings.Repeat("y", maxRequestText+1) + `"}`,
		"onbekend argument": `{"base":"main","title":"x","reviewers":["a"]}`,
	} {
		if text, failed := r.call("create_pull_request", bad); !failed {
			t.Errorf("%s: create_pull_request lukte: %s", name, text)
		}
	}
	if len(r.app.asked) != asked {
		t.Errorf("een afgekeurde aanroep kwam toch als vraag bij de gebruiker: %+v", r.app.asked[asked:])
	}

	text := r.ok("create_pull_request", args)
	if !strings.Contains(text, "Opened pull request #7") || !strings.Contains(text, "/pulls/7") || !strings.Contains(text, "label bug does not exist") {
		t.Errorf("create_pull_request = %s", text)
	}
	if len(forge.created) != 1 {
		t.Fatalf("aangemaakt: %+v", forge.created)
	}
	input := forge.created[0]
	if input.Branch != "main" || input.Base != "develop" || input.Title != "Add the thing" || !input.Draft || strings.Contains(input.Body, testAWSKey) || !strings.Contains(input.Body, "Why it is needed.") {
		t.Errorf("invoer = %+v: de branch is de uitgecheckte, en geheimen horen uit de tekst", input)
	}

	// De vraag zegt dat er eerst gepusht wordt, en toont de tekst die naar de forge gaat.
	// Een push is niet terug te draaien en de request staat op de forge: ook bij een vertrouwde client vraagt de app het.
	question := r.app.asked[len(r.app.asked)-1]
	details := strings.Join(question.Details, "\n")
	if question.Title != "Open a pull request: Add the thing" || !strings.Contains(details, "First pushes main to the remote, never forced") || !strings.Contains(details, "into develop on forge.example") ||
		!strings.Contains(details, "As a draft.") || question.QuoteLabel != "Description" || !strings.Contains(question.Quote, "Why it is needed.") ||
		strings.Contains(question.Quote, testAWSKey) || !question.Danger || !question.Outward {
		t.Errorf("vraag = %+v", question)
	}

	// Bestond de request al, dan zegt de uitkomst dat.
	forge.existing = true
	if text := r.ok("create_pull_request", `{"base":"develop","title":"Again"}`); !strings.Contains(text, "already an open pull request") {
		t.Errorf("bestaande request = %s", text)
	}
}

func TestRequestActionsSayWhatCannotWorkBeforeAsking(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		support services.PullRequestSupport
		want    string
	}{
		"geen forge die de app kent": {services.PullRequestSupport{}, "forge_unsupported"},
		"geen token":                 {services.PullRequestSupport{Supported: true, Name: "pull request", Host: "forge.example"}, "forge_no_token"},
	} {
		support := test.support
		r := requestRepo(t, &fakeRequests{support: &support})
		r.app.actions = settings.MCPActions{Forge: true}
		r.app.approve = true

		for tool, args := range map[string]string{
			"create_pull_request":     `{"base":"main","title":"x"}`,
			"comment_on_pull_request": `{"number":3,"body":"x"}`,
		} {
			if text, failed := r.call(tool, args); !failed || !strings.Contains(text, test.want) {
				t.Errorf("%s, %s: %v, %q", name, tool, failed, text)
			}
		}
		if len(r.app.asked) != 0 {
			t.Errorf("%s: de gebruiker kreeg een vraag over iets dat niet kan: %+v", name, r.app.asked)
		}
	}
}

func TestCommentOnPullRequestTool(t *testing.T) {
	t.Parallel()

	forge := &fakeRequests{}
	r := requestRepo(t, forge)
	args := `{"number":7,"body":"Looks good. Token: ` + testGitHubToken + `"}`

	if text, failed := r.call("comment_on_pull_request", args); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("comment_on_pull_request terwijl de groep uit staat: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Forge: true}
	if text, failed := r.call("comment_on_pull_request", args); !failed || !strings.Contains(text, "refused") {
		t.Errorf("comment_on_pull_request geweigerd: %v, %q", failed, text)
	}
	if len(forge.comments) != 0 {
		t.Fatalf("een geweigerde actie plaatste toch een reactie: %v", forge.comments)
	}

	r.app.approve = true
	asked := len(r.app.asked)
	for name, bad := range map[string]string{
		"nummer ontbreekt": `{"body":"x"}`,
		"nummer nul":       `{"number":0,"body":"x"}`,
		"tekst leeg":       `{"number":7,"body":"  "}`,
		"tekst te lang":    `{"number":7,"body":"` + strings.Repeat("y", maxRequestText+1) + `"}`,
	} {
		if text, failed := r.call("comment_on_pull_request", bad); !failed {
			t.Errorf("%s: comment_on_pull_request lukte: %s", name, text)
		}
	}
	if len(r.app.asked) != asked {
		t.Error("een afgekeurde aanroep kwam toch als vraag bij de gebruiker")
	}

	if text := r.ok("comment_on_pull_request", args); !strings.Contains(text, "Posted a comment on pull request #7") || !strings.Contains(text, "#c1") {
		t.Errorf("comment_on_pull_request = %s", text)
	}
	if len(forge.comments) != 1 || !strings.HasPrefix(forge.comments[0], "Looks good.") || strings.Contains(forge.comments[0], testGitHubToken) {
		t.Errorf("geplaatst: %v: het token hoort uit de tekst", forge.comments)
	}
	question := r.app.asked[len(r.app.asked)-1]
	if question.Title != "Comment on pull request #7" || strings.Contains(strings.Join(question.Details, "\n"), testGitHubToken) {
		t.Errorf("vraag = %+v", question)
	}
}
