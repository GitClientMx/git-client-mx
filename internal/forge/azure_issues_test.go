package forge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAzureIssueURL(t *testing.T) {
	remote, _ := ParseRemote("git@ssh.dev.azure.com:v3/org/p/app")
	if got := IssueURL(Azure, remote, "{id}"); got != "https://dev.azure.com/org/p/_workitems/edit/{id}" {
		t.Errorf("%q", got)
	}
}

func TestAzurePages(t *testing.T) {
	remote, _ := ParseRemote("git@ssh.dev.azure.com:v3/org/p/app")
	const repository = "https://dev.azure.com/org/p/_git/app"
	if got := CommitURL(Azure, remote, "abc"); got != repository+"/commit/abc" {
		t.Errorf("%q", got)
	}
	if got := FileURL(Azure, remote, "abc", "map/een bestand.txt", false); got != repository+"?path=%2Fmap%2Feen+bestand.txt&version=GCabc" {
		t.Errorf("%q", got)
	}
}

func TestAzureCurrentUser(t *testing.T) {
	adapter := azureServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"authenticatedUser":{"id":"u","providerDisplayName":"Ik Zelf"}}`)
	})
	if name, err := adapter.CurrentUser(context.Background()); err != nil || name != "Ik Zelf" {
		t.Errorf("%q, %v", name, err)
	}
}

func TestAzureWorkItems(t *testing.T) {
	const item = `{"id":5,"fields":{"System.TeamProject":"my project","System.WorkItemType":"Task","System.Title":"titel","System.State":"To Do",
		"System.Description":"<div>een &amp; twee</div><div>drie<br/>vier</div>","System.CreatedBy":{"displayName":"A"},
		"System.AssignedTo":{"displayName":"B"},"System.CommentCount":2}}`
	sent := map[string]string{}
	adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		body, _ := io.ReadAll(r.Body)
		sent[key] = r.Header.Get("Content-Type") + " " + string(body)
		reply, ok := map[string]string{
			"POST /My Project/_apis/wit/wiql":                     `{"workItems":[{"id":5}]}`,
			"GET /_apis/wit/workitems":                            `{"value":[` + item + `]}`,
			"GET /_apis/wit/workitems/5":                          item,
			"PATCH /_apis/wit/workitems/5":                        item,
			"GET /My Project/_apis/wit/workitemtypes":             `{"value":[{"name":"Task"},{"name":"Epic"}]}`,
			"POST /My Project/_apis/wit/workitems/$Task":          item,
			"GET /My Project/_apis/wit/workitemtypes/Task/states": `{"value":[{"name":"To Do","category":"Proposed"},{"name":"Done","category":"Completed"}]}`,
		}[key]
		if !ok {
			t.Errorf("onverwacht %s", key)
		}
		_, _ = io.WriteString(w, reply)
	})
	ctx := context.Background()

	list, more, err := adapter.ListIssuesAt(ctx, 0, 10)
	if err != nil || more || len(list) != 1 || list[0].Number != 5 || list[0].Comments != 2 || list[0].Assignees[0] != "B" {
		t.Fatalf("%+v %v, %v", list, more, err)
	}
	issue, found, err := adapter.ReadIssue(ctx, 5)
	if err != nil || !found || issue.Body != "een & twee\ndrie\nvier" || issue.State != IssueOpen || !strings.HasSuffix(issue.URL, "/_workitems/edit/5") {
		t.Errorf("%+v %v, %v", issue, found, err)
	}

	if _, err := adapter.CreateIssue(ctx, IssueRequest{Title: "t", Body: "<a>\nb"}); err != nil {
		t.Fatal(err)
	}
	created := sent["POST /My Project/_apis/wit/workitems/$Task"]
	if !strings.HasPrefix(created, "application/json-patch+json ") || !strings.Contains(created, `/fields/System.Description`) {
		t.Errorf("aanmaken: %s", created)
	}

	if _, err := adapter.CloseIssue(ctx, 5, "klaar"); err != nil {
		t.Fatal(err)
	}
	if body := sent["PATCH /_apis/wit/workitems/5"]; !strings.Contains(body, `"value":"Done"`) || !strings.Contains(body, "System.History") {
		t.Errorf("sluiten: %s", body)
	}
}

func TestAzureAssignsTheWorkItemToTheAccountOfTheToken(t *testing.T) {
	const item = `{"id":6,"fields":{"System.Title":"t","System.State":"To Do","System.AssignedTo":{"displayName":"Ik Zelf"}}}`
	for account, want := range map[string]string{
		`,"properties":{"Account":{"$type":"System.String","$value":"ik@example.com"}}`: "ik@example.com",
		// Zonder accountnaam blijft de weergavenaam over.
		``: "Ik Zelf",
	} {
		var fields []azurePatch
		adapter := azureServer(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.Method + " " + r.URL.Path {
			case "GET /_apis/connectionData":
				_, _ = io.WriteString(w, `{"authenticatedUser":{"id":"u","providerDisplayName":"Ik Zelf"`+account+`}}`)
			case "GET /My Project/_apis/wit/workitemtypes":
				_, _ = io.WriteString(w, `{"value":[{"name":"Task"}]}`)
			case "POST /My Project/_apis/wit/workitems/$Task":
				if err := json.NewDecoder(r.Body).Decode(&fields); err != nil {
					t.Error(err)
				}
				_, _ = io.WriteString(w, item)
			default:
				t.Errorf("onverwacht %s %s", r.Method, r.URL.Path)
			}
		})

		created, err := adapter.CreateIssue(context.Background(), IssueRequest{Title: "t", Assignee: "Ik Zelf"})
		if err != nil || len(created.Assignees) != 1 || created.Assignees[0] != "Ik Zelf" {
			t.Fatalf("CreateIssue = %+v, %v", created, err)
		}
		if last := fields[len(fields)-1]; last.Path != "/fields/System.AssignedTo" || last.Value != want {
			t.Errorf("toewijzing = %+v, wil %q", last, want)
		}
	}
}
