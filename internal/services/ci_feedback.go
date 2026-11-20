package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"git-client-mx/internal/forge"
	"git-client-mx/internal/redact"
)

// CI-fout naar de agent (roadmap 54). Faalt de CI op de forge voor de branch van een agent, dan
// haalt de app het eind van de log van de eerste falende job op, maakt er een opdracht van zoals
// de wachtrij dat met testuitvoer doet (queue_feedback.go), en geeft die aan de agent: in zijn
// terminal in de app, anders via het klembord.

// ciLogTimestamp is de tijd die GitHub voor elke regel van een log zet: ruis in een opdracht.
var ciLogTimestamp = regexp.MustCompile(`(?m)^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z `)

// CIFailureReport is wat de forge over de falende CI van een agent-branch zegt.
type CIFailureReport struct {
	// Branch is de branch van de agent; Commit de commit waarvan de CI faalde.
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	// Job is de naam van de falende job, URL zijn pagina op de forge (kan leeg zijn).
	Job string `json:"job"`
	URL string `json:"url"`
	// HasLog is onwaar als de forge de log niet gaf (bijvoorbeeld zonder token); de opdracht noemt
	// dan alleen de job en de link.
	HasLog bool `json:"hasLog"`
	// Prompt is de opdracht voor de agent, voor het klembord.
	Prompt string `json:"prompt"`
}

// CIFeedbackService geeft de falende CI van een agent-branch door aan die agent.
type CIFeedbackService struct {
	workspace *Workspace
	forges    *ForgeService
	worktrees *WorktreeService
}

// NewCIFeedbackService maakt een CIFeedbackService.
func NewCIFeedbackService(workspace *Workspace, forges *ForgeService, worktrees *WorktreeService) *CIFeedbackService {
	return &CIFeedbackService{workspace: workspace, forges: forges, worktrees: worktrees}
}

// Failure haalt op wat er faalde in de CI van de commit waar de worktree op path nu op staat. Is er
// geen falende job, dan is de fout CodeNoCIFailure; kent de app de forge niet, dan
// CodeForgeUnsupported; weigert de forge de app, dan CodeForgeNoAccess.
func (s *CIFeedbackService) Failure(ctx context.Context, root, path string) (CIFailureReport, error) {
	report, _, _, err := s.report(ctx, root, path)

	return report, err
}

// Send geeft de agent in de worktree op path de opdracht om de falende CI te herstellen. Draait die
// agent in een terminal van de app, dan dient de app de opdracht daar in; anders, of als Claude Code
// hem niet aannam, is er alleen de opdracht, voor het klembord.
func (s *CIFeedbackService) Send(ctx context.Context, root, path string) (FeedbackDelivery, error) {
	report, log, worktree, err := s.report(ctx, root, path)
	if err != nil {
		return FeedbackDelivery{}, err
	}

	delivery := FeedbackDelivery{Prompt: report.Prompt}
	if s.worktrees == nil || s.worktrees.terminals == nil {
		return delivery, nil
	}

	id := feedbackID()
	terminal, sent := s.worktrees.terminals.submit(worktree, ciPrompt(report, log, id), "request "+id)
	delivery.Terminal, delivery.Sent = terminal.ID, sent

	return delivery, nil
}

// report bouwt het verslag voor de worktree op path. Het geeft ook het stuk log dat in de opdracht
// staat, en het pad van de worktree zoals git het kent.
func (s *CIFeedbackService) report(ctx context.Context, root, path string) (report CIFailureReport, log, worktree string, err error) {
	if err := s.workspace.require(root); err != nil {
		return CIFailureReport{}, "", "", err
	}

	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return CIFailureReport{}, "", "", toError(err)
	}
	for _, wt := range worktrees {
		if !wt.Bare && !wt.Prunable && samePath(wt.Path, path) {
			worktree = wt.Path
		}
	}
	if worktree == "" {
		return CIFailureReport{}, "", "", invalidArgument("not a worktree of this repository: " + cutText(path, 200))
	}

	head, err := s.workspace.git.Head(ctx, worktree)
	if err != nil {
		return CIFailureReport{}, "", "", toError(err)
	}
	if head.Detached || head.Unborn || head.Commit == "" {
		return CIFailureReport{}, "", "", &Error{Code: CodeDetached}
	}

	failure, err := s.forges.failedJob(ctx, root, head.Commit)
	if err != nil {
		return CIFailureReport{}, "", "", err
	}

	report = CIFailureReport{Branch: head.Branch, Commit: head.Commit, Job: failure.Name, URL: failure.URL}
	log = ciLogText(failure)
	report.HasLog = log != ""
	report.Prompt = ciPrompt(report, log, "")

	return report, log, worktree, nil
}

// ciLogText is de log van failure, schoon en ingekort, zonder geheimen; of, zonder log, wat de forge
// zelf over de check zegt.
func ciLogText(failure forge.Failure) string {
	text := failure.Log
	if strings.TrimSpace(text) == "" {
		text = failure.Summary
	}

	text = ciLogTimestamp.ReplaceAllString(cleanTerminalText(text), "")
	tail, _ := lastLines(redact.Secrets(text), maxFeedbackLines, maxFeedbackBytes)

	return tail
}

// ciPrompt is de opdracht voor de agent. log is het stuk log dat erin komt; leeg als er geen is. id is
// een kenmerk in de eerste regel, waaraan de app ziet dat Claude Code de tekst in zijn invoer heeft
// (zie TerminalService.submit); leeg voor het klembord.
func ciPrompt(report CIFailureReport, log, id string) string {
	header := "Git Client MX CI"
	if id != "" {
		header += " (request " + id + ")"
	}
	header += fmt.Sprintf(": the CI of your branch %s failed on the forge", report.Branch)
	if report.Job != "" {
		header += fmt.Sprintf(", in the job %q", literalLine(report.Job, maxFeedbackMessage))
	}
	header += "."
	if report.URL != "" {
		header += "\nThe job: " + literalLine(report.URL, maxFeedbackMessage)
	}

	var body string
	if log == "" {
		body = "The forge did not give the log of the job (it may need a token). Open the page above, or run the checks " +
			"locally, to see what failed."
	} else {
		fence := codeFence(log)
		body = "The end of its log:\n\n" + fence + "\n" + log + "\n" + fence
	}

	closing := "Fix this in your worktree and commit. Fix the cause: do not skip tests or silence checks to get " +
		"past the CI. Then call the git-client-mx tool report_status with state done."

	return header + "\n\n" + body + "\n\n" + closing
}

// failedJob geeft de eerste falende job van commit hash, van de forge achter de remote van root.
func (s *ForgeService) failedJob(ctx context.Context, root, hash string) (forge.Failure, error) {
	target := s.target(ctx, root)
	if target == nil {
		return forge.Failure{}, &Error{Code: CodeForgeUnsupported}
	}
	fetcher, ok := target.adapter.(forge.LogFetcher)
	if !ok {
		return forge.Failure{}, &Error{Code: CodeForgeUnsupported}
	}

	failure, err := fetcher.FailedJob(ctx, hash)
	var limit *forge.RateLimitError
	switch {
	case err == nil:
		return failure, nil
	case errors.Is(err, forge.ErrNoFailure):
		return forge.Failure{}, &Error{Code: CodeNoCIFailure, Detail: hash}
	case errors.Is(err, forge.ErrNoAccess):
		return forge.Failure{}, &Error{Code: CodeForgeNoAccess}
	case errors.As(err, &limit):
		return forge.Failure{}, &Error{Code: CodeForgeRejected, Detail: limit.Error()}
	default:
		return forge.Failure{}, toError(err)
	}
}
