package mcp

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// Wat een tool als schema belooft, geeft hij ook: elke tool met een outputSchema wordt aangeroepen, en zijn antwoord moet aan dat schema
// voldoen. Een tool die een schema krijgt zonder voorbeeld hieronder, faalt: een schema dat nooit is nagegaan, is een belofte zonder bewijs.

// outputExamples zijn de argumenten waarmee elke tool met een schema een echt antwoord geeft in fullRepo.
var outputExamples = map[string]func(r *repo) string{
	"get_state":     func(*repo) string { return `{}` },
	"get_status":    func(*repo) string { return `{}` },
	"get_log":       func(*repo) string { return `{}` },
	"get_commit":    func(r *repo) string { return `{"hash":"` + r.git("rev-parse", "HEAD") + `"}` },
	"list_branches": func(*repo) string { return `{}` },
	// De service weigert HEAD~1 bewust (alleen gewone namen en hashes): een hash dus.
	"compare_refs": func(r *repo) string {
		return `{"a":"` + r.git("rev-parse", "HEAD~1") + `","b":"` + r.git("rev-parse", "HEAD") + `"}`
	},
	"predict_merge":      func(r *repo) string { return `{"ref":"` + r.git("rev-parse", "HEAD~1") + `"}` },
	"get_hunks":          func(*repo) string { return `{"path":"a.txt"}` },
	"get_health":         func(*repo) string { return `{}` },
	"get_reflog":         func(*repo) string { return `{}` },
	"list_tags":          func(*repo) string { return `{}` },
	"list_snapshots":     func(*repo) string { return `{}` },
	"get_merge_queue":    func(*repo) string { return `{}` },
	"get_issue":          func(*repo) string { return `{"number":1}` },
	"list_issues":        func(*repo) string { return `{}` },
	"list_pull_requests": func(*repo) string { return `{}` },
	"get_pull_request":   func(*repo) string { return `{}` },
	"get_review_threads": func(*repo) string { return `{}` },
	"search_files":       func(*repo) string { return `{"query":"een"}` },
	"get_bisect":         func(*repo) string { return `{}` },
	"get_fixup_plan":     func(*repo) string { return `{}` },
	"get_absorb_plan":    func(*repo) string { return `{}` },
}

func TestEveryOutputSchemaHoldsForARealAnswer(t *testing.T) {
	t.Parallel()

	r := fullRepo(t)
	// Iets gestaged, voor de plannen van fixup en absorb; a.txt blijft ongestaged, voor get_hunks.
	r.git("add", "nieuw.txt")

	var covered []string
	for _, item := range r.tools.tools {
		if item.output == nil {
			if item.OutputSchema != nil {
				t.Errorf("%s: een schema zonder output", item.Name)
			}

			continue
		}
		covered = append(covered, item.Name)

		if item.OutputSchema == nil || item.OutputSchema["type"] != "object" {
			t.Errorf("%s: output %T geeft geen objectschema: %v", item.Name, item.output, item.OutputSchema)

			continue
		}
		if item.ReadOnly == false && item.group == "" {
			t.Errorf("%s: een tool met een schema is een leestool", item.Name)
		}

		example, ok := outputExamples[item.Name]
		if !ok {
			t.Errorf("%s heeft een outputSchema maar geen voorbeeld in outputExamples: zonder dat is niet na te gaan dat het klopt", item.Name)

			continue
		}

		outcome := r.tools.CallOutcome(context.Background(), "test", item.Name, json.RawMessage(example(r)))
		if outcome.IsError {
			t.Errorf("%s: het voorbeeld gaf een fout: %s", item.Name, outcome.Text)

			continue
		}
		if len(outcome.Structured) == 0 {
			t.Errorf("%s: geen structuredContent bij een tool met een schema (tekst: %.80s)", item.Name, outcome.Text)

			continue
		}
		if string(outcome.Structured) != outcome.Text {
			t.Errorf("%s: structuredContent en tekst zijn niet dezelfde JSON", item.Name)
		}

		value := asAny(t, string(outcome.Structured))
		if _, isObject := value.(map[string]any); !isObject {
			t.Errorf("%s: structuredContent is geen object: %.80s", item.Name, outcome.Structured)

			continue
		}
		if problems := validate(item.OutputSchema, value, "$"); len(problems) != 0 {
			t.Errorf("%s: het antwoord voldoet niet aan zijn schema:\n  %v\n%.300s", item.Name, problems, outcome.Structured)
		}
	}

	// Een voorbeeld voor een tool die geen schema (meer) heeft, is een rest van vroeger.
	for name := range outputExamples {
		if !slices.Contains(covered, name) {
			t.Errorf("outputExamples noemt %s, maar die tool heeft geen outputSchema", name)
		}
	}
	if len(covered) < 15 {
		t.Errorf("maar %d tools met een schema: %v", len(covered), covered)
	}
}

// De schema's zijn JSON: een client leest ze uit tools/list.
func TestOutputSchemasAreJSON(t *testing.T) {
	t.Parallel()

	for _, item := range fullTools(t).tools {
		if item.OutputSchema == nil {
			continue
		}

		raw, err := json.Marshal(item.OutputSchema)
		if err != nil {
			t.Errorf("%s: %v", item.Name, err)

			continue
		}
		var back map[string]any
		if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(back["type"], "object") {
			t.Errorf("%s: schema niet terug te lezen: %v", item.Name, err)
		}
	}
}
