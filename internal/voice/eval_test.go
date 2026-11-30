package voice

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Environment variables of de meetrun. Zonder VOICE_EVAL_SAMPLES slaat hij over: hij draait whisper echt, en dat duurt
// te lang voor de gewone tests.
const (
	// evalSamplesEnv is een map met paren <naam>.wav en <naam>.txt: de opname (16 kHz mono 16 bit) en wat er gezegd is.
	evalSamplesEnv = "VOICE_EVAL_SAMPLES"
	// evalEngineEnv is de map met whisper-cli en het model; leeg is de map die de app zelf gebruikt.
	evalEngineEnv = "VOICE_EVAL_ENGINE"
	// evalOnlyEnv beperkt de run tot de varianten waarvan de naam deze tekst bevat, bijvoorbeeld "now"; leeg is alle.
	evalOnlyEnv = "VOICE_EVAL_ONLY"
	// evalQualityEnv kiest het model: "fast" (standaard) of "accurate".
	evalQualityEnv = "VOICE_EVAL_QUALITY"
)

// evalVariant is één manier om te herkennen: een taal en een beginprompt.
type evalVariant struct {
	name     string
	language string
	prompt   func(language string) string
}

// evalVariants zijn de manieren die we vergelijken. De eerste is wat de app nu doet; de rest is wat de app eerder
// deed of wat een volgende verbetering zou zijn. Voeg er hier een toe om iets nieuws te meten.
func evalVariants() []evalVariant {
	fixed := func(prompt string) func(string) string {
		return func(string) string { return prompt }
	}

	return []evalVariant{
		{"nl, Dutch prompt with terms in sentences (now)", "nl", PromptFor},
		{"nl, Dutch prompt before", "nl", fixed(previousDutch)},
		{"nl, English prompt", "nl", fixed(Vocabulary)},
		{"nl, no prompt", "nl", fixed("")},
		{"auto, English prompt (before)", "auto", fixed(Vocabulary)},
		{"nl, candidate A: terms list", "nl", fixed(candidateTerms)},
	}
}

// De Nederlandse prompt van vóór de uitbreiding met termen in zinnen, voor de vergelijking.
const previousDutch = "Maak een nieuwe branch en doe een rebase op main. Bekijk de git status en de git diff, " +
	"stage de wijzigingen, commit ze en push de commit. Open een pull request voor de worktree van Claude Code. " +
	"Doe een merge, een stash, een cherry-pick, een fetch en een pull in de repository."

// candidateTerms hangt een rij termen aan de prompt van vóór de uitbreiding; de zinnen-variant is nu VocabularyDutch.
const candidateTerms = previousDutch + " Bisect, refactor, changelog, squash, amend, reflog, blame, checkout, reset, revert, " +
	"gemerged, hoofdbranch, merge-editor, submodule, upstream, origin/main, tag."

// byteOrderMark staat voor in tekstbestanden die Kladblok of PowerShell als UTF-8 bewaren.
var byteOrderMark = string(rune(0xFEFF))

// sample is een opname met wat er gezegd is.
type sample struct {
	name      string
	wav       []byte
	reference string
}

func loadSamples(t *testing.T, dir string) []sample {
	t.Helper()

	paths, err := filepath.Glob(filepath.Join(dir, "*.wav"))
	if err != nil {
		t.Fatal(err)
	}

	var samples []sample

	for _, path := range paths {
		base := strings.TrimSuffix(path, filepath.Ext(path))

		text, err := os.ReadFile(base + ".txt")
		if err != nil {
			t.Logf("skipping %s: no matching .txt with what was said", filepath.Base(path))

			continue
		}

		wav, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		samples = append(samples, sample{name: filepath.Base(base), wav: wav, reference: strings.TrimSpace(strings.TrimPrefix(string(text), byteOrderMark))})
	}

	return samples
}

// TestEvaluateRecognition draait whisper op elke opname in VOICE_EVAL_SAMPLES, per variant, en geeft het gemiddelde
// woordfoutpercentage (WER) en de tijd. Het slaagt altijd: het meet, het keurt niet. Draai met -v:
//
//	VOICE_EVAL_SAMPLES=C:\samples go test ./internal/voice -run TestEvaluateRecognition -v -timeout 30m
func TestEvaluateRecognition(t *testing.T) {
	dir := os.Getenv(evalSamplesEnv)
	if dir == "" {
		t.Skipf("set %s to a folder of <name>.wav and <name>.txt pairs to measure recognition", evalSamplesEnv)
	}

	engineDir := os.Getenv(evalEngineEnv)
	if engineDir == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			t.Fatal(err)
		}

		engineDir = filepath.Join(configDir, "git-client-mx", "voice")
	}

	engine, ok := New(engineDir)
	if !ok {
		t.Skip("speech recognition does not run on this platform")
	}

	quality := Fast
	if value := os.Getenv(evalQualityEnv); value != "" {
		quality = Quality(value)
	}

	// De meetrun bewaart niets, ook niet als de app dat in deze omgeving zou doen.
	engine.KeepDir = ""

	if !engine.Installed() || !engine.HasModel(quality) {
		t.Skipf("whisper-cli or the model is not in %s; install it from the app first", engineDir)
	}

	samples := loadSamples(t, dir)
	if len(samples) == 0 {
		t.Fatalf("no <name>.wav with a <name>.txt in %s", dir)
	}

	var report strings.Builder

	fmt.Fprintf(&report, "\n%d recordings\n\n%-34s %8s %10s\n", len(samples), "variant", "WER", "time")

	only := os.Getenv(evalOnlyEnv)

	for _, variant := range evalVariants() {
		if only != "" && !strings.Contains(variant.name, only) {
			continue
		}

		engine.Prompt = variant.prompt

		var total float64

		started := time.Now()

		for _, s := range samples {
			text, err := engine.Transcribe(context.Background(), s.wav, variant.language, quality)
			if err != nil {
				t.Fatalf("%s, %s: %v", variant.name, s.name, err)
			}

			wer := WordErrorRate(s.reference, text)
			total += wer

			t.Logf("%-30s %-34s WER %5.1f%%\n    said: %s\n    heard: %s", s.name, variant.name, wer*100, s.reference, text)
		}

		fmt.Fprintf(&report, "%-34s %7.1f%% %10s\n", variant.name, total/float64(len(samples))*100, time.Since(started).Round(100*time.Millisecond))
	}

	t.Log(report.String())
}
