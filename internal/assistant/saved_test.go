package assistant

import (
	"strings"
	"testing"

	"git-client-mx/internal/chatlog"
)

func TestConversationIsSaved(t *testing.T) {
	h := newHarness(t,
		toolReply("t1", "git", map[string]any{"args": []string{"log", "--oneline"}}),
		textReply("Er is niets aan de hand."),
	)
	saved := chatlog.NewConversations(t.TempDir())
	h.manager.options.Record = func(id, root string, create bool, entries []chatlog.Entry) {
		if err := saved.Append(id, root, create, entries...); err != nil {
			t.Error(err)
		}
	}

	id := h.manager.Start(h.dir, Trouble{})
	if err := h.manager.Ask(id, "Wat is er met ghp_Zk3J9qLm2Xv8Rt5Yb1Nc7Wd4Hf6Sg0Pa?"); err != nil {
		t.Fatal(err)
	}
	h.next(t, EventDone)

	conversation, err := saved.Get(id)
	if err != nil {
		t.Fatal(err)
	}

	var kinds []string
	for _, entry := range conversation.Entries {
		kinds = append(kinds, entry.Kind)
		if strings.Contains(entry.Text, "ghp_Zk3J") {
			t.Errorf("secret saved: %q", entry.Text)
		}
	}
	if got := strings.Join(kinds, " "); got != "question command answer" {
		t.Errorf("kinds = %q", got)
	}
	if conversation.Repository != h.dir {
		t.Errorf("repository = %q", conversation.Repository)
	}
}
