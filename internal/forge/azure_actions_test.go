package forge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// azureRecorder beantwoordt elk verzoek op "METHODE pad-einde" en onthoudt wat er verstuurd is.
func azureRecorder(t *testing.T, replies map[string]string) (*AzureAdapter, map[string]string) {
	t.Helper()
	sent := map[string]string{}
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/My Project/_apis/git/repositories/app")
		key := r.Method + " " + path
		body, _ := io.ReadAll(r.Body)
		sent[key] = string(body)
		reply, ok := replies[key]
		if !ok {
			t.Errorf("onverwacht verzoek %s", key)
		}
		_, _ = io.WriteString(w, reply)
	})

	return adapter, sent
}

func TestAzureMergeWaitsUntilCompleted(t *testing.T) {
	azureMergeWait = time.Millisecond
	adapter, sent := azureRecorder(t, map[string]string{
		"PATCH /pullRequests/1": `{"status":"active","mergeStatus":"queued"}`,
		"GET /pullRequests/1":   `{"status":"completed","lastMergeSourceCommit":{"commitId":"aaaaaaaa"},"lastMergeCommit":{"commitId":"bbb"}}`,
	})

	result, err := adapter.MergePullRequest(context.Background(), 1, MergeOptions{Method: MergeSquash, ExpectedSHA: "aaaaaaaa"})
	if err != nil || !result.Merged || result.SHA != "bbb" {
		t.Fatalf("%+v, %v", result, err)
	}
	if body := sent["PATCH /pullRequests/1"]; !strings.Contains(body, `"mergeStrategy":"squash"`) || !strings.Contains(body, `"commitId":"aaaaaaaa"`) {
		t.Errorf("verstuurd: %s", body)
	}
}

func TestAzureMergeRefusesAMovedBranch(t *testing.T) {
	adapter, _ := azureRecorder(t, map[string]string{"GET /pullRequests/1": `{"lastMergeSourceCommit":{"commitId":"cccccccc"}}`})

	_, err := adapter.MergePullRequest(context.Background(), 1, MergeOptions{Method: MergeCommit, ExpectedSHA: "aaaaaaaa"})
	var rejected *RejectedError
	if !errors.As(err, &rejected) || rejected.Status != http.StatusConflict {
		t.Errorf("fout = %v", err)
	}
}

func TestAzureDeletesOnlyTheNamedBranch(t *testing.T) {
	adapter, sent := azureRecorder(t, map[string]string{
		"GET /refs":  `{"value":[{"name":"refs/heads/x-2","objectId":"b"},{"name":"refs/heads/x","objectId":"a"}]}`,
		"POST /refs": `{"value":[{"success":true}]}`,
	})

	if err := adapter.DeleteRemoteBranch(context.Background(), "x"); err != nil {
		t.Fatal(err)
	}
	var updates []map[string]string
	if err := json.Unmarshal([]byte(sent["POST /refs"]), &updates); err != nil || len(updates) != 1 ||
		updates[0]["name"] != "refs/heads/x" || updates[0]["oldObjectId"] != "a" {
		t.Errorf("verstuurd: %s", sent["POST /refs"])
	}
}

func TestAzureReviewVotesAsTheCurrentUser(t *testing.T) {
	adapter, sent := azureRecorder(t, map[string]string{
		"GET /pullRequests/1":               `{}`,
		"GET /_apis/connectionData":         `{"authenticatedUser":{"id":"mij"}}`,
		"PUT /pullRequests/1/reviewers/mij": `{}`,
		"POST /pullRequests/1/threads":      `{"id":5,"comments":[{"id":1}]}`,
	})

	if err := adapter.SubmitReview(context.Background(), 1, ReviewRequestChanges, "waarom", ""); err != nil {
		t.Fatal(err)
	}
	if sent["PUT /pullRequests/1/reviewers/mij"] != `{"vote":-5}` {
		t.Errorf("stem: %s", sent["PUT /pullRequests/1/reviewers/mij"])
	}
}

func TestAzureThreadsAndComments(t *testing.T) {
	adapter, sent := azureRecorder(t, map[string]string{
		"GET /pullRequests/1/threads": `{"value":[
			{"id":1,"comments":[{"id":1,"commentType":"system","content":"stemde"}]},
			{"id":2,"status":"fixed","threadContext":{"filePath":"/a.txt","leftFileStart":{"line":3},"leftFileEnd":{"line":4}},
			 "comments":[{"id":1,"commentType":"text","content":"oud","author":{"displayName":"A"}}]},
			{"id":3,"comments":[{"id":1,"commentType":"text","content":"los"}]}]}`,
		"POST /pullRequests/1/threads":            `{"id":9,"comments":[{"id":1,"content":"c"}]}`,
		"POST /pullRequests/1/threads/2/comments": `{"id":2,"content":"antwoord"}`,
	})
	ctx := context.Background()

	threads, err := adapter.ReadThreads(ctx, 1)
	if err != nil || len(threads) != 2 {
		t.Fatalf("%+v, %v", threads, err)
	}
	if first := threads[0]; first.Path != "a.txt" || first.Line != 4 || first.Side != SideOld || !first.Resolved {
		t.Errorf("%+v", first)
	}

	if _, err := adapter.CommentOnLine(ctx, 1, LineComment{Path: "a.txt", Line: 7, StartLine: 5, Side: SideNew, Body: "c"}); err != nil {
		t.Fatal(err)
	}
	if body := sent["POST /pullRequests/1/threads"]; !strings.Contains(body, `"rightFileStart":{"line":5,"offset":1}`) || strings.Contains(body, "leftFile") {
		t.Errorf("verstuurd: %s", body)
	}

	reply, err := adapter.ReplyToThread(ctx, 1, threads[0], "antwoord")
	if err != nil || reply.ID != "2.2" {
		t.Errorf("%+v, %v", reply, err)
	}
}
