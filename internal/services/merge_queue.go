package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"git-client-mx/internal/events"
	"git-client-mx/internal/git"
	"git-client-mx/internal/osv"
	"git-client-mx/internal/settings"
)

// QueueState is waar een agent-branch in de merge-wachtrij is.
type QueueState string

const (
	// QueueWaiting staat in de rij, nog niet aan de beurt.
	QueueWaiting QueueState = "waiting"
	// QueueTesting heeft een proef-merge; het testcommando en de review lopen.
	QueueTesting QueueState = "testing"
	// QueueReady is klaar: de proef-merge is schoon en de tests slaagden (of er is geen testcommando).
	QueueReady QueueState = "ready"
	// QueueConflict botst met de basis.
	QueueConflict QueueState = "conflict"
	// QueueFailed faalde: de tests, of de proef-merge zelf (zie Error).
	QueueFailed QueueState = "failed"
)

// ReviewState is waar de review van Claude van een item staat. Die loopt naast de tests en houdt
// het item niet tegen: Ready komt zodra de tests slagen, ook als de review nog bezig is.
type ReviewState string

const (
	// ReviewNone betekent dat er geen review is, omdat er geen reviewer is of het item nog niet is klaargezet.
	ReviewNone ReviewState = ""
	// ReviewRunning is bezig; Review blijft nil tot hij klaar is.
	ReviewRunning ReviewState = "running"
	// ReviewDone is klaar; Review heeft de bevindingen.
	ReviewDone ReviewState = "done"
	// ReviewFailed kon niet, zoals zonder API-sleutel, of liep te lang; Review is nil.
	ReviewFailed ReviewState = "failed"
)

// QueueItem is één agent-branch in de merge-wachtrij.
type QueueItem struct {
	// Path is de worktree van de agent; Name de naam van de map.
	Path   string     `json:"path"`
	Name   string     `json:"name"`
	Branch string     `json:"branch"`
	State  QueueState `json:"state"`
	// Head en Base zijn de commits van de agent en van de basis waartegen getest is, Merge de
	// proef-merge: de commit die Land in de basis zet. Leeg zolang het item wacht.
	Head  string `json:"head"`
	Base  string `json:"base"`
	Merge string `json:"merge"`
	// Message is het bericht van de proef-merge: wat Land in de basis zet (zie merge_dossier.go).
	// Leeg zolang er geen proef-merge is.
	Message string `json:"message"`
	// Conflicts zijn de bestanden die botsen (QueueConflict).
	Conflicts []string `json:"conflicts"`
	// Test is de uitslag van het testcommando; nil zonder testcommando, of zolang het loopt. Faalde de snelle ronde, dan is dit
	// de uitslag daarvan (Quick is dan waar).
	Test *QueueTest `json:"test"`
	// QuickTest is de uitslag van de snelle ronde (queue_quick_round.go); nil als die niet draaide.
	QuickTest *QueueTest `json:"quickTest"`
	// Review is wat Claude ervan vond; nil zonder API-sleutel, of zolang hij bezig is.
	Review *QueueReview `json:"review"`
	// ReviewState zegt of de review loopt, klaar is of niet kon. Hij kan nog lopen als State al
	// QueueReady is: Land vraagt dan eerst een bevestiging in de UI.
	ReviewState ReviewState `json:"reviewState"`
	// ReviewMs is hoe lang de review duurde; 0 zolang hij loopt of als er geen was.
	ReviewMs int64 `json:"reviewMs"`
	// Smells zijn de tekenen in de proef-merge dat de agent de lat lager legde (queue_smells.go):
	// vaste patronen, geen oordeel. Leeg zolang er geen proef-merge is.
	Smells []QueueSmell `json:"smells"`
	// Adversary is wat een tegenspeler van deze branch vond, als dat bij precies deze commit hoort (queue_adversary_gate.go); nil als er
	// niets te melden valt. List vult het alleen bij een klaar item.
	Adversary *QueueAdversary `json:"adversary"`
	// Error is wat er buiten de tests om misging, zoals een git-fout.
	Error    string    `json:"error"`
	QueuedAt time.Time `json:"queuedAt"`
	// StartedAt is wanneer de laatste testronde begon, voor de klok op de kaart zolang die loopt. Nul zolang het item wacht.
	StartedAt time.Time `json:"startedAt"`
	// Rounds telt hoe vaak de wachtrij de branch klaarzette, sinds hij in de rij kwam: elke
	// testronde, ook na Retry of een nieuwe commit. Voor de vergelijking van Best-of-N.
	Rounds int `json:"rounds"`
	// Failures telt hoe vaak de tests van de branch faalden sinds hij in de rij kwam. Vanaf twee biedt de kaart aan er
	// een regel van te maken.
	Failures int `json:"failures"`
	// RoundTips zijn de tips van de branch per testronde, de oudste eerst, elke tip één keer en hoogstens maxRoundTips. Voor de
	// vergelijking van een ronde met een eerdere (range-diff, nice 66).
	RoundTips []string `json:"roundTips"`
	// Feedback is de opdracht voor de agent om te herstellen wat de wachtrij vond (zie
	// queue_feedback.go); leeg als er niets te herstellen is. List vult hem.
	Feedback string `json:"feedback"`
	// SkippedRetestAfter is de branch die landde waarna dit item niet opnieuw getest is (zie
	// merge_queue_skip.go): de merge past schoon op de nieuwe basis en de bestanden overlappen niet.
	// Leeg als de uitslag van de proef-merge op de huidige basis zelf is.
	SkippedRetestAfter string `json:"skippedRetestAfter"`
	// AutoSent telt hoe vaak de wachtrij de opdracht vanzelf aan de agent gaf (zie
	// queue_autofeedback.go), sinds hij in de rij kwam of de gebruiker Retry koos.
	AutoSent int `json:"autoSent"`
	// Behind zijn de branches waarop de proef-merge steunt, de oudste eerst (de merge-trein, merge_queue_speculative.go): de proef-merge is
	// gemaakt op de proef-merge van de eerste van hen, niet op de basis. Leeg is gewoon: getest op de basis. Zolang het niet leeg is kan
	// Land niet, en geldt een falende uitslag als voorlopig: ze kan aan de voorganger liggen.
	Behind []string `json:"behind"`
	// Coverage is welke veranderde regels geen test uitvoert (queue_coverage.go); nil als de gebruiker
	// geen rapport opgaf of het volledige testcommando niet liep.
	Coverage *QueueCoverage `json:"coverage"`
	// WaitsUntil is het uur waarop het item begint ("23:00") als het wacht op het nachtvenster; anders leeg.
	WaitsUntil string `json:"waitsUntil"`
}

// QueueTest is de uitslag van het testcommando op de proef-merge.
type QueueTest struct {
	Command  string `json:"command"`
	Passed   bool   `json:"passed"`
	ExitCode int    `json:"exitCode"`
	TimedOut bool   `json:"timedOut"`
	// Output is het eind van wat het commando schreef (stdout en stderr samen).
	Output string `json:"output"`
	// CheckoutMs is hoe lang het uitchecken van de proef-merge duurde: voor de tests, en zonder de
	// kopie naar het Linux-bestandssysteem, die deel is van het commando in WSL en dus van DurationMs.
	CheckoutMs int64 `json:"checkoutMs"`
	// DurationMs is de duur van het testcommando zelf; in WSL met de kopie erbij (wslTrialScript).
	DurationMs int64 `json:"durationMs"`
	// WSL zegt of het commando in WSL draaide, in Distro (leeg: de standaarddistributie); zie
	// settings.TestEnvironment.
	WSL    bool   `json:"wsl"`
	Distro string `json:"distro"`
	// Quick zegt dat dit de snelle ronde was (queue_quick_round.go): alleen de Go-tests die bij de wijziging horen, vóór het volledige
	// testcommando. Faalde hij, dan is dit de uitslag van het item en liep de volledige ronde niet.
	Quick bool `json:"quick"`
}

// Where zegt waar het testcommando draaide, voor wie de uitslag leest: "WSL (Ubuntu-24.04)", "WSL"
// voor de standaarddistributie, of leeg in de shell van de app.
func (t QueueTest) Where() string {
	switch {
	case !t.WSL:
		return ""
	case t.Distro == "":
		return "WSL"
	default:
		return "WSL (" + t.Distro + ")"
	}
}

// QueueReview is de review van Claude van wat de branch binnenbrengt.
type QueueReview struct {
	Summary  string         `json:"summary"`
	Findings []QueueFinding `json:"findings"`
	// Smells zijn de oordelen van Claude over de smells van het item (QueueItem.Smells), op nummer van
	// het teken vanaf 1. Een teken zonder oordeel staat er niet in; zonder smells is dit leeg.
	Smells []QueueSmellVerdict `json:"smells"`
}

// QueueSmellVerdict is wat Claude vond van één smell. Het blokkeert niets: het staat bij het teken in
// het dossier en op de kaart.
type QueueSmellVerdict struct {
	// Smell is het nummer van het teken in QueueItem.Smells, vanaf 1.
	Smell int `json:"smell"`
	// Warranted zegt dat het teken terecht is: de agent legde de lat echt lager. Anders is het onschuldig.
	Warranted bool   `json:"warranted"`
	Reason    string `json:"reason"`
}

// QueueFinding is één punt uit de review.
type QueueFinding struct {
	// Severity is error, warning of info.
	Severity string `json:"severity"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

// MergeQueueList is de merge-wachtrij van een repository.
type MergeQueueList struct {
	// Base is de branch waarin gemerged wordt: die van de tab.
	Base string `json:"base"`
	// TestCommand draait op elke proef-merge; leeg betekent geen tests.
	TestCommand string `json:"testCommand"`
	// TestEnvironment is waar het testcommando draait; WSLSupported zegt of WSL daar hier kan
	// (alleen in de desktop-app op Windows, zie UseWSL).
	TestEnvironment settings.TestEnvironment `json:"testEnvironment"`
	WSLSupported    bool                     `json:"wslSupported"`
	// AutoFeedback is hoe vaak de wachtrij een fout hoogstens vanzelf aan de agent doorgeeft; 0 is
	// uit.
	AutoFeedback int `json:"autoFeedback"`
	// TestRound is de geplande testronde op main: "" (uit), "nightly" of "weekly" (test_round.go).
	TestRound string `json:"testRound"`
	// NightOnly is of de wachtrij alleen in het nachtvenster test (merge_queue_night.go).
	NightOnly bool `json:"nightOnly"`
	// SkipRetest is of een klaar item na Land blijft staan als zijn merge schoon past en zijn
	// bestanden niet overlappen met die van het gelande item.
	SkipRetest bool `json:"skipRetest"`
	// SpeculativeDepth is hoeveel items tegelijk testen, elk op de proef-merge van het vorige (merge_queue_speculative.go); 1 is uit.
	SpeculativeDepth int `json:"speculativeDepth"`
	// SecretSmell is of de wachtrij een zekere vondst van de geheimenscan als smell "possible secret" meldt.
	// Standaard aan.
	SecretSmell bool `json:"secretSmell"`
	// QuickRound is of de wachtrij eerst de Go-tests draait die bij de wijziging horen, vóór het volledige testcommando. Standaard uit.
	QuickRound bool        `json:"quickRound"`
	Items      []QueueItem `json:"items"`
}

// TestCommands bewaart per repository het testcommando; in de desktop-app de instellingen.
type TestCommands interface {
	TestCommand(repository string) (string, error)
	SetTestCommand(repository, command string) error
}

// CommandRunner draait command via de shell in dir, met out voor stdout en stderr. Een fout is
// er alleen als het commando niet kon starten of afgebroken werd; anders zegt exitCode het.
type CommandRunner func(ctx context.Context, dir, command string, out io.Writer) (exitCode int, err error)

// BranchReviewer laat Claude nakijken wat head sinds base veranderde; in de desktop-app het
// assistant-pakket. Een fout, zoals geen API-sleutel, betekent geen review.
type BranchReviewer interface {
	ReviewBranch(ctx context.Context, root, base, head, branch string, smells []QueueSmell) (QueueReview, error)
}

const (
	// MaxTestCommand is hoe lang een testcommando mag zijn.
	MaxTestCommand = 500
	// testTimeout is hoe lang het testcommando hoogstens loopt.
	testTimeout = 20 * time.Minute
	// maxTestOutput: zoveel van het eind van de uitvoer bewaart de wachtrij.
	maxTestOutput = 64 << 10
)

// MergeQueue zet agent-branches één voor één klaar om te mergen, zonder iets aan de branch of de
// werkmap van de agent te veranderen: een proef-merge op de basis (TrialMerge), daarop het
// testcommando in een tijdelijke worktree, en een review door Claude. Land zet daarna precies die
// geteste commit in de basis, met een fast-forward. Verschuift de basis of de branch intussen,
// dan begint het item opnieuw.
//
// Een agent komt in de rij met Enqueue, of vanzelf als hij via report_status done meldt.
type MergeQueue struct {
	workspace *Workspace
	worktrees *WorktreeService
	tests     TestCommands
	run       CommandRunner
	// wsl start wsl.exe voor een testcommando in WSL (wsl.go); nil als dat hier niet kan. UseWSL
	// zet hem.
	wsl WSLRunner
	// wslDir vertaalt een map naar zijn pad in WSL; nil is wslPath. Tests op Linux geven een eigen
	// vertaling: daar is de tijdelijke map geen Windows-pad.
	wslDir   func(dir string) (string, error)
	review   BranchReviewer
	notifier Notifier
	// messages maakt het bericht van de proef-merges uit het merge-dossier; nil geeft het bericht
	// van git. NewDossierService zet hem.
	messages *DossierService
	// lessons legt afwijzingen vast (zie lessons.go); nil legt niets vast. NewLessonService zet hem.
	lessons *LessonService
	// skip zegt van welke worktrees een done-melding niet in de rij komt (de tegenspeler, 68); nil
	// zet ze allemaal in de rij.
	skip func(path string) bool
	// adversary geeft wat een tegenspeler van een branch vond, als poort voor Land; nil zonder tegenspeler.
	adversary AdversaryGate
	// packages zoekt nieuwe pakketten op verzoek op (queue_package_check.go).
	packages packageCheck
	// vulnerabilities is de lokale kopie van de OSV-database (queue_vulnerability_check.go).
	vulnerabilities *osv.Store

	// now is de klok; de tests zetten hem.
	now func() time.Time

	mu     sync.Mutex
	queues map[string]*repoQueue
	// finished krijgt elk item waarvan de proef klaar is (zie onFinished).
	finished listeners[func(QueueItem)]
	// landed krijgt elke branch die net landde, met de repository en de branch waar hij op kwam (zie onLanded).
	landed listeners[func(root, base string, item QueueItem)]
	// rejected krijgt de worktree van elke branch die de gebruiker uit de wachtrij afwees (zie onRejected).
	rejected listeners[func(path string)]

	// outcomes is per worktree wat er met zijn branch gebeurde (landde hij, faalde Land) tot een wachtende agent het hoort, en
	// waiters hoeveel agents nu op die worktree wachten (queue_events.go). Onder mu.
	outcomes map[string]queueOutcome
	waiters  map[string]int
	// graceNotQueued zet notQueuedGrace; nil is de standaard. Alleen de tests zetten hem.
	graceNotQueued *time.Duration
	// wake sluit bij elke verandering van de wachtrij en is dan nieuw; onder wakeMu, want announce roept hem aan zonder mu.
	wakeMu sync.Mutex
	wake   chan struct{}
}

// onFinished laat fn aanroepen als de proef van een item klaar is: ready, conflict of failed.
func (q *MergeQueue) onFinished(fn func(QueueItem)) {
	q.finished.add(fn)
}

// onLanded laat fn aanroepen als een branch landde, met de repository, de branch waar hij op kwam en het item. Dat gebeurt naast
// Land: de gebruiker wacht er niet op.
func (q *MergeQueue) onLanded(fn func(root, base string, item QueueItem)) {
	q.landed.add(fn)
}

// onRejected laat fn aanroepen als de gebruiker een branch uit de wachtrij afwees (Reject), met het pad van zijn worktree.
func (q *MergeQueue) onRejected(fn func(path string)) {
	q.rejected.add(fn)
}

// announceRejected meldt wie meeluistert dat de branch van de worktree op path is afgewezen (zie onRejected).
func (q *MergeQueue) announceRejected(path string) {
	for _, fn := range q.rejected.all() {
		fn(path)
	}
}

// repoQueue is de wachtrij van één repository, op de sleutel van zijn hoofdwerkmap.
type repoQueue struct {
	// main is de hoofdwerkmap; root een open repository om git in te draaien.
	main, root string
	items      []*queueEntry
	// running telt de rondes die nu testen, en slots zegt welke proefmappen daarvoor in gebruik zijn (zie speculativeSlot).
	running int
	slots   [MaxSpeculativeDepth]bool
}

type queueEntry struct {
	item QueueItem
	// generation gaat omhoog als het item opnieuw begint of weggaat: een uitslag van een oudere
	// generatie telt dan niet meer.
	generation int
	cancel     context.CancelFunc
	// reviewCancel stopt de review, die na de tests doorloopt; hij leeft dus langer dan cancel.
	reviewCancel context.CancelFunc
	// message is het merge-commitbericht dat de gebruiker koos; leeg laat de app het voorstellen.
	message string
	// sent telt de opdrachten die de wachtrij vanzelf gaf; fresh is waar zolang de agent sinds de
	// laatste daarvan weer done meldde (of de gebruiker hem opnieuw in de rij zette).
	sent  int
	fresh bool
	// handed: de laatste opdracht van de wachtrij ging naar een agent die met wait_for_queue_event wachtte, en is nog niet door hem
	// opgehaald (zie sendAuto).
	handed bool
	// parent is het item waarop de proef-merge van dit item steunt (QueueItem.Behind); nil is de basis. parentGen is zijn generatie
	// toen dat besloten werd: is die anders, dan is het item intussen opnieuw begonnen en klopt deze proef niet meer.
	parent    *queueEntry
	parentGen int
	// now: de gebruiker koos "Test now": dit item test ook buiten het nachtvenster. Een nieuwe commit of Retry wist het.
	now bool
	// slot is de proefmap van de lopende ronde; deferred zegt dat de uitslag voorlopig was en de melding ervan nog moet.
	slot     int
	deferred bool
}

// NewMergeQueue maakt een MergeQueue. run is nil voor de standaardshell zonder Job object; review
// nil betekent geen review. Meldt een agent done met report_status, dan komt hij in de rij.
func NewMergeQueue(workspace *Workspace, worktrees *WorktreeService, statuses *AgentStatuses, tests TestCommands, run CommandRunner, review BranchReviewer, notifier Notifier) *MergeQueue {
	if run == nil {
		run = runShell
	}
	q := &MergeQueue{
		workspace: workspace,
		worktrees: worktrees,
		tests:     tests,
		run:       run,
		review:    review,
		notifier:  notifierOrSilent(notifier),
		queues:    map[string]*repoQueue{},
		packages:  newPackageCheck(),
		now:       time.Now,

		vulnerabilities: newVulnerabilityStore(),
	}
	if statuses != nil {
		statuses.onDone(q.agentDone)
	}
	if worktrees != nil {
		worktrees.queued = q.holds
		worktrees.awaited = q.waiting
	}

	return q
}

// List geeft de wachtrij van de repository in root. Klopt een uitslag niet meer, omdat de basis
// of de branch van de agent intussen verschoof, dan begint dat item opnieuw.
func (q *MergeQueue) List(ctx context.Context, root string) (MergeQueueList, error) {
	rq, head, err := q.queueOf(ctx, root)
	if err != nil {
		return MergeQueueList{}, err
	}

	command, _ := q.testCommand(rq.main)         //nolint:errcheck // Zonder instellingen: geen tests.
	environment, _ := q.testEnvironment(rq.main) //nolint:errcheck // Zie hierboven: dan de shell van de app.
	worktrees, err := q.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return MergeQueueList{}, toError(err)
	}

	q.mu.Lock()
	changed := false
	kept := rq.items[:0]
	for _, entry := range rq.items {
		wt, ok := findWorktreeIn(worktrees, entry.item.Path)
		if !ok || wt.Prunable {
			// De worktree is weg: dan ook uit de rij.
			entry.stop()
			changed = true

			continue
		}
		// Alleen een uitslag kan verouderen. Verschuift er iets terwijl een item test, dan ziet
		// de volgende List dat aan de uitslag, die Base en Head van tijdens de test heeft.
		// Een item dat op een voorganger steunt (merge_queue_speculative.go) heeft de proef-merge van die voorganger als basis.
		if entry.hasResult() && ((entry.parent == nil && entry.item.Base != head.Commit) || entry.item.Head != wt.Head) {
			entry.restart()
			changed = true
		}
		kept = append(kept, entry)
	}
	rq.items = kept
	if q.reconcileChains(rq) {
		changed = true
	}
	q.markNightWaits(rq)
	list := MergeQueueList{
		Base:             head.Branch,
		TestCommand:      command,
		TestEnvironment:  environment,
		WSLSupported:     q.wsl != nil,
		AutoFeedback:     q.autoAttempts(rq.main),
		SkipRetest:       q.skipRetest(rq.main),
		NightOnly:        q.nightOnly(rq.main),
		TestRound:        q.testRoundMode(rq.main),
		SpeculativeDepth: q.speculativeDepth(rq.main),
		SecretSmell:      q.secretSmell(rq.main),
		QuickRound:       q.quickRoundOn(rq.main),
		Items:            snapshot(rq.items),
	}
	q.mu.Unlock()

	for i := range list.Items {
		if !list.SecretSmell {
			list.Items[i].Smells = withoutSecretSmells(list.Items[i].Smells)
		}
		list.Items[i].Feedback = feedbackPrompt(list.Items[i], list.Base, "")
		if q.adversary != nil && list.Items[i].State == QueueReady {
			list.Items[i].Adversary = q.adversary(ctx, root, list.Items[i].Path, list.Items[i].Head)
		}
	}

	if changed {
		q.changed(rq)
	}

	return list, nil
}

// Enqueue zet de worktree op path achteraan in de wachtrij. Hij moet een branch hebben met eigen
// commits die nog niet in de basis zitten. Staat hij er al, dan begint hij opnieuw.
func (q *MergeQueue) Enqueue(ctx context.Context, root, path string) error {
	rq, head, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	if head.Branch == "" || head.Detached {
		return &Error{Code: CodeDetached, Detail: "merge into a branch: the tab has no branch"}
	}

	wt, err := q.worktrees.find(ctx, root, path)
	if err != nil {
		return err
	}
	switch {
	case wt.Prunable:
		return &Error{Code: CodeNotFound, Detail: wt.Path}
	case samePath(wt.Path, rq.main) || samePath(wt.Path, root):
		return invalidArgument("the worktree of the base branch cannot be merged into itself")
	case wt.Branch == "":
		return invalidArgument("the worktree has no branch: " + filepath.Base(wt.Path))
	}
	if err := q.worktrees.requireParentMerged(ctx, root, wt.Branch); err != nil {
		return err
	}
	ahead, _, err := q.workspace.git.Divergence(ctx, root, head.Commit, wt.Head)
	if err != nil {
		return toError(err)
	}
	if ahead == 0 {
		return &Error{Code: CodeNothingToMerge, Detail: wt.Branch}
	}
	if empty, err := q.workspace.git.AddsNothing(ctx, root, head.Commit, wt.Head); err == nil && empty {
		return &Error{Code: CodeMergeAddsNothing, Detail: wt.Branch}
	}

	q.mu.Lock()
	// Een nieuwe ronde: wat er met een vorige gebeurde, is geen nieuws meer.
	q.forgetOutcome(wt.Path)
	if entry := rq.find(wt.Path); entry != nil {
		entry.restart()
		entry.fresh = true
	} else {
		rq.items = append(rq.items, &queueEntry{fresh: true, item: QueueItem{
			Path:      wt.Path,
			Name:      filepath.Base(wt.Path),
			Branch:    wt.Branch,
			State:     QueueWaiting,
			Conflicts: []string{},
			Smells:    []QueueSmell{},
			RoundTips: []string{},
			Behind:    []string{},
			QueuedAt:  time.Now(),
		}})
	}
	q.mu.Unlock()

	q.changed(rq)

	return nil
}

// Remove haalt de worktree op path uit de wachtrij; loopt zijn test nog, dan stopt die.
func (q *MergeQueue) Remove(ctx context.Context, root, path string) error {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}

	q.mu.Lock()
	entry := rq.find(path)
	if entry != nil {
		entry.stop()
		rq.items = slices.DeleteFunc(rq.items, func(e *queueEntry) bool { return e == entry })
	}
	q.mu.Unlock()

	if entry == nil {
		return &Error{Code: CodeNotFound, Detail: path}
	}
	q.changed(rq)

	return nil
}

// Retry laat de worktree op path opnieuw klaarzetten, bijvoorbeeld na een gerepareerde test.
func (q *MergeQueue) Retry(ctx context.Context, root, path string) error {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}

	q.mu.Lock()
	entry := rq.find(path)
	if entry != nil {
		entry.restart()
		// De gebruiker greep in: de teller van de automatische opdrachten begint opnieuw.
		entry.sent = 0
	}
	q.mu.Unlock()

	if entry == nil {
		return &Error{Code: CodeNotFound, Detail: path}
	}
	q.changed(rq)

	return nil
}

// Land zet de geteste proef-merge van de worktree op path in de basis: een fast-forward naar
// precies die commit, zodat in de basis komt wat getest is. Dat kan alleen als het item klaar is
// en de basis en de branch sindsdien niet verschoven; anders begint het opnieuw. Undo kan het
// terugdraaien, zoals elke merge. Vond een tegenspeler een test die op deze branch faalt, dan weigert Land met CodeQueueAdversary;
// LandAnyway is de keuze van de gebruiker om het toch te doen.
func (q *MergeQueue) Land(ctx context.Context, root, path string) error {
	return q.land(ctx, root, path, false)
}

// landItem is Land, met of zonder de poort van de tegenspeler. Het geeft het item dat het probeerde te landen (leeg als het er
// niet stond), voor wat land van de uitslag onthoudt.
func (q *MergeQueue) landItem(ctx context.Context, root, path string, anyway bool) (QueueItem, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return QueueItem{}, err
	}

	q.mu.Lock()
	entry := rq.find(path)
	var item QueueItem
	if entry != nil {
		item = entry.item
	}
	q.mu.Unlock()

	switch {
	case entry == nil:
		return item, &Error{Code: CodeNotFound, Detail: path}
	case item.State != QueueReady:
		return item, &Error{Code: CodeQueueNotReady, Detail: string(item.State)}
	case len(item.Behind) > 0:
		// Getest op de proef-merge van een voorganger: eerst die, anders landt iets buiten de volgorde.
		return item, &Error{Code: CodeQueueNotReady, Detail: "waiting for " + item.Behind[0]}
	}
	if !anyway && q.adversary != nil {
		if found := q.adversary(ctx, root, path, item.Head); found != nil && found.Blocking {
			return item, &Error{Code: CodeQueueAdversary, Detail: item.Branch}
		}
	}

	release, err := q.workspace.acquire(root)
	if err != nil {
		return item, err
	}
	defer release()

	if op, err := q.workspace.operation(ctx, root); err != nil {
		return item, toError(err)
	} else if op.Kind != git.OperationNone {
		return item, &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}

	before, err := q.workspace.git.Head(ctx, root)
	if err != nil {
		return item, toError(err)
	}
	wt, err := q.worktrees.find(ctx, root, path)
	if err != nil {
		return item, err
	}
	if before.Commit != item.Base || wt.Head != item.Head {
		// Intussen verschoven: wat klaarstaat, is niet meer wat er zou landen.
		q.mu.Lock()
		entry.restart()
		q.mu.Unlock()
		q.changed(rq)

		return item, &Error{Code: CodeQueueStale, Detail: item.Branch}
	}

	// Wat na deze landing mag blijven staan, moet nu beoordeeld worden: de nieuwe basis is item.Merge.
	kept := q.keepable(ctx, root, rq, item)

	err = q.workspace.conflictOr(ctx, root, q.workspace.git.FastForward(ctx, root, item.Merge))
	q.workspace.afterOperation(ctx, root, UndoMerge, "Merged \""+item.Branch+"\" into "+headLabel(before), before, err)
	if err != nil {
		return item, toError(err)
	}

	// Gemerged: uit de rij. De rest is tegen de oude basis getest en begint opnieuw, behalve wat de
	// gebruiker liet staan als het schoon past en niet overlapt (SkipRetest).
	q.mu.Lock()
	// Wat op dit item steunde, steunt nu op de basis zelf: dat blijft staan, ook als het nog test (merge_queue_speculative.go).
	adopted := q.adoptChildren(rq, entry, item)
	// Tegelijk met het verdwijnen uit de rij, anders ziet een wachtende agent hem even nergens (queue_events.go).
	q.setOutcome(item.Path, queueOutcome{kind: EventKindMerged, branch: item.Branch, base: before.Branch, head: item.Head})
	entry.stop()
	rq.items = slices.DeleteFunc(rq.items, func(e *queueEntry) bool { return e == entry })
	q.settleAfterLand(rq, item, kept, adopted)
	released := q.releaseProvisional(rq, adopted)
	q.mu.Unlock()

	q.announceReleased(rq, released)
	q.recordLandedSmells(ctx, root, rq.main, item)
	// Naast Land: wie meeluistert vraagt git van alles, en de gebruiker wacht hier niet op.
	for _, fn := range q.landed.all() {
		go fn(root, before.Branch, item)
	}
	q.changed(rq)

	return item, nil
}

// TestCommand is het testcommando van de repository in root; leeg als er geen is.
func (q *MergeQueue) TestCommand(ctx context.Context, root string) (string, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return "", err
	}

	return q.testCommand(rq.main)
}

// SetTestCommand bewaart het testcommando van de repository in root; leeg betekent geen tests.
// Het geldt voor alles wat daarna klaargezet wordt; wat al klaarstaat, begint opnieuw.
func (q *MergeQueue) SetTestCommand(ctx context.Context, root, command string) error {
	command = strings.TrimSpace(command)
	if err := validTestCommand(command); err != nil {
		return err
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	if q.tests == nil {
		return &Error{Code: CodeUnsupported, Detail: "test commands are only possible in the desktop app"}
	}
	if err := q.tests.SetTestCommand(rq.main, command); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	q.mu.Lock()
	for _, entry := range rq.items {
		if entry.item.State != QueueWaiting {
			entry.restart()
		}
	}
	q.mu.Unlock()
	q.changed(rq)

	return nil
}

func validTestCommand(command string) error {
	if len(command) > MaxTestCommand {
		return invalidArgument(fmt.Sprintf("the test command is longer than %d characters", MaxTestCommand))
	}
	if strings.ContainsFunc(command, unicode.IsControl) {
		return invalidArgument("the test command must be one line")
	}

	return nil
}

func (q *MergeQueue) testCommand(main string) (string, error) {
	if q.tests == nil {
		return "", nil
	}

	return q.tests.TestCommand(main)
}

// agentDone zet een agent die done meldde in de rij van zijn repository. Lukt dat niet, omdat hij
// niets te mergen heeft, in de hoofdwerkmap werkt of niet onder .claude/worktrees staat, dan gebeurt er niets.
func (q *MergeQueue) agentDone(path string) {
	if q.skip != nil && q.skip(path) {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	root, worktree := q.workspace.worktreeOf(ctx, path)
	if root == "" || q.worktrees == nil {
		return
	}
	// Alleen een agent-worktree gaat vanzelf in de rij: een done-melding komt van een MCP-client en start het testcommando op
	// die branch. Een worktree die de gebruiker zelf uitcheckte (een PR ter review) zet hij met de hand in de rij.
	if _, _, err := FindAgentWorktree(ctx, q.worktrees, root, worktree); err != nil {
		return
	}
	_ = q.Enqueue(ctx, root, worktree) //nolint:errcheck // Zie hierboven: dan niet in de rij.
}

// queueOf is de wachtrij van de repository in root, en de HEAD van root.
func (q *MergeQueue) queueOf(ctx context.Context, root string) (*repoQueue, git.Head, error) {
	main, err := q.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, git.Head{}, err
	}
	head, err := q.workspace.git.Head(ctx, root)
	if err != nil {
		return nil, git.Head{}, toError(err)
	}

	key := pathKey(main)

	q.mu.Lock()
	defer q.mu.Unlock()
	rq := q.queues[key]
	if rq == nil {
		rq = &repoQueue{main: main}
		q.queues[key] = rq
	}
	rq.root = root

	return rq, head, nil
}

// announce meldt de frontend dat de rij veranderde.
func (q *MergeQueue) announce(rq *repoQueue) {
	events.MergeQueueChangedEvent.Emit(q.notifier, events.MainPath(rq.main))
	q.broadcast()
}

// changed is announce, en zet daarna de planner aan het werk als er iets wacht.
func (q *MergeQueue) changed(rq *repoQueue) {
	q.announce(rq)
	q.schedule(rq)
}

// pendingReview is een review die nog loopt nadat prepare klaar is.
type pendingReview struct {
	done <-chan reviewResult
}

type reviewResult struct {
	review *QueueReview
	ms     int64
}

// awaitReview zet de uitslag van de review bij het item, als dat item nog hetzelfde is. Dat het
// item al ready was, verandert niet: een review met bevindingen houdt Land niet tegen, de UI vraagt
// er een bevestiging bij.
func (q *MergeQueue) awaitReview(rq *repoQueue, entry *queueEntry, generation int, pending *pendingReview) {
	result := <-pending.done

	q.mu.Lock()
	current := entry.generation == generation && slices.Contains(rq.items, entry)
	if current {
		entry.item.Review = result.review
		entry.item.ReviewMs = result.ms
		entry.item.ReviewState = ReviewDone
		if result.review == nil {
			entry.item.ReviewState = ReviewFailed
		}
		entry.reviewCancel = nil
	}
	q.mu.Unlock()

	if current {
		q.announce(rq)
	}
}

// prepare maakt de proef-merge van item op de basis van root, zoekt daarin naar tekenen dat de
// agent de lat lager legde, draait het testcommando en laat Claude het nakijken. Het geeft het item
// zoals het na de tests is. De review loopt in reviewCtx door als hij nog bezig is: dan staat de
// uitslag in het tweede resultaat (en ReviewState op running), en wacht prepare er niet op.
func (q *MergeQueue) prepare(ctx, reviewCtx context.Context, main, root string, item QueueItem, spec specStart) (QueueItem, *pendingReview) {
	item.Test, item.QuickTest, item.Review, item.Error, item.Merge = nil, nil, nil, "", ""
	item.Coverage = nil
	item.ReviewState, item.ReviewMs = ReviewNone, 0
	item.Conflicts, item.Smells = []string{}, []QueueSmell{}
	fail := func(err error) (QueueItem, *pendingReview) {
		return item.failed(err), nil
	}

	runner := q.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return fail(err)
	}
	wt, err := q.worktrees.find(ctx, root, item.Path)
	if err != nil {
		return fail(err)
	}
	item.Base, item.Head = head.Commit, wt.Head
	if spec.base != "" {
		// De merge-trein: de proef-merge van de voorganger is de basis van deze proef.
		item.Base = spec.base
	}
	item.RoundTips = withRoundTip(item.RoundTips, wt.Head)

	// Intussen kan de basis hetzelfde hebben gekregen, zoals door een voorganger in de rij.
	if empty, err := runner.AddsNothing(ctx, root, item.Base, item.Head); err == nil && empty {
		item.State = QueueFailed
		item.Error = "The branch adds nothing: its content is already in the base branch. There is nothing to test or land."

		return item, nil
	}

	merge, conflicts, err := q.trialMerge(ctx, root, &item)
	switch {
	case err != nil:
		return fail(err)
	case len(conflicts) > 0:
		item.State = QueueConflict
		item.Conflicts = conflicts

		return item, nil
	}
	item.Merge = merge
	if spec.published != nil {
		// De volgende in de rij kan nu op deze proef-merge steunen, ook al lopen de tests nog.
		spec.published(item)
	}

	// Tekenen dat de agent de lat lager legde: alleen git, dus snel. Faalt git hier, dan zijn er
	// geen; de tests en de review zeggen dan genoeg.
	if smells, err := findSmells(ctx, runner, root, item.Base, merge, q.secretSmell(main)); err == nil {
		item.Smells = smells
	}

	// De review loopt naast de tests, maar houdt het item niet tegen: de tests bepalen of het ready
	// is, de review komt er daarna bij (awaitReview).
	var pending *pendingReview
	if q.review != nil {
		done := make(chan reviewResult, 1)
		pending = &pendingReview{done: done}
		item.ReviewState = ReviewRunning
		branch, smells := item.Branch, slices.Clone(item.Smells)
		go func() {
			start := time.Now()
			result := reviewResult{}
			if review, err := q.review.ReviewBranch(reviewCtx, root, head.Commit, wt.Head, branch, smells); err == nil {
				result.review = &review
			}
			result.ms = time.Since(start).Milliseconds()
			done <- result
		}()
	}

	command, err := q.testCommand(main)
	if err == nil && command != "" {
		// De snelle ronde eerst, als de gebruiker die aanzette: faalt hij, dan hoeft de volledige set niet meer.
		if quick := q.quickRound(ctx, main, root, item); quick != nil {
			item.QuickTest = quick
			if !quick.Passed {
				item.Test = quick
				item.State = QueueFailed

				return item, pending
			}
		}

		// Een fout hier ligt niet aan de branch, zoals WSL dat ontbreekt: die staat op de kaart als
		// Error, en gaat niet als falende test naar de agent.
		var test QueueTest
		var coverage *coverageRun
		if reports := q.coverageReports(main); len(reports) > 0 {
			// Een testvangnet verandert alleen tests: daar telt de dekking van alle app-code (119).
			coverage = &coverageRun{reports: reports, whole: q.workspace.safetyNetOf(ctx, root, item.Branch) != ""}
		}
		if test, err = q.runTests(ctx, main, root, merge, command, coverage); err == nil {
			item.Test = &test
			item.Coverage = q.coverageOf(ctx, root, item.Base, merge, coverage)
		}
	}
	if err != nil {
		return item.failed(err), pending
	}
	if item.Test != nil && !item.Test.Passed {
		item.State = QueueFailed

		return item, pending
	}
	item.State = QueueReady

	return item, pending
}

// failed is item als QueueFailed, met err als reden.
func (item QueueItem) failed(err error) QueueItem {
	item.State = QueueFailed
	item.Error = err.Error()

	return item
}

// runTests draait command in een tijdelijke worktree met de proef-merge, en ruimt die daarna op;
// in de shell van de app, of in WSL als de repository met hoofdwerkmap main dat zo heeft (zie
// wsl.go: daar in een kopie op het Linux-bestandssysteem). Een fout zegt dat er niet getest kon
// worden om iets buiten de branch: WSL of de gekozen distributie ontbreekt, of de instellingen
// zijn niet te lezen.
func (q *MergeQueue) runTests(ctx context.Context, main, root, merge, command string, coverage *coverageRun) (QueueTest, error) {
	environment, err := q.testEnvironment(main)
	if err != nil {
		return QueueTest{}, err
	}
	// Eerst kijken of WSL er is: dan hoeft er niet voor niets uitgecheckt te worden.
	if environment.WSL {
		if err := q.wslReady(ctx, environment.Distro); err != nil {
			return QueueTest{}, err
		}
	}

	test := QueueTest{Command: command, ExitCode: -1, WSL: environment.WSL, Distro: environment.Distro}
	out := &tailWriter{limit: maxTestOutput}

	checkout := time.Now()
	lease, err := q.leaseTrial(ctx, environment, main, root, merge)
	test.CheckoutMs = time.Since(checkout).Milliseconds()
	if err != nil {
		test.Output = "Could not check out the trial merge: " + err.Error()

		return test, nil
	}
	defer lease.release()

	var reports []string
	if coverage != nil {
		coverage.prepare(lease.dir)
		reports = coverage.reports
	}

	testCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	start := time.Now()
	var code int
	if lease.persistent {
		code, err = q.runPersistentIn(testCtx, environment, lease.dir, command, out, lease.keptCaches, reports...)
	} else {
		code, err = q.runTrialIn(testCtx, environment, lease.dir, command, out, reports...)
	}
	if coverage != nil {
		coverage.read(lease.dir)
	}
	test.DurationMs = time.Since(start).Milliseconds()
	test.ExitCode = code
	test.TimedOut = errors.Is(testCtx.Err(), context.DeadlineExceeded)
	test.Passed = err == nil && code == 0
	if err != nil && !test.TimedOut {
		fmt.Fprintf(out, "\n%s\n", err)
	}
	if test.TimedOut {
		fmt.Fprintf(out, "\nStopped after %s.\n", testTimeout)
	}
	test.Output = out.String()

	return test, nil
}

// testCommit draait het testcommando van de repository op commit, voor de testronde van een backport (roadmap 86):
// dezelfde omgeving, dezelfde time-out en dezelfde uitslag als bij een proef-merge. Geen testcommando geeft nil.
func (q *MergeQueue) testCommit(ctx context.Context, root, commit string) (*QueueTest, error) {
	main, err := q.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, err
	}
	command, err := q.testCommand(main)
	if err != nil {
		return nil, toError(err)
	}
	if command == "" {
		return nil, nil //nolint:nilnil // Geen testcommando is geen fout; nil is "niet getest".
	}

	test, err := q.runTests(ctx, main, root, commit, command, nil)
	if err != nil {
		return nil, toError(err)
	}

	return &test, nil
}

// removeTrial haalt de tijdelijke worktree weg, ook als de context van de tests al voorbij is.
func (q *MergeQueue) removeTrial(root, dir string) {
	removeTrialWorktree(q.workspace.git, root, dir)
}

func removeTrialWorktree(runner *git.Runner, root, dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	if err := runner.ForceRemoveWorktree(ctx, root, dir); err != nil {
		_ = os.RemoveAll(dir)                //nolint:errcheck // Wat blijft staan, ruimt prune op.
		_ = runner.PruneWorktrees(ctx, root) //nolint:errcheck // Zie hierboven.
	}
}

// defaultTrialRoot is de map met de tijdelijke worktrees van de wachtrij, onder de tijdelijke map
// van het systeem. Een WorktreeService onthoudt hem in trials; tests geven elk hun eigen map, zodat
// ze naast elkaar kunnen lopen.
func defaultTrialRoot() string {
	return filepath.Join(os.TempDir(), "git-client-mx-trials")
}

// trialPath is een nieuwe, nog niet bestaande map onder trials.
func trialPath(trials string) (string, error) {
	return trialPathNamed(trials, "")
}

// trialPathNamed is trialPath met een voorvoegsel voor de mapnaam; backports gebruiken dat om hun
// worktrees van de gewone proeven te onderscheiden.
func trialPathNamed(trials, prefix string) (string, error) {
	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	if err := os.MkdirAll(trials, 0o700); err != nil {
		return "", err
	}

	return filepath.Join(trials, prefix+hex.EncodeToString(random[:])), nil
}

// isTrial zegt of path een tijdelijke worktree van de wachtrij is, met trials als hun map.
func isTrial(path, trials string) bool {
	return insidePath(path, trials) && !samePath(path, trials)
}

// staleTrialAge: zo oud is een tijdelijke worktree zeker een rest. Een proef leeft hoogstens het
// uitchecken, testTimeout en removeTrial (een minuut); de rest is marge voor het uitchecken van
// een grote repository. In WSL ruimt wslCopy met dezelfde leeftijd de kopieën van de proeven op.
const staleTrialAge = testTimeout + 10*time.Minute

// RemoveStaleTrials haalt de tijdelijke worktrees van de wachtrij weg die een eerder proces liet
// staan, en geeft hoeveel. Stopt de app terwijl een test loopt, dan komt removeTrial niet meer aan
// de beurt. Een losse functie en geen methode van MergeQueue: Wails zou die aan de frontend geven.
//
// De map is gedeeld: de app en de servermodus kunnen tegelijk testen, ook met een oudere build.
// Daarom telt alleen de leeftijd, niet wie de proef maakte: wat ouder is dan staleTrialAge, kan
// niet meer lopen. De wijzigingstijd van de map is nooit ouder dan het aanmaken, dus een lopende
// proef gaat nooit weg; een rest die nog te jong is, gaat bij de volgende start.
func RemoveStaleTrials(runner *git.Runner) int {
	return removeStaleTrials(runner, defaultTrialRoot())
}

// removeStaleTrials is RemoveStaleTrials voor de proeven in de map trials.
func removeStaleTrials(runner *git.Runner, trials string) int {
	entries, err := os.ReadDir(trials)
	if err != nil {
		return 0
	}

	removed := 0
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || !entry.IsDir() || time.Since(info.ModTime()) < staleTrialAge {
			continue
		}
		// Een blijvende proef-worktree is geen rest zolang hij gebruikt wordt (zie persistentTrialAge).
		if strings.HasPrefix(entry.Name(), persistentTrialPrefix) && time.Since(info.ModTime()) < persistentTrialAge {
			continue
		}
		dir := filepath.Join(trials, entry.Name())
		// Een backport met een conflict wacht op de gebruiker, hoe oud ook: de dialoog biedt het opruimen
		// aan. Alleen een map zonder werkende worktree erin is een rest.
		if strings.HasPrefix(entry.Name(), backportDirPrefix) && trialRepository(dir) != "" {
			continue
		}
		if root := trialRepository(dir); root != "" {
			removeTrialWorktree(runner, root, dir)
		} else {
			_ = os.RemoveAll(dir) //nolint:errcheck // Wat blijft staan, komt bij de volgende start terug.
		}
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			removed++
		}
	}

	return removed
}

// trialRepository is de hoofdwerkmap van de repository waar de tijdelijke worktree dir bij hoort,
// uit zijn .git-bestand ("gitdir: <repo>/.git/worktrees/<naam>"). Leeg als dat niet te lezen is,
// of als de repository geen gewone .git-map heeft; dan blijft het bij de map weghalen, en ruimt git
// zijn eigen administratie later op (worktree prune).
func trialRepository(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, ".git"))
	if err != nil {
		return ""
	}
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir: ")
	if !ok || gitdir == "" {
		return ""
	}
	// Met worktree.useRelativePaths (git 2.48) staat er een pad vanaf de worktree.
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(dir, gitdir)
	}

	common := filepath.Dir(filepath.Dir(filepath.Clean(gitdir)))
	if filepath.Base(common) != ".git" || filepath.Base(filepath.Dir(filepath.Clean(gitdir))) != "worktrees" {
		return ""
	}

	return filepath.Dir(common)
}

func (rq *repoQueue) find(path string) *queueEntry {
	for _, entry := range rq.items {
		if samePath(entry.item.Path, path) {
			return entry
		}
	}

	return nil
}

// hasResult zegt of het item klaargezet is: klaar, met een conflict, of gefaald.
func (e *queueEntry) hasResult() bool {
	return e.item.State == QueueReady || e.item.State == QueueConflict || e.item.State == QueueFailed
}

// restart zet het item terug in de rij; een lopende test stopt, en zijn uitslag telt niet meer.
func (e *queueEntry) restart() {
	e.stop()
	e.item.State = QueueWaiting
	e.item.Head, e.item.Base, e.item.Merge, e.item.Message, e.item.Error = "", "", "", "", ""
	e.item.Conflicts, e.item.Smells = []string{}, []QueueSmell{}
	e.item.Behind, e.parent, e.deferred, e.handed = []string{}, nil, false, false
	e.item.Test, e.item.Review, e.item.Coverage = nil, nil, nil
	e.item.ReviewState, e.item.ReviewMs = ReviewNone, 0
	e.item.SkippedRetestAfter = ""
	e.item.StartedAt = time.Time{}
	e.now = false
}

// stop breekt een lopende test af en maakt elke uitslag van nu oud.
func (e *queueEntry) stop() {
	e.generation++
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	if e.reviewCancel != nil {
		e.reviewCancel()
		e.reviewCancel = nil
	}
}

func snapshot(entries []*queueEntry) []QueueItem {
	items := make([]QueueItem, 0, len(entries))
	for _, entry := range entries {
		item := entry.item
		item.AutoSent = entry.sent
		items = append(items, item)
	}

	return items
}

func findWorktreeIn(worktrees []git.Worktree, path string) (git.Worktree, bool) {
	for _, wt := range worktrees {
		if samePath(wt.Path, path) {
			return wt, true
		}
	}

	return git.Worktree{}, false
}

// tailWriter onthoudt alleen het eind van wat erin geschreven wordt.
type tailWriter struct {
	mu    sync.Mutex
	limit int
	buf   []byte
	cut   bool
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.buf = append(w.buf, p...)
	if len(w.buf) > 2*w.limit {
		w.buf = append([]byte(nil), w.buf[len(w.buf)-w.limit:]...)
		w.cut = true
	}

	return len(p), nil
}

func (w *tailWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	text := w.buf
	cut := w.cut
	if len(text) > w.limit {
		text = text[len(text)-w.limit:]
		cut = true
	}
	if cut {
		return "…\n" + strings.ToValidUTF8(string(text), "")
	}

	return string(text)
}

// maxRoundTips is hoeveel rondes de wachtrij per item onthoudt.
const maxRoundTips = 20

// withRoundTip voegt tip als nieuwste ronde toe, tenzij de laatste ronde dezelfde tip had (een Retry zonder nieuwe commit is geen
// nieuwe ronde om mee te vergelijken). Het geeft een nieuw slice, zodat een kopie van het item niet meeverandert.
func withRoundTip(tips []string, tip string) []string {
	if len(tips) > 0 && tips[len(tips)-1] == tip {
		return tips
	}

	out := append(slices.Clone(tips), tip)
	if len(out) > maxRoundTips {
		out = out[len(out)-maxRoundTips:]
	}

	return out
}
