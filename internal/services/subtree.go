package services

import (
	"context"
	"strings"

	"git-client-mx/internal/git"
)

// SyncSubtree is een `git subtree` die iets ophaalt of verstuurt (SyncService.Subtree).
const SyncSubtree SyncOperation = "subtree"

// SubtreeAction is wat SyncService.Subtree doet.
type SubtreeAction string

// De acties van een subtree.
const (
	SubtreeAdd  SubtreeAction = "add"
	SubtreePull SubtreeAction = "pull"
	SubtreePush SubtreeAction = "push"
)

// SubtreeRequest is een map in deze repository met de repository waar hij bij hoort.
type SubtreeRequest struct {
	Action SubtreeAction `json:"action"`
	// Prefix is de map, vanaf de hoofdmap van de repository.
	Prefix string `json:"prefix"`
	// Repository is een remote of een adres.
	Repository string `json:"repository"`
	// Ref is de branch of tag daar; bij push de branch die de commits krijgt.
	Ref string `json:"ref"`
	// Squash haalt de geschiedenis van de ander als één commit binnen; telt niet bij push.
	Squash bool `json:"squash"`
}

// Subtree voegt een andere repository als map toe, haalt zijn wijzigingen op of stuurt de wijzigingen
// in die map terug (git subtree). Een pull met conflicten laat de repository midden in een merge.
func (s *SyncService) Subtree(ctx context.Context, root string, request SubtreeRequest) error {
	release, err := s.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	command := git.SubtreeCommand(request.Action)
	switch command {
	case git.SubtreeAdd, git.SubtreePull, git.SubtreePush:
	default:
		return invalidArgument("unknown action: " + string(request.Action))
	}

	prefix := strings.TrimRight(strings.TrimSpace(request.Prefix), "/")
	if err := validPath(prefix); err != nil {
		return err
	}
	repository := strings.TrimSpace(request.Repository)
	if err := git.CheckSubmoduleURL(repository); err != nil {
		return &Error{Code: CodeUnsafeURL, Detail: unsafeReason(err)}
	}
	ref := strings.TrimSpace(request.Ref)
	// "+branch" is bij een push een forceer-opdracht, en die biedt de app hier niet aan.
	if strings.HasPrefix(ref, "+") {
		return invalidArgument(`a branch cannot start with "+" here`)
	}
	name, err := s.workspace.git.CheckBranchName(ctx, root, ref)
	if err != nil {
		return toError(err)
	}

	err = s.workspace.git.Subtree(ctx, root, command, prefix, repository, name, request.Squash, s.progress(root, SyncSubtree))

	return s.mergeError(ctx, root, err)
}
