package services

import (
	"context"
	"strings"
	"testing"
)

const threadRoutes = `[{"id":2,"state":"COMMENT","comments_count":1,"user":{"login":"bob"}}]`

func commentRoutes() map[string]routeReply {
	return map[string]routeReply{
		"GET /repos/team/app/pulls/5/reviews":            {200, threadRoutes},
		"GET /repos/team/app/pulls/5/reviews/2/comments": {200, `[{"id":20,"path":"a.go","position":12,"body":"Why not a loop?","user":{"login":"bob"}}]`},
		"GET /repos/team/app/issues/5/comments":          {200, `[{"id":90,"body":"Please rebase.","user":{"login":"carol"}}]`},
		"POST /repos/team/app/issues/5/comments":         {201, `{"id":91,"body":"Thanks.","html_url":"https://forge.example/team/app/pulls/5#c91","user":{"login":"me"}}`},
		"POST /repos/team/app/pulls/5/reviews":           {200, `{"id":55,"user":{"login":"me"}}`},
	}
}

func TestCommentOnRequestPlacesTheTrimmedText(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, commentRoutes())
	service, e := routeService(t, f, "geheim")

	posted, err := service.CommentOnRequest(context.Background(), e.root, 5, "  Thanks.  ")
	if err != nil || posted.ID != "91" || posted.Author != "me" || posted.Name != "pull request" {
		t.Fatalf("CommentOnRequest = %+v, %v", posted, err)
	}
	if got := f.changes(); len(got) != 1 || got[0] != `POST /repos/team/app/issues/5/comments {"body":"Thanks."}` {
		t.Errorf("verzoeken = %v", got)
	}
}

func TestCommentOnRequestRefusals(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, commentRoutes())
	service, e := routeService(t, f, "geheim")
	ctx := context.Background()

	for name, call := range map[string]func() error{
		"leeg": func() error { _, err := service.CommentOnRequest(ctx, e.root, 5, "  \n"); return err },
		"te lang": func() error {
			_, err := service.CommentOnRequest(ctx, e.root, 5, strings.Repeat("x", maxRequestBody+1))
			return err
		},
		"nummer":    func() error { _, err := service.CommentOnRequest(ctx, e.root, 0, "x"); return err },
		"NUL":       func() error { _, err := service.CommentOnRequest(ctx, e.root, 5, "a\x00b"); return err },
		"zonder id": func() error { _, err := service.ReplyToThread(ctx, e.root, 5, "", "x"); return err },
	} {
		if errorCode(call()) != CodeInvalidArgument {
			t.Errorf("%s hoort een ongeldig argument te zijn", name)
		}
	}
	if got := f.changes(); len(got) != 0 {
		t.Errorf("de forge kreeg %v", got)
	}

	noToken, e2 := routeService(t, newRouteForge(t, commentRoutes()), "")
	if _, err := noToken.CommentOnRequest(ctx, e2.root, 5, "x"); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v", err)
	}
}

func TestCommentOnRequestNamesTheMissingRight(t *testing.T) {
	t.Parallel()

	routes := commentRoutes()
	routes["POST /repos/team/app/issues/5/comments"] = routeReply{403, `{"message":"token does not have the required scope"}`}
	service, e := routeService(t, newRouteForge(t, routes), "geheim")

	_, err := service.CommentOnRequest(context.Background(), e.root, 5, "x")
	if errorCode(err) != CodeForgeRejected || !strings.Contains(detailOf(err), "write:issue") {
		t.Errorf("403 = %v met uitleg %q, want het recht write:issue", err, detailOf(err))
	}
}

func TestReplyToThreadFindsTheConversationOnTheForge(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, commentRoutes())
	service, e := routeService(t, f, "geheim")
	ctx := context.Background()

	// Een gesprek op een regel: bij Forgejo een opmerking op dezelfde plek.
	if _, err := service.ReplyToThread(ctx, e.root, 5, "20", "Good point."); err != nil {
		t.Fatalf("ReplyToThread op een regel: %v", err)
	}
	// Een opmerking onder de request: een nieuwe opmerking daar.
	if _, err := service.ReplyToThread(ctx, e.root, 5, "c90", "Done."); err != nil {
		t.Fatalf("ReplyToThread onder de request: %v", err)
	}

	got := f.changes()
	if len(got) != 2 || !strings.HasPrefix(got[0], "POST /repos/team/app/pulls/5/reviews ") || !strings.Contains(got[0], `"new_position":12`) || !strings.Contains(got[0], `"path":"a.go"`) {
		t.Errorf("verzoeken = %v", got)
	}
	if !strings.HasPrefix(got[1], "POST /repos/team/app/issues/5/comments ") {
		t.Errorf("tweede verzoek = %q", got[1])
	}

	// Een gesprek dat er niet (meer) is, krijgt geen antwoord op een andere plek.
	if _, err := service.ReplyToThread(ctx, e.root, 5, "999", "x"); errorCode(err) != CodeNotFound {
		t.Errorf("onbekend gesprek = %v, want %s", err, CodeNotFound)
	}
	if len(f.changes()) != 2 {
		t.Error("een onbekend gesprek kreeg toch een verzoek")
	}
}

func TestRequestAbilitiesSaysWhatTheForgeCan(t *testing.T) {
	t.Parallel()

	service, e := routeService(t, newRouteForge(t, nil), "geheim")

	abilities, err := service.RequestAbilities(context.Background(), e.root)
	if err != nil || !abilities.Supported || !abilities.HasToken || !abilities.Merge || !abilities.Comment || abilities.Name != "pull request" {
		t.Errorf("RequestAbilities = %+v, %v", abilities, err)
	}

	bare := openRepo(t)
	none, err := NewForgeService(bare.workspace, ForgeOptions{Memory: &forgeMemory{}}).RequestAbilities(context.Background(), bare.root)
	if err != nil || none.Supported || none.Merge {
		t.Errorf("zonder forge = %+v, %v", none, err)
	}
}
