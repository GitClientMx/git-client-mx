package services

import (
	"context"
	"slices"
)

// De smell "possible secret" afzetten (nice 73). Een repository met voorbeeldsleutels of testgegevens die
// op een geheim lijken, hoeft er niet bij elke branch een waarschuwing van te krijgen. De scan zelf blijft
// beschikbaar in het dossier (Scan this branch for secrets) en in Changes; alleen de smell op de kaart gaat uit.

// SecretSmellSettings bewaart per repository of de wachtrij de smell "possible secret" meldt; in de
// desktop-app de instellingen. Een implementatie van TestCommands die dit niet kent, houdt hem aan.
type SecretSmellSettings interface {
	SecretSmell(repository string) (bool, error)
	SetSecretSmell(repository string, on bool) error
}

// SecretSmell zegt of de wachtrij van de repository in root de smell "possible secret" meldt.
func (q *MergeQueue) SecretSmell(ctx context.Context, root string) (bool, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return true, err
	}

	return q.secretSmell(rq.main), nil
}

// SetSecretSmell bewaart de keuze. Uitzetten werkt meteen: de smell verdwijnt van de kaarten. Aanzetten
// geldt vanaf de volgende proef-merge van een item, omdat de scan dan pas draait.
func (q *MergeQueue) SetSecretSmell(ctx context.Context, root string, on bool) error {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	settings, ok := q.tests.(SecretSmellSettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "turning off the secret smell is only possible in the desktop app"}
	}
	if err := settings.SetSecretSmell(rq.main, on); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.changed(rq)

	return nil
}

// secretSmell is de keuze voor de repository met hoofdwerkmap main; zonder instellingen aan.
func (q *MergeQueue) secretSmell(main string) bool {
	settings, ok := q.tests.(SecretSmellSettings)
	if !ok {
		return true
	}
	on, err := settings.SecretSmell(main)

	return err != nil || on
}

// withoutSecretSmells laat de smells van de andere soorten staan.
func withoutSecretSmells(smells []QueueSmell) []QueueSmell {
	if !slices.ContainsFunc(smells, func(smell QueueSmell) bool { return smell.Kind == SmellSecret }) {
		return smells
	}

	return slices.DeleteFunc(slices.Clone(smells), func(smell QueueSmell) bool { return smell.Kind == SmellSecret })
}
