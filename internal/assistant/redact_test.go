package assistant

import (
	"fmt"
	"strings"
	"testing"
)

func TestRedactSecrets(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{
			"origin\thttps://jan:ghp_abcdefghijklmnopqrstuvwxyz0123456789@github.com/team/repo.git (fetch)",
			"origin\thttps://jan:<redacted>@github.com/team/repo.git (fetch)",
		},
		{
			"remote.origin.url=https://x-access-token:ghs_geheim123@github.com/team/repo.git",
			"remote.origin.url=https://x-access-token:<redacted>@github.com/team/repo.git",
		},
		{
			"remote.werk.url=https://ghp_abcdefghijklmnopqrstuvwxyz0123456789@github.com/team/repo.git",
			"remote.werk.url=https://<redacted>@github.com/team/repo.git",
		},
		{
			"https://oauth2:glpat-xyz@gitlab.com/team/repo.git",
			"https://oauth2:<redacted>@gitlab.com/team/repo.git",
		},
		{
			"http.https://dev.azure.com/.extraheader=AUTHORIZATION: bearer eyJhbGciOi.payload.sig",
			"http.https://dev.azure.com/.extraheader=<redacted>",
		},
		{
			"AUTHORIZATION: basic eDp5",
			"AUTHORIZATION: basic <redacted>",
		},
		{
			"credential.https://example.invalid.password geheim",
			"credential.https://example.invalid.password <redacted>",
		},
	}
	for _, tt := range tests {
		if got := redactSecrets(tt.in); got != tt.want {
			t.Errorf("redactSecrets(%q)\n = %q\nwant %q", tt.in, got, tt.want)
		}
	}

	// Gewone uitvoer blijft zoals hij is.
	unchanged := strings.Join([]string{
		"origin\tgit@github.com:team/repo.git (fetch)",
		"origin\tssh://git@codeberg.org/team/repo.git (push)",
		"upstream\thttps://jan@github.com/team/repo.git (fetch)",
		"credential.helper=manager",
		"user.email=jan@example.invalid",
		"core.autocrlf=true",
		"commit 0123456789abcdef: fix token refresh in the login code",
	}, "\n")
	if got := redactSecrets(unchanged); got != unchanged {
		t.Errorf("redactSecrets veranderde gewone uitvoer:\n%s", got)
	}
}

func TestTokensInRemotesDoNotReachClaude(t *testing.T) {
	const token = "ghp_abcdefghijklmnopqrstuvwxyz0123456789"

	h := newHarness(t,
		toolReply("t1", "git", map[string]any{"args": []string{"remote", "-v"}, "purpose": "remotes bekijken"}),
		textReply("Klaar."),
	)
	run(t, h.dir, "remote", "add", "origin", "https://jan:"+token+"@github.com/team/repo.git")

	id := h.manager.Start(h.dir, Trouble{Title: "Push mislukt.", Code: "auth_failed", Detail: "fatal: unable to access 'https://jan:" + token + "@github.com/team/repo.git/'"})
	if err := h.manager.Ask(id, "Waarom?"); err != nil {
		t.Fatal(err)
	}

	command := h.next(t, EventCommand).Command
	h.next(t, EventDone)

	result, _ := toolResult(t, h.api.request(t, 1), "t1")
	first := fmt.Sprint(h.api.request(t, 0)["messages"])
	for name, text := range map[string]string{"tool result": result, "first message": first, "command output": command.Output} {
		if strings.Contains(text, token) {
			t.Errorf("%s bevat het token: %s", name, text)
		}
	}
	if !strings.Contains(result, "https://jan:<redacted>@github.com/team/repo.git") {
		t.Errorf("tool result = %q", result)
	}
}
