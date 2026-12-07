package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/git"
	"git-client-mx/internal/redact"
	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// Spec eerst (roadmap 101): uit een korte beschrijving schrijft Claude een spec met acceptatiecriteria. De gebruiker
// past hem aan of geeft opmerkingen per regel, en Claude herziet. Alleen de beschrijving, de spec en de opmerkingen gaan
// mee, geen bestanden van de repository. Er start niets en er wordt niets geschreven.

const (
	// specFunction is de naam in het commandolog.
	specFunction = "spec"
	// maxSpecDescription is de langste beschrijving in tekens.
	maxSpecDescription = 4000
	// maxSpecComments en maxSpecComment begrenzen de opmerkingen van één ronde.
	maxSpecComments = 50
	maxSpecComment  = 500
	// specTokens is de ruimte voor het antwoord, met het denken erbij.
	specTokens = 16_000
)

var (
	// ErrInvalidSpec betekent dat het antwoord geen bruikbare spec is.
	ErrInvalidSpec = errors.New("assistant: the answer is not a usable spec")
	// ErrSpecInput betekent dat de vraag om een spec niet klopt.
	ErrSpecInput = errors.New("assistant: describe the feature, in at most 4000 characters")
)

// SpecComment is een opmerking van de gebruiker bij een regel van de spec.
type SpecComment struct {
	// Line telt vanaf 1.
	Line    int    `json:"line"`
	Comment string `json:"comment"`
}

// SpecRequest is waar Claude een spec uit schrijft. Zonder Text is het de eerste versie; met Text een herziening.
type SpecRequest struct {
	Description string        `json:"description"`
	Text        string        `json:"text"`
	Comments    []SpecComment `json:"comments"`
}

// SpecDraft is de gecontroleerde spec.
type SpecDraft struct {
	Text     string   `json:"text"`
	Criteria []string `json:"criteria"`
}

const specPrompt = `You write a short specification for a feature that a coding agent will build, from the user's description. You get no code: do not invent file names, functions or libraries.

The specification is Markdown in exactly this shape:
# Spec: <short title>

<what the feature does and why, a few sentences>

## Behaviour
- <how it behaves, including errors and edge cases>

## Acceptance criteria
- <something the user can try by hand and see pass or fail>

## Out of scope
- <what is left out>

Rules:
- Between 1 and 8 acceptance criteria, each one line of at most 200 characters.
- At most 4000 characters in total, in English unless the description is in another language; keep the headings in English.
- Put open questions under "## Open questions" instead of guessing.

If you get a current specification with comments, revise it: apply every comment, and keep what has no comment as the user wrote it.

Answer with JSON only, no code fences and no other text: {"spec":"<the Markdown>"}`

// BuildSpecPrompt bouwt wat Claude te lezen krijgt. Alles gaat door internal/redact.
func BuildSpecPrompt(root string, request SpecRequest, model string) (Prompt, error) {
	description := strings.TrimSpace(request.Description)
	text := strings.TrimSpace(strings.ReplaceAll(request.Text, "\r\n", "\n"))
	if description == "" && text == "" {
		return Prompt{}, ErrSpecInput
	}
	if utf8.RuneCountInString(description) > maxSpecDescription || utf8.RuneCountInString(text) > services.MaxSpec || len(request.Comments) > maxSpecComments {
		return Prompt{}, ErrSpecInput
	}

	prompt := Prompt{
		Function:   specFunction,
		Label:      "spec",
		Model:      model,
		System:     specPrompt,
		Dir:        root,
		MaxTokens:  specTokens,
		Thinking:   true,
		Structured: true,
	}
	if description != "" {
		prompt.Parts = append(prompt.Parts, newPart("description", "Description", "Description of the feature:\n"+description, false))
	}
	if text == "" {
		return prompt, nil
	}
	prompt.Parts = append(prompt.Parts, newPart("spec", "Current specification", "Current specification:\n"+text, false))

	lines := strings.Split(text, "\n")
	var comments strings.Builder
	for _, comment := range request.Comments {
		note := strings.TrimSpace(comment.Comment)
		if note == "" || comment.Line < 1 || comment.Line > len(lines) {
			continue
		}
		fmt.Fprintf(&comments, "\n- Line %d (%q): %s", comment.Line, lines[comment.Line-1], textutil.Cut(note, maxSpecComment))
	}
	if comments.Len() > 0 {
		prompt.Parts = append(prompt.Parts, newPart("comments", "Your comments", "Comments of the user, by line of the current specification:"+comments.String(), false))
	}

	return prompt, nil
}

// CompleteSpec stuurt de Prompt van BuildSpecPrompt en controleert het antwoord.
func CompleteSpec(ctx context.Context, log *git.CommandLog, prompt Prompt, key string, excluded []string, extra ...option.RequestOption) (SpecDraft, error) {
	text, err := prompt.Complete(ctx, log, key, excluded, extra...)
	if err != nil {
		return SpecDraft{}, err
	}

	return checkSpec(text)
}

// checkSpec leest het JSON-antwoord: een spec met de vaste kop, 1 tot MaxAgentChecks criteria, niet te lang.
func checkSpec(answer string) (SpecDraft, error) {
	var in struct {
		Spec string `json:"spec"`
	}
	if err := decodeAnswer(answer, &in); err != nil {
		return SpecDraft{}, ErrInvalidSpec
	}

	spec := strings.TrimSpace(redact.Secrets(strings.ReplaceAll(in.Spec, "\r\n", "\n")))
	criteria := services.SpecCriteria(spec)
	control := func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }
	if len(criteria) == 0 || len(criteria) > services.MaxAgentChecks || utf8.RuneCountInString(spec) > services.MaxSpec || strings.ContainsFunc(spec, control) {
		return SpecDraft{}, ErrInvalidSpec
	}

	return SpecDraft{Text: spec, Criteria: criteria}, nil
}
