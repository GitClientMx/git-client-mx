package services

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"git-client-mx/internal/git"
)

// viewEnv maakt een repository met drie branches en opent die.
//
//	a - b - c            (main)
//	     \
//	      s - t          (side, met zijn eigen commits)
//	     \
//	      shared         (shared, wijst naar b: een commit die ook op main zit)
func viewEnv(t *testing.T) (*env, *HistoryService) {
	t.Helper()

	e := openRepo(t)
	e.commit("a.txt", "a\n")
	e.commit("b.txt", "b\n")
	e.git("branch", "shared")
	e.git("switch", "--quiet", "--create", "side")
	e.commit("s.txt", "s\n")
	e.commit("t.txt", "t\n")
	e.git("switch", "--quiet", "main")
	e.commit("c.txt", "c\n")

	return e, NewHistoryService(e.repos.workspace)
}

func viewSubjects(page LogPage) []string {
	list := make([]string, 0, len(page.Entries))
	for _, entry := range page.Entries {
		list = append(list, entry.Subject)
	}

	return list
}

func TestLogHidesBranchesButKeepsSharedCommits(t *testing.T) {
	t.Parallel()

	e, history := viewEnv(t)
	ctx := context.Background()

	all, err := history.Log(ctx, e.root, HistoryQuery{All: true}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Entries) != 5 {
		t.Fatalf("alles = %v", viewSubjects(all))
	}

	// side verbergen laat zijn eigen commits weg; de gedeelde commit blijft: shared en main bereiken hem ook.
	hidden, err := history.Log(ctx, e.root, HistoryQuery{All: true, HiddenRefs: []string{"refs/heads/side"}}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"commit c.txt", "commit b.txt", "commit a.txt"}
	if !reflect.DeepEqual(viewSubjects(hidden), want) || !hidden.Graph {
		t.Errorf("zonder side = %v, graph %v; want %v", viewSubjects(hidden), hidden.Graph, want)
	}
	for _, entry := range hidden.Entries {
		for _, ref := range entry.Refs {
			if ref.Name == "side" {
				t.Errorf("de verborgen branch staat nog als ref: %+v", entry)
			}
		}
	}

	// Ook main verbergen: HEAD gaat altijd mee, dus de huidige branch blijft staan.
	both, err := history.Log(ctx, e.root, HistoryQuery{All: true, HiddenRefs: []string{"refs/heads/side", "refs/heads/main"}}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(viewSubjects(both), want) {
		t.Errorf("zonder side en main = %v; want %v", viewSubjects(both), want)
	}

	// Een commit die ook op een zichtbare branch zit, blijft staan, zelfs als de branch waar hij op wees verborgen is.
	shared, err := history.Log(ctx, e.root, HistoryQuery{All: true, HiddenRefs: []string{"refs/heads/shared", "refs/heads/main"}}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(shared.Entries) != 5 {
		t.Errorf("zonder shared en main = %v", viewSubjects(shared))
	}
}

func TestLogHiddenRefsPageConsistently(t *testing.T) {
	t.Parallel()

	e, history := viewEnv(t)
	ctx := context.Background()
	query := HistoryQuery{All: true, HiddenRefs: []string{"refs/heads/side"}}

	whole, err := history.Log(ctx, e.root, query, 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	var paged []LogEntry
	for offset := 0; ; offset += 2 {
		page, err := history.Log(ctx, e.root, query, offset, 2)
		if err != nil {
			t.Fatal(err)
		}
		paged = append(paged, page.Entries...)
		if !page.HasMore {
			break
		}
	}
	if !reflect.DeepEqual(paged, whole.Entries) {
		t.Errorf("gepagineerd verschilt van in één keer")
	}

	// Een andere keuze is een andere zoekopdracht: de sessie van de vorige mag niet hergebruikt worden.
	other, err := history.Log(ctx, e.root, HistoryQuery{All: true}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(other.Entries) != 5 {
		t.Errorf("zonder verbergen = %v", viewSubjects(other))
	}
}

func TestLogRejectsInvalidRefs(t *testing.T) {
	t.Parallel()

	e, history := viewEnv(t)

	for _, ref := range []string{"", "main", "refs/tags/v1", "refs/heads/", "refs/heads/--all", "refs/heads/a..b", "--exclude=x", "refs/heads/*"} {
		if _, err := history.Log(context.Background(), e.root, HistoryQuery{All: true, HiddenRefs: []string{ref}}, 0, 10); err == nil {
			t.Errorf("hidden %q is niet geweigerd", ref)
		}
		if _, err := history.Log(context.Background(), e.root, HistoryQuery{All: true, PinnedRefs: []string{ref}}, 0, 10); err == nil {
			t.Errorf("pinned %q is niet geweigerd", ref)
		}
	}
}

func TestLogPinnedBranchKeepsItsLaneLeft(t *testing.T) {
	t.Parallel()

	e, history := viewEnv(t)
	ctx := context.Background()

	lane := func(query HistoryQuery, subject string) int {
		page, err := history.Log(ctx, e.root, query, 0, 100)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range page.Entries {
			if entry.Subject == subject {
				return entry.Graph.Column
			}
		}
		t.Fatalf("%q niet gevonden in %v", subject, viewSubjects(page))

		return -1
	}

	// Zonder pin begint main op baan 0 en side rechts ervan.
	if got := lane(HistoryQuery{All: true}, "commit t.txt"); got != 1 {
		t.Fatalf("t.txt zonder pin op baan %d, wil 1", got)
	}

	// Met side vastgepind staat side links, en main rechts ervan.
	pinned := HistoryQuery{All: true, PinnedRefs: []string{"refs/heads/side"}}
	if got := lane(pinned, "commit t.txt"); got != 0 {
		t.Errorf("t.txt met pin op baan %d, wil 0", got)
	}
	if got := lane(pinned, "commit c.txt"); got != 1 {
		t.Errorf("c.txt met pin op baan %d, wil 1", got)
	}
}

func TestGraphViewIsKeptPerRepository(t *testing.T) {
	t.Parallel()

	e, history := viewEnv(t)
	ctx := context.Background()

	view, err := history.GraphView(ctx, e.root)
	if err != nil || len(view.Hidden) != 0 || len(view.Pinned) != 0 || view.Hidden == nil {
		t.Fatalf("GraphView zonder keuze = %+v, %v", view, err)
	}

	set := GraphView{Hidden: []string{"refs/heads/side", "refs/heads/side", "refs/remotes/origin/x"}, Pinned: []string{"refs/heads/main"}}
	if err := history.SetGraphView(ctx, e.root, set); err != nil {
		t.Fatal(err)
	}
	want := GraphView{Hidden: []string{"refs/heads/side", "refs/remotes/origin/x"}, Pinned: []string{"refs/heads/main"}, Only: []string{}}
	if got, err := history.GraphView(ctx, e.root); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("GraphView = %+v, %v; want %+v", got, err, want)
	}

	if err := history.SetGraphView(ctx, e.root, GraphView{Hidden: []string{"--all"}}); err == nil {
		t.Error("een ongeldige naam is niet geweigerd")
	}
}

func TestLogOnlyBranchesInRepositoryWithManyBranches(t *testing.T) {
	t.Parallel()

	e, history := viewEnv(t)
	ctx := context.Background()

	// Een zijtak met een eigen commit, en daarna 600 branches die ernaar wijzen: te veel om als HiddenRefs op te sommen.
	e.git("switch", "--quiet", "--create", "many")
	e.commit("m.txt", "m\n")

	tip, err := git.NewRunner().ResolveCommit(ctx, e.dir, "refs/heads/many")
	if err != nil {
		t.Fatal(err)
	}
	e.git("switch", "--quiet", "main")

	var hidden []string
	for i := range 600 {
		ref := fmt.Sprintf("refs/heads/bulk/%d", i)
		e.git("update-ref", ref, tip)
		hidden = append(hidden, ref)
	}

	if _, err := history.Log(ctx, e.root, HistoryQuery{All: true, HiddenRefs: hidden}, 0, 100); err == nil {
		t.Error("600 verborgen refs zijn niet geweigerd")
	}

	// OnlyRefs past wel: alleen side. HEAD (main) gaat sinds "Show only this laat HEAD weg" niet meer als startpunt mee,
	// dus de commit van main (c.txt) blijft weg; many en alle bulk-branches vallen ook weg.
	page, err := history.Log(ctx, e.root, HistoryQuery{All: true, OnlyRefs: []string{"refs/heads/side"}}, 0, 100)
	if err != nil {
		t.Fatal(err)
	}

	got := viewSubjects(page)
	want := []string{"commit t.txt", "commit s.txt", "commit b.txt", "commit a.txt"}

	slices.Sort(got)
	slices.Sort(want)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("alleen side = %v, want %v", got, want)
	}

	// Een branch die niet meer bestaat, geeft geen fout.
	if _, err := history.Log(ctx, e.root, HistoryQuery{All: true, OnlyRefs: []string{"refs/heads/weg"}}, 0, 100); err != nil {
		t.Errorf("OnlyRefs met een verdwenen branch: %v", err)
	}

	// Te veel branches voor alleen, en een glob, worden geweigerd.
	if _, err := history.Log(ctx, e.root, HistoryQuery{All: true, OnlyRefs: hidden[:maxOnlyRefs+1]}, 0, 100); err == nil {
		t.Error("te veel OnlyRefs zijn niet geweigerd")
	}
	if _, err := history.Log(ctx, e.root, HistoryQuery{All: true, OnlyRefs: []string{"refs/heads/*"}}, 0, 100); err == nil {
		t.Error("een glob in OnlyRefs is niet geweigerd")
	}
}

func TestGraphViewKeepsOnly(t *testing.T) {
	t.Parallel()

	e, history := viewEnv(t)
	ctx := context.Background()
	set := GraphView{Only: []string{"refs/heads/side", "refs/heads/side", "refs/remotes/origin/side"}}

	if err := history.SetGraphView(ctx, e.root, set); err != nil {
		t.Fatal(err)
	}
	if got, err := history.GraphView(ctx, e.root); err != nil || !reflect.DeepEqual(got.Only, []string{"refs/heads/side", "refs/remotes/origin/side"}) {
		t.Errorf("GraphView.Only = %+v, %v", got, err)
	}
}

func TestValidBranchRef(t *testing.T) {
	t.Parallel()

	for ref, want := range map[string]bool{
		"refs/heads/main":          true,
		"refs/heads/agent/issue-1": true,
		"refs/remotes/origin/main": true,
		"refs/tags/v1":             false,
		"main":                     false,
		"refs/heads/":              false,
		"refs/heads/-x":            false,
		"refs/heads/a b":           false,
		"refs/heads/feature*":      false,
	} {
		if got := git.ValidBranchRef(ref); got != want {
			t.Errorf("ValidBranchRef(%q) = %v, want %v", ref, got, want)
		}
	}
}
