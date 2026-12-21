package services

import (
	"context"
	"runtime"
	"strings"

	"git-client-mx/internal/toolchain"
)

// TestSuggestion is een voorstel voor het testcommando van een repository, afgeleid uit de
// projectbestanden in de hoofdwerkmap. Het is alleen een voorstel: de dialoog vult het in, en de
// gebruiker past het aan en slaat het zelf op. Zo bepaalt een repository nog steeds niet wat er op
// de machine draait.
type TestSuggestion struct {
	// Command is leeg als er niets te herkennen viel.
	Command string `json:"command"`
	// From zijn de bestanden waarop het voorstel steunt, zoals "package.json".
	From []string `json:"from"`
}

// SuggestTestCommand stelt een testcommando voor de repository in root voor, op basis van de
// projectbestanden in de hoofdwerkmap: PHP, Node, Go, .NET, Maven, Gradle, Python (pytest) en Rust.
// Alleen wat in de map zelf staat telt; een project in een submap, zoals frontend/, herkent het niet.
func (q *MergeQueue) SuggestTestCommand(ctx context.Context, root string) (TestSuggestion, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return TestSuggestion{}, err
	}

	return suggestTestCommand(rq.main, runtime.GOOS == "windows"), nil
}

// suggestTestCommand zet de testcommando's van de ecosystemen in dir achter elkaar, in de volgorde
// van toolchain.Detect. Een ecosysteem zonder herkenbare tests (Vite zonder test-script naast
// Laravel) telt niet mee.
func suggestTestCommand(dir string, windows bool) TestSuggestion {
	var steps, from []string
	for _, project := range toolchain.Detect(dir, windows) {
		if project.Test != "" {
			steps = append(steps, project.Test)
			from = append(from, project.Manifest)
		}
	}

	return TestSuggestion{Command: strings.Join(steps, " && "), From: from}
}
