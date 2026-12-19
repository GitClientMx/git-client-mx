package llm

import (
	"context"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// AnthropicBase is het enige adres waar de Anthropic-adapter heen gaat.
const AnthropicBase = "https://api.anthropic.com/"

// AnthropicOptions zijn de opties van een client van Anthropic: alleen key en AnthropicBase. Zonder de standaarden van de
// SDK, die ANTHROPIC_BASE_URL, ANTHROPIC_AUTH_TOKEN en de profielen van `ant auth login` lezen: dan zou een
// omgevingsvariabele de repository en de sleutel naar een ander adres sturen. extra komt erachter.
func AnthropicOptions(key string, extra []option.RequestOption) []option.RequestOption {
	return append([]option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithBaseURL(AnthropicBase), option.WithAPIKey(key)}, extra...)
}

type anthropicProvider struct {
	client anthropic.Client
}

func newAnthropic(config Config) *anthropicProvider {
	return &anthropicProvider{client: anthropic.NewClient(AnthropicOptions(config.Key, config.Anthropic)...)}
}

func (p *anthropicProvider) Capabilities() Capabilities {
	return Capabilities{Thinking: true, Updates: true, Cache: true, Fallback: true, ToolSearch: true}
}

func (p *anthropicProvider) Send(ctx context.Context, request Request, handler Handler) (Response, error) {
	params := anthropicParams(request)
	message := anthropic.BetaMessage{}

	if request.Stream {
		stream := p.client.Beta.Messages.NewStreaming(ctx, params)
		for stream.Next() {
			event := stream.Current()
			if err := message.Accumulate(event); err != nil {
				return Response{}, err
			}
			handleAnthropicEvent(event, &message, handler)
		}
		if err := stream.Err(); err != nil {
			return Response{}, err
		}
	} else {
		sent, err := p.client.Beta.Messages.New(ctx, params)
		if err != nil {
			return Response{}, err
		}
		message = *sent
	}

	return anthropicResponse(message), nil
}

// handleAnthropicEvent geeft tekst en voortgang door. Met display "updates" is elk denkblok met tekst een korte
// voortgangsmelding; pas aan het eind van het blok is hij heel.
func handleAnthropicEvent(event anthropic.BetaRawMessageStreamEventUnion, message *anthropic.BetaMessage, handler Handler) {
	switch event := event.AsAny().(type) {
	case anthropic.BetaRawContentBlockDeltaEvent:
		part, ok := event.Delta.AsAny().(anthropic.BetaTextDelta)
		if ok && part.Text != "" && handler.Text != nil {
			handler.Text(part.Text)
		}
	case anthropic.BetaRawContentBlockStopEvent:
		if handler.Progress == nil {
			return
		}
		if i := int(event.Index); i < len(message.Content) && message.Content[i].Type == "thinking" {
			if text := strings.TrimSpace(message.Content[i].Thinking); text != "" {
				handler.Progress(text)
			}
		}
	}
}

func anthropicParams(request Request) anthropic.BetaMessageNewParams {
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(request.Model),
		MaxTokens: request.MaxTokens,
		Tools:     anthropicTools(request.Tools),
		Messages:  anthropicMessages(request.Messages),
	}
	if request.System != "" {
		params.System = []anthropic.BetaTextBlockParam{{Text: request.System}}
	}
	if request.Cache {
		params.CacheControl = anthropic.NewBetaCacheControlEphemeralParam()
	}
	if request.Effort != "" {
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffort(request.Effort)}
	}

	switch request.Thinking {
	case ThinkingAdaptive:
		params.Thinking = anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{}}
	case ThinkingUpdates:
		params.Thinking = anthropic.BetaThinkingConfigParamUnion{
			OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{Display: anthropic.BetaThinkingConfigAdaptiveDisplayUpdates},
		}
		params.Betas = append(params.Betas, anthropic.AnthropicBetaThinkingDisplayUpdates2026_08_18)
	case ThinkingOff:
	}

	if request.Fallback {
		params.Betas = append(params.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}

	return params
}

func anthropicTools(tools []Tool) []anthropic.BetaToolUnionParam {
	if len(tools) == 0 {
		return nil
	}

	list := make([]anthropic.BetaToolUnionParam, 0, len(tools))
	for _, tool := range tools {
		if tool.Builtin == BuiltinToolSearch {
			list = append(list, anthropic.BetaToolUnionParam{OfToolSearchToolBm25_20251119: &anthropic.BetaToolSearchToolBm25_20251119Param{
				Type: anthropic.BetaToolSearchToolBm25_20251119TypeToolSearchToolBm25_20251119,
			}})

			continue
		}

		param := &anthropic.BetaToolParam{
			Name:        tool.Name,
			Description: anthropic.String(tool.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{Properties: tool.Properties, Required: tool.Required},
		}
		if tool.Deferred {
			param.DeferLoading = anthropic.Bool(true)
		}
		if tool.Eager {
			param.EagerInputStreaming = anthropic.Bool(true)
		}
		list = append(list, anthropic.BetaToolUnionParam{OfTool: param})
	}

	return list
}

func anthropicMessages(messages []Message) []anthropic.BetaMessageParam {
	params := make([]anthropic.BetaMessageParam, 0, len(messages))
	for _, message := range messages {
		params = append(params, anthropicMessage(message))
	}

	return params
}

func anthropicMessage(message Message) anthropic.BetaMessageParam {
	if native, ok := message.native.(anthropic.BetaMessageParam); ok {
		return native
	}

	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(message.Blocks))
	for _, block := range message.Blocks {
		switch block.Type {
		case BlockText:
			blocks = append(blocks, anthropic.NewBetaTextBlock(block.Text))
		case BlockToolUse:
			blocks = append(blocks, anthropic.NewBetaToolUseBlock(block.ToolID, block.Input, block.ToolName))
		case BlockToolResult:
			blocks = append(blocks, anthropic.NewBetaToolResultBlock(block.ToolID, block.Text, block.IsError))
		}
	}

	if message.Role == RoleAssistant {
		return anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}}
	}

	return anthropic.NewBetaUserMessage(blocks...)
}

// anthropicResponse zet het antwoord om. Het bericht houdt zijn eigen vorm (met de denkblokken), want de API controleert
// die als het terugkomt in de geschiedenis.
func anthropicResponse(message anthropic.BetaMessage) Response {
	out := Message{Role: RoleAssistant, native: message.ToParam()}
	for _, block := range message.Content {
		switch block.Type {
		case "text":
			out.Blocks = append(out.Blocks, Block{Type: BlockText, Text: block.Text})
		case "tool_use":
			// Input is wat Accumulate uit de stukjes JSON samenstelde.
			out.Blocks = append(out.Blocks, Block{Type: BlockToolUse, ToolID: block.ID, ToolName: block.Name, Input: block.Input})
		}
	}

	return Response{
		Message: out,
		Stop:    anthropicStop(message.StopReason),
		Usage: Usage{
			Input:      message.Usage.InputTokens,
			CacheWrite: message.Usage.CacheCreationInputTokens,
			CacheRead:  message.Usage.CacheReadInputTokens,
			Output:     message.Usage.OutputTokens,
		},
	}
}

func anthropicStop(reason anthropic.BetaStopReason) StopReason {
	switch reason {
	case anthropic.BetaStopReasonEndTurn:
		return StopEnd
	case anthropic.BetaStopReasonToolUse:
		return StopToolUse
	case anthropic.BetaStopReasonMaxTokens:
		return StopMaxTokens
	case anthropic.BetaStopReasonRefusal:
		return StopRefusal
	default:
		return StopOther
	}
}
