package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAzureRunsAndFailedTask(t *testing.T) {
	const builds = `{"value":[
		{"id":2,"buildNumber":"20.2","status":"completed","result":"failed","reason":"pullRequest","sourceVersion":"merge",
		 "sourceBranch":"refs/pull/1/merge","definition":{"id":1,"name":"ci"},"queueTime":"2026-12-08T10:00:00Z",
		 "triggerInfo":{"pr.sourceBranch":"x","pr.sourceSha":"aaa"},"_links":{"web":{"href":"https://example.invalid/2"}}},
		{"id":1,"buildNumber":"20.1","status":"completed","result":"succeeded","reason":"individualCI","sourceVersion":"bbb",
		 "sourceBranch":"refs/heads/main","definition":{"id":1,"name":"ci"},"triggerInfo":{"ci.message":"titel"}}]}`
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		body := `{"value":[]}`
		switch {
		case strings.HasSuffix(r.URL.Path, "/repositories/app"):
			body = `{"id":"abc"}`
		case strings.HasSuffix(r.URL.Path, "/_apis/build/builds"):
			body = builds
		case strings.HasSuffix(r.URL.Path, "/builds/2/timeline"):
			body = `{"records":[
				{"id":"t","parentId":"j","type":"Task","name":"Test","result":"failed","order":2,"log":{"id":7},
				 "issues":[{"type":"error","message":"exit 1"}]},
				{"id":"j","type":"Job","name":"Job","result":"failed","order":1}]}`
		case strings.HasSuffix(r.URL.Path, "/builds/2/logs/7"):
			body = "de log"
		}
		_, _ = io.WriteString(w, body)
	})
	ctx := context.Background()

	runs, err := adapter.ListRuns(ctx, 10)
	if err != nil || len(runs) != 2 {
		t.Fatalf("%+v, %v", runs, err)
	}
	if run := runs[0]; run.Name != "ci #20.2" || run.Branch != "x" || run.SHA != "aaa" || run.Event != "pull_request" ||
		run.State != CIFailed || run.URL == "" || run.Started.IsZero() {
		t.Errorf("%+v", run)
	}
	if run := runs[1]; run.Branch != "main" || run.Title != "titel" || run.State != CIPassed {
		t.Errorf("%+v", run)
	}

	failure, err := adapter.FailedJob(ctx, "aaa")
	if err != nil || failure.Name != "ci #20.2: Job: Test" || failure.Log != "de log" || failure.Summary != "exit 1" {
		t.Errorf("%+v, %v", failure, err)
	}
	if _, err := adapter.FailedJob(ctx, "bbb"); !errors.Is(err, ErrNoFailure) {
		t.Errorf("geslaagde commit: %v", err)
	}
}
