package assistant

import (
	"context"
	"fmt"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// diffParts bouwt de stukken voor een functie die een diff naar Claude stuurt (review, scope-check): de kop,
// het label van de diff en dan een stuk per bestand dat de gebruiker kan doorstrepen. spec is wat `git diff`
// meekrijgt, zoals "--cached" of "<basis>...<kop>"; zonder verschil is de fout ErrNothingStaged. Een grote diff
// wordt, net als bij het commitbericht, na maxReviewDiff tekens afgekapt, en dat staat in de tekst.
func diffParts(ctx context.Context, runner *git.Runner, root, header, diffLabel, spec string) ([]PromptPart, error) {
	diff, err := runner.Exec(ctx, root, true, "diff", "--no-color", "--no-ext-diff", "--find-renames", spec)
	if err != nil {
		return nil, err
	}
	if diff.ExitCode != 0 {
		return nil, fmt.Errorf("git diff %s: %s", spec, strings.TrimSpace(string(diff.Stderr)))
	}
	if strings.TrimSpace(string(diff.Stdout)) == "" {
		return nil, ErrNothingStaged
	}

	var parts []PromptPart
	if header != "" {
		parts = append(parts, newPart("header", "Context", header, false))
	}
	parts = append(parts, newPart("diff", diffLabel, diffLabel+":", false))

	budget := maxReviewDiff
	for i, file := range splitDiff(string(diff.Stdout)) {
		text := strings.TrimRight(file.text, "\n")

		switch {
		case budget <= 0:
			text = fmt.Sprintf("(diff of %s left out: the diff was cut off after %d characters)", file.path, maxReviewDiff)
		case len([]rune(text)) > budget:
			text = textutil.Cut(text, budget) + fmt.Sprintf("\n… (diff cut off after %d characters)", maxReviewDiff)
			budget = 0
		default:
			budget -= len([]rune(text))
		}

		parts = append(parts, newDiffPart(fmt.Sprintf("file:%d", i), file.path, "", text, file, true))
	}

	return parts, nil
}

// jsonPrompt is een Prompt voor Claude met JSON als antwoord: zonder tools, met denken waar het model dat kent.
func jsonPrompt(function, label, model, system, dir string, tokens int64) Prompt {
	return Prompt{
		Function:    function,
		Label:       label,
		Model:       model,
		Provider:    ProviderClaude,
		Destination: "api.anthropic.com",
		System:      system,
		Dir:         dir,
		MaxTokens:   tokens,
		Thinking:    true,
		Structured:  true,
	}
}
