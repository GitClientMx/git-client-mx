package services

import "context"

// De tegenspeler als poort in de wachtrij (nice 68): heeft een tegenspeler-ronde een test gevonden die op precies deze stand van de
// branch faalt en op de basis slaagt, dan landt het item niet zomaar. Land weigert met CodeQueueAdversary; LandAnyway is de bewuste
// keuze van de gebruiker, in het merge-dossier waar hij de bevinding ziet. Agents kunnen LandAnyway niet gebruiken: het is een
// binding voor de GUI en geen MCP-tool.
//
// Wat de poort niet is: een oordeel over de test. De app toonde dat de test op de branch faalt en op de basis slaagt, en meer weet
// ze niet. Een uitkomst over een eerdere stand van de branch (de agent ging verder) houdt niets tegen: de poort geldt alleen voor wat
// de wachtrij nu zou landen. En zonder dat er ooit een tegenspeler liep, is er geen poort.

// QueueAdversary is wat een tegenspeler van de branch vond, voor de kaart en de poort.
type QueueAdversary struct {
	// Blocking zegt dat Land weigert en LandAnyway nodig is.
	Blocking bool `json:"blocking"`
	// Proposal is de voorstel-branch met de gevonden test; leeg als de gebruiker er geen maakte.
	Proposal string `json:"proposal"`
	// Files zijn de testbestanden die de tegenspeler toevoegde.
	Files []string `json:"files"`
}

// AdversaryGate geeft wat de tegenspeler vond van de branch van de worktree op path, voor het item met commit head; nil als er niets te
// melden valt.
type AdversaryGate func(ctx context.Context, root, path, head string) *QueueAdversary

// gate is de poort van de tegenspeler: een bevinding die bij precies deze commit hoort.
func (s *AdversaryService) gate(ctx context.Context, root, path, head string) *QueueAdversary {
	state, err := s.State(ctx, root, path)
	if err != nil || state.Phase != AdversaryFinished || state.Result == nil || state.Result.Verdict != VerdictFound || state.Head != head {
		return nil
	}

	files := make([]string, 0, len(state.Result.Files))
	for _, file := range state.Result.Files {
		files = append(files, file.Path)
	}

	return &QueueAdversary{Blocking: true, Proposal: state.Proposal, Files: files}
}

// LandAnyway doet wat Land doet, ook als een tegenspeler een test vond die op deze branch faalt. De gebruiker koos dat, na het dossier
// met de bevinding. Alles anders blijft: het item moet klaar zijn en de basis en de branch mogen niet verschoven zijn.
func (q *MergeQueue) LandAnyway(ctx context.Context, root, path string) error {
	return q.land(ctx, root, path, true)
}
