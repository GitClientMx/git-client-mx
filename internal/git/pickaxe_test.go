package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// pickaxeRepo maakt een rechte lijn van commits om in de inhoud te zoeken:
//
//	add    code.go: "alpha := 1"          (alpha erbij)
//	beta   docs/b.txt: "beta"             (een ander bestand)
//	change code.go: "alpha := 2"          (de regel met alpha verandert, het aantal niet)
//	both   code.go en docs/b.txt samen    (gamma in code.go, delta in docs/b.txt)
//	remove code.go: alleen gamma          (alpha weg)
func pickaxeRepo(t *testing.T) (dir string, hashes map[string]string) {
	t.Helper()

	dir = newRepo(t)
	hashes = map[string]string{}
	hashes["add"] = commit(t, dir, "code.go", "alpha := 1\n")
	hashes["beta"] = commit(t, dir, "docs/b.txt", "beta\n")
	hashes["change"] = commit(t, dir, "code.go", "alpha := 2\n")
	write(t, dir, "code.go", "alpha := 2\ngamma\n")
	git(t, dir, "add", "code.go")
	hashes["both"] = commit(t, dir, "docs/b.txt", "beta\ndelta\n")
	hashes["remove"] = commit(t, dir, "code.go", "gamma\n")

	return dir, hashes
}

// names geeft de namen uit hashes van de commits, in volgorde.
func names(commits []Commit, hashes map[string]string) []string {
	var got []string
	for _, c := range commits {
		for name, hash := range hashes {
			if hash == c.Hash {
				got = append(got, name)
			}
		}
	}

	return got
}

func TestLogContent(t *testing.T) {
	t.Parallel()

	dir, h := pickaxeRepo(t)
	r := NewRunner()
	ctx := context.Background()

	tests := []struct {
		name string
		opt  LogOptions
		want []string
	}{
		// -S: alleen waar alpha erbij kwam of verdween, niet waar de regel alleen veranderde.
		{"tekst erbij en weg", LogOptions{Content: "alpha"}, []string{"remove", "add"}},
		{"zonder hoofdletters", LogOptions{Content: "ALPHA"}, []string{"remove", "add"}},
		{"tekst is letterlijk", LogOptions{Content: "alpha := [0-9]"}, nil},
		// -G: elke commit die een regel toevoegde of weghaalde die past.
		{"regex", LogOptions{Content: "alpha := [0-9]", ContentRegex: true}, []string{"remove", "change", "add"}},
		{"regex zonder hoofdletters", LogOptions{Content: "^ALPHA", ContentRegex: true}, []string{"remove", "change", "add"}},
		{"met pad", LogOptions{Content: "beta", Path: "docs"}, []string{"beta"}},
		{"met ander pad", LogOptions{Content: "beta", Path: "code.go"}, nil},
		{"met bestand (--follow)", LogOptions{Content: "gamma", Path: "code.go"}, []string{"both"}},
		{"met bericht", LogOptions{Content: "alpha", Grep: "docs"}, nil},
		{"met bericht dat past", LogOptions{Content: "delta", Grep: "docs/b.txt"}, []string{"both"}},
		{"met All", LogOptions{All: true, Content: "delta"}, []string{"both"}},
		{"met paginering", LogOptions{Content: "alpha", ContentRegex: true, Skip: 1, Limit: 1}, []string{"change"}},
	}
	for _, tt := range tests {
		if !tt.opt.Filtered() {
			t.Errorf("%s: Filtered() = false", tt.name)
		}

		commits, err := r.Log(ctx, dir, tt.opt)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := names(commits, h); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// Een zoektekst die op een optie lijkt, blijft een zoektekst: hij zit vast aan -S.
func TestLogContentIsNeverAnOption(t *testing.T) {
	t.Parallel()

	dir, h := pickaxeRepo(t)
	output := filepath.Join(t.TempDir(), "uit.txt")

	for _, content := range []string{"--output=" + output, "-p", "--all"} {
		commits, err := NewRunner().Log(context.Background(), dir, LogOptions{Content: content})
		if err != nil || len(commits) != 0 {
			t.Errorf("%q: %v, %v", content, names(commits, h), err)
		}
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("--output werd een optie: %v", err)
	}
}

func TestLogContentInvalidRegex(t *testing.T) {
	t.Parallel()

	dir, _ := pickaxeRepo(t)
	r := NewRunner()
	ctx := context.Background()

	_, err := r.Log(ctx, dir, LogOptions{Content: "alpha(", ContentRegex: true})
	var regexErr *RegexError
	if !errors.As(err, &regexErr) || regexErr.Reason == "" {
		t.Fatalf("ongeldige regex: %v (%T)", err, err)
	}

	// Als tekst is hetzelfde gewoon een zoekterm.
	if _, err := r.Log(ctx, dir, LogOptions{Content: "alpha("}); err != nil {
		t.Errorf("als tekst: %v", err)
	}

	_, err = r.ContentFiles(ctx, dir, trim(git(t, dir, "rev-parse", "HEAD")), nil, "[a", true)
	if !errors.As(err, &regexErr) {
		t.Errorf("ContentFiles met ongeldige regex: %v (%T)", err, err)
	}
}

func TestLogContentCancelled(t *testing.T) {
	t.Parallel()

	dir, _ := pickaxeRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := NewRunner().Log(ctx, dir, LogOptions{Content: "alpha", ContentRegex: true}); !errors.Is(err, context.Canceled) {
		t.Errorf("afgebroken: %v", err)
	}
}

func TestContentFiles(t *testing.T) {
	t.Parallel()

	dir, h := pickaxeRepo(t)
	r := NewRunner()
	ctx := context.Background()

	tests := []struct {
		name    string
		hash    string
		parents []string
		content string
		regex   bool
		want    []string
	}{
		{"één van twee bestanden", h["both"], []string{h["change"]}, "gamma", false, []string{"code.go"}},
		{"het andere bestand", h["both"], []string{h["change"]}, "DELTA", false, []string{"docs/b.txt"}},
		{"regex in beide", h["both"], []string{h["change"]}, "^(gamma|delta)$", true, []string{"code.go", "docs/b.txt"}},
		{"eerste commit", h["add"], nil, "alpha", false, []string{"code.go"}},
		{"geen treffer", h["change"], []string{h["beta"]}, "alpha", false, []string{}},
		{"lege zoekterm", h["change"], []string{h["beta"]}, "", false, nil},
	}
	for _, tt := range tests {
		got, err := r.ContentFiles(ctx, dir, tt.hash, tt.parents, tt.content, tt.regex)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s = %#v, want %#v", tt.name, got, tt.want)
		}
	}

	// Een hernoemd bestand staat er met zijn nieuwe pad in.
	git(t, dir, "mv", "code.go", "main.go")
	write(t, dir, "main.go", "gamma\nepsilon\n")
	git(t, dir, "add", "main.go")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "hernoemd")
	renamed := trim(git(t, dir, "rev-parse", "HEAD"))

	got, err := r.ContentFiles(ctx, dir, renamed, []string{h["remove"]}, "epsilon", false)
	if err != nil || !reflect.DeepEqual(got, []string{"main.go"}) {
		t.Errorf("hernoemd = %v, %v", got, err)
	}

	if _, err := r.ContentFiles(ctx, dir, "--output=x", nil, "alpha", false); !errors.Is(err, ErrInvalidRevision) {
		t.Errorf("ongeldige hash: %v", err)
	}
}
