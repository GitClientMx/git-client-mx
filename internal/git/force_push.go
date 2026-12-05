package git

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Force push na een rebase of amend, met een lease op een uitdrukkelijk genoemde hash. Een kale
// --force-with-lease vergelijkt met de remote-tracking ref, en die verzet vanzelf ophalen zonder dat de
// gebruiker iets zag.

// ErrLeaseStale betekent dat de branch op de remote niet meer op de verwachte commit staat; er is niets gepusht.
var ErrLeaseStale = errors.New("git: the remote branch moved")

// DroppedCommit is een commit van de remote branch die na een force push niet meer op die branch staat.
type DroppedCommit struct {
	Hash       string
	AuthorName string
	When       time.Time
	Subject    string
	// Rewritten is waar als de branch die gepusht wordt een commit met dezelfde wijziging heeft (patch-id).
	Rewritten bool
}

// DroppedCommits geeft de commits in remote die niet in head zitten, de nieuwste eerst, hoogstens limit. remote en
// head zijn volledige hashes.
func (r *Runner) DroppedCommits(ctx context.Context, root, remote, head string, limit int) ([]DroppedCommit, error) {
	if !FullHash(remote) || !FullHash(head) {
		return nil, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "log", "-n", strconv.Itoa(limit), "--cherry-mark", "--left-only",
		"--format=%m%x00%H%x00%an%x00%at%x00%s%x1e", "--end-of-options", remote+"..."+head, "--")
	if err != nil {
		return nil, err
	}

	commits := []DroppedCommit{}
	for _, record := range strings.Split(string(out), "\x1e") {
		fields := strings.SplitN(strings.TrimLeft(record, "\n"), "\x00", 5)
		if len(fields) < 5 {
			continue
		}
		seconds, _ := strconv.ParseInt(fields[3], 10, 64)
		commits = append(commits, DroppedCommit{
			Hash:       fields[1],
			AuthorName: fields[2],
			When:       time.Unix(seconds, 0).UTC(),
			Subject:    fields[4],
			Rewritten:  fields[0] == "=",
		})
	}

	return commits, nil
}

// PushTarget geeft de remote branch waar een gewone push van de huidige branch heen gaat, zoals "origin/main"; leeg
// als git er geen kan noemen (zoals bij push.default=simple met een upstream onder een andere naam).
func (r *Runner) PushTarget(ctx context.Context, root string) string {
	out, err := r.Read(ctx, root, "rev-parse", "--abbrev-ref", "@{push}")
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(out))
}

// IsRemoteDefaultBranch zegt of ref (zoals "refs/heads/main") de standaardbranch van remote is: volgens
// refs/remotes/<remote>/HEAD, en anders als hij main of master heet.
func (r *Runner) IsRemoteDefaultBranch(ctx context.Context, root, remote, ref string) bool {
	name := strings.TrimPrefix(ref, "refs/heads/")

	out, err := r.Read(ctx, root, "symbolic-ref", "--quiet", "refs/remotes/"+remote+"/HEAD")
	if err != nil {
		return slices.Contains([]string{"main", "master"}, name)
	}

	return strings.TrimSpace(string(out)) == "refs/remotes/"+remote+"/"+name
}

// ForcePush zet ref target op remote op commit hash, alleen als die ref daar nog op expect staat. Anders is de fout
// ErrLeaseStale. Weigert de server om een andere reden (een beschermde branch, een hook), dan is het de fout van git,
// met zijn melding.
func (r *Runner) ForcePush(ctx context.Context, root, remote, hash, target, expect string, onProgress func(Progress)) error {
	if remote == "" || strings.HasPrefix(remote, "-") || !FullHash(hash) || !FullHash(expect) || !strings.HasPrefix(target, "refs/heads/") {
		return ErrInvalidRevision
	}

	out, err := r.RunProgress(ctx, root, onProgress, "push", "--progress", "--porcelain",
		"--force-with-lease="+target+":"+expect, "--end-of-options", remote, hash+":"+target)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "!\t") && strings.Contains(line, "(stale info)") {
			return ErrLeaseStale
		}
	}

	return err
}
