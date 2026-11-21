package services

import (
	"context"
	"errors"
	"slices"

	"git-client-mx/internal/git"
)

// De tweeling van een commit (roadmap 85): dezelfde wijziging onder een andere hash, na een cherry-pick of
// een rebase. Het bewijs is de patch-id van git; wat we als kandidaat bekijken, bepaalt de auteursdatum.

const (
	// maxTwinScan is hoeveel commits (de nieuwste eerst, alle refs) we als kandidaat bekijken.
	maxTwinScan = 20_000
	// maxTwinCandidates is hoeveel kandidaten met dezelfde auteur en auteursdatum we met een patch-id
	// controleren; een cherry-pick laat die twee ongemoeid, dus er zijn er zelden meer dan een paar.
	maxTwinCandidates = 20
	// maxTwinRefs is hoeveel branches per tweeling genoemd worden.
	maxTwinRefs = 3
)

// Twin is een commit met dezelfde wijziging als de gevraagde, onder een andere hash.
type Twin struct {
	Hash    string `json:"hash"`
	Subject string `json:"subject"`
	// Refs zijn de eerste branches die de tweeling bevatten; leeg als hij nergens meer op staat.
	Refs []string `json:"refs"`
}

// TwinService zoekt de tweeling van een commit.
type TwinService struct {
	workspace *Workspace
}

// NewTwinService maakt een TwinService.
func NewTwinService(workspace *Workspace) *TwinService {
	return &TwinService{workspace: workspace}
}

// Twins geeft de andere commits met dezelfde patch-id als hash. Kandidaten zijn de commits met dezelfde
// auteur en auteursdatum: dat laat een cherry-pick of rebase ongemoeid, en het houdt het zoeken klein. Een
// commit die opnieuw geschreven werd met een andere auteursdatum vinden we dus niet; we beweren er niets over.
// Merge-commits en lege commits hebben geen tweeling. Een squash-merge maakt één nieuwe patch-id uit meerdere
// commits en komt hier dus niet uit.
func (s *TwinService) Twins(ctx context.Context, root, hash string) ([]Twin, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if !git.ValidHash(hash) {
		return nil, toError(errors.New("not a commit hash"))
	}

	runner := s.workspace.git
	c, err := runner.CommitDetails(ctx, root, hash)
	if err != nil {
		return nil, toError(err)
	}
	if len(c.Parents) > 1 {
		return []Twin{}, nil
	}

	id, err := runner.PatchID(ctx, root, c.Hash)
	if err != nil {
		return nil, toError(err)
	}
	if id == "" {
		return []Twin{}, nil
	}

	recent, err := runner.RecentAuthored(ctx, root, maxTwinScan)
	if err != nil {
		return nil, toError(err)
	}

	twins := []Twin{}
	checked := 0
	for _, candidate := range recent {
		if candidate.Hash == c.Hash || candidate.AuthorTime != c.AuthorTime.Unix() || candidate.Email != c.AuthorEmail {
			continue
		}
		if checked++; checked > maxTwinCandidates {
			break
		}

		other, err := runner.PatchID(ctx, root, candidate.Hash)
		if err != nil {
			return nil, toError(err)
		}
		if other != id {
			continue
		}

		subject, err := runner.CommitSubject(ctx, root, candidate.Hash)
		if err != nil {
			return nil, toError(err)
		}
		refs, err := runner.RefsContaining(ctx, root, candidate.Hash)
		if err != nil {
			return nil, toError(err)
		}
		twins = append(twins, Twin{Hash: candidate.Hash, Subject: subject, Refs: slices.Clone(refs[:min(len(refs), maxTwinRefs)])})
	}

	return twins, nil
}
