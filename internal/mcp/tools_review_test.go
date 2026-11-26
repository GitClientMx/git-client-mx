package mcp

import (
	"testing"

	"git-client-mx/internal/services"
)

func TestReplyToCommentIsOnlyThereWithReviews(t *testing.T) {
	t.Parallel()

	if NewTools(nil, Services{}).Has("reply_to_comment") {
		t.Error("reply_to_comment without a LocalReviewService")
	}

	tools := NewTools(nil, Services{Reviews: &services.LocalReviewService{}})
	if !tools.Has("reply_to_comment") {
		t.Fatal("reply_to_comment is missing")
	}

	// Geen groep en dus geen bevestiging: het antwoord blijft lokaal naast het gesprek, zoals record_intent.
	for _, item := range tools.tools {
		if item.Name == "reply_to_comment" && (item.group != "" || item.ReadOnly) {
			t.Errorf("reply_to_comment: group %q, read-only %v", item.group, item.ReadOnly)
		}
	}
}
