package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// Een agent die vastzit (agent-setup, de bewaking van lang-lopende agents): de app ziet wat een agent doet via de hooks van Claude Code, en
// meldt een agent die in een kringetje loopt of niets meer opschiet onder "Needs you", met de reden. Het is een melding en geen ingreep:
// de app stopt niets zelf. De melding blijft staan tot de gebruiker haar wegklikt (Dismiss): een agent die even vastzat en daarna toch
// doorging, laat zo toch zien dat het gebeurde. Twee signalen, onafhankelijk van elkaar:
//
//   - herhaling: dezelfde tool met dezelfde invoer StuckRepeats keer achter elkaar (PostToolUse). Zo'n agent probeert steeds hetzelfde;
//   - geen voortgang: de agent zegt dat hij werkt, maar er is StuckQuietAfter geen commit en geen bestand veranderd. Een agent die lang
//     nadenkt of een lange test draait, kan dit ook zijn: de reden zegt alleen wat de app zag.
//
// Een agent die met wait_for_queue_event op de merge-wachtrij wacht, zit niet vast: hij is klaar en wacht op de gebruiker. Die
// tijd telt voor geen van beide signalen mee.
//
// PostToolUse komt alleen na een gelukte actie, dus een commando dat steeds faalt, valt onder het tweede signaal. Alles staat in het geheugen: na een
// herstart van de app zijn de agents van de terminals ook weg.

const (
	// StuckRepeat is de soort bij dezelfde actie telkens opnieuw.
	StuckRepeat = "repeat"
	// StuckQuiet is de soort bij geen voortgang terwijl de agent zegt te werken.
	StuckQuiet = "quiet"

	// StuckRepeats is hoe vaak dezelfde actie achter elkaar een agent vast laat lijken zitten.
	StuckRepeats = 5
	// StuckQuietAfter is hoe lang een werkende agent zonder commit of gewijzigd bestand vast lijkt te zitten.
	StuckQuietAfter = 20 * time.Minute

	// stuckCheckEvery is hoe vaak de app kijkt of een werkende agent nog voortgang boekt.
	stuckCheckEvery = time.Minute
	// stuckCheckTimeout begrenst het kijken in één worktree.
	stuckCheckTimeout = 20 * time.Second
	// maxStuckLabel is hoe lang de omschrijving van een actie in de reden mag zijn.
	maxStuckLabel = 80
	// maxStuckKey is hoeveel van de invoer van een actie meetelt om twee acties gelijk te noemen.
	maxStuckKey = 2000
	// maxStuckFiles is hoeveel gewijzigde bestanden meetellen voor de voortgang.
	maxStuckFiles = 300
)

// queueWaitTool is waar de naam van de wachtende tool van de merge-wachtrij op eindigt, zoals Claude Code hem meldt
// (mcp__<server>__wait_for_queue_event; de naam van de server kiest de gebruiker).
const queueWaitTool = "__wait_for_queue_event"

// StuckInfo is waarom een agent vast lijkt te zitten.
type StuckInfo struct {
	// Kind is StuckRepeat of StuckQuiet.
	Kind string `json:"kind"`
	// Reason zegt in gewone woorden wat de app zag.
	Reason string    `json:"reason"`
	Since  time.Time `json:"since"`
}

// toolCall is een actie van een agent zoals de hook haar meldt: de tool, een omschrijving voor de gebruiker en een sleutel waarmee twee
// gelijke acties herkend worden.
type toolCall struct {
	Name  string
	Label string
	Key   string
}

// toolCallOf maakt van de naam en de invoer van een tool de actie. De sleutel is de naam met de compacte JSON van de invoer; de omschrijving
// de naam met het eerste veld dat zegt waar het om gaat (het commando, het bestand, het patroon).
func toolCallOf(name string, input json.RawMessage) toolCall {
	call := toolCall{Name: name, Label: name}

	var compact bytes.Buffer
	if len(input) > 0 && json.Compact(&compact, input) == nil {
		call.Key = name + "\x00" + textutil.Cut(compact.String(), maxStuckKey)
	} else {
		call.Key = name
	}

	var fields map[string]any
	if json.Unmarshal(input, &fields) == nil {
		for _, field := range []string{"command", "file_path", "notebook_path", "path", "pattern", "url", "query", "description", "prompt"} {
			if text, ok := fields[field].(string); ok && strings.TrimSpace(text) != "" {
				// Gaat in een melding op het scherm: een commando als `curl -H "Authorization: …"` mag geen geheim tonen.
				call.Label = name + ": " + textutil.Cut(redact.Secrets(strings.Join(strings.Fields(text), " ")), maxStuckLabel)

				break
			}
		}
	}

	return call
}

// toolTrail is de reeks gelijke acties waar een terminal nu in zit.
type toolTrail struct {
	key, label string
	count      int
}

// progressMark is de laatste stand van de voortgang van een terminal, en sinds wanneer die zo is.
type progressMark struct {
	fingerprint string
	since       time.Time
}

// StuckWatch kijkt mee met de agents in de terminals en onthoudt welke vast lijken te zitten.
type StuckWatch struct {
	// list geeft de terminals; progress de stand van de voortgang van een worktree (zie progressOf); alert meldt een vastzittende agent;
	// changed laat de cockpit de worktree opnieuw lezen.
	list     func() []Terminal
	progress func(ctx context.Context, path string) (string, error)
	alert    func(title, path, reason string)
	changed  func(path string)
	now      func() time.Time
	// waiting zegt of de agent van een worktree op de merge-wachtrij wacht; nil zonder wachtrij.
	waiting func(path string) bool

	mu     sync.Mutex
	trails map[string]*toolTrail
	marks  map[string]progressMark
	// stuck zijn de agents die nu vast lijken te zitten, op de sleutel van hun worktree.
	stuck map[string]StuckInfo
}

// WatchStuckAgents laat de app meekijken met de agents in terminals: een agent die in een kringetje loopt of niets meer opschiet, staat dan
// in de cockpit onder Needs you (WorktreeInfo.Stuck) en geeft een melding via alert (title, pad en reden; mag nil zijn). Het is een functie en
// geen methode, zoals EnableAgentHooks: zo is het geen binding voor de frontend. De teller stopt met de functie die het teruggeeft.
func WatchStuckAgents(terminals *TerminalService, worktrees *WorktreeService, alert func(title, path, reason string)) (stop func()) {
	w := newStuckWatch(terminals.List, alert, worktrees.statuses.changed)
	w.progress = func(ctx context.Context, path string) (string, error) {
		return progressOf(ctx, worktrees.workspace, path)
	}

	// De wachtrij komt na deze functie of helemaal niet: daarom pas kijken op het moment zelf.
	w.waiting = func(path string) bool { return worktrees.awaited != nil && worktrees.awaited(path) }

	worktrees.stuck = w
	terminals.onTool(w.tool)
	terminals.onPrompt(w.prompt)
	terminals.onSubmit(func(terminal Terminal, _ string) { w.forget(terminal) })

	ctx, cancel := context.WithCancel(context.Background())
	go w.run(ctx)

	return cancel
}

func newStuckWatch(list func() []Terminal, alert func(title, path, reason string), changed func(path string)) *StuckWatch {
	return &StuckWatch{
		list: list, alert: alert, changed: changed, now: time.Now,
		trails: map[string]*toolTrail{}, marks: map[string]progressMark{}, stuck: map[string]StuckInfo{},
	}
}

// get geeft waarom de agent in de worktree op path vast lijkt te zitten; nil als hij dat niet doet.
func (w *StuckWatch) get(path string) *StuckInfo {
	if w == nil {
		return nil
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	info, ok := w.stuck[pathKey(path)]
	if !ok {
		return nil
	}

	return &info
}

// tool onthoudt een actie van de agent in terminal, en meldt hem als hij zich StuckRepeats keer achter elkaar herhaalt.
func (w *StuckWatch) tool(terminal Terminal, call toolCall) {
	// Wachten op de merge-wachtrij is telkens dezelfde aanroep, en geen kringetje.
	if strings.HasSuffix(call.Name, queueWaitTool) {
		w.forget(terminal)

		return
	}

	w.mu.Lock()
	trail := w.trails[terminal.ID]
	if trail == nil || trail.key != call.Key {
		trail = &toolTrail{key: call.Key, label: call.Label}
		w.trails[terminal.ID] = trail
	}
	trail.count++

	// Precies bij de drempel, en alleen als hij nog niet gemeld is: een agent die doorgaat, meldt zich niet nog eens.
	_, already := w.stuck[pathKey(terminal.Path)]
	flag := trail.count == StuckRepeats && !already
	var reason string
	if flag {
		reason = fmt.Sprintf("The same step %d times in a row: %s", trail.count, trail.label)
		w.stuck[pathKey(terminal.Path)] = StuckInfo{Kind: StuckRepeat, Reason: reason, Since: w.now().UTC()}
	}
	w.mu.Unlock()

	if flag {
		w.raise(terminal, reason)
	}
}

// prompt volgt de stand van een terminal: alleen een agent die werkt kan vastzitten. Een agent die vraagt of klaar is, begint straks met een
// schone teller; een melding die er al stond, blijft staan tot de gebruiker haar wegklikt.
func (w *StuckWatch) prompt(terminal Terminal, state PromptState) {
	if state != PromptWorking {
		w.forget(terminal)

		return
	}

	// Een agent die weer aan het werk gaat, begint met een schone teller: de tijd dat hij wachtte telt niet mee.
	w.mu.Lock()
	delete(w.marks, terminal.ID)
	w.mu.Unlock()
}

// forget vergeet wat de app van de terminal telde: de reeks gelijke acties en de stand van de voortgang. Een melding blijft staan.
func (w *StuckWatch) forget(terminal Terminal) {
	w.mu.Lock()
	defer w.mu.Unlock()

	delete(w.trails, terminal.ID)
	delete(w.marks, terminal.ID)
}

// dismiss haalt de melding van de worktree op path weg, omdat de gebruiker haar wegklikte, en zegt of er een was. Wat de app van de agents in
// die worktree telde begint opnieuw: een volgende keer vastzitten is een nieuwe melding.
func (w *StuckWatch) dismiss(path string) bool {
	if w == nil {
		return false
	}

	w.mu.Lock()
	_, was := w.stuck[pathKey(path)]
	delete(w.stuck, pathKey(path))
	for _, terminal := range w.list() {
		if samePath(terminal.Path, path) {
			delete(w.trails, terminal.ID)
			delete(w.marks, terminal.ID)
		}
	}
	w.mu.Unlock()

	if was {
		w.changed(path)
	}

	return was
}

// prune vergeet meldingen van een worktree die niet meer bestaat: een nieuwe met dezelfde map erft er anders een.
func (w *StuckWatch) prune() {
	if w == nil {
		return
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	for key := range w.stuck {
		if _, err := os.Stat(key); errors.Is(err, os.ErrNotExist) {
			delete(w.stuck, key)
		}
	}
}

// raise meldt de agent aan de gebruiker: de cockpit leest de worktree opnieuw, en er komt een melding.
func (w *StuckWatch) raise(terminal Terminal, reason string) {
	w.changed(terminal.Path)

	if w.alert != nil {
		w.alert(terminal.Title, terminal.Path, reason)
	}
}

// run kijkt elke stuckCheckEvery of de werkende agents nog voortgang boeken, tot ctx eindigt.
func (w *StuckWatch) run(ctx context.Context) {
	ticker := time.NewTicker(stuckCheckEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.check(ctx)
		}
	}
}

// check bekijkt elke agent die werkt: veranderde er sinds de vorige keer een commit of een bestand, dan is er voortgang; zo niet, en
// duurt dat al StuckQuietAfter, dan zit hij vast. Een terminal die niet meer draait of niet werkt, wordt vergeten.
func (w *StuckWatch) check(ctx context.Context) {
	terminals := w.list()
	alive := map[string]bool{}

	for _, terminal := range terminals {
		if !terminal.Running || terminal.Shell || terminal.Command != "" || terminal.Prompt != PromptWorking {
			continue
		}
		alive[terminal.ID] = true
		w.checkOne(ctx, terminal)
	}

	// Een terminal die stopte of niet meer werkt, telt niet meer; wat al gemeld was, blijft staan.
	for _, terminal := range terminals {
		if !alive[terminal.ID] {
			w.forget(terminal)
		}
	}

	w.prune()
}

// checkOne leest de voortgang van één werkende agent.
func (w *StuckWatch) checkOne(ctx context.Context, terminal Terminal) {
	// Tijdens wait_for_queue_event zegt de terminal dat hij werkt en verandert er niets: dat is wachten, geen vastzitten.
	if w.waiting != nil && w.waiting(terminal.Path) {
		w.forget(terminal)

		return
	}

	readCtx, cancel := context.WithTimeout(ctx, stuckCheckTimeout)
	fingerprint, err := w.progress(readCtx, terminal.Path)
	cancel()
	if err != nil {
		slog.Debug("agent vast", "path", terminal.Path, "error", err)

		return
	}

	now := w.now()

	w.mu.Lock()
	mark, known := w.marks[terminal.ID]
	if !known || mark.fingerprint != fingerprint {
		w.marks[terminal.ID] = progressMark{fingerprint: fingerprint, since: now}
		w.mu.Unlock()

		return
	}

	quiet := now.Sub(mark.since)
	_, already := w.stuck[pathKey(terminal.Path)]
	flag := quiet >= StuckQuietAfter && !already
	reason := fmt.Sprintf("It says it is working, but for %d minutes no commit was made and no file changed.", int(quiet.Minutes()))
	if flag {
		w.stuck[pathKey(terminal.Path)] = StuckInfo{Kind: StuckQuiet, Reason: reason, Since: now.UTC()}
	}
	w.mu.Unlock()

	if flag {
		w.raise(terminal, reason)
	}
}

// progressOf is de stand van de voortgang van de worktree op path: de commit waarop hij staat en, per gewijzigd bestand, zijn grootte en
// tijd van wijzigen. Elke keer dat de agent iets opslaat of commit, verandert hij.
func progressOf(ctx context.Context, workspace *Workspace, path string) (string, error) {
	status, err := workspace.git.Status(ctx, path)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString(status.Head.Commit)

	files := slices.Clone(status.Files)
	if len(files) > maxStuckFiles {
		files = files[:maxStuckFiles]
	}
	for _, file := range files {
		fmt.Fprintf(&b, "\n%s|%s|%s", file.Path, file.Staged, file.Unstaged)
		if info, err := os.Stat(filepath.Join(path, filepath.FromSlash(file.Path))); err == nil {
			fmt.Fprintf(&b, "|%d|%d", info.Size(), info.ModTime().UnixNano())
		}
	}

	sum := sha256.Sum256([]byte(b.String()))

	return hex.EncodeToString(sum[:]), nil
}
