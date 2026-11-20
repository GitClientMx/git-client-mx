package services

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"git-client-mx/internal/git"
)

func TestLatestVersionAndNextVersions(t *testing.T) {
	t.Parallel()

	version, prefix, found := latestVersion([]string{"v0.9.0", "v0.10.0", "v0.2.0", "nightly", "v1.2", "v0.10.0-rc1", "1.0.0"})
	if !found || version.String() != "1.0.0" || prefix != "" {
		t.Errorf("latestVersion = %v, %q, %v; 1.0.0 zonder v wint van v0.10.0", version, prefix, found)
	}

	version, prefix, found = latestVersion([]string{"v0.9.0", "v0.10.0", "nightly"})
	if !found || version.String() != "0.10.0" || prefix != "v" {
		t.Errorf("latestVersion = %v, %q, %v", version, prefix, found)
	}
	got := nextVersions(version, prefix, found)
	want := []ReleaseOption{{BumpPatch, "v0.10.1"}, {BumpMinor, "v0.11.0"}, {BumpMajor, "v1.0.0"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("nextVersions = %v; want %v", got, want)
	}

	if _, _, found := latestVersion([]string{"nightly", "v1"}); found {
		t.Error("namen zonder X.Y.Z tellen niet als versie")
	}
	if got := nextVersions(semver{}, "v", false); got[1].Tag != "v0.1.0" || got[2].Tag != "v1.0.0" {
		t.Errorf("de eerste release = %v", got)
	}
}

// releaseRepo is een repository met een kale remote (origin), de tag v0.1.0 op de eerste commit, en
// daarna twee commits.
func releaseRepo(t *testing.T) (e *env, bare string) {
	t.Helper()

	e = openRepo(t)
	bare = t.TempDir()
	if _, err := git.NewRunner().Read(context.Background(), bare, "init", "--bare", "-q", "."); err != nil {
		t.Fatal(err)
	}
	e.git("remote", "add", "origin", bare)
	e.commit("a.txt", "1")
	e.git("tag", "-a", "-m", "eerste", "v0.1.0")
	e.commit("a.txt", "2")
	e.commit("b.txt", "3")

	return e, bare
}

func TestReleasePlan(t *testing.T) {
	t.Parallel()

	e, _ := releaseRepo(t)
	service := NewReleaseService(e.workspace, nil, nil)

	plan, err := service.Plan(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Branch != "main" || plan.Previous != "v0.1.0" || plan.Since != 2 || plan.Remote != "origin" {
		t.Errorf("plan = %+v", plan)
	}
	tags := []string{}
	for _, option := range plan.Options {
		tags = append(tags, option.Tag)
	}
	if !reflect.DeepEqual(tags, []string{"v0.1.1", "v0.2.0", "v1.0.0"}) {
		t.Errorf("opties = %v", tags)
	}
	if !strings.Contains(plan.Notes, "sinds v0.1.0") {
		t.Errorf("notes = %q", plan.Notes)
	}
	// Er is nog niets gepusht, dus ook geen CI-status.
	if plan.Published || plan.CI != "" || plan.Dirty {
		t.Errorf("plan = %+v", plan)
	}
}

func TestReleasePlanNeedsABranch(t *testing.T) {
	t.Parallel()

	e, _ := releaseRepo(t)
	e.git("checkout", "--detach")

	if _, err := NewReleaseService(e.workspace, nil, nil).Plan(context.Background(), e.root); errorCode(err) != CodeDetached {
		t.Errorf("Plan op een detached HEAD = %v; want %s", err, CodeDetached)
	}
}

func TestReleaseCreatePushesTheTag(t *testing.T) {
	t.Parallel()

	e, bare := releaseRepo(t)
	service := NewReleaseService(e.workspace, nil, nil)
	ctx := context.Background()

	result, err := service.Create(ctx, e.root, ReleaseRequest{Tag: "v0.2.0", Message: "  Release v0.2.0  "})
	if err != nil || result.Tag != "v0.2.0" || result.Remote != "origin" || result.Commit != e.rev("HEAD") {
		t.Fatalf("Create = %+v, %v", result, err)
	}

	// De tag staat lokaal als geannoteerde tag op HEAD, en op de remote.
	subject, err := e.workspace.git.Read(ctx, e.root, "tag", "--list", "--format=%(contents:subject)", "v0.2.0")
	if err != nil || strings.TrimSpace(string(subject)) != "Release v0.2.0" {
		t.Errorf("bericht = %q, %v", subject, err)
	}
	remote, err := e.workspace.git.Read(ctx, bare, "rev-parse", "--verify", "v0.2.0^{commit}")
	if err != nil || strings.TrimSpace(string(remote)) != e.rev("HEAD") {
		t.Errorf("de tag staat niet op de remote: %q, %v", remote, err)
	}

	// Een volgende release: v0.2.0 is nu de vorige, en de eigen tag bestaat al.
	plan, err := service.Plan(ctx, e.root)
	if err != nil || plan.Previous != "v0.2.0" || plan.Since != 0 || !plan.Published {
		t.Errorf("plan na de release = %+v, %v", plan, err)
	}
	if _, err := service.Create(ctx, e.root, ReleaseRequest{Tag: "v0.2.0", Message: "nog eens"}); errorCode(err) != CodeInvalidArgument {
		t.Errorf("een tag die er al is = %v; want %s", err, CodeInvalidArgument)
	}
}

func TestReleaseCreateRefusals(t *testing.T) {
	t.Parallel()

	e, bare := releaseRepo(t)
	service := NewReleaseService(e.workspace, nil, nil)
	ctx := context.Background()

	for name, req := range map[string]ReleaseRequest{
		"zonder bericht": {Tag: "v0.2.0", Message: " "},
		"ongeldige naam": {Tag: "v0.2.0 beta", Message: "x"},
		"optie als naam": {Tag: "--force", Message: "x"},
	} {
		if _, err := service.Create(ctx, e.root, req); err == nil {
			t.Errorf("%s: Create lukte", name)
		}
	}

	// Mislukt het pushen, dan blijft er geen tag achter: een release die half gemaakt is, bestaat niet.
	e.git("remote", "set-url", "origin", filepath.Join(bare, "bestaat-niet"))
	if _, err := service.Create(ctx, e.root, ReleaseRequest{Tag: "v0.2.0", Message: "x"}); err == nil {
		t.Fatal("Create zonder bereikbare remote lukte")
	}
	if object, err := e.workspace.git.TagObject(ctx, e.root, "v0.2.0"); err != nil || object != "" {
		t.Errorf("na een mislukte push staat de tag er nog: %q, %v", object, err)
	}
}

// memoryShare is een ShareNotesStore in het geheugen.
type memoryShare struct {
	mu    sync.Mutex
	share map[string]bool
}

func (m *memoryShare) ShareAgentNotes(repository string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.share[repository], nil
}

func (m *memoryShare) SetShareAgentNotes(repository string, share bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.share == nil {
		m.share = map[string]bool{}
	}
	m.share[repository] = share

	return nil
}

func TestReleaseSharesAgentNotesOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	e, bare := releaseRepo(t)
	ctx := context.Background()
	runner := git.NewRunner()
	head, err := runner.Head(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.AppendNote(ctx, e.root, git.IntentNotes, head.Commit, "Request: Maak het sneller\nApproach: cache"); err != nil {
		t.Fatal(err)
	}
	sharing := &memoryShare{}
	service := NewReleaseService(e.workspace, nil, sharing)

	// Het plan toont beide teksten, en de keuze staat uit.
	plan, err := service.Plan(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	if plan.ShareNotes || plan.Questions != 1 || strings.Contains(plan.Notes, "Why:") || !strings.Contains(plan.NotesWithQuestions, "  Why: Maak het sneller") {
		t.Fatalf("plan = %+v", plan)
	}
	if strings.Contains(plan.NotesWithQuestions, "cache") {
		t.Error("de aanpak staat in de notes")
	}

	// Zonder de keuze gaat alleen de tag mee: de vragen blijven op deze machine.
	if _, err := service.Create(ctx, e.root, ReleaseRequest{Tag: "v0.2.0", Message: "Release v0.2.0"}); err != nil {
		t.Fatal(err)
	}
	if runner.NotesRefExists(ctx, bare, git.IntentNotes) {
		t.Fatal("de notes gingen mee zonder dat de gebruiker het vroeg")
	}

	// Met de keuze gaan ze mee, en de keuze blijft staan voor de volgende keer.
	result, err := service.Create(ctx, e.root, ReleaseRequest{Tag: "v0.3.0", Message: "Release v0.3.0", ShareNotes: true})
	if err != nil || len(result.Warnings) != 0 {
		t.Fatalf("Create met notes = %+v, %v", result, err)
	}
	if !runner.NotesRefExists(ctx, bare, git.IntentNotes) {
		t.Error("de notes kwamen niet op de remote")
	}
	if plan, err := service.Plan(ctx, e.root); err != nil || !plan.ShareNotes {
		t.Errorf("de keuze bleef niet staan: %+v, %v", plan, err)
	}

	// Een volgende release zonder vinkje haalt de keuze weer weg.
	if _, err := service.Create(ctx, e.root, ReleaseRequest{Tag: "v0.4.0", Message: "Release v0.4.0"}); err != nil {
		t.Fatal(err)
	}
	if plan, err := service.Plan(ctx, e.root); err != nil || plan.ShareNotes {
		t.Errorf("de keuze hoort uit te staan: %+v, %v", plan, err)
	}
}

func TestReleaseGoesOnWhenTheRemoteRefusesTheNotes(t *testing.T) {
	t.Parallel()

	e, bare := releaseRepo(t)
	ctx := context.Background()
	runner := git.NewRunner()
	head, err := runner.Head(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}

	// De remote heeft al notes die hier niet zijn: een push zou moeten forceren.
	other := t.TempDir()
	if _, err := runner.Run(ctx, other, "init", "--quiet"); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(ctx, other, "fetch", "--quiet", e.dir, "HEAD"); err != nil {
		t.Fatal(err)
	}
	if err := runner.AppendNote(ctx, other, git.IntentNotes, head.Commit, "Request: Van een ander"); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Run(ctx, other, "push", "--quiet", bare, git.IntentNotes+":"+git.IntentNotes); err != nil {
		t.Fatal(err)
	}
	if err := runner.AppendNote(ctx, e.root, git.IntentNotes, head.Commit, "Request: Lokaal"); err != nil {
		t.Fatal(err)
	}

	result, err := NewReleaseService(e.workspace, nil, &memoryShare{}).Create(ctx, e.root, ReleaseRequest{Tag: "v0.2.0", Message: "Release v0.2.0", ShareNotes: true})
	if err != nil {
		t.Fatalf("de release hoort door te gaan: %v", err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "fetch refs/notes/agents first") {
		t.Errorf("waarschuwingen = %q", result.Warnings)
	}
	if tag, _ := runner.TagObject(ctx, e.root, "v0.2.0"); tag == "" { //nolint:errcheck // Een test.
		t.Error("de tag is niet gemaakt")
	}
}
