package services

import (
	"context"
	"fmt"
	"testing"

	"git-client-mx/internal/git"
)

func TestScoreHotspot(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file git.FileChurn
		risk RiskLevel
	}{
		{"quiet file", git.FileChurn{Commits: 2, Authors: 1}, RiskLow},
		{"many commits only", git.FileChurn{Commits: 25, Authors: 1}, RiskMedium},
		{"commits and authors", git.FileChurn{Commits: 25, Authors: 6}, RiskHigh},
		{"fixes and a few authors", git.FileChurn{Commits: 9, Authors: 3, Fixes: 3}, RiskHigh},
		{"large file with a few commits", git.FileChurn{Commits: 3, Authors: 1, Size: 200 << 10}, RiskLow},
		{"large and busy", git.FileChurn{Commits: 9, Authors: 1, Size: 200 << 10}, RiskMedium},
		{"reverts count as corrections", git.FileChurn{Commits: 4, Authors: 1, Fixes: 1, Reverts: 2}, RiskMedium},
	}

	for _, tt := range tests {
		got := scoreHotspot(tt.file, HotspotThresholds{}.resolved())
		if got.Risk != tt.risk {
			t.Errorf("%s: risk = %s (score %d), want %s", tt.name, got.Risk, got.Score, tt.risk)
		}
		if got.Risk != RiskLow && len(got.Reasons) == 0 {
			t.Errorf("%s: a risk hint without a reason", tt.name)
		}
	}
}

func TestHotspots(t *testing.T) {
	t.Parallel()

	env := busyRepo(t)

	service := NewHotspotService(env.workspace)
	ctx := context.Background()

	report, err := service.Hotspots(ctx, env.root, HotspotQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Months != DefaultHotspotMonths || report.Total != 2 || report.Commits != 11 {
		t.Fatalf("report = %+v", report)
	}
	if report.Files[0].Path != "busy.go" || report.Files[0].Commits != 10 || report.Files[0].Fixes != 2 || report.Files[0].Risk != RiskMedium {
		t.Errorf("first file = %+v", report.Files[0])
	}
	if report.Files[1].Path != "calm.go" || report.Files[1].Risk != RiskLow {
		t.Errorf("second file = %+v", report.Files[1])
	}

	// Een tweede aanroep komt uit de cache: hetzelfde rapport.
	again, err := service.Hotspots(ctx, env.root, HotspotQuery{})
	if err != nil || again.Commits != report.Commits {
		t.Errorf("cached report = %+v, err = %v", again, err)
	}

	// Een nieuwe commit maakt de cache ongeldig.
	env.commit("busy.go", "next\n")
	updated, err := service.Hotspots(ctx, env.root, HotspotQuery{})
	if err != nil || updated.Files[0].Commits != 11 {
		t.Errorf("after a commit: %+v, err = %v", updated.Files, err)
	}
}

func TestDiffHotspots(t *testing.T) {
	t.Parallel()

	env := busyRepo(t)

	service := NewHotspotService(env.workspace)
	result, err := service.DiffHotspots(context.Background(), env.root, []string{"calm.go", "busy.go", "new.go"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Files) != 1 || result.Files[0].Path != "busy.go" || result.High != 0 {
		t.Errorf("result = %+v", result)
	}
}

func TestHotspotsRequireOpenRepository(t *testing.T) {
	t.Parallel()

	env := newEnv(t)
	if _, err := NewHotspotService(env.workspace).Hotspots(context.Background(), env.dir, HotspotQuery{}); err == nil {
		t.Error("a repository that is not open gave no error")
	}
}

func TestNormalizeHotspotQuery(t *testing.T) {
	t.Parallel()

	got := normalizeHotspotQuery(HotspotQuery{Months: 100000, MaxCommits: 10_000_000})
	if got.Months != MaxHotspotMonths || got.MaxCommits != MaxHotspotCommits {
		t.Errorf("got %+v", got)
	}
	if got := normalizeHotspotQuery(HotspotQuery{}); got.Months != DefaultHotspotMonths || got.MaxCommits != git.DefaultHotspotCommits {
		t.Errorf("defaults = %+v", got)
	}
}

// commitFix maakt een commit met een fix-titel voor busy.go.
func commitFix(env *env, content string) {
	env.t.Helper()

	env.write("busy.go", content)
	env.git("add", "busy.go")
	env.git("commit", "--quiet", "-m", "Fix busy.go")
}

// busyRepo heeft een rustig bestand en een bestand met tien commits, twee ervan fixes.
func busyRepo(t *testing.T) *env {
	t.Helper()

	env := openRepo(t)
	env.commit("calm.go", "a\n")
	for i := range 8 {
		env.commit("busy.go", fmt.Sprintf("v%d\n", i))
	}
	commitFix(env, "fix1\n")
	commitFix(env, "fix2\n")

	return env
}

func TestHotspotThresholdsResolved(t *testing.T) {
	t.Parallel()

	defaults := HotspotThresholds{}.resolved()
	if defaults.CommitsHigh != churnHigh || defaults.CommitsMedium != churnMedium || defaults.LargeKB != sizeLarge>>10 {
		t.Errorf("defaults = %+v", defaults)
	}

	// Een middelhoge drempel boven de hoge komt terug naar de hoge; een negatieve is de standaard.
	got := HotspotThresholds{CommitsMedium: 50, CommitsHigh: 10, AuthorsHigh: -1}.resolved()
	if got.CommitsMedium != 10 || got.CommitsHigh != 10 || got.AuthorsHigh != authorsHigh {
		t.Errorf("resolved = %+v", got)
	}
}

func TestScoreHotspotUsesThresholds(t *testing.T) {
	t.Parallel()

	file := git.FileChurn{Commits: 5, Authors: 2}
	if got := scoreHotspot(file, HotspotThresholds{}.resolved()); got.Risk != RiskLow {
		t.Fatalf("default risk = %s", got.Risk)
	}

	strict := HotspotThresholds{CommitsMedium: 3, CommitsHigh: 5, AuthorsMedium: 2, AuthorsHigh: 2}.resolved()
	if got := scoreHotspot(file, strict); got.Risk != RiskHigh {
		t.Errorf("strict risk = %s (score %d, %v)", got.Risk, got.Score, got.Reasons)
	}
}

func TestNormalizeHotspotQueryResolvesThresholds(t *testing.T) {
	t.Parallel()

	got := normalizeHotspotQuery(HotspotQuery{Thresholds: HotspotThresholds{CommitsHigh: 4}})
	if got.Thresholds.CommitsHigh != 4 || got.Thresholds.CommitsMedium != 4 || got.Thresholds.AuthorsHigh != authorsHigh {
		t.Errorf("thresholds = %+v", got.Thresholds)
	}
}
