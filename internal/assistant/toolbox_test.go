package assistant

import (
	"context"
	"encoding/json"
	"testing"
)

type fakeToolbox struct {
	specs []ToolSpec
	roots []string
	reply string
}

func (f *fakeToolbox) Tools() []ToolSpec { return f.specs }

func (f *fakeToolbox) Call(_ context.Context, root, _ string, _ json.RawMessage) (string, bool) {
	f.roots = append(f.roots, root)

	return f.reply, false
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
	if want := []string{"git", "propose_plan", "get_hotspots", "who_edits"}; len(names) != len(want) || names[2] != want[2] || names[3] != want[3] {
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
