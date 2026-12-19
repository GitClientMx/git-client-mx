package mcp

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"git-client-mx/internal/services"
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
	"list_repositories":  func(*repo) string { return `{}` },
	"get_pull_request":   func(*repo) string { return `{}` },
	"get_review_threads": func(*repo) string { return `{}` },
	"search_files":       func(*repo) string { return `{"query":"een"}` },
	"get_bisect":         func(*repo) string { return `{}` },
	"get_fixup_plan":     func(*repo) string { return `{}` },
	"get_absorb_plan":    func(*repo) string { return `{}` },
	"get_ci_failure":     func(*repo) string { return `{}` },
	"get_lessons":        func(*repo) string { return `{}` },
	"scan_secrets":       func(*repo) string { return `{}` },
	"get_outgoing":       func(*repo) string { return `{}` },
	"get_review_comments": func(r *repo) string {
		raw, err := json.Marshal(map[string]string{"worktree": r.dir})
		if err != nil {
			r.t.Fatal(err)
		}

		return string(raw)
	},
}

// ownRepoExamples zijn de tools die een toestand nodig hebben die de gedeelde repository zou verstoren (een lopende merge, een snapshot): elk
// krijgt een verse repository en geeft zijn eigen antwoord.
var ownRepoExamples = map[string]func(t *testing.T) Outcome{
	"get_snapshot": func(t *testing.T) Outcome {
		t.Helper()

		r := fullRepo(t)
		if made, err := r.tools.services.Snapshots.Take(t.Context(), r.dir); err != nil || !made {
			t.Fatalf("een snapshot maken: %v, %v", made, err)
		}

		var list struct {
			Snapshots []services.Snapshot `json:"snapshots"`
		}
		if err := json.Unmarshal([]byte(r.ok("list_snapshots", `{}`)), &list); err != nil || len(list.Snapshots) != 1 {
			t.Fatalf("list_snapshots: %v, %+v", err, list)
		}

		return r.tools.CallOutcome(t.Context(), "test", "get_snapshot", json.RawMessage(`{"hash":"`+list.Snapshots[0].Hash+`"}`))
	},
	"get_bisect_log": func(t *testing.T) Outcome {
		t.Helper()

		r, service, hashes := bisectRepo(t)
		if err := service.Start(t.Context(), r.dir, hashes[4], hashes[0]); err != nil {
			t.Fatal(err)
		}

		return r.tools.CallOutcome(t.Context(), "test", "get_bisect_log", json.RawMessage(`{}`))
	},
	"get_conflict": func(t *testing.T) Outcome {
		t.Helper()

		r := mergeRepo(t)
		r.git("checkout", "--quiet", "-b", "clash")
		r.write("a.txt", "een\nA\n")
		r.git("commit", "--quiet", "-am", "Kant A")
		r.git("checkout", "--quiet", "main")
		r.write("a.txt", "een\nB\n")
		r.git("commit", "--quiet", "-am", "Kant B")
		if text, failed := r.call("merge", `{"ref":"clash"}`); !failed {
			t.Fatalf("de merge had een conflict moeten geven: %s", text)
		}

		return r.tools.CallOutcome(t.Context(), "test", "get_conflict", json.RawMessage(`{"path":"a.txt"}`))
	},
}

// valueExamples zijn de tools waarvan een echt antwoord een opstelling vraagt die deze tests niet hebben (een keten van agent-worktrees met een
// echte forge-geschiedenis): het schema wordt dan gehouden tegen een volledig ingevulde waarde van het type dat de tool teruggeeft, ook als lijsten
// nil zijn. Zwakker dan een echt antwoord, maar het schema komt uit dat type, en de tool geeft het zonder omweg terug.
var valueExamples = map[string][]any{
	"get_chain_rebase_plan": {
		services.ChainRebasePlan{
			Branch: "agent/b", Parent: "agent/a", Base: "main", Head: "abc",
			Commits:  []services.ChainRebaseCommit{{Hash: "d1", Subject: "Een", Pushed: true}, {Hash: "d2", Subject: "Twee"}},
			Blockers: []string{"uncommitted changes"},
		},
		services.ChainRebasePlan{},
	},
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

		answers, ok := answersFor(t, r, item)
		if !ok {
			t.Errorf("%s heeft een outputSchema maar geen voorbeeld in outputExamples, ownRepoExamples of valueExamples: zonder dat is niet na te gaan dat het klopt", item.Name)

			continue
		}

		for _, answer := range answers {
			if answer.IsError {
				t.Errorf("%s: het voorbeeld gaf een fout: %s", item.Name, answer.Text)

				continue
			}
			if len(answer.Structured) == 0 {
				t.Errorf("%s: geen structuredContent bij een tool met een schema (tekst: %.80s)", item.Name, answer.Text)

				continue
			}
			if string(answer.Structured) != answer.Text {
				t.Errorf("%s: structuredContent en tekst zijn niet dezelfde JSON", item.Name)
			}

			value := asAny(t, string(answer.Structured))
			if _, isObject := value.(map[string]any); !isObject {
				t.Errorf("%s: structuredContent is geen object: %.80s", item.Name, answer.Structured)

				continue
			}
			if problems := validate(item.OutputSchema, value, "$"); len(problems) != 0 {
				t.Errorf("%s: het antwoord voldoet niet aan zijn schema:\n  %v\n%.300s", item.Name, problems, answer.Structured)
			}
		}
	}

	// Een voorbeeld voor een tool die geen schema (meer) heeft, is een rest van vroeger.
	for name := range outputExamples {
		if !slices.Contains(covered, name) {
			t.Errorf("outputExamples noemt %s, maar die tool heeft geen outputSchema", name)
		}
	}
	for name := range ownRepoExamples {
		if !slices.Contains(covered, name) {
			t.Errorf("ownRepoExamples noemt %s, maar die tool heeft geen outputSchema", name)
		}
	}
	for name := range valueExamples {
		if !slices.Contains(covered, name) {
			t.Errorf("valueExamples noemt %s, maar die tool heeft geen outputSchema", name)
		}
	}
	if len(covered) < 15 {
		t.Errorf("maar %d tools met een schema: %v", len(covered), covered)
	}
}

// answersFor geeft de antwoorden waaraan het schema van een tool wordt gehouden: een echt antwoord, of (valueExamples) de waarden zelf als antwoord.
func answersFor(t *testing.T, shared *repo, item tool) ([]Outcome, bool) {
	t.Helper()

	if own, ok := ownRepoExamples[item.Name]; ok {
		return []Outcome{own(t)}, true
	}
	if example, ok := outputExamples[item.Name]; ok {
		return []Outcome{shared.tools.CallOutcome(context.Background(), "test", item.Name, json.RawMessage(example(shared)))}, true
	}
	if values, ok := valueExamples[item.Name]; ok {
		var answers []Outcome
		for _, value := range values {
			raw, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			answers = append(answers, Outcome{Text: string(raw), Structured: raw})
		}

		return answers, true
	}

	return nil, false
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
