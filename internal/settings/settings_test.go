package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTestCommandPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if command, err := store.TestCommand(repo); err != nil || command != "" {
		t.Fatalf("TestCommand zonder instelling = %q, %v", command, err)
	}
	if err := store.SetTestCommand(repo, "task test"); err != nil {
		t.Fatal(err)
	}

	// Blijft na opnieuw openen, en hoort niet bij een andere repository.
	reopened := NewStore(path)
	if command, err := reopened.TestCommand(repo + string(filepath.Separator)); err != nil || command != "task test" {
		t.Errorf("TestCommand na opnieuw openen = %q, %v", command, err)
	}
	if command, _ := reopened.TestCommand(filepath.Join(t.TempDir(), "Ander")); command != "" {
		t.Errorf("TestCommand van een andere repository = %q", command)
	}
	if runtime.GOOS == "windows" {
		if command, _ := reopened.TestCommand(strings.ToUpper(repo)); command != "task test" {
			t.Errorf("TestCommand in hoofdletters = %q", command)
		}
	}

	// Leeg haalt het weg.
	if err := reopened.SetTestCommand(repo, ""); err != nil {
		t.Fatal(err)
	}
	if command, _ := NewStore(path).TestCommand(repo); command != "" {
		t.Errorf("TestCommand na leegmaken = %q", command)
	}
}

func TestAgentGroupsPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	repo := filepath.Join(t.TempDir(), "Repo")
	group := AgentGroup{
		Name:     "fix",
		Task:     "Fix \"the bug\"\nand test it",
		Created:  time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC),
		Branches: []string{"agent/fix-1", "agent/fix-2"},
	}

	if err := NewStore(path).SetAgentGroups(repo, []AgentGroup{group}); err != nil {
		t.Fatal(err)
	}
	groups, err := NewStore(path).AgentGroups(repo + string(filepath.Separator))
	if err != nil || len(groups) != 1 || groups[0].Task != group.Task || !groups[0].Created.Equal(group.Created) || len(groups[0].Branches) != 2 {
		t.Errorf("AgentGroups na opnieuw openen = %+v, %v", groups, err)
	}
	if other, _ := NewStore(path).AgentGroups(filepath.Join(t.TempDir(), "Ander")); len(other) != 0 {
		t.Errorf("AgentGroups van een andere repository = %+v", other)
	}

	if err := NewStore(path).SetAgentGroups(repo, nil); err != nil {
		t.Fatal(err)
	}
	if groups, _ := NewStore(path).AgentGroups(repo); len(groups) != 0 {
		t.Errorf("AgentGroups na leegmaken = %+v", groups)
	}
}

func TestForgeKindPerHost(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)

	if kind, err := store.ForgeKind("git.example.com"); err != nil || kind != "" {
		t.Fatalf("ForgeKind zonder instelling = %q, %v", kind, err)
	}
	if err := store.SetForgeKind("Git.Example.com:3000", "forgejo"); err != nil {
		t.Fatal(err)
	}

	// Blijft na opnieuw openen; de poort hoort bij de host, hoofdletters niet.
	reopened := NewStore(path)
	if kind, _ := reopened.ForgeKind("git.example.com:3000"); kind != "forgejo" {
		t.Errorf("ForgeKind na opnieuw openen = %q", kind)
	}
	if kind, _ := reopened.ForgeKind("git.example.com"); kind != "" {
		t.Errorf("ForgeKind zonder poort = %q", kind)
	}

	if hosts, err := reopened.ForgeHosts(); err != nil || len(hosts) != 1 || hosts[0] != "git.example.com:3000" {
		t.Errorf("ForgeHosts = %v, %v", hosts, err)
	}

	if err := reopened.SetForgeKind("git.example.com:3000", ""); err != nil {
		t.Fatal(err)
	}
	if kind, _ := NewStore(path).ForgeKind("git.example.com:3000"); kind != "" {
		t.Errorf("ForgeKind na leegmaken = %q", kind)
	}
}

func TestRecentStartsEmpty(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "sub", "settings.json"))

	recent, err := store.Recent()
	if err != nil || len(recent) != 0 {
		t.Fatalf("Recent() = %v, %v", recent, err)
	}
}

func TestAddRecentPutsNewestFirstWithoutDuplicates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	store := NewStore(path)
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)

	for i, repo := range []string{"a", "b", "a"} {
		if err := store.AddRecent(filepath.Join("C:", repo), repo, now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}

	// Een nieuwe Store leest het bestand opnieuw.
	recent, err := NewStore(path).Recent()
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != 2 || recent[0].Name != "a" || recent[1].Name != "b" {
		t.Fatalf("Recent() = %+v", recent)
	}
	if !recent[0].OpenedAt.Equal(now.Add(2 * time.Minute)) {
		t.Errorf("OpenedAt = %v", recent[0].OpenedAt)
	}
}

func TestAddRecentKeepsAtMostMaxRecent(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "settings.json"))

	for i := range MaxRecent + 3 {
		if err := store.AddRecent(fmt.Sprintf("/repo/%d", i), "r", time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	recent, err := store.Recent()
	if err != nil {
		t.Fatal(err)
	}
	if len(recent) != MaxRecent || recent[0].Path != fmt.Sprintf("/repo/%d", MaxRecent+2) {
		t.Errorf("len = %d, eerste = %q", len(recent), recent[0].Path)
	}
}

func TestRemoveRecent(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "settings.json"))
	for _, p := range []string{"/a", "/b", "/c"} {
		if err := store.AddRecent(p, p, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	if err := store.RemoveRecent("/b"); err != nil {
		t.Fatal(err)
	}

	recent, _ := store.Recent()
	if len(recent) != 2 || recent[0].Path != "/c" || recent[1].Path != "/a" {
		t.Errorf("Recent() = %+v", recent)
	}
}

func TestDefaultPathHonoursEnvironment(t *testing.T) {
	want := filepath.Join(t.TempDir(), "e2e.json")
	t.Setenv(PathEnv, want)

	if got, err := DefaultPath(); err != nil || got != want {
		t.Fatalf("DefaultPath() = %q, %v; want %q", got, err, want)
	}

	t.Setenv(PathEnv, "")
	if got, err := DefaultPath(); err != nil || filepath.Base(got) != "settings.json" {
		t.Fatalf("DefaultPath() zonder %s = %q, %v", PathEnv, got, err)
	}
}

func TestCorruptFileIsIgnored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{kapot"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(path)

	if recent, err := store.Recent(); err != nil || len(recent) != 0 {
		t.Fatalf("Recent() = %v, %v", recent, err)
	}
	if err := store.AddRecent("/a", "a", time.Now()); err != nil {
		t.Fatal(err)
	}
	if recent, _ := store.Recent(); len(recent) != 1 {
		t.Errorf("Recent() na herstel = %+v", recent)
	}
}

func TestShareAgentNotesPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if share, err := store.ShareAgentNotes(repo); err != nil || share {
		t.Fatalf("zonder keuze = %v, %v; het hoort uit te staan", share, err)
	}
	if err := store.SetShareAgentNotes(repo, true); err != nil {
		t.Fatal(err)
	}

	reopened := NewStore(path)
	if share, _ := reopened.ShareAgentNotes(repo + string(filepath.Separator)); !share { //nolint:errcheck // Een test.
		t.Error("de keuze bleef niet staan")
	}
	if share, _ := reopened.ShareAgentNotes(filepath.Join(t.TempDir(), "Ander")); share { //nolint:errcheck // Een test.
		t.Error("de keuze hoort bij een andere repository")
	}

	if err := reopened.SetShareAgentNotes(repo, false); err != nil {
		t.Fatal(err)
	}
	if share, _ := NewStore(path).ShareAgentNotes(repo); share { //nolint:errcheck // Een test.
		t.Error("uitzetten haalt de keuze niet weg")
	}
}

func TestDiagnosticsHasCountsAndSwitchesButNoPathsOrHosts(t *testing.T) {
	t.Parallel()

	store := NewStore(filepath.Join(t.TempDir(), "settings.json"))
	if err := store.AddRecent(`C:\geheim\project`, "geheim-project", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := store.SetForgeKind("git.mijnbedrijf.example", "gitlab"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetUpdatesManual(true); err != nil {
		t.Fatal(err)
	}
	if err := store.SetIssueTrackers(`C:\geheim\project`, []IssueTracker{{Prefix: "PROJ", URL: "https://jira.mijnbedrijf.example/{id}"}}); err != nil {
		t.Fatal(err)
	}

	lines, err := store.Diagnostics()
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(lines, "\n")

	for _, want := range []string{"Recent repositories: 1", "Update check: manual", "Forge kinds seen: gitlab", "Repositories with issue trackers: 1", "Snapshots: every"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in\n%s", want, text)
		}
	}
	for _, private := range []string{"geheim", "mijnbedrijf", "jira", "PROJ"} {
		if strings.Contains(text, private) {
			t.Errorf("the diagnostics must not contain %q:\n%s", private, text)
		}
	}
}

func TestCorruptSettingsFileIsSetAsideInsteadOfOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"recent": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(path)

	recent, err := store.Recent()
	if err != nil || len(recent) != 0 {
		t.Fatalf("Recent() = %v, %v, want empty without error", recent, err)
	}
	if store.Warning() == "" {
		t.Error("Warning() is empty after a corrupt file")
	}
	if store.Warning() != "" {
		t.Error("Warning() was not cleared after reading")
	}

	if err := store.AddRecent("/tmp/repo", "repo", time.Now()); err != nil {
		t.Fatal(err)
	}
	aside, err := filepath.Glob(path + ".corrupt-*")
	if err != nil || len(aside) != 1 {
		t.Fatalf("corrupt copies = %v (%v), want exactly one", aside, err)
	}
	content, err := os.ReadFile(aside[0])
	if err != nil || string(content) != `{"recent": [` {
		t.Errorf("corrupt copy = %q (%v), want the original bytes", content, err)
	}
}

func TestCorruptSettingsFileIsAnnouncedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"recent": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(path)
	announced := 0
	store.OnQuarantine(func() { announced++ })

	for range 3 {
		if _, err := store.Recent(); err != nil {
			t.Fatal(err)
		}
	}

	if announced != 1 {
		t.Errorf("OnQuarantine called %d times, want 1", announced)
	}
	if warning := store.Warning(); !strings.Contains(warning, ".corrupt-") {
		t.Errorf("Warning() = %q, want the place of the copy", warning)
	}
}

func TestNotesToAgentsPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if on, err := store.NotesToAgents(repo); err != nil || on {
		t.Fatalf("NotesToAgents zonder instelling = %v, %v; hoort uit", on, err)
	}
	if err := store.SetNotesToAgents(repo, true); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).NotesToAgents(repo); !on {
		t.Error("NotesToAgents na heropenen hoort aan")
	}
	if on, _ := store.NotesToAgents(filepath.Join(t.TempDir(), "Other")); on {
		t.Error("een andere repository hoort uit te blijven")
	}
	if err := store.SetNotesToAgents(repo, false); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).NotesToAgents(repo); on {
		t.Error("NotesToAgents na uitzetten hoort uit")
	}
}

func TestQuickRoundPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if on, err := store.QuickRound(repo); err != nil || on {
		t.Fatalf("QuickRound zonder instelling = %v, %v; hoort uit", on, err)
	}
	if err := store.SetQuickRound(repo, true); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).QuickRound(repo); !on {
		t.Error("QuickRound na heropenen hoort aan")
	}
	if on, _ := store.QuickRound(filepath.Join(t.TempDir(), "Other")); on {
		t.Error("een andere repository hoort uit te blijven")
	}
	if err := store.SetQuickRound(repo, false); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).QuickRound(repo); on {
		t.Error("QuickRound na uitzetten hoort uit")
	}
}

func TestRoundTestsPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if on, err := store.RoundTests(repo); err != nil || on {
		t.Fatalf("RoundTests zonder instelling = %v, %v; hoort uit", on, err)
	}
	if err := store.SetRoundTests(repo, true); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).RoundTests(repo); !on {
		t.Error("RoundTests na heropenen hoort aan")
	}
	if on, _ := store.RoundTests(filepath.Join(t.TempDir(), "Other")); on {
		t.Error("een andere repository hoort uit te blijven")
	}
	if err := store.SetRoundTests(repo, false); err != nil {
		t.Fatal(err)
	}
	if on, _ := NewStore(path).RoundTests(repo); on {
		t.Error("RoundTests na uitzetten hoort uit")
	}
}

func TestRoundCommandPerRepository(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)
	repo := filepath.Join(t.TempDir(), "Repo")

	if command, err := store.RoundCommand(repo); err != nil || command != (RoundCommand{}) {
		t.Fatalf("RoundCommand zonder instelling = %+v, %v; hoort leeg", command, err)
	}
	want := RoundCommand{Command: "CI=1 npm test", WSL: true, Distro: "Ubuntu-24.04"}
	if err := store.SetRoundCommand(repo, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := NewStore(path).RoundCommand(repo); got != want {
		t.Errorf("RoundCommand na heropenen = %+v, wil %+v", got, want)
	}
	if got, _ := store.RoundCommand(filepath.Join(t.TempDir(), "Other")); got != (RoundCommand{}) {
		t.Errorf("een andere repository hoort geen commando te hebben, kreeg %+v", got)
	}
	// Leegmaken haalt ook de omgeving weg: zonder eigen commando is er niets om in WSL te draaien.
	if err := store.SetRoundCommand(repo, RoundCommand{WSL: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := NewStore(path).RoundCommand(repo); got != (RoundCommand{}) {
		t.Errorf("RoundCommand na leegmaken = %+v; hoort leeg", got)
	}
}
