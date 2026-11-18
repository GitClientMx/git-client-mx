package assistant

import (
	"context"
	"encoding/json"
	"errors"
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
)

func TestParseReview(t *testing.T) {
	answer := `{"summary":" Past a.txt aan. ","findings":[` +
		`{"severity":"info","file":"a.txt","line":1,"message":"Een tip."},` +
		`{"severity":"error","file":".env","line":2,"message":"Een API-sleutel."},` +
		`{"severity":"onzin","file":"b","line":1,"message":"weg"},` +
		`{"severity":"warning","file":"a.txt","line":-3,"message":"console.log"},` +
		`{"severity":"warning","file":"a.txt","line":4,"message":"  "}]}`

	review, err := parseReview("```json\n" + answer + "\n```")
	if err != nil {
		t.Fatal(err)
	}
	if review.Summary != "Past a.txt aan." || len(review.Findings) != 3 {
		t.Fatalf("review = %+v", review)
	}
	if review.Findings[0].Severity != SeverityError || review.Findings[1].Severity != SeverityWarning || review.Findings[1].Line != 0 {
		t.Errorf("findings = %+v", review.Findings)
	}

	if _, err := parseReview("geen json"); err == nil {
		t.Error("parseReview(no json) = nil error")
	}
}

func TestReviewStaged(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()

	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		textReply(`{"summary":"Klaar om te committen.","findings":[]}`)(w, r)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	if _, err := ReviewStaged(ctx, runner, dir, DefaultModel, testKey, client...); !errors.Is(err, ErrNothingStaged) {
		t.Fatalf("ReviewStaged(nothing staged) = %v", err)
	}

	write(t, dir, "console.log('hier')\n")
	run(t, dir, "add", "a.txt")

	review, err := ReviewStaged(ctx, runner, dir, DefaultModel, testKey, client...)
	if err != nil {
		t.Fatal(err)
	}
	if review.Summary != "Klaar om te committen." || len(review.Findings) != 0 {
		t.Errorf("review = %+v", review)
	}
	if content := fmt.Sprint(body["messages"]); !strings.Contains(content, "+console.log('hier')") || !strings.Contains(content, "Branch: main") {
		t.Errorf("request = %s", content)
	}
}

func TestReviewBranch(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()

	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		textReply(`{"summary":"Klaar om te mergen.","findings":[{"severity":"warning","file":"b.txt","line":1,"message":"Debugcode."}]}`)(w, r)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	base := strings.TrimSpace(run(t, dir, "rev-parse", "HEAD"))
	run(t, dir, "switch", "--quiet", "-c", "agent/x")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("console.log('agent')\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "b.txt")
	run(t, dir, "commit", "--quiet", "-m", "b")
	head := strings.TrimSpace(run(t, dir, "rev-parse", "HEAD"))

	review, err := ReviewBranch(ctx, runner, dir, base, head, "agent/x", DefaultModel, testKey, client...)
	if err != nil {
		t.Fatal(err)
	}
	if review.Summary != "Klaar om te mergen." || len(review.Findings) != 1 || review.Findings[0].Severity != SeverityWarning {
		t.Errorf("review = %+v", review)
	}
	content := fmt.Sprint(body["messages"])
	for _, want := range []string{"Branch: agent/x", "Changed files:", "Diff since the branch split off:", "+console.log('agent')"} {
		if !strings.Contains(content, want) {
			t.Errorf("request mist %q: %s", want, content)
		}
	}
	if system := fmt.Sprint(body["system"]); !strings.Contains(system, "right before it is merged") {
		t.Errorf("system = %s", system)
	}

	// Niets te mergen, of geen hash: geen verzoek.
	if _, err := ReviewBranch(ctx, runner, dir, head, head, "agent/x", DefaultModel, testKey, client...); !errors.Is(err, ErrNothingStaged) {
		t.Errorf("ReviewBranch zonder verschil = %v", err)
	}
	if _, err := ReviewBranch(ctx, runner, dir, "main", head, "agent/x", DefaultModel, testKey, client...); !errors.Is(err, git.ErrInvalidRevision) {
		t.Errorf("ReviewBranch met een naam = %v", err)
	}
}
