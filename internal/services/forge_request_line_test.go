package services

import (
	"context"
	"strings"
	"testing"
)

func TestCommentOnLinePlacesTheCommentAtTheLine(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{"POST /repos/team/app/pulls/5/reviews": {200, `{"id":9,"user":{"login":"me"}}`}})
	service, e := routeService(t, f, "geheim")

	placed, err := service.CommentOnLine(context.Background(), e.root, 5, "internal/a.go", 10, 14, "old", " Drop this. ", "abc123")
	if err != nil || placed.ID != "9" || placed.Name != "pull request" {
		t.Fatalf("CommentOnLine = %+v, %v", placed, err)
	}

	got := f.changes()
	if len(got) != 1 || !strings.Contains(got[0], `"old_position":14`) || !strings.Contains(got[0], `"commit_id":"abc123"`) || !strings.Contains(got[0], "Lines 10 to 14") {
		t.Errorf("verzoeken = %v", got)
	}
	if !abilitiesAllowLine(t) {
		t.Error("RequestAbilities zegt niet dat een reactie bij een regel kan")
	}
}

func abilitiesAllowLine(t *testing.T) bool {
	t.Helper()

	service, e := routeService(t, newRouteForge(t, nil), "geheim")
	abilities, err := service.RequestAbilities(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	return abilities.LineComment
}

func TestCommentOnLineRefusals(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{"POST /repos/team/app/pulls/5/reviews": {200, `{"id":9}`}})
	service, e := routeService(t, f, "geheim")
	ctx := context.Background()

	for name, call := range map[string]func() error{
		"geen tekst": func() error {
			_, err := service.CommentOnLine(ctx, e.root, 5, "a.go", 1, 0, "new", " ", "")
			return err
		},
		"geen bestand": func() error { _, err := service.CommentOnLine(ctx, e.root, 5, "", 1, 0, "new", "x", ""); return err },
		"regel 0": func() error {
			_, err := service.CommentOnLine(ctx, e.root, 5, "a.go", 0, 0, "new", "x", "")
			return err
		},
		"bereik andere": func() error {
			_, err := service.CommentOnLine(ctx, e.root, 5, "a.go", 5, 3, "new", "x", "")
			return err
		},
		"kant": func() error {
			_, err := service.CommentOnLine(ctx, e.root, 5, "a.go", 1, 0, "left", "x", "")
			return err
		},
	} {
		if errorCode(call()) != CodeInvalidArgument {
			t.Errorf("%s hoort een ongeldig argument te zijn", name)
		}
	}
	if len(f.changes()) != 0 {
		t.Errorf("de forge kreeg %v", f.changes())
	}

	noToken, e2 := routeService(t, newRouteForge(t, nil), "")
	if _, err := noToken.CommentOnLine(ctx, e2.root, 5, "a.go", 1, 0, "new", "x", ""); errorCode(err) != CodeForgeNoToken {
		t.Errorf("zonder token = %v", err)
	}
}

func TestCommentOnLineShowsTheReasonWhenTheLineIsNotInTheDiff(t *testing.T) {
	t.Parallel()

	f := newRouteForge(t, map[string]routeReply{"POST /repos/team/app/pulls/5/reviews": {422, `{"message":"position is not part of the diff"}`}})
	service, e := routeService(t, f, "geheim")

	_, err := service.CommentOnLine(context.Background(), e.root, 5, "a.go", 99, 0, "new", "x", "")
	if errorCode(err) != CodeForgeRejected || !strings.Contains(detailOf(err), "not part of the diff") {
		t.Errorf("422 = %v met uitleg %q", err, detailOf(err))
	}
}
