package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Golven (101): Claude stelt uit een spec taken voor, elk met de bestanden die de taak verwacht te raken (assistant,
// PreviewTasks). De app deelt ze hier zelf in golven in: binnen een golf raken twee taken niet hetzelfde, en wat een
// taak nodig heeft komt in een eerdere golf. Het is een voorspelling. De paden komen van een model: ze worden alleen
// vergeleken en op bestaan bekeken, nooit uitgevoerd of beschreven. Er start niets en er wordt niets geschreven.

const (
	// MaxPlannedTasks is het grootste aantal taken in een voorstel.
	MaxPlannedTasks = 12
	// MaxPlannedFiles is het grootste aantal bestanden en mappen van één taak.
	MaxPlannedFiles = 20
	// MaxPlannedPath is het langste pad in tekens.
	MaxPlannedPath = 200
)

// PlannedTask is een voorgestelde taak. Haar nummer is de plaats in de lijst, vanaf 1.
type PlannedTask struct {
	Title string `json:"title"`
	Task  string `json:"task"`
	// Files zijn bestanden en mappen die de taak verwacht te raken, vanaf de root van de repository.
	Files []string `json:"files"`
	// After zijn de nummers van de taken die eerst klaar en gemerged moeten zijn.
	After []int `json:"after"`
}

// PlannedFile is een verwacht pad met wat de app erover weet.
type PlannedFile struct {
	// Path is het pad zoals de app het leest, of zoals voorgesteld als het niet bruikbaar is.
	Path string `json:"path"`
	// Valid: een pad binnen de repository, zonder jokertekens.
	Valid bool `json:"valid"`
	// Kind is "file" of "folder" als het pad in de werkmap bestaat, en leeg als het er niet is.
	Kind string `json:"kind"`
	// Agents zijn de agent-worktrees die hier al iets veranderden, gecommit of niet.
	Agents []string `json:"agents"`
}

// TaskPlacing is waar één taak in de golven terechtkwam.
type TaskPlacing struct {
	Files []PlannedFile `json:"files"`
	// Wave telt vanaf 1; 0 is niet ingedeeld.
	Wave int `json:"wave"`
	// Unpredictable: geen bestanden, of een pad dat niet bruikbaar is. Zo'n taak staat alleen in haar golf.
	Unpredictable bool `json:"unpredictable"`
	// Unknown zijn nummers in After waar geen taak bij hoort.
	Unknown []int `json:"unknown"`
	// Cycle: de taak wacht via After op zichzelf.
	Cycle bool `json:"cycle"`
	// Blocked zijn de taken waar deze op wacht en die zelf niet ingedeeld zijn.
	Blocked []int `json:"blocked"`
}

// TaskPlan is de indeling van een voorstel.
type TaskPlan struct {
	// Waves zijn per golf de nummers van de taken.
	Waves [][]int `json:"waves"`
	// Tasks staat in de volgorde van het voorstel.
	Tasks []TaskPlacing `json:"tasks"`
}

// PlanTasks deelt de taken in golven in, en zegt per verwacht pad of het bestaat en of een agent er al aan werkt.
func (s *WorktreeService) PlanTasks(ctx context.Context, root string, tasks []PlannedTask) (TaskPlan, error) {
	if err := s.workspace.require(root); err != nil {
		return TaskPlan{}, err
	}
	if len(tasks) > MaxPlannedTasks {
		return TaskPlan{}, invalidArgument(fmt.Sprintf("at most %d tasks", MaxPlannedTasks))
	}
	for _, task := range tasks {
		if len(task.Files) > MaxPlannedFiles || len(task.After) > MaxPlannedTasks {
			return TaskPlan{}, invalidArgument("too many files or dependencies in one task")
		}
	}

	foldCase := runtime.GOOS == "windows"
	plan := planWaves(tasks, foldCase)

	list, err := s.List(ctx, root)
	if err != nil {
		return TaskPlan{}, err
	}
	for i := range plan.Tasks {
		for j := range plan.Tasks[i].Files {
			file := &plan.Tasks[i].Files[j]
			if !file.Valid {
				continue
			}
			file.Kind = pathKind(root, file.Path)
			file.Agents = agentsTouching(list.Worktrees, file.Path, foldCase)
		}
	}

	return plan, nil
}

// pathKind zegt of path in de werkmap een bestand of map is.
func pathKind(root, path string) string {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path)))
	switch {
	case err != nil:
		return ""
	case info.IsDir():
		return "folder"
	default:
		return "file"
	}
}

// agentsTouching zijn de namen van de agent-worktrees met eigen wijzigingen in of onder path.
func agentsTouching(worktrees []WorktreeInfo, path string, foldCase bool) []string {
	names := []string{}
	for _, info := range worktrees {
		touches := func(file string) bool { return pathsOverlap(file, path, foldCase) }
		if info.Agent && (slices.ContainsFunc(info.uncommitted, touches) || slices.ContainsFunc(info.committed, touches)) {
			names = append(names, info.Name)
		}
	}

	return names
}

// expectedPath maakt van een voorgesteld pad een pad vanaf de root met "/"; ok is onwaar als het niet bruikbaar is.
// "dir/" en "dir/**" zijn de map zelf. Jokertekens elders kunnen niet vergeleken worden.
func expectedPath(proposed string) (string, bool) {
	path := strings.ReplaceAll(strings.TrimSpace(proposed), `\`, "/")
	path = strings.TrimPrefix(path, "./")
	path = strings.TrimSuffix(strings.TrimSuffix(path, "/**"), "/*")
	path = strings.TrimSuffix(path, "/")

	unusable := func(r rune) bool { return unicode.IsControl(r) || strings.ContainsRune(`*?<>:"|`, r) }
	if utf8.RuneCountInString(path) > MaxPlannedPath || strings.ContainsFunc(path, unusable) {
		return proposed, false
	}
	for segment := range strings.SplitSeq(path, "/") {
		// Windows laat een punt of spatie aan het eind weg: "a.go." zou ongemerkt "a.go" zijn.
		if segment == "" || strings.HasSuffix(segment, ".") || strings.HasSuffix(segment, " ") || strings.EqualFold(segment, ".git") {
			return proposed, false
		}
	}

	return path, true
}

// pathsOverlap zegt of a en b hetzelfde zijn, of de een in de map van de ander ligt.
func pathsOverlap(a, b string, foldCase bool) bool {
	if foldCase {
		a, b = strings.ToLower(a), strings.ToLower(b)
	}

	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// planWaves deelt de taken in, altijd op dezelfde manier: golf voor golf, in de volgorde van het voorstel, elke taak
// waarvan alles in After in een eerdere golf staat en die niets deelt met wat al in de golf zit.
func planWaves(tasks []PlannedTask, foldCase bool) TaskPlan {
	plan := TaskPlan{Waves: [][]int{}, Tasks: make([]TaskPlacing, len(tasks))}
	for i, task := range tasks {
		placing := &plan.Tasks[i]
		*placing = TaskPlacing{Files: []PlannedFile{}, Unknown: []int{}, Blocked: []int{}, Unpredictable: len(task.Files) == 0}
		for _, proposed := range task.Files {
			path, ok := expectedPath(proposed)
			placing.Files = append(placing.Files, PlannedFile{Path: path, Valid: ok, Agents: []string{}})
			placing.Unpredictable = placing.Unpredictable || !ok
		}
		for _, after := range task.After {
			if (after < 1 || after > len(tasks)) && !slices.Contains(placing.Unknown, after) {
				placing.Unknown = append(placing.Unknown, after)
			}
		}
	}

	for {
		var wave []int
		for i := range tasks {
			if !ready(tasks[i], plan.Tasks, i) || !fits(plan.Tasks, wave, i, foldCase) {
				continue
			}
			wave = append(wave, i+1)
		}
		if len(wave) == 0 {
			break
		}
		plan.Waves = append(plan.Waves, wave)
		for _, number := range wave {
			plan.Tasks[number-1].Wave = len(plan.Waves)
		}
	}

	explainUnplaced(tasks, plan.Tasks)

	return plan
}

// ready: nog niet ingedeeld, geen onbekende afhankelijkheid, en alles in After staat al in een golf. De golf die nu
// gevuld wordt, telt niet mee: die krijgt haar nummers pas als hij vol is.
func ready(task PlannedTask, placings []TaskPlacing, i int) bool {
	return placings[i].Wave == 0 && len(placings[i].Unknown) == 0 &&
		!slices.ContainsFunc(task.After, func(after int) bool { return placings[after-1].Wave == 0 })
}

// fits zegt of taak i bij de golf kan: een onvoorspelbare taak staat alleen, de andere delen geen pad.
func fits(placings []TaskPlacing, wave []int, i int, foldCase bool) bool {
	return !slices.ContainsFunc(wave, func(number int) bool {
		other := placings[number-1]
		if placings[i].Unpredictable || other.Unpredictable {
			return true
		}

		return slices.ContainsFunc(placings[i].Files, func(a PlannedFile) bool {
			return slices.ContainsFunc(other.Files, func(b PlannedFile) bool { return pathsOverlap(a.Path, b.Path, foldCase) })
		})
	})
}

// explainUnplaced zegt van elke taak zonder golf waarom: ze zit in een kring, of wacht op een taak zonder golf. Een
// onbekende afhankelijkheid staat al bij Unknown.
func explainUnplaced(tasks []PlannedTask, placings []TaskPlacing) {
	for i := range placings {
		if placings[i].Wave != 0 {
			continue
		}
		placings[i].Cycle = reaches(tasks, i+1, i+1)
		for _, after := range tasks[i].After {
			if after >= 1 && after <= len(tasks) && placings[after-1].Wave == 0 && !slices.Contains(placings[i].Blocked, after) {
				placings[i].Blocked = append(placings[i].Blocked, after)
			}
		}
	}
}

// reaches zegt of taak from via een of meer stappen in After op taak to wacht.
func reaches(tasks []PlannedTask, from, to int) bool {
	seen := map[int]bool{}
	todo := slices.Clone(tasks[from-1].After)
	for len(todo) > 0 {
		next := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if next == to {
			return true
		}
		if next >= 1 && next <= len(tasks) && !seen[next] {
			seen[next] = true
			todo = append(todo, tasks[next-1].After...)
		}
	}

	return false
}
