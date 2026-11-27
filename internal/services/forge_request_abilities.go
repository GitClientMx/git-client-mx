package services

import (
	"context"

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
	// Merge en Comment zijn de handelingen die de forge via de app toelaat; de rest volgt in latere delen van H1.
	Merge   bool `json:"merge"`
	Comment bool `json:"comment"`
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

	return abilities, nil
}
