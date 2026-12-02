package forge

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
)

var (
	_ RequestMerger     = (*BitbucketAdapter)(nil)
	_ BranchRemover     = (*BitbucketAdapter)(nil)
	_ RequestCommenter  = (*BitbucketAdapter)(nil)
	_ LineCommenter     = (*BitbucketAdapter)(nil)
	_ CommentReader     = (*BitbucketAdapter)(nil)
	_ RequestApprover   = (*BitbucketAdapter)(nil)
	_ RequestRetargeter = (*BitbucketAdapter)(nil)
	_ RequestDescriber  = (*BitbucketAdapter)(nil)
)

const bitbucketOpen = `{"id":7,"title":"Iets","state":"OPEN","draft":true,"reviewers":[{"uuid":"{b}"}],
	"source":{"branch":{"name":"werk"},"commit":{"hash":"abc123def456"}},
	"destination":{"branch":{"name":"main","merge_strategies":["merge_commit","squash","fast_forward"]}}}`

// bitbucketWrites geeft een adapter die elke GET met bitbucketOpen beantwoordt en de rest met code en reply; sent zijn
// de verzoeken die iets veranderen.
func bitbucketWrites(t *testing.T, code int, reply string) (*BitbucketAdapter, *[]string) {
	t.Helper()

	var sent []string
	adapter, _ := bitbucketFake(t, func(r *http.Request, body string) (int, string) {
		if r.Method == http.MethodGet {
			return 200, bitbucketOpen
		}
		sent = append(sent, r.Method+" "+strings.TrimPrefix(r.URL.EscapedPath(), "/repositories/team/app")+" "+body)

		return code, reply
	})

	return adapter, &sent
}

func TestBitbucketMerge(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		options MergeOptions
		code    int
		reply   string
		want    MergeResult
		sent    []string
		status  int
	}{
		"merge-commit": {MergeOptions{Method: MergeCommit, ExpectedSHA: "abc123def456789"}, 200, `{"merge_commit":{"hash":"fff"}}`,
			MergeResult{Merged: true, SHA: "fff"}, []string{`POST /pullrequests/7/merge {"merge_strategy":"merge_commit"}`}, 0},
		"rebase valt terug op fast-forward": {MergeOptions{Method: MergeRebase, ExpectedSHA: "abc123def456"}, 200, `{}`,
			MergeResult{Merged: true}, []string{`POST /pullrequests/7/merge {"merge_strategy":"fast_forward"}`}, 0},
		"later klaar": {MergeOptions{Method: MergeSquash}, 202, ``,
			MergeResult{}, []string{`POST /pullrequests/7/merge {"merge_strategy":"squash"}`}, 0},
		"branch verschoven": {MergeOptions{Method: MergeCommit, ExpectedSHA: "0000000000"}, 200, `{}`, MergeResult{}, nil, 409},
		"geweigerd": {MergeOptions{Method: MergeCommit}, 400, `{"type":"error","error":{"message":"conflicts"}}`,
			MergeResult{}, []string{`POST /pullrequests/7/merge {"merge_strategy":"merge_commit"}`}, 400},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			adapter, sent := bitbucketWrites(t, tc.code, tc.reply)
			got, err := adapter.MergePullRequest(context.Background(), 7, tc.options)

			var rejected *RejectedError
			status := 0
			if errors.As(err, &rejected) {
				status = rejected.Status
			}
			if got != tc.want || status != tc.status || (tc.status == 0 && err != nil) {
				t.Errorf("MergePullRequest = %+v, %v", got, err)
			}
			if !slices.Equal(*sent, tc.sent) {
				t.Errorf("verstuurd: %q", *sent)
			}
		})
	}
}

func TestBitbucketMergeChoices(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		if strings.HasSuffix(r.URL.Path, "/refs/branches/main") {
			return 200, `{"merge_strategies":["merge_commit","squash"],"default_merge_strategy":"squash"}`
		}

		return 200, `{"mainbranch":{"name":"main"}}`
	})

	choices, err := adapter.MergeChoices(context.Background())
	if err != nil || !slices.Equal(choices.Methods, []MergeMethod{MergeCommit, MergeSquash}) || choices.Default != MergeSquash || choices.Note == "" {
		t.Errorf("MergeChoices = %+v, %v", choices, err)
	}
}

func TestBitbucketReviewAndEdit(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	adapter, sent := bitbucketWrites(t, 200, `{}`)

	if err := adapter.SubmitReview(ctx, 7, ReviewApprove, "", "abc123def456"); err != nil {
		t.Fatal(err)
	}
	if err := adapter.SubmitReview(ctx, 7, ReviewRequestChanges, "Zo niet", ""); err != nil {
		t.Fatal(err)
	}
	if err := adapter.SubmitReview(ctx, 7, ReviewApprove, "", "0000000000"); err == nil {
		t.Error("verschoven branch toch goedgekeurd")
	}
	if err := adapter.RetargetPullRequest(ctx, 7, "ontwikkel"); err != nil {
		t.Fatal(err)
	}
	if err := adapter.DeleteRemoteBranch(ctx, "agent/iets raar"); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"POST /pullrequests/7/approve ",
		"POST /pullrequests/7/request-changes ",
		`POST /pullrequests/7/comments {"content":{"raw":"Zo niet"}}`,
		`PUT /pullrequests/7 {"destination":{"branch":{"name":"ontwikkel"}},"draft":true,"reviewers":[{"uuid":"{b}"}],"title":"Iets"}`,
		"DELETE /refs/branches/agent/iets%20raar ",
	}
	if !slices.Equal(*sent, want) {
		t.Errorf("verstuurd:\n%s", strings.Join(*sent, "\n"))
	}
}

func TestBitbucketWriteWithoutTheRight(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketWrites(t, 403, `{"type":"error","error":{"message":"Your credentials lack one or more required privilege scopes."}}`)

	_, err := adapter.CommentOnRequest(context.Background(), 7, "x")
	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Status != 403 || !strings.Contains(rejected.Message, "privilege scopes") {
		t.Errorf("fout = %v", err)
	}
}

func TestBitbucketThreads(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketFake(t, func(_ *http.Request, _ string) (int, string) {
		return 200, `{"values":[
			{"id":3,"content":{"raw":"antwoord op antwoord"},"parent":{"id":2},"created_on":"2026-12-01T12:00:00.5+00:00"},
			{"id":1,"content":{"raw":"bij de regel"},"inline":{"path":"a.go","to":4},"resolution":{},"created_on":"2026-12-01T10:00:00+00:00"},
			{"id":2,"content":{"raw":"antwoord"},"parent":{"id":1},"created_on":"2026-12-01T11:00:00+00:00"},
			{"id":4,"content":{"raw":"onderaan"},"created_on":"2026-12-01T09:00:00+00:00"},
			{"id":5,"content":{"raw":""},"deleted":true,"created_on":"2026-12-01T09:00:00+00:00"},
			{"id":6,"content":{"raw":"oude regel"},"inline":{"path":"b.go","from":9,"to":null},"created_on":"2026-12-01T09:00:00+00:00"}]}`
	})

	threads, err := adapter.ReadThreads(context.Background(), 7)
	if err != nil || len(threads) != 3 {
		t.Fatalf("ReadThreads = %+v, %v", threads, err)
	}
	first, second, third := threads[0], threads[1], threads[2]
	if first.ID != "1" || first.Path != "a.go" || first.Line != 4 || first.Side != SideNew || !first.Resolved || len(first.Comments) != 3 {
		t.Errorf("eerste gesprek: %+v", first)
	}
	if second.Path != "b.go" || second.Line != 9 || second.Side != SideOld {
		t.Errorf("tweede gesprek: %+v", second)
	}
	if third.Path != "" || third.Comments[0].Body != "onderaan" {
		t.Errorf("derde gesprek: %+v", third)
	}
}

func TestBitbucketLineCommentAndReply(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	adapter, sent := bitbucketWrites(t, 201, `{"id":9,"content":{"raw":"x"}}`)

	if _, err := adapter.CommentOnLine(ctx, 7, LineComment{Path: "a.go", Line: 8, StartLine: 5, Side: SideNew, Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.ReplyToThread(ctx, 7, RequestThread{ID: "4"}, "y"); err != nil {
		t.Fatal(err)
	}

	want := []string{
		`POST /pullrequests/7/comments {"content":{"raw":"Lines 5 to 8:\n\nx"},"inline":{"path":"a.go","to":8}}`,
		`POST /pullrequests/7/comments {"content":{"raw":"y"},"parent":{"id":4}}`,
	}
	if !slices.Equal(*sent, want) {
		t.Errorf("verstuurd:\n%s", strings.Join(*sent, "\n"))
	}
}

// Bitbucket weigert een leeg verzoek met Content-Type JSON; gezien op een echt account.
func TestBitbucketEmptyRequestHasNoContentType(t *testing.T) {
	t.Parallel()

	var types []string
	adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		types = append(types, r.Header.Get("Content-Type"))

		return 200, `{}`
	})

	if err := adapter.SubmitReview(context.Background(), 7, ReviewApprove, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := adapter.CommentOnRequest(context.Background(), 7, "x"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"", "application/json"}; !slices.Equal(types, want) {
		t.Errorf("Content-Type = %q", types)
	}
}
