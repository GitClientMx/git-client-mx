package assistant

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// Het gesprek en de vragen aan de geschiedenis lezen zelf, met git-commando's, in een lus (roadmap 72). Wat Claude straks
// ziet bestaat pas tijdens het gesprek, dus de preview komt per ronde: alleen wat in die ronde nieuw naar Claude gaat, als
// een Prompt met stukken die de gebruiker kan doorstrepen. Wat eerder in het gesprek al verstuurd werd, gaat ongewijzigd
// mee en staat in het commandolog van die ronde.

// leftOut vervangt een uitkomst die de gebruiker doorstreepte: Claude moet weten dat er iets ontbreekt, niet wat.
const leftOut = "(left out by the user)"

// RoundApprover legt de Prompt van één ronde voor aan de gebruiker en geeft de doorgestreepte onderdelen; nil, nil
// betekent: er hoeft niets bevestigd. Een fout stopt de lus voordat er iets verstuurd is.
type RoundApprover func(ctx context.Context, prompt Prompt) ([]string, error)

// roundResult is de uitkomst van één tool-aanroep, voor Claude.
type roundResult struct {
	id      string
	text    string
	isError bool
}

// round is wat in één ronde nieuw naar Claude gaat: een tekstbericht (parts, achter elkaar) of de uitkomsten van tools
// (parts[i] hoort bij results[i]).
type round struct {
	parts   []PromptPart
	results []roundResult
}

// textRound is een bericht van de gebruiker uit stukken, gescheiden door een streep.
func textRound(parts ...PromptPart) round {
	return round{parts: parts}
}

// resultRound is het bericht met de uitkomsten van de tools van de vorige ronde. label zegt per uitkomst waar hij over gaat.
func resultRound(results []roundResult, labels []string) round {
	r := round{results: results}
	for i, result := range results {
		r.parts = append(r.parts, othersPart(fmt.Sprintf("result:%d", i), labels[i], "", result.text, true))
	}

	return r
}

// prompt is de Prompt die de gebruiker te zien krijgt voor deze ronde.
func (r round) prompt(label, model, system, root string, number int) Prompt {
	return Prompt{
		Function:    "conversation",
		Label:       fmt.Sprintf("%s, round %d", label, number),
		Model:       model,
		Provider:    ProviderClaude,
		Destination: "api.anthropic.com",
		System:      system,
		Parts:       r.parts,
		Dir:         root,
	}
}

// message maakt het bericht voor Claude, zonder de stukken en regels in excluded. Wat Claude te lezen krijgt, is de tekst
// van de stukken: dezelfde als in de preview.
func (r round) message(excluded []string) anthropic.BetaMessageParam {
	skip := parseStruck(excluded)

	if r.results == nil {
		var texts []string
		for _, part := range r.parts {
			if text, ok := skip.text(part); ok {
				texts = append(texts, text)
			}
		}

		return anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(strings.Join(texts, "\n\n---\n\n")))
	}

	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(r.results))
	for i, result := range r.results {
		text, ok := skip.text(r.parts[i])
		if !ok {
			text = leftOut
		}
		blocks = append(blocks, anthropic.NewBetaToolResultBlock(result.id, text, result.isError))
	}

	return anthropic.NewBetaUserMessage(blocks...)
}

// sent is de tekst die in het commandolog komt: wat in deze ronde nieuw naar Claude gaat.
func (r round) sent(system string, excluded []string) string {
	skip := parseStruck(excluded)

	var texts []string
	for _, part := range r.parts {
		text, ok := skip.text(part)
		if !ok {
			text = leftOut
		}
		texts = append(texts, text)
	}

	return "System prompt:\n" + system + "\n\nNew in this round:\n" + strings.Join(texts, "\n\n")
}

// approve legt de ronde voor aan de gebruiker, als dat moet, en logt wat er verstuurd gaat worden. Geeft de bouwstenen
// voor het bericht.
func (r round) approve(ctx context.Context, approver RoundApprover, log *git.CommandLog, prompt Prompt) (anthropic.BetaMessageParam, error) {
	var excluded []string

	if approver != nil {
		var err error
		if excluded, err = approver(ctx, prompt); err != nil {
			return anthropic.BetaMessageParam{}, err
		}
	}

	log.Record(git.CommandEntry{
		Start:   time.Now(),
		Dir:     prompt.Dir,
		Command: fmt.Sprintf("claude %s: %s", prompt.Model, prompt.Label),
		Kind:    "claude",
		Sent:    r.sent(prompt.System, excluded),
	})

	return r.message(excluded), nil
}

// useLabel zegt waar de uitkomst van een tool-aanroep over gaat, voor de preview.
func useLabel(use anthropic.BetaContentBlockUnion) string {
	return "Output of " + use.Name + " " + textutil.Clip(strings.TrimSpace(string(use.Input)), 80)
}
