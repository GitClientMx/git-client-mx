package assistant

import (
	"fmt"
	"strings"
	"testing"
)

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
