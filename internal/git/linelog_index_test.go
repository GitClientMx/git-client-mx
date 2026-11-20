package git

import (
	"context"
	"testing"
)

// Een regel die in de werkmap weg is maar in de index nog staat, heeft alleen een oude kant, en die
// is de index. Staat er ook iets gestaged, dan verschuiven de nummers: IndexLinesAtHead rekent ze
// naar HEAD om, en een regel die zelf gestaged is, heeft niets in HEAD.
func TestIndexLinesAtHead(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	if _, _, ok, err := runner.IndexLinesAtHead(ctx, dir, "a.txt", 1, 1); err != nil || ok {
		t.Errorf("without HEAD: ok %v, err %v", ok, err)
	}

	commit(t, dir, "a.txt", "een\ntwee\ndrie\nvier\n")

	// Gestaged: een regel erbij bovenaan. Daarna is in de werkmap "drie" weg.
	write(t, dir, "a.txt", "nul\neen\ntwee\ndrie\nvier\n")
	git(t, dir, "add", "a.txt")
	write(t, dir, "a.txt", "nul\neen\ntwee\nvier\n")

	// In de index is "drie" regel 4; in HEAD regel 3.
	start, end, ok, err := runner.IndexLinesAtHead(ctx, dir, "a.txt", 4, 4)
	if err != nil || !ok || start != 3 || end != 3 {
		t.Errorf("index 4 → %d-%d %v %v, want 3-3", start, end, ok, err)
	}

	// "twee" tot "vier" in de index is regel 3 tot 5, in HEAD 2 tot 4.
	if start, end, ok, err = runner.IndexLinesAtHead(ctx, dir, "a.txt", 3, 5); err != nil || !ok || start != 2 || end != 4 {
		t.Errorf("index 3-5 → %d-%d %v %v, want 2-4", start, end, ok, err)
	}

	// "nul" is zelf gestaged: geen geschiedenis.
	if _, _, ok, err = runner.IndexLinesAtHead(ctx, dir, "a.txt", 1, 1); err != nil || ok {
		t.Errorf("staged line: ok %v, err %v", ok, err)
	}

	// Niets gestaged: de index is HEAD, dezelfde regels.
	commit(t, dir, "b.txt", "x\ny\n")

	if start, end, ok, err = runner.IndexLinesAtHead(ctx, dir, "b.txt", 1, 2); err != nil || !ok || start != 1 || end != 2 {
		t.Errorf("nothing staged: %d-%d %v %v", start, end, ok, err)
	}
}
