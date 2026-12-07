package assistant

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// De preview van wat naar Claude gaat (roadmap 72). Een AI-functie bouwt zijn prompt één keer als
// Prompt; die Prompt wordt getoond, en dezelfde Prompt wordt verstuurd (Complete). Er is geen
// tweede route: de tekst op het scherm is de tekst die over de lijn gaat, min wat de gebruiker
// doorstreepte. Alles in een Prompt is al door internal/redact gegaan.
//
// Een andere functie (merge-editor, review, vragen) sluit later aan door een eigen bouwer te
// schrijven die een Prompt teruggeeft, en Complete te gebruiken in plaats van zelf een client te maken.

// ErrNothingSelected betekent: de gebruiker streepte alles door wat Claude zou lezen.
var ErrNothingSelected = errors.New("assistant: nothing left to send")

// PromptPart is een stuk van wat Claude te lezen krijgt, bijvoorbeeld de diff van één bestand.
type PromptPart struct {
	// ID is stabiel binnen de Prompt; de gebruiker wijst er een doorgestreept stuk mee aan.
	ID    string `json:"id"`
	Label string `json:"label"`
	// Text is de tekst na redactie, precies zoals hij verstuurd wordt.
	Text string `json:"text"`
	// Optional zegt dat de gebruiker dit stuk mag doorstrepen; kopjes en de context blijven.
	Optional bool `json:"optional"`
	// Redactions is hoe vaak <redacted> in Text staat.
	Redactions int `json:"redactions"`
}

// Prompt is wat een AI-functie naar Claude stuurt.
type Prompt struct {
	// ID wijst de Prompt aan bij het versturen, nadat de gebruiker hem gezien heeft.
	ID string `json:"id"`
	// Function is de naam van de functie, zoals "commit_message"; ook het label in het commandolog.
	Function string `json:"function"`
	Label    string `json:"label"`
	Model    string `json:"model"`
	// System is de vaste instructie; hij staat erbij zodat de preview echt alles toont.
	System string       `json:"system"`
	Parts  []PromptPart `json:"parts"`

	// Provider is wie de tekst krijgt: "claude" of, voor de kleine dingen (roadmap 74), "local". Leeg
	// betekent Claude. Destination is waar de tekst heen gaat, zoals "api.anthropic.com" of
	// "127.0.0.1:11434"; Remote zegt dat dat niet deze computer is.
	Provider    string `json:"provider"`
	Destination string `json:"destination"`
	Remote      bool   `json:"remote"`

	// Dir, MaxTokens, Thinking en Structured horen bij het versturen en niet bij de preview.
	Dir       string `json:"-"`
	MaxTokens int64  `json:"-"`
	// Thinking laat Claude eerst nadenken (waar het model dat kent) en streamt het antwoord: met denken en een
	// lange tekst kan het even duren.
	Thinking bool `json:"-"`
	// Structured zegt dat het antwoord JSON is dat de aanroeper leest: een afgekapt antwoord (max_tokens) is dan een fout.
	Structured bool `json:"-"`
	// split zijn de onderdelen waartegen het antwoord van een voorstel voor een verdeling gecontroleerd wordt (split.go).
	split splitUnits
}

// newPart maakt een stuk van tekst; het redigeert en telt.
func newPart(id, label, text string, optional bool) PromptPart {
	return redactedPart(id, label, redact.Secrets(text), optional)
}

// newDiffPart is newPart voor de diff van één bestand: broncode houdt zo zijn gewone regels (zie redact.File).
func newDiffPart(id, label, text string, file fileDiff, optional bool) PromptPart {
	return redactedPart(id, label, redact.File(text, file.paths()...), optional)
}

func redactedPart(id, label, text string, optional bool) PromptPart {
	return PromptPart{ID: id, Label: label, Text: text, Optional: optional, Redactions: strings.Count(text, redact.Marker)}
}

// LineMark scheidt het id van een stuk van een regelnummer in de lijst van doorgestreepte onderdelen: "diff:a.go#3" is
// de vierde regel (vanaf 0) van het stuk "diff:a.go". Zonder LineMark is het hele stuk doorgestreept.
const LineMark = "#"

// struck is wat de gebruiker doorstreepte: hele stukken, en losse regels per stuk.
type struck struct {
	parts map[string]bool
	lines map[string]map[int]bool
}

// parseStruck leest de lijst van doorgestreepte onderdelen. Een id met een regelnummer dat niet te lezen is, geldt als
// een heel stuk: een stuk dat niet bestaat, doet niets, en een id die per ongeluk "#" bevat strookt zo nooit met een regel.
func parseStruck(excluded []string) struck {
	s := struck{parts: make(map[string]bool, len(excluded)), lines: map[string]map[int]bool{}}

	for _, id := range excluded {
		if base, number, ok := strings.Cut(id, LineMark); ok {
			if line, err := strconv.Atoi(number); err == nil && line >= 0 {
				if s.lines[base] == nil {
					s.lines[base] = map[int]bool{}
				}
				s.lines[base][line] = true

				continue
			}
		}
		s.parts[id] = true
	}

	return s
}

// text is de tekst van een stuk na het doorstrepen, en of er iets van over is. Alleen een optioneel stuk kan korter
// worden: kopjes en de context blijven staan.
func (s struck) text(part PromptPart) (string, bool) {
	if !part.Optional {
		return part.Text, true
	}
	if s.parts[part.ID] {
		return "", false
	}

	struckLines := s.lines[part.ID]
	if len(struckLines) == 0 {
		return part.Text, true
	}

	lines := strings.Split(part.Text, "\n")
	kept := make([]string, 0, len(lines))
	for i, line := range lines {
		if !struckLines[i] {
			kept = append(kept, line)
		}
	}

	text := strings.Join(kept, "\n")

	return text, strings.TrimSpace(text) != ""
}

// User is de tekst van de gebruiker aan Claude zonder de stukken en regels in excluded.
func (p Prompt) User(excluded []string) string {
	skip := parseStruck(excluded)

	texts := make([]string, 0, len(p.Parts))
	for _, part := range p.Parts {
		if text, ok := skip.text(part); ok {
			texts = append(texts, text)
		}
	}

	return strings.Join(texts, "\n\n")
}

// remaining zegt of er na het doorstrepen nog iets te lezen overblijft: een optioneel stuk met minstens één regel die niet
// is doorgestreept. Een Prompt zonder optionele stukken (de tekst is één geheel) kan niet leeg raken.
func (p Prompt) remaining(excluded []string) bool {
	skip := parseStruck(excluded)

	optional := false
	for _, part := range p.Parts {
		if !part.Optional {
			continue
		}
		optional = true
		if _, ok := skip.text(part); ok {
			return true
		}
	}

	return !optional
}

// Complete stuurt de Prompt zonder de stukken in excluded naar Claude en geeft de tekst van het antwoord. Wat er
// verstuurd is, komt in het commandolog (ook als de aanroep mislukt: dan is het wel verstuurd).
func (p Prompt) Complete(ctx context.Context, log *git.CommandLog, key string, excluded []string, extra ...option.RequestOption) (string, error) {
	return p.deliver(ctx, log, excluded, "claude", fmt.Sprintf("claude %s: %s", p.Model, p.Label), "",
		func(user string) (string, error) { return p.send(ctx, key, user, extra) })
}

// CompleteLocal stuurt dezelfde Prompt, zonder de stukken in excluded, naar het lokale eindpunt van target (roadmap 74).
// Het commandolog toont de regel met Kind "local" en waar de tekst heen ging. Een fout valt niet terug op Claude.
func (p Prompt) CompleteLocal(ctx context.Context, log *git.CommandLog, target LocalTarget, excluded []string) (string, error) {
	return p.CompleteLocalStream(ctx, log, target, excluded, nil)
}

// CompleteLocalStream is CompleteLocal met streaming: het eindpunt stuurt het antwoord in stukken en elk stuk komt direct
// bij onText (roadmap 74). Zonder onText wacht het op het hele antwoord. Het commandolog toont of er een sleutel meeging,
// nooit de sleutel zelf.
func (p Prompt) CompleteLocalStream(ctx context.Context, log *git.CommandLog, target LocalTarget, excluded []string, onText func(string)) (string, error) {
	command := fmt.Sprintf("local %s @ %s: %s", target.Model, target.Host(), p.Label)

	header := "To: " + target.chatURL() + "\n"
	if target.Key != "" {
		header += "With the key saved for this endpoint\n"
	}

	return p.deliver(ctx, log, excluded, "local", command, header+"\n",
		func(user string) (string, error) { return target.complete(ctx, p.System, user, p.MaxTokens, onText) })
}

// deliver is wat Complete en CompleteLocal delen: de gebruikerstekst bepalen, versturen en loggen.
func (p Prompt) deliver(_ context.Context, log *git.CommandLog, excluded []string, kind, command, header string, send func(user string) (string, error)) (string, error) {
	if !p.remaining(excluded) {
		return "", ErrNothingSelected
	}

	user := p.User(excluded)
	started := time.Now()

	text, err := send(user)

	entry := git.CommandEntry{
		Start:      started,
		Dir:        p.Dir,
		Command:    command,
		DurationMs: time.Since(started).Milliseconds(),
		Kind:       kind,
		Sent:       header + "System prompt:\n" + p.System + "\n\nMessage:\n" + user,
	}
	if err != nil {
		entry.ExitCode = 1
		entry.Output = textutil.Clip(redact.Secrets(err.Error()), 500)
	}
	log.Record(entry)

	return text, err
}

func (p Prompt) send(ctx context.Context, key, user string, extra []option.RequestOption) (string, error) {
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(p.Model),
		MaxTokens: p.MaxTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: p.System}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(user))},
	}

	client := anthropic.NewClient(clientOptions(key, extra)...)
	message := anthropic.BetaMessage{}

	if p.Thinking {
		if withUpdates(p.Model) {
			params.Thinking = anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{}}
			params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortMedium}
		}

		stream := client.Beta.Messages.NewStreaming(ctx, params)
		for stream.Next() {
			if err := message.Accumulate(stream.Current()); err != nil {
				return "", err
			}
		}
		if err := stream.Err(); err != nil {
			return "", err
		}
	} else {
		sent, err := client.Beta.Messages.New(ctx, params)
		if err != nil {
			return "", err
		}
		message = *sent
	}

	switch {
	case message.StopReason == anthropic.BetaStopReasonRefusal:
		return "", problemError{ProblemRefused}
	case p.Structured && message.StopReason == anthropic.BetaStopReasonMaxTokens:
		return "", problemError{ProblemTooLong}
	}

	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}

	return text.String(), nil
}
