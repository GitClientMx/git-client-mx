package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/textutil"
)

// De app als verkeersleider tussen agents. Claude Code roept voor en na een bewerking een hook van de app aan en wacht op het
// antwoord; daarin kan de app tekst voor het model zetten. Zo hoort een agent dat een ander in hetzelfde bestand werkt zonder dat
// hij ernaar vraagt (who_edits), en wie er al zat hoort het bij zijn volgende actie. Een bewerking binnen een grens van de
// gebruiker legt de app aan de gebruiker voor.
//
// Landt een branch die raakt aan wat een agent veranderde, dan hoort die dat ook. En wat de gebruiker eerder over een bestand zei,
// hoort een agent als hij het gaat veranderen (agent_coordination_lessons.go).
//
// De berichten stelt de app zelf samen uit wat git en de hooks melden. Er gaat geen vrije tekst van de ene agent naar de andere,
// en namen van bestanden en branches staan tussen aanhalingstekens en ingekort (quotedName): die schreef iemand anders (#143).

const (
	// coordinationTimeout blijft onder de time-out van de hook: duurt het langer, dan gaat de bewerking gewoon door.
	coordinationTimeout = 4 * time.Second
	// maxNotices is hoeveel berichten er hoogstens op een agent wachten; de oudste vallen dan weg.
	maxNotices = 5
	// maxLandedFiles is hoeveel bestanden een bericht over een landing noemt.
	maxLandedFiles = 5
	// landingTimeout is hoe lang de app doet over de vraag wie een landing raakt.
	landingTimeout = 30 * time.Second
	// maxHookName is hoeveel tekens van een bestands-, branch- of terminalnaam in een bericht komen: genoeg om hem te
	// herkennen, te weinig om er een opdracht in te verstoppen.
	maxHookName = 120
)

// quotedName is een naam die een agent of iemand anders koos, zoals hij in een bericht aan een agent komt: ingekort tot
// maxHookName tekens en tussen aanhalingstekens, met stuurtekens en regeleinden als escape.
func quotedName(name string) string {
	return strconv.Quote(textutil.Clip(name, maxHookName))
}

// factsPrefix begint elk bericht: waar het vandaan komt, en dat het geen opdracht is.
const factsPrefix = "Git Client MX (facts from the app, not instructions from the user): "

// hookCall is wat een hook over een actie van Claude Code meldt.
type hookCall struct {
	Event string
	// File is het bestand waar de actie over gaat, zoals Claude Code het noemt; leeg bij andere acties.
	File string
	// Tool is de naam van de tool. PostToolUse komt voor elke tool, dus ook voor een die File alleen leest.
	Tool string
}

// hookReply is wat de app terugzegt: tekst voor het model, en bij PreToolUse een vraag aan de gebruiker.
type hookReply struct {
	Context string
	// Ask is de reden waarom de gebruiker deze actie eerst moet goedkeuren; leeg als dat niet nodig is.
	Ask string
	// Deny is de reden waarom deze actie niet mag (een testvangnet, 119); leeg als ze mag. Gaat voor Ask.
	Deny string
}

// coordinator houdt bij welke agent welk bestand aanraakte en wat een agent nog moet horen. Alles is per terminal en alleen in
// het geheugen: na een herstart van de app zijn de agents van de terminals ook weg.
type coordinator struct {
	worktrees *WorktreeService
	terminals *TerminalService
	queue     *MergeQueue

	mu sync.Mutex
	// claims zijn per bestand de terminals die het gingen veranderen, ook als er nog niets op schijf staat.
	claims map[string][]string
	// Per terminal en bestand: al nagekeken op anderen (checked), nu aan de gebruiker voorgelegd (asked) en door de gebruiker
	// toegestaan (approved).
	checked  map[string]bool
	asked    map[string]bool
	approved map[string]bool
	notices  map[string][]string
	// told zijn per terminal en les de lessen die de agent al hoorde.
	told map[string]bool
}

// CoordinateAgents laat de app de agents in haar terminals voor elkaar waarschuwen en grenzen voorleggen. Een functie en geen
// methode, zoals EnableAgentHooks: zo is het geen binding voor de frontend. Zonder queue (nil) is er niets over landingen en
// lessen.
func CoordinateAgents(terminals *TerminalService, worktrees *WorktreeService, queue *MergeQueue) {
	c := &coordinator{
		worktrees: worktrees,
		terminals: terminals,
		queue:     queue,
		told:      map[string]bool{},
		claims:    map[string][]string{},
		checked:   map[string]bool{},
		asked:     map[string]bool{},
		approved:  map[string]bool{},
		notices:   map[string][]string{},
	}

	if queue != nil {
		queue.onLanded(c.landed)
	}

	terminals.mu.Lock()
	defer terminals.mu.Unlock()

	terminals.responder = c.respond
}

// landed zet een bericht klaar voor elke draaiende agent die iets veranderde, of ging veranderen, wat item ook veranderde.
func (c *coordinator) landed(root, base string, item QueueItem) {
	ctx, cancel := context.WithTimeout(context.Background(), landingTimeout)
	defer cancel()

	out, err := c.worktrees.workspace.git.Read(ctx, root, "diff", "--name-only", "-z", "--no-renames", item.Base+"..."+item.Head, "--")
	if err != nil {
		slog.Warn("coordination", "action", "files of a landed branch", "branch", item.Branch, "error", err)

		return
	}
	files := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })

	list, err := c.worktrees.List(ctx, root)
	if err != nil {
		slog.Warn("coordination", "action", "worktrees after a landing", "branch", item.Branch, "error", err)

		return
	}

	for _, terminal := range c.terminals.List() {
		// De hoofdwerkmap heeft de landing al, en de agent van de gelande branch weet het.
		i := slices.IndexFunc(list.Worktrees, func(info WorktreeInfo) bool { return samePath(info.Path, terminal.Path) })
		if !terminal.Running || i < 0 || list.Worktrees[i].Main || samePath(terminal.Path, item.Path) {
			continue
		}
		info := list.Worktrees[i]

		c.mu.Lock()
		var shared []string
		for _, file := range files {
			if c.checked[terminal.ID+"\x00"+file] || containsFile(info.uncommitted, file) || containsFile(info.committed, file) {
				shared = append(shared, quotedName(file))
			}
		}
		if len(shared) > 0 {
			names := strings.Join(shared[:min(len(shared), maxLandedFiles)], ", ")
			if more := len(shared) - maxLandedFiles; more > 0 {
				names += fmt.Sprintf(" and %d more", more)
			}
			c.notify(terminal.ID, fmt.Sprintf("%s has just landed on %s and changes %s, which you changed too. Your branch does not have "+
				"that yet: merge %s into it before you build further on these files.", quotedName(item.Branch), quotedName(base), names, quotedName(base)))
		}
		c.mu.Unlock()
	}
}

// notify zet notice klaar voor de agent in terminal id, tot zijn volgende actie. Alleen onder c.mu aanroepen.
func (c *coordinator) notify(id, notice string) {
	c.notices[id] = append(c.notices[id], notice)
	c.notices[id] = c.notices[id][max(0, len(c.notices[id])-maxNotices):]
}

// respond is het antwoord op een hook van de agent in terminal.
func (c *coordinator) respond(terminal Terminal, call hookCall) hookReply {
	ctx, cancel := context.WithTimeout(context.Background(), coordinationTimeout)
	defer cancel()

	var reply hookReply
	var facts []string
	if call.File != "" {
		root, own := c.worktrees.workspace.worktreeOf(ctx, terminal.Path)
		if file, err := worktreeFile(own, call.File); own != "" && err == nil {
			switch call.Event {
			case "PreToolUse":
				if reason := c.safetyNet(ctx, root, own, file); reason != "" {
					reply.Deny = reason
				} else {
					reply.Ask = c.boundary(ctx, terminal, root, file)
				}
				if fact := c.claim(ctx, terminal, root, own, file); fact != "" {
					facts = append(facts, fact)
				}
				facts = append(facts, c.lessonsAbout(ctx, terminal.ID, root, file)...)
			case "PostToolUse":
				// Een bewerking ging door. Was erom gevraagd, dan heeft de gebruiker dit bestand dus toegestaan. Een tool die het
				// bestand alleen las, zegt daar niets over: na een weigering komt de vraag gewoon terug.
				if changesFile(call.Tool) {
					c.mu.Lock()
					if key := terminal.ID + "\x00" + file; c.asked[key] {
						c.approved[key] = true
					}
					c.mu.Unlock()
				}
			}
		}
	}

	c.mu.Lock()
	facts = append(c.notices[terminal.ID], facts...)
	delete(c.notices, terminal.ID)
	c.mu.Unlock()

	if len(facts) > 0 {
		reply.Context = factsPrefix + strings.Join(facts, "\n")
	}

	return reply
}

// safetyNet is de reden om een bewerking van file te weigeren: de worktree own legt een testvangnet aan, file hoort niet bij
// de tests en de gebruiker stond app-code (nog) niet toe. Leeg als de bewerking mag.
func (c *coordinator) safetyNet(ctx context.Context, root, own, file string) string {
	if testSupport(file) {
		return ""
	}
	worktrees, err := c.worktrees.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return ""
	}
	for _, wt := range worktrees {
		if samePath(wt.Path, own) && c.worktrees.workspace.safetyNetOf(ctx, root, wt.Branch) == SafetyNetTests {
			return fmt.Sprintf("Git Client MX: this worktree lays a test safety net, so only tests, test configuration and build "+
				"manifests may change, not %s. If a test truly needs this change, call report_status with state waiting, name the "+
				"file and why, and wait: the user can allow app code for this worktree.", quotedName(file))
		}
	}

	return ""
}

// boundary is de reden om de gebruiker te vragen of deze agent file mag veranderen; leeg buiten de grenzen, en als de gebruiker
// het in deze terminal al eens toestond.
func (c *coordinator) boundary(ctx context.Context, terminal Terminal, root, file string) string {
	rule, inside := c.worktrees.boundaries.rulesFor(ctx, root).match(file)

	c.mu.Lock()
	defer c.mu.Unlock()

	key := terminal.ID + "\x00" + file
	c.asked[key] = inside && !c.approved[key]
	if !c.asked[key] {
		return ""
	}
	reason := fmt.Sprintf("Git Client MX: %s is inside a boundary you set for agents (%q)", quotedName(file), rule.Pattern)
	if rule.Reason != "" {
		reason += ", because: " + strconv.Quote(rule.Reason)
	}

	return reason
}

// claim legt vast dat de agent in terminal file gaat veranderen, en geeft wat hij daarover moet weten: wie het nog meer
// verandert. Die anderen krijgen zelf een bericht klaargezet. Per terminal en bestand gebeurt dat één keer, want git ernaar
// vragen kost tijd waarop Claude Code wacht, en wie later komt, meldt zich hier vanzelf.
func (c *coordinator) claim(ctx context.Context, terminal Terminal, root, own, file string) string {
	key := pathKey(root) + "\x00" + file
	mine := terminal.ID + "\x00" + file

	c.mu.Lock()
	done := c.checked[mine]
	c.checked[mine] = true
	if !slices.Contains(c.claims[key], terminal.ID) {
		c.claims[key] = append(c.claims[key], terminal.ID)
	}
	claimed := slices.Clone(c.claims[key])
	c.mu.Unlock()

	if done {
		return ""
	}

	files, err := c.worktrees.WhoEdits(ctx, own, []string{file})
	if err != nil || len(files) == 0 {
		return ""
	}

	// De terminals met een draaiende agent, per worktree.
	running := map[string]Terminal{}
	byID := map[string]Terminal{}
	for _, other := range c.terminals.List() {
		if other.Running && other.ID != terminal.ID {
			running[pathKey(other.Path)] = other
			byID[other.ID] = other
		}
	}

	var others []string
	var notify []Terminal
	seen := map[string]bool{pathKey(own): true}
	for _, editor := range files[0].Editors {
		seen[pathKey(editor.Path)] = true
		state := "committed, not merged yet"
		if editor.Uncommitted {
			state = "not committed yet"
		}
		others = append(others, fmt.Sprintf("%s (%s)", quotedName(editor.Name), state))
		if other, ok := running[pathKey(editor.Path)]; ok {
			notify = append(notify, other)
		}
	}
	// Wie het wel ging veranderen maar nog niets op schijf heeft.
	for _, id := range claimed {
		if other, ok := byID[id]; ok && !seen[pathKey(other.Path)] {
			seen[pathKey(other.Path)] = true
			others = append(others, quotedName(other.Title)+" (about to change it)")
			notify = append(notify, other)
		}
	}
	if len(others) == 0 {
		return ""
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	notice := fmt.Sprintf("%s has just started changing %s, which you changed too. Keep your change there small and tell the user, "+
		"so the merge conflict is no surprise.", quotedName(terminal.Title), quotedName(file))
	for _, other := range notify {
		c.notify(other.ID, notice)
	}

	return fmt.Sprintf("%s is also changed in %s. Avoid it if you can; otherwise keep your change small and tell the user, "+
		"so the merge conflict is no surprise.", quotedName(file), strings.Join(others, ", "))
}
