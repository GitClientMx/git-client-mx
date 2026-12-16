package services

import (
	"slices"
	"testing"
	"time"

	"git-client-mx/internal/git"
)

func TestNewestFirstKeepsReflogOrderWhenTheClockStepsBack(t *testing.T) {
	t.Parallel()

	at := func(second int) time.Time { return time.Date(2026, 12, 16, 22, 56, second, 0, time.UTC) }
	entries := []git.SnapshotEntry{
		// Ref a zoals git hem geeft, de nieuwste eerst; de klok sprong tussen b2 en a1 een seconde terug.
		{Ref: "a", Hash: "a2", Time: at(28)},
		{Ref: "a", Hash: "a1", Time: at(29)},
		{Ref: "b", Hash: "b2", Time: at(30)},
		{Ref: "b", Hash: "b1", Time: at(10)},
	}

	var hashes []string
	for _, entry := range newestFirst(entries) {
		hashes = append(hashes, entry.Hash)
	}
	if want := []string{"b2", "a2", "a1", "b1"}; !slices.Equal(hashes, want) {
		t.Errorf("volgorde = %v, wil %v", hashes, want)
	}
	if entries[1].Time != at(29) {
		t.Error("newestFirst hoort de tijd van een snapshot niet te veranderen")
	}
}
