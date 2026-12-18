package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Bevestigen in de client (elicitation): staat een client in settings.MCP.AskInClient en zei hij dat hij een formulier kan tonen, dan legt
// het endpoint een actie aan de gebruiker voor in die client, in plaats van in de app. Zo kan de gebruiker antwoorden waar hij is, ook als
// hij niet achter deze computer zit (Claude Code via Remote Control).
//
// Twee manieren, naar de versie van het protocol:
//   - 2025-06-18 tot 2025-11-25 (een sessie na initialize): het antwoord op tools/call wordt een SSE-stroom; daarop gaat een verzoek
//     elicitation/create, en de client stuurt zijn antwoord in een eigen POST (sessionAsker, legacy_elicit.go).
//   - 2026-07-28 (zonder sessie): tools/call antwoordt met resultType input_required, de vraag en een requestState; de client roept de tool
//     opnieuw aan met het antwoord (inputAsker, modern.go). De tool wacht intussen in het geheugen van het endpoint.
//
// Besluiten:
//   - Dezelfde tekst als de vraag in de app (titel, repository, details, onomkeerbaar), en een leeg formulier: accepteren is ja, weigeren
//     of annuleren is nee. Geen vinkje dat ook nog aan moet: de knop van de client is de bevestiging.
//   - Kan de client het toch niet (de stroom gaat niet open, of hij antwoordt met een fout), dan vraagt de app het, zoals altijd.
//   - Een client krijgt langer de tijd dan de app (askTimeout): wie onderweg antwoordt, heeft vaak even nodig, en Claude vraagt servers om
//     een antwoord minstens vier minuten aan te nemen.

const (
	// askKey is de sleutel van de vraag in inputRequests (2026-07-28).
	askKey = "confirm"
	// maxAskMessage: zo lang mag de tekst van de vraag zijn; Claude vraagt om minder dan 4000 tekens.
	maxAskMessage = 3500
)

// Antwoorden op een elicitation.
const (
	actionAccept  = "accept"
	actionDecline = "decline"
	actionCancel  = "cancel"
)

// errCannotAsk: de vraag kon niet in de client; de app vraagt het dan zelf.
var errCannotAsk = errors.New("the client cannot ask the user")

// asker legt de gebruiker een vraag voor in de client en wacht op het antwoord: accept, decline of cancel.
type asker interface {
	ask(ctx context.Context, message string) (string, error)
}

type askerKey struct{}

// withAsker geeft ctx met de manier om in de client te vragen.
func withAsker(ctx context.Context, a asker) context.Context {
	return context.WithValue(ctx, askerKey{}, a)
}

// askerOf is de manier om in de client te vragen, of nil als de client dat niet kan.
func askerOf(ctx context.Context) asker {
	a, _ := ctx.Value(askerKey{}).(asker)

	return a
}

// canElicit zegt of capabilities (van initialize, of clientCapabilities in _meta) een formulier toestaan: "elicitation": {} is alleen
// formulieren, en met sleutels moet "form" erbij zijn.
func canElicit(capabilities json.RawMessage) bool {
	var given struct {
		Elicitation *map[string]json.RawMessage `json:"elicitation"`
	}
	if json.Unmarshal(capabilities, &given) != nil || given.Elicitation == nil {
		return false
	}
	if len(*given.Elicitation) == 0 {
		return true
	}
	_, form := (*given.Elicitation)["form"]

	return form
}

// askParams zijn de params van elicitation/create: de vraag met een leeg formulier.
func askParams(message string) map[string]any {
	return map[string]any{
		"mode":            "form",
		"message":         message,
		"requestedSchema": map[string]any{"type": "object", "properties": map[string]any{}},
	}
}

// askAction leest de action uit het antwoord op een elicitation; een onbekende is cancel, dus nee.
func askAction(raw json.RawMessage) string {
	var answer struct {
		Action string `json:"action"`
	}
	if json.Unmarshal(raw, &answer) != nil {
		return actionCancel
	}
	switch answer.Action {
	case actionAccept, actionDecline:
		return answer.Action
	default:
		return actionCancel
	}
}

// quoteBar gaat voor elke regel van ConfirmRequest.Quote in de vraag in de client.
const quoteBar = "  │ "

// AskMessage is de tekst van de vraag in de client: wat de vraag in de app ook toont. Past dat niet in maxAskMessage, dan is ok
// onwaar: de gebruiker moet alles zien wat er gebeurt, dus de app vraagt het dan (zie errTooLong).
func AskMessage(request ConfirmRequest) (message string, ok bool) {
	var builder strings.Builder

	client := request.Client
	if client == "" {
		client = "A client"
	}
	fmt.Fprintf(&builder, "Git Client MX: %s\n\n%s asks for %s in %s.", request.Title, client, request.Tool, request.Repository)
	if len(request.Details) > 0 {
		builder.WriteString("\n")
		for _, line := range request.Details {
			builder.WriteString("\n" + line)
		}
	}
	// De tekst van de client ingesprongen achter een streep: geen regel ervan lijkt op een regel van de app.
	if request.Quote != "" {
		fmt.Fprintf(&builder, "\n\n%s, as the client wrote it:", request.QuoteLabel)
		for _, line := range strings.Split(request.Quote, "\n") {
			builder.WriteString("\n" + quoteBar + line)
		}
	}
	if request.Outward {
		builder.WriteString("\n\nThis goes to the forge, where others can see it.")
	}
	if request.Danger {
		builder.WriteString("\n\nThis cannot simply be undone.")
	}
	builder.WriteString("\n\nAccept to run it, decline to refuse.")

	text := builder.String()

	return text, len([]rune(text)) <= maxAskMessage
}
