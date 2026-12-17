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
	"reflect"
	"slices"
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

	review, err := reviewBranch(ctx, runner, dir, base, head, nil, client...)
	if err != nil {
		t.Fatal(err)
	}
	if review.Summary != "Klaar om te mergen." || len(review.Findings) != 1 || review.Findings[0].Severity != SeverityWarning {
		t.Errorf("review = %+v", review)
	}
	content := fmt.Sprint(body["messages"])
	for _, want := range []string{"Branch: agent/x", "Diff since the branch split off:", "+console.log('agent')"} {
		if !strings.Contains(content, want) {
			t.Errorf("request mist %q: %s", want, content)
		}
	}
	if system := fmt.Sprint(body["system"]); !strings.Contains(system, "right before it is merged") {
		t.Errorf("system = %s", system)
	}

	// Niets te mergen, of geen hash: geen verzoek.
	if _, err := reviewBranch(ctx, runner, dir, head, head, nil, client...); !errors.Is(err, ErrNothingStaged) {
		t.Errorf("reviewBranch zonder verschil = %v", err)
	}
	if _, err := reviewBranch(ctx, runner, dir, "main", head, nil, client...); !errors.Is(err, git.ErrInvalidRevision) {
		t.Errorf("reviewBranch met een naam = %v", err)
	}
}

func TestReviewBranchAsksForAVerdictPerSmell(t *testing.T) {
	dir := newRepo(t)
	runner := git.NewRunner()
	ctx := context.Background()

	var body map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &body)
		textReply(`{"summary":"Let op.","findings":[],"smells":[`+
			`{"smell":2,"warranted":false,"reason":"  Windows-only test.  "},`+
			`{"smell":1,"warranted":true,"reason":"The test hides a real failure."},`+
			`{"smell":1,"warranted":false,"reason":"dubbel"},`+
			`{"smell":0,"warranted":true,"reason":"geen nummer"},`+
			`{"smell":3,"warranted":true,"reason":"  "}]}`)(w, r)
	}))
	t.Cleanup(api.Close)
	client := []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)}

	base := strings.TrimSpace(run(t, dir, "rev-parse", "HEAD"))
	run(t, dir, "switch", "--quiet", "-c", "agent/x")
	if err := os.WriteFile(filepath.Join(dir, "b_test.go"), []byte("package b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "b_test.go")
	run(t, dir, "commit", "--quiet", "-m", "b")
	head := strings.TrimSpace(run(t, dir, "rev-parse", "HEAD"))

	smells := []SmellNote{
		{Kind: "skipped-test", Pattern: "t.Skip", File: "b_test.go", Line: 4, Text: `t.Skip("later")`},
		{Kind: "removed-test", File: "old_test.go"},
	}
	review, err := reviewBranch(ctx, runner, dir, base, head, smells, client...)
	if err != nil {
		t.Fatal(err)
	}

	// De oordelen staan op volgorde van het teken, zonder dubbele, lege of onbruikbare.
	want := []SmellVerdict{{Smell: 1, Warranted: true, Reason: "The test hides a real failure."}, {Smell: 2, Warranted: false, Reason: "Windows-only test."}}
	if !reflect.DeepEqual(review.Smells, want) {
		t.Errorf("verdicts = %+v", review.Smells)
	}

	content := fmt.Sprint(body["messages"])
	for _, part := range []string{"1. skipped-test t.Skip in b_test.go:4", "2. removed-test in old_test.go"} {
		if !strings.Contains(content, part) {
			t.Errorf("request mist %q: %s", part, content)
		}
	}
	if system := fmt.Sprint(body["system"]); !strings.Contains(system, `"warranted"`) {
		t.Errorf("system asks for no verdicts: %s", system)
	}

	// Zonder smells geen vraag om een oordeel, en geen stuk in de preview.
	prompt, err := BuildBranchReviewPrompt(ctx, runner, dir, base, head, "agent/x", nil, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(prompt.System, "warranted") {
		t.Errorf("system without smells = %s", prompt.System)
	}
	for _, part := range prompt.Parts {
		if part.ID == "smells" {
			t.Errorf("part smells without smells")
		}
	}
}

func TestSmellsOfAReviewCanBeLeftOut(t *testing.T) {
	dir := newRepo(t)
	ctx := context.Background()

	base := strings.TrimSpace(run(t, dir, "rev-parse", "HEAD"))
	run(t, dir, "switch", "--quiet", "-c", "agent/x")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "add", "b.txt")
	run(t, dir, "commit", "--quiet", "-m", "b")
	head := strings.TrimSpace(run(t, dir, "rev-parse", "HEAD"))

	prompt, err := BuildBranchReviewPrompt(ctx, git.NewRunner(), dir, base, head, "agent/x", []SmellNote{{Kind: "suppressed", Pattern: "//nolint", File: "b.go", Line: 2}}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	index := slices.IndexFunc(prompt.Parts, func(p PromptPart) bool { return p.ID == "smells" })
	if index < 0 || !prompt.Parts[index].Optional {
		t.Fatalf("the smells must be a part the user can strike: %+v", prompt.Parts)
	}
	if strings.Contains(prompt.User([]string{"smells"}), "//nolint") || !strings.Contains(prompt.User(nil), "//nolint") {
		t.Error("striking the part must leave the smells out of the request")
	}
}

// reviewBranch gaat de route van Service.ReviewBranch zonder de preview: BuildBranchReviewPrompt en dan CompleteReview,
// voor de branch agent/x.
func reviewBranch(ctx context.Context, runner *git.Runner, root, base, head string, smells []SmellNote, extra ...option.RequestOption) (Review, error) {
	prompt, err := BuildBranchReviewPrompt(ctx, runner, root, base, head, "agent/x", smells, DefaultModel)
	if err != nil {
		return Review{}, err
	}

	return CompleteReview(ctx, runner, prompt, testKey, nil, extra...)
}
