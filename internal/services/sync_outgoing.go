package services

import (
	"context"
	"errors"
	"slices"
	"sort"
	"time"

	"git-client-mx/internal/git"
)

// Wat er met een push meegaat (canvas D16): de commits die de branch voor loopt op zijn upstream, wat ze veranderen,
// en of het veilig is om te pushen. En pushen tot een gekozen commit, zodat de rest nog even blijft.

// maxOutgoingCommits is het grootste aantal commits dat Outgoing noemt.
const maxOutgoingCommits = 200

// OutgoingCommit is een commit die met de push meegaat.
type OutgoingCommit struct {
	Hash       string    `json:"hash"`
	Parents    []string  `json:"parents"`
	Subject    string    `json:"subject"`
	AuthorName string    `json:"authorName"`
	When       time.Time `json:"when"`
	// Added, Deleted en Files tellen wat de commit veranderde; een merge tegen zijn eerste ouder.
	Added   int  `json:"added"`
	Deleted int  `json:"deleted"`
	Files   int  `json:"files"`
	Signed  bool `json:"signed"`
	// Agent is waar als een agent de commit schreef: hij heeft de vraag of de herkomst van een agent.
	Agent bool `json:"agent"`
}

// OutgoingFile is een bestand dat de push verandert, met de regels erbij en eraf.
type OutgoingFile struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary"`
}

// Outgoing is wat er met een push van de huidige branch meegaat.
type Outgoing struct {
	Branch string `json:"branch"`
	// Upstream is de upstream, zoals "origin/main"; leeg als de branch er geen heeft (dan publiceert Push hem).
	Upstream string `json:"upstream"`
	Remote   string `json:"remote"`
	// Base is het afsplitspunt met de upstream (volledige hash); leeg zonder upstream of commits.
	Base string `json:"base"`
	// Behind is hoeveel commits de upstream heeft die de branch niet heeft; bij meer dan nul weigert de remote de push.
	Behind int `json:"behind"`
	// Commits zijn de commits die meegaan, de nieuwste eerst; Truncated als het er meer dan maxOutgoingCommits zijn.
	Commits   []OutgoingCommit `json:"commits"`
	Truncated bool             `json:"truncated"`
	// Files zijn de bestanden die de push verandert, op pad; Added en Deleted de sommen.
	Files   []OutgoingFile `json:"files"`
	Added   int            `json:"added"`
	Deleted int            `json:"deleted"`
	// Secrets zijn wat op een sleutel of token lijkt in de regels die erbij komen, ook als alleen een commit onderweg ze had.
	Secrets []SecretFinding `json:"secrets"`
	// SecretsPartial is waar als niet elke commit apart op geheimen is nagelopen (zie SecretScan.Partial).
	SecretsPartial bool `json:"secretsPartial"`
}

// Outgoing zegt wat er met een push van de huidige branch meegaat. Zonder upstream zijn de lijsten leeg.
func (s *SyncService) Outgoing(ctx context.Context, root string) (Outgoing, error) {
	if err := s.workspace.require(root); err != nil {
		return Outgoing{}, err
	}

	runner := s.workspace.git
	result := Outgoing{Commits: []OutgoingCommit{}, Files: []OutgoingFile{}, Secrets: []SecretFinding{}}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return Outgoing{}, toError(err)
	}
	if head.Detached {
		return Outgoing{}, toError(git.ErrDetached)
	}
	result.Branch = head.Branch

	upstream, remote, err := runner.Upstream(ctx, root)
	switch {
	case errors.Is(err, git.ErrNoUpstream):
		return result, nil
	case err != nil:
		return Outgoing{}, toError(err)
	}
	result.Upstream = upstream
	result.Remote = remote

	if head.Commit == "" {
		return result, nil
	}
	upstreamHash, err := runner.ResolveCommit(ctx, root, upstream)
	if err != nil {
		return Outgoing{}, toError(err)
	}
	if _, result.Behind, err = runner.AheadBehind(ctx, root, upstream); err != nil {
		return Outgoing{}, toError(err)
	}

	if err := s.outgoingCommits(ctx, root, upstreamHash, head.Commit, &result); err != nil {
		return Outgoing{}, err
	}
	if len(result.Commits) == 0 {
		return result, nil
	}

	// Wat er landt: de wijzigingen sinds het afsplitspunt, niet wat de upstream intussen zelf kreeg.
	base, err := runner.MergeBase(ctx, root, upstreamHash, head.Commit)
	if err != nil {
		return Outgoing{}, toError(err)
	}
	result.Base = base
	if err := s.outgoingFiles(ctx, root, base, head.Commit, &result); err != nil {
		return Outgoing{}, err
	}

	// Vanaf de upstream, niet vanaf base: alleen de commits die echt meegaan.
	matches, partial, err := rangeMatches(ctx, runner, root, upstreamHash, head.Commit, maxSecretCommits)
	if err != nil {
		return Outgoing{}, err
	}
	result.Secrets = presentSecrets(matches, nil).Findings
	result.SecretsPartial = partial

	return result, nil
}

func (s *SyncService) outgoingCommits(ctx context.Context, root, upstream, head string, result *Outgoing) error {
	runner := s.workspace.git

	entries, err := runner.OutgoingLog(s.workspace.signingContext(ctx, root), root, upstream, head, maxOutgoingCommits+1)
	if err != nil {
		return toError(err)
	}
	if len(entries) > maxOutgoingCommits {
		entries = entries[:maxOutgoingCommits]
		result.Truncated = true
	}

	hashes := make([]string, 0, len(entries))
	for _, entry := range entries {
		hashes = append(hashes, entry.Hash)
	}
	// Zonder notes is er geen agent te zien; dat is geen reden om te falen.
	intents, _ := runner.Notes(ctx, root, git.IntentNotes, hashes)
	origins, _ := runner.Notes(ctx, root, git.ProvenanceNotes, hashes)

	for _, entry := range entries {
		result.Commits = append(result.Commits, OutgoingCommit{
			Hash:       entry.Hash,
			Parents:    entry.Parents,
			Subject:    entry.Subject,
			AuthorName: entry.AuthorName,
			When:       entry.When,
			Added:      entry.Added,
			Deleted:    entry.Deleted,
			Files:      entry.Files,
			Signed:     entry.Signed,
			Agent:      intents[entry.Hash] != "" || origins[entry.Hash] != "",
		})
	}

	return nil
}

func (s *SyncService) outgoingFiles(ctx context.Context, root, base, head string, result *Outgoing) error {
	stat, files, err := s.workspace.git.TreeFileStats(ctx, root, base, head)
	if err != nil {
		return toError(err)
	}

	result.Added = stat.Added
	result.Deleted = stat.Deleted
	for path, line := range files {
		result.Files = append(result.Files, OutgoingFile{Path: path, Added: line.Added, Deleted: line.Deleted, Binary: line.Binary})
	}
	sort.Slice(result.Files, func(i, j int) bool { return result.Files[i].Path < result.Files[j].Path })

	return nil
}

// PushUpTo pusht de huidige branch tot en met commit hash naar zijn upstream; de commits erna blijven hier. hash moet
// een van de commits zijn die met een gewone push mee zouden gaan.
func (s *SyncService) PushUpTo(ctx context.Context, root, hash string) error {
	if !git.FullHash(hash) {
		return invalidArgument("not a full commit hash")
	}

	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	upstream, remote, err := runner.Upstream(ctx, root)
	if err != nil {
		return toError(err)
	}
	target, err := runner.UpstreamRef(ctx, root)
	if err != nil {
		return toError(err)
	}
	upstreamHash, err := runner.ResolveCommit(ctx, root, upstream)
	if err != nil {
		return toError(err)
	}

	after, err := runner.IsAncestor(ctx, root, upstreamHash, hash)
	if err != nil {
		return toError(err)
	}
	within, err := runner.IsAncestor(ctx, root, hash, "HEAD")
	if err != nil {
		return toError(err)
	}
	if !after || !within || hash == upstreamHash {
		return invalidArgument("that commit is not one of the commits to push")
	}

	return toError(runner.PushRevision(ctx, root, remote, hash, target, s.progress(root, SyncPush)))
}

// PushTo pusht de huidige branch naar een branch met dezelfde naam op remote, zonder de upstream te veranderen: om
// dezelfde commits ook op een tweede remote te zetten.
func (s *SyncService) PushTo(ctx context.Context, root, remote string) error {
	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	runner := s.workspace.git
	remotes, err := runner.Remotes(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !slices.Contains(remotes, remote) {
		return invalidArgument("unknown remote: " + remote)
	}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return toError(err)
	}
	if head.Detached {
		return toError(git.ErrDetached)
	}
	if head.Commit == "" {
		return invalidArgument("the branch has no commits yet")
	}

	return toError(runner.PushRevision(ctx, root, remote, head.Commit, "refs/heads/"+head.Branch, s.progress(root, SyncPush)))
}
