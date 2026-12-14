package services

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// De merge-trein (brainstorm 91, ontwerp A5, docs/ONTWIKKELEN.md).
//
// Normaal test de wachtrij één item tegelijk, op de basis. Met een diepte van 2 of meer begint item 2 al
// terwijl item 1 nog test, en wel op de proef-merge van item 1: de basis plus item 1. Landt item 1 met precies
// die proef-merge, dan is de uitslag van item 2 meteen de uitslag op de nieuwe basis, en hoeft er niet opnieuw
// getest te worden. Faalt item 1, of verschuift het, dan klopt de proef van item 2 niet meer en begint die
// opnieuw op de echte basis.
//
// Land verandert daardoor bijna niet: de proef-merge van item 2 heeft de proef-merge van item 1 als eerste
// ouder, dus zodra item 1 landt is de basis van item 2 gelijk aan de nieuwe basis en is de fast-forward geldig.
// Een item dat op een voorganger steunt (QueueItem.Behind) kan niet landen, zodat er nooit iets buiten de
// volgorde in de basis komt.

const (
	// MaxSpeculativeDepth is het hoogste aantal items dat tegelijk test. Dieper loont niet: de kans dat álle
	// voorgangers slagen daalt snel, en elke mislukte voorganger gooit de proeven erachter weg.
	MaxSpeculativeDepth = 3
	// DefaultSpeculativeDepth is wat de frontend voorstelt bij het aanzetten.
	DefaultSpeculativeDepth = 2
)

// SpeculativeSettings bewaart per repository hoeveel items tegelijk testen; in de desktop-app de instellingen. Een
// implementatie van TestCommands die dit niet kent, houdt het op 1, uit.
type SpeculativeSettings interface {
	SpeculativeDepth(repository string) (int, error)
	SetSpeculativeDepth(repository string, depth int) error
}

// SpeculativeDepth is hoeveel items de wachtrij van de repository in root tegelijk test; 1 is uit.
func (q *MergeQueue) SpeculativeDepth(ctx context.Context, root string) (int, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return 1, err
	}

	return q.speculativeDepth(rq.main), nil
}

// SetSpeculativeDepth bewaart de diepte (1 tot MaxSpeculativeDepth; 1 zet het uit). Wat al test of klaarstaat, blijft
// zoals het is; de diepte geldt voor wat daarna begint.
func (q *MergeQueue) SetSpeculativeDepth(ctx context.Context, root string, depth int) error {
	if depth < 1 || depth > MaxSpeculativeDepth {
		return invalidArgument(fmt.Sprintf("the depth is between 1 and %d", MaxSpeculativeDepth))
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	settings, ok := q.tests.(SpeculativeSettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "testing ahead is only possible in the desktop app"}
	}
	if err := settings.SetSpeculativeDepth(rq.main, depth); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.changed(rq)

	return nil
}

// speculativeDepth is de diepte voor de repository met hoofdwerkmap main; zonder instellingen 1.
func (q *MergeQueue) speculativeDepth(main string) int {
	settings, ok := q.tests.(SpeculativeSettings)
	if !ok {
		return 1
	}
	depth, err := settings.SpeculativeDepth(main)
	if err != nil {
		return 1
	}

	return min(max(depth, 1), MaxSpeculativeDepth)
}

// specStart zegt aan prepare waarop de proef-merge gemaakt wordt, en wie het hoort als die er is.
type specStart struct {
	// base is de proef-merge van de voorganger; leeg is de HEAD van de basis.
	base string
	// published krijgt het item zodra de proef-merge er is, nog voor de tests: dan kan de volgende erop steunen. nil bij diepte 1.
	published func(QueueItem)
}

// queueRun is één ronde die de planner startte.
type queueRun struct {
	entry        *queueEntry
	generation   int
	slot         int
	root         string
	item         QueueItem
	spec         specStart
	ctx          context.Context
	reviewCtx    context.Context
	cancel       context.CancelFunc
	reviewCancel context.CancelFunc
}

// schedule start zoveel wachtende items als de diepte toelaat, elk in een eigen ronde.
func (q *MergeQueue) schedule(rq *repoQueue) {
	depth := q.speculativeDepth(rq.main)
	for {
		q.mu.Lock()
		run := q.nextRun(rq, depth)
		q.mu.Unlock()
		if run == nil {
			return
		}

		q.announce(rq)
		go q.runEntry(rq, run, depth)
	}
}

// nextRun kiest het eerste wachtende item als er ruimte is, en zet het op testing. Zonder diepte (1) test het op de
// basis, zoals altijd. Met diepte steunt het op de laatste voorganger die test of klaarstaat, mits die er al een
// proef-merge heeft en de keten niet te lang wordt. Alleen onder q.mu aanroepen.
func (q *MergeQueue) nextRun(rq *repoQueue, depth int) *queueRun {
	if rq.running >= depth {
		return nil
	}
	held := q.nightHeld(rq)
	index := slices.IndexFunc(rq.items, func(e *queueEntry) bool { return e.item.State == QueueWaiting && !held(e) })
	if index < 0 {
		return nil
	}

	var parent *queueEntry
	if depth > 1 {
		for _, earlier := range rq.items[:index] {
			switch earlier.item.State {
			case QueueTesting:
				if earlier.item.Merge == "" {
					// De proef-merge van de voorganger is er nog niet: wachten, anders testen we op de verkeerde basis.
					return nil
				}
				parent = earlier
			case QueueReady:
				parent = earlier
			}
		}
		if parent != nil && len(parent.item.Behind)+1 >= depth {
			return nil
		}
	}

	entry := rq.items[index]
	entry.item.State = QueueTesting
	entry.item.Rounds++
	entry.item.StartedAt = time.Now()
	entry.parent, entry.parentGen, entry.deferred = nil, 0, false
	entry.item.Behind = []string{}

	run := &queueRun{entry: entry, generation: entry.generation, root: rq.root}
	if parent != nil {
		entry.parent, entry.parentGen = parent, parent.generation
		entry.item.Behind = append(slices.Clone(parent.item.Behind), parent.item.Branch)
		// De basis staat er al, zodat de ketenbewaking (reconcileChains) het item vergelijkt met wat de voorganger nu heeft.
		entry.item.Base = parent.item.Merge
		run.spec.base = parent.item.Merge
	}

	run.slot = speculativeSlot(rq)
	rq.slots[run.slot] = true
	rq.running++
	entry.slot = run.slot

	ctx, cancel := context.WithTimeout(context.Background(), testTimeout+time.Minute)
	// De review loopt door nadat de tests klaar zijn, en heeft dus een eigen context.
	reviewCtx, reviewCancel := context.WithTimeout(context.Background(), testTimeout+time.Minute)
	entry.cancel, entry.reviewCancel = cancel, reviewCancel
	run.ctx, run.reviewCtx = withTrialSlot(ctx, run.slot), reviewCtx
	run.cancel, run.reviewCancel = cancel, reviewCancel
	run.item = entry.item
	run.item.Message = entry.message

	return run
}

// speculativeSlot is de laagste proefmap die niet in gebruik is.
func speculativeSlot(rq *repoQueue) int {
	for slot, used := range rq.slots {
		if !used {
			return slot
		}
	}

	return 0
}

// runEntry doet één ronde: prepare, en daarna zetten van de uitslag, de meldingen en de review. Daarna kan er ruimte zijn
// voor het volgende item.
func (q *MergeQueue) runEntry(rq *repoQueue, run *queueRun, depth int) {
	entry, generation := run.entry, run.generation

	spec := run.spec
	if depth > 1 {
		spec.published = func(done QueueItem) {
			q.mu.Lock()
			current := entry.generation == generation
			if current {
				entry.item.Head, entry.item.Base, entry.item.Merge, entry.item.Message = done.Head, done.Base, done.Merge, done.Message
			}
			q.mu.Unlock()

			if current {
				q.changed(rq)
			}
		}
	}

	result, pending := q.prepare(run.ctx, run.reviewCtx, rq.main, run.root, run.item, spec)
	run.cancel()

	attempts := q.autoAttempts(rq.main)

	q.mu.Lock()
	auto, current, provisional := false, false, false
	if entry.generation == generation && slices.Contains(rq.items, entry) {
		result.QueuedAt = entry.item.QueuedAt
		// De voorganger kan intussen geland zijn (adoptChildren): wat nu geldt, staat in het item zelf.
		result.Behind = entry.item.Behind
		provisional = len(result.Behind) > 0 && result.State != QueueReady
		entry.item = result
		entry.cancel = nil
		entry.deferred = provisional
		if !provisional {
			auto = q.autoFeedbackDue(entry, attempts)
		}
		current = true
	}
	failedTwice := false
	if current && !provisional && testsFailed(entry.item) {
		entry.item.Failures++
		result.Failures = entry.item.Failures
		failedTwice = entry.item.Failures == 2
	}
	if !current || pending == nil {
		run.reviewCancel()
	}
	rq.running--
	rq.slots[run.slot] = false
	finished := q.finished.all()
	q.mu.Unlock()
	q.announce(rq)
	if failedTwice {
		// Los van de wachtrij: het noteren vraagt git om de bestanden.
		go q.recordFailures(context.Background(), run.root, rq.main, result)
	}

	// Een proef die de gebruiker intussen afbrak of die al achterhaald is, is geen nieuws. Een voorlopige uitslag ook niet: die
	// kan aan de voorganger liggen, en wordt gemeld zodra de voorganger geland is (announceReleased).
	if current && !provisional {
		for _, fn := range finished {
			fn(result)
		}
	}

	if auto {
		// De terminal kan seconden duren; de wachtrij gaat intussen door met het volgende item.
		go q.sendAuto(rq, entry, generation)
	}

	if current && pending != nil {
		// Het item is al ready: de review komt er later bij en houdt de wachtrij niet op.
		go q.awaitReview(rq, entry, generation, pending)
	}

	q.schedule(rq)
}

// reconcileChains controleert elk item dat op een voorganger steunt: die moet er nog zijn, onveranderd, en nog steeds
// testen of klaarstaan met precies de proef-merge waarop dit item gebouwd is. Anders klopt zijn proef niet meer en begint hij
// opnieuw, op de echte basis. Dat geldt ook voor een uitslag die al klaar was: rood kon aan de voorganger liggen, groen kan
// op iets steunen dat nooit landt. Geeft terug of er iets veranderde. Alleen onder q.mu aanroepen.
func (q *MergeQueue) reconcileChains(rq *repoQueue) bool {
	changed := false
	for _, entry := range rq.items {
		parent := entry.parent
		if parent == nil {
			continue
		}
		ok := slices.Contains(rq.items, parent) &&
			parent.generation == entry.parentGen &&
			parent.item.Merge == entry.item.Base &&
			(parent.item.State == QueueTesting || parent.item.State == QueueReady)
		if ok {
			continue
		}
		entry.restart()
		changed = true
	}

	return changed
}

// adoptChildren zegt welke items op landed steunden en dat nu nog juist doen: hun proef-merge is gemaakt op de proef-merge
// die nu in de basis staat. Hun voorganger is niet meer, dus Behind verliest landed.Branch; wat dan leeg is, is gewoon getest op
// de basis. Een item dat nog test, loopt dus door. Items achter die kinderen (diepte 3) volgen. Roep het aan vóór entry.stop(),
// want de generatie van landedEntry hoort bij wat de kinderen zagen. Alleen onder q.mu aanroepen.
func (q *MergeQueue) adoptChildren(rq *repoQueue, landedEntry *queueEntry, landed QueueItem) map[*queueEntry]bool {
	adopted := map[*queueEntry]bool{}
	for _, other := range rq.items {
		if other == landedEntry || other.parent == nil {
			continue
		}
		direct := other.parent == landedEntry && other.parentGen == landedEntry.generation && other.item.Base == landed.Merge
		if !direct && !adopted[other.parent] {
			continue
		}

		adopted[other] = true
		if direct {
			other.parent = nil
		}
		other.item.Behind = slices.DeleteFunc(slices.Clone(other.item.Behind), func(branch string) bool { return branch == landed.Branch })
	}

	return adopted
}

// releasedEntry is een uitslag die voorlopig was en nu definitief is.
type releasedEntry struct {
	entry      *queueEntry
	generation int
	item       QueueItem
	auto       bool
}

// releaseProvisional zoekt in adopted de items waarvan de uitslag voorlopig was (rood door een voorganger die nog niet geland
// was) en nu geen voorganger meer heeft. Alleen onder q.mu aanroepen.
func (q *MergeQueue) releaseProvisional(rq *repoQueue, adopted map[*queueEntry]bool) []releasedEntry {
	var released []releasedEntry
	attempts := q.autoAttempts(rq.main)
	for _, entry := range rq.items {
		if !adopted[entry] || !entry.deferred || len(entry.item.Behind) > 0 {
			continue
		}
		entry.deferred = false
		released = append(released, releasedEntry{entry: entry, generation: entry.generation, item: entry.item, auto: q.autoFeedbackDue(entry, attempts)})
	}

	return released
}

// announceReleased doet voor een nu definitieve uitslag wat runEntry bij een voorlopige uitstelde: de melding, en de opdracht
// aan de agent als dat aan staat.
func (q *MergeQueue) announceReleased(rq *repoQueue, released []releasedEntry) {
	if len(released) == 0 {
		return
	}

	q.mu.Lock()
	finished := q.finished.all()
	q.mu.Unlock()

	for _, one := range released {
		for _, fn := range finished {
			fn(one.item)
		}
		if one.auto {
			go q.sendAuto(rq, one.entry, one.generation)
		}
	}
}

// trialSlotKey is de sleutel van de proefmap in een context.
type trialSlotKey struct{}

// withTrialSlot zegt in ctx welke blijvende proefmap een ronde gebruikt (0 is de eerste). De ronden van de merge-trein lopen
// naast elkaar, en elk heeft zijn eigen map en slot; hij reist via de context omdat het testcommando er een heel stuk onder zit.
func withTrialSlot(ctx context.Context, slot int) context.Context {
	return context.WithValue(ctx, trialSlotKey{}, slot)
}

// trialSlot is de proefmap van de ronde in ctx; zonder waarde 0.
func trialSlot(ctx context.Context) int {
	slot, _ := ctx.Value(trialSlotKey{}).(int)

	return max(slot, 0)
}
