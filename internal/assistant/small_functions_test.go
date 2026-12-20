package assistant

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

func TestCleanTitleAndBranchSlug(t *testing.T) {
	titles := []struct{ raw, title, slug string }{
		{"Fix the retry logic.", "Fix the retry logic", "fix-the-retry-logic"},
		{"\"Add `login` page\"\nand more text", "Add `login` page", "add-login-page"},
		{"# Zet a.txt op drie", "Zet a.txt op drie", "zet-a-txt-op-drie"},
		{"Café  éééé", "Café éééé", "caf"},
		{"  ", "", ""},
		{strings.Repeat("woord ", 20), strings.TrimSpace(strings.Repeat("woord ", 20)[:maxBranchTitle]), strings.TrimRight(strings.Repeat("woord-", 20)[:maxBranchSlug], "-")},
	}

	// Te lang: op een woordgrens afgeknipt, behalve als één woord al te lang is.
	for raw, want := range map[string]string{
		"Fix average crash and FromArgs validation": "Fix average crash and FromArgs",
		strings.Repeat("x", 50):                     strings.Repeat("x", maxTaskLabel),
		"Fix average crash and FromArgs valid":      "Fix average crash and FromArgs valid",
	} {
		if label := cleanTitle(raw, maxTaskLabel); label != want {
			t.Errorf("cleanTitle(%q, %d) = %q, want %q", raw, maxTaskLabel, label, want)
		}
	}

	for _, c := range titles {
		title := cleanTitle(c.raw, maxBranchTitle)
		if title != c.title {
			t.Errorf("cleanTitle(%q) = %q, want %q", c.raw, title, c.title)
		}
		if slug := branchSlug(title); slug != c.slug {
			t.Errorf("branchSlug(%q) = %q, want %q", title, slug, c.slug)
		}
	}
}

// streamReply antwoordt met server-sent events, een stuk per regel.
func streamReply(chunks ...string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, chunk := range chunks {
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", chunk)
			w.(http.Flusher).Flush()
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

func TestLocalStreamsTheAnswerInPieces(t *testing.T) {
	api := &localAPI{reply: streamReply("Zet ", "<think>hm</think>a.txt", " op drie")}
	target := LocalTarget{Endpoint: api.server(t).URL, Model: "m"}

	var pieces []string
	text, err := target.complete(context.Background(), "sys", "user", 100, func(piece string) { pieces = append(pieces, piece) })
	if err != nil || text != "Zet a.txt op drie" || strings.Join(pieces, "") != "Zet a.txt op drie" || len(pieces) < 3 || !api.request.Stream {
		t.Errorf("text = %q, pieces = %q, stream %v, err %v", text, pieces, api.request.Stream, err)
	}

	// Een eindpunt dat niet streamt terwijl erom gevraagd is, geeft het antwoord in één stuk.
	plain := &localAPI{}
	target = LocalTarget{Endpoint: plain.server(t).URL, Model: "m"}
	pieces = nil
	if text, err = target.complete(context.Background(), "sys", "user", 100, func(piece string) { pieces = append(pieces, piece) }); err != nil || len(pieces) != 1 || pieces[0] != text {
		t.Errorf("text = %q, pieces = %q, err %v", text, pieces, err)
	}
}

func TestLocalStreamErrorsAreLocalErrors(t *testing.T) {
	api := &localAPI{reply: func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: not json\n\n")
	}}
	target := LocalTarget{Endpoint: api.server(t).URL, Model: "m"}

	if _, err := target.complete(context.Background(), "sys", "user", 100, func(string) {}); err == nil || !strings.Contains(err.Error(), LocalInvalid) {
		t.Errorf("err = %v", err)
	}
}

func TestSmallFunctionsFollowTheirOwnSetting(t *testing.T) {
	api := &localAPI{reply: streamReply("Retry-logica ", "herstellen.")}
	s, claude := localService(t, api.server(t).URL)
	dir := stagedRepo(t)
	ctx := context.Background()

	// De standaard is het lokale model; het label van een taak blijft bij Claude.
	if _, err := s.SaveSmallFunction(ctx, FuncTaskLabel, ProviderClaude); err != nil {
		t.Fatal(err)
	}

	var pieces []string
	var streamed []string
	s.options.Emit = func(event Event) {
		if event.Type == EventSmallText {
			streamed = append(streamed, event.Conversation+"|"+event.Detail+"|"+event.Text)
		}
	}

	title, err := s.SuggestBranchTitle(ctx, dir)
	if err != nil || title.Title != "Retry-logica herstellen" || title.Slug != "retry-logica-herstellen" || title.Provider != ProviderLocal || title.Model != "qwen2.5-coder" {
		t.Fatalf("SuggestBranchTitle = %+v, %v", title, err)
	}
	if claude.hits != 0 || !slices.Equal(streamed, []string{dir + "|branch_title|Retry-logica ", dir + "|branch_title|herstellen."}) {
		t.Errorf("claude hits %d, streamed %q (pieces %q)", claude.hits, streamed, pieces)
	}

	label, err := s.SuggestTaskLabel(ctx, dir, "Zorg dat de login-pagina de sessie onthoudt")
	if err != nil || label.Provider != ProviderClaude || claude.hits != 1 || api.hits.Load() != 1 {
		t.Fatalf("SuggestTaskLabel = %+v, %v, claude %d, local %d", label, err, claude.hits, api.hits.Load())
	}

	status := s.Status(ctx).SmallThings
	providers := map[string]string{}
	for _, f := range status.Functions {
		providers[f.Name] = f.Provider
	}
	if providers[FuncCommitMessage] != ProviderLocal || providers[FuncBranchTitle] != ProviderLocal || providers[FuncTaskLabel] != ProviderClaude || len(status.Functions) != 3 {
		t.Errorf("functions = %+v", status.Functions)
	}

	// Terug naar de standaard.
	if _, err := s.SaveSmallFunction(ctx, FuncTaskLabel, ""); err != nil {
		t.Fatal(err)
	}
	if got := s.providerFor(FuncTaskLabel); got != ProviderLocal {
		t.Errorf("provider = %q after clearing", got)
	}
	if _, err := s.SaveSmallFunction(ctx, "nope", ProviderLocal); code(err) != "invalid_argument" {
		t.Errorf("unknown function = %v", err)
	}
	if _, err := s.SaveSmallFunction(ctx, FuncBranchTitle, "gpt"); code(err) != "invalid_argument" {
		t.Errorf("unknown provider = %v", err)
	}
}

func TestSmallFunctionsGoThroughThePreviewAndTheConfirmSetting(t *testing.T) {
	api := &localAPI{}
	s, claude := localService(t, api.server(t).URL)
	dir := stagedRepo(t)
	ctx := context.Background()

	if err := s.SetConfirmBeforeSending(ctx, dir, true); err != nil {
		t.Fatal(err)
	}

	if _, err := s.SuggestBranchTitle(ctx, dir); code(err) != CodeConfirmRequired {
		t.Errorf("SuggestBranchTitle with confirm = %v", err)
	}
	if _, err := s.SuggestTaskLabel(ctx, dir, "doe iets"); code(err) != CodeConfirmRequired {
		t.Errorf("SuggestTaskLabel with confirm = %v", err)
	}
	if api.hits.Load() != 0 || claude.hits != 0 {
		t.Fatalf("something was sent: local %d, claude %d", api.hits.Load(), claude.hits)
	}

	preview, err := s.PreviewBranchTitle(ctx, dir)
	if err != nil || !preview.Confirm || preview.Prompt.Provider != ProviderLocal || preview.Prompt.Function != FuncBranchTitle || preview.Prompt.Destination == "" {
		t.Fatalf("PreviewBranchTitle = %+v, %v", preview, err)
	}
	for _, part := range preview.Prompt.Parts {
		if strings.Contains(part.Text, previewToken) {
			t.Errorf("a token is in the preview: %q", part.Text)
		}
	}

	// Streep het bestand b.txt, met het token, en één regel van a.txt.
	var excluded []string
	for _, part := range preview.Prompt.Parts {
		switch part.Label {
		case "b.txt":
			excluded = append(excluded, part.ID)
		case "a.txt":
			excluded = append(excluded, part.ID+LineMark+"1") // regel 0 is de afbakening
		}
	}

	title, err := s.SendBranchTitle(ctx, dir, preview.Prompt.ID, excluded)
	if err != nil || title.Title == "" {
		t.Fatalf("SendBranchTitle = %+v, %v", title, err)
	}
	sent := api.request.Messages[1].Content
	if strings.Contains(sent, "b.txt") || strings.Contains(sent, "diff --git a/a.txt") || !strings.Contains(sent, "+drie") {
		t.Errorf("sent = %q", sent)
	}

	// Een preview verstuur je één keer.
	if _, err := s.SendBranchTitle(ctx, dir, preview.Prompt.ID, nil); code(err) != CodeNoPreview {
		t.Errorf("second send = %v", err)
	}

	task, err := s.PreviewTaskLabel(ctx, dir, "Zorg dat de login "+previewToken+" werkt")
	if err != nil || strings.Contains(task.Prompt.Parts[0].Text, previewToken) || task.Prompt.Parts[0].Redactions != 1 {
		t.Fatalf("PreviewTaskLabel = %+v, %v", task, err)
	}
	if _, err := s.PreviewTaskLabel(ctx, dir, "  "); code(err) != "invalid_argument" {
		t.Errorf("empty task = %v", err)
	}
}

// memoryVault is een kluis in het geheugen: de echte versleutelt met Windows (DPAPI) en bestaat niet op Linux.
type memoryVault struct{ values map[string]string }

func (v *memoryVault) Get(name string) string { return v.values[name] }

func (v *memoryVault) Set(name, value string) error {
	if value == "" {
		delete(v.values, name)
	} else {
		v.values[name] = value
	}

	return nil
}

func TestTheLocalKeyIsKeptInTheVaultAndSentOnlyThere(t *testing.T) {
	api := &localAPI{}
	server := api.server(t)
	dir := stagedRepo(t)
	ctx := context.Background()

	root := t.TempDir()
	s, _ := localService(t, "")
	s.options.Settings = settings.NewStore(filepath.Join(root, "settings.json"))
	vault := &memoryVault{values: map[string]string{}}
	s.vault = vault

	if _, err := s.SaveSmallThings(ctx, ProviderLocal, server.URL, "qwen2.5-coder", false); err != nil {
		t.Fatal(err)
	}

	// Zonder sleutel gaat er geen Authorization-kop mee.
	if _, err := s.SuggestCommitMessage(ctx, dir); err != nil || api.header.Get("Authorization") != "" {
		t.Fatalf("Suggest = %v, header %v", err, api.header)
	}

	const secret = "lm-studio-sleutel-0123456789"
	status, err := s.SaveLocalKey(ctx, secret)
	if err != nil || !status.SmallThings.HasKey {
		t.Fatalf("SaveLocalKey = %+v, %v", status, err)
	}

	if _, err := s.SuggestCommitMessage(ctx, dir); err != nil || api.header.Get("Authorization") != "Bearer "+secret {
		t.Fatalf("Suggest = %v, header %v", err, api.header)
	}

	// De sleutel staat niet in de instellingen, niet in het log en niet in wat de gebruiker terugkrijgt.
	if data, err := os.ReadFile(filepath.Join(root, "settings.json")); err != nil || strings.Contains(string(data), secret) {
		t.Errorf("settings.json = %q, %v", data, err)
	}
	for _, entry := range s.options.Runner.Commands().Entries() {
		if strings.Contains(entry.Sent+entry.Command+entry.Output, secret) {
			t.Errorf("the key is in the command log: %+v", entry)
		}
	}
	if len(vault.values) != 1 || vault.values[localKeyName(server.URL)] != secret {
		t.Errorf("vault = %v", vault.values)
	}

	// Een fout van het eindpunt die de sleutel noemt, laat hem niet zien.
	api.reply = func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad key "+secret, http.StatusUnauthorized)
	}
	if _, err := s.SuggestCommitMessage(ctx, dir); err == nil || strings.Contains(fmt.Sprint(err), secret) {
		t.Errorf("error = %v", err)
	} else if local := code(err); local != CodeLocalProblem {
		t.Errorf("error code = %q", local)
	}

	// Een ander adres krijgt de sleutel niet.
	other := (&localAPI{}).server(t)
	if status, err = s.SaveSmallThings(ctx, ProviderLocal, other.URL, "qwen2.5-coder", false); err != nil || status.SmallThings.HasKey {
		t.Errorf("after another endpoint: %+v, %v", status.SmallThings, err)
	}

	if status, err = s.SaveSmallThings(ctx, ProviderLocal, server.URL, "qwen2.5-coder", false); err != nil || status.SmallThings.HasKey {
		t.Errorf("after going back: %+v, %v", status.SmallThings, err)
	}

	// Verwijderen.
	if _, err = s.SaveLocalKey(ctx, secret); err != nil {
		t.Fatal(err)
	}
	if status, err = s.SaveLocalKey(ctx, ""); err != nil || status.SmallThings.HasKey {
		t.Errorf("after removing: %+v, %v", status.SmallThings, err)
	}
	if _, err = s.SaveLocalKey(ctx, "twee\nregels"); code(err) != "invalid_argument" {
		t.Errorf("a key with a line break = %v", err)
	}
}
