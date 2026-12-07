package releasenotes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
)

// testGitConfig is de globale git-config van de tests: een identiteit, en niets van de ontwikkelaar
// (commit-signing, hooks, een echte credential helper).
const testGitConfig = "[user]\n\tname = Test\n\temail = test@example.invalid\n[commit]\n\tgpgsign = false\n[maintenance]\n\tauto = false\n"

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "releasenotes-gitconfig")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	defer os.RemoveAll(dir)

	global := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(global, []byte(testGitConfig), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}
	for name, value := range map[string]string{
		"GIT_CONFIG_GLOBAL":       global,
		"GIT_CONFIG_NOSYSTEM":     "1",
		"GIT_CEILING_DIRECTORIES": os.TempDir(),
	} {
		if err := os.Setenv(name, value); err != nil {
			fmt.Fprintln(os.Stderr, err)

			return 1
		}
	}

	return m.Run()
}

// repo is een repository waarin elke stap een oplopende datum krijgt: de volgorde van `git log` hangt
// dan niet af van de seconde waarin de test liep.
type repo struct {
	t   *testing.T
	dir string
	n   int
}

func newRepo(t *testing.T) *repo {
	t.Helper()

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is niet geïnstalleerd")
	}

	r := &repo{t: t, dir: t.TempDir()}
	r.git("init", "--quiet", "--initial-branch=main")

	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()

	r.n++
	date := time.Date(2026, 11, 1, 12, 0, r.n, 0, time.UTC).Format(time.RFC3339)
	runner := git.NewRunner()
	runner.SetExtraEnv([]string{"GIT_AUTHOR_DATE=" + date, "GIT_COMMITTER_DATE=" + date})

	out, err := runner.Run(context.Background(), r.dir, args...)
	if err != nil {
		r.t.Fatalf("git %v: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

// commit maakt een commit met een eigen bestand, zodat er nooit een conflict is.
func (r *repo) commit(subject string) {
	r.t.Helper()

	r.commitFiles(subject, fmt.Sprintf("f%d.txt", r.n))
}

// commitFiles maakt een commit die deze bestanden schrijft.
func (r *repo) commitFiles(subject string, files ...string) {
	r.t.Helper()

	for _, file := range files {
		path := filepath.Join(r.dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(subject), 0o600); err != nil {
			r.t.Fatal(err)
		}
		r.git("add", "--", file)
	}
	r.git("commit", "--quiet", "-m", subject)
}

// branch maakt branch name vanaf main, met commits, en gaat terug naar main.
func (r *repo) branch(name string, subjects ...string) {
	r.t.Helper()

	r.git("switch", "--quiet", "--create", name, "main")
	for _, subject := range subjects {
		r.commit(subject)
	}
	r.git("switch", "--quiet", "main")
}

// merge voegt een branch met een merge-commit in main, met dit bericht.
func (r *repo) merge(name, message string) {
	r.t.Helper()

	r.git("merge", "--quiet", "--no-ff", "-m", message, name)
}

func build(t *testing.T, r *repo, previous, ref string) string {
	t.Helper()

	notes, err := Build(context.Background(), git.NewRunner(), r.dir, previous, ref)
	if err != nil {
		t.Fatalf("Build(%q, %q): %v", previous, ref, err)
	}

	return notes
}

func TestBuildMixedHistory(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.git("tag", "v1")

	r.commit("Gewone wijziging")

	// Een merge zonder reden: de commits die hij binnenbracht.
	r.branch("feat", "Feat A", "Feat B")
	r.merge("feat", "Merge branch 'feat'")

	// Een merge van de app: de reden, en wat in het bericht het sjabloon is, blijft eruit.
	r.branch("agent/x", "Werk van x")
	r.merge("agent/x", "Merge branch 'agent/x': Ondertekende tags\n\nWhy:\n- Teken tags\n  Approach: git tag -s\n\nCommits (1):\n- abc1234 Werk van x")

	// Een merge met een verhaal van Claude: de eerste alinea mee, op één regel.
	r.branch("agent/y", "Werk van y")
	r.merge("agent/y", "Merge branch 'agent/y': Compare ververst\n\nCompare ververst vanzelf\nals een branch verschuift.\n\nVerder nog dit en dat.")

	// Een verhaal dat te lang is voor een lijst, blijft weg.
	r.branch("agent/z", "Werk van z")
	r.merge("agent/z", "Merge branch 'agent/z': Lang verhaal\n\n"+strings.Repeat("woord ", 80))

	// Main kreeg intussen een commit; de branch haalt hem binnen en main volgt met een fast-forward.
	// De merge "Merge main in" brengt dan die ene commit mee, en geen van beide staat er dubbel in.
	r.branch("sync", "Werk op sync")
	r.commit("Direct op main")
	r.git("switch", "--quiet", "sync")
	r.git("merge", "--quiet", "-m", "Merge main in sync", "main")
	r.git("switch", "--quiet", "main")
	r.git("merge", "--quiet", "--ff-only", "sync")

	r.commit("Laatste")
	r.git("tag", "v2")

	want := strings.Join([]string{
		"Wat er veranderd is sinds v1:",
		"",
		"- Laatste",
		"- Direct op main",
		"- Werk op sync",
		"- Lang verhaal",
		"- Compare ververst",
		"  Compare ververst vanzelf als een branch verschuift.",
		"- Ondertekende tags",
		"- Feat B",
		"- Feat A",
		"- Gewone wijziging",
		"",
	}, "\n")

	if got := build(t, r, "v1", "v2"); got != want {
		t.Errorf("notes:\n%s\nwil:\n%s", got, want)
	}
}

// Zonder merges met een reden is het gewoon wat `git log --no-merges` ook geeft, in een vaste
// volgorde: niets gaat verloren en niets staat er dubbel in.
func TestBuildKeepsEveryCommit(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.git("tag", "v1")
	r.branch("a", "A1", "A2")
	r.branch("b", "B1")
	r.merge("a", "Merge branch 'a'")
	r.commit("Midden")
	r.merge("b", "Merge branch 'b'")
	r.git("tag", "v2")

	notes := build(t, r, "v1", "v2")

	var got []string
	for line := range strings.SplitSeq(notes, "\n") {
		if subject, ok := strings.CutPrefix(line, "- "); ok {
			got = append(got, subject)
		}
	}

	var want []string
	for line := range strings.SplitSeq(r.git("log", "--no-merges", "--format=%s", "v1..v2"), "\n") {
		want = append(want, line)
	}

	if len(got) != len(want) {
		t.Fatalf("notes hebben %d regels, git log --no-merges %d:\n%s", len(got), len(want), notes)
	}
	seen := map[string]int{}
	for _, subject := range got {
		seen[subject]++
	}
	for _, subject := range want {
		if seen[subject] != 1 {
			t.Errorf("%q staat %d keer in de notes; wil 1:\n%s", subject, seen[subject], notes)
		}
	}
}

func TestBuildSkipsDocsAndBindings(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.git("tag", "v1")

	r.commitFiles("Bindings bijgewerkt", "frontend/bindings/models.ts")
	r.commitFiles("Roadmap", "docs/ROADMAP.md")

	for name, files := range map[string][]string{
		"roadmap":  {"docs/a.md", "frontend/bindings/a.ts"},
		"functie":  {"docs/b.md", "internal/b.go"},
		"lijkt-op": {"docs-site/c.md"},
	} {
		r.git("switch", "--quiet", "--create", name, "main")
		r.commitFiles("Werk van "+name, files...)
		r.git("switch", "--quiet", "main")
		r.merge(name, "Merge branch '"+name+"': Reden "+name)
	}

	// Code die naar docs verhuist, is wel een verandering.
	r.git("mv", "internal/b.go", "docs/b.go")
	r.git("commit", "--quiet", "-m", "Verhuisd")
	r.git("tag", "v2")

	got := build(t, r, "v1", "v2")

	for _, want := range []string{"Reden functie", "Reden lijkt-op", "Verhuisd"} {
		if !strings.Contains(got, "- "+want+"\n") {
			t.Errorf("%q ontbreekt:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Bindings", "Roadmap", "Reden roadmap"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("%q hoort niet in de notes:\n%s", unwanted, got)
		}
	}
}

func TestBuildFirstReleaseAndEmpty(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.commit("Tweede")
	r.git("tag", "v1")

	if got, want := build(t, r, "", "v1"), "Wat er veranderd is:\n\n- Tweede\n- Start\n"; got != want {
		t.Errorf("eerste release:\n%s\nwil:\n%s", got, want)
	}

	r.git("tag", "v1.1")

	if got, want := build(t, r, "v1", "v1.1"), "Geen wijzigingen sinds v1.\n"; got != want {
		t.Errorf("zonder wijzigingen = %q; wil %q", got, want)
	}
}

func TestBuildRefusals(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.git("tag", "v1")

	for name, args := range map[string][2]string{
		"optie als tag":    {"v1", "--output=/tmp/x"},
		"optie als vorige": {"--all", "v1"},
		"revisie-syntax":   {"v1", "main~1"},
		"bereik als naam":  {"v1", "main..v1"},
		"lege tag":         {"v1", ""},
	} {
		_, err := Build(context.Background(), git.NewRunner(), r.dir, args[0], args[1])
		if !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("%s: Build(%q, %q) = %v; wil ErrInvalidRevision", name, args[0], args[1], err)
		}
	}

	// Een naam die er niet is, is een fout van git en geen lege notes.
	if _, err := Build(context.Background(), git.NewRunner(), r.dir, "v1", "v9"); err == nil {
		t.Error("Build met een tag die er niet is, gaf geen fout")
	}
}

func TestRender(t *testing.T) {
	t.Parallel()

	got := Render("v1", []Entry{{Subject: "Een"}, {Subject: "Twee", Detail: "Toelichting"}})

	if want := "Wat er veranderd is sinds v1:\n\n- Een\n- Twee\n  Toelichting\n"; got != want {
		t.Errorf("Render = %q; wil %q", got, want)
	}
}

func TestWhyMergeSubjects(t *testing.T) {
	t.Parallel()

	for subject, want := range map[string]string{
		"Merge branch 'agent/x': Ondertekende tags":   "Ondertekende tags",
		"Merge branch 'claude/x-940b3e'":              "",
		"Merge branch 'refs/heads/claude/blame-9a4e'": "",
		"Merge main in agent/x":                       "",
		"Merge branch 'main' into claude/x":           "",
		"Merge branch 'agent/x':":                     "",
		"Merge branch 'agent/x': ":                    "",
		"Ondertekende tags":                           "",
	} {
		got := ""
		if match := whyMerge.FindStringSubmatch(subject); match != nil {
			got = match[1]
		}
		if got != want {
			t.Errorf("whyMerge(%q) = %q; wil %q", subject, got, want)
		}
	}
}

// note zet een note van record_intent bij de commit met dit onderwerp.
func (r *repo) note(subject, text string) {
	r.t.Helper()

	hash := r.git("log", "--all", "--format=%H", "--grep=^"+subject+"$", "-1")
	if hash == "" {
		r.t.Fatalf("geen commit %q", subject)
	}
	if err := git.NewRunner().AppendNote(context.Background(), r.dir, git.IntentNotes, hash, text); err != nil {
		r.t.Fatal(err)
	}
}

func buildWithQuestions(t *testing.T, r *repo) string {
	t.Helper()

	notes, err := BuildWith(context.Background(), git.NewRunner(), r.dir, "v1", "v2", Options{AgentNotes: true})
	if err != nil {
		t.Fatal(err)
	}

	return notes
}

func TestBuildWithAgentQuestions(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.git("tag", "v1")

	r.commit("Gewone wijziging")
	r.note("Gewone wijziging", "Request: Waarom faalt de login?\nApproach: De sessie vernieuwen.")

	// Een merge zonder reden: elke commit krijgt zijn eigen vraag.
	r.branch("feat", "Feat A", "Feat B")
	r.note("Feat A", "Request: Voeg retries toe")
	r.merge("feat", "Merge branch 'feat'")

	// Een merge met een reden: de vragen van de commits erin staan onder het item, zonder dubbele.
	r.branch("agent/x", "Werk van x", "Meer werk van x")
	r.note("Werk van x", "Request: Teken tags\nApproach: git tag -s")
	r.note("Meer werk van x", "Request: Teken tags\n\nRequest: Laat zien wie tekende")
	r.merge("agent/x", "Merge branch 'agent/x': Ondertekende tags")

	r.commit("Laatste")
	r.git("tag", "v2")

	want := strings.Join([]string{
		"Wat er veranderd is sinds v1:",
		"",
		"- Laatste",
		"- Ondertekende tags",
		"  Why: Teken tags",
		"  Why: Laat zien wie tekende",
		"- Feat B",
		"- Feat A",
		"  Why: Voeg retries toe",
		"- Gewone wijziging",
		"  Why: Waarom faalt de login?",
		"",
	}, "\n")

	got := buildWithQuestions(t, r)
	if got != want {
		t.Errorf("notes:\n%s\nwil:\n%s", got, want)
	}
	if strings.Contains(got, "De sessie vernieuwen") || strings.Contains(got, "git tag -s") {
		t.Error("de aanpak hoort er niet in te staan, alleen de vraag")
	}

	// Zonder de keuze staan de vragen er niet in, ook al zijn er notes.
	if plain := build(t, r, "v1", "v2"); strings.Contains(plain, "Why:") {
		t.Errorf("zonder AgentNotes staan er vragen in:\n%s", plain)
	}
}

func TestBuildWithAgentQuestionsWithoutNotes(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.git("tag", "v1")
	r.commit("Zonder note")
	r.git("tag", "v2")

	// Zonder notes-ref, en met een note die niets zegt over deze commits: gewoon de notes.
	if got, plain := buildWithQuestions(t, r), build(t, r, "v1", "v2"); got != plain {
		t.Errorf("zonder notes:\n%s\nwil:\n%s", got, plain)
	}
	r.note("Start", "Request: Iets anders")
	if got, plain := buildWithQuestions(t, r), build(t, r, "v1", "v2"); got != plain {
		t.Errorf("met een note bij een andere commit:\n%s\nwil:\n%s", got, plain)
	}
}

func TestLongQuestionsAreCut(t *testing.T) {
	r := newRepo(t)

	r.commit("Start")
	r.git("tag", "v1")
	r.commit("Lang")
	r.note("Lang", "Request: "+strings.Repeat("woord ", 80))
	r.git("tag", "v2")

	got := buildWithQuestions(t, r)
	for line := range strings.SplitSeq(got, "\n") {
		if strings.HasPrefix(line, "  Why: ") && (len([]rune(line)) > len("  Why: ")+maxWhy+1 || !strings.HasSuffix(line, "…")) {
			t.Errorf("de vraag is niet ingekort: %q", line)
		}
	}
}

func TestLeadingSentences(t *testing.T) {
	t.Parallel()

	long := "Eerste zin. Tweede zin. " + strings.Repeat("woord ", 20) + "Laatste zin."

	cases := []struct {
		name, text string
		limit      int
		want       string
	}{
		{"past", "Kort verhaal.", 50, "Kort verhaal."},
		{"kapt op zinsgrens", long, 30, "Eerste zin. Tweede zin."},
		{"eerste zin te lang", strings.Repeat("woord ", 20) + "einde.", 30, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := leadingSentences(tc.text, tc.limit); got != tc.want {
				t.Errorf("leadingSentences = %q; wil %q", got, tc.want)
			}
		})
	}
}
