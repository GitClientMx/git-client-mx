package git

import (
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"git-client-mx/internal/redact"
)

// Het commandolog: elke aanroep van git door de app, ook die van achtergrondwerk. Het staat alleen
// in het geheugen, in een ringbuffer; er gaat niets naar schijf.

// CommandLogSize is hoeveel aanroepen het log onthoudt. Daarna valt de oudste eruit.
const CommandLogSize = 1000

// maxLoggedOutput is hoeveel van de uitvoer van een mislukte aanroep in het log komt: sommige
// commando's geven megabytes, en de eerste regels zeggen meestal genoeg.
const maxLoggedOutput = 2000

// maxLoggedSent is hoeveel van de verstuurde tekst van een aanroep van Claude in het log blijft: een
// prompt kan tientallen kilobytes zijn, en het log houdt er duizend in het geheugen.
const maxLoggedSent = 20000

// CommandEntry is één aanroep van git zoals het log hem bewaart.
type CommandEntry struct {
	// ID loopt op per aanroep; de nieuwste heeft de hoogste.
	ID    int64     `json:"id"`
	Start time.Time `json:"start"`
	// Dir is de map waarin git draaide (de repository of worktree).
	Dir string `json:"dir"`
	// Command is het commando zoals je het in een terminal zou typen, zonder de vaste opties van de
	// app (`-c core.quotepath=false` en dergelijke) en zonder geheimen.
	Command string `json:"command"`
	// DurationMs is hoe lang de aanroep duurde, in milliseconden.
	DurationMs int64 `json:"durationMs"`
	// ExitCode is de exitcode van git; -1 als git niet kon starten of de aanroep werd afgebroken.
	ExitCode int `json:"exitCode"`
	// ReadOnly is waar bij een aanroep die alleen leest (Read): de meeste regels in het log.
	ReadOnly bool `json:"readOnly"`
	// Output zijn de eerste regels van wat git zei, alleen bij een mislukte aanroep.
	Output string `json:"output"`
	// Kind is "claude" bij een aanroep van Claude (roadmap 72), "local" bij een lokaal model
	// (roadmap 74); leeg bij een aanroep van git.
	Kind string `json:"kind,omitempty"`
	// Sent is bij een aanroep van Claude de exacte tekst die naar Anthropic ging, na redactie.
	Sent string `json:"sent,omitempty"`
}

// Failed zegt of de aanroep mislukte.
func (e CommandEntry) Failed() bool { return e.ExitCode != 0 }

// CommandLog is een ringbuffer van de laatste CommandLogSize aanroepen. Hij is veilig voor
// gelijktijdig gebruik; een nil *CommandLog doet niets, zodat een Runner zonder log gewoon werkt.
type CommandLog struct {
	mu      sync.Mutex
	entries []CommandEntry
	// next is de plek waar de volgende regel komt; full wordt waar zodra de ring rond is.
	next   int
	full   bool
	lastID int64
}

// NewCommandLog maakt een leeg log.
func NewCommandLog() *CommandLog {
	return &CommandLog{entries: make([]CommandEntry, CommandLogSize)}
}

func (l *CommandLog) add(entry CommandEntry) {
	if l == nil {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.lastID++
	entry.ID = l.lastID
	l.entries[l.next] = entry
	l.next++
	if l.next == len(l.entries) {
		l.next = 0
		l.full = true
	}
}

// Record schrijft een regel in het log die niet van git komt, zoals een aanroep van Claude met de
// verstuurde tekst. De aanroeper zorgt zelf dat er geen geheimen in staan. Een lange Sent wordt
// afgekapt, zodat het log in het geheugen begrensd blijft; wat naar Claude ging verandert daar niet door.
func (l *CommandLog) Record(entry CommandEntry) {
	entry.Sent = clipSent(entry.Sent)
	l.add(entry)
}

// clipSent kapt de verstuurde tekst af op maxLoggedSent bytes, op een tekengrens, en zegt hoeveel er wegviel.
func clipSent(sent string) string {
	if len(sent) <= maxLoggedSent {
		return sent
	}

	cut := maxLoggedSent
	for cut > 0 && !utf8.RuneStart(sent[cut]) {
		cut--
	}

	return sent[:cut] + "\n… (" + strconv.Itoa(len(sent)-cut) + " more bytes were sent, not kept in this log)"
}

// Entries geeft de bewaarde aanroepen, de nieuwste eerst.
func (l *CommandLog) Entries() []CommandEntry {
	if l == nil {
		return nil
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	count := l.next
	if l.full {
		count = len(l.entries)
	}

	out := make([]CommandEntry, 0, count)
	for i := range count {
		// Van de laatst geschreven plek terug naar de oudste.
		index := (l.next - 1 - i + len(l.entries)) % len(l.entries)
		out = append(out, l.entries[index])
	}

	return out
}

// Clear leegt het log. De teller loopt door, zodat een regel nooit twee keer hetzelfde ID krijgt.
func (l *CommandLog) Clear() {
	if l == nil {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	clear(l.entries)
	l.next = 0
	l.full = false
}

// Commands geeft het commandolog van deze Runner.
func (r *Runner) Commands() *CommandLog { return r.log }

// note schrijft een afgeronde aanroep in het log. detail is wat git zei bij een fout; bij exitcode
// 0 telt het niet mee.
func (r *Runner) note(dir string, readOnly bool, args []string, started time.Time, exitCode int, detail string) {
	if r.log == nil {
		return
	}

	entry := CommandEntry{
		Start:      started,
		Dir:        dir,
		Command:    redact.Secrets(displayCommand(args)),
		DurationMs: time.Since(started).Milliseconds(),
		ExitCode:   exitCode,
		ReadOnly:   readOnly,
	}
	if exitCode != 0 {
		entry.Output = clip(redact.Secrets(detail), maxLoggedOutput)
	}

	r.log.add(entry)
}

// displayCommand maakt van de argumenten een regel die je zo in een terminal kunt plakken: argumenten
// met een spatie of aanhalingsteken tussen enkele aanhalingstekens.
func displayCommand(args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, "git")
	for _, arg := range args {
		parts = append(parts, quoteArg(arg))
	}

	return strings.Join(parts, " ")
}

// quoteArg zet een argument tussen enkele aanhalingstekens als de shell het anders zou splitsen.
func quoteArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\r\n'\"\\$`&|;<>(){}[]*?#~!") {
		return arg
	}

	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// clip kapt text af op limit bytes, zonder een UTF-8-teken in tweeën te breken.
func clip(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	return strings.ToValidUTF8(text[:limit], "") + "…"
}
