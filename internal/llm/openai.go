package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// De OpenAI-compatibele adapter: POST {BaseURL}/chat/completions, zoals Ollama, llama.cpp-server, LM Studio, Mistral,
// Gemini (via zijn OpenAI-eindpunt) en OpenAI zelf. Hij volgt geen redirect en gebruikt geen proxy: de tekst gaat alleen
// naar het eindpunt zelf. De sleutel gaat als Authorization-kop mee als hij er is, en staat nooit in een fout.

const (
	// openAITimeout: een klein model op een laptop mag lang doen over een antwoord.
	openAITimeout = 120 * time.Second
	// maxOpenAIResponse bytes van het antwoord worden gelezen.
	maxOpenAIResponse = 1 << 20
	// chatPath hangt aan BaseURL.
	chatPath = "/chat/completions"
)

// Soorten fouten van een OpenAI-compatibel eindpunt, in EndpointError.Kind.
const (
	EndpointUnreachable = "unreachable"
	EndpointTimeout     = "timeout"
	EndpointRedirect    = "redirect"
	EndpointStatus      = "status"
	EndpointInvalid     = "invalid"
	// EndpointBilling: de sleutel is goed, maar het account heeft geen tegoed. OpenAI zegt dat met 429 en insufficient_quota,
	// niet met 402 zoals Mistral; zonder deze soort leek het een gewone fout met een stuk JSON erin.
	EndpointBilling = "billing"
)

// EndpointError is een fout van een OpenAI-compatibel eindpunt. Status is de HTTP-status bij EndpointStatus.
type EndpointError struct {
	Kind   string
	Detail string
	Status int
}

func (e EndpointError) Error() string {
	return "endpoint: " + e.Kind + ": " + e.Detail
}

// thinkBlock is wat een redenerend model om zijn denken zet; het hoort niet bij het antwoord.
var thinkBlock = regexp.MustCompile(`(?s)<think>.*?</think>`)

type openAIProvider struct {
	base    string
	key     string
	timeout time.Duration
	// openAI: het eindpunt is OpenAI zelf en krijgt de Responses API (zie Config.OpenAI).
	openAI bool
}

func newOpenAI(config Config) *openAIProvider {
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = openAITimeout
	}

	return &openAIProvider{base: strings.TrimRight(config.BaseURL, "/"), key: config.Key, timeout: timeout, openAI: config.OpenAI}
}

// Capabilities: het formaat kent geen denken met handtekening, cache-markering, fallback of uitgestelde tools.
func (p *openAIProvider) Capabilities() Capabilities {
	return Capabilities{}
}

// ChatURL is het adres van een aanroep op base.
func ChatURL(base string) string {
	return strings.TrimRight(base, "/") + chatPath
}

// --- Het formaat op de lijn ---

type openAIFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
}

type openAITool struct {
	Type     string         `json:"type"`
	Function openAIFunction `json:"function"`
}

type openAICallFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type openAICall struct {
	// Index staat alleen in een gestreamd stuk: welke aanroep het aanvult.
	Index    *int               `json:"index,omitempty"`
	ID       string             `json:"id,omitempty"`
	Type     string             `json:"type,omitempty"`
	Function openAICallFunction `json:"function"`
}

type openAIMessage struct {
	Role string `json:"role"`
	// Content is een string, of null bij een assistent-bericht met alleen tool-aanroepen.
	Content    *string      `json:"content"`
	ToolCalls  []openAICall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
}

type openAIRequest struct {
	Model           string          `json:"model"`
	Messages        []openAIMessage `json:"messages"`
	Tools           []openAITool    `json:"tools,omitempty"`
	MaxTokens       int64           `json:"max_tokens,omitempty"`
	ReasoningEffort string          `json:"reasoning_effort,omitempty"`
	Stream          bool            `json:"stream"`
}

type openAIUsage struct {
	PromptTokens        int64 `json:"prompt_tokens"`
	CompletionTokens    int64 `json:"completion_tokens"`
	PromptTokensDetails struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

// openAIReply is een bericht of een gestreamd stuk in een antwoord. Content is meestal een string, maar een redenerend model
// van Mistral geeft een lijst stukken: {"type":"thinking",...} en {"type":"text","text":...}.
type openAIReply struct {
	Content   openAIContent `json:"content"`
	ToolCalls []openAICall  `json:"tool_calls,omitempty"`
}

// openAIContent is de tekst van een antwoord; Thinking is wat een redenerend model als denkstuk gaf en komt nooit in het
// antwoord.
type openAIContent struct {
	Text     string
	Thinking string
}

// UnmarshalJSON leest null, een string, of een lijst stukken met type text of thinking (de denktekst als string of als
// lijst {"type":"text","text":...}). Een onbekend soort stuk telt niet mee.
func (c *openAIContent) UnmarshalJSON(data []byte) error {
	var text *string
	if err := json.Unmarshal(data, &text); err == nil {
		if text != nil {
			c.Text = *text
		}

		return nil
	}

	var chunks []struct {
		Type     string          `json:"type"`
		Text     string          `json:"text"`
		Thinking json.RawMessage `json:"thinking"`
	}
	if err := json.Unmarshal(data, &chunks); err != nil {
		return err
	}

	var visible, thinking strings.Builder
	for _, chunk := range chunks {
		switch chunk.Type {
		case "text":
			visible.WriteString(chunk.Text)
		case "thinking":
			thinking.WriteString(thinkingText(chunk.Thinking))
		}
	}
	c.Text, c.Thinking = visible.String(), thinking.String()

	return nil
}

// thinkingText is de tekst van een denkstuk: een string, of een lijst stukken met tekst.
func thinkingText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}

	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}

	var b strings.Builder
	for _, part := range parts {
		b.WriteString(part.Text)
	}

	return b.String()
}

type openAIResponse struct {
	Choices []struct {
		Message      openAIReply `json:"message"`
		Delta        openAIReply `json:"delta"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Usage *openAIUsage `json:"usage"`
}

func text(s string) *string { return &s }

func openAIMessages(system string, messages []Message) []openAIMessage {
	out := make([]openAIMessage, 0, len(messages)+1)
	if system != "" {
		out = append(out, openAIMessage{Role: "system", Content: text(system)})
	}

	for _, message := range messages {
		var (
			texts []string
			calls []openAICall
		)
		for _, block := range message.Blocks {
			switch block.Type {
			case BlockText:
				texts = append(texts, block.Text)
			case BlockToolUse:
				arguments := string(block.Input)
				if arguments == "" {
					arguments = "{}"
				}
				calls = append(calls, openAICall{ID: block.ToolID, Type: "function", Function: openAICallFunction{Name: block.ToolName, Arguments: arguments}})
			case BlockToolResult:
				// Het formaat kent geen is_error: de uitkomst zegt het zelf.
				content := block.Text
				if block.IsError {
					content = "Error: " + content
				}
				out = append(out, openAIMessage{Role: "tool", ToolCallID: block.ToolID, Content: text(content)})
			}
		}

		if len(texts) == 0 && len(calls) == 0 {
			continue
		}

		converted := openAIMessage{Role: string(message.Role), ToolCalls: calls}
		if len(texts) > 0 {
			converted.Content = text(strings.Join(texts, ""))
		}
		out = append(out, converted)
	}

	return out
}

func openAITools(tools []Tool) []openAITool {
	var out []openAITool
	for _, tool := range tools {
		// Een ingebouwde tool van een andere aanbieder bestaat hier niet; uitgestelde tools laden gewoon.
		if tool.Builtin != "" {
			continue
		}

		properties := tool.Properties
		if properties == nil {
			properties = map[string]any{}
		}
		parameters := map[string]any{"type": "object", "properties": properties}
		if len(tool.Required) > 0 {
			parameters["required"] = tool.Required
		}
		out = append(out, openAITool{Type: "function", Function: openAIFunction{Name: tool.Name, Description: tool.Description, Parameters: parameters}})
	}

	return out
}

func openAIStop(reason string) StopReason {
	switch reason {
	case "stop", "":
		return StopEnd
	case "tool_calls", "function_call":
		return StopToolUse
	case "length":
		return StopMaxTokens
	case "content_filter":
		return StopRefusal
	default:
		return StopOther
	}
}

// --- De aanroep ---

func (p *openAIProvider) Send(ctx context.Context, request Request, handler Handler) (Response, error) {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	// OpenAI zelf krijgt de Responses API: zijn nieuwste modellen gebruiken tools alleen daar, en alleen daar gaat het
	// denkwerk mee naar de volgende ronde.
	if p.openAI {
		return p.sendResponses(ctx, request, handler)
	}

	wire := openAIRequest{
		Model:           request.Model,
		Messages:        openAIMessages(request.System, request.Messages),
		Tools:           openAITools(request.Tools),
		MaxTokens:       request.MaxTokens,
		ReasoningEffort: string(request.Effort),
		Stream:          request.Stream,
	}
	httpResponse, err := p.post(ctx, ChatURL(p.base), wire)
	if err != nil {
		return Response{}, err
	}
	defer httpResponse.Body.Close()

	streamed := request.Stream && strings.HasPrefix(httpResponse.Header.Get("Content-Type"), "text/event-stream")

	var response Response
	if streamed {
		response, err = readOpenAIStream(httpResponse.Body, handler)
	} else {
		response, err = readOpenAICompletion(httpResponse.Body)
	}
	if err != nil {
		var endpoint EndpointError
		if errors.As(err, &endpoint) {
			return Response{}, p.failure(ctx, endpoint)
		}

		return Response{}, p.failure(ctx, EndpointError{Kind: EndpointInvalid, Detail: p.scrub(err.Error())})
	}

	if response.Message.Text() == "" && len(response.Message.ToolUses()) == 0 {
		return Response{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer has no text"}
	}

	// Een eindpunt dat niet streamt terwijl erom gevraagd is, geeft het antwoord in één keer: dan komt het ook zo.
	if request.Stream && !streamed && handler.Text != nil {
		if shown := response.Message.Text(); shown != "" {
			handler.Text(shown)
		}
	}

	return response, nil
}

// post stuurt wire als JSON naar url, met de sleutel, zonder proxy of redirect. Een antwoord dat geen 200 is, wordt een
// EndpointError met de melding van het eindpunt (zonder sleutel); bij een goed antwoord sluit de aanroeper de body.
func (p *openAIProvider) post(ctx context.Context, url string, wire any) (*http.Response, error) {
	body, err := json.Marshal(wire)
	if err != nil {
		return nil, EndpointError{Kind: EndpointInvalid, Detail: err.Error()}
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, EndpointError{Kind: EndpointUnreachable, Detail: p.scrub(err.Error())}
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if p.key != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+p.key)
	}

	httpResponse, err := directClient().Do(httpRequest)
	if err != nil {
		return nil, p.failure(ctx, EndpointError{Kind: EndpointUnreachable, Detail: p.scrub(err.Error())})
	}

	switch {
	case httpResponse.StatusCode >= 300 && httpResponse.StatusCode < 400:
		httpResponse.Body.Close()

		return nil, EndpointError{
			Kind:   EndpointRedirect,
			Detail: fmt.Sprintf("the endpoint answered with a redirect (%d); redirects are not followed", httpResponse.StatusCode),
			Status: httpResponse.StatusCode,
		}
	case httpResponse.StatusCode != http.StatusOK:
		defer httpResponse.Body.Close()

		kind, detail := EndpointStatus, fmt.Sprintf("%d", httpResponse.StatusCode)
		// Een half gelezen antwoord is genoeg voor de melding; lukt lezen niet, dan blijft het bij de status.
		if raw, err := io.ReadAll(io.LimitReader(httpResponse.Body, maxOpenAIResponse)); err == nil {
			text, billing := statusText(raw)
			detail += " " + textutil.Clip(p.scrub(text), 200)
			if billing {
				kind = EndpointBilling
			}
		}

		return nil, EndpointError{Kind: kind, Detail: strings.TrimSpace(detail), Status: httpResponse.StatusCode}
	}

	return httpResponse, nil
}

// failure is de fout bij een afgebroken aanroep: gestopt door de aanroeper, te laat, of fallback.
func (p *openAIProvider) failure(ctx context.Context, fallback EndpointError) error {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return context.Canceled
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return EndpointError{Kind: EndpointTimeout, Detail: "no answer within " + p.timeout.Round(time.Second).String()}
	default:
		return fallback
	}
}

// scrub haalt wachtwoorden, tokens en de sleutel van het eindpunt uit een tekst die de gebruiker te zien krijgt.
func (p *openAIProvider) scrub(s string) string {
	s = redact.Secrets(s)
	if p.key != "" {
		s = strings.ReplaceAll(s, p.key, redact.Marker)
	}

	return s
}

// statusText is de tekst van een foutantwoord: de melding uit {"error": {"message": …}} als het antwoord die vorm heeft,
// anders het antwoord zelf. billing zegt of het om een leeg tegoed gaat (insufficient_quota of credit_balance_exhausted).
func statusText(raw []byte) (string, bool) {
	var body struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &body) != nil || body.Error.Message == "" {
		return strings.TrimSpace(string(raw)), false
	}

	billing := body.Error.Type == "insufficient_quota" || body.Error.Code == "insufficient_quota" || body.Error.Code == "credit_balance_exhausted"

	return strings.TrimSpace(body.Error.Message), billing
}

// answer maakt van tekst en tool-aanroepen het bericht van het model, zonder wat tussen <think>-tags staat.
func answer(content string, calls []openAICall, reason string, usage *openAIUsage) Response {
	message := Message{Role: RoleAssistant}
	if shown := strings.TrimSpace(thinkBlock.ReplaceAllString(content, "")); shown != "" {
		message.Blocks = append(message.Blocks, Block{Type: BlockText, Text: shown})
	}
	for _, call := range calls {
		input := json.RawMessage(call.Function.Arguments)
		if !json.Valid(input) {
			// Afgekapte of kapotte invoer: als tekst doorgeven, zodat de aanroeper hem weigert in plaats van uitvoert.
			encoded, _ := json.Marshal(call.Function.Arguments)
			input = encoded
		}
		message.Blocks = append(message.Blocks, Block{Type: BlockToolUse, ToolID: call.ID, ToolName: call.Function.Name, Input: input})
	}

	stop := openAIStop(reason)
	// Niet elk OpenAI-compatibel eindpunt zegt "tool_calls": sommige geven "stop" of niets terwijl het antwoord tool-aanroepen
	// heeft. Die gelden dan als klaar, worden niet uitgevoerd, en de volgende vraag weigert de API om de aanroep zonder antwoord.
	if stop == StopEnd && len(calls) > 0 {
		stop = StopToolUse
	}

	response := Response{Message: message, Stop: stop}
	if usage != nil {
		cached := usage.PromptTokensDetails.CachedTokens
		response.Usage = Usage{Input: usage.PromptTokens - cached, CacheRead: cached, Output: usage.CompletionTokens}
	}

	return response
}

// readOpenAICompletion leest een antwoord dat niet gestreamd is.
func readOpenAICompletion(body io.Reader) (Response, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxOpenAIResponse))
	if err != nil {
		return Response{}, err
	}

	var parsed openAIResponse
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return Response{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is not an OpenAI chat completion"}
	}

	choice := parsed.Choices[0]

	return answer(choice.Message.Content.Text, choice.Message.ToolCalls, choice.FinishReason, parsed.Usage), nil
}

// readOpenAIStream leest een gestreamd antwoord (regels "data: {...}", afgesloten met "data: [DONE]"). Tekst gaat, zonder
// wat tussen <think>-tags staat, direct naar handler.Text; de stukken van een tool-aanroep worden per index samengevoegd.
func readOpenAIStream(body io.Reader, handler Handler) (Response, error) {
	var (
		whole  strings.Builder
		filter thinkFilter
		read   int
		reason string
		usage  *openAIUsage
	)
	calls := map[int]*openAICall{}

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxOpenAIResponse)

	for scanner.Scan() {
		data, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "data:")
		if !ok {
			continue
		}

		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}

		var chunk openAIResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return Response{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is not an OpenAI chat completion stream"}
		}
		if chunk.Usage != nil {
			usage = chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			// Het laatste stuk met alleen het gebruik heeft geen keuzes; een ander stuk zonder keuzes is kapot.
			if chunk.Usage != nil {
				continue
			}

			return Response{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is not an OpenAI chat completion stream"}
		}

		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			reason = choice.FinishReason
		}

		for i, call := range choice.Delta.ToolCalls {
			index := i
			if call.Index != nil {
				index = *call.Index
			}
			acc, ok := calls[index]
			if !ok {
				acc = &openAICall{}
				calls[index] = acc
			}
			if call.ID != "" {
				acc.ID = call.ID
			}
			if call.Function.Name != "" {
				acc.Function.Name = call.Function.Name
			}
			acc.Function.Arguments += call.Function.Arguments
			read += len(call.Function.Arguments)
		}

		part := choice.Delta.Content.Text
		read += len(part) + len(choice.Delta.Content.Thinking)
		if read > maxOpenAIResponse {
			return Response{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is too long"}
		}
		if part == "" {
			continue
		}

		whole.WriteString(part)
		if shown := filter.feed(part); shown != "" && handler.Text != nil {
			handler.Text(shown)
		}
	}

	if err := scanner.Err(); err != nil {
		return Response{}, err
	}

	if shown := filter.flush(); shown != "" && handler.Text != nil {
		handler.Text(shown)
	}

	indexes := make([]int, 0, len(calls))
	for index := range calls {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	ordered := make([]openAICall, 0, len(indexes))
	for _, index := range indexes {
		ordered = append(ordered, *calls[index])
	}

	return answer(whole.String(), ordered, reason, usage), nil
}

// thinkFilter houdt wat tussen <think> en </think> staat uit de stukken die tijdens het streamen getoond worden. Een tag
// kan over twee stukken verdeeld zijn; het begin ervan wacht tot het volgende stuk.
type thinkFilter struct {
	inside  bool
	pending string
}

// feed neemt een stuk antwoord en geeft wat daarvan getoond mag worden.
func (f *thinkFilter) feed(chunk string) string {
	rest := f.pending + chunk
	f.pending = ""

	var shown strings.Builder

	for rest != "" {
		tag := "<think>"
		if f.inside {
			tag = "</think>"
		}

		if index := strings.Index(rest, tag); index >= 0 {
			if !f.inside {
				shown.WriteString(rest[:index])
			}
			rest = rest[index+len(tag):]
			f.inside = !f.inside

			continue
		}

		// Het langste einde dat het begin van de tag kan zijn, wacht op het volgende stuk.
		hold := 0
		for n := min(len(tag)-1, len(rest)); n > 0; n-- {
			if strings.HasSuffix(rest, tag[:n]) {
				hold = n

				break
			}
		}

		if !f.inside {
			shown.WriteString(rest[:len(rest)-hold])
		}
		f.pending = rest[len(rest)-hold:]

		break
	}

	return shown.String()
}

// flush geeft wat nog wachtte, aan het eind van het antwoord.
func (f *thinkFilter) flush() string {
	pending := f.pending
	f.pending = ""

	if f.inside {
		return ""
	}

	return pending
}

// directClient volgt geen redirect en gebruikt geen proxy: de tekst gaat alleen naar het eindpunt zelf.
func directClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil

	return &http.Client{
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// notChat zijn stukken van modelnamen die geen chatmodel zijn (embeddings, spraak, beeld, moderatie, OCR).
var notChat = []string{"embed", "tts", "whisper", "dall-e", "moderation", "image", "audio", "transcribe", "realtime", "ocr", "imagen", "veo"}

// ListModels vraagt de chatmodellen van een OpenAI-compatibel eindpunt op (GET {BaseURL}/models). Dat kost niets en is
// ook de controle van de sleutel: een verkeerde sleutel geeft EndpointError met Status 401 of 403.
func ListModels(ctx context.Context, config Config) ([]string, error) {
	provider := newOpenAI(config)

	ctx, cancel := context.WithTimeout(ctx, provider.timeout)
	defer cancel()

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(provider.base, "/")+"/models", nil)
	if err != nil {
		return nil, EndpointError{Kind: EndpointUnreachable, Detail: provider.scrub(err.Error())}
	}
	if provider.key != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+provider.key)
	}

	httpResponse, err := directClient().Do(httpRequest)
	if err != nil {
		return nil, provider.failure(ctx, EndpointError{Kind: EndpointUnreachable, Detail: provider.scrub(err.Error())})
	}
	defer httpResponse.Body.Close()

	if httpResponse.StatusCode != http.StatusOK {
		return nil, EndpointError{Kind: EndpointStatus, Detail: fmt.Sprintf("%d", httpResponse.StatusCode), Status: httpResponse.StatusCode}
	}

	raw, err := io.ReadAll(io.LimitReader(httpResponse.Body, maxOpenAIResponse))
	if err != nil {
		return nil, provider.failure(ctx, EndpointError{Kind: EndpointInvalid, Detail: provider.scrub(err.Error())})
	}

	var parsed struct {
		Data []struct {
			ID           string `json:"id"`
			Capabilities *struct {
				CompletionChat *bool `json:"completion_chat"`
			} `json:"capabilities"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, EndpointError{Kind: EndpointInvalid, Detail: "the answer is not a list of models"}
	}

	var models []string
	for _, model := range parsed.Data {
		// Mistral zegt het zelf; bij de anderen valt af wat aan de naam als iets anders te herkennen is.
		if model.Capabilities != nil && model.Capabilities.CompletionChat != nil && !*model.Capabilities.CompletionChat {
			continue
		}
		name := strings.ToLower(model.ID)
		if model.ID == "" || slices.ContainsFunc(notChat, func(part string) bool { return strings.Contains(name, part) }) {
			continue
		}
		models = append(models, model.ID)
	}
	sort.Strings(models)

	return slices.Compact(models), nil
}
