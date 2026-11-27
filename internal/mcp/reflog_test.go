package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGetReflog(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	old := r.git("rev-parse", "HEAD")
	r.git("commit", "--quiet", "--amend", "-m", "Tweede, herschreven")

	read := func(args string) reflogResult {
		t.Helper()

		var result reflogResult
		if err := json.Unmarshal([]byte(r.ok("get_reflog", args)), &result); err != nil {
			t.Fatal(err)
		}

		return result
	}

	all := read(`{}`)
	if len(all.Entries) < 3 || all.Entries[0].Subject != "Tweede, herschreven" || all.Entries[0].Lost {
		t.Fatalf("reflog = %+v", all)
	}

	lost := read(`{"lostOnly":true}`)
	if len(lost.Entries) == 0 {
		t.Fatalf("lostOnly = %+v", lost)
	}
	for _, entry := range lost.Entries {
		if !entry.Lost {
			t.Errorf("not lost: %+v", entry)
		}
	}
	if lost.Entries[0].Hash != old || lost.Entries[0].Subject != "Tweede commit" {
		t.Errorf("lost[0] = %+v, want the commit before the amend (%s)", lost.Entries[0], old)
	}

	if one := read(`{"limit":1}`); len(one.Entries) != 1 || !one.Limited {
		t.Errorf("limit 1 = %+v", one)
	}
	for _, entry := range read(`{"ref":"main"}`).Entries {
		if entry.Ref != "main" {
			t.Errorf("ref filter let %q through", entry.Ref)
		}
	}
	if none := read(`{"ref":"bestaat-niet"}`); len(none.Entries) != 0 {
		t.Errorf("unknown ref = %+v", none)
	}
}

func TestGetReflogRejectsBadArguments(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	cases := []struct{ args, want string }{
		{`{"limit":-1}`, "limit must be between"},
		{`{"limit":501}`, "limit must be between"},
		{`{"nope":1}`, "Invalid arguments"},
	}

	for _, item := range cases {
		if text, failed := r.call("get_reflog", item.args); !failed || !strings.Contains(text, item.want) {
			t.Errorf("get_reflog(%s) = %q, failed=%v, want an error with %q", item.args, text, failed, item.want)
		}
	}
}
