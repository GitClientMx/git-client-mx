package services

import (
	"context"
	"strings"
)

// ReplacedCommit is een commit met zijn onderwerp, als kant van een vervanging.
type ReplacedCommit struct {
	Hash string `json:"hash"`
	// Subject is leeg als het object geen commit is of er niet meer is.
	Subject string `json:"subject"`
}

// ReplacementInfo is een vervanging: git leest Replacement waar Original staat.
type ReplacementInfo struct {
	Original    ReplacedCommit `json:"original"`
	Replacement ReplacedCommit `json:"replacement"`
}

// Replacements geeft de vervangingen (refs/replace) van de repository.
func (s *CommitService) Replacements(ctx context.Context, root string) ([]ReplacementInfo, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	list, err := s.workspace.git.Replacements(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	side := func(hash string) ReplacedCommit {
		// Een boom, een bestand of een verdwenen object heeft geen onderwerp; de hash zegt dan genoeg.
		_, subject, err := s.workspace.git.CommitSummary(ctx, root, hash)
		if err != nil {
			subject = ""
		}

		return ReplacedCommit{Hash: hash, Subject: subject}
	}

	result := make([]ReplacementInfo, 0, len(list))
	for _, r := range list {
		result = append(result, ReplacementInfo{Original: side(r.Original), Replacement: side(r.Replacement)})
	}

	return result, nil
}

// Replace laat git de commit replacement tonen waar original staat. Beide zijn een hash, branch of
// tag. De geschiedenis zelf verandert niet, en de vervanging wordt niet gepusht.
func (s *CommitService) Replace(ctx context.Context, root, original, replacement string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	hashes := make([]string, 2)
	for i, rev := range []string{original, replacement} {
		hash, _, err := s.workspace.git.CommitSummary(ctx, root, strings.TrimSpace(rev))
		if err != nil {
			return toError(err)
		}
		hashes[i] = hash
	}
	if hashes[0] == hashes[1] {
		return invalidArgument("both are the same commit")
	}

	return toError(s.workspace.git.Replace(ctx, root, hashes[0], hashes[1]))
}

// RemoveReplacement haalt de vervanging van original weg; git leest daarna weer de commit zelf.
func (s *CommitService) RemoveReplacement(ctx context.Context, root, original string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	return toError(s.workspace.git.DeleteReplacement(ctx, root, original))
}
