package mcp

import (
	"context"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// fakeForge is de forge achter de remote: het onthoudt wat gesloten werd.
type fakeForge struct {
	mu      sync.Mutex
	closed  []string
	created []services.IssueInput
	posted  []string
	err     error
	// assignee is aan wie de forge een nieuwe issue toewijst; leeg is niemand.
	assignee string
}

func (f *fakeForge) CreateIssue(_ context.Context, _ string, input services.IssueInput) (services.IssueResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return services.IssueResult{}, f.err
	}
	f.created = append(f.created, input)

	return services.IssueResult{URL: "https://forge.example/team/app/issues/21", Number: 21, Assignee: f.assignee}, nil
}

func (f *fakeForge) CloseIssue(_ context.Context, _ string, number int, comment string) (services.IssueResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return services.IssueResult{}, f.err
	}
	f.closed = append(f.closed, strings.TrimSpace(comment))

	return services.IssueResult{URL: "https://forge.example/team/app/issues/14", Number: number}, nil
}

func (f *fakeForge) CommentOnIssue(_ context.Context, _ string, number int, body string) (services.PostedComment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return services.PostedComment{}, f.err
	}
	f.posted = append(f.posted, body)

	return services.PostedComment{URL: "https://forge.example/team/app/issues/14#comment-9", Name: "issue"}, nil
}

func TestCloseIssueTool(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	if r.tools.Has("close_issue") {
		t.Fatal("close_issue hoort er zonder forge niet te zijn")
	}

	forge := &fakeForge{}
	svc := r.tools.services
	svc.Issues = forge
	r.tools = NewTools(r.app, svc)

	args := `{"number":14,"comment":"Fixed in 1a2b3c4."}`

	// Een actie: uit tenzij de gebruiker de groep aanzet, en dan nog met bevestiging.
	if text, failed := r.call("close_issue", args); !failed || !strings.Contains(text, "turned off") || !strings.Contains(text, "Create and close issues") {
		t.Errorf("close_issue while the group is off: %v, %q", failed, text)
	}

	r.app.actions = settings.MCPActions{Issues: true}
	if text, failed := r.call("close_issue", args); !failed || !strings.Contains(text, "refused") {
		t.Errorf("close_issue refused: %v, %q", failed, text)
	}
	if len(forge.closed) != 0 {
		t.Fatalf("een geweigerde actie sloot toch een issue: %v", forge.closed)
	}

	r.app.approve = true
	if text := r.ok("close_issue", args); !strings.Contains(text, "Closed issue #14") || !strings.Contains(text, "/issues/14") {
		t.Errorf("close_issue = %s", text)
	}
	if len(forge.closed) != 1 || forge.closed[0] != "Fixed in 1a2b3c4." {
		t.Errorf("de forge kreeg %v", forge.closed)
	}

	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Close issue #14" || asked.QuoteLabel != "Comment" || asked.Quote != "Fixed in 1a2b3c4." || !asked.Outward {
		t.Errorf("confirmation = %+v", asked)
	}
	if last := r.app.audited[len(r.app.audited)-1]; last.Tool != "close_issue" || last.Outcome != OutcomeDone {
		t.Errorf("audit = %+v", last)
	}

	// Zonder reactie kan ook.
	r.ok("close_issue", `{"number":15}`)
	if len(forge.closed) != 2 || forge.closed[1] != "" {
		t.Errorf("de forge kreeg %v", forge.closed)
	}

	for in, want := range map[string]string{
		`{"number":0}`:           "1 or higher",
		`{"comment":"x"}`:        "1 or higher",
		`{"number":1,"extra":1}`: "Invalid arguments",
	} {
		if text, failed := r.call("close_issue", in); !failed || !strings.Contains(text, want) {
			t.Errorf("close_issue(%s) = %v, %q; wil %q", in, failed, text, want)
		}
	}
}

func TestCloseIssueExplainsAMissingToken(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	svc := r.tools.services
	svc.Issues = &fakeForge{err: &services.Error{Code: services.CodeForgeNoToken}}
	r.tools = NewTools(r.app, svc)
	r.app.actions = settings.MCPActions{Issues: true}
	r.app.approve = true

	text, failed := r.call("close_issue", `{"number":14}`)
	if !failed || !strings.Contains(text, services.CodeForgeNoToken) || !strings.Contains(text, "only the user can sign in") {
		t.Errorf("zonder token: %v, %q", failed, text)
	}
	if last := r.app.audited[len(r.app.audited)-1]; last.Outcome != OutcomeFailed {
		t.Errorf("audit = %+v", last)
	}
}

func TestCreateIssueTool(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	if r.tools.Has("create_issue") {
		t.Fatal("create_issue hoort er zonder forge niet te zijn")
	}

	forge := &fakeForge{assignee: "martijn"}
	svc := r.tools.services
	svc.Issues = forge
	r.tools = NewTools(r.app, svc)

	args := `{"title":"  Crash on start  ","body":"Steps:\n1. open"}`

	if text, failed := r.call("create_issue", args); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("create_issue while the group is off: %v, %q", failed, text)
	}

	r.app.actions = settings.MCPActions{Issues: true}
	if text, failed := r.call("create_issue", args); !failed || !strings.Contains(text, "refused") {
		t.Errorf("create_issue refused: %v, %q", failed, text)
	}
	if len(forge.created) != 0 {
		t.Fatalf("een geweigerde actie maakte toch een issue: %v", forge.created)
	}

	r.app.approve = true
	if text := r.ok("create_issue", args); !strings.Contains(text, "Created issue #21 (assigned to martijn)") || !strings.Contains(text, "/issues/21") {
		t.Errorf("create_issue = %s", text)
	}
	if len(forge.created) != 1 || forge.created[0].Title != "Crash on start" || !strings.HasPrefix(forge.created[0].Body, "Steps:") {
		t.Errorf("de forge kreeg %+v", forge.created)
	}

	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Create issue: Crash on start" || asked.QuoteLabel != "Description" || !strings.HasPrefix(asked.Quote, "Steps:") ||
		!strings.Contains(asked.Details[0], "assigned to you") || !asked.Outward {
		t.Errorf("confirmation = %+v", asked)
	}
	if last := r.app.audited[len(r.app.audited)-1]; last.Tool != "create_issue" || last.Outcome != OutcomeDone {
		t.Errorf("audit = %+v", last)
	}

	// Alleen een titel kan ook; en wijst de forge niet toe, dan zegt het antwoord dat.
	forge.mu.Lock()
	forge.assignee = ""
	forge.mu.Unlock()
	if text := r.ok("create_issue", `{"title":"Only a title"}`); !strings.Contains(text, "not assigned to anyone") {
		t.Errorf("create_issue zonder toewijzing = %s", text)
	}
	if len(forge.created) != 2 || forge.created[1].Body != "" {
		t.Errorf("de forge kreeg %+v", forge.created)
	}

	for in, want := range map[string]string{
		`{"title":"   "}`:         "must not be empty",
		`{"body":"x"}`:            "must not be empty",
		`{"title":"a","extra":1}`: "Invalid arguments",
	} {
		if text, failed := r.call("create_issue", in); !failed || !strings.Contains(text, want) {
			t.Errorf("create_issue(%s) = %v, %q; wil %q", in, failed, text, want)
		}
	}
}

// Wat de bevestiging niet helemaal kan tonen, wordt niet uitgevoerd, en een geheim in de tekst gaat er niet mee naar de forge.
func TestIssueTextLongerThanTheDialogIsRefused(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	forge := &fakeForge{}
	svc := r.tools.services
	svc.Issues = forge
	r.tools = NewTools(r.app, svc)
	r.app.actions = settings.MCPActions{Issues: true}
	r.app.approve = true

	long := strings.Repeat("a", maxIssueText+1)
	if text, failed := r.call("create_issue", `{"title":"x","body":"`+long+`"}`); !failed || !strings.Contains(text, "too long") {
		t.Errorf("create_issue with a long body: %v, %q", failed, text)
	}
	if text, failed := r.call("close_issue", `{"number":3,"comment":"`+long+`"}`); !failed || !strings.Contains(text, "too long") {
		t.Errorf("close_issue with a long comment: %v, %q", failed, text)
	}
	if len(forge.created) != 0 || len(forge.closed) != 0 || len(r.app.asked) != 0 {
		t.Fatalf("a too long text reached the dialog or the forge: %+v %+v %d", forge.created, forge.closed, len(r.app.asked))
	}

	r.ok("create_issue", `{"title":"x","body":"token ghp_abcdefghijklmnopqrstuvwxyz0123456789"}`)
	if got := forge.created[0].Body; strings.Contains(got, "ghp_") {
		t.Errorf("the body kept its secret: %q", got)
	}
}

func TestCommentOnIssueTool(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	if r.tools.Has("comment_on_issue") {
		t.Fatal("comment_on_issue hoort er zonder forge niet te zijn")
	}

	forge := &fakeForge{}
	svc := r.tools.services
	svc.Issues = forge
	r.tools = NewTools(r.app, svc)

	args := `{"number":14,"body":"  Voortgang: de adapters staan.  "}`

	if text, failed := r.call("comment_on_issue", args); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("comment_on_issue while the group is off: %v, %q", failed, text)
	}

	// Zonder goedkeuring gebeurt er niets op de forge.
	r.app.actions = settings.MCPActions{Issues: true}
	if text, failed := r.call("comment_on_issue", args); !failed || !strings.Contains(text, "refused") {
		t.Errorf("comment_on_issue refused: %v, %q", failed, text)
	}
	if len(forge.posted) != 0 {
		t.Fatalf("een geweigerde actie plaatste toch een reactie: %v", forge.posted)
	}
	if len(r.app.asked) != 1 {
		t.Fatalf("de gebruiker kreeg %d vragen, want 1", len(r.app.asked))
	}

	r.app.approve = true
	if text := r.ok("comment_on_issue", args); !strings.Contains(text, "Posted a comment on issue #14") || !strings.Contains(text, "#comment-9") {
		t.Errorf("comment_on_issue = %s", text)
	}
	if len(forge.posted) != 1 || forge.posted[0] != "Voortgang: de adapters staan." {
		t.Errorf("de forge kreeg %v", forge.posted)
	}

	asked := r.app.asked[len(r.app.asked)-1]
	if asked.Title != "Comment on issue #14" || asked.Quote != "Voortgang: de adapters staan." || !asked.Outward {
		t.Errorf("confirmation = %+v", asked)
	}
	// Het auditlog bewaart wat er op de forge kwam.
	if last := r.app.audited[len(r.app.audited)-1]; last.Tool != "comment_on_issue" || last.Outcome != OutcomeDone ||
		last.QuoteLabel != "Comment" || last.Quote != "Voortgang: de adapters staan." {
		t.Errorf("audit = %+v", last)
	}

	for in, want := range map[string]string{
		`{"number":0,"body":"x"}`:       "1 or higher",
		`{"number":1,"body":"   "}`:     "must not be empty",
		`{"number":1}`:                  "must not be empty",
		`{"number":1,"body":"x","a":1}`: "Invalid arguments",
		`{"number":1,"body":"` + strings.Repeat("a", maxIssueText+1) + `"}`: "too long",
	} {
		if text, failed := r.call("comment_on_issue", in); !failed || !strings.Contains(text, want) {
			t.Errorf("comment_on_issue(%.40s) = %v, %q; wil %q", in, failed, text, want)
		}
	}
	if len(forge.posted) != 1 {
		t.Errorf("een ongeldige aanroep bereikte de forge: %v", forge.posted)
	}
}

func TestCommentOnIssueRemovesSecretsAndExplainsAMissingToken(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	forge := &fakeForge{}
	svc := r.tools.services
	svc.Issues = forge
	r.tools = NewTools(r.app, svc)
	r.app.actions = settings.MCPActions{Issues: true}
	r.app.approve = true

	r.ok("comment_on_issue", `{"number":3,"body":"token ghp_`+strings.Repeat("a", 36)+`"}`)
	if got := forge.posted[0]; strings.Contains(got, "ghp_") {
		t.Errorf("de reactie hield zijn geheim: %q", got)
	}

	forge.err = &services.Error{Code: services.CodeForgeNoToken}
	text, failed := r.call("comment_on_issue", `{"number":3,"body":"x"}`)
	if !failed || !strings.Contains(text, services.CodeForgeNoToken) || !strings.Contains(text, "only the user can sign in") {
		t.Errorf("zonder token: %v, %q", failed, text)
	}
}
