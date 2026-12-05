package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// mergeRepo is newRepo met een schone werkmap, met de groep merge aan en alles goedgekeurd.
func mergeRepo(t *testing.T) *repo {
	t.Helper()

	r := newRepo(t)
	r.git("checkout", "--", "a.txt")
	if err := os.Remove(filepath.Join(r.dir, "nieuw.txt")); err != nil {
		t.Fatal(err)
	}
	r.app.actions = settings.MCPActions{Merge: true}
	r.app.approve = true

	return r
}

// branchWith maakt een branch met één commit, en gaat terug naar main.
func (r *repo) branchWith(name, file, content string) {
	r.t.Helper()

	r.git("checkout", "--quiet", "-b", name)
	r.write(file, content)
	r.git("add", file)
	r.git("commit", "--quiet", "-m", "Commit op "+name)
	r.git("checkout", "--quiet", "main")
}

func TestMergeFastForward(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.branchWith("ahead", "f.txt", "f\n")
	before := r.git("rev-parse", "HEAD")

	// Uit is uit, en geweigerd is geweigerd: er gebeurt niets.
	r.app.actions = settings.MCPActions{}
	if text, failed := r.call("merge", `{"ref":"ahead"}`); !failed || !strings.Contains(text, "turned off") {
		t.Errorf("merge terwijl de groep uit staat: %v, %q", failed, text)
	}
	r.app.actions = settings.MCPActions{Merge: true}
	r.app.approve = false
	if text, failed := r.call("merge", `{"ref":"ahead"}`); !failed || !strings.Contains(text, "refused") {
		t.Errorf("merge geweigerd: %v, %q", failed, text)
	}
	if got := r.git("rev-parse", "HEAD"); got != before {
		t.Fatalf("na een weigering verschoof HEAD: %s", got)
	}

	// Wat niet klopt, komt de gebruiker niet als vraag onder ogen.
	r.app.approve = true
	asked := len(r.app.asked)
	for name, arguments := range map[string]string{
		"ref ontbreekt":     `{}`,
		"ref leeg":          `{"ref":"  "}`,
		"ref als optie":     `{"ref":"-x"}`,
		"ref met bereik":    `{"ref":"main..ahead"}`,
		"ref bestaat niet":  `{"ref":"nietbestaand"}`,
		"onbekend argument": `{"ref":"ahead","force":true}`,
	} {
		if text, failed := r.call("merge", arguments); !failed {
			t.Errorf("%s: merge lukte: %s", name, text)
		}
	}
	if len(r.app.asked) != asked {
		t.Errorf("een afgekeurde aanroep kwam toch als vraag bij de gebruiker: %+v", r.app.asked[asked:])
	}

	if text := r.ok("merge", `{"ref":"ahead"}`); !strings.Contains(text, "Done") || !strings.Contains(text, "a fast-forward") {
		t.Errorf("merge = %s", text)
	}
	question := r.app.asked[len(r.app.asked)-1]
	if question.Title != "Merge ahead into main" || question.Danger || !strings.Contains(strings.Join(question.Details, "\n"), "fast-forward") {
		t.Errorf("vraag = %+v", question)
	}
	if got, want := r.git("rev-parse", "HEAD"), r.git("rev-parse", "ahead"); got != want {
		t.Errorf("HEAD = %s, verwacht %s", got, want)
	}

	// Nu zit alles erin: dat is een fout vóór de vraag.
	asked = len(r.app.asked)
	if text, failed := r.call("merge", `{"ref":"ahead"}`); !failed || !strings.Contains(text, "Nothing to merge") {
		t.Errorf("merge van niets: %v, %q", failed, text)
	}
	if len(r.app.asked) != asked {
		t.Error("de gebruiker kreeg een vraag over een merge die niets doet")
	}
}

func TestMergeCleanWithNoFF(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.branchWith("side", "s.txt", "s\n")
	r.write("m.txt", "m\n")
	r.git("add", "m.txt")
	r.git("commit", "--quiet", "-m", "Commit op main")

	if text := r.ok("merge", `{"ref":"side"}`); !strings.Contains(text, "a merge commit") {
		t.Errorf("merge = %s", text)
	}
	question := r.app.asked[len(r.app.asked)-1]
	if question.Danger || !strings.Contains(strings.Join(question.Details, "\n"), "without conflicts") {
		t.Errorf("vraag = %+v", question)
	}
	if parents := strings.Fields(r.git("rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 3 {
		t.Errorf("HEAD hoort een merge-commit te zijn: %v", parents)
	}

	// Met no_ff komt er ook bij een fast-forward een merge-commit.
	r.branchWith("ahead", "f.txt", "f\n")
	text := r.ok("merge", `{"ref":"ahead","no_ff":true}`)
	if !strings.Contains(text, "a merge commit") {
		t.Errorf("merge met no_ff = %s", text)
	}
	if parents := strings.Fields(r.git("rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 3 {
		t.Errorf("no_ff gaf geen merge-commit: %v", parents)
	}
}

func TestMergeWithConflictsStaysInProgress(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.git("checkout", "--quiet", "-b", "clash")
	r.write("a.txt", "een\nA\n")
	r.git("commit", "--quiet", "-am", "Kant A")
	r.git("checkout", "--quiet", "main")
	r.write("a.txt", "een\nB\n")
	r.git("commit", "--quiet", "-am", "Kant B")

	text, failed := r.call("merge", `{"ref":"clash"}`)
	if !failed || !strings.Contains(text, "conflict") {
		t.Errorf("merge met conflicten: %v, %q", failed, text)
	}
	question := r.app.asked[len(r.app.asked)-1]
	if !question.Danger || !strings.Contains(strings.Join(question.Details, "\n"), "a.txt") {
		t.Errorf("vraag = %+v", question)
	}
	// De merge loopt nog: de gebruiker lost hem op in de app.
	r.git("rev-parse", "-q", "--verify", "MERGE_HEAD")

	asked := len(r.app.asked)
	if text, failed := r.call("merge", `{"ref":"clash"}`); !failed || !strings.Contains(text, "in progress") {
		t.Errorf("merge tijdens een lopende merge: %v, %q", failed, text)
	}
	if len(r.app.asked) != asked {
		t.Error("de gebruiker kreeg een vraag terwijl er al een merge loopt")
	}
}

func TestMergeStopsWhenTheOutcomeChangesWhileAsking(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.branchWith("ahead", "f.txt", "f\n")
	before := r.git("rev-parse", "HEAD")

	// Terwijl de gebruiker nadenkt, verschuift de branch: wat hij goedkeurde is niet meer wat er zou gebeuren.
	r.app.onConfirm = func() { r.git("branch", "-f", "ahead", "main") }

	text, failed := r.call("merge", `{"ref":"ahead"}`)
	if !failed || !strings.Contains(text, "changed while the user was being asked") {
		t.Errorf("merge na een verschoven branch: %v, %q", failed, text)
	}
	if got := r.git("rev-parse", "HEAD"); got != before {
		t.Errorf("HEAD verschoof toch: %s", got)
	}
}

func TestMergeSquash(t *testing.T) {
	t.Parallel()

	r := mergeRepo(t)
	r.branchWith("ahead", "f.txt", "f\n")
	before := r.git("rev-parse", "HEAD")

	for _, args := range []string{`{"ref":"ahead","squash":true,"no_ff":true}`, `{"ref":"ahead","message":"x"}`} {
		if text, failed := r.call("merge", args); !failed || !strings.Contains(text, "squash") {
			t.Errorf("merge %s: %v, %q", args, failed, text)
		}
	}

	if text := r.ok("merge", `{"ref":"ahead","squash":true}`); !strings.Contains(text, "one commit") {
		t.Errorf("squash = %s", text)
	}
	question := r.app.asked[len(r.app.asked)-1]
	if !strings.HasPrefix(question.Title, "Squash merge ahead into ") {
		t.Errorf("vraag = %+v", question)
	}
	if parents := strings.Fields(r.git("rev-list", "--parents", "-n", "1", "HEAD")); len(parents) != 2 || parents[1] != strings.TrimSpace(before) {
		t.Errorf("de squash hoort één gewone commit te zijn: %v", parents)
	}
}
