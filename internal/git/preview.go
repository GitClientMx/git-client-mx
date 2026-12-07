package git

import (
	"context"
	"fmt"
	"strings"
)

// De bouwstenen voor de voorvertoning van een actie (zie services.OperationService.Preview). Ze
// raken geen ref, index, werkmap of reflog: merge-tree en commit-tree schrijven alleen losse
// objecten, die aan niets hangen en die git gc later opruimt.

// PreviewCommit is een commit zoals de voorvertoning hem nodig heeft.
type PreviewCommit struct {
	Hash    string
	Parents []string
	Tree    string
	Subject string
}

// PreviewCommits geeft de commits van de revisie-argumenten (zoals head en "^onto"), de oudste
// eerst. De aanroeper geeft alleen volledige hashes en eigen opties door.
func (r *Runner) PreviewCommits(ctx context.Context, root string, revisions ...string) ([]PreviewCommit, error) {
	args := append([]string{"log", "--reverse", "--topo-order", "--format=%H%x09%P%x09%T%x09%s"}, revisions...)
	out, err := r.Read(ctx, root, append(args, "--")...)
	if err != nil {
		return nil, err
	}

	var commits []PreviewCommit
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 {
			continue
		}
		commits = append(commits, PreviewCommit{Hash: fields[0], Parents: strings.Fields(fields[1]), Tree: fields[2], Subject: fields[3]})
	}

	return commits, nil
}

// MergeTrees voegt ours en theirs in gedachten samen. Met base (een commit) is dat de stap van een
// cherry-pick of rebase: wat theirs tegenover base veranderde, bovenop ours. Zonder base zoekt git
// de merge-base zelf, zoals bij een merge. Zonder conflict is tree het resultaat.
func (r *Runner) MergeTrees(ctx context.Context, root, base, ours, theirs string) (tree string, conflicts []string, err error) {
	if !FullHash(ours) || !FullHash(theirs) || (base != "" && !FullHash(base)) {
		return "", nil, ErrInvalidRevision
	}
	if base == "" {
		return r.mergeTree(ctx, root, ours, theirs)
	}

	return r.mergeTree(ctx, root, ours, theirs, "--merge-base="+base)
}

// previewIdentity is de auteur van de losse commits van een voorvertoning: zo werkt die ook zonder
// user.name, en geeft dezelfde stap steeds hetzelfde object.
var previewIdentity = []string{
	"GIT_AUTHOR_NAME=preview", "GIT_AUTHOR_EMAIL=preview@invalid", "GIT_AUTHOR_DATE=@0 +0000",
	"GIT_COMMITTER_NAME=preview", "GIT_COMMITTER_EMAIL=preview@invalid", "GIT_COMMITTER_DATE=@0 +0000",
}

// PreviewTip maakt een losse commit van tree op parent, om de volgende stap op te kunnen bouwen.
func (r *Runner) PreviewTip(ctx context.Context, root, tree, parent string) (string, error) {
	if !FullHash(tree) || !FullHash(parent) {
		return "", ErrInvalidRevision
	}

	out, err := r.runEnv(ctx, root, false, nil, []string{"commit-tree", "--no-gpg-sign", "-p", parent, "-m", "preview", tree}, previewIdentity)
	if err != nil {
		return "", err
	}
	hash := strings.TrimSpace(string(out))
	if !FullHash(hash) {
		return "", fmt.Errorf("git commit-tree: unexpected output %q", hash)
	}

	return hash, nil
}

// ConfigValue geeft de waarde van key zoals git hem nu ziet, of leeg als hij niet gezet is.
func (r *Runner) ConfigValue(ctx context.Context, root, key string) (string, error) {
	out, err := r.Read(ctx, root, "config", "-z", "--get", key)
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSuffix(string(out), "\x00"), nil
}
