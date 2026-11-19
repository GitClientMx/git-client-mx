package services

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
)

func TestImages(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	e.commit("logo.png", "oud plaatje")
	first := e.rev("HEAD")
	e.write("logo.png", "nieuw plaatje")

	pair, err := e.changes.Images(ctx, e.root, "logo.png", "", AreaUnstaged)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(pair.Before, "data:image/png;base64,") || decode(t, pair.After) != "nieuw plaatje" || decode(t, pair.Before) != "oud plaatje" {
		t.Errorf("unstaged pair = %+v", pair)
	}

	e.git("add", "logo.png")
	pair, err = e.changes.Images(ctx, e.root, "logo.png", "", AreaStaged)
	if err != nil || decode(t, pair.Before) != "oud plaatje" || decode(t, pair.After) != "nieuw plaatje" {
		t.Errorf("staged pair = %+v, %v", pair, err)
	}

	// De eerste commit heeft geen voor.
	pair, err = NewHistoryService(e.repos.workspace).CommitImages(ctx, e.root, first, "logo.png", "")
	if err != nil || pair.Before != "" || decode(t, pair.After) != "oud plaatje" {
		t.Errorf("commit pair = %+v, %v", pair, err)
	}

	_, err = e.changes.Images(ctx, e.root, "a.txt", "", AreaUnstaged)
	assertCode(t, err, CodeInvalidArgument)
}

func decode(t *testing.T, url string) string {
	t.Helper()

	_, data, ok := strings.Cut(url, ";base64,")
	if !ok {
		return ""
	}
	content, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}

	return string(content)
}
