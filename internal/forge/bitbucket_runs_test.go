package forge

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

var (
	_ RunLister  = (*BitbucketAdapter)(nil)
	_ LogFetcher = (*BitbucketAdapter)(nil)
)

const bitbucketPipelines = `{"values":[
	{"uuid":"{p3}","build_number":3,"state":{"name":"IN_PROGRESS","stage":{"name":"RUNNING"}},
		"target":{"type":"pipeline_pullrequest_target","source":"werk","commit":{"hash":"ccc3333333"}},"trigger":{"name":"PUSH"},
		"created_on":"2026-12-02T10:00:00.123Z"},
	{"uuid":"{p2}","build_number":2,"state":{"name":"COMPLETED","result":{"name":"FAILED"}},
		"target":{"type":"pipeline_ref_target","ref_type":"branch","ref_name":"main","commit":{"hash":"bbb2222222"},
		"selector":{"type":"custom","pattern":"deploy"}},"trigger":{"name":"MANUAL"}},
	{"uuid":"{p1}","build_number":1,"state":{"name":"IN_PROGRESS","stage":{"name":"PAUSED"}},
		"target":{"type":"pipeline_ref_target","ref_type":"tag","ref_name":"v1","commit":{"hash":"aaa1111111"}}}]}`

func TestBitbucketListRuns(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketFake(t, func(*http.Request, string) (int, string) { return 200, bitbucketPipelines })

	runs, err := adapter.ListRuns(context.Background(), 10)
	if err != nil || len(runs) != 3 {
		t.Fatalf("ListRuns = %+v, %v", runs, err)
	}
	first := runs[0]
	if first.Name != "Pipeline #3" || first.Branch != "werk" || first.Event != "pull_request" || first.State != CIRunning ||
		first.URL != "https://bitbucket.org/team/app/pipelines/results/3" || first.Started.IsZero() {
		t.Errorf("eerste run: %+v", first)
	}
	if second := runs[1]; second.Name != "deploy #2" || second.Branch != "main" || second.Event != "manual" || second.State != CIFailed {
		t.Errorf("tweede run: %+v", second)
	}
	if third := runs[2]; third.Branch != "" || third.State != CINone {
		t.Errorf("derde run: %+v", third)
	}

	if runs, err = adapter.ListRuns(context.Background(), 1); err != nil || len(runs) != 1 {
		t.Errorf("met limiet: %+v, %v", runs, err)
	}
}

func TestBitbucketListRunsWithoutPipelines(t *testing.T) {
	t.Parallel()

	for _, code := range []int{401, 403, 404} {
		adapter, _ := bitbucketFake(t, func(*http.Request, string) (int, string) { return code, `{}` })
		if runs, err := adapter.ListRuns(context.Background(), 10); err != nil || len(runs) != 0 {
			t.Errorf("%d: %+v, %v", code, runs, err)
		}
	}

	adapter, _ := bitbucketFake(t, func(*http.Request, string) (int, string) { return 500, `{}` })
	if _, err := adapter.ListRuns(context.Background(), 10); err == nil {
		t.Error("een 500 hoort een fout te zijn")
	}
}

func TestBitbucketFailedStep(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/pipelines"):
			return 200, bitbucketPipelines
		case strings.HasSuffix(r.URL.Path, "/steps"):
			return 200, `{"values":[{"uuid":"{s1}","name":"Build","state":{"name":"COMPLETED","result":{"name":"SUCCESSFUL"}}},
				{"uuid":"{s2}","name":"Test","state":{"name":"COMPLETED","result":{"name":"FAILED"}}}]}`
		case strings.HasSuffix(r.URL.Path, "/{p2}/steps/{s2}/log"):
			return 200, "boem"
		default:
			return 404, `{}`
		}
	})

	failure, err := adapter.FailedJob(context.Background(), "bbb2222222")
	if err != nil || failure.Name != "deploy #2: Test" || failure.Log != "boem" ||
		failure.URL != "https://bitbucket.org/team/app/pipelines/results/2" {
		t.Errorf("FailedJob = %+v, %v", failure, err)
	}
}

func TestBitbucketFailedJobFromOtherCI(t *testing.T) {
	t.Parallel()

	statuses := `{"values":[{"state":"SUCCESSFUL","name":"lint"},{"state":"FAILED","key":"jenkins","description":"2 tests","url":"https://ci.example/1"}]}`
	// Ook zonder toegang tot Pipelines, en als het filter op de commit genegeerd wordt.
	for _, code := range []int{200, 403, 404} {
		adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
			if strings.HasSuffix(r.URL.Path, "/pipelines") {
				return code, bitbucketPipelines
			}

			return 200, statuses
		})

		failure, err := adapter.FailedJob(context.Background(), "ddd4444444")
		if err != nil || failure != (Failure{Name: "jenkins", URL: "https://ci.example/1", Summary: "2 tests"}) {
			t.Errorf("%d: %+v, %v", code, failure, err)
		}
	}

	adapter, _ := bitbucketFake(t, func(*http.Request, string) (int, string) { return 200, `{"values":[]}` })
	if _, err := adapter.FailedJob(context.Background(), "ddd4444444"); !errors.Is(err, ErrNoFailure) {
		t.Errorf("zonder falende job: %v", err)
	}
}
