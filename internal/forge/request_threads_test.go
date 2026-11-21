package forge

import (
	"context"
	"testing"
)

func TestEveryForgeThatReadsRequestsAlsoReadsTheirThreads(t *testing.T) {
	t.Parallel()

	var _ CommentReader = (*GitHubAdapter)(nil)
	var _ CommentReader = (*GitLabAdapter)(nil)
	var _ CommentReader = (*ForgejoAdapter)(nil)
}

// De antwoorden hieronder hebben de vorm van wat GitHub en Codeberg (Forgejo) echt geven: velden die de app niet leest,
// zijn weggelaten.

func TestGitHubReadsTheThreadsOfARequest(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/pulls/7/comments": `[` +
			`{"id":100,"path":"internal/b.go","line":30,"original_line":26,"side":"RIGHT","body":"Why a retry here?","html_url":"https://github.com/o/r/pull/7#discussion_r100","created_at":"2026-11-20T18:00:00Z","user":{"login":"ann"}},` +
			`{"id":101,"in_reply_to_id":100,"path":"internal/b.go","line":30,"side":"RIGHT","body":"Because of 503.","created_at":"2026-11-20T18:05:00Z","user":{"login":"bob"}},` +
			`{"id":102,"in_reply_to_id":101,"path":"internal/b.go","line":30,"side":"RIGHT","body":"Fine.","created_at":"2026-11-20T18:06:00Z","user":{"login":"ann"}},` +
			`{"id":103,"path":"a.go","line":null,"original_line":4,"side":"LEFT","body":"Dead code?","created_at":"2026-11-20T17:00:00Z","user":{"login":"carol"}}]`,
		"/repos/o/r/issues/7/comments": `[{"id":900,"body":"Please rebase.","html_url":"https://github.com/o/r/pull/7#issuecomment-900","created_at":"2026-11-20T19:00:00Z","user":{"login":"dave"}}]`,
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	threads, err := adapter.ReadThreads(context.Background(), 7)
	if err != nil || len(threads) != 3 {
		t.Fatalf("ReadThreads = %+v, %v, want three threads", threads, err)
	}

	// Op pad: a.go vóór internal/b.go, dan de opmerking onder de request.
	old := threads[0]
	if old.Path != "a.go" || old.Line != 4 || old.Side != SideOld || !old.Outdated {
		t.Errorf("first thread = %+v, want a.go line 4 on the old side, outdated", old)
	}
	chat := threads[1]
	if chat.Path != "internal/b.go" || chat.Line != 30 || chat.Side != SideNew || chat.Outdated || len(chat.Comments) != 3 {
		t.Fatalf("second thread = %+v, want three comments on b.go line 30", chat)
	}
	if chat.Comments[0].Author != "ann" || chat.Comments[1].Author != "bob" || chat.Comments[2].Body != "Fine." || chat.ID != "100" {
		t.Errorf("the replies must follow the first comment, even a reply to a reply: %+v", chat.Comments)
	}
	if threads[2].Path != "" || threads[2].Comments[0].Body != "Please rebase." || threads[2].ID != "c900" {
		t.Errorf("conversation thread = %+v", threads[2])
	}
}

func TestForgejoAndCodebergReadTheThreadsOfARequest(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/me/app/pulls/5/reviews": `[{"id":1,"state":"REQUEST_REVIEW","comments_count":0},{"id":2,"state":"COMMENT","comments_count":2},{"id":3,"state":"COMMENT","comments_count":1}]`,
		"/repos/me/app/pulls/5/reviews/2/comments": `[` +
			`{"id":20,"path":"routers/status.go","position":296,"body":"skip+take can overflow","html_url":"https://codeberg.org/me/app/pulls/5#issuecomment-20","created_at":"2026-11-20T12:31:50+01:00","user":{"login":"patka"},"resolver":{"login":"viceice"}},` +
			`{"id":21,"path":"routers/status.go","position":-12,"body":"This was removed","created_at":"2026-11-20T12:32:00+01:00","user":{"login":"patka"},"resolver":null}]`,
		"/repos/me/app/pulls/5/reviews/3/comments": `[{"id":30,"path":"routers/status.go","position":296,"body":"Fixed","created_at":"2026-11-20T13:00:00+01:00","user":{"login":"me"},"resolver":null}]`,
		"/repos/me/app/issues/5/comments":          `[{"id":80,"body":"Thanks!","created_at":"2026-11-20T14:00:00+01:00","user":{"login":"viceice"}}]`,
	})
	adapter := &ForgejoAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "me", Repo: "app"}

	threads, err := adapter.ReadThreads(context.Background(), 5)
	if err != nil || len(threads) != 3 {
		t.Fatalf("ReadThreads = %+v, %v, want three threads", threads, err)
	}

	// Op regel: 12 (oude kant) vóór 296.
	if threads[0].Line != 12 || threads[0].Side != SideOld || threads[0].Resolved {
		t.Errorf("first thread = %+v, want line 12 on the old side (a negative position)", threads[0])
	}
	second := threads[1]
	if second.Line != 296 || second.Side != SideNew || !second.Resolved || len(second.Comments) != 2 || second.Comments[1].Body != "Fixed" {
		t.Errorf("second thread = %+v, want line 296, resolved, with the reply from the other review", second)
	}
	if threads[2].Path != "" || threads[2].Comments[0].Author != "viceice" {
		t.Errorf("conversation thread = %+v", threads[2])
	}
}

// De vorm van GitLab komt uit zijn documentatie: gitlab.com laat anonieme lezers dit endpoint niet toe, dus dit is niet
// tegen de echte dienst geprobeerd.
func TestGitLabReadsTheDiscussionsOfAMergeRequest(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/projects/group/sub/repo/merge_requests/9/discussions": `[` +
			`{"id":"d1","notes":[{"id":1,"body":"Why?","system":false,"resolvable":true,"resolved":true,"created_at":"2026-11-20T10:00:00Z","author":{"username":"ann"},"position":{"new_path":"a.go","old_path":"a.go","new_line":7,"old_line":null}},` +
			`{"id":2,"body":"Because.","system":false,"resolvable":true,"resolved":true,"created_at":"2026-11-20T10:05:00Z","author":{"username":"bob"}}]},` +
			`{"id":"d2","notes":[{"id":3,"body":"added 1 commit","system":true,"created_at":"2026-11-20T11:00:00Z","author":{"username":"bot"}}]},` +
			`{"id":"d3","notes":[{"id":4,"body":"Old line gone","system":false,"resolvable":true,"resolved":false,"created_at":"2026-11-20T12:00:00Z","author":{"username":"carol"},"position":{"new_path":"a.go","old_path":"a.go","new_line":null,"old_line":3}}]},` +
			`{"id":"d4","notes":[{"id":5,"body":"General remark","system":false,"resolvable":false,"created_at":"2026-11-20T13:00:00Z","author":{"username":"dave"}}]}]`,
	})
	adapter := &GitLabAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Project: "group/sub/repo"}

	threads, err := adapter.ReadThreads(context.Background(), 9)
	if err != nil || len(threads) != 3 {
		t.Fatalf("ReadThreads = %+v, %v, want three threads (the system note is skipped)", threads, err)
	}

	if threads[0].Line != 3 || threads[0].Side != SideOld || threads[0].Resolved {
		t.Errorf("first thread = %+v, want a.go line 3 on the old side, open", threads[0])
	}
	if threads[1].Line != 7 || threads[1].Side != SideNew || !threads[1].Resolved || len(threads[1].Comments) != 2 || threads[1].ID != "d1" {
		t.Errorf("second thread = %+v, want line 7, resolved, two comments", threads[1])
	}
	if threads[2].Path != "" || threads[2].Resolved {
		t.Errorf("a remark that cannot be resolved is not resolved: %+v", threads[2])
	}
}

func TestThreadsOfARequestWithoutAnyCommentsAreEmpty(t *testing.T) {
	t.Parallel()

	server := pathServer(t, map[string]string{
		"/repos/o/r/pulls/1/comments":  `[]`,
		"/repos/o/r/issues/1/comments": `[]`,
	})
	adapter := &GitHubAdapter{Client: &Client{HTTP: server.Client(), UserAgent: "test"}, API: server.URL, Owner: "o", Repo: "r"}

	threads, err := adapter.ReadThreads(context.Background(), 1)
	if err != nil || len(threads) != 0 {
		t.Errorf("ReadThreads = %+v, %v, want none", threads, err)
	}
}
