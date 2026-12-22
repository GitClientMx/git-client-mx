package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/git"
	"git-client-mx/internal/settings"
)

// Best-of-N: dezelfde opdracht tegelijk in twee of drie agent-worktrees, en dan de beste kiezen.
//
// De app onthoudt welke worktrees bij elkaar horen in zijn instellingen (AgentGroups), per
// repository: de naam van de groep, de opdracht, wanneer hij begon en de branches en mappen van de
// pogingen. Niet alleen aan de naam (<naam>-1, <naam>-2): dan zou elke worktree die toevallig zo
// heet een poging lijken, en waren de opdracht en de begintijd weg. Niet in de repository: een
// agent zou zijn eigen groep dan kunnen aanpassen, en Pick haalt de andere pogingen weg.

const (
	// MaxAttempts is het grootste aantal pogingen van één opdracht.
	MaxAttempts = 3
	// MaxAgentTask is hoe lang een opdracht voor Claude Code mag zijn, in tekens. Hij gaat op de
	// commandoregel, en die is op Windows hoogstens 32.767 UTF-16-tekens, na quoting.
	MaxAgentTask = 6000
)

// AgentGroups bewaart per repository de groepen pogingen; in de desktop-app de instellingen
// (settings.Store). repository is het pad van de hoofdwerkmap.
type AgentGroups interface {
	AgentGroups(repository string) ([]settings.AgentGroup, error)
	SetAgentGroups(repository string, groups []settings.AgentGroup) error
}

// KeepGroupsIn laat worktrees de groepen pogingen in groups bewaren, zoals de instellingen van de
// app; zonder blijven ze in het geheugen. Een functie en geen methode: Wails maakt van elke
// methode van een service een binding voor de frontend.
func KeepGroupsIn(worktrees *WorktreeService, groups AgentGroups) {
	worktrees.groupsMu.Lock()
	defer worktrees.groupsMu.Unlock()

	worktrees.groups = groups
	if parents, ok := groups.(AgentParents); ok {
		worktrees.parents = parents
	}
}

// memoryGroups bewaart de groepen alleen in het geheugen: zonder instellingen, zoals in tests.
type memoryGroups struct {
	mu     sync.Mutex
	groups map[string][]settings.AgentGroup
}

func (m *memoryGroups) AgentGroups(repository string) ([]settings.AgentGroup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.groups[pathKey(repository)]), nil
}

func (m *memoryGroups) SetAgentGroups(repository string, groups []settings.AgentGroup) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.groups == nil {
		m.groups = map[string][]settings.AgentGroup{}
	}
	m.groups[pathKey(repository)] = slices.Clone(groups)

	return nil
}

// WorktreeGroup zijn de pogingen van één opdracht in de cockpit (WorktreeList.Groups).
type WorktreeGroup struct {
	// Name is de naam van de groep; de worktrees heten <name>-1 tot en met <name>-N.
	Name string `json:"name"`
	// Task is de opdracht waarmee Claude Code in elke poging begon; leeg als er geen was.
	Task    string    `json:"task"`
	Created time.Time `json:"created"`
	// Attempts is hoeveel pogingen er gemaakt zijn; Paths de worktrees die er nog zijn, op volgorde.
	Attempts int      `json:"attempts"`
	Paths    []string `json:"paths"`
}

// DiffStat telt wat een branch veranderde sinds hij van de basis afsplitste.
type DiffStat struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Deleted int `json:"deleted"`
}

// NewAgents is een opdracht voor nieuwe agent-worktrees (CreateAgents).
type NewAgents struct {
	// Name is de naam van de worktree; met meer pogingen de naam van de groep, en heten de
	// worktrees <name>-1 tot en met <name>-N.
	Name string `json:"name"`
	// Base is de lokale branch om vanaf te beginnen; leeg is de branch van de tab.
	Base string `json:"base"`
	// Attempts is het aantal pogingen, 1 tot en met MaxAttempts.
	Attempts int `json:"attempts"`
	// Task is de opdracht. De groep onthoudt hem; Claude Code ermee starten doet StartTask.
	Task string `json:"task"`
	// CLI is de agent: "claude" (Claude Code, ook leeg), "vibe" (Mistral Vibe), "gemini" (Gemini CLI) of "codex" (Codex).
	CLI string `json:"cli"`
	// Model is een model van die agent: bij Claude Code de alias ("fable", "opus", "sonnet", "haiku"); leeg is de standaard
	// van de agent. Elke poging bewaart agent en model bij zijn branch, ook voor een latere start.
	Model string `json:"model"`
	// Agents is per poging de agent en het model (121): Best-of-N over aanbieders. Leeg geeft elke poging CLI en Model;
	// anders precies één per poging, op volgorde.
	Agents []AgentChoice `json:"agents"`
	// SafetyNet: de agents leggen een testvangnet aan (119) en mogen alleen tests veranderen, tot de gebruiker app-code
	// toestaat (AllowAppCode).
	SafetyNet bool `json:"safetyNet"`
}

// AgentChoice is de agent van één poging: CLI en Model zoals in NewAgents.
type AgentChoice struct {
	CLI   string `json:"cli"`
	Model string `json:"model"`
}

// attemptAgents controleert de agent van elke poging van request: één keuze voor alle, of één per poging.
func attemptAgents(request NewAgents) ([]agentModel, error) {
	if len(request.Agents) == 0 {
		agent, err := validAgent(request.CLI, request.Model)
		if err != nil {
			return nil, err
		}

		return slices.Repeat([]agentModel{agent}, request.Attempts), nil
	}
	if len(request.Agents) != request.Attempts {
		return nil, invalidArgument(fmt.Sprintf("choose an agent for each of the %d attempts", request.Attempts))
	}
	agents := make([]agentModel, len(request.Agents))
	for i, choice := range request.Agents {
		agent, err := validAgent(choice.CLI, choice.Model)
		if err != nil {
			return nil, err
		}
		agents[i] = agent
	}

	return agents, nil
}

// CreateAgents maakt de agent-worktrees voor een opdracht, vanaf dezelfde basis. Met één poging
// is dat Create; met meer de worktrees <naam>-1 tot en met <naam>-N op de branches agent/<naam>-1
// enzovoort, en een groep die ze bij elkaar houdt. Het geeft de paden, op volgorde.
//
// Alles of niets: bestaat een van de namen al, dan maakt het er geen; mislukt er halverwege een,
// dan haalt het de eerdere weer weg (die zijn nieuw en leeg).
//
// Staan ze er allemaal, dan begint in elk het setupcommando van de repository (prepareNew); een agent start pas als dat
// klaar is.
func (s *WorktreeService) CreateAgents(ctx context.Context, root string, request NewAgents) ([]string, error) {
	if request.Attempts < 1 || request.Attempts > MaxAttempts {
		return nil, invalidArgument(fmt.Sprintf("give 1 to %d attempts", MaxAttempts))
	}
	task, err := validTask(request.Task)
	if err != nil {
		return nil, err
	}
	agents, err := attemptAgents(request)
	if err != nil {
		return nil, err
	}
	if request.Attempts == 1 {
		path, err := s.Create(ctx, root, request.Name, request.Base)
		if err != nil {
			return nil, err
		}
		s.prompts.recordTask(ctx, root, task, []string{agentBranchPrefix + request.Name})
		s.workspace.saveSpecs(ctx, root, task, []string{agentBranchPrefix + request.Name})
		s.workspace.savePendingTasks(ctx, root, task, []string{agentBranchPrefix + request.Name})
		s.workspace.saveAgentModels(ctx, root, agents[0], []string{agentBranchPrefix + request.Name})
		s.workspace.markSafetyNet(ctx, root, request.SafetyNet, []string{agentBranchPrefix + request.Name})
		s.prepareNew(ctx, root, []string{path})

		return []string{path}, nil
	}

	names := attemptNames(request.Name, request.Attempts)
	main, err := s.checkFree(ctx, root, names)
	if err != nil {
		return nil, err
	}

	group := settings.AgentGroup{Name: request.Name, Task: task, Created: time.Now().UTC()}
	paths := make([]string, 0, len(names))
	for _, name := range names {
		path, err := s.Create(ctx, root, name, request.Base)
		if err != nil {
			s.undoCreate(root, paths)

			return nil, err
		}
		paths = append(paths, path)
		group.Paths = append(group.Paths, path)
		group.Branches = append(group.Branches, agentBranchPrefix+name)
	}

	if err := s.updateGroups(main, func(groups []settings.AgentGroup) []settings.AgentGroup {
		return append(groups, group)
	}); err != nil {
		s.undoCreate(root, paths)

		return nil, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	s.prompts.recordTask(ctx, root, task, group.Branches)
	s.workspace.saveSpecs(ctx, root, task, group.Branches)
	s.workspace.savePendingTasks(ctx, root, task, group.Branches)
	for i, branch := range group.Branches {
		s.workspace.saveAgentModels(ctx, root, agents[i], []string{branch})
	}
	s.workspace.markSafetyNet(ctx, root, request.SafetyNet, group.Branches)
	s.prepareNew(ctx, root, paths)

	return paths, nil
}

// attemptNames zijn de namen van de worktrees van n pogingen: name-1 tot en met name-n.
func attemptNames(name string, n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = name + "-" + strconv.Itoa(i+1)
	}

	return names
}

// checkFree controleert vooraf dat er van names nog geen worktree, map of branch is, zodat
// CreateAgents er geen half maakt. Het geeft de hoofdwerkmap.
func (s *WorktreeService) checkFree(ctx context.Context, root string, names []string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return "", toError(err)
	}
	if len(worktrees) == 0 {
		return "", &Error{Code: CodeInternal, Detail: "git listed no worktrees"}
	}
	branches, err := s.workspace.git.Branches(ctx, root)
	if err != nil {
		return "", toError(err)
	}

	main := worktrees[0].Path
	for _, name := range names {
		if !worktreeName.MatchString(name) || reservedName.MatchString(name) {
			return "", &Error{Code: CodeInvalidWorktreeName}
		}
		branch := agentBranchPrefix + name
		if slices.ContainsFunc(branches, func(b git.Branch) bool { return !b.Remote && b.Name == branch }) {
			return "", &Error{Code: CodeWorktreeExists, Detail: "branch " + branch}
		}
		path := filepath.Join(main, agentFolder, name)
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			return "", &Error{Code: CodeWorktreeExists, Detail: path}
		}
	}

	return main, nil
}

// undoCreate haalt worktrees weg die CreateAgents net maakte, met hun branch. Ze zijn nieuw: er
// staat niets in dat niet ook in de basis staat. Daarom zonder Undo en zonder prullenbak.
func (s *WorktreeService) undoCreate(root string, paths []string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	runner := s.workspace.git
	for _, path := range paths {
		wt, err := s.find(ctx, root, path)
		if err != nil {
			continue
		}
		_ = runner.ForceRemoveWorktree(ctx, root, wt.Path) //nolint:errcheck // Wat blijft staan, toont de cockpit.
		if wt.Branch != "" {
			_ = runner.DeleteBranch(ctx, root, wt.Branch, true) //nolint:errcheck // Zie hierboven.
		}
	}
	_ = runner.PruneWorktrees(ctx, root) //nolint:errcheck // Zie hierboven.
}

// validTask controleert een opdracht voor Claude Code en geeft hem zonder witruimte eromheen, met
// "\n" als regeleinde. Leeg mag: dan start Claude Code zonder opdracht.
//
// Eén woord niet: Claude Code leest een eerste argument als "update" of "doctor" als een eigen
// commando, ook na "--". Een opdracht van meer woorden kan nooit zo'n commando zijn.
func validTask(task string) (string, error) {
	task = strings.TrimSpace(strings.ReplaceAll(task, "\r\n", "\n"))
	switch {
	case task == "":
		return "", nil
	case utf8.RuneCountInString(task) > MaxAgentTask:
		return "", invalidArgument(fmt.Sprintf("the task is longer than %d characters", MaxAgentTask))
	case strings.ContainsFunc(task, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }):
		return "", invalidArgument("the task contains control characters")
	case !strings.ContainsFunc(task, unicode.IsSpace):
		return "", invalidArgument("describe the task in more than one word")
	}

	return task, nil
}

// updateGroups past de groepen van de repository met hoofdwerkmap main aan, onder het slot: List,
// CreateAgents en PickAttempt lezen en schrijven ze.
func (s *WorktreeService) updateGroups(main string, edit func([]settings.AgentGroup) []settings.AgentGroup) error {
	s.groupsMu.Lock()
	defer s.groupsMu.Unlock()

	groups, err := s.groups.AgentGroups(main)
	if err != nil {
		return err
	}

	return s.groups.SetAgentGroups(main, edit(slices.Clone(groups)))
}

// memberOf zegt of de worktree wt poging nummer index+1 van group is: aan zijn map, of aan zijn
// branch als de map verplaatst is.
func memberOf(group settings.AgentGroup, path, branch string) (int, bool) {
	for i := range max(len(group.Paths), len(group.Branches)) {
		if i < len(group.Paths) && samePath(group.Paths[i], path) {
			return i, true
		}
		if i < len(group.Branches) && branch != "" && group.Branches[i] == branch {
			return i, true
		}
	}

	return 0, false
}

// addGroups zet de groepen in list: de worktrees die erbij horen, krijgen Group, Attempt en een
// diffstat. Een groep waarvan geen worktree meer over is, vergeet de app.
func (s *WorktreeService) addGroups(ctx context.Context, root, main, base string, list *WorktreeList) {
	list.Groups = []WorktreeGroup{}

	s.groupsMu.Lock()
	groups, err := s.groups.AgentGroups(main)
	s.groupsMu.Unlock()
	if err != nil || len(groups) == 0 {
		return
	}

	kept := groups[:0:0]
	for _, group := range groups {
		info := WorktreeGroup{Name: group.Name, Task: group.Task, Created: group.Created, Attempts: max(len(group.Paths), len(group.Branches))}
		paths := make([]string, info.Attempts)
		for i := range list.Worktrees {
			wt := &list.Worktrees[i]
			if wt.Main || wt.Group != "" {
				continue
			}
			index, ok := memberOf(group, wt.Path, wt.Branch)
			if !ok || paths[index] != "" {
				continue
			}
			paths[index] = wt.Path
			wt.Group, wt.Attempt = group.Name, index+1
			if !wt.Current && wt.Ahead > 0 && base != "" {
				wt.Stat = s.rangeStat(ctx, root, base, wt.Head)
			}
		}
		for _, path := range paths {
			if path != "" {
				info.Paths = append(info.Paths, path)
			}
		}
		if len(info.Paths) == 0 {
			continue
		}
		kept = append(kept, group)
		list.Groups = append(list.Groups, info)
	}

	if len(kept) < len(groups) {
		_ = s.updateGroups(main, func(current []settings.AgentGroup) []settings.AgentGroup { //nolint:errcheck // Dan de volgende keer.
			return slices.DeleteFunc(current, func(group settings.AgentGroup) bool {
				return !slices.ContainsFunc(kept, func(k settings.AgentGroup) bool { return sameGroup(k, group) })
			})
		})
	}
}

// sameGroup zegt of a en b dezelfde groep zijn: dezelfde naam en begintijd.
func sameGroup(a, b settings.AgentGroup) bool {
	return a.Name == b.Name && a.Created.Equal(b.Created)
}

// rangeStat is git.RangeStat met een geheugen per basis en branch; nil als git het niet kon tellen.
func (s *WorktreeService) rangeStat(ctx context.Context, root, base, head string) *DiffStat {
	key := [2]string{base, head}

	s.mu.Lock()
	stat, ok := s.stats[key]
	s.mu.Unlock()
	if ok {
		return &stat
	}

	counted, err := s.workspace.git.RangeStat(ctx, root, base, head)
	if err != nil {
		return nil
	}
	stat = DiffStat{Files: counted.Files, Added: counted.Added, Deleted: counted.Deleted}

	s.mu.Lock()
	if len(s.stats) >= maxConflictCache {
		clear(s.stats)
	}
	s.stats[key] = stat
	s.mu.Unlock()

	return &stat
}

// PickAttempt kiest de poging op path: de andere pogingen van zijn groep gaan weg zoals bij Remove
// met DeleteBranch en Force. Hun worktree verdwijnt (ongecommit werk gaat naar de prullenbak) en
// hun branch ook, terug te halen met Undo. Daarna is de groep voorbij en is de gekozen poging een
// gewone agent-worktree. Het geeft de namen van de worktrees die weggingen.
//
// In de merge-wachtrij zetten doet de frontend eerst (MergeQueue.Enqueue): lukt dat niet, dan
// blijft alles staan. Draait er nog een agent in een andere poging, of is die als tab open, dan
// verandert er ook niets.
func (s *WorktreeService) PickAttempt(ctx context.Context, root, path string) ([]string, error) {
	picked, err := s.find(ctx, root, path)
	if err != nil {
		return nil, err
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return nil, toError(err)
	}
	main := worktrees[0].Path

	s.groupsMu.Lock()
	groups, err := s.groups.AgentGroups(main)
	s.groupsMu.Unlock()
	if err != nil {
		return nil, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	index := slices.IndexFunc(groups, func(group settings.AgentGroup) bool {
		_, ok := memberOf(group, picked.Path, picked.Branch)

		return ok
	})
	if index < 0 {
		return nil, invalidArgument("not an attempt of a task: " + filepath.Base(picked.Path))
	}
	group := groups[index]

	// Eerst alles nakijken: er gaat niets weg als er één niet weg kan.
	var others []git.Worktree
	for i := range worktrees {
		wt := worktrees[i]
		if wt.Bare || samePath(wt.Path, picked.Path) || samePath(wt.Path, main) {
			continue
		}
		if _, ok := memberOf(group, wt.Path, wt.Branch); !ok {
			continue
		}
		s.releaseStaleLock(ctx, root, &wt)
		switch {
		case wt.Locked:
			return nil, &Error{Code: CodeWorktreeLocked, Detail: filepath.Base(wt.Path) + ": " + wt.LockReason}
		case samePath(wt.Path, root) || s.workspace.IsOpen(wt.Path):
			return nil, invalidArgument("close the tab of " + filepath.Base(wt.Path) + " first")
		}
		others = append(others, wt)
	}

	removed := []string{}
	for _, wt := range others {
		if err := s.Remove(ctx, root, wt.Path, WorktreeRemoval{DeleteBranch: wt.Branch != "", Force: true, ForceBranch: true}); err != nil {
			return removed, err
		}
		removed = append(removed, filepath.Base(wt.Path))
	}

	if err := s.updateGroups(main, func(current []settings.AgentGroup) []settings.AgentGroup {
		return slices.DeleteFunc(current, func(other settings.AgentGroup) bool { return sameGroup(other, group) })
	}); err != nil {
		return removed, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return removed, nil
}
