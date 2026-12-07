package assistant

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// splitRepo heeft een basis en een commit die a.txt wijzigt en twee bestanden toevoegt; het token staat in een daarvan.
func splitRepo(t *testing.T) (dir, tip string) {
	t.Helper()

	dir = newRepo(t)
	commit := func(message string, files map[string]string) {
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		run(t, dir, "add", ".")
		run(t, dir, "commit", "--quiet", "-m", message)
	}

	commit("basis", map[string]string{"a.txt": "een\ntwee\n"})
	commit("wip", map[string]string{"a.txt": "EEN\ntwee\n", "b.txt": "nieuw\n", "env.txt": "token " + previewToken + "\n"})

	return dir, head(t, dir)
}

func TestSplitSuggestion(t *testing.T) {
	dir, tip := splitRepo(t)
	api := &storyAPI{reply: "```json\n" + `{"commits":[{"message":"Shout\n\nbody","units":["U1"]},{"message":"Add files","units":["U2","U3"]}]}` + "\n```"}

	prompt, err := BuildSplitPrompt(context.Background(), git.NewRunner(), dir, tip, tip, DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	if user := prompt.User(nil); strings.Contains(user, previewToken) || !strings.Contains(user, "+EEN") || !strings.Contains(user, "U3: env.txt") {
		t.Fatalf("unexpected prompt:\n%s", user)
	}

	// Doorgestreepte inhoud gaat niet mee, maar het onderdeel blijft in de lijst.
	suggestion, err := CompleteSplit(context.Background(), nil, prompt, "key", []string{splitPartPrefix + "U2"}, api.client(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if sent := api.userText(); strings.Contains(sent, "+nieuw") || !strings.Contains(sent, "U2: b.txt") {
		t.Fatalf("unexpected text sent:\n%s", sent)
	}
	if len(suggestion.Commits) != 2 || suggestion.Commits[0].Message != "Shout" || suggestion.Commits[0].Units[0].Path != "a.txt" ||
		suggestion.Commits[0].Units[0].Hunk != 0 || suggestion.Commits[0].Units[0].Header == "" || suggestion.Commits[1].Units[1].Hunk != -1 {
		t.Fatalf("unexpected suggestion: %+v", suggestion)
	}
}

func TestSplitSuggestionRefusesInvalidAnswers(t *testing.T) {
	units := splitUnits{{Path: "a.txt", Hunk: 0}, {Path: "b.txt", Hunk: -1}}

	for name, reply := range map[string]string{
		"no json":      "I would make two commits.",
		"one commit":   `{"commits":[{"message":"all","units":["U1","U2"]}]}`,
		"empty commit": `{"commits":[{"message":"a","units":["U1","U2"]},{"message":"b","units":[]}]}`,
		"unknown":      `{"commits":[{"message":"a","units":["U1"]},{"message":"b","units":["U2","U9"]}]}`,
		"twice":        `{"commits":[{"message":"a","units":["U1","U2"]},{"message":"b","units":["U2"]}]}`,
		"no message":   `{"commits":[{"message":" ","units":["U1"]},{"message":"b","units":["U2"]}]}`,
		"cut off json": `{"commits":[{"message":"a","units":["U1"]}`,
	} {
		if _, err := checkSplit(reply, units); !errors.Is(err, ErrInvalidSplit) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	three := append(splitUnits{{Path: "c.txt", Hunk: -1}}, units...)
	if _, err := checkSplit(`{"commits":[{"message":"a","units":["U1"]},{"message":"b","units":["U2"]}]}`, three); !errors.Is(err, ErrInvalidSplit) {
		t.Errorf("a change in no commit: got %v", err)
	}
}

func TestSplitSuggestionOnlyForLocalCommits(t *testing.T) {
	dir, tip := splitRepo(t)

	if _, err := BuildSplitPrompt(context.Background(), git.NewRunner(), dir, tip, strings.Repeat("a", 40), DefaultModel); !errors.Is(err, ErrSplitStale) {
		t.Errorf("stale head: got %v", err)
	}

	run(t, dir, "update-ref", "refs/remotes/origin/main", tip)
	if _, err := BuildSplitPrompt(context.Background(), git.NewRunner(), dir, tip, tip, DefaultModel); !errors.Is(err, ErrSplitPushed) {
		t.Errorf("pushed commit: got %v", err)
	}
}
