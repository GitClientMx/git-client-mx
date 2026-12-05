package services

import "context"

// StagedConflictMarkers geeft de gestagede bestanden die nog conflictmarkeringen toevoegen.
func (s *OperationService) StagedConflictMarkers(ctx context.Context, root string) ([]string, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	marked, err := s.workspace.git.StagedConflictMarkers(ctx, root)

	return marked, toError(err)
}
