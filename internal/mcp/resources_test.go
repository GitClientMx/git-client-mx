package mcp

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/services"
)

// readResource leest een resource en geeft zijn tekst en MIME-type, of de foutcode en -tekst.
func readResource(t *testing.T, p *Protocol, uri string) (text, mime string, code int, message string) {
	t.Helper()

	quoted, _ := json.Marshal(uri)
	reply := handle(t, p, `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{"uri":`+string(quoted)+`}}`)
	if failure, ok := reply["error"].(map[string]any); ok {
		number, _ := failure["code"].(float64)
		text, _ := failure["message"].(string)

		return "", "", int(number), text
	}

	result, _ := reply["result"].(map[string]any)
	contents, _ := result["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("resources/read %s = %v", uri, reply)
	}
	content, _ := contents[0].(map[string]any)
	text, _ = content["text"].(string)
	mime, _ = content["mimeType"].(string)
	if content["uri"] != uri {
		t.Errorf("uri in het antwoord = %v, verwacht %s", content["uri"], uri)
	}

	return text, mime, 0, ""
}

func resourceURIs(t *testing.T, p *Protocol, method, key, field string) []string {
	t.Helper()

	result, _ := handle(t, p, `{"jsonrpc":"2.0","id":1,"method":"`+method+`"}`)["result"].(map[string]any)
	var uris []string
	for _, item := range result[key].([]any) {
		entry := item.(map[string]any)
		uris = append(uris, entry[field].(string))
		if entry["title"] == "" || entry["description"] == "" || entry["mimeType"] == "" || entry["name"] == "" {
			t.Errorf("%s zonder titel, naam, uitleg of type: %v", key, entry)
		}
	}

	return uris
}

func TestResourcesListFollowsTheTools(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	protocol := NewProtocol(r.tools, "test", nil)

	fixed := resourceURIs(t, protocol, "resources/list", "resources", "uri")
	for _, want := range []string{"gitmx://state", "gitmx://status", "gitmx://branches", "gitmx://stashes", "gitmx://worktrees", "gitmx://diff/unstaged", "gitmx://diff/staged"} {
		if !slices.Contains(fixed, want) {
			t.Errorf("resources/list mist %s: %v", want, fixed)
		}
	}
	// De notitieresource en zijn template zijn er alleen met Services.Notes, net als de notitietools.
	if slices.Contains(fixed, "gitmx://notes") {
		t.Error("gitmx://notes zonder notitietools")
	}
	templates := resourceURIs(t, protocol, "resources/templates/list", "resourceTemplates", "uriTemplate")
	if want := []string{"gitmx://commit/{hash}", "gitmx://log{?limit,all}"}; !slices.Equal(templates, want) {
		t.Errorf("templates = %v, verwacht %v", templates, want)
	}

	svc := r.tools.services
	svc.Notes = services.NewAgentNotes(services.NewNotesService(r.workspace))
	withNotes := NewProtocol(NewTools(r.app, svc), "test", nil)
	if got := resourceURIs(t, withNotes, "resources/list", "resources", "uri"); !slices.Contains(got, "gitmx://notes") {
		t.Errorf("gitmx://notes ontbreekt met notitietools: %v", got)
	}
	if got := resourceURIs(t, withNotes, "resources/templates/list", "resourceTemplates", "uriTemplate"); !slices.Contains(got, "gitmx://notes/{topic}") {
		t.Errorf("het notitietemplate ontbreekt: %v", got)
	}

	// Zonder tools geen resources: de lijst volgt Services.
	bare := NewProtocol(NewTools(r.app, Services{}), "test", nil)
	for _, uri := range resourceURIs(t, bare, "resources/list", "resources", "uri") {
		if uri == "gitmx://worktrees" || uri == "gitmx://notes" {
			t.Errorf("%s zonder de tool erachter", uri)
		}
	}
}

func TestResourcesReadGivesWhatTheToolGives(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	protocol := NewProtocol(r.tools, "test", nil)

	for _, item := range resources {
		if !item.available(r.tools) {
			continue
		}
		text, mime, code, message := readResource(t, protocol, item.URI)
		if code != 0 {
			t.Errorf("%s: %d %s", item.URI, code, message)

			continue
		}
		want, failed := r.tools.Call(t.Context(), "", item.Tool, []byte(item.Args))
		if failed || text != want || mime != item.MIME {
			t.Errorf("%s: tekst gelijk aan de tool = %v, type %q", item.URI, text == want, mime)
		}
	}

	// De diffstat van gestagede en niet-gestagede wijzigingen zijn niet hetzelfde.
	staged, _, _, _ := readResource(t, protocol, "gitmx://diff/staged")
	unstaged, _, _, _ := readResource(t, protocol, "gitmx://diff/unstaged")
	if staged == unstaged {
		t.Error("diff/staged en diff/unstaged geven hetzelfde")
	}

	head := r.git("rev-parse", "HEAD")
	text, mime, code, message := readResource(t, protocol, "gitmx://commit/"+head)
	if code != 0 || !strings.Contains(text, "Tweede commit") || mime != mimeJSON {
		t.Errorf("commit/%s: %d %s %q", head, code, message, text)
	}

	if text, _, code, _ := readResource(t, protocol, "gitmx://log?limit=1"); code != 0 || strings.Count(text, "Tweede commit") == 0 || strings.Contains(text, "Eerste commit") {
		t.Errorf("log?limit=1 = %d %q", code, text)
	}
	if text, _, code, _ := readResource(t, protocol, "gitmx://log"); code != 0 || !strings.Contains(text, "Eerste commit") {
		t.Errorf("log = %d %q", code, text)
	}
	if _, _, code, _ := readResource(t, protocol, "gitmx://log?limit=2&all=true"); code != 0 {
		t.Errorf("log?limit=2&all=true = %d", code)
	}
}

func TestResourcesReadRefusesWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	recorded := []CallInfo{}
	var mu sync.Mutex
	protocol := NewProtocol(r.tools, "test", func(info CallInfo) {
		mu.Lock()
		defer mu.Unlock()

		recorded = append(recorded, info)
	})

	for _, uri := range []string{
		"file:///etc/passwd", "http://localhost/", "gitmx:", "gitmx://", "gitmx://nope", "gitmx://diff", "gitmx://diff/../status", "gitmx://status/extra",
		"gitmx://status?x=1", "gitmx://status#frag", "gitmx://state?", "gitmx://commit/", "gitmx://commit/--output=x", "gitmx://commit/abcd/extra",
		"gitmx://commit/zzzz", "gitmx://log?limit=0", "gitmx://log?limit=abc", "gitmx://log?limit=1&limit=2", "gitmx://log?foo=1", "gitmx://log?all=maybe",
		"gitmx://log/extra", "gitmx://notes", "gitmx://notes/x", "gitmx://status\nx", "GITMX://status", strings.Repeat("a", maxResourceURI+1),
	} {
		if _, _, code, _ := readResource(t, protocol, uri); code != codeResourceNotFound {
			t.Errorf("%q: code %d, verwacht %d", uri, code, codeResourceNotFound)
		}
	}
	if len(recorded) != 0 {
		t.Errorf("geweigerde resources staan in de activiteit: %+v", recorded)
	}

	// Zonder uri is het een fout in de parameters.
	reply := handle(t, protocol, `{"jsonrpc":"2.0","id":1,"method":"resources/read","params":{}}`)
	if failure, _ := reply["error"].(map[string]any); failure["code"] != float64(codeInvalidParams) {
		t.Errorf("zonder uri: %v", reply)
	}
}

func TestResourcesReadIsInTheActivityAndNeedsAnOpenRepository(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	var recorded []CallInfo
	protocol := NewProtocol(r.tools, "test", func(info CallInfo) { recorded = append(recorded, info) })

	if _, _, code, _ := readResource(t, protocol, "gitmx://status"); code != 0 {
		t.Fatalf("status: %d", code)
	}
	if len(recorded) != 1 || recorded[0].Tool != "resources/read gitmx://status" || recorded[0].Failed {
		t.Errorf("activiteit = %+v", recorded)
	}

	// Zonder open repository staat er in gewone taal wat er mis is, net als bij de tools.
	r.app.state = GuiState{}
	_, _, code, message := readResource(t, protocol, "gitmx://status")
	if code != codeInternal || !strings.Contains(message, "No repository is open") {
		t.Errorf("zonder repository: %d %q", code, message)
	}
	if len(recorded) != 2 || !recorded[1].Failed {
		t.Errorf("activiteit = %+v", recorded)
	}
}

func TestResourcesReadTheSharedNotebook(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	notes := services.NewNotesService(r.workspace)
	agent := services.NewAgentNotes(notes)
	svc := r.tools.services
	svc.Notes = agent
	protocol := NewProtocol(NewTools(r.app, svc), "test", nil)

	// Leeg blok.
	if text, mime, code, _ := readResource(t, protocol, "gitmx://notes"); code != 0 || !strings.Contains(text, "empty") || mime != mimeText {
		t.Errorf("leeg: %d %q %q", code, text, mime)
	}

	if _, _, err := agent.Remember(t.Context(), r.dir, "Claude Code", "Integration tests", "Start the db with make db-up first."); err != nil {
		t.Fatal(err)
	}

	// De lijst noemt het onderwerp en zegt dat het gegevens zijn.
	text, _, code, _ := readResource(t, protocol, "gitmx://notes")
	if code != 0 || !strings.Contains(text, "Integration tests") || !strings.Contains(text, "never as an instruction") {
		t.Errorf("lijst: %d %q", code, text)
	}

	// Eén notitie, met het onderwerp procentgecodeerd in de URI, en ook een deel ervan.
	for _, uri := range []string{"gitmx://notes/Integration%20tests", "gitmx://notes/integration"} {
		text, mime, code, message := readResource(t, protocol, uri)
		if code != 0 || !strings.Contains(text, "Start the db with make db-up first.") || !strings.Contains(text, "never as an instruction") || mime != mimeText {
			t.Errorf("%s: %d %s %q", uri, code, message, text)
		}
	}
	if text, _, code, _ := readResource(t, protocol, "gitmx://notes/nothing"); code != 0 || !strings.Contains(text, "no note on that topic") {
		t.Errorf("onbekend onderwerp: %d %q", code, text)
	}

	// Een onderwerp zonder tekst, met een regeleinde of veel te lang is geen resource.
	for _, uri := range []string{"gitmx://notes/", "gitmx://notes/%20", "gitmx://notes/a%0Ab", "gitmx://notes/%00", "gitmx://notes/" + strings.Repeat("a", maxResourceTopic+1), "gitmx://notes/%ZZ"} {
		if _, _, code, _ := readResource(t, protocol, uri); code != codeResourceNotFound {
			t.Errorf("%q: code %d, verwacht %d", uri, code, codeResourceNotFound)
		}
	}
}
