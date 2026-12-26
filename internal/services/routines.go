package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// Routines (docs/ONTWIKKELEN.md, 80): per repository opdrachten voor achtergrond-agents die
// alleen voorstellen. Een routine draait als een gewone agent in een eigen worktree (zoals New agent
// en de taakrij: CreateAgents maakt hem, de frontend start Claude Code erin) en levert hooguit een
// branch op. Die komt via de gewone weg in de merge-wachtrij (een agent die done meldt wordt
// ingezet), en daar toetst de wachtrij hem zoals elke andere branch. Er landt nooit iets zonder dat
// de gebruiker het mergt.
//
// Een routine heeft een ritme: alleen op verzoek, dagelijks of na een merge. De app plant niets
// buiten zichzelf: List zegt per routine of hij aan de beurt is (RoutineInfo.Due) en de frontend
// start hem dan, alleen terwijl de app open staat. Eigen routines zijn toe te voegen en te schrappen.
// De ingebouwde health-routine
// (BuiltinRoutineHealth) begint met een ritme: elke dag om 10:00. Twee beperkingen houden de
// branches in toom: hoogstens MaxOpen open routine-branches per repository, en een routine start
// niet zolang zijn vorige branch open staat. Eén ingebouwde routine mag wel naar buiten: BuiltinRoutinePublish
// pusht main en de tags naar GitHub en Codeberg. Een routine waarvan de laatste routineRejectLimit
// branches allemaal werden afgewezen (de gebeurtenissen van LessonService), pauzeert zichzelf en
// zegt waarom; de gebruiker hervat hem zelf.

const (
	// BuiltinRoutineTests is het ID van de ingebouwde routine.
	BuiltinRoutineTests = "tests"
	// BuiltinRoutineRelease is het ID van de ingebouwde routine die een release voorbereidt.
	BuiltinRoutineRelease = "release"
	// BuiltinRoutinePrune is het ID van de ingebouwde routine die oude releases op de forge wil opruimen.
	BuiltinRoutinePrune = "prune-releases"
	// BuiltinRoutinePublish is het ID van de ingebouwde routine die main en de tags op GitHub en Codeberg zet. Het is
	// de enige routine die mag pushen.
	BuiltinRoutinePublish = "publish"
	// BuiltinRoutineHealth is het ID van de ingebouwde routine die de repository naloopt en het veilige onderhoud doet. Het
	// is de enige ingebouwde routine met een ritme van zichzelf: builtinHealthSchedule.
	BuiltinRoutineHealth = "health"
	// builtinHealthSchedule is het ritme waarmee de health-routine begint; de gebruiker kan het wijzigen.
	builtinHealthSchedule = ScheduleDaily + "@10:00"
	// MaxRoutineOpen is de bovengrens die de gebruiker voor open routine-branches kan instellen.
	MaxRoutineOpen = 20
	// routineRejectLimit is hoeveel afwijzingen achter elkaar een routine laten pauzeren.
	routineRejectLimit = 3
	// maxRoutineRuns is hoeveel keren een routine zijn draaien onthoudt.
	maxRoutineRuns = 20
	// maxBoundaryLines is hoeveel grenzen de opdracht van een routine opsomt.
	maxBoundaryLines = 30
	// maxRoutines is hoeveel routines een repository hoogstens heeft, de ingebouwde meegeteld.
	maxRoutines = 20
	// dailyInterval is de tijd tussen twee runs van een dagelijkse routine.
	dailyInterval = 24 * time.Hour
	// routineBlockedGrace is hoe lang een run die blocked meldde blijft staan voor hij wordt opgeruimd, zodat de gebruiker
	// de melding kan lezen en de agent nog kan helpen.
	routineBlockedGrace = 5 * time.Minute
)

// De ritmes van een routine.
const (
	ScheduleManual     = ""
	ScheduleDaily      = "daily"
	ScheduleAfterMerge = "after_merge"
)

// CodeRoutineBlocked betekent dat een routine nu niet start; Detail zegt waarom.
const CodeRoutineBlocked = "routine_blocked"

// builtinRoutineTask is de opdracht van de ingebouwde routine. Het is tekst voor Claude Code.
const builtinRoutineTask = `Run this repository's test suite. Compare the result with the last known state: a test that passed before (look at the git history and any earlier test output) and now fails is a regression.
If you find one, work out the cause and fix it with the smallest change that makes sense, and commit that on this branch.
If no test that passed before now fails, make no commit and say so.
Never change a test only to make it pass, never push, and never merge.`

// builtinReleaseTask is de opdracht van de routine die een release voorbereidt. Die tagt en pusht nooit zelf:
// dat blijft aan de gebruiker, want het is naar buiten gericht en moeilijk terug te draaien.
const builtinReleaseTask = `Prepare a release of this repository, but do not publish it.
1. Find the latest version tag and list the commits on main since it. If there are none, make no commit and say so.
2. Run the release notes tool for that range (build/release/notes.sh, or "go run ./cmd/release-notes -previous <last tag> -ref main") and check that the notes read well.
3. Check the CI status of the main commit with the forge's commit-status API, and say whether it is green, pending or failing.
4. Propose the next version: a minor bump for new features, a patch for fixes only.
5. Report the proposed version, the commit to tag, the notes and the CI status, and the exact commands the user would run (git tag -a vX.Y.Z -m "Versie X.Y.Z", then push main and the tag to origin and to codeberg).
Never create or push a tag, never push, never merge, and make no commit; the user publishes the release after reading your report.`

// builtinPruneTask is de opdracht van de routine die oude releases op de forge wil opruimen. Die verwijdert nooit zelf
// iets: het is naar buiten gericht en niet terug te draaien, dus doet de agent alleen de proefrun.
const builtinPruneTask = `Find out which old releases on the forge could be removed, but do not remove any.
1. Read the remotes of this repository and pick the Forgejo-compatible ones (the own server and Codeberg). Say which remotes you skip, for instance GitHub or GitLab.
2. For each of them run the dry run of build/release/prune.sh: "build/release/prune.sh <server-url> <owner/repo>" without --delete. It needs RELEASE_TOKEN in the environment; if that is missing, say so and stop for that remote.
3. Report per remote which releases it would keep and which it would remove, and the exact commands the user would run with --delete (and KEEP=<n> if the user wants another number than 2). The tags stay; only the releases and their files go.
Never pass --delete, never call a delete request yourself, never push, never merge, and make no commit; the user removes the releases after reading your report.`

// builtinPublishTask is de opdracht van de routine die publiceert. Hij mag pushen (zie routineRules), dus de
// opdracht zegt precies wat: alleen de branch main (zoals scripts/sync-remotes.sh) en de tags, nooit geforceerd.
const builtinPublishTask = `Publish the branch main and the tags of this repository to GitHub and Codeberg.
1. Read the remotes and pick the ones on github.com and codeberg.org. If there are none, say so and stop.
2. If the repository has scripts/sync-remotes.sh, run "bash scripts/sync-remotes.sh <remote>..." with those remote names. Without that script, push the local branch main to each of them with "git push <remote> refs/heads/main:refs/heads/main" (without a local branch main, say so and stop: push no other branch in its place), then each tag that is missing there (for a tag v1.0.0: "git push <remote> refs/tags/v1.0.0:refs/tags/v1.0.0").
3. Report per remote what was pushed, or that it was already up to date.
If a push is refused or authentication fails, do not work around it and do not change any git configuration: report the error.`

// builtinHealthTask is de opdracht van de routine die de repository naloopt en optimaliseert. Het onderhoud is dat van
// git.OptimiseTasks (de knop Optimise onder Repository health): het gooit niets weg. Wat wel iets weggooit of buiten de
// repository komt (gc, prune, de config), noemt de opdracht als verboden; een bevinding die een bestand oplost, wordt een
// voorstel op de branch, zoals bij elke routine.
const builtinHealthTask = `Check the health of this git repository and do the safe upkeep.
1. Read the state before you change anything: "git count-objects -v" (loose objects, packs, prune-packable, garbage), "git fsck --connectivity-only --no-dangling" and "git worktree list --porcelain" (entries marked prunable). If you have the get_health tool of Git Client MX, read it too: paths that are too long for Windows, names that differ only in case, CRLF in the index, lines missing in .gitattributes and large files.
2. Optimise: run "git maintenance run --task=commit-graph --task=loose-objects" and then, only if count-objects shows at least one pack, "git maintenance run --task=incremental-repack". This throws nothing away and sends nothing over the network. If git says another process holds the maintenance lock, do not remove the lock: say so and go on.
3. If the check found something that a file in the repository fixes, such as lines missing in .gitattributes, make that change and commit it on this branch. Otherwise make no commit.
4. Report the numbers before and after, what fsck said, and what is left for the user to decide, such as stale worktrees, large files or a corrupt object.
Never run "git gc", "git prune", "git worktree prune" or "git reflog expire", never delete a branch, a tag, a stash or a worktree, never change the git configuration, never push, and never merge.`

// De regels die Run onder de opdracht zet. Alleen de ingebouwde publiceerroutine krijgt publishRules.
const (
	proposeRules = "You are a background routine: you only propose. Work on this branch and commit there; do not push or merge." +
		" When you are done, report your status as done."
	publishRules = "You are a background routine that publishes: you may push, but only the local branch main and tags, and only to remotes on GitHub and Codeberg." +
		" Never force, never push another branch, never delete anything on a remote, never merge, and make no commit." +
		" When you are done, report your status as done; if something failed, report it as blocked instead."
)

// RoutineStore is waar de routines staan: de instellingen van de app.
type RoutineStore interface {
	Routines(repository string) (settings.RoutineSet, error)
	SetRoutines(repository string, set settings.RoutineSet) error
}

// RoutineInfo is een routine zoals de gebruiker hem ziet.
type RoutineInfo struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Task    string `json:"task"`
	Builtin bool   `json:"builtin"`
	// Paused en PausedReason: de routine start niet; de reden staat erbij.
	Paused       bool   `json:"paused"`
	PausedReason string `json:"pausedReason"`
	// OpenBranch is de branch van de vorige run als die nog open staat, anders leeg. OpenState is
	// "proposed" (de branch heeft eigen commits) of "waiting" (nog niets voorgesteld).
	OpenBranch string `json:"openBranch"`
	OpenState  string `json:"openState"`
	// LastRun is het moment van de laatste run; nil als hij nog niet draaide. LastResult is wat er van
	// die run werd: "nothing" (de agent vond niets en de lege branch is opgeruimd), "waiting",
	// "proposed", "merged", "rejected" of "gone"; leeg zonder run.
	LastRun    *time.Time `json:"lastRun"`
	LastResult string     `json:"lastResult"`
	// Schedule is het ritme (ScheduleManual, ScheduleDaily, "daily@HH:MM" voor een vast tijdstip, of ScheduleAfterMerge). Due is waar als de
	// routine volgens zijn ritme nu aan de beurt is én kan starten; dan start de app hem.
	Schedule string `json:"schedule"`
	Due      bool   `json:"due"`
	// Rejected is hoeveel van zijn laatste branches achter elkaar werden afgewezen.
	Rejected int `json:"rejected"`
	// CanRun zegt of Run now nu kan; anders staat in WhyNot waarom niet.
	CanRun bool   `json:"canRun"`
	WhyNot string `json:"whyNot"`
	// NewDefault is bij een ingebouwde routine de standaardtekst van de app als die veranderd is sinds de opdracht
	// ervan uitging; anders leeg. MarkDefaultSeen laat hem verdwijnen, met of zonder de nieuwe tekst over te nemen.
	NewDefault string `json:"newDefault"`
}

// RoutineList zijn de routines van een repository.
type RoutineList struct {
	Routines []RoutineInfo `json:"routines"`
	// MaxOpen is hoeveel open routine-branches de repository hoogstens heeft; Open hoeveel er nu zijn.
	MaxOpen int `json:"maxOpen"`
	Open    int `json:"open"`
	// Removed zijn de ingebouwde routines die de gebruiker schrapte en die Restore terugzet.
	Removed []RemovedRoutine `json:"removed"`
}

// RemovedRoutine is een geschrapte ingebouwde routine.
type RemovedRoutine struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// RoutineService beheert de routines per repository en start ze.
type RoutineService struct {
	workspace  *Workspace
	store      RoutineStore
	lessons    LessonStore
	boundaries BoundaryStore
	worktrees  *WorktreeService
	// statuses zijn de meldingen van de agents; een agent die done meldde zonder commit vond niets.
	statuses *AgentStatuses

	now      func() time.Time
	onPaused func(title, reason string)

	mu sync.Mutex
}

// NewRoutineService maakt een RoutineService. onPaused (mag nil zijn) meldt dat een routine zichzelf pauzeerde, voor
// een melding (roadmap 42). lessons en boundaries mogen nil zijn: dan telt er geen
// afwijzing mee, en noemt de opdracht geen grenzen. statuses mag nil zijn: dan houdt een routine die
// niets vond zijn slot tot de lege branch weg is.
func NewRoutineService(workspace *Workspace, store RoutineStore, lessons LessonStore, boundaries BoundaryStore, worktrees *WorktreeService, statuses *AgentStatuses, onPaused func(title, reason string)) *RoutineService {
	// Een opdracht in de terminal van een agent telt als antwoord op zijn melding: zo ruimt settleBlocked geen run op waar
	// de gebruiker na blocked nog mee verder ging.
	if terminals := worktrees.agentTerminals(); terminals != nil && statuses != nil {
		terminals.onSubmit(func(terminal Terminal, _ string) { statuses.notePrompt(terminal.Path) })
	}

	return &RoutineService{workspace: workspace, store: store, lessons: lessons, boundaries: boundaries, worktrees: worktrees, statuses: statuses, now: time.Now, onPaused: onPaused}
}

// runState is wat er van een run van een routine geworden is.
type runState int

const (
	// runGone: de branch bestaat niet meer, zonder dat hij afgewezen werd.
	runGone runState = iota
	// runWaiting: de branch staat nog op zijn beginpunt; de agent werkt nog of stelde niets voor.
	runWaiting
	// runProposed: de branch heeft eigen commits en is niet gemerged.
	runProposed
	// runMerged: de branch zit in de basis.
	runMerged
	// runRejected: de gebruiker wees de branch af in de wachtrij.
	runRejected
	// runNothing: de agent meldde klaar zonder een commit; de routine vond niets. Telt niet als open.
	runNothing
)

// String is de naam van de toestand voor RoutineInfo.LastResult.
func (r runState) String() string {
	switch r {
	case runGone:
		return "gone"
	case runWaiting:
		return "waiting"
	case runProposed:
		return "proposed"
	case runMerged:
		return "merged"
	case runRejected:
		return "rejected"
	case runNothing:
		return "nothing"
	}

	return ""
}

// open zegt of de run nog meetelt als open routine-branch.
func (r runState) open() bool {
	return r == runWaiting || r == runProposed
}

// view is de toestand van de routines na het beoordelen van hun runs.
type routineView struct {
	set      settings.RoutineSet
	states   map[string][]runState
	open     int
	max      int
	pausedBy []string
	// head is de commit van de hoofdbranch; now het moment van beoordelen.
	head string
	now  time.Time
}

// List geeft de routines van de repository in root. De ingebouwde staan erbij, behalve die de gebruiker schrapte (die staan in Removed). Heeft een
// routine drie afwijzingen achter elkaar, dan pauzeert List hem (en onthoudt dat).
func (s *RoutineService) List(ctx context.Context, root string) (RoutineList, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return RoutineList{}, err
	}

	s.mu.Lock()
	view, err := s.refresh(ctx, root, main)
	s.mu.Unlock()
	if err != nil {
		return RoutineList{}, err
	}

	return s.list(view), nil
}

// Run maakt de agent-worktree voor de routine met dit ID, vanaf de branch van de tab, en geeft de
// opdracht terug, zodat de frontend Claude Code erin start (zoals bij de taakrij). Het weigert met
// CodeRoutineBlocked als de routine gepauzeerd is, zijn vorige branch nog open staat, of de
// repository al het maximum aan open routine-branches heeft.
func (s *RoutineService) Run(ctx context.Context, root, id string) (StartedTask, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return StartedTask{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	view, err := s.refresh(ctx, root, main)
	if err != nil {
		return StartedTask{}, err
	}
	i := slices.IndexFunc(view.set.Routines, func(r settings.Routine) bool { return r.ID == id })
	if i < 0 {
		return StartedTask{}, &Error{Code: CodeNotFound, Detail: id}
	}
	routine := view.set.Routines[i]
	if why := view.whyNot(i); why != "" {
		return StartedTask{}, &Error{Code: CodeRoutineBlocked, Detail: why}
	}

	task, err := s.prompt(ctx, main, routine)
	if err != nil {
		return StartedTask{}, err
	}

	name := routineName(routine.ID, s.now())
	paths, err := s.worktrees.CreateAgents(ctx, root, NewAgents{Name: name, Attempts: 1, Task: task})
	if err != nil {
		return StartedTask{}, err
	}

	routine.SeenHead = view.head
	run := settings.RoutineRun{Branch: agentBranchPrefix + name, Path: paths[0], Started: s.now().UTC()}
	if branches, err := s.workspace.git.Branches(ctx, root); err == nil {
		for _, b := range branches {
			if !b.Remote && b.Name == run.Branch {
				run.Base = b.Commit
			}
		}
	}
	routine.Runs = append(routine.Runs, run)
	if len(routine.Runs) > maxRoutineRuns {
		routine.Runs = routine.Runs[len(routine.Runs)-maxRoutineRuns:]
	}
	view.set.Routines[i] = routine

	// De worktree staat er; lukt het bewaren niet, dan blijft de fout, zoals bij de taakrij.
	if err := s.store.SetRoutines(main, view.set); err != nil {
		return StartedTask{}, toError(err)
	}

	return StartedTask{Paths: paths, Name: name, Task: task}, nil
}

// Edit past de opdracht en de titel van de routine met dit ID aan.
func (s *RoutineService) Edit(ctx context.Context, root, id, title, task string) error {
	title, task, err := validRoutine(title, task)
	if err != nil {
		return err
	}

	return s.update(ctx, root, func(set *settings.RoutineSet) error {
		i := slices.IndexFunc(set.Routines, func(r settings.Routine) bool { return r.ID == id })
		if i < 0 {
			return &Error{Code: CodeNotFound, Detail: id}
		}
		routine := &set.Routines[i]
		// Een ingebouwde routine van voor BaseTask ging uit van de tekst die hij had: die vergelijkt newDefault
		// straks met de standaard, niet de nieuwe tekst van de gebruiker.
		if routine.Builtin && routine.BaseTask == "" {
			routine.BaseTask = routine.Task
		}
		routine.Title, routine.Task = title, task

		return nil
	})
}

// MarkDefaultSeen onthoudt dat de gebruiker de nieuwe standaardtekst van een ingebouwde routine zag: de lijst biedt
// hem dan niet meer aan. De opdracht zelf blijft zoals hij is; wie de nieuwe tekst wil, zet die eerst met Edit.
func (s *RoutineService) MarkDefaultSeen(ctx context.Context, root, id string) error {

	return s.update(ctx, root, func(set *settings.RoutineSet) error {
		i := slices.IndexFunc(set.Routines, func(r settings.Routine) bool { return r.ID == id })
		if i < 0 {
			return &Error{Code: CodeNotFound, Detail: id}
		}
		current, ok := builtinTask(set.Routines[i])
		if !ok {
			return invalidArgument("routine " + id + " is not built in")
		}
		set.Routines[i].BaseTask = current

		return nil
	})
}

// Add voegt een eigen routine toe en geeft zijn ID. Het ritme is een van de Schedule-waarden.
func (s *RoutineService) Add(ctx context.Context, root, title, task, schedule string) (string, error) {
	title, task, err := validRoutine(title, task)
	if err != nil {
		return "", err
	}
	if err := validSchedule(schedule); err != nil {
		return "", err
	}

	id := ""
	err = s.update(ctx, root, func(set *settings.RoutineSet) error {
		if len(set.Routines) >= maxRoutines {
			return invalidArgument(fmt.Sprintf("a repository has at most %d routines", maxRoutines))
		}
		id = fmt.Sprintf("r%d", s.now().UnixMilli())
		for slices.ContainsFunc(set.Routines, func(r settings.Routine) bool { return r.ID == id }) {
			id += "x"
		}
		set.Routines = append(set.Routines, settings.Routine{ID: id, Title: title, Task: task, Runs: []settings.RoutineRun{}})
		s.applySchedule(ctx, root, &set.Routines[len(set.Routines)-1], schedule)

		return nil
	})

	return id, err
}

// Remove schrapt een routine. Een ingebouwde komt niet meer terug in de lijst tot Restore hem terugzet.
// Een routine met een open branch is niet te schrappen: eerst de branch mergen of afwijzen.
func (s *RoutineService) Remove(ctx context.Context, root, id string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	view, err := s.refresh(ctx, root, main)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(view.set.Routines, func(r settings.Routine) bool { return r.ID == id })
	if i < 0 {
		return &Error{Code: CodeNotFound, Detail: id}
	}
	routine := view.set.Routines[i]
	for j, state := range view.states[id] {
		if state.open() {
			return invalidArgument("its branch " + routine.Runs[j].Branch + " is still open: merge or reject it first")
		}
	}
	view.set.Routines = slices.Delete(view.set.Routines, i, i+1)
	if routine.Builtin && !slices.Contains(view.set.Removed, id) {
		view.set.Removed = append(view.set.Removed, id)
	}

	return toError(s.store.SetRoutines(main, view.set))
}

// Restore zet een ingebouwde routine terug die de gebruiker schrapte, met de opdracht en het ritme
// van het begin.
func (s *RoutineService) Restore(ctx context.Context, root, id string) error {

	return s.update(ctx, root, func(set *settings.RoutineSet) error {
		i := slices.Index(set.Removed, id)
		if i < 0 {
			return &Error{Code: CodeNotFound, Detail: id}
		}
		set.Removed = slices.Delete(set.Removed, i, i+1)

		return nil
	})
}

// SetSchedule stelt het ritme van de routine met dit ID in.
func (s *RoutineService) SetSchedule(ctx context.Context, root, id, schedule string) error {
	if err := validSchedule(schedule); err != nil {
		return err
	}

	return s.update(ctx, root, func(set *settings.RoutineSet) error {
		i := slices.IndexFunc(set.Routines, func(r settings.Routine) bool { return r.ID == id })
		if i < 0 {
			return &Error{Code: CodeNotFound, Detail: id}
		}
		s.applySchedule(ctx, root, &set.Routines[i], schedule)

		return nil
	})
}

// applySchedule zet het ritme en het beginpunt ervan: vanaf nu, dus een nieuw ritme laat de routine
// niet meteen starten.
func (s *RoutineService) applySchedule(ctx context.Context, root string, routine *settings.Routine, schedule string) {
	routine.Schedule = schedule
	routine.ScheduledAt = s.now().UTC()
	routine.SeenHead = ""
	if branches, err := s.workspace.git.Branches(ctx, root); err == nil {
		for _, b := range branches {
			if !b.Remote && b.Current {
				routine.SeenHead = b.Commit
			}
		}
	}
}

// parseDaily leest "daily" (ok, zonder tijdstip) en "daily@HH:MM" (ok, met tijdstip, in de tijdzone van de
// gebruiker). ok is onwaar voor alles anders.
func parseDaily(schedule string) (hour, minute int, timed, ok bool) {
	if schedule == ScheduleDaily {
		return 0, 0, false, true
	}
	clock, found := strings.CutPrefix(schedule, ScheduleDaily+"@")
	if !found {
		return 0, 0, false, false
	}
	at, err := time.Parse("15:04", clock)
	if err != nil || at.Format("15:04") != clock {
		return 0, 0, false, false
	}

	return at.Hour(), at.Minute(), true, true
}

// validSchedule weigert een onbekend ritme.
func validSchedule(schedule string) error {
	if schedule == ScheduleManual || schedule == ScheduleAfterMerge {
		return nil
	}
	if _, _, _, ok := parseDaily(schedule); ok {
		return nil
	}

	return invalidArgument("unknown schedule: " + schedule)
}

// validRoutine controleert en trimt de titel en de opdracht van een routine.
func validRoutine(title, task string) (string, string, error) {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		return "", "", invalidArgument("give the routine a title")
	case utf8.RuneCountInString(title) > MaxTaskTitle:
		return "", "", invalidArgument("the title is too long")
	}
	task, err := validTask(task)
	if err != nil {
		return "", "", err
	}
	if task == "" {
		return "", "", invalidArgument("describe what the routine should do")
	}
	// Ruimte voor de grenzen die Run erbij zet.
	if utf8.RuneCountInString(task) > MaxAgentTask-routineTaskReserve {
		return "", "", invalidArgument(fmt.Sprintf("the task is longer than %d characters", MaxAgentTask-routineTaskReserve))
	}

	return title, task, nil
}

// Pause pauzeert de routine met dit ID op verzoek van de gebruiker.
func (s *RoutineService) Pause(ctx context.Context, root, id string) error {
	return s.update(ctx, root, func(set *settings.RoutineSet) error {
		i := slices.IndexFunc(set.Routines, func(r settings.Routine) bool { return r.ID == id })
		if i < 0 {
			return &Error{Code: CodeNotFound, Detail: id}
		}
		set.Routines[i].Paused = true
		set.Routines[i].PausedReason = "You paused it."

		return nil
	})
}

// Resume hervat de routine met dit ID. De afwijzingen tot nu tellen niet meer mee: hij krijgt een
// schone lei, anders pauzeerde hij meteen weer.
func (s *RoutineService) Resume(ctx context.Context, root, id string) error {
	return s.update(ctx, root, func(set *settings.RoutineSet) error {
		i := slices.IndexFunc(set.Routines, func(r settings.Routine) bool { return r.ID == id })
		if i < 0 {
			return &Error{Code: CodeNotFound, Detail: id}
		}
		set.Routines[i].Paused = false
		set.Routines[i].PausedReason = ""
		set.Routines[i].ResumedAt = s.now().UTC()

		return nil
	})
}

// SetMaxOpen stelt in hoeveel open routine-branches de repository hoogstens heeft, 1 tot en met
// MaxRoutineOpen.
func (s *RoutineService) SetMaxOpen(ctx context.Context, root string, limit int) error {
	if limit < 1 || limit > MaxRoutineOpen {
		return invalidArgument(fmt.Sprintf("give a limit from 1 to %d", MaxRoutineOpen))
	}

	return s.update(ctx, root, func(set *settings.RoutineSet) error {
		set.MaxOpen = limit

		return nil
	})
}

// routineTaskReserve is de ruimte in MaxAgentTask die Run overhoudt voor de grenzen.
const routineTaskReserve = 2000

// update past de set van root aan onder het slot.
func (s *RoutineService) update(ctx context.Context, root string, edit func(*settings.RoutineSet) error) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	set, err := s.load(main)
	if err != nil {
		return err
	}
	if err := edit(&set); err != nil {
		return err
	}

	return toError(s.store.SetRoutines(main, set))
}

// builtinRoutines zijn de ingebouwde routines in hun eigen volgorde.
func builtinRoutines() []settings.Routine {

	return []settings.Routine{
		{ID: BuiltinRoutineTests, Title: "Fix newly failing tests", Task: builtinRoutineTask, BaseTask: builtinRoutineTask, Builtin: true, Runs: []settings.RoutineRun{}},
		{ID: BuiltinRoutineRelease, Title: "Prepare a release", Task: builtinReleaseTask, BaseTask: builtinReleaseTask, Builtin: true, Runs: []settings.RoutineRun{}},
		{ID: BuiltinRoutinePrune, Title: "Prune old releases", Task: builtinPruneTask, BaseTask: builtinPruneTask, Builtin: true, Runs: []settings.RoutineRun{}},
		{ID: BuiltinRoutinePublish, Title: "Publish to GitHub and Codeberg", Task: builtinPublishTask, BaseTask: builtinPublishTask, Builtin: true, Runs: []settings.RoutineRun{}},
		// ScheduledAt blijft leeg: refresh zet het op het moment dat de repository de routine voor het eerst ziet.
		{ID: BuiltinRoutineHealth, Title: "Check and optimise the repository", Task: builtinHealthTask, BaseTask: builtinHealthTask, Builtin: true, Schedule: builtinHealthSchedule, Runs: []settings.RoutineRun{}},
	}
}

// builtinTask geeft de standaardtekst die de app nu voor deze ingebouwde routine heeft; ok is false bij een eigen
// routine.
func builtinTask(routine settings.Routine) (string, bool) {
	if !routine.Builtin {
		return "", false
	}
	for _, builtin := range builtinRoutines() {
		if builtin.ID == routine.ID {
			return builtin.Task, true
		}
	}

	return "", false
}

// newDefault geeft de standaardtekst van de app als die veranderd is sinds de opdracht van deze ingebouwde routine
// ervan uitging, anders "". Zonder BaseTask (een routine van voor dat veld) telt de opdracht zelf als uitgangspunt:
// een routine met de oude standaardtekst, of met een eigen tekst, krijgt de nieuwe dan één keer aangeboden.
func newDefault(routine settings.Routine) string {
	current, ok := builtinTask(routine)
	if !ok {
		return ""
	}
	base := routine.BaseTask
	if base == "" {
		base = routine.Task
	}
	if base == current {
		return ""
	}

	return current
}

// load leest de set van main en zet de ingebouwde routine erbij als die nog ontbreekt.
func (s *RoutineService) load(main string) (settings.RoutineSet, error) {
	set, err := s.store.Routines(main)
	if err != nil {
		return settings.RoutineSet{}, toError(err)
	}
	for _, builtin := range builtinRoutines() {
		if !slices.Contains(set.Removed, builtin.ID) && !slices.ContainsFunc(set.Routines, func(r settings.Routine) bool { return r.ID == builtin.ID }) {
			set.Routines = append(set.Routines, builtin)
		}
	}
	// De ingebouwde routines staan in hun eigen volgorde vooraan, ook een die net is teruggezet; de eigen
	// routines houden hun volgorde erachter.
	order := func(r settings.Routine) int {
		return slices.IndexFunc(builtinRoutines(), func(b settings.Routine) bool { return b.ID == r.ID })
	}
	slices.SortStableFunc(set.Routines, func(a, b settings.Routine) int {
		ia, ib := order(a), order(b)
		switch {
		case ia >= 0 && ib >= 0:
			return ia - ib
		case ia >= 0:
			return -1
		case ib >= 0:
			return 1
		}

		return 0
	})

	return set, nil
}

// refresh beoordeelt de runs van alle routines tegen git en de gebeurtenissen, pauzeert routines
// met te veel afwijzingen en bewaart dat. De aanroeper houdt het slot.
func (s *RoutineService) refresh(ctx context.Context, root, main string) (routineView, error) {
	set, err := s.load(main)
	if err != nil {
		return routineView{}, err
	}

	view := routineView{set: set, states: map[string][]runState{}, max: set.MaxOpen, now: s.now()}
	if view.max <= 0 {
		view.max = settings.DefaultRoutineLimit
	}

	rejected := map[string]bool{}
	if s.lessons != nil {
		events, err := s.lessons.LessonEvents(main)
		if err != nil {
			return routineView{}, toError(err)
		}
		for _, event := range events {
			if event.Kind == LessonRejected {
				rejected[event.Branch] = true
			}
		}
	}

	branches := map[string]git.Branch{}
	list, err := s.workspace.git.Branches(ctx, root)
	if err != nil {
		return routineView{}, toError(err)
	}
	for _, b := range list {
		if !b.Remote {
			branches[b.Name] = b
			if b.Current {
				view.head = b.Commit
			}
		}
	}

	changed := false
	for i, routine := range view.set.Routines {
		// Een ingebouwde routine met een eigen ritme (health) is nieuw voor deze repository: het ritme telt vanaf nu,
		// zoals bij applySchedule, zodat hij niet meteen start maar op zijn eerstvolgende tijdstip. Alleen ingebouwde:
		// het ritme van een eigen routine zet applySchedule altijd met zijn beginpunt.
		if routine.Builtin && routine.Schedule != ScheduleManual && routine.ScheduledAt.IsZero() {
			view.set.Routines[i].ScheduledAt = view.now.UTC()
			changed = true
		}

		states := make([]runState, len(routine.Runs))
		for j, run := range routine.Runs {
			states[j] = s.classify(ctx, root, run, branches, rejected)
			if settled, mark := s.settleEmpty(ctx, root, run, states[j], branches); settled {
				states[j] = runNothing
				if mark {
					view.set.Routines[i].Runs[j].Nothing = true
					changed = true
				}
			} else if s.settleBlocked(ctx, root, run, states[j]) {
				states[j] = runGone
			}
			if states[j].open() {
				view.open++
			}
		}
		view.states[routine.ID] = states

		if !routine.Paused && rejectedInARow(routine, states) >= routineRejectLimit {
			reason := fmt.Sprintf("Its last %d branches were all rejected. Change the task, then resume it.", routineRejectLimit)
			view.set.Routines[i].Paused = true
			view.set.Routines[i].PausedReason = reason
			view.pausedBy = append(view.pausedBy, routine.Title)
			changed = true
		}
	}

	if changed {
		if err := s.store.SetRoutines(main, view.set); err != nil {
			return routineView{}, toError(err)
		}
		if s.onPaused != nil {
			for _, title := range view.pausedBy {
				s.onPaused(title, fmt.Sprintf("Its last %d branches were all rejected, so it paused itself.", routineRejectLimit))
			}
		}
	}

	return view, nil
}

// classify zegt wat er van de run geworden is.
func (s *RoutineService) classify(ctx context.Context, root string, run settings.RoutineRun, branches map[string]git.Branch, rejected map[string]bool) runState {
	if rejected[run.Branch] {
		return runRejected
	}
	branch, ok := branches[run.Branch]
	if !ok {
		if run.Nothing {
			return runNothing
		}

		return runGone
	}
	if run.Base != "" && branch.Commit == run.Base {
		if run.Nothing {
			return runNothing
		}

		return runWaiting
	}
	if merged, err := s.workspace.git.IsAncestor(ctx, root, branch.Commit, "HEAD"); err == nil && merged {
		return runMerged
	}

	return runProposed
}

// settleEmpty zegt of de run een routine is die niets vond: de agent meldde done (of dat stond al
// vast, run.Nothing) terwijl de branch nog op zijn beginpunt staat. Dan ruimt het de lege branch en
// de worktree op, maar alleen als er niets te verliezen valt: de branch heeft geen eigen commits en
// de worktree geen wijzigingen. Is er iets, dan gebeurt er niets en blijft de run "waiting". mark
// is waar als dit de eerste keer is en de run bewaard moet worden. Genegeerde bestanden houden het
// niet tegen: die zet het setupcommando er in elke nieuwe worktree neer (node_modules, een build),
// en Remove stuurt de map dan naar de prullenbak, waar ze terug te halen zijn.
// Lukt het opruimen niet (bijvoorbeeld omdat Claude Code nog draait en de worktree op slot staat),
// dan geeft de run het slot toch vrij en probeert de volgende List het opnieuw.
func (s *RoutineService) settleEmpty(ctx context.Context, root string, run settings.RoutineRun, state runState, branches map[string]git.Branch) (settled, mark bool) {
	if state != runWaiting && state != runNothing {
		return false, false
	}
	branch, ok := branches[run.Branch]
	if !ok || run.Base == "" || branch.Commit != run.Base {
		return false, false
	}
	if state == runWaiting {
		if s.statuses == nil {
			return false, false
		}
		if status, ok := s.statuses.get(run.Path); !ok || status.State != AgentDone {
			return false, false
		}
	}

	// Controleer expliciet dat er niets verloren gaat; bij twijfel (een fout) blijft alles staan.
	runner := s.workspace.git
	status, err := runner.Status(ctx, run.Path)
	if err != nil || len(status.Files) > 0 {
		return false, false
	}

	// Claude Code blijft na done vaak openstaan in zijn terminal en houdt dan de lock vast; zonder stoppen kan Remove niet.
	s.worktrees.stopAgent(ctx, root, run.Path)

	// Zonder Force: een worktree met wijzigingen of een branch met commits weigert Remove zelf ook.
	_ = s.worktrees.Remove(ctx, root, run.Path, WorktreeRemoval{DeleteBranch: true}) //nolint:errcheck // Mislukt het, dan probeert de volgende List het opnieuw.

	return true, state == runWaiting
}

// settleBlocked ruimt de run op waarvan de agent blocked meldde: de routine is mislukt en er komt niemand meer bij. Eerst
// stopt het zijn Claude Code (anders houdt de lock van de app de worktree vast), dan gaat de worktree weg met zijn branch.
// Ongecommit werk gaat naar de prullenbak en de branch is met Undo terug te halen. Het wacht routineBlockedGrace, zodat de
// gebruiker de melding nog kan lezen en kan antwoorden. Kreeg de agent na zijn melding nog een opdracht (de gebruiker
// antwoordde in de terminal), dan blijft de run staan, ook als de agent daarna niets meer meldt: er is iemand mee bezig.
// Lukt het opruimen niet, dan probeert de volgende List het opnieuw.
func (s *RoutineService) settleBlocked(ctx context.Context, root string, run settings.RoutineRun, state runState) bool {
	if (state != runWaiting && state != runProposed) || s.statuses == nil {
		return false
	}
	status, ok := s.statuses.get(run.Path)
	if !ok || status.State != AgentBlocked || s.statuses.now().Sub(status.At) < routineBlockedGrace {
		return false
	}
	// Wat in de merge-wachtrij staat, haalt de gebruiker er zelf uit.
	if s.worktrees.isQueued(run.Path) || s.statuses.promptedSince(run.Path, status.At) {
		return false
	}

	s.worktrees.stopAgent(ctx, root, run.Path)
	removal := WorktreeRemoval{DeleteBranch: true, Force: true, ForceBranch: true}
	if err := s.worktrees.Remove(ctx, root, run.Path, removal); err != nil {
		slog.Warn("routine: mislukte run niet opgeruimd", "path", run.Path, "error", err)

		return false
	}

	return true
}

// rejectedInARow telt de afwijzingen achter elkaar, vanaf de nieuwste run die na het laatste
// hervatten begon. Een run die nog open staat of weg is, onderbreekt de reeks niet; een gemergde
// run wel.
func rejectedInARow(routine settings.Routine, states []runState) int {
	count := 0
	for i := len(routine.Runs) - 1; i >= 0; i-- {
		if !routine.Runs[i].Started.After(routine.ResumedAt) {
			break
		}
		switch states[i] {
		case runRejected:
			count++
		case runMerged:
			return count
		case runGone, runWaiting, runProposed, runNothing:
		}
	}

	return count
}

// whyNot geeft de reden waarom de routine op plaats i nu niet start, of "" als hij kan.
func (v routineView) whyNot(i int) string {
	routine := v.set.Routines[i]
	if routine.Paused {
		return "paused: " + routine.PausedReason
	}
	for j, state := range v.states[routine.ID] {
		if state.open() {
			return "its previous branch is still open: " + routine.Runs[j].Branch
		}
	}
	if v.open >= v.max {
		return fmt.Sprintf("the repository already has %d open routine branches (the limit is %d)", v.open, v.max)
	}

	return ""
}

// scheduleDue zegt of de routine volgens zijn ritme aan de beurt is, los van of hij mag starten.
func (v routineView) scheduleDue(routine settings.Routine) bool {
	if routine.Schedule == ScheduleAfterMerge {
		return v.head != "" && routine.SeenHead != "" && v.head != routine.SeenHead
	}
	hour, minute, timed, ok := parseDaily(routine.Schedule)
	if !ok {
		return false
	}

	last := routine.ScheduledAt
	if n := len(routine.Runs); n > 0 && routine.Runs[n-1].Started.After(last) {
		last = routine.Runs[n-1].Started
	}
	if !timed {
		return !v.now.Before(last.Add(dailyInterval))
	}

	// Vast tijdstip: aan de beurt als het laatste tijdstip dat al voorbij is, na de laatste run valt.
	at := time.Date(v.now.Year(), v.now.Month(), v.now.Day(), hour, minute, 0, 0, v.now.Location())
	if v.now.Before(at) {
		at = at.AddDate(0, 0, -1)
	}

	return last.Before(at)
}

// list maakt de lijst voor de gebruiker.
func (s *RoutineService) list(v routineView) RoutineList {
	out := RoutineList{Routines: make([]RoutineInfo, 0, len(v.set.Routines)), MaxOpen: v.max, Open: v.open, Removed: []RemovedRoutine{}}
	for _, builtin := range builtinRoutines() {
		if slices.Contains(v.set.Removed, builtin.ID) {
			out.Removed = append(out.Removed, RemovedRoutine{ID: builtin.ID, Title: builtin.Title})
		}
	}
	for i, routine := range v.set.Routines {
		info := RoutineInfo{
			ID: routine.ID, Title: routine.Title, Task: routine.Task, Builtin: routine.Builtin,
			Paused: routine.Paused, PausedReason: routine.PausedReason,
			Rejected: rejectedInARow(routine, v.states[routine.ID]),
			Schedule: routine.Schedule, NewDefault: newDefault(routine),
		}
		if n := len(routine.Runs); n > 0 {
			started := routine.Runs[n-1].Started
			info.LastRun = &started
			info.LastResult = v.states[routine.ID][n-1].String()
		}
		for j, state := range v.states[routine.ID] {
			if state.open() {
				info.OpenBranch = routine.Runs[j].Branch
				info.OpenState = "proposed"
				if state == runWaiting {
					info.OpenState = "waiting"
				}
			}
		}
		info.WhyNot = v.whyNot(i)
		info.CanRun = info.WhyNot == ""
		info.Due = info.CanRun && v.scheduleDue(routine)
		out.Routines = append(out.Routines, info)
	}

	return out
}

// routineRules zegt wat de routine wel en niet mag. Alleen de ingebouwde publiceerroutine mag pushen; een eigen
// routine heeft nooit zijn ID.
func routineRules(routine settings.Routine) string {
	if routine.Builtin && routine.ID == BuiltinRoutinePublish {
		return publishRules
	}

	return proposeRules
}

// prompt maakt de opdracht voor Claude Code: de tekst van de gebruiker, en wat een routine wel en niet
// mag. De grenzen voor agents (roadmap 25) staan erin, zodat de agent ze kent voordat hij begint.
func (s *RoutineService) prompt(_ context.Context, main string, routine settings.Routine) (string, error) {
	var b strings.Builder
	b.WriteString(routine.Task)
	b.WriteString("\n\n" + routineRules(routine))

	if s.boundaries != nil {
		boundaries, err := s.boundaries.AgentBoundaries(main)
		if err != nil {
			return "", toError(err)
		}
		if len(boundaries) > 0 {
			b.WriteString("\nDo not change files in these paths: ")
			for i, boundary := range boundaries[:min(len(boundaries), maxBoundaryLines)] {
				if i > 0 {
					b.WriteString("; ")
				}
				b.WriteString(boundary.Pattern)
				if boundary.Reason != "" {
					b.WriteString(" (" + boundary.Reason + ")")
				}
			}
			b.WriteString(".")
		}
	}

	return b.String(), nil
}

// routineName is de naam van de worktree van een run: routine-<id>-<datum en tijd>.
func routineName(id string, at time.Time) string {
	return "routine-" + id + "-" + at.UTC().Format("20060102-150405")
}
