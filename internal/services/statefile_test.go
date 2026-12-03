package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadJSONStateSetsAnUnreadableFileAside(t *testing.T) {
	t.Parallel()

	type state struct {
		Names []string `json:"names"`
		Count int      `json:"count"`
	}
	empty := func() state { return state{Names: []string{}} }
	path := filepath.Join(t.TempDir(), "sub", "state.json")

	if got, err := readJSONState(path, empty); err != nil || got.Count != 0 || got.Names == nil {
		t.Fatalf("a missing file = %+v, %v", got, err)
	}
	if err := writeJSONState(path, state{Names: []string{"a"}, Count: 1}); err != nil {
		t.Fatal(err)
	}
	if got, err := readJSONState(path, empty); err != nil || got.Count != 1 || len(got.Names) != 1 {
		t.Fatalf("after writing = %+v, %v", got, err)
	}

	// Het eerste veld is leesbaar, het tweede niet: wat half gelezen is, telt niet.
	broken := []byte(`{"names":["a"],"count":"veel"}`)
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := readJSONState(path, empty); err != nil || got.Count != 0 || len(got.Names) != 0 {
		t.Fatalf("an unreadable file = %+v, %v, want the empty state", got, err)
	}

	aside, err := filepath.Glob(path + ".corrupt-*")
	if err != nil || len(aside) != 1 {
		t.Fatalf("set aside: %v, %v", aside, err)
	}
	if kept, err := os.ReadFile(aside[0]); err != nil || string(kept) != string(broken) {
		t.Errorf("the old content is gone: %q, %v", kept, err)
	}
}
