package git

import (
	"context"
	"strings"
	"time"
)

// CommitDays telt per dag de commits zonder merges van de auteur met email, op alle branches, remote branches en tags vanaf
// since. De sleutel is de datum van de auteur in zijn eigen tijdzone, zoals "2026-11-30". Zonder email telt iedereen. Andere
// refs, zoals de snapshots van de app en stashes, tellen niet mee: dat is geen werk dat je deed.
func (r *Runner) CommitDays(ctx context.Context, root, email string, since time.Time) (map[string]int, error) {
	args := []string{"log", "--branches", "--remotes", "--tags", "--no-merges", "--since=" + since.Format("2006-01-02"), "--format=%ad", "--date=short"}
	if email != "" {
		// Letterlijk, met de haken eromheen: "a@b.nl" telt niet voor "ja@b.nl".
		args = append(args, "--fixed-strings", "--author=<"+email+">")
	}

	out, err := r.Read(ctx, root, args...)
	// Een repository zonder commits heeft niets te tellen.
	if isExit(err, 128) {
		return map[string]int{}, nil
	}
	if err != nil {
		return nil, err
	}

	days := make(map[string]int)
	for _, line := range strings.Split(string(out), "\n") {
		if day := strings.TrimSpace(line); day != "" {
			days[day]++
		}
	}

	return days, nil
}
