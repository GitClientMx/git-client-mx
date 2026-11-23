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

// storyAPI is een nagebootste API die één tekstantwoord geeft en onthoudt wat hij kreeg.
type storyAPI struct {
	reply string
	body  map[string]any
	hits  int
}

func (a *storyAPI) client(t *testing.T) []option.RequestOption {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(data, &a.body)
		a.hits++
		w.Header().Set("Content-Type", "application/json")
		text, _ := json.Marshal(a.reply)
		_, _ = fmt.Fprintf(w, `{"id":"msg","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
			`"content":[{"type":"text","text":%s}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`, text)
	}))
	t.Cleanup(server.Close)

	return []option.RequestOption{option.WithBaseURL(server.URL), option.WithMaxRetries(0)}
}

func (a *storyAPI) userText() string {
	messages, _ := a.body["messages"].([]any)
	if len(messages) == 0 {
		return ""
	}
	content, _ := messages[0].(map[string]any)["content"].([]any)
	if len(content) == 0 {
		return ""
	}
	text, _ := content[0].(map[string]any)["text"].(string)

	return text
}

// storyRepo heeft drie commits die a.txt raken (de laatste na een hernoeming van o.txt) en één die een ander bestand raakt.
// Het token staat in een commitbericht. De hashes komen oud naar nieuw terug.
func storyRepo(t *testing.T) (string, []string) {
	t.Helper()

	dir := newRepo(t)
	var hashes []string

	step := func(message string, change func()) {
		change()
		run(t, dir, "add", ".")
		run(t, dir, "commit", "--quiet", "-m", message)
		hashes = append(hashes, head(t, dir))
	}
	put := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	step("Eerste vorm van o.txt, token "+previewToken, func() { put("o.txt", "een\ntwee\ndrie\nvier\nvijf\nzes\n") })
	step("Naam o.txt wordt b.txt", func() { run(t, dir, "mv", "o.txt", "b.txt") })
	step("Ander bestand", func() { put("los.txt", "los\n") })
	step("b.txt krijgt een zevende regel", func() { put("b.txt", "een\ntwee\ndrie\nvier\nvijf\nzes\nzeven\n") })

	return dir, hashes
}

func TestBuildStoryPromptFollowsRenamesAndRedacts(t *testing.T) {
	dir, hashes := storyRepo(t)

	prompt, err := BuildStoryPrompt(context.Background(), git.NewRunner(), dir, StoryTarget{Path: "b.txt"}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	// intro + drie commits die b.txt raakten, niet de commit van los.txt; oudste eerst.
	var ids []string
	for _, part := range prompt.Parts {
		ids = append(ids, part.ID)
	}
	want := []string{"intro", "c:" + hashes[0], "c:" + hashes[1], "c:" + hashes[3]}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("parts = %v, want %v", ids, want)
	}

	all := prompt.User(nil)
	if strings.Contains(all, previewToken) || !strings.Contains(all, "<redacted>") {
		t.Errorf("the token must be redacted: %s", all)
	}
	if !strings.Contains(all, hashes[3]) || !strings.Contains(all, "zevende regel") || !strings.Contains(all, "1\t0\tb.txt") && !strings.Contains(all, "1 0 b.txt") {
		t.Errorf("the message and the diffstat are missing: %s", all)
	}
	if prompt.Function != storyFunction || prompt.Dir != dir || !prompt.Parts[1].Optional || prompt.Parts[0].Optional {
		t.Errorf("prompt = %+v", prompt)
	}
}

func TestBuildStoryPromptForABranchUsesTheRange(t *testing.T) {
	dir, hashes := storyRepo(t)

	prompt, err := BuildStoryPrompt(context.Background(), git.NewRunner(), dir, StoryTarget{Base: hashes[1], Rev: hashes[3]}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompt.Parts) != 3 || prompt.Parts[1].ID != "c:"+hashes[2] || prompt.Parts[2].ID != "c:"+hashes[3] {
		t.Fatalf("parts = %+v", prompt.Parts)
	}
}

func TestBuildStoryPromptRefusesBadInput(t *testing.T) {
	dir, _ := storyRepo(t)
	ctx := context.Background()
	runner := git.NewRunner()

	for name, target := range map[string]StoryTarget{
		"an option as revision": {Path: "b.txt", Rev: "--output=x"},
		"a branch name as base": {Base: "main", Rev: strings.Repeat("a", 40)},
		"no target":             {},
	} {
		if _, err := BuildStoryPrompt(ctx, runner, dir, target, DefaultModel); err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	if _, err := BuildStoryPrompt(ctx, runner, dir, StoryTarget{Path: "bestaat-niet.txt"}, DefaultModel); !errors.Is(err, ErrNoStoryCommits) {
		t.Errorf("unknown file: err = %v, want ErrNoStoryCommits", err)
	}
}

func TestBuildStoryPromptCutsOffTheOldestCommits(t *testing.T) {
	dir := newRepo(t)
	for i := range maxStoryCommits + 5 {
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(fmt.Sprintf("regel %d\n", i)), 0o600); err != nil {
			t.Fatal(err)
		}
		run(t, dir, "commit", "--quiet", "-am", fmt.Sprintf("wijziging %d", i))
	}

	prompt, err := BuildStoryPrompt(context.Background(), git.NewRunner(), dir, StoryTarget{Path: "a.txt"}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if len(prompt.Parts) != maxStoryCommits+1 || !strings.Contains(prompt.Parts[0].Text, "older commits are left out") {
		t.Fatalf("%d parts, intro %q", len(prompt.Parts), prompt.Parts[0].Text)
	}
	if !strings.Contains(prompt.Parts[len(prompt.Parts)-1].Text, fmt.Sprintf("wijziging %d", maxStoryCommits+4)) {
		t.Error("the newest commit must stay")
	}
}

func TestCompleteStoryKeepsOnlySentencesWithAValidSource(t *testing.T) {
	dir, hashes := storyRepo(t)
	fake := strings.Repeat("c", 40)

	reply := fmt.Sprintf("```json\n%s\n```", mustJSON(t, map[string]any{"sentences": []map[string]any{
		{"text": "It started as o.txt.", "commits": []string{hashes[0], fake}},
		{"text": "It was renamed.", "commits": []string{hashes[1][:10]}},
		{"text": "Invented sentence.", "commits": []string{fake}},
		{"text": "A commit of another file.", "commits": []string{hashes[2]}},
		{"text": "No source at all.", "commits": []string{}},
		{"text": "It grew a line, see " + previewToken + ".", "commits": []string{strings.ToUpper(hashes[3]), hashes[3]}},
	}}))
	api := &storyAPI{reply: reply}
	runner := git.NewRunner()

	prompt, err := BuildStoryPrompt(context.Background(), runner, dir, StoryTarget{Path: "b.txt"}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	story, err := CompleteStory(context.Background(), runner, prompt, testKey, nil, api.client(t)...)
	if err != nil {
		t.Fatal(err)
	}

	if len(story.Sentences) != 3 {
		t.Fatalf("story = %+v, want 3 sentences", story)
	}
	first := story.Sentences[0]
	if len(first.Sources) != 1 || first.Sources[0].Hash != hashes[0] || first.Sources[0].Author != "Test" || first.Sources[0].Date.IsZero() {
		t.Errorf("first = %+v (the fake commit must drop, the rest comes from git)", first)
	}
	if got := story.Sentences[1].Sources[0].Hash; got != hashes[1] {
		t.Errorf("an unambiguous prefix must resolve: %s", got)
	}
	last := story.Sentences[2]
	if len(last.Sources) != 1 || strings.Contains(last.Text, previewToken) {
		t.Errorf("last = %+v (one source, token redacted)", last)
	}
	if strings.Contains(api.userText(), previewToken) {
		t.Error("the token went over the wire")
	}
}

func TestCompleteStoryReadsHashesWithSomethingAroundThemAndTextAfterTheJSON(t *testing.T) {
	dir, hashes := storyRepo(t)
	runner := git.NewRunner()
	// De laatste tekens van een lange hash verkeerd overgeschreven: het voorvoegsel past nog bij precies één commit.
	miscopied := hashes[3][:20] + strings.Repeat("0", 20)
	if miscopied == hashes[3] {
		miscopied = hashes[3][:20] + strings.Repeat("1", 20)
	}

	reply := mustJSON(t, map[string]any{"sentences": []map[string]any{
		{"text": "It started as o.txt.", "commits": []string{"`" + hashes[0][:7] + "`"}},
		{"text": "It was renamed.", "commits": []string{hashes[1][:7] + "…"}},
		{"text": "It grew a line.", "commits": []string{miscopied + " (b.txt krijgt een zevende regel)"}},
	}}) + "\n\nNote: {this is not part of the answer}"
	api := &storyAPI{reply: reply}

	prompt, err := BuildStoryPrompt(context.Background(), runner, dir, StoryTarget{Path: "b.txt"}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if !prompt.Structured {
		t.Error("a story is JSON the app reads: a cut-off answer must be an error")
	}

	story, err := CompleteStory(context.Background(), runner, prompt, testKey, nil, api.client(t)...)
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, sentence := range story.Sentences {
		got = append(got, sentence.Sources[0].Hash)
	}
	if want := []string{hashes[0], hashes[1], hashes[3]}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("sources = %v, want %v", got, want)
	}
}

func TestResolveSentRefusesAnAmbiguousPrefix(t *testing.T) {
	t.Parallel()

	a := "1234567" + strings.Repeat("a", 33)
	b := "1234567" + strings.Repeat("b", 33)

	if _, ok := resolveSent("1234567", []string{a, b}); ok {
		t.Error("a prefix of two commits is no source")
	}
	if hash, ok := resolveSent("1234567b", []string{a, b}); !ok || hash != b {
		t.Errorf("resolveSent = %q, %v, want b", hash, ok)
	}
	if _, ok := resolveSent(strings.Repeat("c", 40), []string{a, b}); ok {
		t.Error("a hash that is not in the list is no source")
	}
}

func TestCompleteStoryDropsStruckCommitsAndLogsWhatWasSent(t *testing.T) {
	dir, hashes := storyRepo(t)
	runner := git.NewRunner()
	api := &storyAPI{reply: mustJSON(t, map[string]any{"sentences": []map[string]any{
		{"text": "Only the struck one.", "commits": []string{hashes[1]}},
		{"text": "The first.", "commits": []string{hashes[0], hashes[1]}},
	}})}

	prompt, err := BuildStoryPrompt(context.Background(), runner, dir, StoryTarget{Path: "b.txt"}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	story, err := CompleteStory(context.Background(), runner, prompt, testKey, []string{"c:" + hashes[1]}, api.client(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if len(story.Sentences) != 1 || len(story.Sentences[0].Sources) != 1 || story.Sentences[0].Sources[0].Hash != hashes[0] {
		t.Fatalf("story = %+v: a commit the user struck is not a valid source", story)
	}
	if strings.Contains(api.userText(), hashes[1]) {
		t.Error("the struck commit went to Claude")
	}

	logged := false
	for _, entry := range runner.Commands().Entries() {
		if entry.Kind == "claude" && strings.Contains(entry.Sent, hashes[0]) {
			logged = true
		}
	}
	if !logged {
		t.Error("the call is not in the command log")
	}
}

func TestCompleteStoryGivesNothingWithoutASource(t *testing.T) {
	dir, _ := storyRepo(t)
	runner := git.NewRunner()
	fake := strings.Repeat("d", 40)

	for name, reply := range map[string]string{
		"plain text":     "It grew over time.",
		"broken json":    `{"sentences": [`,
		"no sentences":   `{"sentences":[]}`,
		"only fake":      mustJSON(t, map[string]any{"sentences": []map[string]any{{"text": "x", "commits": []string{fake}}}}),
		"too short hash": mustJSON(t, map[string]any{"sentences": []map[string]any{{"text": "x", "commits": []string{"abc"}}}}),
	} {
		prompt, err := BuildStoryPrompt(context.Background(), runner, dir, StoryTarget{Path: "b.txt"}, DefaultModel)
		if err != nil {
			t.Fatal(err)
		}

		api := &storyAPI{reply: reply}
		if _, err := CompleteStory(context.Background(), runner, prompt, testKey, nil, api.client(t)...); !errors.Is(err, ErrNoSources) {
			t.Errorf("%s: err = %v, want ErrNoSources", name, err)
		}
	}
}

func TestCompleteStoryWithEverythingStruckSendsNothing(t *testing.T) {
	dir, hashes := storyRepo(t)
	runner := git.NewRunner()
	api := &storyAPI{reply: "{}"}

	prompt, err := BuildStoryPrompt(context.Background(), runner, dir, StoryTarget{Path: "b.txt"}, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	excluded := []string{"c:" + hashes[0], "c:" + hashes[1], "c:" + hashes[3]}
	if _, err := CompleteStory(context.Background(), runner, prompt, testKey, excluded, api.client(t)...); !errors.Is(err, ErrNothingSelected) || api.hits != 0 {
		t.Errorf("err = %v, hits = %d", err, api.hits)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}
