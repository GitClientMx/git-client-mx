package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// routeReply is wat de nagebootste forge op een verzoek antwoordt.
type routeReply struct {
	status int
	body   string
}

// routeForge is een Forgejo over https die antwoordt volgens een tabel met als sleutel "METHODE pad" (zonder /api/v1), en
// onthoudt elk verzoek dat iets veranderde als "METHODE pad body". Een route die er niet is, geeft 404.
type routeForge struct {
	server *httptest.Server
	mu     sync.Mutex
	routes map[string]routeReply
	calls  []string
}

func newRouteForge(t *testing.T, routes map[string]routeReply) *routeForge {
	t.Helper()

	f := &routeForge{routes: routes}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/version" {
			_, _ = w.Write([]byte(`{"version":"11.0.1+gitea-1.22.0"}`))

			return
		}

		data, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)

			return
		}
		key := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/api/v1")

		f.mu.Lock()
		if r.Method != http.MethodGet {
			f.calls = append(f.calls, key+" "+strings.TrimSpace(string(data)))
		}
		reply, ok := f.routes[key]
		f.mu.Unlock()

		if !ok {
			http.NotFound(w, r)

			return
		}
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
	}))
	t.Cleanup(f.server.Close)

	return f
}

// changes zijn de verzoeken die iets veranderden.
func (f *routeForge) changes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.calls)
}

// routeService maakt een ForgeService met een token (of zonder) voor de repository van e, waarvan origin naar f wijst.
func routeService(t *testing.T, f *routeForge, token string) (*ForgeService, *env) {
	t.Helper()

	e, _ := forgeRepo(t, f.server.URL+"/team/app.git")

	return NewForgeService(e.workspace, ForgeOptions{
		Memory: &forgeMemory{},
		HTTP:   f.server.Client(),
		Token:  func(context.Context, string) (string, error) { return token, nil },
	}), e
}

// detailOf geeft de uitleg van een fout van de app, of de tekst van de fout.
func detailOf(err error) string {
	var failure *Error
	if errors.As(err, &failure) {
		return failure.Detail
	}

	return ""
}

const mergedPull = `[{"number":5,"html_url":"https://forge.example/team/app/pulls/5","title":"Add retries","state":"closed","merged":true,"head":{"ref":"agent/one","sha":"abc"},"base":{"ref":"main"}}]`

func TestMergeOptionsListsOnlyWhatTheRepositoryAllows(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{
		"GET /repos/team/app": {200, `{"allow_merge_commits":true,"allow_squash_merge":true,"allow_rebase":false,"allow_rebase_explicit":false,"default_merge_style":"squash"}`},
	})
	service, e := routeService(t, f, "geheim")

	info, err := service.MergeOptions(context.Background(), e.root)
	if err != nil || !info.Supported || !info.HasToken || info.Name != "pull request" || !strings.HasSuffix(info.Where, "/team/app") {
		t.Fatalf("MergeOptions = %+v, %v", info, err)
	}

	var ids []string
	for _, method := range info.Methods {
		ids = append(ids, method.ID)
	}
	if !slices.Equal(ids, []string{"merge", "squash"}) || info.Default != "squash" {
		t.Errorf("manieren = %v met voorkeur %q, want merge en squash", ids, info.Default)
	}
}

func TestMergeOptionsWithoutAKnownForge(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewForgeService(e.workspace, ForgeOptions{Memory: &forgeMemory{}})

	info, err := service.MergeOptions(context.Background(), e.root)
	if err != nil || info.Supported {
		t.Errorf("zonder forge = %+v, %v", info, err)
	}
}

func TestMergeRequestSendsTheMethodAndTheTip(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{
		"GET /repos/team/app":                {200, `{"allow_merge_commits":true,"allow_squash_merge":true}`},
		"POST /repos/team/app/pulls/5/merge": {200, ``},
	})
	service, e := routeService(t, f, "geheim")

	result, err := service.MergeRequest(context.Background(), e.root, 5, "squash", "abc123")
	if err != nil || !result.Merged || result.Name != "pull request" {
		t.Fatalf("MergeRequest = %+v, %v", result, err)
	}

	got := f.changes()
	if len(got) != 1 || !strings.Contains(got[0], `"Do":"squash"`) || !strings.Contains(got[0], `"head_commit_id":"abc123"`) {
		t.Errorf("verzoeken = %v", got)
	}
}

func TestMergeRequestRefusesAMethodTheForgeDoesNotAllow(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{
		"GET /repos/team/app": {200, `{"allow_merge_commits":true,"allow_squash_merge":false,"allow_rebase":false,"allow_rebase_explicit":false}`},
	})
	service, e := routeService(t, f, "geheim")
	ctx := context.Background()

	if _, err := service.MergeRequest(ctx, e.root, 5, "squash", ""); errorCode(err) != CodeInvalidArgument {
		t.Errorf("squash = %v, want %s", err, CodeInvalidArgument)
	}
	for name, call := range map[string]func() error{
		"geen manier": func() error { _, err := service.MergeRequest(ctx, e.root, 5, "fast", ""); return err },
		"nummer 0":    func() error { _, err := service.MergeRequest(ctx, e.root, 0, "merge", ""); return err },
		"slechte sha": func() error { _, err := service.MergeRequest(ctx, e.root, 5, "merge", "a b"); return err },
	} {
		if errorCode(call()) != CodeInvalidArgument {
			t.Errorf("%s hoort een ongeldig argument te zijn", name)
		}
	}
	if got := f.changes(); len(got) != 0 {
		t.Errorf("de forge kreeg %v, want niets", got)
	}
}

func TestMergeRequestNeedsAToken(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, nil)
	service, e := routeService(t, f, "")

	if _, err := service.MergeRequest(context.Background(), e.root, 5, "merge", ""); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v, want %s", err, CodeForgeNoToken)
	}
	if got := f.changes(); len(got) != 0 {
		t.Errorf("de forge kreeg %v", got)
	}
}

// De weigeringen van de forge komen terug met een reden in gewone woorden, plus de melding van de forge zelf.
func TestMergeRequestShowsWhyTheForgeRefused(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status int
		body   string
		want   []string
	}{
		{"verplichte review", 405, `{"message":"Does not have enough approvals yet. 1 of 2 approvals granted."}`, []string{"A required review is missing", "1 of 2 approvals granted"}},
		{"branch-bescherming", 405, `{"message":"Protected branch: required status check is not met"}`, []string{"Branch protection stops this", "required status check"}},
		{"ci niet groen", 405, `{"message":"Required status check \"ci\" is failing"}`, []string{"The checks are not green", `"ci" is failing`}},
		{"conflict", 409, `{"message":"merge conflict in a.txt"}`, []string{"merge conflicts", "a.txt"}},
		{"tip verschoven", 409, `{"message":"Head branch was modified. Review and try the merge again."}`, []string{"changed since you looked", "Head branch was modified"}},
		{"zonder reden", 405, `{"message":"405 Method Not Allowed"}`, []string{"gave no clear reason", "405 Method Not Allowed"}},
	}
	for _, test := range cases {
		f := newRouteForge(t, map[string]routeReply{
			"GET /repos/team/app":                {200, `{}`},
			"POST /repos/team/app/pulls/5/merge": {test.status, test.body},
		})
		service, e := routeService(t, f, "geheim")

		_, err := service.MergeRequest(context.Background(), e.root, 5, "merge", "")
		if errorCode(err) != CodeForgeRejected {
			t.Errorf("%s: %v, want %s", test.name, err, CodeForgeRejected)

			continue
		}
		for _, want := range test.want {
			if !strings.Contains(detailOf(err), want) {
				t.Errorf("%s: uitleg %q mist %q", test.name, detailOf(err), want)
			}
		}
	}
}

func TestMergeRequestNamesTheMissingRightOfTheToken(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{
		"GET /repos/team/app":                {200, `{}`},
		"POST /repos/team/app/pulls/5/merge": {403, `{"message":"user should have write permission"}`},
	})
	service, e := routeService(t, f, "geheim")

	_, err := service.MergeRequest(context.Background(), e.root, 5, "merge", "")
	detail := detailOf(err)
	if errorCode(err) != CodeForgeRejected || !strings.Contains(detail, "write:repository") || !strings.Contains(detail, "user should have write permission") {
		t.Errorf("403 = %v met uitleg %q, want het recht write:repository en de melding van de forge", err, detail)
	}
	if strings.Contains(detail, "geheim") {
		t.Error("het token staat in de melding")
	}
}

func TestDeleteRequestBranchOnlyForAMergedRequest(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{
		"GET /repos/team/app/pulls":                 {200, mergedPull},
		"DELETE /repos/team/app/branches/agent/one": {204, ``},
	})
	service, e := routeService(t, f, "geheim")
	ctx := context.Background()

	if err := service.DeleteRequestBranch(ctx, e.root, "agent/one"); err != nil {
		t.Fatalf("DeleteRequestBranch = %v", err)
	}
	if got := f.changes(); len(got) != 1 || !strings.HasPrefix(got[0], "DELETE /repos/team/app/branches/agent/one") {
		t.Errorf("verzoeken = %v", got)
	}

	// Een branch zonder gemergede request (de basis, of open werk) blijft staan.
	if err := service.DeleteRequestBranch(ctx, e.root, "main"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("main = %v, want %s", err, CodeInvalidArgument)
	}
	if got := f.changes(); len(got) != 1 {
		t.Errorf("verzoeken = %v, want er maar één", got)
	}
}
