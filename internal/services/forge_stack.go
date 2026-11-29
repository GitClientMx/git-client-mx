package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git-client-mx/internal/forge"
)

// Gestapelde pull requests (H6): bij een keten van agents (agent_chains.go) krijgt elke branch een pull request met als basis
// zijn ouder-branch; de onderste gaat tegen de basis van de repository. Landt de ouder, dan zet de app de basis van het
// volgende request om naar de basis. Het zijn gewone pull requests: GitHub kent een eigen gestapelde variant, maar daar is
// geen API voor die de app kan aanroepen en nagaan (en geen andere forge kent hem), dus alle forges krijgen hetzelfde.
// Niets gaat naar buiten zonder dat de gebruiker het plan zag: StackPlan leest alleen, ApplyStack voert uit wat het plan
// zei en weigert als de stapel intussen veranderde.

// Wat een stap van de stapel doet.
const (
	// StackCreate maakt het request (en pusht de branch).
	StackCreate = "create"
	// StackRetarget zet de basis om van de ouder-branch naar de basis van de repository: de ouder is geland.
	StackRetarget = "retarget"
	// StackKeep laat een open request zoals het is.
	StackKeep = "keep"
	// StackLanded: het request is al gemerged.
	StackLanded = "landed"
	// StackManual: de basis moet omgezet worden, maar de forge kan dat niet via de app.
	StackManual = "manual"
)

// De uitkomst van een stap na ApplyStack.
const (
	StackDone    = "done"
	StackFailed  = "failed"
	StackSkipped = "skipped"
)

// maxStack is hoe lang een keten mag zijn: een grens tegen een lus in de koppelingen.
const maxStack = 12

// StackStep is een branch van de stapel, onderaan begonnen.
type StackStep struct {
	Branch string `json:"branch"`
	// Base is de basis die het request hoort te hebben; CurrentBase is de basis die het nu heeft (leeg als er nog geen is).
	Base        string `json:"base"`
	CurrentBase string `json:"currentBase"`
	// Action is "create", "retarget", "keep", "landed" of "manual".
	Action string `json:"action"`
	// Title is de kop van het nieuwe request (de laatste commit van de branch), of van het bestaande.
	Title string `json:"title"`
	// Number en URL zijn van het bestaande request; 0 en leeg zolang er geen is.
	Number int    `json:"number"`
	URL    string `json:"url"`
	// Note zegt waarom een stap niets doet of niet kan, voor de gebruiker.
	Note string `json:"note"`
}

// StackPlan is wat Open stacked pull requests voor een keten zal doen. Alleen lezen.
type StackPlan struct {
	// Supported: de forge kan de app requests laten maken en lezen. Onwaar is geen fout.
	Supported bool `json:"supported"`
	HasToken  bool `json:"hasToken"`
	// Name is "pull request" of "merge request", Where de repository op de forge, Main de basis van de repository.
	Name  string `json:"name"`
	Where string `json:"where"`
	Main  string `json:"main"`
	// Mode zegt hoe de stapel gemaakt wordt en waarom, voor de gebruiker.
	Mode string `json:"mode"`
	// Steps zijn de branches van onder naar boven.
	Steps []StackStep `json:"steps"`
	// Blockers zijn de redenen waarom het nu niet kan; leeg betekent dat het kan.
	Blockers []string `json:"blockers"`
	// Key hoort terug te komen in ApplyStack: is de stapel intussen veranderd, dan weigert de app.
	Key string `json:"key"`
}

// StackStepResult is wat er met een stap gebeurde.
type StackStepResult struct {
	Branch string `json:"branch"`
	Action string `json:"action"`
	// Status is "done", "failed" of "skipped" (niet begonnen omdat een stap eronder faalde).
	Status string `json:"status"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	Base   string `json:"base"`
	// Detail is de reden van een mislukking, zoals de forge hem gaf.
	Detail string `json:"detail"`
}

// StackOutcome is wat ApplyStack deed.
type StackOutcome struct {
	Name  string            `json:"name"`
	Where string            `json:"where"`
	Steps []StackStepResult `json:"steps"`
	// Failed: een stap faalde en de rest is niet gedaan. Message zegt wat er nu op de forge staat; de app haalt niets weg.
	Failed  bool   `json:"failed"`
	Message string `json:"message"`
	// Warnings zijn de beschrijvingen die niet bijgewerkt konden worden; de requests zelf staan er wel.
	Warnings []string `json:"warnings"`
}

// StackService maakt van een keten van agents een stapel pull requests.
type StackService struct {
	workspace *Workspace
	forges    *ForgeService
	worktrees *WorktreeService
}

// NewStackService maakt een StackService.
func NewStackService(workspace *Workspace, forges *ForgeService, worktrees *WorktreeService) *StackService {
	return &StackService{workspace: workspace, forges: forges, worktrees: worktrees}
}

// stackContext is wat plan en uitvoering delen.
type stackContext struct {
	plan   StackPlan
	target *ciTarget
	reader forge.RequestReader
}

// StackPlan zegt wat Open stacked pull requests voor de agent-worktree op path zou doen: welke requests er gemaakt worden,
// met welke basis, welke van een geland request naar de basis omgezet worden, en wat er niet kan. Leest de forge, wijzigt niets.
func (s *StackService) StackPlan(ctx context.Context, root, path string) (StackPlan, error) {
	if err := s.workspace.require(root); err != nil {
		return StackPlan{}, err
	}

	found, err := s.plan(ctx, root, path)
	if err != nil {
		return StackPlan{}, err
	}

	return found.plan, nil
}

// chain geeft de branches van de keten waar de worktree op path de bovenste van is, onderaan begonnen, en de basis van de repository.
func (s *StackService) chain(ctx context.Context, root, path string) (branches []string, main string, err error) {
	runner := s.workspace.git

	worktrees, err := runner.Worktrees(ctx, root)
	if err != nil {
		return nil, "", toError(err)
	}
	var top string
	for _, wt := range worktrees {
		if !wt.Bare && !wt.Prunable && samePath(wt.Path, path) {
			top = wt.Branch
		}
	}
	if top == "" {
		return nil, "", invalidArgument("not a worktree of this repository, or it has no branch: " + cutText(path, 200))
	}

	parents, err := s.worktrees.parents.AgentParents(worktrees[0].Path)
	if err != nil {
		return nil, "", toError(err)
	}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return nil, "", toError(err)
	}
	if head.Detached || head.Unborn || head.Branch == "" {
		return nil, "", &Error{Code: CodeDetached}
	}

	// Van de bovenste branch omhoog: de ouder die er niet meer is, of een lus, maakt het einde van de keten.
	for branch := top; len(branches) < maxStack; {
		branches = append([]string{branch}, branches...)
		parent := parents[branch]
		if parent == "" || parent == branch || !runner.BranchExists(ctx, root, parent) || slices.Contains(branches, parent) {
			break
		}
		branch = parent
	}

	return branches, head.Branch, nil
}

func (s *StackService) plan(ctx context.Context, root, path string) (stackContext, error) {
	branches, main, err := s.chain(ctx, root, path)
	if err != nil {
		return stackContext{}, err
	}

	found := stackContext{plan: StackPlan{Main: main, Steps: []StackStep{}, Blockers: []string{}}}
	plan := &found.plan
	if len(branches) < 2 {
		plan.Blockers = append(plan.Blockers, branches[0]+" does not build on another agent branch, so there is no stack to open")
	}

	found.target = s.forges.target(ctx, root)
	if found.target == nil {
		return found, nil
	}
	_, canCreate := found.target.adapter.(forge.PullRequester)
	reader, canRead := found.target.adapter.(forge.RequestReader)
	if !canCreate || !canRead {
		return found, nil
	}
	found.reader = reader

	plan.Supported, plan.HasToken = true, found.target.hasToken
	plan.Name, plan.Where = forge.RequestName(found.target.kind), requestWhere(found.target)
	plan.Mode = "Ordinary " + plan.Name + "s, each with its parent branch as its base. " +
		"GitHub's own stacked pull requests are not used: there is no API for them that this app can rely on, so every forge gets the same."
	if len(branches) < 2 {
		return found, nil
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	_, canRetarget := found.target.adapter.(forge.RequestRetargeter)
	parentLanded := false
	for i, branch := range branches {
		step := StackStep{Branch: branch, Base: main}
		if i > 0 && !parentLanded {
			step.Base = branches[i-1]
		}
		step.Title = s.title(ctx, root, branch)

		status, exists, err := reader.ReadPullRequest(ctx, branch)
		if err != nil {
			return stackContext{}, forgeRequestError(err)
		}

		switch {
		case exists && status.State == forge.RequestMerged:
			step.Action, step.Number, step.URL, step.Title, step.CurrentBase = StackLanded, status.Number, status.URL, status.Title, status.Base
			step.Note = "Already merged."
		case exists && status.State == forge.RequestOpen:
			step.Number, step.URL, step.Title, step.CurrentBase = status.Number, status.URL, status.Title, status.Base
			switch {
			case status.Base == step.Base:
				step.Action = StackKeep
				step.Note = "Already open with the right base."
			case i > 0 && status.Base == branches[i-1] && step.Base == main && !canRetarget:
				step.Action = StackManual
				step.Note = "The parent has landed, but this forge cannot change the base from the app: change it to " + main + " on the forge."
			case i > 0 && status.Base == branches[i-1] && step.Base == main:
				step.Action = StackRetarget
			default:
				step.Action = StackKeep
				step.Note = "Targets " + status.Base + ", which is not what the stack expects; the app leaves it alone."
			}
		default:
			step.Action = StackCreate
		}
		parentLanded = step.Action == StackLanded
		plan.Steps = append(plan.Steps, step)
	}

	var key strings.Builder
	for _, step := range plan.Steps {
		fmt.Fprintf(&key, "%s|%s|%s|%d;", step.Branch, step.Action, step.Base, step.Number)
	}
	plan.Key = key.String()

	return found, nil
}

// title is de kop van een nieuw request: de laatste commit van de branch.
func (s *StackService) title(ctx context.Context, root, branch string) string {
	out, err := s.workspace.git.Read(ctx, root, "log", "-1", "--format=%s", "refs/heads/"+branch, "--")
	if err != nil {
		return branch
	}
	title := strings.TrimSpace(string(out))
	if title == "" {
		return branch
	}

	return cutText(title, maxRequestTitle)
}

// stackBody is de beschrijving van het request van step: de hele stapel met links, onderaan begonnen, en dit request vet.
func stackBody(name string, steps []StackStep, current int) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Part of a stack of %d %ss. Merge them from the bottom up; each one is based on the branch below it.\n\n", len(steps), name)
	for i, step := range steps {
		label := "`" + step.Branch + "`"
		if step.URL != "" {
			label = "[" + step.Branch + "](" + step.URL + ")"
		}
		line := fmt.Sprintf("%d. %s (into `%s`)", i+1, label, step.Base)
		if i == current {
			line = fmt.Sprintf("%d. **%s** (into `%s`) - this %s", i+1, label, step.Base, name)
		}
		b.WriteString(line + "\n")
	}

	return b.String()
}

// stackFailure zet een fout van het maken of omzetten van een request om in een reden voor de gebruiker.
func stackFailure(err error) string {
	var failure *Error
	if errors.As(err, &failure) {
		switch {
		case failure.Detail != "":
			return failure.Detail
		case failure.Code == CodePushRejected:
			return "The branch on the remote is ahead of yours, and the app does not force push."
		case failure.Code == CodeForgeNoAccess:
			return "The forge did not accept the token."
		case failure.Code == CodeForgeRequestExists:
			return "There is already an open request for this branch and base."
		default:
			return "The step failed (" + failure.Code + ")."
		}
	}

	return err.Error()
}

// ApplyStack voert het plan uit, van onder naar boven: de requests die er nog niet zijn worden gemaakt (de branch wordt eerst
// gepusht), de requests onder een geland request krijgen de basis van de repository, en daarna krijgt elk nieuw request de
// beschrijving met de hele stapel. key is Key uit StackPlan; is de stapel intussen veranderd, dan weigert de app. Faalt een
// stap, dan stopt de app: wat al klaarstond blijft staan, de rest wordt niet begonnen, en de uitkomst zegt het met namen. De app
// haalt niets zelf weg. Zonder token is de fout CodeForgeNoToken, nog voor er iets gebeurt.
func (s *StackService) ApplyStack(ctx context.Context, root, path, key string) (StackOutcome, error) {
	if err := s.workspace.require(root); err != nil {
		return StackOutcome{}, err
	}

	found, err := s.plan(ctx, root, path)
	if err != nil {
		return StackOutcome{}, err
	}
	plan := found.plan
	switch {
	case !plan.Supported:
		return StackOutcome{}, &Error{Code: CodeForgeUnsupported}
	case !plan.HasToken:
		return StackOutcome{}, &Error{Code: CodeForgeNoToken}
	case len(plan.Blockers) > 0:
		return StackOutcome{}, &Error{Code: CodeUnsupported, Detail: plan.Blockers[0]}
	case plan.Key != key:
		return StackOutcome{}, invalidArgument("the stack changed since you looked at it: open the dialog again")
	}

	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	outcome := StackOutcome{Name: plan.Name, Where: plan.Where, Steps: []StackStepResult{}, Warnings: []string{}}
	steps := slices.Clone(plan.Steps)
	retargeter, _ := found.target.adapter.(forge.RequestRetargeter)

	for i, step := range steps {
		result := StackStepResult{Branch: step.Branch, Action: step.Action, Status: StackDone, Number: step.Number, URL: step.URL, Base: step.Base}
		if outcome.Failed && (step.Action == StackCreate || step.Action == StackRetarget) {
			result.Status = StackSkipped
			outcome.Steps = append(outcome.Steps, result)

			continue
		}

		var err error
		switch step.Action {
		case StackCreate:
			var created PullRequestResult
			created, err = s.forges.CreatePullRequest(ctx, root, PullRequestInput{
				Branch: step.Branch, Base: step.Base, Title: step.Title, Body: stackBody(plan.Name, steps, i),
			})
			if err == nil {
				steps[i].Number, steps[i].URL = created.Number, created.URL
				result.Number, result.URL = created.Number, created.URL
				outcome.Warnings = append(outcome.Warnings, created.Warnings...)
			}
		case StackRetarget:
			if err = retargeter.RetargetPullRequest(ctx, step.Number, step.Base); err != nil {
				err = actionError(err, found.target.kind, "change the base of this "+plan.Name, rightRequest)
			}
		default:
			// Houden, geland of met de hand: er is niets te doen.
			result.Detail = step.Note
		}
		if err != nil {
			result.Status, result.Detail = StackFailed, stackFailure(err)
			outcome.Failed = true
		}
		outcome.Steps = append(outcome.Steps, result)
	}

	if outcome.Failed {
		outcome.Message = leftBehind(plan.Name, plan.Where, outcome.Steps)
	} else {
		outcome.Warnings = append(outcome.Warnings, s.describe(ctx, found, steps)...)
	}
	s.forges.activityChanged(root, found.target.url)

	return outcome, nil
}

// describe zet in elk request dat de app zojuist maakte de beschrijving met de hele stapel, nu alle adressen er zijn. Een
// request dat er al stond houdt zijn eigen beschrijving: de app schrijft niet over wat iemand zelf schreef.
func (s *StackService) describe(ctx context.Context, found stackContext, steps []StackStep) []string {
	describer, ok := found.target.adapter.(forge.RequestDescriber)
	if !ok {
		return []string{"This forge cannot change a description from the app: the descriptions do not list the whole stack."}
	}

	var warnings []string
	for i, step := range steps {
		if step.Action != StackCreate || step.Number == 0 {
			continue
		}
		if err := describer.SetPullRequestBody(ctx, step.Number, stackBody(found.plan.Name, steps, i)); err != nil {
			warnings = append(warnings, "The description of #"+strconv.Itoa(step.Number)+" ("+step.Branch+") could not list the whole stack: "+stackFailure(forgeRequestError(err)))
		}
	}

	return warnings
}

// leftBehind zegt wat er na een mislukking op de forge staat, met de namen: wat gemaakt of omgezet is blijft staan.
func leftBehind(name, where string, steps []StackStepResult) string {
	var done, failed, skipped []string
	for _, step := range steps {
		label := step.Branch
		if step.Number > 0 {
			label += " (#" + strconv.Itoa(step.Number) + ")"
		}
		switch step.Status {
		case StackFailed:
			failed = append(failed, step.Branch)
		case StackSkipped:
			skipped = append(skipped, step.Branch)
		default:
			if step.Action == StackCreate || step.Action == StackRetarget {
				done = append(done, label)
			}
		}
	}

	var parts []string
	if len(done) > 0 {
		parts = append(parts, "Already on "+where+" and still open: "+strings.Join(done, ", ")+".")
	}
	parts = append(parts, "Stopped at "+strings.Join(failed, ", ")+".")
	if len(skipped) > 0 {
		parts = append(parts, "Not started: "+strings.Join(skipped, ", ")+".")
	}

	return strings.Join(parts, " ") + " The app removes nothing: fix the reason and open the stack again, or close the " + name + "s on the forge."
}
