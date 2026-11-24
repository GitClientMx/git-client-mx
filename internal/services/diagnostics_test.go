package services

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeDiagnosticSettings struct {
	lines []string
	err   error
}

func (f fakeDiagnosticSettings) Diagnostics() ([]string, error) { return f.lines, f.err }

func TestDiagnosticsReportHasTheAppGitSettingsAndTheRepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een")
	e.commit("b.txt", "twee")
	e.git("branch", "extra")
	e.git("tag", "v1")

	service := NewDiagnosticsService(e.workspace, fakeDiagnosticSettings{lines: []string{"Recent repositories: 4"}}, "9.8.7")

	report, err := service.Report(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"== App ==", "Version: 9.8.7", "Platform: ", "System: ", "== Git ==", "Supported: true", "== Settings ==", "Recent repositories: 4",
		"== Repository ==", "Commits on HEAD: 2", "Branches: 2", "Tags: 1", "Worktrees: 1", "Tracked files: 2", "Shallow clone: false", "Partial clone filter: none",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("missing %q in\n%s", want, report)
		}
	}
	if strings.Contains(report, e.root) || strings.Contains(report, e.dir) {
		t.Errorf("the report must not contain the path of the repository:\n%s", report)
	}
}

func TestDiagnosticsReportListsFailedCommandsWithoutSecrets(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewDiagnosticsService(e.workspace, nil, "1.0.0")

	if report, err := service.Report(context.Background(), ""); err != nil || strings.Contains(report, "== Settings ==") || strings.Contains(report, "== Repository ==") {
		t.Fatalf("without settings or a repository: %v\n%s", err, report)
	}

	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"

	// Twee mislukte aanroepen: een zonder geheim, en een naar een adres met een token erin.
	_, _ = e.workspace.git.Read(context.Background(), e.dir, "rev-parse", "--verify", "bestaat-niet-1")
	_, _ = e.workspace.git.Read(context.Background(), e.dir, "ls-remote", "https://jan:"+token+"@"+closedAddress(t)+"/x.git")

	report, err := service.Report(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(report, "bestaat-niet-1") || !strings.Contains(report, "exit ") {
		t.Errorf("the failed commands are missing:\n%s", report)
	}
	if strings.Contains(report, token) {
		t.Errorf("a token ended up in the report:\n%s", report)
	}
	if strings.Index(report, "ls-remote") > strings.Index(report, "bestaat-niet-1") {
		t.Errorf("the newest failure goes first:\n%s", report)
	}
}

func TestDiagnosticsReportSurvivesUnreadableSettingsAndRefusesAClosedRepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewDiagnosticsService(e.workspace, fakeDiagnosticSettings{err: errors.New("kapot")}, "1.0.0")

	report, err := service.Report(context.Background(), e.root)
	if err != nil || !strings.Contains(report, "== Settings ==\nunknown") {
		t.Errorf("unreadable settings: %v\n%s", err, report)
	}

	_, err = service.Report(context.Background(), t.TempDir())
	assertCode(t, err, CodeNotOpen)
}
