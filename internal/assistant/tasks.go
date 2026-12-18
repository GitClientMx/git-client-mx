package assistant

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// Golven (roadmap 101): uit een spec stelt Claude taken voor met de bestanden die elke taak verwacht te raken. Mee gaan
// de spec en de namen van de gevolgde bestanden (door te strepen), geen inhoud. De golven rekent de app zelf uit
// (services.PlanTasks). Er start niets en er wordt niets geschreven.

const (
	// tasksFunction is de naam in het commandolog.
	tasksFunction = "tasks"
	// maxPlannedTitle en maxPlannedText zijn de langste titel en opdracht van één taak in tekens. De opdracht blijft ver onder
	// services.MaxAgentTask, zodat de app de verwachte bestanden erbij kan zetten.
	maxPlannedTitle = 100
	maxPlannedText  = 2500
	// maxTaskFileList is het meeste in tekens dat aan bestandsnamen meegaat.
	maxTaskFileList = 40_000
	// taskTokens is de ruimte voor het antwoord, met het denken erbij.
	taskTokens = 32_000
)

var (
	// ErrInvalidTasks betekent dat het antwoord geen bruikbaar voorstel van taken is.
	ErrInvalidTasks = errors.New("assistant: the answer is not a usable list of tasks")
	// ErrTasksInput betekent dat de tekst geen spec is.
	ErrTasksInput = errors.New("assistant: give a spec with acceptance criteria, in at most 5000 characters")
)

// TaskProposal zijn de gecontroleerde taken.
type TaskProposal struct {
	Tasks []services.PlannedTask `json:"tasks"`
}

const tasksPrompt = `You split a specification into tasks for coding agents that each work on their own git branch. You get the specification and maybe the names of the files in the repository, no file contents.

Rules:
- Between 1 and 12 tasks. Prefer a few tasks that can be built and checked on their own; one task is fine if splitting does not help.
- "title": one line of at most 80 characters.
- "task": the full instruction for the agent, at most 2000 characters. The agent sees only this text, not the specification, so include what it needs, with the acceptance criteria it has to meet.
- "files": the files and folders you expect the task to create or change, at most 20, relative to the root of the repository with "/", without wildcards. A folder means everything in it. Include tests, generated code and shared files such as routes, registries and translations. Use an empty list if you cannot tell; never guess to look complete.
- "after": the numbers (counting from 1) of the tasks whose work must be merged before this one starts. No cycles.
- Write in the language of the specification.
` + dataRule + `

Answer with JSON only, no code fences and no other text: {"tasks":[{"title":"","task":"","files":[],"after":[]}]}`

// BuildTasksPrompt bouwt wat Claude te lezen krijgt. Alles gaat door internal/redact.
func BuildTasksPrompt(ctx context.Context, runner *git.Runner, root, spec, model string) (Prompt, error) {
	spec = strings.TrimSpace(strings.ReplaceAll(spec, "\r\n", "\n"))
	if len(services.SpecCriteria(spec)) == 0 || utf8.RuneCountInString(spec) > services.MaxSpec {
		return Prompt{}, ErrTasksInput
	}
	files, err := runner.FilesUnder(ctx, root, "")
	if err != nil {
		return Prompt{}, err
	}

	prompt := Prompt{
		Function:   tasksFunction,
		Label:      "tasks",
		Model:      model,
		System:     tasksPrompt,
		Dir:        root,
		MaxTokens:  taskTokens,
		Thinking:   true,
		Structured: true,
		Parts:      []PromptPart{newPart("spec", "Specification", "Specification:\n"+spec, false)},
	}
	if list := fileList(files); list != "" {
		prompt.Parts = append(prompt.Parts, othersPart("files", "Names of the tracked files", "", list, true))
	}

	return prompt, nil
}

// fileList zijn de namen van de bestanden, of bij een grote repository alleen de mappen. Wat dan nog niet past, valt weg
// met een regel die dat zegt.
func fileList(files []string) string {
	if len(files) == 0 {
		return ""
	}
	heading, names := "Files in the repository:", files
	if len(strings.Join(files, "\n")) > maxTaskFileList {
		seen := map[string]bool{}
		for _, file := range files {
			seen[path.Dir(file)+"/"] = true
		}
		heading, names = "Folders in the repository (too many files to list):", make([]string, 0, len(seen))
		for name := range seen {
			names = append(names, name)
		}
		slices.Sort(names)
	}

	var list strings.Builder
	list.WriteString(heading)
	for _, name := range names {
		if list.Len()+len(name) > maxTaskFileList {
			list.WriteString("\n(the list is cut off here)")

			break
		}
		// Een naam met een regeleinde zou een eigen regel in de lijst worden.
		if !strings.ContainsFunc(name, unicode.IsControl) {
			list.WriteString("\n" + name)
		}
	}

	return list.String()
}

// CompleteTasks stuurt de Prompt van BuildTasksPrompt en controleert het antwoord.
func CompleteTasks(ctx context.Context, log *git.CommandLog, prompt Prompt, key string, excluded []string, extra ...option.RequestOption) (TaskProposal, error) {
	text, err := prompt.Complete(ctx, log, key, excluded, extra...)
	if err != nil {
		return TaskProposal{}, err
	}

	return checkTasks(text)
}

// checkTasks leest het JSON-antwoord en begrenst alles. Te veel is een fout en wordt niet afgekapt: een weggelaten
// bestand zou een overlap verbergen. Of een pad bruikbaar is en of After klopt, zegt services.PlanTasks.
func checkTasks(answer string) (TaskProposal, error) {
	var in TaskProposal
	if err := decodeAnswer(answer, &in); err != nil || len(in.Tasks) == 0 || len(in.Tasks) > services.MaxPlannedTasks {
		return TaskProposal{}, ErrInvalidTasks
	}

	control := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }
	for i := range in.Tasks {
		task := &in.Tasks[i]
		task.Title = textutil.Clip(strings.Join(strings.Fields(redact.Secrets(task.Title)), " "), maxPlannedTitle-1)
		task.Task = strings.TrimSpace(redact.Secrets(strings.ReplaceAll(task.Task, "\r\n", "\n")))
		if task.Title == "" || task.Task == "" || utf8.RuneCountInString(task.Task) > maxPlannedText ||
			strings.ContainsFunc(task.Title+task.Task, control) || len(task.Files) > services.MaxPlannedFiles || len(task.After) > services.MaxPlannedTasks {
			return TaskProposal{}, ErrInvalidTasks
		}
		for _, file := range task.Files {
			if utf8.RuneCountInString(file) > services.MaxPlannedPath {
				return TaskProposal{}, fmt.Errorf("%w: a path is too long", ErrInvalidTasks)
			}
		}
		if task.Files == nil {
			task.Files = []string{}
		}
		if task.After == nil {
			task.After = []int{}
		}
	}

	return in, nil
}
