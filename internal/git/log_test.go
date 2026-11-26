package git

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseRefs(t *testing.T) {
	t.Parallel()

	got := ParseRefs("HEAD -> refs/heads/main, refs/remotes/origin/main, refs/remotes/origin/HEAD, tag: refs/tags/v1.0, refs/stash")
	want := []Ref{
		{Name: "main", Kind: RefBranch, Current: true},
		{Name: "origin/main", Kind: RefRemote},
		{Name: "v1.0", Kind: RefTag},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseRefs() = %+v, want %+v", got, want)
	}

	if got := ParseRefs("HEAD, refs/heads/feature/x"); !reflect.DeepEqual(got, []Ref{{Name: "HEAD", Kind: RefHead}, {Name: "feature/x", Kind: RefBranch}}) {
		t.Errorf("losgekoppeld = %+v", got)
	}
	if got := ParseRefs(""); got != nil {
		t.Errorf("leeg = %+v", got)
	}
}

func TestParseCommits(t *testing.T) {
	t.Parallel()

	record := strings.Join([]string{"abc", "p1 p2", "Ann", "ann@x", "1700000000", "Bob", "bob@x", "1700000060", "HEAD -> refs/heads/main", "Onderwerp"}, "\x00")

	commits, err := parseCommits([]byte(record + "\x1e\n"))
	if err != nil {
		t.Fatal(err)
	}

	want := Commit{
		Hash: "abc", Parents: []string{"p1", "p2"},
		AuthorName: "Ann", AuthorEmail: "ann@x", AuthorTime: time.Unix(1700000000, 0).UTC(),
		CommitterName: "Bob", CommitterEmail: "bob@x", CommitTime: time.Unix(1700000060, 0).UTC(),
		Refs: []Ref{{Name: "main", Kind: RefBranch, Current: true}}, Subject: "Onderwerp",
	}
	if len(commits) != 1 || !reflect.DeepEqual(commits[0], want) {
		t.Errorf("parseCommits() = %+v", commits)
	}

	if _, err := parseCommits([]byte("te\x00weinig\x1e")); err == nil {
		t.Error("verwachtte een fout bij te weinig velden")
	}
}

func TestValidHash(t *testing.T) {
	t.Parallel()

	for _, ok := range []string{"abcd", "0123456789abcdef0123456789abcdef01234567"} {
		if !ValidHash(ok) {
			t.Errorf("ValidHash(%q) = false", ok)
		}
	}
	for _, bad := range []string{"", "abc", "ABCD", "--output=x", "HEAD", "abcd~1", "abcd efgh"} {
		if ValidHash(bad) {
			t.Errorf("ValidHash(%q) = true", bad)
		}
	}
}

// historyRepo maakt: a (root) - b - c op main, en feature vanaf b met f; daarna merge m op main.
func historyRepo(t *testing.T) (dir string, hashes map[string]string) {
	t.Helper()

	dir = newRepo(t)
	hashes = map[string]string{}
	hashes["a"] = commit(t, dir, "a.txt", "a\n")
	hashes["b"] = commit(t, dir, "b.txt", "b\n")
	git(t, dir, "switch", "--quiet", "--create", "feature")
	hashes["f"] = commitAs(t, dir, "f.txt", "f\n", "Feature werk", "Fien <fien@example.invalid>")
	git(t, dir, "switch", "--quiet", "main")
	hashes["c"] = commit(t, dir, "map/c.txt", "c\n")
	git(t, dir, "merge", "--quiet", "--no-ff", "--no-gpg-sign", "-m", "Merge feature", "feature")
	hashes["m"] = trim(git(t, dir, "rev-parse", "HEAD"))
	git(t, dir, "tag", "v1", hashes["b"])

	return dir, hashes
}

func TestLogOrderAndRefs(t *testing.T) {
	t.Parallel()

	dir, h := historyRepo(t)

	commits, err := NewRunner().Log(context.Background(), dir, LogOptions{All: true})
	if err != nil {
		t.Fatal(err)
	}

	order := map[string]int{}
	for i, c := range commits {
		order[c.Hash] = i
	}
	if len(commits) != 5 {
		t.Fatalf("%d commits, want 5", len(commits))
	}
	// Kinderen altijd voor hun ouders.
	for _, c := range commits {
		for _, p := range c.Parents {
			if order[p] <= order[c.Hash] {
				t.Errorf("ouder %s staat niet na %s", p, c.Hash)
			}
		}
	}
	if commits[0].Hash != h["m"] || !reflect.DeepEqual(commits[0].Refs, []Ref{{Name: "main", Kind: RefBranch, Current: true}}) {
		t.Errorf("eerste = %+v", commits[0])
	}
	if b := commits[order[h["b"]]]; !reflect.DeepEqual(b.Refs, []Ref{{Name: "v1", Kind: RefTag}}) {
		t.Errorf("refs van b = %+v", b.Refs)
	}
}

func TestLogPagingAndFilters(t *testing.T) {
	t.Parallel()

	dir, h := historyRepo(t)
	r := NewRunner()
	ctx := context.Background()

	page, err := r.Log(ctx, dir, LogOptions{All: true, Skip: 1, Limit: 2})
	if err != nil || len(page) != 2 {
		t.Fatalf("pagina = %d commits, %v", len(page), err)
	}

	tests := []struct {
		name string
		opt  LogOptions
		want []string
	}{
		{"tekst", LogOptions{All: true, Grep: "FEATURE"}, []string{"m", "f"}},
		{"auteur", LogOptions{All: true, Author: "fien"}, []string{"f"}},
		{"tekst en auteur samen", LogOptions{All: true, Grep: "merge", Author: "fien"}, nil},
		{"pad", LogOptions{All: true, Path: "map"}, []string{"c"}},
		{"alleen HEAD", LogOptions{}, []string{"m", "c", "f", "b", "a"}},
		{"letterlijk, geen regex", LogOptions{All: true, Grep: "f.*"}, nil},
	}
	for _, tt := range tests {
		commits, err := r.Log(ctx, dir, tt.opt)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}

		var got []string
		for _, c := range commits {
			for name, hash := range h {
				if hash == c.Hash {
					got = append(got, name)
				}
			}
		}
		if tt.name == "alleen HEAD" {
			// Volgorde tussen c en f hangt af van de datum; alleen de set telt.
			if len(got) != len(tt.want) {
				t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
			}

			continue
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestLogOfUnbornBranch(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)

	for _, all := range []bool{false, true} {
		commits, err := NewRunner().Log(context.Background(), dir, LogOptions{All: all})
		if err != nil || len(commits) != 0 {
			t.Errorf("All=%v: %v, %v", all, commits, err)
		}
	}
}

func TestCommitDetails(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	write(t, dir, "a.txt", "a\n")
	git(t, dir, "add", "a.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "Onderwerp\n\nEerste alinea.\n\nTweede alinea.")
	hash := trim(git(t, dir, "rev-parse", "HEAD"))

	details, err := NewRunner().CommitDetails(context.Background(), dir, hash)
	if err != nil {
		t.Fatal(err)
	}
	if details.Subject != "Onderwerp" || details.Body != "Eerste alinea.\n\nTweede alinea." || details.Hash != hash {
		t.Errorf("CommitDetails() = %+v", details)
	}

	if _, err := NewRunner().CommitDetails(context.Background(), dir, "--output=x"); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("ongeldige hash: %v", err)
	}
}

// commitAs maakt een commit met een eigen auteur en bericht.
func commitAs(t *testing.T, dir, file, content, message, author string) string {
	t.Helper()

	write(t, dir, file, content)
	git(t, dir, "add", "--", file)
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "--author="+author, "-m", message)

	return trim(git(t, dir, "rev-parse", "HEAD"))
}

// RootDir als pad geeft de commits die bestanden direct in de root raken, niet die in mappen (de Repository tour).
func TestLogRootFilesOnly(t *testing.T) {
	t.Parallel()

	dir, h := historyRepo(t)

	commits, err := NewRunner().Log(context.Background(), dir, LogOptions{All: true, Path: RootDir})
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]bool{}
	for _, c := range commits {
		got[c.Hash] = true
	}
	for _, name := range []string{"a", "b", "f"} {
		if !got[h[name]] {
			t.Errorf("commit %s ontbreekt bij de bestanden in de root", name)
		}
	}
	if got[h["c"]] {
		t.Error("commit c raakte alleen map/c.txt, maar telt mee bij de root")
	}
}
