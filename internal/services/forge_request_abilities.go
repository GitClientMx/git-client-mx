package services

import (
	"context"
	"slices"

	"git-client-mx/internal/forge"
)

// RequestAbilities zegt wat de app op de forge achter de remote met een request kan doen, zodat de interface alleen knoppen
// toont die werken en zegt wat een forge niet kan.
type RequestAbilities struct {
	// Supported: de forge is er een die de app kent en waarmee hij requests kan lezen.
	Supported bool `json:"supported"`
	// HasToken: de app heeft een token voor de forge. Zonder kan niets veranderen.
	HasToken bool `json:"hasToken"`
	// Name is "pull request" of "merge request"; Where de repository op de forge, voor de bevestigingen.
	Name  string `json:"name"`
	Where string `json:"where"`
	// Merge, Comment, Approve en RequestChanges zijn de handelingen die de forge via de app toelaat.
	Merge          bool `json:"merge"`
	Comment        bool `json:"comment"`
	Approve        bool `json:"approve"`
	RequestChanges bool `json:"requestChanges"`
	// LineComment: een reactie bij een regel van de diff (vanuit Compare of een lokaal gesprek).
	LineComment bool `json:"lineComment"`
	// Limits zegt in woorden wat deze forge niet kan, voor in de interface; leeg als alles kan.
	Limits []string `json:"limits"`
}

// RequestAbilities leest wat de forge achter de remote van root toelaat. Een remote zonder forge die de app kent geeft
// Supported onwaar, geen fout. Het doet geen verzoek naar de forge.
func (s *ForgeService) RequestAbilities(ctx context.Context, root string) (RequestAbilities, error) {
	if err := s.workspace.require(root); err != nil {
		return RequestAbilities{}, err
	}

	abilities := RequestAbilities{Limits: []string{}}

	target := s.target(ctx, root)
	if target == nil {
		return abilities, nil
	}

	_, abilities.Supported = target.adapter.(forge.RequestReader)
	abilities.HasToken = target.hasToken
	abilities.Name, abilities.Where = forge.RequestName(target.kind), requestWhere(target)
	_, abilities.Merge = target.adapter.(forge.RequestMerger)
	_, abilities.Comment = target.adapter.(forge.RequestCommenter)
	_, abilities.LineComment = target.adapter.(forge.LineCommenter)

	if approver, ok := target.adapter.(forge.RequestApprover); ok {
		abilities.Approve = slices.Contains(approver.ReviewVerdicts(), forge.ReviewApprove)
		abilities.RequestChanges = slices.Contains(approver.ReviewVerdicts(), forge.ReviewRequestChanges)
		if abilities.Approve && !abilities.RequestChanges {
			abilities.Limits = append(abilities.Limits, unsupportedVerdict(target.kind))
		}
	}

	return abilities, nil
}
