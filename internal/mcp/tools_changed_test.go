package mcp

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

// De lijst met tools: alleen de acties van groepen die aan staan, en een melding aan wie verbonden is als dat verandert.

func names(list []Tool) []string {
	found := make([]string, 0, len(list))
	for _, item := range list {
		found = append(found, item.Name)
	}

	return found
}

// Wat een model te zien krijgt: de leestools en de tools van de agent altijd, en een actie alleen als de gebruiker haar groep aanzette. Een tool die er niet
// staat, bestaat nog: een client met een oudere lijst krijgt bij de aanroep de uitleg waar de gebruiker de groep aanzet.
func TestOnlyActionsOfGroupsThatAreOnAreOffered(t *testing.T) {
	t.Parallel()

	r := fullRepo(t)
	// Tools alleen voor de assistent bestaan voor een MCP-client niet, ook niet met hun groep aan (zie TestAgentToolsAreForTheAssistantOnly).
	var all []tool
	for _, item := range r.tools.tools {
		if !item.assistantOnly {
			all = append(all, item)
		}
	}

	offered := func() []string { return names(r.tools.Offered()) }

	// Alles uit: alleen tools zonder groep.
	r.app.actions = settings.MCPActions{}
	for _, item := range all {
		if got := slices.Contains(offered(), item.Name); got != (item.group == "") {
			t.Errorf("%s (groep %q) aangeboden = %v met alles uit", item.Name, item.group, got)
		}
	}
	if !slices.Contains(offered(), "get_status") || slices.Contains(offered(), "push") || slices.Contains(offered(), "stage_files") {
		t.Errorf("zonder groepen: %v", offered())
	}
	if !r.tools.Has("push") || len(r.tools.List()) != len(all) {
		t.Error("List en Has horen alle tools te kennen, ook die niet aangeboden worden")
	}

	// Eén groep aan: precies de tools van die groep komen erbij.
	r.app.actions = settings.MCPActions{Stage: true}
	for _, item := range all {
		want := item.group == "" || item.group == groupStage
		if got := slices.Contains(offered(), item.Name); got != want {
			t.Errorf("%s (groep %q) aangeboden = %v met alleen Stage aan", item.Name, item.group, got)
		}
	}
	if !slices.Contains(offered(), "stage_lines") || slices.Contains(offered(), "commit") {
		t.Errorf("met Stage aan: %v", offered())
	}

	// Alles aan: de hele lijst.
	r.app.actions = allActionsOn()
	if len(offered()) != len(all) {
		t.Errorf("met alles aan %d van %d tools aangeboden", len(offered()), len(all))
	}

	// Een tool die niet aangeboden wordt, bestaat voor wie hem toch aanroept: de weigering zegt waar de groep aan gaat.
	r.app.actions = settings.MCPActions{}
	if text, failed := r.call("stage_files", `{"paths":["a.txt"]}`); !failed || !strings.Contains(text, "turned off") || !strings.Contains(text, "Settings > MCP") {
		t.Errorf("aanroep van een tool uit een groep die uit staat = %v, %q", failed, text)
	}
}

// allActionsOn zet elke groep aan: de velden van MCPActions, via de groepen die de tools kennen.
func allActionsOn() settings.MCPActions {
	return settings.MCPActions{
		Stage: true, Commit: true, Branches: true, Sync: true, Stash: true, History: true, Undo: true, Snapshots: true, Notes: true, Issues: true,
		Rebase: true, Merge: true, Operation: true, Refs: true, Forge: true, Bisect: true,
	}
}

// tools/list over het protocol is die lijst, en verandert mee met de keuze van de gebruiker.
func TestToolsListFollowsTheUsersChoice(t *testing.T) {
	t.Parallel()

	r := fullRepo(t)
	protocol := NewProtocol(r.tools, "test", nil)

	listed := func() []string {
		t.Helper()

		var found []string
		result, _ := handle(t, protocol, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)["result"].(map[string]any)
		for _, item := range result["tools"].([]any) {
			found = append(found, item.(map[string]any)["name"].(string))
		}

		return found
	}

	if got := listed(); slices.Contains(got, "commit") || !slices.Contains(got, "get_status") {
		t.Errorf("zonder groepen: %v", got)
	}
	r.app.actions = settings.MCPActions{Commit: true}
	if got := listed(); !slices.Contains(got, "commit") || slices.Contains(got, "push") {
		t.Errorf("met Commit aan: %v", got)
	}

	// De lijst verandert, dus initialize meldt listChanged; een vaste lijst (een andere Toolset) meldt dat niet.
	initialize := func(p *Protocol) map[string]any {
		result, _ := handle(t, p, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)["result"].(map[string]any)

		return result["capabilities"].(map[string]any)["tools"].(map[string]any)
	}
	if got := initialize(protocol); got["listChanged"] != true {
		t.Errorf("tools bij een lijst die verandert = %v", got)
	}
	if got := initialize(NewProtocol(&stubTools{}, "test", nil)); got["listChanged"] != false {
		t.Errorf("tools bij een vaste lijst = %v", got)
	}
}

const toolsListChanged = `{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`

// Wie een stroom heeft, hoort dat de lijst veranderde, ook zonder ergens op te abonneren; meldingen komen samen als één bericht.
func TestAStreamHearsThatTheToolListChanged(t *testing.T) {
	t.Parallel()

	env := newStreamEnv(t)
	session := env.initialize()

	opened, status := env.openStream(session, nil)
	if opened == nil {
		t.Fatalf("de stroom opende niet: %d", status)
	}
	if opened.next(": connected", time.Second) == "" {
		t.Fatal("de stroom begint niet met een regel dat hij verbonden is")
	}

	env.server.ToolsChanged()
	if line := opened.next("data: ", time.Second); line != "data: "+toolsListChanged {
		t.Fatalf("melding = %q", line)
	}

	// Een reeks veranderingen vlak na elkaar is één bericht, en een gewone melding komt er los naast als er een abonnement is.
	env.subscribe(session, "gitmx://status")
	env.server.ToolsChanged()
	env.server.ToolsChanged()
	env.server.Notify("gitmx://status")
	var lines []string
	deadline := time.After(500 * time.Millisecond)
collect:
	for {
		select {
		case line, ok := <-opened.lines:
			if !ok {
				break collect
			}
			if strings.HasPrefix(line, "data: ") {
				lines = append(lines, strings.TrimPrefix(line, "data: "))
			}
		case <-deadline:
			break collect
		}
	}
	changed, updated := 0, 0
	for _, line := range lines {
		switch {
		case line == toolsListChanged:
			changed++
		case strings.Contains(line, "notifications/resources/updated"):
			updated++
		}
	}
	if changed != 1 || updated != 1 {
		t.Errorf("%d keer list_changed en %d keer updated in %v; verwacht elk één", changed, updated, lines)
	}

	// Er komt niets bij zonder verandering.
	if line := opened.next("data: ", 150*time.Millisecond); line != "" {
		t.Errorf("een melding zonder verandering: %q", line)
	}
}

// Een sessie zonder stroom bewaart niets: er is niemand om te melden, en de client leest tools/list als hij wil.
func TestToolsChangedWithoutAStreamKeepsNothing(t *testing.T) {
	t.Parallel()

	h := newHub()
	h.notifyToolsChanged()

	h.subscribe("s", "gitmx://status")
	h.notifyToolsChanged()
	sub, err := h.attach("s")
	if err != nil {
		t.Fatal(err)
	}
	if h.takeToolsChanged(sub) {
		t.Error("een melding van vóór de stroom wacht toch")
	}

	h.notifyToolsChanged()
	h.notifyToolsChanged()
	if !h.takeToolsChanged(sub) || h.takeToolsChanged(sub) {
		t.Error("takeToolsChanged hoort één keer waar te zijn en dan te wissen")
	}

	// Loslaten wist ook wat nog wachtte.
	h.notifyToolsChanged()
	h.detach("s", sub)
	again, err := h.attach("s")
	if err != nil {
		t.Fatal(err)
	}
	if h.takeToolsChanged(again) {
		t.Error("een melding bleef staan na loslaten")
	}
}

// Opslaan van de acties meldt het alleen als er echt een groep om ging.
func TestSavingActionsTellsTheStreamsOnlyWhenTheyChange(t *testing.T) {
	t.Parallel()

	endpoint := NewEndpoint(Options{Settings: settings.NewStore(filepath.Join(t.TempDir(), "s.json")), Dir: t.TempDir(), Token: NewToken()})
	service := NewEndpointService(endpoint)
	hub := endpoint.server.protocol.hub

	sub, err := hub.attach("s")
	if err != nil {
		t.Fatal(err)
	}

	save := func(actions settings.MCPActions) bool {
		t.Helper()

		if _, err := service.SaveActions(context.Background(), actions); err != nil {
			t.Fatal(err)
		}

		return hub.takeToolsChanged(sub)
	}

	if !save(settings.MCPActions{Stage: true}) {
		t.Error("een groep aanzetten meldt niets")
	}
	if save(settings.MCPActions{Stage: true}) {
		t.Error("dezelfde keuze opnieuw opslaan meldt toch iets")
	}
	if !save(settings.MCPActions{Stage: true, Bisect: true}) {
		t.Error("er een groep bij aanzetten meldt niets")
	}
	if !save(settings.MCPActions{}) {
		t.Error("alles uitzetten meldt niets")
	}
	if got := endpoint.Actions(); got != (settings.MCPActions{}) {
		t.Errorf("de keuze is niet bewaard: %+v", got)
	}
}

// list_repositories staat standaard aan; aan- en uitzetten meldt het aan de stromen, dezelfde keuze opnieuw niet.
func TestSavingRepositoriesTellsTheStreamsOnlyWhenItChanges(t *testing.T) {
	t.Parallel()

	endpoint := NewEndpoint(Options{Settings: settings.NewStore(filepath.Join(t.TempDir(), "s.json")), Dir: t.TempDir(), Token: NewToken()})
	service := NewEndpointService(endpoint)
	hub := endpoint.server.protocol.hub

	if status, err := service.Status(context.Background()); err != nil || !status.Repositories || !endpoint.ListsRepositories() {
		t.Fatalf("standaard hoort list_repositories aan te staan: %+v, %v", status.Repositories, err)
	}

	sub, err := hub.attach("s")
	if err != nil {
		t.Fatal(err)
	}

	save := func(on bool) bool {
		t.Helper()

		status, err := service.SaveRepositories(context.Background(), on)
		if err != nil || status.Repositories != on {
			t.Fatalf("SaveRepositories(%v) = %v, %v", on, status.Repositories, err)
		}

		return hub.takeToolsChanged(sub)
	}

	if save(true) {
		t.Error("aan laten staan meldt toch iets")
	}
	if !save(false) || endpoint.ListsRepositories() {
		t.Error("uitzetten meldt niets, of is niet bewaard")
	}
	if !save(true) || !endpoint.ListsRepositories() {
		t.Error("weer aanzetten meldt niets, of is niet bewaard")
	}
}
