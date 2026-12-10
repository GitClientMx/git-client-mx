package services

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// coordinated is een worktreeEnv met twee draaiende agents die de app coördineert.
func coordinated(t *testing.T) (w *worktreeEnv, one, two Terminal) {
	t.Helper()

	w = newWorktreeEnv(t)
	CoordinateAgents(w.terminals, w.service)

	start := func(name string) Terminal {
		terminal, _, err := w.terminals.startClaude(w.create(name), name, "")
		if err != nil {
			t.Fatal(err)
		}

		return terminal
	}

	return w, start("one"), start("two")
}

// edit is de hook van de agent in terminal voor of na een bewerking van file in zijn worktree.
func edit(w *worktreeEnv, terminal Terminal, event, file string) hookReply {
	return w.terminals.hookReply(terminal.ID, hookCall{Event: event, File: filepath.Join(terminal.Path, file)})
}

func TestAgentsHearAboutEachOtherWhenTheyTouchTheSameFile(t *testing.T) {
	t.Parallel()

	w, one, two := coordinated(t)

	if reply := edit(w, one, "PreToolUse", "a.txt"); reply != (hookReply{}) {
		t.Fatalf("the first agent in a file hears nothing, got %+v", reply)
	}
	w.writeIn(one.Path, "a.txt", "one\n")

	// De tweede hoort het meteen.
	reply := edit(w, two, "PreToolUse", "a.txt")
	for _, want := range []string{factsPrefix, `"a.txt" is also changed in "one" (not committed yet)`} {
		if !strings.Contains(reply.Context, want) {
			t.Errorf("context of the second agent misses %q: %q", want, reply.Context)
		}
	}

	// De eerste hoort het bij zijn volgende actie, welke dan ook, en maar één keer.
	next := w.terminals.hookReply(one.ID, hookCall{Event: "PostToolUse"})
	if !strings.Contains(next.Context, `"two" has just started changing "a.txt"`) {
		t.Errorf("context of the first agent = %q", next.Context)
	}
	if again := w.terminals.hookReply(one.ID, hookCall{Event: "PostToolUse"}); again != (hookReply{}) {
		t.Errorf("the notice came twice: %+v", again)
	}
	if again := edit(w, two, "PreToolUse", "a.txt"); again != (hookReply{}) {
		t.Errorf("the warning came twice: %+v", again)
	}
}

func TestAClaimCountsBeforeTheFileIsWritten(t *testing.T) {
	t.Parallel()

	w, one, two := coordinated(t)
	edit(w, one, "PreToolUse", "new.txt")

	reply := edit(w, two, "PreToolUse", "new.txt")
	if !strings.Contains(reply.Context, `"one" (about to change it)`) {
		t.Errorf("context = %q", reply.Context)
	}
}

func TestAnEditInsideABoundaryIsPutToTheUser(t *testing.T) {
	t.Parallel()

	w, one, _ := coordinated(t)
	withBoundaries(w, settings.AgentBoundary{Pattern: "a.txt", Reason: "Hands off"})

	reply := edit(w, one, "PreToolUse", "a.txt")
	for _, want := range []string{`"a.txt" is inside a boundary`, `because: "Hands off"`} {
		if !strings.Contains(reply.Ask, want) {
			t.Errorf("reason misses %q: %q", want, reply.Ask)
		}
	}
	// Zolang de bewerking niet doorging, blijft de vraag komen; daarna niet meer.
	if again := edit(w, one, "PreToolUse", "a.txt"); again.Ask == "" {
		t.Error("after a refusal the app must ask again")
	}
	edit(w, one, "PostToolUse", "a.txt")
	if after := edit(w, one, "PreToolUse", "a.txt"); after.Ask != "" {
		t.Errorf("asked again after the user allowed it: %q", after.Ask)
	}
}

func TestAFileOutsideTheWorktreeIsNotCoordinated(t *testing.T) {
	t.Parallel()

	w, one, _ := coordinated(t)
	withBoundaries(w, settings.AgentBoundary{Pattern: "**"})

	outside := filepath.Join(t.TempDir(), "elsewhere.txt")
	if reply := w.terminals.hookReply(one.ID, hookCall{Event: "PreToolUse", File: outside}); reply != (hookReply{}) {
		t.Errorf("reply = %+v", reply)
	}
}

func TestHookReplyIsWhatClaudeCodeReads(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		event string
		reply hookReply
		want  string
	}{
		{"PreToolUse", hookReply{}, `{}`},
		{"PostToolUse", hookReply{Context: "x", Ask: "y"}, `{"hookSpecificOutput":{"additionalContext":"x","hookEventName":"PostToolUse"}}`},
		{"PreToolUse", hookReply{Ask: "y"}, `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"ask","permissionDecisionReason":"y"}}`},
	} {
		data, err := json.Marshal(test.reply.output(test.event))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != test.want {
			t.Errorf("%s %+v = %s, want %s", test.event, test.reply, data, test.want)
		}
	}
}
