package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

func TestWriteMergeMessage(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()
	base := run(t, dir, "rev-parse", "HEAD")
	run(t, dir, "switch", "--quiet", "-c", "agent/drie")
	write(t, dir, "drie\n")
	run(t, dir, "commit", "--quiet", "-am", "Zet a.txt op drie")
	head := run(t, dir, "rev-parse", "HEAD")

	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
			`"content":[{"type":"text","text":"Merge branch 'agent/drie': a.txt telt tot drie\n\nDe gebruiker vroeg erom."}],`+
			`"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":120,"output_tokens":14}}`)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	dossier := services.MergeDossier{
		Branch:     "agent/drie",
		Base:       "main",
		BaseCommit: base,
		Head:       head,
		Commits:    []services.DossierCommit{{Hash: head, Subject: "Zet a.txt op drie"}},
		Requests:   []services.DossierRequest{{Request: "Laat a.txt tot drie tellen", Approaches: []string{"Eén regel aangepast"}}},
		Files:      1,
		Insertions: 1,
		Deletions:  1,
		Status:     &services.AgentStatus{State: services.AgentDone, Message: "Klaar, tests groen"},
	}

	message, err := writeMergeMessage(ctx, runner, dir, dossier, client...)
	if err != nil {
		t.Fatal(err)
	}
	if message != "Merge branch 'agent/drie': a.txt telt tot drie\n\nDe gebruiker vroeg erom." {
		t.Errorf("message = %q", message)
	}

	if body["model"] != commitMessageModel {
		t.Errorf("model = %v", body["model"])
	}
	content := fmt.Sprint(body["messages"])
	for _, want := range []string{
		"Branch: agent/drie", "Merged into: main", "tweede", "Request: Laat a.txt tot drie tellen",
		"Approach: Eén regel aangepast", "status report (done):", "Klaar, tests groen", "- Zet a.txt op drie", "a.txt | 2",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("request misses %q: %s", want, content)
		}
	}

	if _, err := writeMergeMessage(ctx, runner, dir, services.MergeDossier{BaseCommit: "--all", Head: head}, client...); err == nil {
		t.Error("writeMergeMessage met een optie als basis lukte")
	}
}

// writeMergeMessage gaat de route van Service.WriteMergeMessage zonder de preview: BuildMergeMessagePrompt en dan
// CompleteMergeMessage.
func writeMergeMessage(ctx context.Context, runner *git.Runner, root string, dossier services.MergeDossier, extra ...option.RequestOption) (string, error) {
	prompt, err := BuildMergeMessagePrompt(ctx, runner, root, dossier)
	if err != nil {
		return "", err
	}

	return CompleteMergeMessage(ctx, runner, prompt, testKey, nil, extra...)
}
