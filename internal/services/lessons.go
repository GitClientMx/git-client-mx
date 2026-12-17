package services

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Afwijzingen worden regels (docs/ONTWIKKELEN.md, 62): de app noteert wat de gebruiker niet goed
// vond aan het werk van een agent, en laat zien wat er herhaald wordt. Dat is de eerste stap, en
// die kent geen Claude: gebeurtenissen met dezelfde smell of hetzelfde bestand vormen een
// kandidaat-regel. Het voorstel voor CLAUDE.md komt van internal/assistant, op verzoek.
//
// De gebeurtenissen staan lokaal in de instellingen van de app, per repository, net als de
// grenzen voor agents: ze gaan nergens heen en komen niet in de repository.

const (
	// LessonRejected is een branch die de gebruiker uit de wachtrij afwees (Reject).
	LessonRejected = "rejected"
	// LessonRepair is een herstelronde die de gebruiker toelichtte: wat de agent verkeerd deed.
	LessonRepair = "repair"
	// LessonSmell is een branch die landde terwijl de wachtrij er smells in zag: de gebruiker klikte ze
	// niet weg en liet ze toch binnen. Er is geen tekst van de gebruiker; de smells en bestanden zijn de bron.
	LessonSmell = "smell"
	// LessonComment is een opmerking van de gebruiker die met Send to agent naar de agent ging.
	LessonComment = "comment"
	// LessonScope is een bestand dat buiten de opdracht viel, en dat de gebruiker in het dossier als afwijzing noteerde
	// (NoteScopeRejection). Het telt mee zoals elke gebeurtenis: hetzelfde bestand een paar keer buiten de opdracht wordt
	// een kandidaat-regel.
	LessonScope = "scope"
	// LessonFailed is een branch waarvan de tests in de wachtrij voor de tweede keer faalden. De tekst komt uit de
	// testuitvoer, niet van de gebruiker (zie LessonSpoke).
	LessonFailed = "failed"

	// MinLessonEvents is hoeveel gebeurtenissen een kandidaat-regel minstens heeft om aan Claude te
	// mogen: een regel die uit één of twee gevallen komt, is te specifiek en vervuilt CLAUDE.md.
	MinLessonEvents = 3
	// minLessonCandidate is hoeveel gebeurtenissen een groep minstens heeft om in de lijst te staan.
	minLessonCandidate = 2
	// MaxLessonEvents is hoeveel gebeurtenissen een repository houdt; de oudste vallen weg.
	MaxLessonEvents = 300
	// MaxLessonNote is hoe lang de tekst van de gebruiker mag zijn.
	MaxLessonNote = 1000
	// maxLessonFiles is hoeveel bestanden een gebeurtenis onthoudt.
	maxLessonFiles = 50
	// maxLessonFindings is hoeveel plekken van smells een gebeurtenis onthoudt: genoeg om te zien wat er misging.
	maxLessonFindings = 5
)

// LessonStore bewaart per repository de gebeurtenissen; in de desktop-app de instellingen.
type LessonStore interface {
	LessonEvents(repository string) ([]settings.LessonEvent, error)
	SetLessonEvents(repository string, events []settings.LessonEvent) error
	AdoptedRules(repository string) ([]settings.AdoptedRule, error)
	SetAdoptedRules(repository string, rules []settings.AdoptedRule) error
}

// LessonCandidate is een groep gebeurtenissen die iets gemeen hebben: dezelfde smell of hetzelfde
// bestand. Vaste patronen, geen oordeel.
type LessonCandidate struct {
	// Key is "smell:<soort>" of "file:<pad>"; Kind "smell" of "file", Label wat de gebruiker leest.
	Key   string `json:"key"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// EventIDs zijn de gebeurtenissen erachter, de nieuwste eerst. Alleen om te tellen; niet voor de frontend.
	EventIDs []string `json:"-"`
	Count    int      `json:"count"`
	// Enough: genoeg gebeurtenissen (MinLessonEvents) om Claude een regel te laten voorstellen.
	Enough bool `json:"enough"`
}

// LessonList zijn de notities en de regels van een repository.
type LessonList struct {
	// Events staan met de nieuwste eerst.
	Events []settings.LessonEvent `json:"events"`
	// Notes zijn de gebeurtenissen die op het bord staan: die waar nog een regel van te maken is (zie openNotes).
	Notes      []settings.LessonEvent `json:"notes"`
	Candidates []LessonCandidate      `json:"candidates"`
	// Rules zijn de regels onder RulesHeading in CLAUDE.md.
	Rules []Rule `json:"rules"`
}

// LessonService bewaart en toont de gebeurtenissen per repository.
type LessonService struct {
	workspace *Workspace
	store     LessonStore

	mu sync.Mutex
}

// NewLessonService maakt een LessonService, en geeft hem aan queue, zodat Reject en NoteRound
// gebeurtenissen vastleggen. Zonder LessonService weigert de wachtrij alleen zonder te noteren.
func NewLessonService(workspace *Workspace, store LessonStore, queue *MergeQueue) *LessonService {
	s := &LessonService{workspace: workspace, store: store}
	if queue != nil {
		queue.lessons = s
	}

	return s
}

// List geeft de gebeurtenissen van de repository in root, en de kandidaat-regels.
func (s *LessonService) List(ctx context.Context, root string) (LessonList, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return LessonList{}, err
	}

	events, err := s.store.LessonEvents(main)
	if err != nil {
		return LessonList{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	adopted, err := s.store.AdoptedRules(main)
	if err != nil {
		return LessonList{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	list := LessonsOf(events)
	list.Notes = openNotes(list.Events, adopted)
	list.Rules = readRules(root, adopted)

	return list, nil
}

// Events geeft de gebeurtenissen van de repository in root, de oudste eerst; voor wie ze verwerkt.
func (s *LessonService) Events(ctx context.Context, root string) ([]settings.LessonEvent, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, err
	}

	events, err := s.store.LessonEvents(main)
	if err != nil {
		return nil, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return events, nil
}

// Remove haalt de gebeurtenis met id weg, bijvoorbeeld omdat hij niet meer klopt.
func (s *LessonService) Remove(ctx context.Context, root, id string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	events, err := s.store.LessonEvents(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	kept := slices.DeleteFunc(slices.Clone(events), func(e settings.LessonEvent) bool { return e.ID == id })
	if len(kept) == len(events) {
		return &Error{Code: CodeNotFound, Detail: id}
	}
	if err := s.store.SetLessonEvents(main, kept); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// record legt event vast voor de repository met hoofdwerkmap main. Hij maakt de ID en de tijd, kapt
// de tekst in en houdt hoogstens MaxLessonEvents over.
func (s *LessonService) record(main string, event settings.LessonEvent) error {
	event.Note = lessonNote(event.Note)
	if len(event.Files) > maxLessonFiles {
		event.Files = event.Files[:maxLessonFiles]
	}
	event.ID = lessonID()
	event.At = time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	events, err := s.store.LessonEvents(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	events = append(events, event)
	if len(events) > MaxLessonEvents {
		events = events[len(events)-MaxLessonEvents:]
	}
	if err := s.store.SetLessonEvents(main, events); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// MaxScopeRejectionFiles is hoeveel bestanden één afwijzing uit het dossier noemt.
const MaxScopeRejectionFiles = 20

// NoteScopeRejection noteert vanuit het merge-dossier dat de gebruiker de bestanden in files buiten de opdracht van de branch
// vond vallen, als afwijzing (nice 62). note is zijn toelichting en mag leeg zijn. De bestanden komen uit de wijzigingen van de
// branch: het dossier toont ze, de gebruiker kiest. Dit is de enige route waarlangs een bestand uit de diff in de leerlus
// komt zonder dat de gebruiker de branch afwees; het ververst de kandidaat-regels vanzelf.
func (s *LessonService) NoteScopeRejection(ctx context.Context, root, branch string, files []string, note string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	branch = strings.TrimSpace(literalLine(branch, 200))
	if branch == "" {
		return invalidArgument("a branch is needed to note a rejection")
	}
	clean := make([]string, 0, len(files))
	for _, file := range files {
		if err := validPath(file); err != nil {
			return err
		}
		if !slices.Contains(clean, file) {
			clean = append(clean, file)
		}
	}
	switch {
	case len(clean) == 0:
		return invalidArgument("choose at least one file")
	case len(clean) > MaxScopeRejectionFiles:
		return invalidArgument("choose at most " + strconv.Itoa(MaxScopeRejectionFiles) + " files")
	}

	return s.record(main, settings.LessonEvent{Kind: LessonScope, Branch: branch, Note: note, Files: clean})
}

// LessonSpoke zegt of de gebruiker bij event iets zei: eigen woorden, of bestanden die hij buiten de opdracht aanwees.
// Alleen dan zeggen de bestanden van de gebeurtenis iets. Dat een branch een bestand veranderde, is op zich geen les:
// een bestand dat vaak verandert (een models-bestand, de bindings) kwam anders bij elke woordloze merge terug.
func LessonSpoke(event settings.LessonEvent) bool {
	return (event.Note != "" && event.Kind != LessonFailed) || event.Kind == LessonScope
}

// LessonsOf zet events (de oudste eerst) om naar de lijst voor de gebruiker: de nieuwste eerst, en
// de kandidaat-regels. Een kandidaat is een soort smell die in minstens twee gebeurtenissen voorkomt,
// of een bestand dat in minstens twee gebeurtenissen voorkomt waarbij de gebruiker iets zei (LessonSpoke);
// elke gebeurtenis telt één keer per groep. De zwaarste groep staat bovenaan, bij gelijk aantal op sleutel.
func LessonsOf(events []settings.LessonEvent) LessonList {
	list := LessonList{Events: slices.Clone(events), Notes: []settings.LessonEvent{}, Candidates: []LessonCandidate{}, Rules: []Rule{}}
	slices.Reverse(list.Events)
	if list.Events == nil {
		list.Events = []settings.LessonEvent{}
	}

	groups := map[string]*LessonCandidate{}
	add := func(kind, name string, event settings.LessonEvent) {
		key := kind + ":" + name
		group := groups[key]
		if group == nil {
			group = &LessonCandidate{Key: key, Kind: kind, Label: name}
			groups[key] = group
		}
		if !slices.Contains(group.EventIDs, event.ID) {
			group.EventIDs = append(group.EventIDs, event.ID)
		}
	}
	for _, event := range list.Events {
		for _, smell := range event.Smells {
			add("smell", smell, event)
		}
		if !LessonSpoke(event) {
			continue
		}
		for _, file := range event.Files {
			add("file", file, event)
		}
	}

	for _, group := range groups {
		group.Count = len(group.EventIDs)
		group.Enough = group.Count >= MinLessonEvents
		if group.Count >= minLessonCandidate {
			list.Candidates = append(list.Candidates, *group)
		}
	}
	slices.SortFunc(list.Candidates, func(a, b LessonCandidate) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Key, b.Key))
	})

	return list
}

// Reject wijst de branch in de wachtrij af: hij gaat eruit zoals bij Remove, en de reden (mag
// leeg zijn) wordt een gebeurtenis in de store, met de bestanden en smells van de branch. De
// branch en de worktree blijven bestaan; de gebruiker beslist zelf wat ermee gebeurt.
func (q *MergeQueue) Reject(ctx context.Context, root, path, reason string) error {
	item, main, err := q.lessonItem(ctx, root, path)
	if err != nil {
		return err
	}
	if q.lessons != nil {
		if err := q.lessons.record(main, q.lessonEvent(ctx, root, LessonRejected, reason, item)); err != nil {
			return err
		}
	}

	if err := q.Remove(ctx, root, path); err != nil {
		return err
	}
	q.announceRejected(path)

	return nil
}

// NoteRound noteert bij een herstelronde van de branch op path wat de agent verkeerd deed. De
// branch blijft in de wachtrij. Zonder tekst valt er niets te noteren.
func (q *MergeQueue) NoteRound(ctx context.Context, root, path, note string) error {
	if strings.TrimSpace(note) == "" {
		return invalidArgument("write what the agent did wrong")
	}
	if q.lessons == nil {
		return &Error{Code: CodeUnsupported, Detail: "noting corrections is only possible in the desktop app"}
	}
	item, main, err := q.lessonItem(ctx, root, path)
	if err != nil {
		return err
	}

	return q.lessons.record(main, q.lessonEvent(ctx, root, LessonRepair, note, item))
}

// recordLandedSmells noteert dat item landde met de smells die het had. Zonder smells, of zonder
// LessonService, doet het niets. Een fout houdt het landen niet tegen; hij komt in het log.
func (q *MergeQueue) recordLandedSmells(ctx context.Context, root, main string, item QueueItem) {
	if q.lessons == nil || len(item.Smells) == 0 {
		return
	}
	if err := q.lessons.record(main, q.lessonEvent(ctx, root, LessonSmell, "", item)); err != nil {
		slog.Warn("lessons", "action", "landed smells", "branch", item.Branch, "error", err)
	}
}

// exitNotRun is de exitcode waarmee een testcommando zegt dat er geen tests gedraaid zijn (EX_TEMPFAIL), zoals
// scripts/queue-remote.sh als de server niet bereikbaar is.
const exitNotRun = 75

// testsFailed zegt of de tests van item echt faalden; een ronde die niet kon testen, telt niet.
func testsFailed(item QueueItem) bool {
	return item.State == QueueFailed && item.Test != nil && !item.Test.Passed && item.Test.ExitCode != exitNotRun
}

// failureNote is de tekst van een notitie over een falende testronde: het commando en het eind van de uitvoer, waar
// meestal de fout staat.
func failureNote(test QueueTest) string {
	const head = MaxLessonNote - 200

	output := []rune(strings.TrimSpace(redact.Secrets(test.Output)))
	if len(output) > head {
		output = output[len(output)-head:]
	}

	return "The tests failed twice (" + textutil.Cut(redact.Secrets(test.Command), 100) + "):\n" + string(output)
}

// recordFailures noteert dat de tests van item voor de tweede keer faalden. Een fout komt in het log.
func (q *MergeQueue) recordFailures(ctx context.Context, root, main string, item QueueItem) {
	if q.lessons == nil || item.Test == nil {
		return
	}
	if err := q.lessons.record(main, q.lessonEvent(ctx, root, LessonFailed, failureNote(*item.Test), item)); err != nil {
		slog.Warn("lessons", "action", "failed twice", "branch", item.Branch, "error", err)
	}
}

// lessonItem geeft een kopie van het item op path, en de hoofdwerkmap van de repository.
func (q *MergeQueue) lessonItem(ctx context.Context, root, path string) (QueueItem, string, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return QueueItem{}, "", err
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	entry := rq.find(path)
	if entry == nil {
		return QueueItem{}, "", &Error{Code: CodeNotFound, Detail: path}
	}

	return entry.item, rq.main, nil
}

// lessonEvent maakt de gebeurtenis van item: de bestanden die de branch veranderde, en de soorten
// smell die de wachtrij vond, elk één keer.
func (q *MergeQueue) lessonEvent(ctx context.Context, root, kind, note string, item QueueItem) settings.LessonEvent {
	event := settings.LessonEvent{Kind: kind, Branch: item.Branch, Note: note, Files: []string{}, Smells: []string{}}

	for _, smell := range item.Smells {
		if !slices.Contains(event.Smells, string(smell.Kind)) {
			event.Smells = append(event.Smells, string(smell.Kind))
		}
		// De wachtrij zet de zwaarste eerst.
		if len(event.Found) < maxLessonFindings {
			event.Found = append(event.Found, settings.LessonFinding{
				Kind: string(smell.Kind), File: smell.File, Line: smell.Line, Text: cmp.Or(smell.Text, smell.Pattern),
			})
		}
	}

	spec := ""
	if git.ValidHash(item.Base) && git.ValidHash(item.Head) {
		spec = item.Base + "..." + item.Head
	} else if head, err := q.workspace.git.Head(ctx, root); err == nil && head.Branch != "" && item.Branch != "" {
		spec = head.Branch + "..." + item.Branch
	}
	if spec != "" {
		out, err := q.workspace.git.Read(ctx, root, "diff", "--name-only", "-z", "--no-renames", spec, "--")
		if err == nil {
			for _, file := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
				if file != "" {
					event.Files = append(event.Files, file)
				}
			}
		}
	}

	return event
}

// lessonID is een korte willekeurige sleutel voor een gebeurtenis.
func lessonID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])

	return hex.EncodeToString(b[:])
}
