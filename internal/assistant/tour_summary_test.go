package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

func summaryTour() services.Tour {
	when := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)

	return services.Tour{
		Commits: 120,
		Months:  12,
		Dirs: []services.TourDir{
			{Path: "api", Depth: 1, Commits: 80, Authors: 3, LastChange: when, Top: services.TourPerson{Name: "Secret Author", Commits: 50},
				Hotspots: []services.Hotspot{{Path: "api/a.go", Commits: 40, Risk: services.RiskHigh}}},
			{Path: "ui", Depth: 1, Commits: 30, Authors: 2, LastChange: when},
			{Path: ".", Depth: 1, Commits: 10, Authors: 1, LastChange: when},
			{Path: "api/v1", Parent: "api", Depth: 2, Commits: 20, Authors: 2, LastChange: when},
		},
		Pairs: []services.TourPair{{A: "api", B: "ui", Depth: 1, Commits: 12}},
	}
}

func TestBuildTourPrompt(t *testing.T) {
	t.Parallel()

	prompt, err := BuildTourPrompt("/repo", summaryTour(), DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, part := range prompt.Parts {
		ids = append(ids, part.ID)
	}
	if got, want := strings.Join(ids, ","), "intro,dir:api,dir:ui,dir:.,pairs"; got != want {
		t.Fatalf("parts = %s, want %s", got, want)
	}

	all := prompt.User(nil)
	for _, want := range []string{"api/a.go (high risk hint, 40 commits)", "api/v1 (20 commits)", "(root files)", "api/ and ui/: 12 commits"} {
		if !strings.Contains(all, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "Secret Author") {
		t.Errorf("author names must not go to Claude:\n%s", all)
	}

	if _, err := BuildTourPrompt("/repo", services.Tour{}, DefaultModel); !errors.Is(err, ErrNoTourFolders) {
		t.Errorf("an empty tour gave %v, want ErrNoTourFolders", err)
	}
}

func TestCompleteTourChecksFolders(t *testing.T) {
	t.Parallel()

	prompt, err := BuildTourPrompt("/repo", summaryTour(), DefaultModel)
	if err != nil {
		t.Fatal(err)
	}

	api := &storyAPI{reply: `{"overview":"Most work happens in the API.","folders":[` +
		`{"path":"api/","note":"The busiest folder."},` +
		`{"path":"invented","note":"Not in the map."},` +
		`{"path":"ui","note":"Left out by the user."},` +
		`{"path":"api","note":"Twice."},` +
		`{"path":"(root files)","note":"Loose files."}]}`}

	summary, err := CompleteTour(context.Background(), git.NewRunner(), prompt, "key", []string{"dir:ui"}, api.client(t)...)
	if err != nil {
		t.Fatal(err)
	}

	if summary.Overview != "Most work happens in the API." {
		t.Errorf("overview = %q", summary.Overview)
	}
	var paths []string
	for _, folder := range summary.Folders {
		paths = append(paths, folder.Path)
	}
	if got := strings.Join(paths, ","); got != "api,." {
		t.Errorf("folders = %s, want api and the root only: not invented, not excluded, not twice", got)
	}
	if strings.Contains(api.userText(), "Folder ui/") {
		t.Errorf("the excluded folder was sent:\n%s", api.userText())
	}

	nothing := &storyAPI{reply: `{"overview":"","folders":[{"path":"invented","note":"x"}]}`}
	if _, err := CompleteTour(context.Background(), git.NewRunner(), prompt, "key", nil, nothing.client(t)...); !errors.Is(err, ErrNoTourFolders) {
		t.Errorf("an answer without anything valid gave %v, want ErrNoTourFolders", err)
	}
}
