package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"git-client-mx/internal/settings"
)

// De taakrij (roadmap 43): opdrachten voor agents die klaarstaan, per repository. Wie tien taken heeft,
// start er niet tien tegelijk: de machine en het abonnement houden dat niet vol. Een taak is een
// plan, geen proces: de gebruiker kan hem herordenen, aanpassen, schrappen of nu starten. Starten
// maakt de agent-worktrees (zoals New agent) en haalt de taak uit de rij.
//
// De rij staat in de instellingen van de app, niet in de repository: een agent zou hem daar zelf
// kunnen aanpassen, zoals het testcommando en de grenzen (zie roadmap 25).

const (
	// MaxQueuedTasks is hoeveel taken er hoogstens in de rij staan.
	MaxQueuedTasks = 50
	// MaxTaskTitle is hoe lang de titel van een taak mag zijn, in tekens.
	MaxTaskTitle = 80
	// maxTaskName is hoe lang de naam van de worktree wordt die uit de titel komt.
	maxTaskName = 40
)

// CodeTaskQueueFull betekent dat de rij al MaxQueuedTasks taken heeft.
const CodeTaskQueueFull = "task_queue_full"

// TaskQueueStore is waar de rij staat: de instellingen van de app.
type TaskQueueStore interface {
	TaskQueue(repository string) ([]settings.QueuedTask, error)
	SetTaskQueue(repository string, tasks []settings.QueuedTask) error
}

// TaskInput is een taak zoals de gebruiker hem invult.
type TaskInput struct {
	Title    string `json:"title"`
	Task     string `json:"task"`
	Attempts int    `json:"attempts"`
}

// StartedTask is wat Start deed: de worktrees die voor de taak kwamen, en de taak zelf, zodat de
// frontend er Claude Code mee kan starten.
type StartedTask struct {
	Paths []string `json:"paths"`
	// Name is de naam die de worktree (of de groep pogingen) kreeg.
	Name string `json:"name"`
	// Task is de opdracht voor Claude Code.
	Task string `json:"task"`
}

// TaskQueueService beheert de rij taken voor agents.
type TaskQueueService struct {
	workspace *Workspace
	store     TaskQueueStore
	worktrees *WorktreeService

	mu sync.Mutex
}

// NewTaskQueueService maakt een TaskQueueService.
func NewTaskQueueService(workspace *Workspace, store TaskQueueStore, worktrees *WorktreeService) *TaskQueueService {
	return &TaskQueueService{workspace: workspace, store: store, worktrees: worktrees}
}

// main geeft de hoofdwerkmap van de repository van root: daaronder staat de rij.
func (s *TaskQueueService) main(ctx context.Context, root string) (string, error) {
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

	return worktrees[0].Path, nil
}

// List geeft de rij van de repository, de eerstvolgende taak eerst.
func (s *TaskQueueService) List(ctx context.Context, root string) ([]settings.QueuedTask, error) {
	main, err := s.main(ctx, root)
	if err != nil {
		return nil, err
	}

	tasks, err := s.store.TaskQueue(main)
	if err != nil {
		return nil, toError(err)
	}
	if tasks == nil {
		return []settings.QueuedTask{}, nil
	}

	return tasks, nil
}

// Add zet een taak onderaan de rij.
func (s *TaskQueueService) Add(ctx context.Context, root string, input TaskInput) (settings.QueuedTask, error) {
	task, err := newQueuedTask(input)
	if err != nil {
		return settings.QueuedTask{}, err
	}

	err = s.update(ctx, root, func(tasks []settings.QueuedTask) ([]settings.QueuedTask, error) {
		if len(tasks) >= MaxQueuedTasks {
			return nil, &Error{Code: CodeTaskQueueFull}
		}

		return append(tasks, task), nil
	})

	return task, err
}

// Edit past de taak met dit ID aan; hij blijft op zijn plaats in de rij.
func (s *TaskQueueService) Edit(ctx context.Context, root, id string, input TaskInput) error {
	edited, err := newQueuedTask(input)
	if err != nil {
		return err
	}

	return s.update(ctx, root, func(tasks []settings.QueuedTask) ([]settings.QueuedTask, error) {
		i := slices.IndexFunc(tasks, func(t settings.QueuedTask) bool { return t.ID == id })
		if i < 0 {
			return nil, &Error{Code: CodeNotFound, Detail: id}
		}
		tasks[i].Title, tasks[i].Task, tasks[i].Attempts = edited.Title, edited.Task, edited.Attempts

		return tasks, nil
	})
}

// Remove schrapt de taak met dit ID.
func (s *TaskQueueService) Remove(ctx context.Context, root, id string) error {
	return s.update(ctx, root, func(tasks []settings.QueuedTask) ([]settings.QueuedTask, error) {
		i := slices.IndexFunc(tasks, func(t settings.QueuedTask) bool { return t.ID == id })
		if i < 0 {
			return nil, &Error{Code: CodeNotFound, Detail: id}
		}

		return slices.Delete(tasks, i, i+1), nil
	})
}

// Move verschuift de taak met dit ID offset plaatsen: negatief naar voren, positief naar achteren. Aan
// het begin of eind van de rij blijft hij staan.
func (s *TaskQueueService) Move(ctx context.Context, root, id string, offset int) error {
	return s.update(ctx, root, func(tasks []settings.QueuedTask) ([]settings.QueuedTask, error) {
		i := slices.IndexFunc(tasks, func(t settings.QueuedTask) bool { return t.ID == id })
		if i < 0 {
			return nil, &Error{Code: CodeNotFound, Detail: id}
		}

		target := min(max(i+offset, 0), len(tasks)-1)
		task := tasks[i]
		tasks = slices.Delete(tasks, i, i+1)

		return slices.Insert(tasks, target, task), nil
	})
}

// Start maakt de agent-worktrees voor de taak met dit ID, vanaf de branch van de tab, en haalt de taak uit
// de rij. Lukt het maken niet (bijvoorbeeld omdat de naam al bestaat), dan blijft de taak staan, en
// is de fout die van CreateAgents. Claude Code starten doet de frontend, zoals bij New agent.
func (s *TaskQueueService) Start(ctx context.Context, root, id string) (StartedTask, error) {
	main, err := s.main(ctx, root)
	if err != nil {
		return StartedTask{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tasks, err := s.store.TaskQueue(main)
	if err != nil {
		return StartedTask{}, toError(err)
	}
	i := slices.IndexFunc(tasks, func(t settings.QueuedTask) bool { return t.ID == id })
	if i < 0 {
		return StartedTask{}, &Error{Code: CodeNotFound, Detail: id}
	}
	task := tasks[i]

	name := taskName(task.Title)
	paths, err := s.worktrees.CreateAgents(ctx, root, NewAgents{Name: name, Attempts: task.Attempts, Task: task.Task})
	if err != nil {
		return StartedTask{}, err
	}

	// De worktrees staan er; haalt de rij de taak niet weg, dan zou "Start next" er nog eens een maken.
	if err := s.store.SetTaskQueue(main, slices.Delete(tasks, i, i+1)); err != nil {
		return StartedTask{}, toError(err)
	}

	return StartedTask{Paths: paths, Name: name, Task: task.Task}, nil
}

// update past de rij van root aan onder het slot.
func (s *TaskQueueService) update(ctx context.Context, root string, edit func([]settings.QueuedTask) ([]settings.QueuedTask, error)) error {
	main, err := s.main(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tasks, err := s.store.TaskQueue(main)
	if err != nil {
		return toError(err)
	}
	tasks, err = edit(tasks)
	if err != nil {
		return err
	}

	return toError(s.store.SetTaskQueue(main, tasks))
}

// newQueuedTask controleert een taak en geeft hem met een nieuw ID.
func newQueuedTask(input TaskInput) (settings.QueuedTask, error) {
	title := strings.TrimSpace(input.Title)
	switch {
	case title == "":
		return settings.QueuedTask{}, invalidArgument("give the task a title")
	case utf8.RuneCountInString(title) > MaxTaskTitle:
		return settings.QueuedTask{}, invalidArgument("the title is too long")
	case strings.ContainsFunc(title, unicode.IsControl):
		return settings.QueuedTask{}, invalidArgument("the title contains control characters")
	case input.Attempts < 1 || input.Attempts > MaxAttempts:
		return settings.QueuedTask{}, invalidArgument("give 1 to 3 attempts")
	}

	task, err := validTask(input.Task)
	if err != nil {
		return settings.QueuedTask{}, err
	}
	if task == "" {
		return settings.QueuedTask{}, invalidArgument("describe the task")
	}

	var random [8]byte
	_, _ = rand.Read(random[:]) //nolint:errcheck // crypto/rand faalt niet (Go 1.24+).

	return settings.QueuedTask{ID: hex.EncodeToString(random[:]), Title: title, Task: task, Attempts: input.Attempts, Created: time.Now().UTC()}, nil
}

var nameRuns = regexp.MustCompile(`[^a-z0-9]+`)

// taskName maakt van een titel de naam van een worktree: kleine letters, cijfers en streepjes, hoogstens
// maxTaskName tekens. Een titel zonder bruikbare tekens geeft "task".
func taskName(title string) string {
	name := strings.Trim(nameRuns.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(name) > maxTaskName {
		name = strings.Trim(name[:maxTaskName], "-")
	}
	if name == "" {
		return "task"
	}

	return name
}
