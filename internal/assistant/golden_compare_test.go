package assistant

import (
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

func TestParseGoldenCompareReadsTheThreeVerdicts(t *testing.T) {
	t.Parallel()

	for _, verdict := range []string{services.GoldenSame, services.GoldenPartly, services.GoldenDifferent} {
		got, err := parseGoldenCompare(`{"verdict":" ` + strings.ToUpper(verdict) + ` ","note":" It does the same thing. "}`)
		if err != nil {
			t.Fatalf("%s: %v", verdict, err)
		}
		if got.Verdict != verdict || got.Note != "It does the same thing." {
			t.Errorf("%s: %+v", verdict, got)
		}
	}
}

func TestParseGoldenCompareRefusesWhatItCannotUse(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]string{
		"geen json":         "looks fine to me",
		"onbekend oordeel":  `{"verdict":"unknown","note":"x"}`,
		"leeg oordeel":      `{"note":"x"}`,
		"oordeel als lijst": `{"verdict":["same"],"note":"x"}`,
	} {
		if _, err := parseGoldenCompare(answer); err == nil {
			t.Errorf("%s: hoort een fout te geven", name)
		}
	}
}

func TestBuildGoldenPromptSendsTheTaskAndBothChanges(t *testing.T) {
	t.Parallel()

	files := make([]string, maxGoldenFileList+3)
	for i := range files {
		files[i] = "f.go"
	}
	prompt := BuildGoldenPrompt("/repo", services.GoldenCompareInput{
		Task: "Add f.txt", RefFiles: []string{"a.txt"}, RefDiff: "+original line", ReplayFiles: files, ReplayDiff: "+repeat line",
	}, DefaultModel)

	var text strings.Builder
	for _, part := range prompt.Parts {
		text.WriteString(part.Text + "\n")
		if part.Optional {
			t.Errorf("onderdeel %q is niet te schrappen, want zonder is er niets te vergelijken", part.ID)
		}
	}
	for _, want := range []string{"Add f.txt", "ORIGINAL files: a.txt", "+original line", "+repeat line", "and 3 more"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("de prompt mist %q:\n%s", want, text.String())
		}
	}
	if prompt.Function != "golden_compare" || !prompt.Structured {
		t.Errorf("prompt = %+v", prompt)
	}
}
