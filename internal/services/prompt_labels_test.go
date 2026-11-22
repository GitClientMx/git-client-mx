package services

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"git-client-mx/internal/settings"
)

// labelled maakt n afgeronde opdrachten met dit label en model; clean van hen landden zonder
// herstelronde, de rest werd afgewezen.
func labelled(label, model string, n, clean int) []settings.PromptRecord {
	records := make([]settings.PromptRecord, 0, n)
	for i := range n {
		r := settings.PromptRecord{ID: label + model + strconv.Itoa(i), Label: label, Model: model, Outcome: PromptMerged}
		if i >= clean {
			r.Outcome = PromptRejected
		}
		records = append(records, r)
	}

	return records
}

func TestNormalizeLabel(t *testing.T) {
	t.Parallel()

	if got := NormalizeLabel("  Re   Factor \n"); got != "re factor" {
		t.Errorf("NormalizeLabel = %q", got)
	}
	if got := NormalizeLabel(strings.Repeat("é", MaxPromptLabel+9)); len([]rune(got)) != MaxPromptLabel {
		t.Errorf("lengte = %d", len([]rune(got)))
	}
	if got := NormalizeLabel("sk-ant-api03-" + strings.Repeat("a", 40)); strings.Contains(got, "sk-ant-api03") {
		t.Errorf("geheim in het label: %q", got)
	}
	if got := NormalizeLabel("   "); got != "" {
		t.Errorf("leeg label = %q", got)
	}
}

func TestPromptLabelsCountPerLabelAndModel(t *testing.T) {
	t.Parallel()

	var records []settings.PromptRecord
	records = append(records, labelled("migration", "opus", 5, 4)...)
	records = append(records, labelled("migration", "sonnet", 2, 0)...)
	records = append(records, settings.PromptRecord{ID: "u", Label: "migration", Outcome: PromptMerged}, settings.PromptRecord{ID: "o", Label: "migration", Outcome: PromptOpen, Model: "opus"})
	records = append(records, labelled("docs", "opus", 2, 2)...)
	records = append(records, settings.PromptRecord{ID: "nolabel", Outcome: PromptMerged})

	library := PromptLibraryOf(records)
	if len(library.Labels) != 2 || library.Labels[0].Label != "migration" {
		t.Fatalf("labels = %+v", library.Labels)
	}

	migration := library.Labels[0]
	// 5 opus + 2 sonnet + 1 zonder model (gemerged) afgerond, 1 open.
	if migration.Total != 9 || migration.Open != 1 || migration.Clean != 5 || migration.Rejected != 3 || migration.Finished != 8 || !migration.Enough {
		t.Errorf("migration = %+v", migration)
	}
	if len(migration.Models) != 2 || migration.Models[0] != (PromptLabelModel{Model: "opus", Finished: 5, Clean: 4, Enough: true}) ||
		migration.Models[1] != (PromptLabelModel{Model: "sonnet", Finished: 2, Clean: 0, Enough: false}) {
		t.Errorf("modellen = %+v", migration.Models)
	}

	// Onder de drempel: geen enough en geen suggestie.
	if docs := library.Labels[1]; docs.Label != "docs" || docs.Enough || docs.Finished != 2 {
		t.Errorf("docs = %+v", docs)
	}
}

func TestPromptSuggestionNeedsEnoughDataAndShowsCounts(t *testing.T) {
	t.Parallel()

	// Te weinig: vier afgeronde opdrachten.
	if got := PromptLibraryOf(labelled("test", "opus", MinPromptSample-1, MinPromptSample-1)).Suggestions; len(got) != 0 {
		t.Errorf("suggestie onder de drempel: %+v", got)
	}

	// Genoeg, maar verdeeld over modellen die elk onder de drempel blijven: geen suggestie.
	split := append(labelled("test", "opus", 3, 3), labelled("test", "sonnet", 3, 3)...)
	if got := PromptLibraryOf(split).Suggestions; len(got) != 0 {
		t.Errorf("suggestie zonder model met genoeg gegevens: %+v", got)
	}

	// Twee modellen met genoeg: het hoogste aandeel zonder herstelronde, met de aantallen.
	records := append(labelled("test", "opus", 5, 3), labelled("test", "sonnet", 6, 5)...)
	got := PromptLibraryOf(records).Suggestions
	if len(got) != 1 || got[0] != (PromptSuggestion{Label: "test", Model: "sonnet", Clean: 5, Finished: 6}) {
		t.Errorf("suggesties = %+v", got)
	}

	// Een model zonder één opdracht zonder herstelronde wordt niet voorgesteld.
	if got := PromptLibraryOf(labelled("bugfix", "opus", 6, 0)).Suggestions; len(got) != 0 {
		t.Errorf("suggestie met 0 van 6: %+v", got)
	}
}

func TestPromptLabelIsKeptWithTheRecordAndCanBeChanged(t *testing.T) {
	t.Parallel()

	q := newQueueEnv(t, nil)
	prompts := withPrompts(q)
	ctx := context.Background()

	if _, err := q.service.CreateAgents(ctx, q.root, NewAgents{Name: "split", Attempts: 2, Task: "Split the big file", Label: "  Refactor "}); err != nil {
		t.Fatal(err)
	}
	library, err := prompts.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"agent/split-1", "agent/split-2"} {
		if r := promptOf(t, library, branch); r.Label != "refactor" {
			t.Errorf("%s: label = %q", branch, r.Label)
		}
	}
	if len(library.Labels) != 1 || library.Labels[0].Total != 2 || library.Labels[0].Open != 2 {
		t.Errorf("labels = %+v", library.Labels)
	}

	id := promptOf(t, library, "agent/split-1").ID
	if err := prompts.SetLabel(ctx, q.root, id, "UI"); err != nil {
		t.Fatal(err)
	}
	library, _ = prompts.List(ctx, q.root)
	if r := promptOf(t, library, "agent/split-1"); r.Label != "ui" {
		t.Errorf("na SetLabel = %q", r.Label)
	}
	if err := prompts.SetLabel(ctx, q.root, id, ""); err != nil {
		t.Fatal(err)
	}
	if err := prompts.SetLabel(ctx, q.root, "bestaat-niet", "x"); err == nil {
		t.Error("onbekende ID gaf geen fout")
	}
}
