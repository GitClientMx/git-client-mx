package services

import (
	"context"
	"errors"
	"time"

	"git-client-mx/internal/git"
)

// maxDroppedCommits is het grootste aantal commits dat ForcePushPlan noemt.
const maxDroppedCommits = 200

// ForcePushCommit is een commit die door een force push van de remote branch verdwijnt.
type ForcePushCommit struct {
	Hash       string    `json:"hash"`
	Subject    string    `json:"subject"`
	AuthorName string    `json:"authorName"`
	When       time.Time `json:"when"`
	// Rewritten is waar als de lokale branch een commit met dezelfde wijziging heeft.
	Rewritten bool `json:"rewritten"`
}

// ForcePushPlan is wat een force push van de huidige branch zou doen, na het ophalen van de remote.
type ForcePushPlan struct {
	Branch   string `json:"branch"`
	Upstream string `json:"upstream"`
	// Head is de commit die gepusht wordt en Expect de commit waar de remote branch nu op staat; ForcePush krijgt ze
	// allebei terug.
	Head   string `json:"head"`
	Expect string `json:"expect"`
	// Ahead is het aantal commits dat erbij komt.
	Ahead int `json:"ahead"`
	// Dropped zijn de commits die van de remote branch verdwijnen, de nieuwste eerst; leeg als een gewone push genoeg is.
	Dropped   []ForcePushCommit `json:"dropped"`
	Truncated bool              `json:"truncated"`
	// DefaultBranch is waar als het de standaardbranch van de remote is.
	DefaultBranch bool `json:"defaultBranch"`
}

// forceTarget is waar een force push van de huidige branch heen gaat.
type forceTarget struct {
	branch, upstream, remote, ref, head string
}

// ForcePushPlan haalt de remote van de upstream op en zegt wat een force push zou weggooien. Annuleren stopt git.
func (s *SyncService) ForcePushPlan(ctx context.Context, root string) (ForcePushPlan, error) {
	release, err := s.acquire(root)
	if err != nil {
		return ForcePushPlan{}, err
	}
	defer release()

	target, err := s.forceTarget(ctx, root)
	if err != nil {
		return ForcePushPlan{}, err
	}

	runner := s.workspace.git
	if err := runner.FetchRemote(ctx, root, target.remote, s.progress(root, SyncPush)); err != nil {
		return ForcePushPlan{}, toError(err)
	}
	expect, err := runner.ResolveCommit(ctx, root, target.upstream)
	if err != nil {
		// Na het opruimen door fetch is de branch op de remote weg; een gewone push maakt hem weer.
		return ForcePushPlan{}, toError(git.ErrNoUpstream)
	}
	ahead, _, err := runner.AheadBehind(ctx, root, target.upstream)
	if err != nil {
		return ForcePushPlan{}, toError(err)
	}
	dropped, err := runner.DroppedCommits(ctx, root, expect, target.head, maxDroppedCommits+1)
	if err != nil {
		return ForcePushPlan{}, toError(err)
	}

	plan := ForcePushPlan{
		Branch:        target.branch,
		Upstream:      target.upstream,
		Head:          target.head,
		Expect:        expect,
		Ahead:         ahead,
		Dropped:       []ForcePushCommit{},
		DefaultBranch: runner.IsRemoteDefaultBranch(ctx, root, target.remote, target.ref),
	}
	if len(dropped) > maxDroppedCommits {
		dropped = dropped[:maxDroppedCommits]
		plan.Truncated = true
	}
	for _, commit := range dropped {
		plan.Dropped = append(plan.Dropped, ForcePushCommit{
			Hash:       commit.Hash,
			Subject:    commit.Subject,
			AuthorName: commit.AuthorName,
			When:       commit.When,
			Rewritten:  commit.Rewritten,
		})
	}

	return plan, nil
}

// ForcePush zet de upstream van de huidige branch op head, alleen als de branch op de remote nog op expect staat. head
// en expect komen uit ForcePushPlan: is de lokale of de remote branch sindsdien veranderd, dan is de fout stale_push.
func (s *SyncService) ForcePush(ctx context.Context, root, head, expect string) error {
	if !git.FullHash(head) || !git.FullHash(expect) {
		return invalidArgument("not a full commit hash")
	}

	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	target, err := s.forceTarget(ctx, root)
	if err != nil {
		return err
	}
	if target.head != head {
		return &Error{Code: CodeStalePush}
	}

	err = s.workspace.git.ForcePush(ctx, root, target.remote, head, target.ref, expect, s.progress(root, SyncPush))
	if errors.Is(err, git.ErrLeaseStale) {
		return &Error{Code: CodeStalePush}
	}

	return toError(err)
}

// forceTarget zoekt de upstream van de huidige branch. Gaat een gewone push ergens anders heen (een eigen pushRemote,
// of een upstream onder een andere naam), dan weigert hij: forceren zou de branch van een ander overschrijven.
func (s *SyncService) forceTarget(ctx context.Context, root string) (forceTarget, error) {
	runner := s.workspace.git

	upstream, remote, err := runner.Upstream(ctx, root)
	if err != nil {
		return forceTarget{}, toError(err)
	}
	ref, err := runner.UpstreamRef(ctx, root)
	if err != nil {
		return forceTarget{}, toError(err)
	}
	if remote == "." || runner.PushTarget(ctx, root) != upstream {
		return forceTarget{}, &Error{Code: CodePushElsewhere, Detail: upstream}
	}
	head, err := runner.Head(ctx, root)
	if err != nil {
		return forceTarget{}, toError(err)
	}

	return forceTarget{branch: head.Branch, upstream: upstream, remote: remote, ref: ref, head: head.Commit}, nil
}
