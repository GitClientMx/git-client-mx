package services

import (
	"context"
	"strconv"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/secretscan"
)

// Een geheim dat de ene commit toevoegt en een latere weghaalt, staat niet in het verschil tussen begin en eind, maar
// gaat bij een push wel mee. Daarom kijkt de scan van commits ook per commit.

// maxSecretCommits is hoeveel commits (de nieuwste) apart gescand worden. Zijn het er meer, dan zegt de uitkomst dat.
const maxSecretCommits = 200

// commitMarker begint de kop van een commit in de uitvoer van git log. Een regel van een diff begint er nooit mee.
const commitMarker = "\x01"

// rangeMatches geeft de vondsten in wat de commits van from..to samen brengen: eerst die in het verschil tussen from en
// to, en daarna wat alleen onderweg in een commit stond, met die commit erbij. Per commit gaat het om hoogstens de
// nieuwste limit; partial zegt dat er oudere zijn die zo niet nagekeken zijn.
func rangeMatches(ctx context.Context, runner *git.Runner, root, from, to string, limit int) (found []secretscan.Match, partial bool, err error) {
	// from...to: vanaf het afsplitspunt, niet wat from intussen zelf kreeg.
	diff, err := runner.Read(ctx, root, "-c", "core.quotepath=false", "diff", "-U0",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/",
		"--end-of-options", from+"..."+to)
	if err != nil {
		return nil, false, toError(err)
	}

	count, err := runner.Read(ctx, root, "rev-list", "--count", "--end-of-options", from+".."+to)
	if err != nil {
		return nil, false, toError(err)
	}
	commits, err := strconv.Atoi(strings.TrimSpace(string(count)))
	if err != nil {
		return nil, false, toError(err)
	}

	// Oudste eerst, zodat een vondst de commit noemt die hem binnenbracht. Een merge telt met wat het oplossen zelf
	// toevoegde (remerge): de commits van de andere kant staan zelf in de reeks, of waren er al.
	log, err := runner.Read(ctx, root, "-c", "core.quotepath=false", "log", "-p", "-U0", "--reverse",
		"--max-count="+strconv.Itoa(limit), "--diff-merges=remerge", "--format=%x01%H", "--no-show-signature",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/",
		"--end-of-options", from+".."+to)
	if err != nil {
		return nil, false, toError(err)
	}

	matches := secretscan.ScanDiff(string(diff))
	seen := map[string]bool{}
	for _, m := range matches {
		seen[sameSecret(m)] = true
	}
	for _, chunk := range strings.Split(string(log), commitMarker) {
		hash, patch, _ := strings.Cut(chunk, "\n")
		for _, m := range secretscan.ScanDiff(patch) {
			if seen[sameSecret(m)] {
				continue
			}
			seen[sameSecret(m)] = true
			m.Commit = strings.TrimSpace(hash)
			matches = append(matches, m)
		}
	}

	return matches, commits > limit, nil
}

// sameSecret kenmerkt een waarde op een plek: het regelnummer en de rest van de regel doen er niet toe.
func sameSecret(m secretscan.Match) string {
	return m.Path + "\x00" + m.Kind + "\x00" + m.Value
}
