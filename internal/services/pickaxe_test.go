package services

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// pickaxeEnv maakt een repository om in de wijzigingen te zoeken, de nieuwste eerst:
//
//	commit code.go     alpha weg, omega erbij
//	commit code.go     alpha := 2 (de regel verandert, het aantal niet)
//	commit notes.txt   beta
//	commit code.go     alpha := 1 (alpha erbij)
func pickaxeEnv(t *testing.T) (*env, *HistoryService) {
	t.Helper()

	e := openRepo(t)
	e.commit("code.go", "alpha := 1\n")
	e.commit("notes.txt", "beta\n")
	e.commit("code.go", "alpha := 2\n")
	e.commit("code.go", "omega\n")

	return e, NewHistoryService(e.repos.workspace)
}

func subjects(page LogPage) []string {
	var got []string
	for _, entry := range page.Entries {
		got = append(got, entry.Subject)
	}

	return got
}

func TestLogSearchesChanges(t *testing.T) {
	t.Parallel()

	e, history := pickaxeEnv(t)
	ctx := context.Background()

	tests := []struct {
		name  string
		query HistoryQuery
		want  int
	}{
		// Erbij (de eerste commit) en weg (de laatste); de wijziging ertussen telt niet bij -S.
		{"tekst", HistoryQuery{Content: "alpha"}, 2},
		{"regex", HistoryQuery{Content: "alpha := [12]", ContentRegex: true}, 3},
		{"met pad", HistoryQuery{Content: "beta", Path: "notes.txt"}, 1},
		{"met ander pad", HistoryQuery{Content: "beta", Path: "code.go"}, 0},
		{"met bericht", HistoryQuery{Content: "alpha", Text: "notes"}, 0},
		{"met auteur en All", HistoryQuery{All: true, Content: "omega", Author: "test"}, 1},
	}
	for _, tt := range tests {
		page, err := history.Log(ctx, e.root, tt.query, 0, 100)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if page.Graph || len(page.Entries) != tt.want {
			t.Errorf("%s: graph %v, %v; want %d commits", tt.name, page.Graph, subjects(page), tt.want)
		}
	}

	// In pagina's, zoals loadMore ze vraagt.
	first, err := history.Log(ctx, e.root, HistoryQuery{Content: "alpha", ContentRegex: true}, 0, 2)
	if err != nil || len(first.Entries) != 2 || !first.HasMore {
		t.Fatalf("eerste pagina = %v, hasMore %v, %v", subjects(first), first.HasMore, err)
	}
	second, err := history.Log(ctx, e.root, HistoryQuery{Content: "alpha", ContentRegex: true}, 2, 2)
	if err != nil || len(second.Entries) != 1 || second.HasMore {
		t.Fatalf("tweede pagina = %v, hasMore %v, %v", subjects(second), second.HasMore, err)
	}
}

func TestLogInvalidRegex(t *testing.T) {
	t.Parallel()

	e, history := pickaxeEnv(t)

	_, err := history.Log(context.Background(), e.root, HistoryQuery{Content: "alpha(", ContentRegex: true}, 0, 100)
	assertCode(t, err, CodeInvalidRegex)
	if serviceErr := (*Error)(nil); !errors.As(err, &serviceErr) || serviceErr.Detail == "" {
		t.Errorf("geen uitleg bij de ongeldige regex: %v", err)
	}

	_, err = history.ContentMatches(context.Background(), e.root, e.rev("HEAD"), "[a", true)
	assertCode(t, err, CodeInvalidRegex)
}

func TestLogSearchCancelled(t *testing.T) {
	t.Parallel()

	e, history := pickaxeEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := history.Log(ctx, e.root, HistoryQuery{Content: "alpha"}, 0, 100)
	assertCode(t, err, CodeCancelled)
}

// Een zoekopdracht (gefilterd, zonder graph) wacht niet op een andere aanroep van Log: een trage
// zoekopdracht in de ene repository houdt Historie van een andere niet op.
func TestFilteredLogDoesNotWait(t *testing.T) {
	t.Parallel()

	e, history := pickaxeEnv(t)

	history.mu.Lock()
	defer history.mu.Unlock()

	done := make(chan error, 1)
	go func() {
		_, err := history.Log(context.Background(), e.root, HistoryQuery{Content: "alpha"}, 0, 100)
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Log met een zoekopdracht wacht op de sessie van de graph")
	}
}

func TestContentMatches(t *testing.T) {
	t.Parallel()

	e, history := pickaxeEnv(t)
	ctx := context.Background()

	e.write("code.go", "omega\ngamma\n")
	e.git("add", "code.go")
	e.commit("notes.txt", "beta\ndelta\n")
	head := e.rev("HEAD")

	for _, tt := range []struct {
		content string
		regex   bool
		want    []string
	}{
		{"GAMMA", false, []string{"code.go"}},
		{"delta", false, []string{"notes.txt"}},
		{"^(gamma|delta)$", true, []string{"code.go", "notes.txt"}},
		{"alpha", false, []string{}},
		{"", false, []string{}},
	} {
		got, err := history.ContentMatches(ctx, e.root, head, tt.content, tt.regex)
		if err != nil {
			t.Fatalf("%q: %v", tt.content, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%q = %#v, want %#v", tt.content, got, tt.want)
		}
	}

	_, err := history.ContentMatches(ctx, e.root, "--output=x", "gamma", false)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.ContentMatches(ctx, e.root, head, "a\x00b", false)
	assertCode(t, err, CodeInvalidArgument)
	_, err = history.Log(ctx, e.root, HistoryQuery{Content: "a\x00b"}, 0, 10)
	assertCode(t, err, CodeInvalidArgument)
}
