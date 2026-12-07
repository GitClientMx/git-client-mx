package services

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"

	"git-client-mx/internal/devtools"
	"git-client-mx/internal/settings"
)

func TestValidRoutes(t *testing.T) {
	t.Parallel()

	got, err := validRoutes([]settings.ShotRoute{{Page: " /login ", Steps: []settings.ShotStep{
		{Action: devtools.Click, Target: " #go ", Value: "dropped"},
		{Action: devtools.Fill, Target: "#user", Value: " test "},
	}}})
	if err != nil || got[0].Page != "/login" || got[0].Steps[0] != (settings.ShotStep{Action: "click", Target: "#go"}) || got[0].Steps[1].Value != " test " {
		t.Errorf("validRoutes = %+v, %v", got, err)
	}

	for name, step := range map[string]settings.ShotStep{
		"unknown":     {Action: "eval", Target: "x"},
		"elsewhere":   {Action: devtools.Goto, Target: "//elders.example"},
		"address":     {Action: devtools.Goto, Target: "https://elders.example"},
		"no selector": {Action: devtools.Click},
		"no value":    {Action: devtools.Fill, Target: "#a"},
		"two lines":   {Action: devtools.Fill, Target: "#a", Value: "hunter2\nx"},
	} {
		_, err := validRoutes([]settings.ShotRoute{{Steps: []settings.ShotStep{step}}})
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: validRoutes = %v, want an error without the value", name, err)
		}
	}
}

func TestScreenshotsPerRouteRunTheStepsOnBothSides(t *testing.T) {
	t.Parallel()

	e := newWorktreeEnv(t)
	path := e.create("one")
	terminals := NewTerminalService(nil, &fakeNotifier{})
	EnableCommandTerminals(terminals, startServerPTY)
	e.service.terminals = terminals
	GiveSetupsTo(e.service, shotSetups{settings.WorktreeSetup{Run: "serve {port}", URL: "http://127.0.0.1:{port}/", Routes: []settings.ShotRoute{
		{Page: "/open"},
		{Page: "/login", Steps: []settings.ShotStep{{Action: devtools.Fill, Target: "#user", Value: "tester"}}},
	}}})
	var plans []devtools.Plan
	EnableScreenshots(e.service, takeText, func(_ context.Context, plan devtools.Plan) ([]byte, error) {
		plans = append(plans, plan)

		return []byte("driven"), nil
	})
	e.service.shots.settle, e.service.shots.poll = 0, 10_000_000

	got, err := e.service.Screenshots(context.Background(), e.root, path, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Routes) != 2 || got.Routes[1].Page != "/login" || got.Routes[1].Steps != 1 || decode(t, got.Routes[1].After.Image) != "driven" ||
		decode(t, got.Routes[0].After.Image) != "one/open" {
		t.Errorf("routes = %+v", got.Routes)
	}
	if len(plans) != 2 || !strings.HasSuffix(plans[0].Page, "/login") || plans[0].Steps[0].Value != "tester" {
		t.Errorf("plans = %+v", plans)
	}

	// Een ingevulde pagina is alleen die pagina, zonder stappen.
	got, err = e.service.Screenshots(context.Background(), e.root, path, "/other")
	if err != nil || len(got.Routes) != 1 || got.Routes[0].Steps != 0 || len(plans) != 2 {
		t.Errorf("one page = %+v, %v", got.Routes, err)
	}
}

func TestAScreenshotCommentGoesToTheAgent(t *testing.T) {
	t.Parallel()

	e, worktree := localReviewRepo(t)
	service := NewLocalReviewService(e.workspace, nil)
	ctx := context.Background()

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(picture.Bytes())

	for name, mark := range map[string]ShotMark{"outside": {X: 30, Y: 0, Width: 20, Height: 5}, "empty": {X: 1, Y: 1}} {
		if _, err := service.AddScreenshot(ctx, e.root, worktree, "/login", "after", data, mark, "x"); err == nil {
			t.Errorf("%s: AddScreenshot = nil, want an error", name)
		}
	}

	thread, err := service.AddScreenshot(ctx, e.root, worktree, "/login", "after", data, ShotMark{X: 10, Y: 10, Width: 5, Height: 5}, "Too low.")
	if err != nil {
		t.Fatal(err)
	}
	_, file, found := strings.Cut(thread.Code, "Look at the picture: ")
	if !found || thread.Path != "screenshot of /login" {
		t.Fatalf("thread = %+v", thread)
	}
	saved, err := os.Open(file) //nolint:gosec // Net door de service geschreven.
	if err != nil {
		t.Fatal(err)
	}
	marked, err := png.Decode(saved)
	if err := saved.Close(); err != nil {
		t.Fatal(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := marked.At(8, 12).RGBA(); r != 0xffff {
		t.Error("no red border next to the area")
	}

	delivery, err := service.Send(ctx, e.root, worktree, []string{thread.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"screenshot of /login:", "The picture it is about:", file, "Too low.", thread.ID} {
		if !strings.Contains(delivery.Prompt, want) {
			t.Errorf("prompt misses %q:\n%s", want, delivery.Prompt)
		}
	}
	statuses, err := service.Statuses(ctx, e.root, "agent/one")
	if err != nil || len(statuses) != 1 || statuses[0].State != ThreadOpen {
		t.Errorf("statuses = %+v, %v", statuses, err)
	}

	if err := service.Delete(ctx, e.root, "agent/one", thread.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("the picture is still there: %v", err)
	}
}
