package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/agentcli"
	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// agentFolder is waar Claude Code de worktrees van zijn agents maakt, en de app ook: relatief aan
// de hoofdwerkmap. Een worktree daarin heet een agent-worktree.
var agentFolder = filepath.Join(".claude", "worktrees")

const (
	// agentExclude houdt die map uit de status van de hoofdwerkmap (zie git.ExcludeLocally).
	agentExclude = "/.claude/worktrees/"
	// agentBranchPrefix gaat voor de naam van de branch van een nieuwe agent-worktree.
	agentBranchPrefix = "agent/"
	// maxOverlapAgents begrenst het vergelijken van agents onderling: dat zijn n·(n-1)/2 merges.
	maxOverlapAgents = 8
	// maxActivityFiles begrenst hoeveel gewijzigde bestanden List bekijkt voor LastActivity.
	maxActivityFiles = 200
	// maxConflictCache begrenst de onthouden uitkomsten van MergeConflicts.
	maxConflictCache = 512
)

// worktreeName is een geldige naam voor een nieuwe agent-worktree: ook de naam van de map en
// (na agentBranchPrefix) van de branch.
var worktreeName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// reservedName zijn de apparaatnamen van Windows (CON, NUL, COM1, ...): als mapnaam gedragen ze
// zich daar niet als gewone map.
var reservedName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)

// WorktreeOverlap zijn de bestanden waarin twee agent-branches met elkaar zouden conflicteren.
type WorktreeOverlap struct {
	// Name en Path zijn die van de andere worktree.
	Name  string   `json:"name"`
	Path  string   `json:"path"`
	Files []string `json:"files"`
}

// WorktreeInfo is één werkmap in de cockpit.
type WorktreeInfo struct {
	Path string `json:"path"`
	// Name is de naam van de map.
	Name string `json:"name"`
	// Branch is leeg als HEAD detached is.
	Branch   string `json:"branch"`
	Head     string `json:"head"`
	Detached bool   `json:"detached"`
	// Main is de hoofdwerkmap van de repository; Current de werkmap die in deze tab open is.
	Main    bool `json:"main"`
	Current bool `json:"current"`
	// Agent: de werkmap staat onder .claude/worktrees, waar Claude Code zijn agents laat werken.
	Agent bool `json:"agent"`
	// CLI en AgentModel: met welke agent ("claude", "vibe", "gemini", "codex") en welk model (leeg: zijn standaard) een
	// agent-worktree start, zoals bij het aanmaken gekozen; leeg buiten een agent-worktree.
	CLI        string `json:"cli"`
	AgentModel string `json:"agentModel"`
	// SafetyNet: de worktree legt een testvangnet aan (119): SafetyNetTests als alleen tests mogen veranderen,
	// SafetyNetAllowed als de gebruiker ook app-code toestond; leeg bij elke andere worktree.
	SafetyNet string `json:"safetyNet"`
	// Locked: Claude Code zet dat aan zolang een agent erin werkt, en de app zolang de Claude Code
	// loopt die hij er startte (StartAgent).
	Locked     bool   `json:"locked"`
	LockReason string `json:"lockReason"`
	// Prunable: de map is weg; Prune ruimt de vermelding op.
	Prunable bool `json:"prunable"`
	// Ahead en Behind tellen de commits tegenover de basis (WorktreeList.BaseCommit).
	Ahead  int `json:"ahead"`
	Behind int `json:"behind"`
	// Changed is het aantal bestanden met wijzigingen die nog niet gecommit zijn.
	Changed int `json:"changed"`
	// LastActivity is de laatste wijziging van zo'n bestand, of anders de laatste commit.
	LastActivity time.Time `json:"lastActivity"`
	Subject      string    `json:"subject"`
	CommitTime   time.Time `json:"commitTime"`
	// Group is de naam van de opdracht als de worktree een poging van Best-of-N is, met Attempt
	// het nummer van de poging (1 tot en met MaxAttempts); leeg en 0 als hij dat niet is.
	Group   string `json:"group"`
	Attempt int    `json:"attempt"`
	// Stat telt wat de branch van een poging veranderde sinds de basis; nil zonder eigen commits,
	// en bij een worktree die geen poging is.
	Stat *DiffStat `json:"stat"`
	// Contained: de branch heeft eigen commits, maar hun inhoud staat al in de basis. Mergen zou een
	// lege merge-commit zijn; de worktree kan weg.
	Contained bool `json:"contained"`
	// Conflicts zijn de bestanden die conflicteren als deze branch in de basis gemerged wordt.
	Conflicts []string `json:"conflicts"`
	// Overlaps zijn de andere agent-branches waarmee deze zou conflicteren, met de bestanden.
	Overlaps []WorktreeOverlap `json:"overlaps"`
	// Editing zijn de andere worktrees die nu dezelfde bestanden veranderen, met aan minstens één
	// kant werk dat nog niet gecommit is. Hebben beide het al gecommit, dan beoordeelt Overlaps het
	// met merge-tree; tot dan ziet alleen Editing dat ze elkaar in de weg kunnen zitten.
	Editing []WorktreeOverlap `json:"editing"`
	// Status is wat de agent zelf meldde (de MCP-tool report_status); nil als hij niets meldde.
	Status *AgentStatus `json:"status"`
	// Stuck zegt waarom de agent in deze worktree vast lijkt te zitten (zie StuckWatch); nil als hij dat niet doet.
	Stuck *StuckInfo `json:"stuck"`
	// Boundaries zijn de bestanden die de worktree raakt binnen een grens voor agents (zie
	// BoundaryService); leeg voor de hoofdwerkmap en zonder grenzen.
	Boundaries []BoundaryFile `json:"boundaries"`
	// Parent is de agent-branch waarop deze begon (agent/b op agent/a); leeg als hij niet op een andere agent
	// voortbouwt. ParentName is de naam van die worktree, of de branch als er geen meer is. ParentPending
	// betekent dat die branch nog niet in de basis zit: mergen kan dan nog niet.
	Parent        string `json:"parent"`
	ParentName    string `json:"parentName"`
	ParentPending bool   `json:"parentPending"`

	// uncommitted en committed zijn de bestanden die de worktree raakt: veranderd in de werkmap,
	// en in eigen commits sinds de basis. Voor Editing en WhoEdits; niet naar buiten.
	uncommitted []string
	committed   []string
}

// FileEditors zegt welke andere worktrees een bestand veranderen (WhoEdits).
type FileEditors struct {
	// File is het pad vanaf de root van de worktree, met "/".
	File    string       `json:"file"`
	Editors []FileEditor `json:"editors"`
	// Boundary is de grens voor agents waar het bestand in valt; nil als het vrij is.
	Boundary *settings.AgentBoundary `json:"boundary,omitempty"`
}

// FileEditor is een andere worktree die een bestand verandert.
type FileEditor struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
	// Uncommitted: het bestand is in die werkmap veranderd en nog niet gecommit.
	Uncommitted bool `json:"uncommitted"`
	// Committed: de branch veranderde het in eigen commits die nog niet in de basis zitten.
	Committed bool `json:"committed"`
	// Running: er draait een agent in; de worktree is locked.
	Running bool `json:"running"`
	// Status is wat die agent meldde met report_status; nil als hij niets meldde.
	Status *AgentStatus `json:"status,omitempty"`
}

// MaxWhoEditsFiles is hoeveel bestanden WhoEdits in één keer bekijkt.
const MaxWhoEditsFiles = 50

// WorktreeList is wat de cockpit toont.
type WorktreeList struct {
	// Base is de branch van de werkmap in deze tab, waar alles tegen vergeleken wordt; leeg als
	// HEAD daar detached is.
	Base       string         `json:"base"`
	BaseCommit string         `json:"baseCommit"`
	Worktrees  []WorktreeInfo `json:"worktrees"`
	// Groups zijn de opdrachten met meer pogingen (Best-of-N), de oudste eerst.
	Groups []WorktreeGroup `json:"groups"`
}

// WorktreeRemoval zegt hoe ver Remove mag gaan.
type WorktreeRemoval struct {
	// DeleteBranch verwijdert daarna ook de branch van de worktree; terug te halen met Undo.
	DeleteBranch bool `json:"deleteBranch"`
	// Force gaat door ondanks wijzigingen die niet gecommit zijn (die gaan naar de prullenbak).
	Force bool `json:"force"`
	// ForceBranch verwijdert met DeleteBranch ook een branch met commits die nergens anders staan.
	ForceBranch bool `json:"forceBranch"`
	// Unlock gaat door ondanks een lock: de Claude Code die de app er startte, stopt (zie Launcher.Stop), zijn
	// terminals in de app sluiten en de lock gaat weg. Een lock van iemand anders gaat ook weg; wat die nog doet, loopt
	// door zonder map.
	Unlock bool `json:"unlock"`
}

// LaunchedAgent is een Claude Code die de app in een terminal startte.
type LaunchedAgent struct {
	PID int
	// Started is wanneer het proces begon; nul als dat niet te bepalen was.
	Started time.Time
	// Wait keert terug als Claude Code stopt.
	Wait func()
}

// Launcher start Claude Code in een terminal of in Claude Desktop; in de desktop-app is dat
// package desktop.
type Launcher interface {
	// Launch opent een terminal met de agent van start (agentcli) in dir, met start.Task als eerste prompt (leeg:
	// zonder) en start.Model als model (leeg: zijn standaard). De opdracht gaat als los argument naar de agent, nooit
	// via een shell.
	Launch(dir string, start agentcli.Start) (LaunchedAgent, error)
	// Running zegt of het proces pid nog loopt en op started begon.
	Running(pid int, started time.Time) bool
	// Stop stopt het proces pid als het op started begon, en wacht tot het weg is. Loopt het niet meer, dan is dat
	// geen fout.
	Stop(pid int, started time.Time) error
	// OpenDesktop opent in Claude Desktop een nieuwe Claude Code-sessie in dir. Die sessie is
	// geen proces van de app: er is geen pid om te volgen.
	OpenDesktop(dir string) error
}

// agentLock is de reden van de lock die de app op een worktree zet zolang de Claude Code loopt
// die hij er startte, met het pid en de starttijd van het proces. Zo herkent de app na een
// herstart zijn eigen lock, en ziet hij of die Claude Code nog loopt.
var agentLock = regexp.MustCompile(`^Claude Code, started by Git Client MX \(pid ([0-9]{1,10}), ([0-9TZ:.+-]{1,40})\)$`)

func agentLockReason(agent LaunchedAgent) string {
	return fmt.Sprintf("Claude Code, started by Git Client MX (pid %d, %s)", agent.PID, agent.Started.UTC().Format(time.RFC3339Nano))
}

// parseAgentLock leest een reden van agentLockReason; ok is onwaar bij elke andere lock, zoals
// die van Claude Code zelf of van de gebruiker.
func parseAgentLock(reason string) (pid int, started time.Time, ok bool) {
	match := agentLock.FindStringSubmatch(reason)
	if match == nil {
		return 0, time.Time{}, false
	}

	pid, err := strconv.Atoi(match[1])
	if err != nil {
		return 0, time.Time{}, false
	}
	started, err = time.Parse(time.RFC3339Nano, match[2])
	if err != nil {
		return 0, time.Time{}, false
	}

	return pid, started, true
}

// WorktreeService is de cockpit voor worktrees en de agents die erin werken.
type WorktreeService struct {
	workspace *Workspace
	trash     func(paths []string) error
	launch    Launcher
	terminals *TerminalService
	statuses  *AgentStatuses
	// lookPath zoekt het programma van een agent op het PATH (exec.LookPath; een test zet een andere).
	lookPath func(file string) (string, error)
	// queued zegt of een worktree in de merge-wachtrij staat; nil zonder wachtrij (NewMergeQueue zet hem).
	queued func(path string) bool
	// awaited zegt of een agent met wait_for_queue_event op de uitslag van een worktree wacht; nil zonder wachtrij.
	awaited func(path string) bool
	// boundaries zijn de grenzen voor agents; nil zonder (zie NewBoundaryService).
	boundaries *BoundaryService
	// stuck weet welke agents vast lijken te zitten; nil zonder (zie WatchStuckAgents).
	stuck *StuckWatch
	// trials is de map met de tijdelijke worktrees van de merge-wachtrij (defaultTrialRoot); List
	// laat ze weg.
	trials string
	// prompts bewaart de opdracht van elke nieuwe agent (zie NewPromptService); nil bewaart niets.
	prompts *PromptService
	// notes geeft de onderwerpen van het notitieblok aan een nieuwe agent, als de gebruiker dat aanzette (zie
	// GiveNotesTopicsTo); nil geeft niets.
	notes *NotesService
	// setups: zie GiveSetupsTo.
	setups WorktreeSetups
	// shots: zie EnableScreenshots.
	shots shots
	// watchPage: zie EnablePageWatch; nil kan geen web-app volgen.
	watchPage PageWatcher
	// openPage en pick: zie EnablePointing; pick nil kan niets aanwijzen. points is het aanwijzen per worktree (118).
	openPage PageOpener
	pick     ElementPicker
	points   map[string]*pointState

	mu sync.Mutex
	// conflicts onthoudt MergeConflicts per paar commits: die uitkomst verandert nooit, en
	// merge-tree schrijft bij elke aanroep objecten.
	conflicts map[[2]string][]string
	// changed onthoudt per basis en branch welke bestanden de branch zelf veranderde.
	changed map[[2]string][]string
	// stats onthoudt per basis en branch de diffstat van een poging.
	stats map[[2]string]DiffStat
	// excluded zijn de repositories waarin de map met agent-worktrees al uitgesloten is.
	excluded map[string]bool

	// groups bewaart de groepen pogingen van Best-of-N (zie KeepGroupsIn); groupsMu houdt lezen
	// en schrijven ervan bij elkaar.
	groups   AgentGroups
	groupsMu sync.Mutex
	// parents bewaart op welke agent-branch een agent-branch begon (zie agent_chains.go).
	parents AgentParents
}

// NewWorktreeService maakt een WorktreeService. launch is nil waar de app geen terminal kan
// openen, zoals in de servermodus; terminals start Claude Code in de app zelf (StartAgentInApp).
// De groepen pogingen van Best-of-N staan in het geheugen, tot KeepGroupsIn een andere plek geeft.
func NewWorktreeService(workspace *Workspace, trash func(paths []string) error, launch Launcher, terminals *TerminalService, statuses *AgentStatuses) *WorktreeService {
	return &WorktreeService{
		workspace: workspace,
		trash:     trash,
		launch:    launch,
		terminals: terminals,
		statuses:  statuses,
		lookPath:  exec.LookPath,
		trials:    defaultTrialRoot(),
		conflicts: map[[2]string][]string{},
		changed:   map[[2]string][]string{},
		stats:     map[[2]string]DiffStat{},
		excluded:  map[string]bool{},
		groups:    &memoryGroups{},
		parents:   &memoryParents{},
	}
}

// List geeft de werkmappen van de repository in root, vergeleken met de branch van root.
func (s *WorktreeService) List(ctx context.Context, root string) (WorktreeList, error) {
	if err := s.workspace.require(root); err != nil {
		return WorktreeList{}, err
	}

	s.stuck.prune()

	runner := s.workspace.git

	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return WorktreeList{}, toError(err)
	}
	head, err := runner.Head(ctx, root)
	if err != nil {
		return WorktreeList{}, toError(err)
	}
	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return WorktreeList{}, toError(err)
	}

	list := WorktreeList{Base: head.Branch, BaseCommit: head.Commit, Worktrees: []WorktreeInfo{}}
	agentDir := ""
	if len(worktrees) > 0 {
		agentDir = filepath.Join(worktrees[0].Path, agentFolder)
	}

	for i, wt := range worktrees {
		// Een proef-merge van de merge-wachtrij is geen werkmap van de gebruiker of een agent.
		if wt.Bare || isTrial(wt.Path, s.trials) {
			continue
		}
		s.releaseStaleLock(ctx, root, &wt)

		info := WorktreeInfo{
			Path:       wt.Path,
			Name:       filepath.Base(wt.Path),
			Branch:     wt.Branch,
			Head:       wt.Head,
			Detached:   wt.Detached,
			Main:       i == 0,
			Current:    samePath(wt.Path, root),
			Agent:      i > 0 && insidePath(wt.Path, agentDir),
			Locked:     wt.Locked,
			LockReason: wt.LockReason,
			Prunable:   wt.Prunable,
			Conflicts:  []string{},
			Overlaps:   []WorktreeOverlap{},
			Editing:    []WorktreeOverlap{},
			Boundaries: []BoundaryFile{},
		}
		for _, b := range branches {
			if !b.Remote && b.Name == wt.Branch && wt.Branch != "" {
				info.Subject, info.CommitTime = b.Subject, b.CommitTime
			}
		}
		if info.Agent {
			chosen := s.workspace.agentModelOf(ctx, root, wt.Branch)
			info.CLI, info.AgentModel = chosen.CLI, chosen.Model
			info.SafetyNet = s.workspace.safetyNetOf(ctx, root, wt.Branch)
		}
		if !wt.Prunable {
			s.readWorkingTree(ctx, &info)
		}
		if !info.Current && head.Commit != "" && wt.Head != "" {
			s.compare(ctx, root, head.Commit, &info)
		}
		if status, ok := s.statuses.get(wt.Path); ok {
			info.Status = &status
		}
		info.Stuck = s.stuck.get(wt.Path)

		list.Worktrees = append(list.Worktrees, info)
	}

	s.stampOrigins(ctx, root, worktrees, list.Worktrees)
	s.addOverlaps(ctx, root, head.Commit, list.Worktrees)
	addEditing(list.Worktrees)
	if len(worktrees) > 0 {
		s.boundaries.rules(worktrees[0].Path).mark(list.Worktrees)
	}
	markSafetyNets(list.Worktrees)

	if slices.ContainsFunc(list.Worktrees, func(info WorktreeInfo) bool { return info.Agent }) {
		s.excludeAgentFolder(ctx, root)
	}
	if len(worktrees) > 0 {
		s.addGroups(ctx, root, worktrees[0].Path, head.Commit, &list)
		s.addChains(ctx, root, worktrees[0].Path, head.Commit, branches, &list)
	}

	return list, nil
}

// stampOrigins geeft de nieuwe commits van de agent-worktrees in list een herkomst (zie provenance.go).
func (s *WorktreeService) stampOrigins(ctx context.Context, root string, worktrees []git.Worktree, list []WorktreeInfo) {
	if len(worktrees) == 0 {
		return
	}

	var targets []originTarget
	for _, info := range list {
		if info.Agent && !info.Prunable && info.Head != "" {
			targets = append(targets, originTarget{Path: info.Path, Head: info.Head})
		}
	}
	s.workspace.stampOrigins(ctx, root, worktrees[0].Path, worktrees[0].Head, targets)
}

// excludeAgentFolder houdt .claude/worktrees uit Wijzigingen, ook als Claude Code de worktrees
// maakte en niet de app: anders staat daar "?? .claude/". Eén keer per repository; de regel in
// .git/info/exclude is lokaal en verandert niets aan wat er gecommit wordt.
func (s *WorktreeService) excludeAgentFolder(ctx context.Context, root string) {
	key := pathKey(root)

	s.mu.Lock()
	done := s.excluded[key]
	s.excluded[key] = true
	s.mu.Unlock()

	if !done {
		_ = s.workspace.git.ExcludeLocally(ctx, root, agentExclude) //nolint:errcheck // Zonder de regel werkt alles, alleen staat de map in Wijzigingen.
	}
}

// readWorkingTree telt de wijzigingen in de werkmap zelf, en wanneer daar het laatst iets veranderde.
func (s *WorktreeService) readWorkingTree(ctx context.Context, info *WorktreeInfo) {
	info.LastActivity = info.CommitTime

	status, err := s.workspace.git.Status(ctx, info.Path)
	if err != nil {
		return
	}
	info.Changed = len(status.Files)
	info.uncommitted = make([]string, 0, len(status.Files))
	for _, f := range status.Files {
		info.uncommitted = append(info.uncommitted, f.Path)
		if f.OrigPath != "" {
			info.uncommitted = append(info.uncommitted, f.OrigPath)
		}
	}

	for i, f := range status.Files {
		if i == maxActivityFiles {
			break
		}
		if stat, err := os.Stat(filepath.Join(info.Path, filepath.FromSlash(f.Path))); err == nil && stat.ModTime().After(info.LastActivity) {
			info.LastActivity = stat.ModTime()
		}
	}
}

// compare vult Ahead, Behind en Conflicts tegenover de basis.
func (s *WorktreeService) compare(ctx context.Context, root, base string, info *WorktreeInfo) {
	ahead, behind, err := s.workspace.git.Divergence(ctx, root, base, info.Head)
	if err != nil {
		return
	}
	info.Ahead, info.Behind = ahead, behind

	if ahead > 0 {
		// Wat al in de basis staat, is ook voor de andere agents geen openstaand werk meer.
		if empty, err := s.workspace.git.AddsNothing(ctx, root, base, info.Head); err == nil && empty {
			info.Contained = true

			return
		}
	}

	if ahead > 0 {
		if files, ok := s.changedFiles(ctx, root, base, info.Head); ok {
			info.committed = files
		}
	}

	// Alleen als beide kanten iets eigens hebben, kan er een conflict zijn; anders is het een
	// fast-forward, of valt er niets te mergen.
	if ahead > 0 && behind > 0 {
		if files, ok := s.mergeConflicts(ctx, root, base, info.Head); ok {
			info.Conflicts = files
		}
	}
}

// addOverlaps vergelijkt de agent-branches met eigen commits onderling. Een overlap is een
// bestand dat beide agents zelf veranderden en waarin ze zouden conflicteren. Een conflict dat
// alleen komt doordat de ene agent een nieuwere basis heeft dan de andere, telt niet: dat staat
// al bij Conflicts van die andere.
func (s *WorktreeService) addOverlaps(ctx context.Context, root, base string, list []WorktreeInfo) {
	if base == "" {
		return
	}

	var agents []int
	for i, info := range list {
		if info.Agent && !info.Current && info.Ahead > 0 {
			agents = append(agents, i)
		}
	}
	if len(agents) > maxOverlapAgents {
		agents = agents[:maxOverlapAgents]
	}

	for x, i := range agents {
		for _, j := range agents[x+1:] {
			a, b := &list[i], &list[j]
			if a.Head == b.Head {
				continue
			}
			files := s.sharedConflicts(ctx, root, base, a.Head, b.Head)
			if len(files) == 0 {
				continue
			}
			a.Overlaps = append(a.Overlaps, WorktreeOverlap{Name: b.Name, Path: b.Path, Files: files})
			b.Overlaps = append(b.Overlaps, WorktreeOverlap{Name: a.Name, Path: a.Path, Files: files})
		}
	}
}

// addEditing zet bij elke worktree de andere die nu dezelfde bestanden veranderen (Editing). Alle
// worktrees doen mee, ook de hoofdwerkmap: werkt de gebruiker zelf in een bestand dat een agent
// ook verandert, dan is dat net zo goed een botsing in wording.
func addEditing(list []WorktreeInfo) {
	for i := range list {
		for j := i + 1; j < len(list); j++ {
			a, b := &list[i], &list[j]
			files := editedByBoth(a, b)
			if len(files) == 0 {
				continue
			}
			a.Editing = append(a.Editing, WorktreeOverlap{Name: b.Name, Path: b.Path, Files: files})
			b.Editing = append(b.Editing, WorktreeOverlap{Name: a.Name, Path: a.Path, Files: files})
		}
	}
}

// editedByBoth zijn de bestanden die a en b allebei raken, gesorteerd, waarvan minstens één kant
// ze nog niet gecommit heeft.
func editedByBoth(a, b *WorktreeInfo) []string {
	if len(a.uncommitted) == 0 && len(b.uncommitted) == 0 {
		return nil
	}

	uncommittedA, touchedA := fileSets(a)
	uncommittedB, touchedB := fileSets(b)

	var shared []string
	for file := range touchedA {
		if touchedB[file] && (uncommittedA[file] || uncommittedB[file]) {
			shared = append(shared, file)
		}
	}
	slices.Sort(shared)

	return shared
}

// fileSets zijn de bestanden van info als verzameling: ongecommit, en alles wat hij raakt.
func fileSets(info *WorktreeInfo) (uncommitted, touched map[string]bool) {
	uncommitted = make(map[string]bool, len(info.uncommitted))
	touched = make(map[string]bool, len(info.uncommitted)+len(info.committed))
	for _, file := range info.uncommitted {
		uncommitted[file] = true
		touched[file] = true
	}
	for _, file := range info.committed {
		touched[file] = true
	}

	return uncommitted, touched
}

// WhoEdits zegt per bestand welke andere worktrees het veranderen, gezien vanuit de worktree van
// een agent: ongecommit in hun werkmap, of in eigen commits die nog niet in de basis zitten. Zo kan
// een agent uitwijken voordat hij een bestand aanpast waar een andere agent al in werkt.
//
// worktree is een absoluut pad in een worktree van een repository die in de app open is, zoals de
// werkmap van de agent. files zijn paden vanaf de root van die worktree, of absolute paden erin.
func (s *WorktreeService) WhoEdits(ctx context.Context, worktree string, files []string) ([]FileEditors, error) {
	if worktree == "" || !filepath.IsAbs(worktree) {
		return nil, invalidArgument("worktree must be an absolute path")
	}
	if len(files) == 0 || len(files) > MaxWhoEditsFiles {
		return nil, invalidArgument(fmt.Sprintf("give 1 to %d files", MaxWhoEditsFiles))
	}

	root, own := s.workspace.worktreeOf(ctx, worktree)
	if root == "" {
		return nil, invalidArgument("not a worktree of a repository that is open in Git Client MX: " + textutil.Clip(worktree, 200))
	}

	paths := make([]string, len(files))
	for i, file := range files {
		path, err := worktreeFile(own, file)
		if err != nil {
			return nil, err
		}
		paths[i] = path
	}

	list, err := s.List(ctx, root)
	if err != nil {
		return nil, err
	}
	// De grenzen gelden ook als de agent in de hoofdwerkmap werkt: het gaat om wie er vraagt.
	boundaries := s.boundaries.rulesFor(ctx, root)

	result := make([]FileEditors, 0, len(paths))
	for _, path := range paths {
		entry := FileEditors{File: path, Editors: []FileEditor{}}
		if boundary, ok := boundaries.match(path); ok {
			entry.Boundary = &boundary
		}
		for _, info := range list.Worktrees {
			if samePath(info.Path, own) {
				continue
			}
			uncommitted, committed := containsFile(info.uncommitted, path), containsFile(info.committed, path)
			if !uncommitted && !committed {
				continue
			}
			entry.Editors = append(entry.Editors, FileEditor{
				Name:        info.Name,
				Path:        info.Path,
				Branch:      info.Branch,
				Uncommitted: uncommitted,
				Committed:   committed,
				Running:     info.Locked,
				Status:      info.Status,
			})
		}
		result = append(result, entry)
	}

	return result, nil
}

// worktreeFile zet file om naar een pad vanaf de root van worktree, met "/", zoals git status het
// geeft. Een absoluut pad moet in die worktree liggen; een relatief pad mag er niet uit gaan.
func worktreeFile(worktree, file string) (string, error) {
	file = strings.TrimSpace(file)
	if filepath.IsAbs(file) {
		// Rel vergelijkt op Windows zonder op hoofdletters te letten, en houdt die van file.
		rel, err := filepath.Rel(worktree, file)
		if err != nil || !insidePath(file, worktree) || samePath(file, worktree) {
			return "", invalidArgument("not a file in your worktree: " + textutil.Clip(file, 200))
		}
		file = rel
	}

	file = filepath.ToSlash(filepath.Clean(filepath.FromSlash(file)))
	if err := validPath(file); err != nil {
		return "", err
	}

	return file, nil
}

// containsFile zegt of file in files staat. Op Windows zonder op hoofdletters te letten: een agent
// kan Sync.go schrijven waar git sync.go zegt, en het bestandssysteem ziet dat als hetzelfde.
func containsFile(files []string, file string) bool {
	if runtime.GOOS != "windows" {
		return slices.Contains(files, file)
	}

	return slices.ContainsFunc(files, func(f string) bool { return strings.EqualFold(f, file) })
}

// sharedConflicts zijn de bestanden waarin a en b conflicteren én die ze allebei zelf veranderden
// sinds ze van base afsplitsten.
func (s *WorktreeService) sharedConflicts(ctx context.Context, root, base, a, b string) []string {
	conflicts, ok := s.mergeConflicts(ctx, root, a, b)
	if !ok || len(conflicts) == 0 {
		return nil
	}
	ownA, okA := s.changedFiles(ctx, root, base, a)
	ownB, okB := s.changedFiles(ctx, root, base, b)
	if !okA || !okB {
		return nil
	}

	var shared []string
	for _, file := range conflicts {
		if slices.Contains(ownA, file) && slices.Contains(ownB, file) {
			shared = append(shared, file)
		}
	}

	return shared
}

// changedFiles is git.RangeFiles als lijst paden (ook het oude pad bij een hernoeming), met een
// geheugen per basis en branch.
func (s *WorktreeService) changedFiles(ctx context.Context, root, base, head string) ([]string, bool) {
	key := [2]string{base, head}

	s.mu.Lock()
	paths, ok := s.changed[key]
	s.mu.Unlock()
	if ok {
		return paths, true
	}

	files, err := s.workspace.git.RangeFiles(ctx, root, base, head)
	if err != nil {
		return nil, false
	}
	paths = []string{}
	for _, f := range files {
		paths = append(paths, f.Path)
		if f.OrigPath != "" {
			paths = append(paths, f.OrigPath)
		}
	}

	s.mu.Lock()
	if len(s.changed) >= maxConflictCache {
		clear(s.changed)
	}
	s.changed[key] = paths
	s.mu.Unlock()

	return paths, true
}

// mergeConflicts is git.MergeConflicts met een geheugen. ok is onwaar als git het niet kon
// bepalen, zoals bij branches zonder gemeenschappelijke geschiedenis.
func (s *WorktreeService) mergeConflicts(ctx context.Context, root, a, b string) ([]string, bool) {
	key := [2]string{a, b}
	if b < a {
		key = [2]string{b, a}
	}

	s.mu.Lock()
	files, ok := s.conflicts[key]
	s.mu.Unlock()
	if ok {
		return files, true
	}

	files, err := s.workspace.git.MergeConflicts(ctx, root, key[0], key[1])
	if err != nil {
		return nil, false
	}

	s.mu.Lock()
	if len(s.conflicts) >= maxConflictCache {
		clear(s.conflicts)
	}
	s.conflicts[key] = files
	s.mu.Unlock()

	return files, true
}

// Files geeft de bestanden die de branch van de worktree op path veranderde sinds hij van de
// basis afsplitste: wat een merge zou binnenbrengen.
func (s *WorktreeService) Files(ctx context.Context, root, path string) ([]CommitFile, error) {
	wt, base, err := s.withBase(ctx, root, path)
	if err != nil {
		return nil, err
	}

	files, err := s.workspace.git.RangeFiles(ctx, root, base, wt.Head)
	if err != nil {
		return nil, toError(err)
	}

	// Zonder telling (een fout van git) zijn er alleen geen staafjes.
	stats, _ := s.workspace.git.RangeFileStats(ctx, root, base, wt.Head)

	result := make([]CommitFile, 0, len(files))
	for _, f := range files {
		result = append(result, toCommitFile(f, stats))
	}

	return result, nil
}

// Diff geeft de diff van één bestand uit Files.
func (s *WorktreeService) Diff(ctx context.Context, root, path, file, origPath string, ignoreWhitespace bool) (FileDiff, error) {
	if err := validPath(file); err != nil {
		return FileDiff{}, err
	}
	if origPath != "" {
		if err := validPath(origPath); err != nil {
			return FileDiff{}, err
		}
	}

	wt, base, err := s.withBase(ctx, root, path)
	if err != nil {
		return FileDiff{}, err
	}

	diff, err := s.workspace.git.RangeDiff(ctx, root, base, wt.Head, file, origPath, git.DiffOptions{IgnoreWhitespace: ignoreWhitespace})
	if err != nil {
		return FileDiff{}, toError(err)
	}

	return toFileDiff(diff), nil
}

// Uncommitted geeft de bestanden in de worktree op path die nog niet gecommit zijn: werkmap tegenover HEAD, ook gestaged en
// niet-gevolgd. Zo is een agent te volgen voordat hij commit.
func (s *WorktreeService) Uncommitted(ctx context.Context, root, path string) ([]CommitFile, error) {
	wt, err := s.withHead(ctx, root, path)
	if err != nil {
		return nil, err
	}

	files, stats, err := s.workspace.git.UncommittedFiles(ctx, wt.Path)
	if err != nil {
		return nil, toError(err)
	}

	result := make([]CommitFile, 0, len(files))
	for _, f := range files {
		result = append(result, toCommitFile(f, stats))
	}

	return result, nil
}

// UncommittedDiff geeft de diff van één bestand uit Uncommitted.
func (s *WorktreeService) UncommittedDiff(ctx context.Context, root, path, file, origPath string, ignoreWhitespace bool) (FileDiff, error) {
	if err := validPathPair(file, origPath); err != nil {
		return FileDiff{}, err
	}
	wt, err := s.withHead(ctx, root, path)
	if err != nil {
		return FileDiff{}, err
	}

	diff, err := s.workspace.git.UncommittedDiff(ctx, wt.Path, file, origPath, git.DiffOptions{IgnoreWhitespace: ignoreWhitespace})
	if err != nil {
		return FileDiff{}, toError(err)
	}

	return toFileDiff(diff), nil
}

// withHead zoekt de worktree op path, die een commit moet hebben.
func (s *WorktreeService) withHead(ctx context.Context, root, path string) (git.Worktree, error) {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return git.Worktree{}, err
	}
	if wt.Head == "" {
		return git.Worktree{}, invalidArgument("no commits to compare")
	}

	return wt, nil
}

// withBase zoekt de worktree op path en de commit van de basis.
func (s *WorktreeService) withBase(ctx context.Context, root, path string) (git.Worktree, string, error) {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return git.Worktree{}, "", err
	}

	head, err := s.workspace.git.Head(ctx, root)
	if err != nil {
		return git.Worktree{}, "", toError(err)
	}
	if head.Commit == "" || wt.Head == "" {
		return git.Worktree{}, "", invalidArgument("no commits to compare")
	}

	return wt, head.Commit, nil
}

// Create maakt een agent-worktree: de map .claude/worktrees/<name> met een nieuwe branch
// agent/<name> op base, een lokale branch (leeg is de branch van root). Het resultaat is het pad.
// Heeft de branch van root nog geen commits, dan maakt Create eerst een lege "Initial commit".
func (s *WorktreeService) Create(ctx context.Context, root, name, base string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	if !worktreeName.MatchString(name) || reservedName.MatchString(name) {
		return "", &Error{Code: CodeInvalidWorktreeName}
	}

	runner := s.workspace.git

	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", &Error{Code: CodeInternal, Detail: "git listed no worktrees"}
	}

	commit, err := s.baseCommit(ctx, root, base)
	if err != nil {
		return "", err
	}

	branch := agentBranchPrefix + name
	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if slices.ContainsFunc(branches, func(b git.Branch) bool { return !b.Remote && b.Name == branch }) {
		return "", &Error{Code: CodeWorktreeExists, Detail: "branch " + branch}
	}

	path := filepath.Join(worktrees[0].Path, agentFolder, name)
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return "", &Error{Code: CodeWorktreeExists, Detail: path}
	}
	if err := insideRealPath(worktrees[0].Path, filepath.Join(worktrees[0].Path, agentFolder)); err != nil {
		return "", err
	}

	// Zonder deze regel staat de nieuwe map als niet-gevolgd in Wijzigingen. Lukt het niet, dan
	// werkt de worktree toch; alleen staat hij er dan bij.
	_ = runner.ExcludeLocally(ctx, root, agentExclude) //nolint:errcheck // Zie hierboven.

	if err := runner.AddWorktree(ctx, root, path, branch, commit); err != nil {
		return "", toError(err)
	}
	s.rememberParent(worktrees[0].Path, branch, base)
	s.copyIntoNew(worktrees[0].Path, path)

	return path, nil
}

// insideRealPath controleert dat dir, na het volgen van symlinks en junctions, nog in root ligt.
// Een repository kan .claude/worktrees als symlink meebrengen; de worktree zou dan buiten de
// repository terechtkomen. Bestaat dir nog niet, dan is er niets om te volgen.
func insideRealPath(root, dir string) error {
	realDir, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if !insidePath(realDir, realRoot) {
		return invalidArgument("the agent folder points outside the repository")
	}

	return nil
}

// baseCommit is de commit van lokale branch base, of van HEAD in root als base leeg is.
func (s *WorktreeService) baseCommit(ctx context.Context, root, base string) (string, error) {
	runner := s.workspace.git

	if base == "" {
		head, err := runner.Head(ctx, root)
		if err != nil {
			return "", toError(err)
		}
		if head.Commit == "" {
			// Een nieuwe repository: een agent-branch begint op een commit, dus maken we een lege.
			// De bestanden die er al staan, blijven ongecommit in de hoofdwerkmap.
			if !head.Unborn || head.Detached || head.Branch == "" {
				return "", invalidArgument("the branch has no commits yet")
			}

			commit, err := runner.CreateInitialCommit(ctx, root)
			if err != nil {
				return "", toError(err)
			}

			return commit, nil
		}

		return head.Commit, nil
	}

	branches, err := runner.Branches(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	for _, b := range branches {
		if !b.Remote && b.Name == base {
			return b.Commit, nil
		}
	}

	return "", invalidArgument("unknown branch: " + base)
}

// DismissStuck haalt de melding weg dat de agent in de worktree op path vast lijkt te zitten, omdat de gebruiker haar wegklikte (zie
// StuckWatch). Zonder melding is dat geen fout. Een volgende keer vastzitten is een nieuwe melding.
func (s *WorktreeService) DismissStuck(ctx context.Context, root, path string) error {
	if _, err := s.find(ctx, root, path); err != nil {
		return err
	}

	s.stuck.dismiss(path)

	return nil
}

// Remove haalt de worktree op path weg. Draait er een agent (locked), dan weigert Remove, behalve
// met Unlock. Met wijzigingen die niet gecommit zijn alleen met Force; de map gaat dan naar de
// prullenbak. Dat geldt ook als de map genegeerde bestanden heeft, ook zonder Force.
func (s *WorktreeService) Remove(ctx context.Context, root, path string, removal WorktreeRemoval) error {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return err
	}

	runner := s.workspace.git
	s.releaseStaleLock(ctx, root, &wt)

	switch {
	case samePath(wt.Path, root) || s.workspace.IsOpen(wt.Path):
		return invalidArgument("this worktree is open in the app; close its tab first")
	case wt.Locked && !removal.Unlock:
		return &Error{Code: CodeWorktreeLocked, Detail: wt.LockReason}
	}

	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return toError(err)
	}
	if samePath(worktrees[0].Path, wt.Path) {
		return invalidArgument("the main worktree cannot be removed")
	}
	if wt.Locked {
		if err := s.forceUnlock(ctx, root, &wt); err != nil {
			return err
		}
	}

	if wt.Prunable {
		if err := runner.PruneWorktrees(ctx, root); err != nil {
			return toError(err)
		}
	} else if err := s.removeWorkingTree(ctx, root, wt, removal.Force); err != nil {
		return err
	}
	s.statuses.forget(wt.Path)

	if removal.DeleteBranch && wt.Branch != "" {
		return NewBranchService(s.workspace).Delete(ctx, root, wt.Branch, removal.ForceBranch)
	}

	return nil
}

func (s *WorktreeService) removeWorkingTree(ctx context.Context, root string, wt git.Worktree, force bool) error {
	runner := s.workspace.git

	status, err := runner.Status(ctx, wt.Path)
	if err != nil {
		return toError(err)
	}
	if len(status.Files) > 0 && !force {
		return &Error{Code: CodeWorktreeDirty}
	}

	// Git verwijdert genegeerde bestanden (.env, node_modules) zonder ze te tellen als wijziging.
	// Zijn die er, dan gaat de map net als bij Force naar de prullenbak, zodat ze terug te halen
	// zijn. Kan git dat niet bepalen, dan is dat ook de veilige kant.
	ignored, err := runner.HasIgnored(ctx, wt.Path)
	if len(status.Files) == 0 && err == nil && !ignored {
		return toError(runner.RemoveWorktree(ctx, root, wt.Path))
	}
	// Snapshot-refs zijn gedeeld: ook na het weghalen is het ongecommitte werk vanuit de andere
	// worktrees terug te zetten. De prullenbak heeft daarnaast de genegeerde bestanden.
	if len(status.Files) > 0 {
		s.workspace.safetySnapshot(ctx, wt.Path, SnapshotRemoveWorktree)
	}

	// Niet weggooien maar naar de prullenbak: wat de agent nog niet committe, is zo terug te halen.
	if err := s.trash([]string{wt.Path}); err != nil {
		return toError(err)
	}

	return toError(runner.PruneWorktrees(ctx, root))
}

// Prune ruimt de vermeldingen op van worktrees waarvan de map weg is.
func (s *WorktreeService) Prune(ctx context.Context, root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	return toError(s.workspace.git.PruneWorktrees(ctx, root))
}

// StartAgent opent een terminal met Claude Code in de worktree op path. Zolang die Claude Code
// loopt, heeft de worktree een lock: de cockpit toont hem als Running, en Remove weigert. Heeft
// de worktree al een lock, dan werkt daar al een agent, en weigert StartAgent.
func (s *WorktreeService) StartAgent(ctx context.Context, root, path string) error {
	return s.startAgent(ctx, root, path, "")
}

// StartTask is StartAgent met task als eerste prompt van Claude Code: zo begint een poging van
// Best-of-N meteen aan de opdracht. De opdracht gaat als los argument naar Claude Code, nooit via
// een shell; zie validTask voor wat er mag.
func (s *WorktreeService) StartTask(ctx context.Context, root, path, task string) error {
	task, err := validTask(task)
	if err != nil {
		return err
	}

	return s.startAgent(ctx, root, path, task)
}

func (s *WorktreeService) startAgent(ctx context.Context, root, path, task string) error {
	wt, err := s.readyWorktree(ctx, root, path)
	if err != nil {
		return err
	}

	task = s.taskOrPending(ctx, root, wt.Branch, task)
	chosen := s.workspace.agentModelOf(ctx, root, wt.Branch)
	agent, err := s.launch.Launch(wt.Path, agentcli.Start{CLI: chosen.CLI, Task: s.withNotes(ctx, root, task), Model: chosen.Model})
	if err != nil {
		return agentLaunchError(err, chosen.CLI)
	}
	s.workspace.forgetPendingTask(ctx, root, wt.Branch)
	s.lockWhileRunning(ctx, root, wt.Path, agent)

	return nil
}

// taskOrPending is task, of zonder opdracht die van de branch: de agent is aangemaakt met "Do not start it" en
// wordt nu pas gestart.
func (s *WorktreeService) taskOrPending(ctx context.Context, root, branch, task string) string {
	if task != "" {
		return task
	}

	return s.workspace.pendingTaskOf(ctx, root, branch)
}

// GiveNotesTopicsTo laat worktrees de onderwerpen van het notitieblok in notes achter de opdracht van een nieuwe agent zetten,
// als de gebruiker dat aanzette. Een functie en geen methode: Wails maakt van elke methode van een service een binding.
func GiveNotesTopicsTo(worktrees *WorktreeService, notes *NotesService) {
	worktrees.mu.Lock()
	defer worktrees.mu.Unlock()

	worktrees.notes = notes
}

// withNotes zet de onderwerpen van het notitieblok achter task. Zonder opdracht blijft het leeg: een agent die zonder prompt
// start, krijgt er ook geen, want alleen een lijst onderwerpen is geen werk.
func (s *WorktreeService) withNotes(ctx context.Context, root, task string) string {
	if task == "" {
		return task
	}

	s.mu.Lock()
	notes := s.notes
	s.mu.Unlock()
	if notes == nil {
		return task
	}
	preamble := notes.notesPreamble(ctx, root)
	if preamble == "" {
		return task
	}

	return task + "\n\n" + preamble
}

// StartAgentInApp start Claude Code in de worktree op path, in een terminal in de app zelf (zie
// TerminalService), met dezelfde lock als StartAgent. Anders dan in een eigen terminal stopt
// Claude Code dan als de app stopt.
func (s *WorktreeService) StartAgentInApp(ctx context.Context, root, path string) (Terminal, error) {
	return s.startAgentInApp(ctx, root, path, "")
}

// StartShellInApp opent een gewone shell in de map van de repository in root, in een terminal in
// de app zelf: zonder Claude Code, en dus ook zonder lock op een worktree. Soms wil je gewoon een
// terminal die nergens aan gebonden is.
func (s *WorktreeService) StartShellInApp(root string) (Terminal, error) {
	if err := s.workspace.require(root); err != nil {
		return Terminal{}, err
	}
	if s.terminals == nil {
		return Terminal{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	return s.terminals.startShell(root, "Terminal")
}

// StartTaskInApp is StartAgentInApp met task als eerste prompt van Claude Code, zoals StartTask.
func (s *WorktreeService) StartTaskInApp(ctx context.Context, root, path, task string) (Terminal, error) {
	task, err := validTask(task)
	if err != nil {
		return Terminal{}, err
	}

	return s.startAgentInApp(ctx, root, path, task)
}

func (s *WorktreeService) startAgentInApp(ctx context.Context, root, path, task string) (Terminal, error) {
	wt, err := s.readyWorktree(ctx, root, path)
	if err != nil {
		return Terminal{}, err
	}
	if s.terminals == nil {
		return Terminal{}, &Error{Code: CodeUnsupported, Detail: "terminals are only possible in the desktop app"}
	}

	task = s.taskOrPending(ctx, root, wt.Branch, task)
	chosen := s.workspace.agentModelOf(ctx, root, wt.Branch)
	start := agentcli.Start{CLI: chosen.CLI, Task: s.withNotes(ctx, root, task), Model: chosen.Model}
	terminal, agent, err := s.terminals.startAgent(wt.Path, filepath.Base(wt.Path), start)
	if err != nil {
		return Terminal{}, agentLaunchError(err, chosen.CLI)
	}
	s.workspace.forgetPendingTask(ctx, root, wt.Branch)
	s.terminals.bindRoot(terminal.ID, root)
	s.lockWhileRunning(ctx, root, wt.Path, agent)

	return terminal, nil
}

// lockWhileRunning locked de worktree op path zolang de Claude Code van agent loopt.
//
// Zonder starttijd kan de app na een herstart niet zien of dit proces nog loopt; dan liever geen
// lock dan een die blijft hangen. Lukt de lock niet, dan loopt Claude Code toch; alleen houdt de
// cockpit hem dan niet tegen.
func (s *WorktreeService) lockWhileRunning(ctx context.Context, root, path string, agent LaunchedAgent) {
	if agent.Started.IsZero() || agent.Wait == nil {
		return
	}
	reason := agentLockReason(agent)
	if err := s.workspace.git.LockWorktree(ctx, root, path, reason); err != nil {
		return
	}
	s.statuses.changed(path)

	go s.unlockWhenDone(root, path, reason, agent.Wait)
}

// OpenInClaudeDesktop opent in Claude Desktop een nieuwe Claude Code-sessie in de worktree op
// path; Claude Desktop vraagt eerst of de gebruiker de map vertrouwt. Anders dan bij StartAgent
// is die sessie geen proces van de app: de worktree krijgt geen lock, en de cockpit ziet niet of
// ze nog loopt. Heeft de worktree al een lock, dan werkt daar al een agent, en weigert ook dit.
func (s *WorktreeService) OpenInClaudeDesktop(ctx context.Context, root, path string) error {
	wt, err := s.agentWorktree(ctx, root, path)
	if err != nil {
		return err
	}
	if err := s.launch.OpenDesktop(wt.Path); err != nil {
		return launchError(err, CodeClaudeDesktopNotFound)
	}

	return nil
}

// readyWorktree is agentWorktree nadat het setupcommando er klaar is. Na het wachten kijkt het opnieuw: intussen kan er een
// andere agent begonnen zijn, of de worktree weg zijn.
func (s *WorktreeService) readyWorktree(ctx context.Context, root, path string) (git.Worktree, error) {
	wt, err := s.agentWorktree(ctx, root, path)
	if err != nil {
		return git.Worktree{}, err
	}
	waited, err := s.waitForSetup(ctx, wt.Path)
	if err != nil {
		return git.Worktree{}, err
	}
	if waited {
		return s.agentWorktree(ctx, root, path)
	}

	return wt, nil
}

// agentWorktree is de worktree op path, als daar een Claude Code bij kan: de map bestaat nog en
// er werkt geen agent in. Een lock van een Claude Code die de app startte en die niet meer loopt,
// haalt het eerst weg.
func (s *WorktreeService) agentWorktree(ctx context.Context, root, path string) (git.Worktree, error) {
	wt, err := s.find(ctx, root, path)
	if err != nil {
		return git.Worktree{}, err
	}
	if s.launch == nil {
		return git.Worktree{}, &Error{Code: CodeUnsupported, Detail: "starting Claude Code is only possible in the desktop app"}
	}
	if wt.Prunable {
		return git.Worktree{}, &Error{Code: CodeNotFound, Detail: wt.Path}
	}
	s.releaseStaleLock(ctx, root, &wt)
	if wt.Locked {
		return git.Worktree{}, &Error{Code: CodeWorktreeLocked, Detail: wt.LockReason}
	}

	return wt, nil
}

// launchError is de fout voor de frontend als Claude Code niet startte; notFound is de code als
// het programma er niet is (exec.ErrNotFound). Een *Error, zoals van TerminalService, blijft
// zoals hij is.
func launchError(err error, notFound string) *Error {
	var appErr *Error
	switch {
	case errors.As(err, &appErr):
		return appErr
	case errors.Is(err, exec.ErrNotFound):
		return &Error{Code: notFound}
	case errors.Is(err, errors.ErrUnsupported):
		return &Error{Code: CodeUnsupported, Detail: err.Error()}
	default:
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
}

// agentLaunchError is launchError voor het starten van een agent: ontbreekt het programma, dan CodeClaudeNotFound voor
// Claude Code en CodeAgentNotFound (met de naam van de agent) voor een andere.
func agentLaunchError(err error, id string) *Error {
	cli, lookupErr := agentcli.Lookup(id)
	if lookupErr != nil || cli.ID() == agentcli.Claude || !errors.Is(err, exec.ErrNotFound) {
		return launchError(err, CodeClaudeNotFound)
	}

	return &Error{Code: CodeAgentNotFound, Detail: cli.Name() + " (" + cli.Program() + ")"}
}

// unlockWhenDone wacht tot de Claude Code van StartAgent stopt, en haalt dan zijn lock weg.
// Sluit de app eerder, dan doet releaseStaleLock dat na de volgende start.
func (s *WorktreeService) unlockWhenDone(root, path, reason string, wait func()) {
	wait()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return
	}
	for _, wt := range worktrees {
		// Alleen de eigen lock: is de worktree intussen weg of anders gelocked, dan blijft dat zo.
		if samePath(wt.Path, path) && wt.Locked && wt.LockReason == reason {
			if s.workspace.git.UnlockWorktree(ctx, root, wt.Path) == nil {
				s.statuses.changed(wt.Path)
			}
		}
	}
}

// releaseStaleLock haalt de lock van de app weg als de Claude Code die hij startte niet meer
// loopt, zoals na een herstart van de app. Andere locks blijven staan. wt is daarna bijgewerkt.
func (s *WorktreeService) releaseStaleLock(ctx context.Context, root string, wt *git.Worktree) {
	if !wt.Locked || wt.Prunable || s.launch == nil {
		return
	}
	pid, started, ok := parseAgentLock(wt.LockReason)
	if !ok || s.launch.Running(pid, started) {
		return
	}

	if s.workspace.git.UnlockWorktree(ctx, root, wt.Path) == nil {
		wt.Locked, wt.LockReason = false, ""
	}
}

// forceUnlock haalt de lock van wt weg, op verzoek van de gebruiker (WorktreeRemoval.Unlock). Is het de lock van een
// Claude Code die de app startte, dan stopt die eerst: anders werkt hij door in een map die er niet meer is. De
// terminals van de app in de worktree sluiten ook.
func (s *WorktreeService) forceUnlock(ctx context.Context, root string, wt *git.Worktree) error {
	if s.terminals != nil {
		s.terminals.closeIn(wt.Path)
	}
	if err := s.stopOwnAgent(*wt); err != nil {
		return toError(err)
	}

	if err := s.workspace.git.UnlockWorktree(ctx, root, wt.Path); err != nil {
		// Liet de agent bij het stoppen zijn lock zelf al los, dan is er niets meer weg te halen.
		if current, findErr := s.find(ctx, root, wt.Path); findErr != nil || current.Locked {
			return toError(err)
		}
	}
	wt.Locked, wt.LockReason = false, ""

	return nil
}

// stopOwnAgent stopt de Claude Code waarvoor de app de lock van wt zette (agentLockReason), en wacht tot hij weg is: anders
// houdt zijn werkmap de map vast, en kan git hem op Windows niet weghalen. Een andere lock heeft geen proces van de app.
func (s *WorktreeService) stopOwnAgent(wt git.Worktree) error {
	pid, started, ok := parseAgentLock(wt.LockReason)
	if !ok || s.launch == nil {
		return nil
	}
	if err := s.launch.Stop(pid, started); err != nil {
		return fmt.Errorf("stopping the agent (pid %d): %w", pid, err)
	}

	return nil
}

// find zoekt de worktree op path onder de worktrees van root. Zo komt er alleen een pad bij git
// of het bestandssysteem dat git zelf als worktree noemde.
func (s *WorktreeService) find(ctx context.Context, root, path string) (git.Worktree, error) {
	if err := s.workspace.require(root); err != nil {
		return git.Worktree{}, err
	}
	if path == "" || !filepath.IsAbs(path) {
		return git.Worktree{}, invalidArgument("path must be absolute")
	}

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return git.Worktree{}, toError(err)
	}
	for _, wt := range worktrees {
		if !wt.Bare && samePath(wt.Path, path) {
			return wt, nil
		}
	}

	return git.Worktree{}, invalidArgument("unknown worktree: " + textutil.Clip(strings.TrimSpace(path), 200))
}
