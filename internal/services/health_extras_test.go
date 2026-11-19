package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// De namen die alleen in normalisatie verschillen: één teken of een letter met een los accent.
const (
	eAcuteNFC = "é"
	eAcuteNFD = "é"
)

func TestDecompose(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, in, want string }{
		{"ascii", "readme.md", "readme.md"},
		{"samengesteld", "caf" + eAcuteNFC, "café"},
		{"al ontleed", "café", "café"},
		{"umlaut", "ü.txt", "ü.txt"},
		{"twee accenten", "ệ", "ệ"},
		{"cyrillisch", "й", "й"},
		{"hangul", "한", "한"},
		{"hangul zonder eind", "가", "가"},
		{"ongemoeid", "日本語", "日本語"},
	}
	for _, tt := range tests {
		if got := decompose(tt.in); got != tt.want {
			t.Errorf("%s: decompose(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestNameForm(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"plain":                       "composed",
		"caf" + eAcuteNFC:             "composed",
		"caf" + eAcuteNFD:             "decomposed",
		"caf" + eAcuteNFC + eAcuteNFD: "mixed",
	} {
		if got := nameForm(in); got != want {
			t.Errorf("nameForm(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHealthNormalization(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.addToIndex(map[string]string{
		"caf" + eAcuteNFC + ".txt": "1\n",
		"caf" + eAcuteNFD + ".txt": "2\n",
		"d" + eAcuteNFC + "/a":     "3\n",
		"d" + eAcuteNFD + "/a":     "4\n",
		"enkel" + eAcuteNFC:        "5\n",
		"gewoon/bestand":           "6\n",
		"über/x":                   "7\n",
		"über/y":                  "8\n",
		"한글.txt":                   "9\n",
		"한글.txt":               "10\n",
	})

	check := env.health().Normalization

	var got [][]string
	for _, group := range check.Groups {
		got = append(got, group.Paths)
		if len(group.Forms) != len(group.Paths) {
			t.Errorf("Forms %v hoort bij Paths %v", group.Forms, group.Paths)
		}
	}
	// Een bestand in botsende mappen noemt hij ook, zoals bij hoofdletters.
	want := [][]string{
		{"caf" + eAcuteNFC + ".txt", "caf" + eAcuteNFD + ".txt"},
		{"d" + eAcuteNFC + "/", "d" + eAcuteNFD + "/"},
		{"d" + eAcuteNFC + "/a", "d" + eAcuteNFD + "/a"},
		{"über/", "über/"},
		{"한글.txt", "한글.txt"},
	}
	for _, group := range want {
		slices.Sort(group)
	}
	slices.SortFunc(want, func(a, b []string) int { return strings.Compare(a[0], b[0]) })
	if check.Count != len(want) || !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("Normalization = %q (count %d), want %q", got, check.Count, want)
	}
}

func TestHealthNormalizationForms(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.addToIndex(map[string]string{"README": "1\n", "x" + eAcuteNFC: "2\n"})
	if check := env.health().Normalization; check.Count != 0 || check.Groups == nil {
		t.Errorf("zonder botsing: %+v", check)
	}

	env.addToIndex(map[string]string{"x" + eAcuteNFD: "3\n"})
	groups := env.health().Normalization.Groups
	if len(groups) != 1 || !slices.Equal(groups[0].Forms, []string{"decomposed", "composed"}) {
		t.Errorf("groups = %+v", groups)
	}
}

func TestRenormalizeStagesOnlyTrackedFiles(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	ctx := context.Background()
	env.git("config", "core.autocrlf", "false")
	env.commit("crlf.txt", "a\r\nb\r\n")
	env.commit("lf.txt", "a\nb\n")
	env.write("new.txt", "a\r\n")
	env.write(".gitattributes", "* text=auto\n")
	head := env.rev("HEAD")

	changed, err := NewHealthService(env.workspace).Renormalize(ctx, env.root)
	if err != nil {
		t.Fatal(err)
	}

	if changed != 1 {
		t.Errorf("changed = %d, want 1", changed)
	}
	if got := env.index("crlf.txt"); got != "a\nb\n" {
		t.Errorf("de index heeft %q, want LF", got)
	}
	// Niets gecommit, het bestand in de werkmap blijft zoals het was, en niet-gevolgde bestanden
	// (ook .gitattributes zelf) blijven buiten de index.
	if env.rev("HEAD") != head {
		t.Error("er is gecommit")
	}
	env.assertContent("crlf.txt", "a\r\nb\r\n")
	out, err := env.workspace.git.Read(ctx, env.root, "ls-files", "--stage")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "new.txt") || strings.Contains(string(out), ".gitattributes") {
		t.Errorf("een niet-gevolgd bestand is toegevoegd:\n%s", out)
	}

	// Een tweede keer is er niets meer te doen.
	changed, err = NewHealthService(env.workspace).Renormalize(ctx, env.root)
	if err != nil || changed != 0 {
		t.Errorf("tweede keer: changed = %d, err = %v", changed, err)
	}
}

func TestRenormalizeRefusesConflicts(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.commit("a.txt", "a\n")
	var input strings.Builder
	for stage, content := range []string{"1\n", "2\n", "3\n"} {
		out, err := git.NewRunner().RunInput(context.Background(), env.dir, []byte(content), "hash-object", "-w", "--stdin")
		if err != nil {
			t.Fatal(err)
		}
		input.WriteString("100644 " + strings.TrimSpace(string(out)) + " " + string(rune('1'+stage)) + "\tc.txt\n")
	}
	if _, err := git.NewRunner().RunInput(context.Background(), env.dir, []byte(input.String()), "update-index", "--index-info"); err != nil {
		t.Fatal(err)
	}

	_, err := NewHealthService(env.workspace).Renormalize(context.Background(), env.root)

	assertCode(t, err, CodeConflict)
}

func TestRenormalizeRequiresOpenRepositoryAndIsExclusive(t *testing.T) {
	t.Parallel()

	env := newEnv(t)

	_, err := NewHealthService(env.workspace).Renormalize(context.Background(), env.dir)
	assertCode(t, err, CodeNotOpen)

	open := openRepo(t)
	release, err := open.workspace.acquire(open.root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, err = NewHealthService(open.workspace).Renormalize(context.Background(), open.root)
	assertCode(t, err, CodeBusy)
}

func TestAutoCheck(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.addToIndex(map[string]string{"aux.txt": "1\n", "README": "2\n"})
	service := NewHealthService(env.workspace)

	auto, err := service.AutoCheck(context.Background(), env.root)
	if err != nil {
		t.Fatal(err)
	}

	if auto.Skipped || auto.Report.Files != 2 || auto.Report.ReservedNames.Count != 1 {
		t.Errorf("AutoCheck = %+v", auto)
	}

	// Een afgebroken controle geeft een fout en geen rapport.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.AutoCheck(ctx, env.root); err == nil {
		t.Error("AutoCheck met een afgebroken ctx hoort een fout te geven")
	}

	_, err = service.AutoCheck(context.Background(), env.dir+"-niet-open")
	assertCode(t, err, CodeNotOpen)
}

func TestIndexEntryCount(t *testing.T) {
	t.Parallel()

	env := openRepo(t)
	env.addToIndex(map[string]string{"a": "1\n", "b": "2\n", "c": "3\n"})

	count, ok := indexEntryCount(filepath.Join(env.dir, ".git", "index"))
	if !ok || count != 3 {
		t.Errorf("indexEntryCount = %d, %v; want 3", count, ok)
	}

	if _, ok := indexEntryCount(filepath.Join(env.dir, "bestaat-niet")); ok {
		t.Error("een ontbrekend bestand hoort ok=false te geven")
	}
	other := filepath.Join(t.TempDir(), "index")
	if err := os.WriteFile(other, []byte("geen index, wel lang genoeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := indexEntryCount(other); ok {
		t.Error("een bestand zonder DIRC hoort ok=false te geven")
	}
}
