package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// --- Een kleine controle van een waarde tegen een schema, voor deze tests. Hij kent alleen wat outputSchemaOf maakt: type (ook als lijst),
// properties, required, items, additionalProperties en anyOf.

func schemaTypes(schema map[string]any) []string {
	switch kind := schema["type"].(type) {
	case string:
		return []string{kind}
	case []any:
		types := make([]string, 0, len(kind))
		for _, item := range kind {
			types = append(types, fmt.Sprint(item))
		}

		return types
	default:
		return nil
	}
}

func isKind(value any, kind string) bool {
	switch kind {
	case "null":
		return value == nil
	case "string":
		_, ok := value.(string)

		return ok
	case "boolean":
		_, ok := value.(bool)

		return ok
	case "number":
		_, ok := value.(float64)

		return ok
	case "integer":
		number, ok := value.(float64)

		return ok && number == float64(int64(number))
	case "object":
		_, ok := value.(map[string]any)

		return ok
	case "array":
		_, ok := value.([]any)

		return ok
	default:
		return false
	}
}

// validate geeft wat er aan value mis is tegen schema; leeg is geldig.
func validate(schema map[string]any, value any, path string) []string {
	if options, ok := schema["anyOf"].([]any); ok {
		var failures []string
		for _, option := range options {
			problems := validate(option.(map[string]any), value, path)
			if len(problems) == 0 {
				return nil
			}
			failures = append(failures, problems...)
		}

		return []string{fmt.Sprintf("%s: past bij geen van de opties (%s)", path, strings.Join(failures, "; "))}
	}

	if types := schemaTypes(schema); len(types) > 0 && !slices.ContainsFunc(types, func(kind string) bool { return isKind(value, kind) }) {
		return []string{fmt.Sprintf("%s: %T %v is geen %s", path, value, value, strings.Join(types, " of "))}
	}

	var problems []string
	switch typed := value.(type) {
	case map[string]any:
		properties, _ := schema["properties"].(map[string]any)

		var required []string
		switch list := schema["required"].(type) {
		case []string:
			required = list
		case []any:
			for _, item := range list {
				required = append(required, fmt.Sprint(item))
			}
		}
		for _, name := range required {
			if _, ok := typed[name]; !ok {
				problems = append(problems, fmt.Sprintf("%s: het verplichte veld %q ontbreekt", path, name))
			}
		}

		extra, _ := schema["additionalProperties"].(map[string]any)
		for name, item := range typed {
			if sub, ok := properties[name].(map[string]any); ok {
				problems = append(problems, validate(sub, item, path+"."+name)...)
			} else if extra != nil {
				problems = append(problems, validate(extra, item, path+"."+name)...)
			}
		}
	case []any:
		if items, ok := schema["items"].(map[string]any); ok {
			for i, item := range typed {
				problems = append(problems, validate(items, item, fmt.Sprintf("%s[%d]", path, i))...)
			}
		}
	}

	return problems
}

// asAny is wat json.Unmarshal van de JSON maakt, zoals een client het ziet.
func asAny(t *testing.T, raw string) any {
	t.Helper()

	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("geen JSON: %v\n%s", err, raw)
	}

	return value
}

// --- Een type met alles wat het schema moet kunnen.

type sampleLevel string

type sampleStamp struct{ at time.Time }

func (s sampleStamp) MarshalJSON() ([]byte, error) { return json.Marshal(s.at.Unix()) }

type sampleName string

func (s sampleName) MarshalText() ([]byte, error) { return []byte(strings.ToUpper(string(s))), nil }

type sampleBase struct {
	BaseID int `json:"baseId"`
}

type sampleOptionalBase struct {
	MaybeThis string `json:"maybeThis"`
}

type sample struct {
	Name     string            `json:"name"`
	Count    int               `json:"count"`
	Ratio    float64           `json:"ratio"`
	Done     bool              `json:"done"`
	Optional string            `json:"optional,omitempty"`
	Zero     int               `json:"zero,omitzero"`
	When     time.Time         `json:"when"`
	List     []string          `json:"list"`
	Table    map[string]int    `json:"table"`
	Next     *sampleBase       `json:"next"`
	Fixed    [2]int            `json:"fixed"`
	Level    sampleLevel       `json:"level"`
	Stamp    sampleStamp       `json:"stamp"`
	Label    sampleName        `json:"label"`
	Any      any               `json:"any"`
	Raw      json.RawMessage   `json:"raw"`
	Bytes    []byte            `json:"bytes"`
	Nested   []sampleBase      `json:"nested"`
	Tree     *sample           `json:"tree,omitempty"`
	Renamed  string            `json:"renamed_field"`
	Plain    string            // zonder tag: de naam van het veld
	Hidden   string            `json:"-"`
	private  string            // een veld met een kleine letter staat niet in de JSON, dus niet in het schema
	Dynamic  map[string][]bool `json:"dynamic,omitempty"`

	sampleBase
	*sampleOptionalBase
}

func TestOutputSchemaFollowsTheType(t *testing.T) {
	t.Parallel()

	schema := outputSchemaOf(sample{})
	if schema == nil || schema["type"] != "object" {
		t.Fatalf("schema = %v", schema)
	}

	properties := schema["properties"].(map[string]any)
	propertyNames := make([]string, 0, len(properties))
	for name := range properties {
		propertyNames = append(propertyNames, name)
	}
	slices.Sort(propertyNames)
	wantNames := []string{
		"any", "baseId", "bytes", "count", "done", "dynamic", "fixed", "label", "level", "list", "maybeThis", "name", "nested", "next",
		"optional", "Plain", "ratio", "raw", "renamed_field", "stamp", "table", "tree", "when", "zero",
	}
	slices.Sort(wantNames)
	if !slices.Equal(propertyNames, wantNames) {
		t.Errorf("velden:\n got %v\nwant %v", propertyNames, wantNames)
	}

	// Verplicht: alles zonder omitempty of omitzero, ook uit een ingebed type; niet wat uit een ingebedde verwijzing komt (die kan nil zijn).
	required := slices.Clone(schema["required"].([]string))
	slices.Sort(required)
	wantRequired := []string{"any", "baseId", "bytes", "count", "done", "fixed", "label", "level", "list", "name", "nested", "next", "Plain", "ratio", "raw", "renamed_field", "stamp", "table", "when"}
	slices.Sort(wantRequired)
	if !slices.Equal(required, wantRequired) {
		t.Errorf("verplicht:\n got %v\nwant %v", required, wantRequired)
	}

	for name, want := range map[string]any{
		"name":  map[string]any{"type": "string"},
		"count": map[string]any{"type": "integer"},
		"ratio": map[string]any{"type": "number"},
		"done":  map[string]any{"type": "boolean"},
		"when":  map[string]any{"type": "string", "format": "date-time"},
		"level": map[string]any{"type": "string"},
		// Een type met eigen JSON kan alles zijn; één met eigen tekst is een tekst.
		"stamp": map[string]any{},
		"label": map[string]any{"type": "string"},
		"any":   map[string]any{},
		"raw":   map[string]any{},
		"bytes": map[string]any{"type": []any{"string", "null"}},
		"fixed": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
	} {
		if got := properties[name]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, verwacht %v", name, got, want)
		}
	}

	// Een lijst, map of verwijzing mag null zijn.
	if got := properties["list"].(map[string]any); !reflect.DeepEqual(got["type"], []any{"array", "null"}) || !reflect.DeepEqual(got["items"], map[string]any{"type": "string"}) {
		t.Errorf("list = %v", got)
	}
	if got := properties["table"].(map[string]any); !reflect.DeepEqual(got["type"], []any{"object", "null"}) || !reflect.DeepEqual(got["additionalProperties"], map[string]any{"type": "integer"}) {
		t.Errorf("table = %v", got)
	}
	if got := properties["next"].(map[string]any); got["anyOf"] == nil {
		t.Errorf("next = %v: een verwijzing hoort null te mogen zijn", got)
	}

	// Een type dat naar zichzelf verwijst, houdt direct op: het type dat nog wordt opgebouwd is daar "alles", en het blijft een verwijzing.
	tree := properties["tree"].(map[string]any)["anyOf"].([]any)
	if first := tree[0].(map[string]any); len(first) != 0 || !reflect.DeepEqual(tree[1], map[string]any{"type": "null"}) {
		t.Errorf("de recursie hoort direct te stoppen en null toe te laten: %v", tree)
	}

	// Het schema is JSON, zodat een client het kan lezen.
	if _, err := json.Marshal(schema); err != nil {
		t.Errorf("schema is geen JSON: %v", err)
	}
}

// Wat het schema zegt over de namen van velden is wat encoding/json doet, niet wat ik denk dat het doet. Het randgeval `json:"-,"` (een veld
// dat "-" heet, terwijl `json:"-"` het veld overslaat) staat niet als broncode in de tests, want dat is een tag waar de linter terecht om
// zeurt: het type wordt hier gebouwd, en het schema wordt vergeleken met wat json.Marshal werkelijk geeft.
func TestOutputSchemaNamesFieldsLikeEncodingJSON(t *testing.T) {
	t.Parallel()

	kind := reflect.StructOf([]reflect.StructField{
		{Name: "Skipped", Type: reflect.TypeFor[string](), Tag: `json:"-"`},
		{Name: "Dash", Type: reflect.TypeFor[string](), Tag: `json:"-,"`},
		{Name: "Plain", Type: reflect.TypeFor[int]()},
		{Name: "Named", Type: reflect.TypeFor[int](), Tag: `json:"other,omitempty"`},
	})
	value := reflect.New(kind).Elem().Interface()

	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var actual map[string]any
	if err := json.Unmarshal(raw, &actual); err != nil {
		t.Fatal(err)
	}

	properties := outputSchemaOf(value)["properties"].(map[string]any)
	for name := range actual {
		if _, ok := properties[name]; !ok {
			t.Errorf("json.Marshal geeft %q, maar het schema kent dat veld niet (%s)", name, raw)
		}
	}
	for name := range properties {
		if name == "other" {
			continue // omitempty: staat er alleen als hij gevuld is
		}
		if _, ok := actual[name]; !ok {
			t.Errorf("het schema belooft %q, maar json.Marshal geeft dat veld niet (%s)", name, raw)
		}
	}
	if _, ok := properties["Skipped"]; ok {
		t.Error("een veld met json:\"-\" hoort niet in het schema")
	}
}

func TestOutputSchemaOnlyForObjects(t *testing.T) {
	t.Parallel()

	for name, example := range map[string]any{
		"niets": nil, "tekst": "x", "lijst": []string{}, "getal": 3, "map": map[string]int{},
	} {
		if got := outputSchemaOf(example); got != nil {
			t.Errorf("%s: schema %v, maar structuredContent is een object", name, got)
		}
	}

	if got := outputSchemaOf(&sampleBase{}); got == nil || got["type"] != "object" {
		t.Errorf("verwijzing naar een struct = %v: het schema is dat van de struct", got)
	}
}

// Een echt antwoord, met lege lijsten en nil's, voldoet aan zijn eigen schema; een afwijkend antwoord niet. Het tweede bewijst dat de
// controle iets controleert.
func TestOutputSchemaAcceptsRealOutputAndRefusesWrongOutput(t *testing.T) {
	t.Parallel()

	schema := outputSchemaOf(sample{})

	good := sample{Name: "x", private: "niet in de JSON", When: time.Now(), Stamp: sampleStamp{at: time.Now()}, Label: "abc", Any: map[string]any{"k": 1}, Raw: json.RawMessage(`{"a":1}`)}
	raw, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	if problems := validate(schema, asAny(t, string(raw)), "$"); len(problems) != 0 {
		t.Errorf("een echt antwoord voldoet niet aan zijn schema: %v\n%s", problems, raw)
	}

	for name, mutate := range map[string]func(map[string]any){
		"verplicht veld weg":   func(m map[string]any) { delete(m, "name") },
		"tekst als getal":      func(m map[string]any) { m["count"] = "3" },
		"komma-getal":          func(m map[string]any) { m["count"] = 1.5 },
		"lijst als tekst":      func(m map[string]any) { m["list"] = "x" },
		"fout in een lijst":    func(m map[string]any) { m["nested"] = []any{map[string]any{"baseId": "x"}} },
		"fout in een map":      func(m map[string]any) { m["table"] = map[string]any{"a": "x"} },
		"verwijzing als tekst": func(m map[string]any) { m["next"] = "x" },
		"tijd als getal":       func(m map[string]any) { m["when"] = 5.0 },
	} {
		value := asAny(t, string(raw)).(map[string]any)
		mutate(value)
		if problems := validate(schema, value, "$"); len(problems) == 0 {
			t.Errorf("%s: de controle keurde een fout antwoord goed: %v", name, value)
		}
	}
}

// Een ingebed type en de struct eromheen kunnen hetzelfde veld hebben (get_snapshot): encoding/json neemt het veld dat het minst diep zit. Het schema
// doet dat ook, noemt de naam hooguit één keer in required (een lijst met dubbele namen is geen geldig schema) en laat het buitenste veld bepalen of
// hij verplicht is.
type shadowInner struct {
	Files     []string `json:"files"`
	FileCount int      `json:"fileCount"`
	Name      string   `json:"name"`
}

type shadowBefore struct {
	shadowInner
	Files     []int `json:"files"`
	FileCount int   `json:"fileCount,omitempty"`
}

// Het ingebedde type staat na het eigen veld: de volgorde mag niets uitmaken.
type shadowAfter struct {
	Files     []int `json:"files"`
	FileCount int   `json:"fileCount,omitempty"`
	shadowInner
}

func TestOutputSchemaLetsTheOuterFieldWinOverAnEmbeddedOne(t *testing.T) {
	t.Parallel()

	for name, example := range map[string]any{"ingebed vóór": shadowBefore{}, "ingebed erna": shadowAfter{}} {
		schema := outputSchemaOf(example)
		properties := schema["properties"].(map[string]any)

		if items := properties["files"].(map[string]any)["items"].(map[string]any)["type"]; items != "integer" {
			t.Errorf("%s: files is een lijst van %v; het buitenste veld (integer) hoort te winnen", name, items)
		}

		seen := map[string]int{}
		for _, field := range schema["required"].([]string) {
			seen[field]++
		}
		for field, count := range seen {
			if count > 1 {
				t.Errorf("%s: %s staat %d keer in required", name, field, count)
			}
		}
		if seen["fileCount"] != 0 {
			t.Errorf("%s: fileCount is omitempty in het buitenste veld en hoort dus niet verplicht te zijn: %v", name, schema["required"])
		}
		if seen["files"] != 1 || seen["name"] != 1 {
			t.Errorf("%s: files en name horen één keer verplicht te zijn: %v", name, schema["required"])
		}

		// En het schema past bij wat encoding/json echt maakt.
		raw, err := json.Marshal(example)
		if err != nil {
			t.Fatal(err)
		}
		if problems := validate(schema, asAny(t, string(raw)), "$"); len(problems) != 0 {
			t.Errorf("%s: het antwoord voldoet niet aan zijn schema: %v\n%s", name, problems, raw)
		}
	}
}

// --- Het protocol.

type bigResult struct {
	Text string `json:"text"`
}

func TestStructuredContentOverTheProtocol(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	protocol := NewProtocol(r.tools, "test", nil)

	// tools/list: een tool met een object krijgt zijn schema, de rest niet.
	list, _ := handle(t, protocol, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)["result"].(map[string]any)
	byName := map[string]map[string]any{}
	for _, item := range list["tools"].([]any) {
		entry := item.(map[string]any)
		byName[entry["name"].(string)] = entry
	}
	status, ok := byName["get_status"]["outputSchema"].(map[string]any)
	if !ok || status["type"] != "object" || status["properties"] == nil {
		t.Fatalf("get_status mist zijn outputSchema: %v", byName["get_status"])
	}
	for _, name := range []string{"get_diff", "list_stashes", "commit", "list_undo"} {
		if _, has := byName[name]["outputSchema"]; has {
			t.Errorf("%s geeft tekst of een lijst en hoort geen outputSchema te hebben", name)
		}
	}

	call := func(name, arguments string) map[string]any {
		reply := handle(t, protocol, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, arguments))
		result, _ := reply["result"].(map[string]any)

		return result
	}

	// tools/call: structuredContent is dezelfde JSON als de tekst, en voldoet aan het schema.
	result := call("get_status", `{}`)
	structured, ok := result["structuredContent"].(map[string]any)
	if !ok || result["isError"] != false {
		t.Fatalf("get_status = %v", result)
	}
	content := result["content"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(asAny(t, content["text"].(string)), any(structured)) {
		t.Errorf("de tekst en structuredContent verschillen:\n%v\n%v", content["text"], structured)
	}
	if problems := validate(status, structured, "$"); len(problems) != 0 {
		t.Errorf("structuredContent voldoet niet aan het schema: %v", problems)
	}

	// Tekst blijft tekst, en een fout is een fout: geen structuredContent.
	if got := call("get_diff", `{"path":"a.txt"}`); got["structuredContent"] != nil || got["isError"] != false {
		t.Errorf("get_diff = %v", got)
	}
	if got := call("get_commit", `{"hash":"0000000"}`); got["structuredContent"] != nil || got["isError"] != true {
		t.Errorf("get_commit van een onbekende commit = %v", got)
	}
}

func TestStructuredContentIsLeftOutWhenTheTextIsCutOff(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	big := tool{
		Tool:         Tool{Name: "big", Description: "geeft een te groot antwoord, voor de test", InputSchema: schema(nil), ReadOnly: true},
		noRepository: true,
		output:       bigResult{},
		run: func(context.Context, call) (any, error) {
			return bigResult{Text: strings.Repeat("x", maxResult+10)}, nil
		},
	}
	small := big
	small.Name = "small"
	small.run = func(context.Context, call) (any, error) { return bigResult{Text: "klein"}, nil }

	tools := &Tools{app: r.app, services: r.tools.services, tools: []tool{big, small}}
	for i := range tools.tools {
		tools.tools[i].OutputSchema = outputSchemaOf(tools.tools[i].output)
	}

	outcome := tools.CallOutcome(context.Background(), "test", "big", json.RawMessage(`{}`))
	if outcome.IsError || len(outcome.Structured) != 0 || !strings.Contains(outcome.Text, "cut off") {
		t.Errorf("een te groot antwoord hoort alleen tekst te zijn (de afgekapte tekst is geen JSON meer): structured %d bytes, tekst %d tekens", len(outcome.Structured), len(outcome.Text))
	}

	outcome = tools.CallOutcome(context.Background(), "test", "small", json.RawMessage(`{}`))
	if outcome.IsError || string(outcome.Structured) != outcome.Text || outcome.Text != `{"text":"klein"}` {
		t.Errorf("een klein antwoord = %+v", outcome)
	}
}
