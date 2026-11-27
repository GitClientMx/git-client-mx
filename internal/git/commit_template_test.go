package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommitTemplateReadsTheConfiguredFile(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "sjabloon.txt", "type: onderwerp\n\n# Leg uit waarom\n")
	git(t, dir, "config", "commit.template", "sjabloon.txt")

	got, err := NewRunner().CommitTemplate(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got != "type: onderwerp\n\n# Leg uit waarom\n" {
		t.Fatalf("template = %q", got)
	}
}

func TestCommitTemplateIsEmptyWithoutUsableFile(t *testing.T) {
	t.Parallel()

	r := NewRunner()
	ctx := context.Background()

	// Geen sjabloon ingesteld.
	dir := newRepo(t)
	if got, err := r.CommitTemplate(ctx, dir); err != nil || got != "" {
		t.Fatalf("zonder instelling: %q, %v", got, err)
	}

	// Een bestand dat ontbreekt, een map en een bestand boven de limiet.
	if err := os.Mkdir(filepath.Join(dir, "map"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "groot.txt", strings.Repeat("x", MaxTemplateSize+1))
	write(t, dir, "precies.txt", strings.Repeat("x", MaxTemplateSize))

	for _, path := range []string{"bestaat-niet.txt", "map", "groot.txt"} {
		git(t, dir, "config", "commit.template", path)

		if got, err := r.CommitTemplate(ctx, dir); err != nil || got != "" {
			t.Fatalf("%s: %d bytes, %v", path, len(got), err)
		}
	}

	git(t, dir, "config", "commit.template", "precies.txt")
	if got, _ := r.CommitTemplate(ctx, dir); len(got) != MaxTemplateSize {
		t.Fatalf("precies op de limiet: %d bytes", len(got))
	}
}

func TestCommentPrefix(t *testing.T) {
	t.Parallel()

	r := NewRunner()
	ctx := context.Background()
	dir := newRepo(t)

	if got := r.CommentPrefix(ctx, dir); got != "#" {
		t.Fatalf("standaard = %q", got)
	}

	git(t, dir, "config", "core.commentChar", ";")
	if got := r.CommentPrefix(ctx, dir); got != ";" {
		t.Fatalf("commentChar = %q", got)
	}

	git(t, dir, "config", "core.commentChar", "auto")
	if got := r.CommentPrefix(ctx, dir); got != "#" {
		t.Fatalf("auto = %q", got)
	}
}

func TestStripComments(t *testing.T) {
	t.Parallel()

	cases := []struct{ name, message, prefix, want string }{
		{"standaard", "Onderwerp\n\n# weg\nBlijft\n", "#", "Onderwerp\n\nBlijft"},
		{"ander teken", "Onderwerp\n; weg\n# blijft\n", ";", "Onderwerp\n# blijft"},
		{"alleen opmerkingen", "# een\n# twee\n", "#", ""},
		{"niet aan het begin van de regel", "Fix #12 in x\n", "#", "Fix #12 in x"},
		{"crlf", "Onderwerp\r\n# weg\r\nTekst\r\n", "#", "Onderwerp\nTekst"},
		{"leeg teken geldt als #", "a\n# b\n", "", "a"},
	}

	for _, c := range cases {
		if got := StripComments(c.message, c.prefix); got != c.want {
			t.Errorf("%s: %q, wil %q", c.name, got, c.want)
		}
	}
}

func TestCoAuthorTrailer(t *testing.T) {
	t.Parallel()

	got, err := CoAuthor{Name: " Ada Lovelace ", Email: "ada@example.org"}.Trailer()
	if err != nil || got != "Co-authored-by: Ada Lovelace <ada@example.org>" {
		t.Fatalf("trailer = %q, %v", got, err)
	}

	for _, bad := range []CoAuthor{
		{Name: "", Email: "a@b.c"},
		{Name: "A", Email: ""},
		{Name: "A", Email: "geen-apenstaart"},
		{Name: "A\nSigned-off-by: x", Email: "a@b.c"},
		{Name: "A <x>", Email: "a@b.c"},
		{Name: "A", Email: "a@b.c>\nX: y"},
	} {
		if _, err := bad.Trailer(); err == nil {
			t.Errorf("%+v moet geweigerd worden", bad)
		}
	}
}

func TestCommitWithCoAuthorsAddsTrailers(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.txt", "a\n")
	git(t, dir, "add", "a.txt")

	err := NewRunner().CommitWithCoAuthors(context.Background(), dir, "Onderwerp\n\nToelichting", false, false, []CoAuthor{
		{Name: "Ada Lovelace", Email: "ada@example.org"},
		{Name: "Grace Hopper", Email: "grace@example.org"},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := "Onderwerp\n\nToelichting\n\nCo-authored-by: Ada Lovelace <ada@example.org>\nCo-authored-by: Grace Hopper <grace@example.org>"
	if got := trim(git(t, dir, "log", "-1", "--format=%B")); strings.TrimSpace(got) != want {
		t.Fatalf("bericht = %q", got)
	}
}

func TestCommitWithInvalidCoAuthorMakesNoCommit(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.txt", "a\n")
	git(t, dir, "add", "a.txt")

	err := NewRunner().CommitWithCoAuthors(context.Background(), dir, "Onderwerp", false, false, []CoAuthor{{Name: "A\nB", Email: "a@b.c"}})
	if err == nil {
		t.Fatal("een ongeldige mede-auteur moet de commit tegenhouden")
	}
	if has, _ := NewRunner().HasStagedChanges(context.Background(), dir); !has {
		t.Fatal("de index moet gestaged blijven")
	}
}

func TestCoAuthorSuggestions(t *testing.T) {
	t.Parallel()

	r := NewRunner()
	ctx := context.Background()
	dir := newRepo(t)

	if got, err := r.CoAuthorSuggestions(ctx, dir, 10); err != nil || len(got) != 0 {
		t.Fatalf("zonder commits: %v, %v", got, err)
	}

	commit(t, dir, "a.txt", "a\n")
	for _, file := range []string{"b.txt", "c.txt"} {
		write(t, dir, file, "x\n")
		git(t, dir, "add", file)
		git(t, dir, "-c", "user.name=Ada Lovelace", "-c", "user.email=ada@example.org", "commit", "--quiet", "--no-gpg-sign", "-m", file)
	}

	got, err := r.CoAuthorSuggestions(ctx, dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (CoAuthor{Name: "Ada Lovelace", Email: "ada@example.org", Commits: 2}) || got[1].Email != "test@example.invalid" {
		t.Fatalf("suggesties = %+v", got)
	}
}
