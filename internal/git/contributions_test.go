package git

import (
	"context"
	"testing"
	"time"
)

// commitOn maakt een commit van author op een vaste datum.
func commitOn(t *testing.T, dir, file, author, date string) {
	t.Helper()

	write(t, dir, file, file)
	git(t, dir, "add", "--", file)
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "--author="+author, "--date="+date, "-m", "commit "+file)
}

// CommitDays telt per dag alleen de commits van de gegeven auteur; zonder auteur telt iedereen.
func TestCommitDaysCountsTheAuthorPerDay(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	commitOn(t, dir, "a", "Me <me@example.test>", "2026-11-30T10:00:00+01:00")
	commitOn(t, dir, "b", "Me <me@example.test>", "2026-11-30T16:00:00+01:00")
	commitOn(t, dir, "c", "Other <notme@example.test>", "2026-11-30T17:00:00+01:00")
	commitOn(t, dir, "d", "Me <me@example.test>", "2026-12-01T09:00:00+01:00")

	since := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	days, err := NewRunner().CommitDays(context.Background(), dir, "me@example.test", since)
	if err != nil {
		t.Fatal(err)
	}
	if days["2026-11-30"] != 2 || days["2026-12-01"] != 1 || len(days) != 2 {
		t.Errorf("days = %v", days)
	}

	all, err := NewRunner().CommitDays(context.Background(), dir, "", since)
	if err != nil {
		t.Fatal(err)
	}
	if all["2026-11-30"] != 3 {
		t.Errorf("everyone = %v", all)
	}
}

// Een repository zonder commits heeft niets te tellen, en dat is geen fout.
func TestCommitDaysWithoutCommits(t *testing.T) {
	t.Parallel()

	days, err := NewRunner().CommitDays(context.Background(), newRepo(t), "me@example.test", time.Now().AddDate(-1, 0, 0))
	if err != nil || len(days) != 0 {
		t.Errorf("days = %v, err = %v", days, err)
	}
}
