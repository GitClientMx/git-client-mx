// Package llm praat met een taalmodel, los van wie het aanbiedt. Een Provider krijgt een Request in neutrale typen
// (berichten, tool-aanroepen, tool-uitkomsten) en geeft een Response terug; New is de factory die bij een soort de
// adapter maakt. De app gebruikt dit voor de assistent en de kleine functies; de terminal-agents starten een eigen CLI.
//
// Wat een aanbieder extra kan (denken, cache, fallback, uitgestelde tools) staat als vlag in het Request. Een adapter die
// zo'n vlag niet kent, laat hem weg; Capabilities zegt vooraf wat hij ondersteunt.
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Kind is de soort aanbieder: welke adapter New maakt.
type Kind string

// De soorten.
const (
	KindAnthropic Kind = "anthropic"
	// KindOpenAI is elk eindpunt dat het OpenAI-formaat spreekt (chat/completions): lokaal, Mistral, Gemini, OpenAI.
	KindOpenAI Kind = "openai-compatible"
)

// ErrUnknownKind betekent dat New deze soort niet kent.
var ErrUnknownKind = errors.New("llm: unknown provider kind")

// Role is wie een bericht schreef.
type Role string

// De rollen.
const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// BlockType is de soort van een stuk van een bericht.
type BlockType string

// De soorten stukken.
const (
	BlockText       BlockType = "text"
	BlockToolUse    BlockType = "tool_use"
	BlockToolResult BlockType = "tool_result"
)

// Block is een stuk van een bericht: tekst, een tool-aanroep van het model, of de uitkomst daarvan.
type Block struct {
	Type BlockType
	// Text is de tekst, of bij BlockToolResult de uitkomst.
	Text string
	// ToolID koppelt een uitkomst aan zijn aanroep.
	ToolID   string
	ToolName string
	// Input is de invoer van een tool-aanroep, als JSON.
	Input   json.RawMessage
	IsError bool
}

// Message is een bericht in het gesprek.
type Message struct {
	Role   Role
	Blocks []Block
	// native is het bericht zoals de aanbieder het gaf. Dezelfde adapter stuurt het ongewijzigd terug, zodat wat niet
	// in Blocks past (denkblokken met handtekening, de zoektool van de server) behouden blijft.
	native any
}

// UserText is een bericht van de gebruiker met één tekst.
func UserText(text string) Message {
	return Message{Role: RoleUser, Blocks: []Block{{Type: BlockText, Text: text}}}
}

// ToolResult is de uitkomst van tool-aanroep id, voor ToolResults.
func ToolResult(id, text string, isError bool) Block {
	return Block{Type: BlockToolResult, ToolID: id, Text: text, IsError: isError}
}

// ToolResults is het bericht met de uitkomsten van de tool-aanroepen van de vorige ronde.
func ToolResults(results ...Block) Message {
	return Message{Role: RoleUser, Blocks: results}
}

// ToolUses zijn de tool-aanroepen in het bericht, in volgorde.
func (m Message) ToolUses() []Block {
	var uses []Block
	for _, block := range m.Blocks {
		if block.Type == BlockToolUse {
			uses = append(uses, block)
		}
	}

	return uses
}

// Text is alle tekst van het bericht, achter elkaar.
func (m Message) Text() string {
	var text strings.Builder
	for _, block := range m.Blocks {
		if block.Type == BlockText {
			text.WriteString(block.Text)
		}
	}

	return text.String()
}

// Builtin is een tool die de aanbieder zelf uitvoert.
type Builtin string

// De ingebouwde tools.
const (
	// BuiltinToolSearch laat het model uitgestelde tools zoeken (Tool.Deferred).
	BuiltinToolSearch Builtin = "tool_search"
)

// Tool is een tool die het model mag aanroepen.
type Tool struct {
	// Builtin is gezet bij een tool van de aanbieder; de rest is dan leeg.
	Builtin     Builtin
	Name        string
	Description string
	// Properties en Required vormen het JSON-schema van de invoer (een object).
	Properties map[string]any
	Required   []string
	// Deferred: de definitie laadt pas als het model hem zoekt (met BuiltinToolSearch).
	Deferred bool
	// Eager: de invoer streamt mee zonder dat de aanbieder hem eerst controleert; de aanroeper controleert hem zelf.
	Eager bool
}

// Effort is hoeveel moeite het model doet; leeg is de standaard van het model.
type Effort string

// De niveaus.
const (
	EffortLow    Effort = "low"
	EffortMedium Effort = "medium"
	EffortHigh   Effort = "high"
)

// Thinking zegt of en hoe het model denkt voor het antwoordt.
type Thinking int

// De manieren van denken.
const (
	ThinkingOff Thinking = iota
	// ThinkingAdaptive: het model bepaalt zelf hoeveel.
	ThinkingAdaptive
	// ThinkingUpdates: als ThinkingAdaptive, en elk denkblok is een korte voortgangsmelding (Handler.Progress).
	ThinkingUpdates
)

// Request is één aanroep van het model.
type Request struct {
	Model     string
	System    string
	Messages  []Message
	Tools     []Tool
	MaxTokens int64
	Effort    Effort
	Thinking  Thinking
	// Cache: wat voor het laatste bericht staat, mag uit de cache van de aanbieder komen.
	Cache bool
	// Fallback: bij een weigering mag de aanbieder een ander model laten antwoorden.
	Fallback bool
	// Stream: het antwoord komt in stukken (naar de Handler). Zonder Stream wacht Send op het hele antwoord.
	Stream bool
}

// StopReason is waarom het model stopte.
type StopReason string

// De redenen.
const (
	StopEnd       StopReason = "end"
	StopToolUse   StopReason = "tool_use"
	StopMaxTokens StopReason = "max_tokens"
	StopRefusal   StopReason = "refusal"
	StopOther     StopReason = "other"
)

// Usage is wat een aanroep las en schreef, in tokens.
type Usage struct {
	// Input is gelezen zonder cache, CacheWrite ging de cache in, CacheRead kwam eruit.
	Input, CacheWrite, CacheRead, Output int64
}

// Response is het antwoord van het model.
type Response struct {
	Message Message
	Stop    StopReason
	Usage   Usage
}

// Handler krijgt de stukken van een antwoord dat streamt; een nil-functie slaat ze over.
type Handler struct {
	// Text is een stuk tekst van het antwoord.
	Text func(text string)
	// Progress is een korte voortgangsmelding (bij ThinkingUpdates), heel.
	Progress func(text string)
}

// Capabilities zegt wat een adapter met een Request kan.
type Capabilities struct {
	Thinking   bool
	Updates    bool
	Cache      bool
	Fallback   bool
	ToolSearch bool
}

// Provider is een aanbieder van een taalmodel.
type Provider interface {
	// Send doet één aanroep. De fout van de aanbieder komt ongewijzigd terug, zodat de aanroeper hem kan indelen.
	Send(ctx context.Context, request Request, handler Handler) (Response, error)
	// Capabilities zegt wat deze aanbieder ondersteunt.
	Capabilities() Capabilities
}

// Config is wat New nodig heeft.
type Config struct {
	// Key is de API-sleutel; bij KindOpenAI mag hij leeg zijn (een lokaal eindpunt), dan gaat er geen Authorization-kop mee.
	Key string
	// BaseURL is bij KindOpenAI het adres waar /chat/completions aan hangt, zoals https://api.mistral.ai/v1.
	BaseURL string
	// Timeout is bij KindOpenAI de tijd voor een aanroep; nul is de standaard.
	Timeout time.Duration
	// OpenAI zegt bij KindOpenAI dat het eindpunt OpenAI zelf is, niet een ander met hetzelfde formaat. Dan heet de grens
	// max_completion_tokens (OpenAI weigert max_tokens bij zijn redenerende modellen) en vraagt een stream om het
	// tokengebruik (stream_options), dat OpenAI anders weglaat. Mistral, Gemini en lokale servers krijgen de gewone vorm.
	OpenAI bool
	// Anthropic zijn extra opties voor de client van Anthropic, achter de vaste; de tests zetten daar een eigen adres in.
	Anthropic []option.RequestOption
}

// New maakt de adapter voor kind.
func New(kind Kind, config Config) (Provider, error) {
	switch kind {
	case KindAnthropic:
		return newAnthropic(config), nil
	case KindOpenAI:
		return newOpenAI(config), nil
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, kind)
	}
}
