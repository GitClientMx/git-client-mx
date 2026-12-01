package services

import (
	"context"
	"slices"
)

// Niet opnieuw testen na Land (A4). Normaal zet Land elk item dat al getest was terug in de rij:
// wat landt is dan precies wat getest is, ook op de nieuwe basis. Met N agents zijn dat tot
// N·(N+1)/2 volledige rondes. Kiest de gebruiker snelheid boven zekerheid, dan mag een klaar item
// blijven staan als twee dingen gelden: zijn merge past schoon op de nieuwe basis, en wat de branch
// veranderde, raakt geen bestand dat het gelande item ook veranderde.
//
// Wat dan landt is een nieuwe proef-merge: dezelfde branch op de nieuwe basis, met dezelfde tests
// van de oude. Een semantische botsing blijft mogelijk: A hernoemt een functie, B roept hem aan,
// zonder dat ze één bestand delen. De kaart zegt dat (QueueItem.SkippedRetestAfter).

// SkipRetestSettings bewaart per repository of de wachtrij na Land niet opnieuw test; in de
// desktop-app de instellingen. Een implementatie van TestCommands die dit niet kent, houdt het uit.
type SkipRetestSettings interface {
	SkipRetest(repository string) (bool, error)
	SetSkipRetest(repository string, skip bool) error
}

// SkipRetest zegt of de wachtrij van de repository in root na Land de klare items laat staan als
// hun merge schoon past en hun bestanden niet overlappen.
func (q *MergeQueue) SkipRetest(ctx context.Context, root string) (bool, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return false, err
	}

	return q.skipRetest(rq.main), nil
}

// SetSkipRetest bewaart de keuze. Wat al klaarstaat, blijft staan zoals het is.
func (q *MergeQueue) SetSkipRetest(ctx context.Context, root string, skip bool) error {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	settings, ok := q.tests.(SkipRetestSettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "skipping the retest is only possible in the desktop app"}
	}
	if err := settings.SetSkipRetest(rq.main, skip); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.changed(rq)

	return nil
}

// skipRetest is de keuze voor de repository met hoofdwerkmap main; zonder instellingen uit.
func (q *MergeQueue) skipRetest(main string) bool {
	settings, ok := q.tests.(SkipRetestSettings)
	if !ok {
		return false
	}
	skip, err := settings.SkipRetest(main)

	return err == nil && skip
}

// keptItem is een klaar item dat Land mag laten staan, met de nieuwe proef-merge.
type keptItem struct {
	// generation, head en merge zijn hoe het item was toen het beoordeeld werd: is het intussen
	// anders, dan telt de beoordeling niet meer.
	generation int
	head       string
	merge      string
	// next is de proef-merge van het item op de nieuwe basis.
	next string
}

// keepable beoordeelt elk klaar item van rq naast landed, het item dat Land nu in de basis zet:
// past zijn merge schoon op landed.Merge, en delen de bestanden van de twee niets? Alleen wat
// blijft, staat in het resultaat. Roep het aan voor de fast-forward: landed.Merge bestaat al, en
// de wachtrij mag nog niet veranderd zijn.
func (q *MergeQueue) keepable(ctx context.Context, root string, rq *repoQueue, landed QueueItem) map[*queueEntry]keptItem {
	if !q.skipRetest(rq.main) {
		return nil
	}

	q.mu.Lock()
	var candidates []keptItem
	var entries []*queueEntry
	var items []QueueItem
	for _, entry := range rq.items {
		if entry.item.State != QueueReady || entry.item.Path == landed.Path || entry.item.Base != landed.Base {
			continue
		}
		entries = append(entries, entry)
		items = append(items, entry.item)
		candidates = append(candidates, keptItem{generation: entry.generation, head: entry.item.Head, merge: entry.item.Merge})
	}
	q.mu.Unlock()

	runner := q.workspace.git
	// Wat de landing in de basis brengt, ten opzichte van waar de klare items op getest zijn.
	landedFiles, err := runner.ChangedFiles(ctx, root, landed.Base, landed.Merge)
	if err != nil {
		return nil
	}

	kept := map[*queueEntry]keptItem{}
	for i, entry := range entries {
		item := items[i]
		own, err := runner.ChangedFiles(ctx, root, item.Base, item.Head)
		if err != nil || overlaps(own, landedFiles) {
			continue
		}
		message := item.Message
		if message == "" {
			message = "Merge branch '" + item.Branch + "'"
		}
		next, conflicts, err := runner.TrialMerge(ctx, root, landed.Merge, item.Head, message)
		if err != nil || len(conflicts) > 0 || next == "" {
			continue
		}
		candidate := candidates[i]
		candidate.next = next
		kept[entry] = candidate
	}

	return kept
}

// overlaps zegt of a en b een pad delen.
func overlaps(a, b []string) bool {
	return slices.ContainsFunc(a, func(path string) bool { return slices.Contains(b, path) })
}

// settleAfterLand zet de rest van de rij na een geslaagde Land: wat keepable liet staan, krijgt de
// nieuwe proef-merge op de nieuwe basis en blijft ready; al het andere dat al aan de beurt was
// geweest, begint opnieuw. Alleen onder q.mu aanroepen.
func (q *MergeQueue) settleAfterLand(rq *repoQueue, landed QueueItem, kept map[*queueEntry]keptItem, adopted map[*queueEntry]bool) {
	for _, other := range rq.items {
		if adopted[other] {
			continue
		}
		if k, ok := kept[other]; ok && other.generation == k.generation && other.item.State == QueueReady && other.item.Head == k.head && other.item.Merge == k.merge {
			other.item.Base = landed.Merge
			other.item.Merge = k.next
			other.item.SkippedRetestAfter = landed.Branch

			continue
		}
		if other.item.State != QueueWaiting {
			other.restart()
		}
	}
}
