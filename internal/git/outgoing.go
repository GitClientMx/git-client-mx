package git

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"time"
)

// OutgoingEntry is een commit die met een push meegaat, met wat hij veranderde.
type OutgoingEntry struct {
	Hash       string
	Parents    []string
	Subject    string
	AuthorName string
	When       time.Time
	// Signed is waar als de commit een handtekening heeft (goed of niet te controleren).
	Signed bool
	// Added, Deleted en Files tellen wat de commit veranderde; een merge telt tegen zijn eerste ouder.
	Added   int
	Deleted int
	Files   int
}

// OutgoingLog geeft de commits in upstream..head, de nieuwste eerst, hoogstens limit, met per commit de regels
// erbij en eraf. upstream en head zijn volledige hashes.
func (r *Runner) OutgoingLog(ctx context.Context, root, upstream, head string, limit int) ([]OutgoingEntry, error) {
	if !ValidHash(upstream) || !ValidHash(head) {
		return nil, ErrInvalidRevision
	}

	args := append(signingArgs(ctx), "log", "-n", strconv.Itoa(limit),
		"--format=%x1e%H%x00%P%x00%s%x00%an%x00%at%x00%G?%x00",
		"--numstat", "--diff-merges=first-parent", "--no-renames", "--end-of-options", upstream+".."+head, "--")
	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	var entries []OutgoingEntry
	for _, record := range bytes.Split(out, []byte{0x1e}) {
		if entry, ok := parseOutgoing(string(record)); ok {
			entries = append(entries, entry)
		}
	}

	return entries, nil
}

// parseOutgoing leest "<hash>\0<ouders>\0<onderwerp>\0<auteur>\0<tijd>\0<handtekening>\0" en daarna de regels van --numstat.
func parseOutgoing(record string) (OutgoingEntry, bool) {
	fields := strings.SplitN(record, "\x00", 7)
	if len(fields) < 7 || !ValidHash(fields[0]) {
		return OutgoingEntry{}, false
	}

	seconds, _ := strconv.ParseInt(fields[4], 10, 64)
	entry := OutgoingEntry{
		Hash:       fields[0],
		Parents:    strings.Fields(fields[1]),
		Subject:    fields[2],
		AuthorName: fields[3],
		When:       time.Unix(seconds, 0).UTC(),
		Signed:     fields[5] != "N" && fields[5] != "",
	}

	for _, line := range strings.Split(fields[6], "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), "\t", 3)
		if len(parts) < 3 {
			continue
		}
		entry.Files++
		added, errAdded := strconv.Atoi(parts[0])
		deleted, errDeleted := strconv.Atoi(parts[1])
		if errAdded == nil && errDeleted == nil {
			entry.Added += added
			entry.Deleted += deleted
		}
	}

	return entry, true
}

// UpstreamRef geeft de ref op de remote waar de huidige branch naartoe gaat (branch.<naam>.merge), zoals "refs/heads/main".
func (r *Runner) UpstreamRef(ctx context.Context, root string) (string, error) {
	branch, err := r.currentBranch(ctx, root)
	if err != nil {
		return "", err
	}

	out, err := r.Read(ctx, root, "config", "--get", "branch."+branch+".merge")
	if err != nil {
		return "", ErrNoUpstream
	}

	ref := strings.TrimSpace(string(out))
	if !strings.HasPrefix(ref, "refs/heads/") {
		return "", ErrNoUpstream
	}

	return ref, nil
}

// PushRevision pusht commit hash naar ref target op remote, zonder te forceren: zo gaat een deel van de commits mee.
// Staat er op de remote iets dat niet in hash zit, dan geeft het ErrPushRejected.
func (r *Runner) PushRevision(ctx context.Context, root, remote, hash, target string, onProgress func(Progress)) error {
	if remote == "" || strings.HasPrefix(remote, "-") || !ValidHash(hash) || !strings.HasPrefix(target, "refs/heads/") {
		return ErrInvalidRevision
	}

	out, err := r.RunProgress(ctx, root, onProgress, "push", "--progress", "--porcelain", "--end-of-options", remote, hash+":"+target)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "!\t") {
			return ErrPushRejected
		}
	}

	return err
}
