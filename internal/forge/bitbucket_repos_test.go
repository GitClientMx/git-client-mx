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
	_ RepositoryLister  = (*BitbucketAdapter)(nil)
	_ UserLooker        = (*BitbucketAdapter)(nil)
	_ RepositoryCreator = (*BitbucketAdapter)(nil)
)

const bitbucketTwoWorkspaces = `{"values":[{"workspace":{"slug":"een"}},{"workspace":{"slug":"twee"}}]}`

func TestBitbucketListRepositories(t *testing.T) {
	t.Parallel()

	adapter, _ := bitbucketFake(t, func(r *http.Request, _ string) (int, string) {
		switch {
		case r.URL.Path == "/user/workspaces":
			return 200, bitbucketTwoWorkspaces
		case r.URL.Path == "/repositories/een" && r.URL.Query().Get("page") == "1":
			return 200, `{"next":"x","values":[{"full_name":"een/oud","updated_on":"2026-01-01T00:00:00+00:00","is_private":true,
				"parent":{},"links":{"html":{"href":"https://bitbucket.org/een/oud"},"clone":[
				{"name":"https","href":"https://iemand@bitbucket.org/een/oud.git"},{"name":"ssh","href":"git@bitbucket.org:een/oud.git"}]}}]}`
		case r.URL.Path == "/repositories/een":
			return 200, `{"values":[{"full_name":"een/midden","updated_on":"2026-02-01T00:00:00+00:00"}]}`
		default:
			return 200, `{"values":[{"full_name":"twee/nieuw","updated_on":"2026-03-01T00:00:00+00:00"}]}`
		}
	})

	got, err := adapter.ListRepositories(context.Background(), 10)
	if err != nil || len(got) != 3 || got[0].FullName != "twee/nieuw" || got[1].FullName != "een/midden" {
		t.Fatalf("ListRepositories = %+v, %v", got, err)
	}
	old := got[2]
	if old.CloneURL != "https://bitbucket.org/een/oud.git" || old.SSHURL != "git@bitbucket.org:een/oud.git" ||
		!old.Private || !old.Fork || old.WebURL != "https://bitbucket.org/een/oud" {
		t.Errorf("repository = %+v", old)
	}

	if got, err = adapter.ListRepositories(context.Background(), 2); err != nil || len(got) != 2 || got[0].FullName != "twee/nieuw" {
		t.Errorf("met limiet: %+v, %v", got, err)
	}
}

func TestBitbucketListRepositoriesRefused(t *testing.T) {
	t.Parallel()

	for _, code := range []int{401, 403} {
		adapter, _ := bitbucketFake(t, func(_ *http.Request, _ string) (int, string) { return code, `{}` })
		if _, err := adapter.ListRepositories(context.Background(), 10); !errors.Is(err, ErrNoAccess) {
			t.Errorf("%d: %v", code, err)
		}
	}
}

func TestBitbucketCurrentUser(t *testing.T) {
	t.Parallel()

	for reply, want := range map[string]string{`{"nickname":"mx","display_name":"M X"}`: "mx", `{"display_name":"M X"}`: "M X", `{}`: ""} {
		adapter, _ := bitbucketFake(t, func(_ *http.Request, _ string) (int, string) { return 200, reply })
		got, err := adapter.CurrentUser(context.Background())
		if got != want || (want == "") != errors.Is(err, ErrNoUser) {
			t.Errorf("CurrentUser(%s) = %q, %v", reply, got, err)
		}
	}
}

func TestBitbucketOwnersAndCreate(t *testing.T) {
	t.Parallel()

	var sent []string
	adapter, _ := bitbucketFake(t, func(r *http.Request, body string) (int, string) {
		if r.Method == http.MethodGet {
			return 200, bitbucketTwoWorkspaces
		}
		sent = append(sent, r.Method+" "+r.URL.Path+" "+body)

		return 200, `{"full_name":"een/mijn-app","is_private":true,"links":{"clone":[{"name":"https","href":"https://iemand@bitbucket.org/een/mijn-app.git"}]}}`
	})

	owners, err := adapter.RepositoryOwners(context.Background())
	if err != nil || !slices.Equal(owners, []RepositoryOwner{{Path: "een", Group: true}, {Path: "twee", Group: true}}) {
		t.Fatalf("RepositoryOwners = %+v, %v", owners, err)
	}

	created, err := adapter.CreateRepository(context.Background(), RepositoryRequest{Owner: owners[0], Name: "Mijn-App", Description: "d", Private: true})
	if err != nil || created.FullName != "een/mijn-app" || created.CloneURL != "https://bitbucket.org/een/mijn-app.git" {
		t.Errorf("CreateRepository = %+v, %v", created, err)
	}
	if want := []string{`POST /repositories/een/mijn-app {"description":"d","is_private":true,"name":"Mijn-App","scm":"git"}`}; !slices.Equal(sent, want) {
		t.Errorf("verstuurd: %q", sent)
	}
}

func TestBitbucketCreateRefused(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		code        int
		reply, want string
	}{
		"bestaat al":  {400, `{"type":"error","error":{"message":"Repository with this Slug and Owner already exists."}}`, "already exists under this owner"},
		"geen recht":  {403, `{"type":"error","error":{"message":"no"}}`, "admin:repository:bitbucket"},
		"token kapot": {401, `{}`, "did not accept the token"},
	} {
		adapter, _ := bitbucketFake(t, func(_ *http.Request, _ string) (int, string) { return tc.code, tc.reply })
		_, err := adapter.CreateRepository(context.Background(), RepositoryRequest{Owner: RepositoryOwner{Path: "een"}, Name: "x"})

		var rejected *RejectedError
		if !errors.As(err, &rejected) || !strings.Contains(rejected.Message, tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
