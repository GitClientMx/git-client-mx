package chatlog

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

const token = "ghp_Zk3J9qLm2Xv8Rt5Yb1Nc7Wd4Hf6Sg0Pa"

func TestScrub(t *testing.T) {
	for _, text := range []string{
		"gebruik " + token + " hiervoor",
		"export API_TOKEN=q8Zr2mK9vLx4Tn7bWc3y",
		`config { "client_secret": "q8Zr2mK9vLx4Tn7bWc3y" }`,
		"git clone https://jan:q8Zr2mK9vLx4Tn7bWc3y@example.org/x.git",
	} {
		if got := Scrub(text); strings.Contains(got, token) || strings.Contains(got, "q8Zr2mK9") {
			t.Errorf("Scrub(%q) = %q", text, got)
		}
	}
}

func TestConversations(t *testing.T) {
	store := NewConversations(t.TempDir())

	add := func(id string, create bool, entries ...Entry) {
		t.Helper()
		if err := store.Append(id, "/repo", create, entries...); err != nil {
			t.Fatal(err)
		}
	}
	add("a", true, Entry{Kind: "question", Text: "Waarom faalt de merge?"})
	add("a", false, Entry{Kind: "answer", Text: "Er staat een CONFLICT in main.go met " + token})
	add("b", true, Entry{Kind: "question", Text: "Iets anders"})
	add("weg", false, Entry{Kind: "answer", Text: "niet bewaard"})
	add("../buiten", true, Entry{Kind: "question", Text: "niet bewaard"})

	all, err := store.Search("")
	if err != nil || len(all) != 2 {
		t.Fatalf("all = %+v, %v", all, err)
	}

	found, err := store.Search("conflict")
	if err != nil || len(found) != 1 || found[0].ID != "a" || found[0].Title != "Waarom faalt de merge?" {
		t.Fatalf("found = %+v, %v", found, err)
	}
	if !strings.Contains(found[0].Snippet, "CONFLICT") || strings.Contains(found[0].Snippet, token) {
		t.Errorf("snippet = %q", found[0].Snippet)
	}

	if err := store.Delete("a"); err != nil {
		t.Fatal(err)
	}
	add("a", false, Entry{Kind: "answer", Text: "komt niet terug"})
	if _, err := store.Get("a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted conversation is back: %v", err)
	}

	if err := store.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	if all, err := store.Search(""); err != nil || len(all) != 0 {
		t.Errorf("left: %+v, %v", all, err)
	}
}

func TestConversationsAreBounded(t *testing.T) {
	store := NewConversations(t.TempDir())

	for i := range 30 {
		text := fmt.Sprintf("%d %s", i, strings.Repeat("woord ", 4000))
		if err := store.Append("groot", "/repo", true, Entry{Kind: "question", Text: text}); err != nil {
			t.Fatal(err)
		}
	}

	conversation, err := store.Get("groot")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(conversation.Entries); n >= 30 || !strings.HasPrefix(conversation.Entries[n-1].Text, "29 ") {
		t.Errorf("entries = %d", n)
	}

	for i := range maxConversations + 5 {
		if err := store.Append(fmt.Sprintf("c%d", i), "/repo", true, Entry{Kind: "question", Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if all, err := store.Search(""); err != nil || len(all) > maxConversations {
		t.Errorf("kept %d conversations, %v", len(all), err)
	}
}
