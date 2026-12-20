package llm

// De Responses API van OpenAI zelf (POST /v1/responses). De nieuwste modellen van OpenAI gebruiken tools alleen hier: op
// /chat/completions weigeren ze tools zodra ze redeneren, en redeneren uitzetten mag bij hen niet. Een antwoord is een lijst
// items (tekst, tool-aanroepen, denkwerk). Die gaan ongewijzigd terug in de volgende ronde, zodat het model zijn eigen
// denkwerk houdt; met store false bewaart OpenAI niets en zit dat denkwerk versleuteld in het item.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// responsesPath hangt aan BaseURL.
const responsesPath = "/responses"

// ResponsesURL is het adres van een aanroep van de Responses API op base.
func ResponsesURL(base string) string {
	return strings.TrimRight(base, "/") + responsesPath
}

type responsesTool struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
}

type responsesReasoning struct {
	Effort string `json:"effort"`
}

type responsesRequest struct {
	Model        string              `json:"model"`
	Instructions string              `json:"instructions,omitempty"`
	Input        []json.RawMessage   `json:"input"`
	Tools        []responsesTool     `json:"tools,omitempty"`
	MaxOutput    int64               `json:"max_output_tokens,omitempty"`
	Reasoning    *responsesReasoning `json:"reasoning,omitempty"`
	Stream       bool                `json:"stream"`
	// Store false: OpenAI bewaart het gesprek niet. Het denkwerk komt dan versleuteld mee (Include) en gaat zo terug.
	Store   bool     `json:"store"`
	Include []string `json:"include,omitempty"`
}

// responsesItem is een item van het antwoord: een bericht, een tool-aanroep of denkwerk.
type responsesItem struct {
	Type      string `json:"type"`
	Role      string `json:"role"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Content   []struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Refusal string `json:"refusal"`
	} `json:"content"`
}

type responsesUsage struct {
	InputTokens        int64 `json:"input_tokens"`
	OutputTokens       int64 `json:"output_tokens"`
	InputTokensDetails struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"input_tokens_details"`
}

type responsesProblem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// responsesResponse is het antwoord als geheel. Output blijft ruw: zo gaat elk item ongewijzigd terug.
type responsesResponse struct {
	Status            string            `json:"status"`
	Output            []json.RawMessage `json:"output"`
	Usage             *responsesUsage   `json:"usage"`
	Error             *responsesProblem `json:"error"`
	IncompleteDetails *struct {
		Reason string `json:"reason"`
	} `json:"incomplete_details"`
}

// responsesEvent is een gebeurtenis van een stream: een stuk tekst, het hele antwoord aan het eind, of een fout.
type responsesEvent struct {
	Type     string             `json:"type"`
	Delta    string             `json:"delta"`
	Response *responsesResponse `json:"response"`
	Code     string             `json:"code"`
	Message  string             `json:"message"`
}

// item maakt van v een item van de invoer.
func item(v any) json.RawMessage {
	raw, _ := json.Marshal(v)

	return raw
}

// responsesInput zet de berichten om naar items. Een antwoord van dit eindpunt gaat terug zoals het kwam (met denkwerk);
// de rest wordt opgebouwd uit de Blocks.
func responsesInput(messages []Message) []json.RawMessage {
	var out []json.RawMessage
	for _, message := range messages {
		if native, ok := message.native.([]json.RawMessage); ok {
			out = append(out, native...)

			continue
		}

		var texts []string
		flush := func() {
			if len(texts) > 0 {
				out = append(out, item(map[string]string{"role": string(message.Role), "content": strings.Join(texts, "")}))
				texts = nil
			}
		}
		for _, block := range message.Blocks {
			switch block.Type {
			case BlockText:
				texts = append(texts, block.Text)
			case BlockToolUse:
				flush()
				arguments := string(block.Input)
				if arguments == "" {
					arguments = "{}"
				}
				out = append(out, item(map[string]string{"type": "function_call", "call_id": block.ToolID, "name": block.ToolName, "arguments": arguments}))
			case BlockToolResult:
				flush()
				// Het formaat kent geen is_error: de uitkomst zegt het zelf.
				output := block.Text
				if block.IsError {
					output = "Error: " + output
				}
				out = append(out, item(map[string]string{"type": "function_call_output", "call_id": block.ToolID, "output": output}))
			}
		}
		flush()
	}

	return out
}

func responsesTools(tools []Tool) []responsesTool {
	var out []responsesTool
	for _, tool := range openAITools(tools) {
		out = append(out, responsesTool{Type: "function", Name: tool.Function.Name, Description: tool.Function.Description, Parameters: tool.Function.Parameters})
	}

	return out
}

func (p *openAIProvider) sendResponses(ctx context.Context, request Request, handler Handler) (Response, error) {
	wire := responsesRequest{
		Model:        request.Model,
		Instructions: request.System,
		Input:        responsesInput(request.Messages),
		Tools:        responsesTools(request.Tools),
		MaxOutput:    request.MaxTokens,
		Stream:       request.Stream,
		Include:      []string{"reasoning.encrypted_content"},
	}
	if request.Effort != "" {
		wire.Reasoning = &responsesReasoning{Effort: string(request.Effort)}
	}

	httpResponse, err := p.post(ctx, ResponsesURL(p.base), wire)
	if err != nil {
		return Response{}, err
	}
	defer httpResponse.Body.Close()

	var whole responsesResponse
	streamed := request.Stream && strings.HasPrefix(httpResponse.Header.Get("Content-Type"), "text/event-stream")
	if streamed {
		whole, err = readResponsesStream(httpResponse.Body, handler)
	} else {
		err = json.NewDecoder(io.LimitReader(httpResponse.Body, maxOpenAIResponse)).Decode(&whole)
		if err != nil {
			err = EndpointError{Kind: EndpointInvalid, Detail: "the answer is not an OpenAI response"}
		}
	}
	if err != nil {
		if endpoint, ok := errors.AsType[EndpointError](err); ok {
			return Response{}, p.failure(ctx, endpoint)
		}

		return Response{}, p.failure(ctx, EndpointError{Kind: EndpointInvalid, Detail: p.scrub(err.Error())})
	}

	response, err := responsesAnswer(whole)
	if err != nil {
		return Response{}, err
	}

	// Een eindpunt dat niet streamt terwijl erom gevraagd is, geeft het antwoord in één keer: dan komt het ook zo.
	if request.Stream && !streamed && handler.Text != nil {
		if shown := response.Message.Text(); shown != "" {
			handler.Text(shown)
		}
	}

	return response, nil
}

// readResponsesStream geeft de stukken tekst aan handler en het hele antwoord uit de laatste gebeurtenis. Een stream die
// zonder slotgebeurtenis eindigt, is afgebroken.
func readResponsesStream(body io.Reader, handler Handler) (responsesResponse, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), maxOpenAIResponse)

	read := 0
	for scanner.Scan() {
		data, ok := strings.CutPrefix(strings.TrimSpace(scanner.Text()), "data:")
		if !ok {
			continue
		}

		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}

		read += len(data)
		if read > 4*maxOpenAIResponse {
			return responsesResponse{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is too long"}
		}

		var event responsesEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return responsesResponse{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is not an OpenAI response stream"}
		}

		switch event.Type {
		case "response.output_text.delta":
			if event.Delta != "" && handler.Text != nil {
				handler.Text(event.Delta)
			}
		case "response.completed", "response.incomplete", "response.failed":
			if event.Response == nil {
				return responsesResponse{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is not an OpenAI response stream"}
			}

			return *event.Response, nil
		case "error":
			return responsesResponse{}, EndpointError{Kind: EndpointStatus, Detail: strings.TrimSpace(event.Code + " " + event.Message)}
		}
	}

	if err := scanner.Err(); err != nil {
		return responsesResponse{}, err
	}

	return responsesResponse{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer stopped before it was complete"}
}

// responsesAnswer maakt van het antwoord een bericht. Het bericht houdt de items zelf (native), zodat ze ongewijzigd
// teruggaan.
func responsesAnswer(whole responsesResponse) (Response, error) {
	if whole.Status == "failed" {
		detail := "the response failed"
		if whole.Error != nil {
			detail = strings.TrimSpace(whole.Error.Code + " " + whole.Error.Message)
		}

		return Response{}, EndpointError{Kind: EndpointStatus, Detail: detail}
	}

	message := Message{Role: RoleAssistant, native: whole.Output}
	refused := false
	for _, raw := range whole.Output {
		var it responsesItem
		if err := json.Unmarshal(raw, &it); err != nil {
			return Response{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer is not an OpenAI response"}
		}

		switch it.Type {
		case "message":
			for _, part := range it.Content {
				switch part.Type {
				case "output_text":
					if part.Text != "" {
						message.Blocks = append(message.Blocks, Block{Type: BlockText, Text: part.Text})
					}
				case "refusal":
					refused = true
					message.Blocks = append(message.Blocks, Block{Type: BlockText, Text: part.Refusal})
				}
			}
		case "function_call":
			input := json.RawMessage(it.Arguments)
			if !json.Valid(input) {
				// Afgekapte of kapotte invoer: als tekst doorgeven, zodat de aanroeper hem weigert in plaats van uitvoert.
				encoded, _ := json.Marshal(it.Arguments)
				input = encoded
			}
			message.Blocks = append(message.Blocks, Block{Type: BlockToolUse, ToolID: it.CallID, ToolName: it.Name, Input: input})
		}
	}

	response := Response{Message: message, Stop: responsesStop(whole, refused, len(message.ToolUses()) > 0)}
	if usage := whole.Usage; usage != nil {
		cached := usage.InputTokensDetails.CachedTokens
		response.Usage = Usage{Input: usage.InputTokens - cached, CacheRead: cached, Output: usage.OutputTokens}
	}

	if message.Text() == "" && len(message.ToolUses()) == 0 && response.Stop != StopMaxTokens {
		return Response{}, EndpointError{Kind: EndpointInvalid, Detail: "the answer has no text"}
	}

	return response, nil
}

func responsesStop(whole responsesResponse, refused, calls bool) StopReason {
	if whole.Status == "incomplete" && whole.IncompleteDetails != nil {
		switch whole.IncompleteDetails.Reason {
		case "max_output_tokens":
			return StopMaxTokens
		case "content_filter":
			return StopRefusal
		default:
			return StopOther
		}
	}

	switch {
	case refused:
		return StopRefusal
	case calls:
		return StopToolUse
	default:
		return StopEnd
	}
}
