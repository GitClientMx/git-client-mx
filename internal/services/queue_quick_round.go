package services

import (
	"context"
)

// De snelle ronde in de wachtrij (nice 76): staat hij aan voor de repository, dan draait de wachtrij op een proef-merge eerst de Go-tests
// die bij de wijziging horen (dossier_related_tests.go), en daarna pas het volledige testcommando. Faalt de snelle ronde, dan faalt het
// item meteen en start de volledige ronde niet: de agent hoort het sneller. Slaagt hij, dan draait de volledige ronde gewoon, en die
// blijft de laatste poort: een lijst tests is een versnelling en geen vervanging.
//
// Alleen de Go-tests. De snelle ronde draait in een verse uitcheck van de proef-merge, zonder node_modules of vendor; een JS- of
// PHP-test zou daar falen om iets buiten de branch, en dat houdt een item ten onrechte tegen. Die tests staan wel in de lijst van het
// dossier ("Run these", in de worktree van de agent, waar de dependencies zijn) en in de volledige ronde.
//
// Standaard uit, per repository, en alleen met een volledig testcommando: zonder dat is er niets om voor te komen.

// QuickRoundSettings bewaart per repository of de wachtrij een snelle ronde draait; in de desktop-app de instellingen. Een implementatie
// van TestCommands die dit niet kent, houdt hem uit.
type QuickRoundSettings interface {
	QuickRound(repository string) (bool, error)
	SetQuickRound(repository string, on bool) error
}

// QuickRound zegt of de wachtrij van de repository in root eerst een snelle ronde draait.
func (q *MergeQueue) QuickRound(ctx context.Context, root string) (bool, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return false, err
	}

	return q.quickRoundOn(rq.main), nil
}

// SetQuickRound bewaart de keuze. Het geldt vanaf de volgende proef-merge van een item.
func (q *MergeQueue) SetQuickRound(ctx context.Context, root string, on bool) error {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	settings, ok := q.tests.(QuickRoundSettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "the quick round can only be turned on in the desktop app"}
	}
	if err := settings.SetQuickRound(rq.main, on); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.changed(rq)

	return nil
}

// quickRoundOn is de keuze voor de repository met hoofdwerkmap main; zonder instellingen uit.
func (q *MergeQueue) quickRoundOn(main string) bool {
	settings, ok := q.tests.(QuickRoundSettings)
	if !ok {
		return false
	}
	on, err := settings.QuickRound(main)

	return err == nil && on
}

// quickRound draait de snelle ronde voor item, dat een proef-merge heeft. Het geeft nil als er niets te draaien valt: de keuze staat
// uit, er is geen dossier om de tests uit te zoeken, of er zijn geen Go-tests bij de wijziging. Een fout van buiten de branch (WSL
// ontbreekt) is ook nil: de volledige ronde meldt die zelf.
func (q *MergeQueue) quickRound(ctx context.Context, main, root string, item QueueItem) *QueueTest {
	if !q.quickRoundOn(main) || q.messages == nil {
		return nil
	}
	command := q.messages.quickCommand(ctx, root, item.Base, item.Head)
	if command == "" {
		return nil
	}

	test, err := q.runTests(ctx, main, root, item.Merge, command, nil)
	if err != nil {
		return nil
	}
	test.Quick = true

	return &test
}
