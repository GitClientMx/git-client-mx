package chatlog

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/textutil"
)

// Het lezen van een transcript van Claude Code (roadmap 106): een JSON-object per regel. Het formaat is niet van de app en
// kan veranderen; wat er niet in past, wordt overgeslagen. Alles erin is onbetrouwbare tekst: het wordt alleen gelezen,
// geredigeerd en als tekst getoond.
//
// Overgenomen worden de vragen van de gebruiker, de tekst van Claude en per tool-aanroep een regel (naam met bestand of
// omschrijving). Niet: het denkwerk en de uitkomsten van tools, dus ook niet de inhoud van gelezen bestanden.

const (
	// maxTranscriptLine: een langere regel (een afbeelding, een groot bestand) slaat de app over.
	maxTranscriptLine = 4 << 20
	// maxWindow is hoeveel regels van het gesprek vóór een commit bewaard worden.
	maxWindow = 40
	// maxRawTurn begrenst een regel voor het redigeren; maxTurnText daarna.
	maxRawTurn = 20_000
)

// Turn is een regel van een uittreksel. Role is "you", "claude" of "tool".
type Turn struct {
	Role string `json:"role"`
	Text string `json:"text"`
}

// Found is een commit die in een transcript gemaakt is, met het gesprek ervoor. Hash is wat git toonde, vaak afgekort.
type Found struct {
	Hash  string
	Time  time.Time
	Turns []Turn
}

var (
	abbreviated = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
	// commitLine is de regel die git na een commit toont: "[main 1a2b3c4] onderwerp".
	commitLine = regexp.MustCompile(`(?m)^\[[^\]\r\n]+ ([0-9a-f]{7,64})\] `)
	// commitCommand is een opdracht die een commit maakt.
	commitCommand = regexp.MustCompile(`\bgit\b[^\n;&|]*\b(?:commit|cherry-pick|revert|merge)\b`)
)

type transcriptLine struct {
	Type             string          `json:"type"`
	Timestamp        time.Time       `json:"timestamp"`
	IsSidechain      bool            `json:"isSidechain"`
	IsMeta           bool            `json:"isMeta"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	ToolUseResult    json.RawMessage `json:"toolUseResult"`
	Message          struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type transcriptBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
}

type transcriptReader struct {
	subagent bool
	prompt   *Turn
	window   []Turn
	// hasPrompt zegt of de laatste vraag nog in window staat.
	hasPrompt bool
	commits   map[string]bool
	found     []Found
}

// ReadTranscript geeft de commits die in een transcript gemaakt zijn. subagent zegt dat het bestand van een subagent is:
// daarin is alles een zijspoor, in een gewoon transcript worden zijsporen overgeslagen.
func ReadTranscript(r io.Reader, subagent bool) ([]Found, error) {
	t := &transcriptReader{subagent: subagent, commits: map[string]bool{}}
	reader := bufio.NewReaderSize(r, 64<<10)

	var line []byte
	tooLong := false
	for {
		part, err := reader.ReadSlice('\n')
		if !tooLong && len(line)+len(part) <= maxTranscriptLine {
			line = append(line, part...)
		} else {
			tooLong = true
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}

		if !tooLong {
			t.line(line)
		}
		line, tooLong = line[:0], false

		if errors.Is(err, io.EOF) {
			return t.found, nil
		}
		if err != nil {
			return t.found, err
		}
	}
}

func (t *transcriptReader) line(data []byte) {
	if len(bytes.TrimSpace(data)) == 0 {
		return
	}

	var line transcriptLine
	if json.Unmarshal(data, &line) != nil || (line.Type != "user" && line.Type != "assistant") {
		return
	}
	if line.IsMeta || line.IsCompactSummary || (line.IsSidechain && !t.subagent) {
		return
	}

	var text string
	if json.Unmarshal(line.Message.Content, &text) == nil {
		t.say(line.Type, text)

		return
	}

	var blocks []transcriptBlock
	if json.Unmarshal(line.Message.Content, &blocks) != nil {
		return
	}

	for _, block := range blocks {
		switch block.Type {
		case "text":
			t.say(line.Type, block.Text)
		case "tool_use":
			if line.Type == "assistant" {
				t.toolUse(block)
			}
		case "tool_result":
			t.toolResult(line, block)
		}
	}
}

func (t *transcriptReader) say(kind, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}

	if kind == "assistant" {
		t.add(Turn{Role: "claude", Text: textutil.Cut(text, maxRawTurn)})

		return
	}

	// Wat Claude Code zelf als bericht van de gebruiker invoegt (meldingen, uitvoer van een slash-commando).
	for _, prefix := range []string{"<command-", "<local-command", "<task-notification", "<system-reminder", "<bash-"} {
		if strings.HasPrefix(text, prefix) {
			return
		}
	}

	turn := Turn{Role: "you", Text: textutil.Cut(text, maxRawTurn)}
	t.prompt = &turn
	t.add(turn)
	t.hasPrompt = true
}

func (t *transcriptReader) add(turn Turn) {
	t.window = append(t.window, turn)
	if len(t.window) > maxWindow {
		if t.window[0].Role == "you" && !slices.ContainsFunc(t.window[1:], func(other Turn) bool { return other.Role == "you" }) {
			t.hasPrompt = false
		}
		t.window = t.window[1:]
	}
}

func (t *transcriptReader) toolUse(block transcriptBlock) {
	var input struct {
		Command     string `json:"command"`
		Description string `json:"description"`
		FilePath    string `json:"file_path"`
	}
	// Een invoer met andere typen geeft alleen de naam van de tool.
	if err := json.Unmarshal(block.Input, &input); err != nil {
		input.Command, input.Description, input.FilePath = "", "", ""
	}

	if (block.Name == "Bash" || block.Name == "PowerShell") && commitCommand.MatchString(input.Command) {
		t.commits[block.ID] = true
	}

	command, _, _ := strings.Cut(input.Command, "\n")
	detail := input.FilePath
	if detail == "" {
		detail = input.Description
	}
	if detail == "" {
		detail = command
	}

	// Redigeren zonder de naam van de tool ervoor, want sommige regels letten op het begin van een regel, en vóór het
	// afkappen: een half geheim herkent niemand.
	detail = Scrub(textutil.Cut(detail, maxRawTurn))

	t.add(Turn{Role: "tool", Text: textutil.Cut(strings.TrimSpace(block.Name+" "+detail), 300)})
}

func (t *transcriptReader) toolResult(line transcriptLine, block transcriptBlock) {
	var result struct {
		GitOperation struct {
			Commit struct {
				Sha string `json:"sha"`
			} `json:"commit"`
		} `json:"gitOperation"`
	}
	// Bij veel tools is toolUseResult geen object; dan is er geen gitOperation.
	if err := json.Unmarshal(line.ToolUseResult, &result); err != nil {
		result.GitOperation.Commit.Sha = ""
	}

	var hashes []string
	if abbreviated.MatchString(result.GitOperation.Commit.Sha) {
		hashes = append(hashes, result.GitOperation.Commit.Sha)
	} else if t.commits[block.ToolUseID] {
		for _, match := range commitLine.FindAllStringSubmatch(resultText(block.Content), -1) {
			hashes = append(hashes, match[1])
		}
	}
	delete(t.commits, block.ToolUseID)
	if len(hashes) == 0 {
		return
	}

	turns := slices.Clone(t.window)
	if !t.hasPrompt && t.prompt != nil {
		turns = append([]Turn{*t.prompt}, turns...)
	}
	for _, hash := range hashes {
		t.found = append(t.found, Found{Hash: hash, Time: line.Timestamp, Turns: turns})
	}

	// Het gesprek van de volgende commit begint hier.
	t.window, t.hasPrompt = nil, false
}

// resultText is de tekst van de uitkomst van een tool: een string, of blokken met tekst.
func resultText(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}

	var blocks []transcriptBlock
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}

	var b strings.Builder
	for _, block := range blocks {
		b.WriteString(block.Text + "\n")
	}

	return b.String()
}
