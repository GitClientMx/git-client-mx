package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// reasonsRepo is een repository met een branch die twee bestanden toevoegt, waarvan één met een token.
func reasonsRepo(t *testing.T) (dir, base, head string) {
	t.Helper()

	dir = newRepo(t)
	base = run(t, dir, "rev-parse", "HEAD")
	run(t, dir, "checkout", "--quiet", "-b", "agent/x")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("url = https://jan:"+previewToken+"@github.com/x/y.git\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "c.txt"), []byte("drie\nvier\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "b.txt", "c.txt")
	run(t, dir, "commit", "--quiet", "-m", "Voeg b en c toe")

	return dir, base, run(t, dir, "rev-parse", "HEAD")
}

// reasonsAPI antwoordt met een vast JSON-antwoord en onthoudt wat hij kreeg.
func reasonsAPI(t *testing.T, answer string) (client []option.RequestOption, body *string) {
	t.Helper()

	received := ""
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		received = string(data)
		encoded, _ := json.Marshal(answer)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
			`"content":[{"type":"text","text":`+string(encoded)+`}],`+
			`"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	t.Cleanup(api.Close)

	return []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}, &received
}

func TestBuildFileReasonsPromptHasNameDiffstatAndRedaction(t *testing.T) {
	dir, base, head := reasonsRepo(t)

	prompt, err := BuildFileReasonsPrompt(context.Background(), git.NewRunner(), dir, "agent/x", base, head, true)
	if err != nil {
		t.Fatal(err)
	}

	var files []PromptPart
	for _, part := range prompt.Parts {
		if part.Optional {
			files = append(files, part)
		}
	}
	if len(files) != 2 || files[0].Label != "b.txt" || files[1].Label != "c.txt" {
		t.Fatalf("file parts = %+v", files)
	}
	if !strings.Contains(files[1].Text, "File: c.txt (+2 −0)") {
		t.Errorf("zonder bestandsnaam en diffstat: %q", files[1].Text)
	}

	user := prompt.User(nil)
	if strings.Contains(user, previewToken) || files[0].Redactions != 1 || !strings.Contains(user, "Voeg b en c toe") {
		t.Errorf("prompt = %q", user)
	}

	if _, err := BuildFileReasonsPrompt(context.Background(), git.NewRunner(), dir, "agent/x", head, head, false); err == nil {
		t.Error("zonder verschil hoort er geen prompt te zijn")
	}
	if _, err := BuildFileReasonsPrompt(context.Background(), git.NewRunner(), dir, "agent/x", "--output=x", head, false); err == nil {
		t.Error("een optie als revisie is geen fout")
	}
}

func TestParseFileReasonsKeepsOnlyKnownFiles(t *testing.T) {
	got, err := parseFileReasons("```json\n"+`{"files":[{"file":"b.txt","why":"Adds\nthe  config"},{"file":"zzz.txt","why":"verzonnen"},{"file":"b.txt","why":"dubbel"},{"file":"c.txt","why":"  "}]}`+"\n```", []string{"b.txt", "c.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Reasons) != 1 || got.Reasons[0].File != "b.txt" || got.Reasons[0].Why != "Adds the config" {
		t.Errorf("reasons = %+v", got.Reasons)
	}

	if _, err := parseFileReasons("geen json", []string{"b.txt"}); err == nil {
		t.Error("geen json is geen fout")
	}
	if _, err := parseFileReasons(`{"files":[{"file":"x","why":"y"}]}`, []string{"b.txt"}); err == nil {
		t.Error("zonder bruikbare zin is geen fout")
	}
}

func TestFileReasonsPreviewThenSend(t *testing.T) {
	dir, base, head := reasonsRepo(t)
	client, body := reasonsAPI(t, `{"files":[{"file":"b.txt","why":"Adds the config."},{"file":"c.txt","why":"Adds numbers."}]}`)

	s := &Service{options: ServiceOptions{
		Settings: settings.NewStore(filepath.Join(t.TempDir(), "settings.json")),
		Runner:   git.NewRunner(),
		IsOpen:   func(string) bool { return true },
		Client:   client,
	}, key: testKey}
	ctx := context.Background()

	preview, err := s.PreviewFileReasons(ctx, dir, "agent/x", base, head, true)
	if err != nil || preview.Prompt.ID == "" || *body != "" {
		t.Fatalf("Preview = %+v, %v, verstuurd %q", preview, err, *body)
	}

	// c.txt doorgestreept: het gaat niet mee en krijgt geen zin, ook al noemt het antwoord het.
	reasons, err := s.SendFileReasons(ctx, dir, preview.Prompt.ID, []string{"file:c.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(reasons.Reasons) != 1 || reasons.Reasons[0].File != "b.txt" {
		t.Errorf("reasons = %+v", reasons.Reasons)
	}
	if strings.Contains(*body, "c.txt (+2") || strings.Contains(*body, previewToken) {
		t.Errorf("verstuurd = %s", *body)
	}

	// Een preview verstuur je één keer.
	if _, err := s.SendFileReasons(ctx, dir, preview.Prompt.ID, nil); code(err) != CodeNoPreview {
		t.Errorf("Send(again) = %v", err)
	}
}
