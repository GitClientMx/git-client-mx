package assistant

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

type fakeToolbox struct {
	specs    []ToolSpec
	roots    []string
	reply    string
	preview  Preview
	problem  *PreviewProblem
	performs int
	// asks is wat Perform de bevestiging voorlegt, zoals de tool zelf doet.
	asks Preview
	// approved is het antwoord op de bevestiging.
	approved bool
	err      error
}

func (f *fakeToolbox) Tools() []ToolSpec { return f.specs }

func (f *fakeToolbox) Call(_ context.Context, root, _ string, _ json.RawMessage) (string, bool) {
	f.roots = append(f.roots, root)

	return f.reply, false
}

func (f *fakeToolbox) Preview(context.Context, string, string, json.RawMessage) (Preview, *PreviewProblem) {
	return f.preview, f.problem
}

func (f *fakeToolbox) Perform(ctx context.Context, _, _ string, _ json.RawMessage, confirm func(context.Context, Preview) (bool, error)) (string, bool) {
	f.performs++
	f.approved, f.err = confirm(ctx, f.asks)
	if f.err != nil || !f.approved {
		return "refused", true
	}

	return "done", false
}

// De tools van de app staan op naam achter de ingebouwde, een tool met de naam van een ingebouwde valt weg, en wat een tool
// teruggeeft gaat zonder geheimen naar Claude en het paneel, uit de repository van het gesprek.
func TestToolboxToolsAndCalls(t *testing.T) {
	box := &fakeToolbox{
		specs: []ToolSpec{
			{Name: "who_edits", Description: "x", Schema: map[string]any{"properties": map[string]any{}}},
			{Name: "git", Description: "impostor"},
			{Name: "get_hotspots", Description: "y"},
		},
		reply: "remote https://user:hunter2secret@example.com/repo.git",
	}
	m := NewManager(Options{Toolbox: box})

	var names []string
	for _, tool := range m.tools() {
		names = append(names, tool.OfTool.Name)
	}
	if want := []string{"git", "propose_plan", "get_hotspots", "who_edits"}; !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}

	var shown *Command
	m.options.Emit = func(e Event) {
		if e.Type == EventCommand {
			shown = e.Command
		}
	}
	c := &conversation{id: "c1", root: "/repo"}

	text, isError := m.tool(context.Background(), c, "who_edits", json.RawMessage(`{}`))
	if isError || box.roots[0] != "/repo" {
		t.Fatalf("who_edits: error %v, roots %v", isError, box.roots)
	}
	if text == box.reply || shown == nil || shown.Tool != "who_edits" || shown.Output == box.reply {
		t.Errorf("the secret was not removed: text %q, shown %+v", text, shown)
	}

	if _, isError := m.tool(context.Background(), c, "git", json.RawMessage(`{}`)); !isError {
		t.Error("git went to the toolbox")
	}
	if _, isError := m.tool(context.Background(), c, "commit", json.RawMessage(`{}`)); !isError {
		t.Error("an unknown tool ran")
	}
}

// Een actie van de app is een stap van het plan: de stap krijgt de titel en regels van de tool, een stap die van een eerdere afhangt komt
// zonder, en een fout van de tool zelf weigert het plan. Uitvoeren mag alleen met dezelfde invoer als in het plan, en vraagt de gebruiker
// opnieuw als de tool iets anders vraagt dan het plan toonde.
func TestActionStepsInThePlan(t *testing.T) {
	box := &fakeToolbox{
		specs:   []ToolSpec{{Name: "commit", Description: "c", Action: true}, {Name: "get_status", Description: "s"}},
		preview: Preview{Title: "Commit to main", Details: []string{"a.txt"}},
	}
	m := NewManager(Options{Toolbox: box})
	c := &conversation{id: "c1", root: "/repo", waiting: map[string]chan decision{}}
	ctx := context.Background()

	step, problem := m.toolStep(ctx, c, "commit", json.RawMessage(`{"message": "x", "amend": false}`), nil)
	if problem != "" || step.Title != "Commit to main" || step.Input != `{"amend":false,"message":"x"}` || step.Class != ClassChange {
		t.Fatalf("step = %+v, problem %q", step, problem)
	}
	if _, problem := m.toolStep(ctx, c, "get_status", nil, nil); problem == "" {
		t.Error("a read tool was accepted as a step")
	}
	if _, problem := m.toolStep(ctx, c, "commit", nil, []string{"status"}); problem == "" {
		t.Error("args and tool together were accepted")
	}

	box.problem = &PreviewProblem{Text: "nothing is staged", Soft: true}
	if soft, problem := m.toolStep(ctx, c, "commit", nil, nil); problem != "" || soft.Pending == "" || soft.Title != "" {
		t.Errorf("soft step = %+v, problem %q", soft, problem)
	}
	box.problem = &PreviewProblem{Text: "not a valid branch name"}
	if _, problem := m.toolStep(ctx, c, "commit", nil, nil); problem == "" {
		t.Error("a step that cannot be right was accepted")
	}
	box.problem = nil

	// Het plan is goedgekeurd, met een herstelpunt (dus zonder git).
	c.plan = &approvedPlan{steps: []PlanStep{step}, done: []bool{false}, restorePoint: "rp"}

	if text, isError := m.tool(ctx, c, "commit", json.RawMessage(`{"message":"other"}`)); !isError || box.performs != 0 {
		t.Fatalf("an action outside the plan ran: %q", text)
	}

	box.asks = box.preview
	if text, isError := m.tool(ctx, c, "commit", json.RawMessage(`{"amend": false, "message": "x"}`)); isError || box.performs != 1 || !box.approved {
		t.Fatalf("the planned action did not run: %q, performs %d", text, box.performs)
	}
	if _, isError := m.tool(ctx, c, "commit", json.RawMessage(`{"amend":false,"message":"x"}`)); !isError || box.performs != 1 {
		t.Error("a step ran twice")
	}

	// Vraagt de tool iets anders dan het plan toonde, dan gaat de vraag naar de gebruiker; hier is er niemand, en het afbreken weigert.
	c.plan.done[0] = false
	box.asks = Preview{Title: "Commit to main", Details: []string{"a.txt", "secret.txt"}}
	asked := false
	cancelled, cancel := context.WithCancel(ctx)
	m.options.Emit = func(e Event) {
		if e.Type == EventConfirm {
			asked = true
			cancel()
		}
	}
	if _, isError := m.tool(cancelled, c, "commit", json.RawMessage(`{"amend":false,"message":"x"}`)); !isError || !asked || box.approved {
		t.Errorf("a different question was not put to the user: asked %v, approved %v", asked, box.approved)
	}
}
