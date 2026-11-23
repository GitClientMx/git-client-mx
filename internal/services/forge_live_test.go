package services

import (
	"context"
	"os"
	"testing"
	"time"
)

// De test hieronder vraagt echte forges, anoniem, over publieke repositories. Hij staat uit tenzij GCMX_LIVE_FORGE=1: een
// test hoort zonder netwerk te slagen, en een forge die een beperking oplegt is geen fout in de app. Geen token, geen
// credential helper: alleen wat een publieke repository anoniem laat zien.
//
//	GCMX_LIVE_FORGE=1 go test ./internal/services -run TestLiveForge -v
func TestLiveForgeRepositoryActivityOfPublicRepositories(t *testing.T) {
	if os.Getenv("GCMX_LIVE_FORGE") != "1" {
		t.Skip("zet GCMX_LIVE_FORGE=1 om echte forges te vragen")
	}

	cases := []struct {
		name, remote string
	}{
		{"Codeberg", "https://codeberg.org/forgejo/forgejo.git"},
		{"GitHub", "https://github.com/octocat/Hello-World.git"},
		{"GitLab", "https://gitlab.com/gitlab-org/cli.git"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e, _ := forgeRepo(t, c.remote)
			service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}, UserAgent: "git-client-mx-test"})

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			activity, err := service.RepositoryActivity(ctx, e.root)
			if err != nil {
				t.Fatal(err)
			}

			t.Logf("%s: supported=%v name=%q reason=%q running=%v runs=%d issues=%d requests=%d",
				c.name, activity.Supported, activity.Name, activity.Reason, activity.Running, len(activity.Runs), len(activity.Issues), len(activity.Requests))
			for i, run := range activity.Runs {
				if i < 3 {
					t.Logf("  run %q %s %s %s", run.Title, run.Branch, run.State, run.URL)
				}
			}

			if !activity.Supported {
				t.Fatalf("%s niet herkend", c.name)
			}
			if activity.Reason != "" {
				t.Skipf("%s weigert of remt anoniem: %q", c.name, activity.Reason)
			}
			if len(activity.Runs)+len(activity.Issues)+len(activity.Requests) == 0 {
				t.Error("een grote publieke repository zonder runs, issues of pull requests: de adapter leest niets")
			}
		})
	}
}
