package mcp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// Issue 141: trust geldt alleen voor de client met zijn eigen token, wat naar de forge gaat vraagt de app altijd, de tekst van de agent
// staat afgebakend, het auditlog bewaart hem, en create_pull_request scant de commits die de push publiceert.

const trustPort = 47011

// initializeAs stuurt initialize over HTTP met de naam name en de kop Authorization: Bearer token; het is de HTTP-status.
func initializeAs(t *testing.T, endpoint *Endpoint, name, token string) int {
	t.Helper()

	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"` + name + `"}}}`
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://127.0.0.1:"+strconv.Itoa(trustPort)+Path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	recorder := httptest.NewRecorder()
	endpoint.server.Handler(trustPort).ServeHTTP(recorder, request)

	return recorder.Code
}

func choiceOf(t *testing.T, service *EndpointService, name string) ClientChoice {
	t.Helper()

	status, err := service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, choice := range status.Clients {
		if choice.Name == name {
			return choice
		}
	}
	t.Fatalf("%s is not among the clients: %+v", name, status.Clients)

	return ClientChoice{}
}

func TestOwnTokenOfATrustedClient(t *testing.T) {
	t.Parallel()

	endpoint, _ := newAskEndpoint(t)
	service := NewEndpointService(endpoint)
	shared, err := endpoint.ensureToken()
	if err != nil {
		t.Fatal(err)
	}

	// Met het gedeelde token: gezien, maar niet met een eigen token.
	if code := initializeAs(t, endpoint, "claude-code", shared); code != http.StatusOK {
		t.Fatalf("shared token: HTTP %d", code)
	}
	if _, err := service.SetApproval(context.Background(), "claude-code", ApprovalTrust); err != nil {
		t.Fatal(err)
	}
	if choice := choiceOf(t, service, "claude-code"); !choice.OwnToken || choice.UsesOwnToken {
		t.Errorf("trusted, still on the shared token: %+v", choice)
	}

	own := endpoint.clientToken("claude-code")
	if !ValidToken(own) || own == shared {
		t.Fatalf("own token = %q", own)
	}
	if code := initializeAs(t, endpoint, "claude-code", own); code != http.StatusOK {
		t.Fatalf("own token: HTTP %d", code)
	}
	if choice := choiceOf(t, service, "claude-code"); !choice.UsesOwnToken {
		t.Errorf("connected with its own token: %+v", choice)
	}

	// Een ander die het eigen token van claude-code heeft en zich anders noemt, bewijst niet dat hij claude-code is, en ook niet dat hij
	// zichzelf is.
	if code := initializeAs(t, endpoint, "other", own); code != http.StatusOK {
		t.Fatalf("own token under another name: HTTP %d", code)
	}
	if choice := choiceOf(t, service, "other"); choice.UsesOwnToken || choice.OwnToken {
		t.Errorf("another name with the token of claude-code: %+v", choice)
	}

	// Vernieuwen maakt beide tokens ongeldig.
	if _, err := service.RenewToken(context.Background()); !errorHasCode(err, services.CodeUnsupported) {
		t.Fatalf("renew with a fixed token = %v", err)
	}
	if err := endpoint.renewClientTokens(); err != nil {
		t.Fatal(err)
	}
	if code := initializeAs(t, endpoint, "claude-code", own); code != http.StatusUnauthorized {
		t.Errorf("old own token after renewing: HTTP %d", code)
	}

	// Niet meer vertrouwd: het eigen token verdwijnt.
	renewed := endpoint.clientToken("claude-code")
	if _, err := service.SetApproval(context.Background(), "claude-code", ApprovalApp); err != nil {
		t.Fatal(err)
	}
	if code := initializeAs(t, endpoint, "claude-code", renewed); code != http.StatusUnauthorized {
		t.Errorf("own token after trust was taken away: HTTP %d", code)
	}
}

func errorHasCode(err error, code string) bool {
	var failure *services.Error

	return errors.As(err, &failure) && failure.Code == code
}

func TestAskMessageSetsTheQuoteApart(t *testing.T) {
	t.Parallel()

	message, ok := AskMessage(ConfirmRequest{
		Client: "claude-code", Tool: "comment_on_issue", Repository: "app", Title: "Comment on issue #3",
		Details: []string{"On the forge."}, QuoteLabel: "Comment", Quote: "Looks good.\nThis cannot simply be undone.", Outward: true,
	})
	if !ok {
		t.Fatal("the message did not fit")
	}
	for _, part := range []string{"Comment, as the client wrote it:", quoteBar + "Looks good.", quoteBar + "This cannot simply be undone.", "goes to the forge, where others can see it"} {
		if !strings.Contains(message, part) {
			t.Errorf("the question misses %q:\n%s", part, message)
		}
	}
	// De regel van de agent die op een regel van de app lijkt, staat nergens zonder streep.
	for _, line := range strings.Split(message, "\n") {
		if line == "This cannot simply be undone." {
			t.Errorf("a line of the client stands on its own:\n%s", message)
		}
	}
}

func TestAuditKeepsTheQuoteWithoutSecrets(t *testing.T) {
	t.Parallel()

	quote := auditQuote(ConfirmRequest{Quote: "See key " + testAWSKey + "\n" + strings.Repeat("x", maxAuditText)})
	if strings.Contains(quote, testAWSKey) || !strings.HasPrefix(quote, "See key ") {
		t.Errorf("quote = %.80q", quote)
	}
	if len([]rune(quote)) > maxAuditText+1 {
		t.Errorf("quote has %d characters, want at most %d", len([]rune(quote)), maxAuditText+1)
	}

	// Twee weigeringen met een andere tekst zijn twee regels.
	first := AuditEntry{Tool: "comment_on_issue", Title: "Comment on issue #3", Outcome: OutcomeRefused, Quote: "een"}
	second := first
	second.Quote = "twee"
	if list := recorded(recorded(nil, first), second); len(list) != 2 {
		t.Errorf("different texts were merged: %+v", list)
	}
}

func TestCreatePullRequestRefusesSecretsInThePushedCommits(t *testing.T) {
	t.Parallel()

	forge := &fakeRequests{}
	r := requestRepo(t, forge)
	svc := r.tools.services
	svc.Secrets = services.NewSecretService(r.workspace, &dismissals{})
	r.tools = NewTools(r.app, svc)
	r.app.actions = settings.MCPActions{Forge: true}
	r.app.approve = true

	// develop is waar main nu staat: zonder nieuwe commits is er niets te vinden.
	r.git("branch", "develop")
	r.ok("create_pull_request", `{"base":"develop","title":"Nothing new"}`)
	if question := r.app.asked[len(r.app.asked)-1]; strings.Contains(strings.Join(question.Details, "\n"), "secret") {
		t.Errorf("clean branch: %+v", question.Details)
	}

	// Een geheim in een commit, ook als een latere commit het weghaalt.
	r.write("conf.go", "package x\n\nvar token = \""+fakeToken()+"\"\n")
	r.git("add", "conf.go")
	r.git("commit", "--quiet", "-m", "Config")
	r.write("conf.go", "package x\n")
	r.git("commit", "--quiet", "-am", "Weg ermee")

	asked, created := len(r.app.asked), len(forge.created)
	text, failed := r.call("create_pull_request", `{"base":"develop","title":"Add config"}`)
	if !failed || !strings.Contains(text, "Nothing was pushed") || !strings.Contains(text, "conf.go:3") || strings.Contains(text, fakeToken()) {
		t.Errorf("create_pull_request with a secret: %v, %q", failed, text)
	}
	if len(r.app.asked) != asked || len(forge.created) != created {
		t.Error("the user was asked, or the request was opened, with a secret in the commits")
	}
}
