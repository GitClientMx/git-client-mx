package services

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestErrorLineRecognisesServerErrorsAndLeavesProseAlone(t *testing.T) {
	t.Parallel()

	errorsLines := map[string]string{
		`14:16:11 [vite] Internal server error: Failed to resolve import "../lib/money" from "src/cart/totals.ts"`: `[vite] Internal server error: Failed to resolve import "../lib/money" from "src/cart/totals.ts"`,
		"ERROR:root:could not connect":                             "ERROR:root:could not connect",
		"2026-12-22 10:00:01,123 ERROR [main] Startup failed":      "ERROR [main] Startup failed",
		"fail: Microsoft.AspNetCore.Server.Kestrel[13]":            "fail: Microsoft.AspNetCore.Server.Kestrel[13]",
		"(node:1234) UnhandledPromiseRejectionWarning: x":          "",
		"Unhandled promise rejection: TypeError: boom":             "Unhandled promise rejection: TypeError: boom",
		"error: could not compile `shop` due to 2 previous errors": "error: could not compile `shop` due to 2 previous errors",
	}
	for line, want := range errorsLines {
		got, ok := errorLine(line)
		if want == "" {
			if ok {
				t.Errorf("errorLine(%q) = %q; want no error", line, got)
			}

			continue
		}
		if !ok || got != want {
			t.Errorf("errorLine(%q) = %q, %v; want %q", line, got, ok, want)
		}
	}

	for _, prose := range []string{"Found 0 errors.", "Added error handling to the cart", "  VITE v6.0.0  ready in 300 ms", "GET /api/cart 200", ""} {
		if got, ok := errorLine(prose); ok {
			t.Errorf("errorLine(%q) = %q; want no error", prose, got)
		}
	}
}

func TestAppErrorsInReadsTracesAndLogLinesWithRelativePaths(t *testing.T) {
	t.Parallel()

	worktree := filepath.Join(t.TempDir(), "shop")
	file := filepath.Join(worktree, "src", "cart.js")
	output := strings.Join([]string{
		"\x1b[32m  ready in 300 ms\x1b[0m",
		"14:16:11 [vite] Internal server error: Failed to load the cart",
		"14:16:12 [vite] Internal server error: Failed to load the cart",
		"TypeError: Cannot read properties of undefined (reading 'total')",
		"    at total (" + file + ":12:5)",
		"    at render (" + file + ":40:3)",
		"ERROR could not reach https://shop:not-a-real-password@db.example/app",
	}, "\r\n")

	got := appErrorsIn(output, worktree)
	if len(got) != 3 {
		t.Fatalf("%d errors, want a trace and two log lines: %+v", len(got), got)
	}

	trace := got[0]
	if trace.Kind != AppErrorTrace || trace.Where != "src/cart.js:12" || !strings.Contains(trace.Message, "reading 'total'") {
		t.Errorf("trace = %+v", trace)
	}
	if len(trace.Frames) != 2 || trace.Frames[0].File != "src/cart.js" {
		t.Errorf("frames = %+v, want paths relative to the worktree", trace.Frames)
	}

	if got[1].Kind != AppErrorLog || got[1].Count != 2 || got[1].Message != "[vite] Internal server error: Failed to load the cart" {
		t.Errorf("log line = %+v, want it counted twice without its time", got[1])
	}
	if strings.Contains(got[2].Message, "not-a-real-password") {
		t.Errorf("a password in the output must not reach the list: %q", got[2].Message)
	}
	for _, e := range got {
		if len(e.ID) != 12 {
			t.Errorf("id %q of %q", e.ID, e.Message)
		}
	}
	if again := appErrorsIn(output, worktree); again[0].ID != trace.ID {
		t.Error("the same error must keep its id")
	}
}

func TestAppErrorsComeFromTheStartCommandSinceClear(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	ctx := context.Background()
	one := w.create("one")

	// Zonder startcommando is er geen lijst.
	if got, err := w.service.AppErrors(ctx, w.root, one); err != nil || got.Terminal != "" || len(got.Errors) != 0 {
		t.Fatalf("AppErrors without a command = %+v, %v", got, err)
	}

	command := &terminal{info: Terminal{ID: "t9", Title: "one", Path: one, Running: true, Command: "npm run dev"}, exited: make(chan struct{})}
	w.terminals.mu.Lock()
	w.terminals.terminals = append(w.terminals.terminals, command)
	command.remember([]byte("ERROR first problem\n"))
	w.terminals.mu.Unlock()

	got, err := w.service.AppErrors(ctx, w.root, one)
	if err != nil || got.Terminal != "t9" || got.Command != "npm run dev" || !got.Running || len(got.Errors) != 1 {
		t.Fatalf("AppErrors = %+v, %v", got, err)
	}
	first := got.Errors[0]

	if err := w.service.ClearAppErrors(ctx, w.root, one); err != nil {
		t.Fatal(err)
	}
	w.terminals.mu.Lock()
	command.remember([]byte("ERROR second problem\n"))
	w.terminals.mu.Unlock()

	got, err = w.service.AppErrors(ctx, w.root, one)
	if err != nil || len(got.Errors) != 1 || got.Errors[0].Message != "ERROR second problem" {
		t.Fatalf("AppErrors after Clear = %+v, %v; want only the new problem", got, err)
	}

	// Een fout die niet meer in de lijst staat, gaat niet naar de agent.
	if _, err := w.service.SendAppErrors(ctx, w.root, one, []string{first.ID}); err == nil {
		t.Error("a cleared error must not be sent")
	}
	delivery, err := w.service.SendAppErrors(ctx, w.root, one, []string{got.Errors[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(delivery.Prompt, "npm run dev") || !strings.Contains(delivery.Prompt, "second problem") || strings.Contains(delivery.Prompt, "first problem") {
		t.Errorf("prompt = %q", delivery.Prompt)
	}
	if delivery.Sent {
		t.Error("without an agent terminal nothing is sent")
	}
}
