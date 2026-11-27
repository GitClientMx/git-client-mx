package services

import (
	"context"
	"strings"
	"testing"
)

func TestCommitStripsCommentLinesAndAddsTrailers(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.write("a.txt", "a\n")
	e.git("add", "a.txt")

	_, err := e.commits.CommitWithCoAuthors(ctx, e.root, "Onderwerp\n\n# een opmerking\nToelichting\n", false, false, []CoAuthor{{Name: "Ada Lovelace", Email: "ada@example.org"}})
	if err != nil {
		t.Fatal(err)
	}

	got, err := e.commits.LastMessage(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Onderwerp\n\nToelichting\n\nCo-authored-by: Ada Lovelace <ada@example.org>"; got != want {
		t.Fatalf("bericht = %q, wil %q", got, want)
	}
}

func TestAmendKeepsLinesThatStartWithTheCommentChar(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	const message = "Onderwerp\n\n# Kop in de toelichting"

	e.write("a.txt", "a\n")
	e.git("add", "a.txt")
	e.git("commit", "--quiet", "--no-gpg-sign", "-m", "Onderwerp", "-m", "# Kop in de toelichting")

	if _, err := e.commits.Commit(context.Background(), e.root, message, true); err != nil {
		t.Fatal(err)
	}

	got, _ := e.commits.LastMessage(context.Background(), e.root)
	if got != message {
		t.Fatalf("bericht = %q", got)
	}
}

func TestCommitWithOnlyCommentLinesIsEmpty(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.write("a.txt", "a\n")
	e.git("add", "a.txt")

	_, err := e.commits.Commit(context.Background(), e.root, "# alleen een opmerking\n", false)
	assertCode(t, err, CodeInvalidArgument)
}

func TestCommitHonoursCommentChar(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.git("config", "core.commentChar", ";")
	e.write("a.txt", "a\n")
	e.git("add", "a.txt")

	if _, err := e.commits.Commit(context.Background(), e.root, "Fix #12\n; weg\n", false); err != nil {
		t.Fatal(err)
	}

	got, _ := e.commits.LastMessage(context.Background(), e.root)
	if got != "Fix #12" {
		t.Fatalf("bericht = %q", got)
	}
}

func TestTemplateAndSuggestions(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()

	if got, err := e.commits.Template(ctx, e.root); err != nil || got != "" {
		t.Fatalf("zonder sjabloon: %q, %v", got, err)
	}

	e.write("sjabloon.txt", "feat: \n# uitleg\n")
	e.git("config", "commit.template", "sjabloon.txt")
	if got, err := e.commits.Template(ctx, e.root); err != nil || !strings.HasPrefix(got, "feat: ") {
		t.Fatalf("sjabloon: %q, %v", got, err)
	}

	e.commit("a.txt", "a\n")
	e.git("-c", "user.name=Ada Lovelace", "-c", "user.email=ada@example.org", "commit", "--quiet", "--allow-empty", "--no-gpg-sign", "-m", "x")

	got, err := e.commits.CoAuthorSuggestions(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	// De gebruiker zelf (user.email uit de testconfig) staat er niet bij.
	if len(got) != 1 || got[0].Email != "ada@example.org" {
		t.Fatalf("suggesties = %+v", got)
	}
}
