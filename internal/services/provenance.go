package services

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
)

// De herkomst van een commit (ROADMAP 71). Een commit die in een agent-worktree ontstaat, krijgt een git
// note met alleen agent, model en tijd (git.ProvenanceNotes). Gekozen voor een note en niet voor een
// trailer in het bericht: een trailer verandert de hash en het bericht, staat in elke export en elke
// push, en past niet achteraf toe te voegen op een commit die de agent al maakte. Een note laat het
// bericht met rust, blijft lokaal en is met één commando te wissen. De prijs: ze reist niet mee met een
// clone of push, en dat is hier de bedoeling (de herkomst gaat nooit mee bij Release...).
//
// Welke commits van een agent zijn, leidt de app af uit wat hij al weet: een commit die in een
// worktree onder .claude/worktrees ligt en nog niet in de branch van de hoofdwerkmap zit. Dat gebeurt
// bij elke lijst van de cockpit, dus ook voor commits die Claude Code zelf maakte. Het model komt uit
// de hook SessionStart (alleen voor een Claude Code die de app zelf startte).

const (
	// AgentClaudeCode is de naam van de agent in een note: de worktrees onder .claude/worktrees zijn van Claude Code.
	AgentClaudeCode = "Claude Code"
	// maxStampedCommits is hoeveel commits per worktree de app per keer van een herkomst voorziet.
	maxStampedCommits = 500
	// maxOriginRequest is hoeveel tekens van de opdracht in een note komen (alleen als de gebruiker dat aanzette).
	maxOriginRequest = 300
)

// Origin is de herkomst van een commit: wie hem schreef, volgens de worktree waarin hij ontstond.
type Origin struct {
	// Agent is de naam van de agent, zoals "Claude Code".
	Agent string `json:"agent"`
	// Model is het model van de sessie; leeg als de app het niet wist.
	Model string `json:"model"`
	// Time is wanneer de commit werd gemaakt.
	Time time.Time `json:"time"`
	// Request is de opdracht aan de agent, zonder geheimen; alleen aanwezig als de gebruiker dat aanzette.
	Request string `json:"request"`
}

// OriginSettings zijn de keuzes die de herkomst raken, per repository.
type OriginSettings interface {
	// IncludeAgentRequest zegt of de opdracht in de note van de herkomst mag.
	IncludeAgentRequest(repository string) (bool, error)
	SetIncludeAgentRequest(repository string, include bool) error
}

// originRegistry onthoudt per worktree het model en de laatste opdracht, in het geheugen, en zorgt dat
// maar één rondje tegelijk notes schrijft.
type originRegistry struct {
	settings OriginSettings

	mu       sync.Mutex
	models   map[string]string
	requests map[string]string

	// stamping houdt twee rondjes uit elkaar: anders krijgt een commit twee keer een note.
	stamping sync.Mutex
}

func newOriginRegistry() *originRegistry {
	return &originRegistry{models: map[string]string{}, requests: map[string]string{}}
}

// EnableOrigins laat de herkomst van commits het model en de opdracht van de terminals van terminals
// weten, en zet de keuzes in settings. Een functie en geen methode, zoals RecordPrompts: zo is het geen
// binding voor de frontend.
func EnableOrigins(terminals *TerminalService, workspace *Workspace, settings OriginSettings) {
	registry := workspace.origins
	registry.settings = settings

	terminals.onSession(func(terminal Terminal, model string) {
		registry.mu.Lock()
		defer registry.mu.Unlock()

		registry.models[pathKey(terminal.Path)] = strings.TrimSpace(model)
	})
	terminals.onSubmit(func(terminal Terminal, prompt string) {
		// Meteen gemaskeerd en kort: wat in het geheugen staat, is nooit de ruwe opdracht.
		request := redact.Secrets(oneLine(prompt, maxOriginRequest))

		registry.mu.Lock()
		defer registry.mu.Unlock()

		registry.requests[pathKey(terminal.Path)] = request
	})
}

// worktreeFacts zijn het model en de laatste opdracht van de agent in de worktree op path.
func (o *originRegistry) worktreeFacts(path string) (model, request string) {
	o.mu.Lock()
	defer o.mu.Unlock()

	return o.models[pathKey(path)], o.requests[pathKey(path)]
}

// includeRequest is de keuze van de gebruiker voor de repository; uit als hij niet te lezen is.
func (o *originRegistry) includeRequest(repository string) bool {
	if o.settings == nil {
		return false
	}
	include, err := o.settings.IncludeAgentRequest(repository)

	return err == nil && include
}

// originTarget is een agent-worktree met de commit waar hij nu op staat.
type originTarget struct {
	Path string
	Head string
}

// stampOrigins geeft de commits van de agents in targets die nog geen herkomst hebben er een. base is de
// commit waar de hoofdwerkmap op staat (wat daarin zit, is al samengevoegd en telt niet meer), main de
// hoofdwerkmap, waar de keuzes van de gebruiker bij horen. Een fout laat de rest ongemoeid: de herkomst
// hoort de cockpit niet stuk te maken.
func (w *Workspace) stampOrigins(ctx context.Context, root, main, base string, targets []originTarget) {
	if base == "" || len(targets) == 0 {
		return
	}

	registry := w.origins
	registry.stamping.Lock()
	defer registry.stamping.Unlock()

	includeRequest := registry.includeRequest(main)

	for _, target := range targets {
		if target.Head == "" {
			continue
		}
		commits, err := w.git.RangeCommits(ctx, root, base, target.Head)
		if err != nil || len(commits) == 0 {
			continue
		}
		// De nieuwste commits eerst, tot de grens: een lange keten hoeft niet in één keer.
		if len(commits) > maxStampedCommits {
			commits = commits[len(commits)-maxStampedCommits:]
		}

		hashes := make([]string, 0, len(commits))
		for _, c := range commits {
			hashes = append(hashes, c.Hash)
		}
		known, err := w.git.Notes(ctx, root, git.ProvenanceNotes, hashes)
		if err != nil {
			continue
		}

		model, request := registry.worktreeFacts(target.Path)
		if !includeRequest {
			request = ""
		}
		for _, c := range commits {
			if _, done := known[c.Hash]; done {
				continue
			}
			origin := Origin{Agent: AgentClaudeCode, Model: model, Time: c.CommitTime, Request: request}
			if err := w.git.AppendNote(ctx, root, git.ProvenanceNotes, c.Hash, formatOrigin(origin)); err != nil {
				slog.Debug("herkomst", "commit", c.Hash, "error", err)

				break
			}
		}
	}
}

// Sleutels in een note van de herkomst.
const (
	originAgent   = "Agent: "
	originModel   = "Model: "
	originTime    = "Time: "
	originRequest = "Request: "
)

// formatOrigin is de tekst van de note: één regel per veld, en de opdracht alleen als hij er is.
func formatOrigin(origin Origin) string {
	lines := []string{originAgent + origin.Agent}
	if origin.Model != "" {
		lines = append(lines, originModel+oneLine(origin.Model, 100))
	}
	lines = append(lines, originTime+origin.Time.UTC().Format(time.RFC3339))
	if origin.Request != "" {
		lines = append(lines, originRequest+oneLine(origin.Request, maxOriginRequest))
	}

	return strings.Join(lines, "\n")
}

// parseOrigin leest een note van formatOrigin; ok is onwaar als er geen agent in staat. Staan er meer
// notes onder elkaar, dan geldt de eerste.
func parseOrigin(note string) (origin Origin, ok bool) {
	for line := range strings.SplitSeq(strings.ReplaceAll(note, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, originAgent):
			if ok {
				return origin, true
			}
			origin.Agent, ok = strings.TrimSpace(strings.TrimPrefix(line, originAgent)), true
		case !ok:
		case strings.HasPrefix(line, originModel):
			origin.Model = strings.TrimSpace(strings.TrimPrefix(line, originModel))
		case strings.HasPrefix(line, originTime):
			if at, err := time.Parse(time.RFC3339, strings.TrimSpace(strings.TrimPrefix(line, originTime))); err == nil {
				origin.Time = at
			}
		case strings.HasPrefix(line, originRequest):
			origin.Request = strings.TrimSpace(strings.TrimPrefix(line, originRequest))
		}
	}

	return origin, ok && origin.Agent != ""
}

// originsOf geeft de herkomst van commits; zonder herkomst ontbreekt een commit. Een fout betekent geen
// herkomst: wat de app verder toont, hoort niet stuk te gaan door een note.
func (w *Workspace) originsOf(ctx context.Context, root string, commits []string) map[string]Origin {
	hashes := make([]string, 0, len(commits))
	for _, commit := range commits {
		if commit != git.UncommittedHash && git.ValidHash(commit) {
			hashes = append(hashes, commit)
		}
	}
	found := map[string]Origin{}
	if len(hashes) == 0 {
		return found
	}

	notes, err := w.git.Notes(ctx, root, git.ProvenanceNotes, hashes)
	if err != nil {
		return found
	}
	for hash, note := range notes {
		if origin, ok := parseOrigin(note); ok {
			found[hash] = origin
		}
	}

	return found
}

// tagOrigins zet bij de commits van page hun herkomst, voor de badge in Historie.
func (w *Workspace) tagOrigins(ctx context.Context, root string, page *LogPage) {
	hashes := make([]string, 0, len(page.Entries))
	for _, entry := range page.Entries {
		hashes = append(hashes, entry.Hash)
	}
	found := w.originsOf(ctx, root, hashes)
	if len(found) == 0 {
		return
	}
	for i := range page.Entries {
		if origin, ok := found[page.Entries[i].Hash]; ok {
			page.Entries[i].Origin = &origin
		}
	}
}
