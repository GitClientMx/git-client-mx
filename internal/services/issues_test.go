package services

import (
	"context"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

type memoryTrackers struct {
	saved map[string][]settings.IssueTracker
}

func (m *memoryTrackers) IssueTrackers(repository string) ([]settings.IssueTracker, error) {
	return m.saved[repository], nil
}

func (m *memoryTrackers) SetIssueTrackers(repository string, trackers []settings.IssueTracker) error {
	if m.saved == nil {
		m.saved = map[string][]settings.IssueTracker{}
	}
	m.saved[repository] = trackers

	return nil
}

func TestIssueLinksUseTheForgeOfTheRemoteAndTheConfiguredTrackers(t *testing.T) {
	t.Parallel()

	f := newRequestForge(t)
	e, _ := requestRepo(t, f)
	store := &memoryTrackers{}
	service := NewIssueService(e.workspace, requestService(e, f, "geheim"), store)
	ctx := context.Background()

	links, err := service.Links(ctx, e.root)
	if err != nil || !strings.HasSuffix(links.ForgeURL, "/team/app/issues/{id}") || len(links.Trackers) != 0 {
		t.Fatalf("Links = %+v, %v", links, err)
	}

	saved, err := service.SaveTrackers(ctx, e.root, []IssueTracker{
		{Prefix: " proj ", URL: "https://jira.example/browse/{id}"},
		{Prefix: "", URL: ""},
		{Prefix: "ENG", URL: "http://linear.example/issue/{id}"},
	})
	if err != nil || len(saved) != 2 || saved[0].Prefix != "PROJ" || saved[1].Prefix != "ENG" {
		t.Fatalf("SaveTrackers = %+v, %v (a prefix is upper-cased, empty rows are dropped)", saved, err)
	}

	links, err = service.Links(ctx, e.root)
	if err != nil || len(links.Trackers) != 2 || links.Trackers[0].URL != "https://jira.example/browse/{id}" {
		t.Errorf("Links after saving = %+v, %v", links, err)
	}
}

func TestIssueLinksWithoutAForgeHaveNoForgeTemplate(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewIssueService(e.workspace, NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}}), &memoryTrackers{})

	links, err := service.Links(context.Background(), e.root)
	if err != nil || links.ForgeURL != "" || links.Trackers == nil {
		t.Errorf("Links = %+v, %v", links, err)
	}
}

func TestSaveTrackersRefusesWhatCannotWork(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewIssueService(e.workspace, nil, &memoryTrackers{})
	ctx := context.Background()
	jira := "https://jira.example/browse/{id}"

	for name, trackers := range map[string][]IssueTracker{
		"a prefix with a dash":           {{Prefix: "PR-J", URL: jira}},
		"a prefix starting with a digit": {{Prefix: "1X", URL: jira}},
		"the same prefix twice":          {{Prefix: "PROJ", URL: jira}, {Prefix: "proj", URL: jira}},
		"no {id}":                        {{Prefix: "PROJ", URL: "https://jira.example/browse/"}},
		"two {id}":                       {{Prefix: "PROJ", URL: "https://x.example/{id}/{id}"}},
		"a javascript address":           {{Prefix: "PROJ", URL: "javascript:alert({id})"}},
		"an address without host":        {{Prefix: "PROJ", URL: "https:///{id}"}},
		"a prefix without address":       {{Prefix: "PROJ", URL: ""}},
	} {
		if _, err := service.SaveTrackers(ctx, e.root, trackers); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s: err = %v, want %s", name, err, CodeInvalidArgument)
		}
	}

	if _, err := service.SaveTrackers(ctx, t.TempDir(), nil); errorCode(err) != CodeNotOpen {
		t.Errorf("a repository that is not open: %v", err)
	}
}
