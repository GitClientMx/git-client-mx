package git

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// De reflog: waar HEAD en elke lokale branch de laatste tijd stonden, ook na een commando in de
// terminal. Hij houdt commits vindbaar die op geen branch of tag meer staan, zoals na een
// `reset --hard` of het verwijderen van een branch.

// ReflogEntry is één regel uit de reflog van HEAD of van een lokale branch.
type ReflogEntry struct {
	// Ref is "HEAD" of de volledige naam van een lokale branch ("refs/heads/main"), of de HEAD van
	// een andere worktree ("worktrees/agent-1/HEAD").
	Ref string
	// Hash is de commit waar de ref na deze stap stond.
	Hash string
	// Time is wanneer de ref verschoof (niet wanneer de commit gemaakt is).
	Time time.Time
	// Action is wat git deed, het deel voor de eerste ": " van het reflog-bericht: "commit",
	// "commit (amend)", "reset", "checkout", "merge feature", "rebase (finish)", … Message is de
	// rest, zoals "moving to HEAD~1". Een bericht zonder ": " staat helemaal in Action.
	Action  string
	Message string
	// Subject is het onderwerp van de commit.
	Subject string
}

// Velden gescheiden door NUL, regels door RS (0x1e). Met --date=unix geeft %gD de tijd van de
// stap in de selector ("HEAD@{1700000000}") in plaats van het volgnummer; een eigen placeholder
// voor die tijd heeft git niet.
const reflogFormat = "%H%x00%gD%x00%gs%x00%s%x1e"

// Reflog geeft de regels uit de reflog van HEAD en van elke lokale branch die na since vallen,
// per ref de nieuwste eerst. Een ref zonder reflog levert niets op; een HEAD zonder commits ook
// niet.
func (r *Runner) Reflog(ctx context.Context, root string, since time.Time) ([]ReflogEntry, error) {
	refs, err := r.reflogRefs(ctx, root)
	if err != nil || len(refs) == 0 {
		return nil, err
	}

	// De refs via stdin: geen grens aan het aantal branches, en elke regel is een revisie, nooit
	// een optie. --since kijkt bij -g naar de tijd van de stap, niet naar die van de commit, en
	// slaat oudere regels over (ook in git 2.40 en 2.43 nagemeten).
	input := []byte(strings.Join(refs, "\n") + "\n")
	out, err := r.run(ctx, root, true, input, []string{
		"log", "--walk-reflogs", "--date=unix", "--since=" + strconv.FormatInt(since.Unix(), 10), "--format=" + reflogFormat, "--stdin",
	})
	if err != nil {
		return nil, err
	}

	return parseReflog(out)
}

// reflogRefs zijn HEAD (als die een commit heeft) en de lokale branches, met volledige naam.
func (r *Runner) reflogRefs(ctx context.Context, root string) ([]string, error) {
	born, err := r.hasHead(ctx, root)
	if err != nil {
		return nil, err
	}

	var refs []string
	if born {
		refs = append(refs, "HEAD")
	}

	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname)", "refs/heads")
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); strings.HasPrefix(name, "refs/heads/") {
			refs = append(refs, name)
		}
	}

	// De HEAD van elke andere gekoppelde worktree: een agent commit daar, en ruimt de app zijn
	// branch op, dan staan zijn commits alleen nog in die reflog.
	others, err := r.otherWorktreeHeads(ctx, root)
	if err != nil {
		return nil, err
	}

	return append(refs, others...), nil
}

// WorktreeHeadPrefix en WorktreeHeadSuffix omringen de naam van de beheermap van een worktree in
// de ref van zijn HEAD, gezien vanuit een andere worktree ("worktrees/agent-1/HEAD").
const (
	WorktreeHeadPrefix = "worktrees/"
	WorktreeHeadSuffix = "/HEAD"
)

// otherWorktreeHeads zijn de refs van de HEAD van elke andere gekoppelde worktree, ook van een die
// op schijf weg is maar die git nog niet opruimde. Een worktree zonder reflog levert niets op, en
// de HEAD van de eigen worktree is gewoon "HEAD".
func (r *Runner) otherWorktreeHeads(ctx context.Context, root string) ([]string, error) {
	gitDir, commonDir, err := r.GitDirs(ctx, root)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(filepath.Join(commonDir, "worktrees"))
	if err != nil {
		// Een repository zonder gekoppelde worktrees heeft de map niet.
		return nil, nil //nolint:nilerr
	}

	var refs []string
	for _, entry := range entries {
		dir := filepath.Join(commonDir, "worktrees", entry.Name())
		if !entry.IsDir() || sameDir(dir, gitDir) {
			continue
		}

		// Een naam met een spatie of een streepje vooraan kan git niet als revisie lezen; de
		// beheermap heet naar de worktree, dus dat kan voorkomen.
		if strings.HasPrefix(entry.Name(), "-") || strings.ContainsAny(entry.Name(), " \t\r\n@{}~^:?*[\\") {
			continue
		}

		if _, err := os.Stat(filepath.Join(dir, "logs", "HEAD")); err == nil {
			refs = append(refs, WorktreeHeadPrefix+entry.Name()+WorktreeHeadSuffix)
		}
	}

	return refs, nil
}

// sameDir is waar als twee paden dezelfde map zijn, ook als ze anders gespeld zijn (hoofdletters,
// korte namen op Windows).
func sameDir(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// parseReflog leest records van reflogFormat.
func parseReflog(out []byte) ([]ReflogEntry, error) {
	var entries []ReflogEntry

	for _, record := range records(out) {
		fields := strings.Split(record, "\x00")
		if len(fields) != 4 {
			return nil, fmt.Errorf("git log -g: unexpected record %q", record)
		}

		ref, when, ok := parseSelector(fields[1])
		if !ok || !ValidHash(fields[0]) {
			return nil, fmt.Errorf("git log -g: unexpected record %q", record)
		}

		action, message, _ := strings.Cut(fields[2], ": ")
		entries = append(entries, ReflogEntry{
			Ref:     ref,
			Hash:    fields[0],
			Time:    when,
			Action:  strings.TrimSpace(action),
			Message: strings.TrimSpace(message),
			Subject: fields[3],
		})
	}

	return entries, nil
}

// parseSelector leest "HEAD@{1700000000}" of "refs/heads/main@{1700000000}". Een branchnaam kan
// geen "@{" bevatten, dus de laatste is de goede.
func parseSelector(selector string) (string, time.Time, bool) {
	i := strings.LastIndex(selector, "@{")
	if i <= 0 || !strings.HasSuffix(selector, "}") {
		return "", time.Time{}, false
	}

	when, err := unixTime(selector[i+2 : len(selector)-1])
	if err != nil {
		return "", time.Time{}, false
	}

	return selector[:i], when, true
}

// Unreachable geeft van hashes (volledig, zoals de reflog ze geeft) de commits die op geen enkele
// branch (lokaal of remote) en geen tag staan: die vindt alleen de reflog nog terug. Wat geen
// geldige hash is, telt niet mee.
func (r *Runner) Unreachable(ctx context.Context, root string, hashes []string) (map[string]bool, error) {
	valid := slices.DeleteFunc(slices.Clone(hashes), func(hash string) bool { return !ValidHash(hash) })
	if len(valid) == 0 {
		return map[string]bool{}, nil
	}

	// Alles wat vanaf de hashes bereikbaar is, maar niet vanaf een branch of tag. --stdin staat
	// vóór --not: git leest stdin op die plek, dus de hashes tellen als positief. rev-list geeft
	// ook verloren voorouders; alleen de gevraagde hashes doen ertoe.
	input := []byte(strings.Join(valid, "\n") + "\n")
	out, err := r.run(ctx, root, true, input, []string{"rev-list", "--stdin", "--not", "--branches", "--remotes", "--tags"})
	if err != nil {
		return nil, err
	}

	wanted := make(map[string]bool, len(valid))
	for _, hash := range valid {
		wanted[hash] = true
	}

	lost := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if hash := strings.TrimSpace(line); wanted[hash] {
			lost[hash] = true
		}
	}

	return lost, nil
}
