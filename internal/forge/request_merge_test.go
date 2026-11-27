package forge

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
)

func TestMergeChoicesFollowWhatTheRepositoryAllows(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{
		"GET /repos/o/r":      {http.StatusOK, `{"allow_merge_commit":false,"allow_squash_merge":true,"allow_rebase_merge":true,"allow_merge_commits":true,"allow_rebase":false,"allow_rebase_explicit":false,"default_merge_style":"squash"}`},
		"GET /projects/g%2Fp": {http.StatusOK, `{"merge_method":"ff","squash_option":"default_on"}`},
	})
	adapters := actionAdapters(server, "tok")

	cases := map[string]struct {
		want    []MergeMethod
		wantDef MergeMethod
	}{
		// GitHub: merge-commits staan uit.
		"github": {[]MergeMethod{MergeSquash, MergeRebase}, ""},
		// Forgejo: merge en squash mogen, rebase staat uit; squash is de voorkeur van de repository.
		"forgejo": {[]MergeMethod{MergeCommit, MergeSquash}, MergeSquash},
		// GitLab: de projectinstelling bepaalt de manier; alleen squash is te kiezen.
		"gitlab": {[]MergeMethod{MergeCommit, MergeSquash}, MergeSquash},
	}
	for name, want := range cases {
		choices, err := adapters[name].(RequestMerger).MergeChoices(context.Background())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(choices.Methods, want.want) || choices.Default != want.wantDef {
			t.Errorf("%s: MergeChoices = %+v, want %v met voorkeur %q", name, choices, want.want, want.wantDef)
		}
	}

	gitlab, _ := adapters["gitlab"].(RequestMerger).MergeChoices(context.Background())
	if gitlab.Note == "" {
		t.Error("GitLab zegt niet dat de projectinstelling de manier bepaalt (fast-forward)")
	}
}

func TestGitLabThatAlwaysSquashesOffersOnlySquash(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{"GET /projects/g%2Fp": {http.StatusOK, `{"merge_method":"merge","squash_option":"always"}`}})
	choices, err := actionAdapters(server, "tok")["gitlab"].(RequestMerger).MergeChoices(context.Background())
	if err != nil || !slices.Equal(choices.Methods, []MergeMethod{MergeSquash}) {
		t.Fatalf("MergeChoices = %+v, %v", choices, err)
	}
}

func TestMergingSendsTheChosenMethodToEachForge(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"PUT /repos/o/r/pulls/7/merge":               {http.StatusOK, `{"merged":true,"sha":"abc123","message":"Pull Request successfully merged"}`},
		"POST /repos/o/r/pulls/7/merge":              {http.StatusOK, ``},
		"PUT /projects/g%2Fp/merge_requests/7/merge": {http.StatusOK, `{"state":"merged","merge_commit_sha":"def456"}`},
	})
	adapters := actionAdapters(server, "tok")
	options := MergeOptions{Method: MergeSquash, Title: "Add x", Message: "Because.", ExpectedSHA: "tip1"}

	for name, wantSHA := range map[string]string{"github": "abc123", "forgejo": "", "gitlab": "def456"} {
		result, err := adapters[name].(RequestMerger).MergePullRequest(context.Background(), 7, options)
		if err != nil || !result.Merged || result.SHA != wantSHA {
			t.Errorf("%s: MergePullRequest = %+v, %v", name, result, err)
		}
	}

	byPath := map[string]actionCall{}
	for _, call := range calls() {
		byPath[call.method+" "+call.path] = call
		if call.auth != "Bearer tok" {
			t.Errorf("%s %s: autorisatie = %q", call.method, call.path, call.auth)
		}
	}

	github := byPath["PUT /repos/o/r/pulls/7/merge"].body
	if github["merge_method"] != "squash" || github["commit_title"] != "Add x" || github["commit_message"] != "Because." || github["sha"] != "tip1" {
		t.Errorf("GitHub kreeg %v", github)
	}
	forgejo := byPath["POST /repos/o/r/pulls/7/merge"].body
	if forgejo["Do"] != "squash" || forgejo["MergeTitleField"] != "Add x" || forgejo["head_commit_id"] != "tip1" {
		t.Errorf("Forgejo kreeg %v", forgejo)
	}
	gitlab := byPath["PUT /projects/g%2Fp/merge_requests/7/merge"].body
	if gitlab["squash"] != true || gitlab["squash_commit_message"] != "Because." || gitlab["sha"] != "tip1" {
		t.Errorf("GitLab kreeg %v", gitlab)
	}
}

func TestMergingWithRebaseAndPlainMerge(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"PUT /repos/o/r/pulls/7/merge":               {http.StatusOK, `{"merged":true}`},
		"POST /repos/o/r/pulls/7/merge":              {http.StatusOK, ``},
		"PUT /projects/g%2Fp/merge_requests/7/merge": {http.StatusOK, `{"state":"merged"}`},
	})
	adapters := actionAdapters(server, "tok")

	if _, err := adapters["github"].(RequestMerger).MergePullRequest(context.Background(), 7, MergeOptions{Method: MergeRebase}); err != nil {
		t.Fatal(err)
	}
	if _, err := adapters["forgejo"].(RequestMerger).MergePullRequest(context.Background(), 7, MergeOptions{Method: MergeRebase}); err != nil {
		t.Fatal(err)
	}
	if _, err := adapters["gitlab"].(RequestMerger).MergePullRequest(context.Background(), 7, MergeOptions{Method: MergeCommit}); err != nil {
		t.Fatal(err)
	}

	got := calls()
	if got[0].body["merge_method"] != "rebase" || got[1].body["Do"] != "rebase" || got[2].body["squash"] != false {
		t.Errorf("verzoeken = %+v", got)
	}
	if _, has := got[0].body["sha"]; has {
		t.Error("zonder ExpectedSHA hoort er geen sha mee")
	}
}

func TestGitLabThatWaitsForThePipelineIsNotMergedYet(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{"PUT /projects/g%2Fp/merge_requests/7/merge": {http.StatusOK, `{"state":"opened"}`}})
	result, err := actionAdapters(server, "tok")["gitlab"].(RequestMerger).MergePullRequest(context.Background(), 7, MergeOptions{Method: MergeCommit})
	if err != nil || result.Merged {
		t.Fatalf("MergePullRequest = %+v, %v, want niet gemerged", result, err)
	}
}

// De weigeringen die een gebruiker te zien moet krijgen met de reden van de forge, niet als "mislukt".
func TestMergeRefusalsCarryTheReasonOfTheForge(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, adapter, key string
		status             int
		body               string
		want               string
	}{
		{"github branch protection", "github", "PUT /repos/o/r/pulls/7/merge", 405, `{"message":"Required status check \"ci\" is expected."}`, `Required status check "ci" is expected.`},
		{"github review", "github", "PUT /repos/o/r/pulls/7/merge", 405, `{"message":"At least 1 approving review is required by reviewers with write access."}`, "At least 1 approving review is required by reviewers with write access."},
		{"github head moved", "github", "PUT /repos/o/r/pulls/7/merge", 409, `{"message":"Head branch was modified. Review and try the merge again."}`, "Head branch was modified. Review and try the merge again."},
		{"forgejo not allowed", "forgejo", "POST /repos/o/r/pulls/7/merge", 405, `{"message":"Does not have enough approvals yet"}`, "Does not have enough approvals yet"},
		{"forgejo conflict", "forgejo", "POST /repos/o/r/pulls/7/merge", 409, `{"message":"merge conflict"}`, "merge conflict"},
		{"gitlab pipeline", "gitlab", "PUT /projects/g%2Fp/merge_requests/7/merge", 405, `{"message":"405 Method Not Allowed"}`, "405 Method Not Allowed"},
		{"gitlab not mergeable", "gitlab", "PUT /projects/g%2Fp/merge_requests/7/merge", 406, `{"message":"Branch cannot be merged"}`, "Branch cannot be merged"},
	}

	for _, test := range cases {
		server, _ := actionServer(t, map[string]actionReply{test.key: {test.status, test.body}})
		adapters := actionAdapters(server, "tok")
		_, err := adapters[test.adapter].(RequestMerger).MergePullRequest(context.Background(), 7, MergeOptions{Method: MergeCommit})

		var rejected *RejectedError
		if !errors.As(err, &rejected) || rejected.Status != test.status || rejected.Message != test.want {
			t.Errorf("%s: MergePullRequest = %v, want een weigering %d met %q", test.name, err, test.status, test.want)
		}
	}
}

func TestMergeWithATokenWithoutRightsSaysForbidden(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, map[string]actionReply{
		"PUT /repos/o/r/pulls/7/merge":               {http.StatusForbidden, `{"message":"Resource not accessible by personal access token"}`},
		"POST /repos/o/r/pulls/7/merge":              {http.StatusForbidden, `{"message":"user should have write permission"}`},
		"PUT /projects/g%2Fp/merge_requests/7/merge": {http.StatusForbidden, `{"message":"403 Forbidden"}`},
	})

	for name, adapter := range actionAdapters(server, "tok") {
		_, err := adapter.(RequestMerger).MergePullRequest(context.Background(), 7, MergeOptions{Method: MergeCommit})

		var rejected *RejectedError
		if !errors.As(err, &rejected) || rejected.Status != http.StatusForbidden || rejected.Message == "" {
			t.Errorf("%s: MergePullRequest = %v, want een 403 met de melding van de forge", name, err)
		}
	}
}

func TestMergeNeedsAToken(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, nil)
	for name, adapter := range actionAdapters(server, "") {
		if _, err := adapter.(RequestMerger).MergePullRequest(context.Background(), 7, MergeOptions{Method: MergeCommit}); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%s zonder token = %v, want ErrNoAccess", name, err)
		}
	}
	if got := calls(); len(got) != 0 {
		t.Errorf("zonder token kreeg de forge %d verzoeken", len(got))
	}
}

func TestDeletingTheBranchOfAMergedRequest(t *testing.T) {
	t.Parallel()

	server, calls := actionServer(t, map[string]actionReply{
		"DELETE /repos/o/r/git/refs/heads/feature/x":             {http.StatusNoContent, ``},
		"DELETE /repos/o/r/branches/feature/x":                   {http.StatusNoContent, ``},
		"DELETE /projects/g%2Fp/repository/branches/feature%2Fx": {http.StatusNoContent, ``},
	})

	for name, adapter := range actionAdapters(server, "tok") {
		if err := adapter.(BranchRemover).DeleteRemoteBranch(context.Background(), "feature/x"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := calls(); len(got) != 3 {
		t.Errorf("verzoeken = %+v", got)
	}
}

func TestDeletingABranchThatIsGoneIsNotAnError(t *testing.T) {
	t.Parallel()

	server, _ := actionServer(t, nil) // Elke route geeft 404.
	for name, adapter := range actionAdapters(server, "tok") {
		if err := adapter.(BranchRemover).DeleteRemoteBranch(context.Background(), "gone"); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
