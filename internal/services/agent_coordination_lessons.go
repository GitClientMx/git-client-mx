package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Een les op het moment dat het speelt: gaat een agent een bestand veranderen waarover de gebruiker eerder iets zei, dan hoort hij
// dat in hetzelfde antwoord. Niet bij de start: daar zou de app uit de opdracht moeten raden wat erbij hoort.
//
// Alleen wat de gebruiker zelf zei of aanwees. De regels die de wachtrij bij een smell bewaart, schreef een eerdere agent; die gaan
// niet mee (zie get_lessons als een agent ze wil zien).

const (
	// maxLessonScatter is over hoeveel bestanden een branch hoogstens ging om wat de gebruiker erover zei nog bij één ervan te
	// laten horen.
	maxLessonScatter = 10
	// maxFileLessons is hoeveel lessen één bewerking hoogstens meekrijgt, de nieuwste eerst.
	maxFileLessons = 3
	// maxLessonWords is hoeveel tekens van de woorden van de gebruiker meegaan; get_lessons geeft alles.
	maxLessonWords = 300
)

// lessonsAbout is wat de gebruiker eerder over file zei en de agent in terminal id nog niet hoorde. Elke les gaat één keer naar
// een agent, ook als hij bij meer bestanden hoort.
func (c *coordinator) lessonsAbout(ctx context.Context, id, root, file string) []string {
	// De LessonService komt na de coördinator aan de wachtrij; daarom hier pas opzoeken.
	if c.queue == nil || c.queue.lessons == nil {
		return nil
	}
	events, err := c.queue.lessons.Events(ctx, root)
	if err != nil {
		slog.Warn("coordination", "action", "lessons about a file", "error", err)

		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var facts []string
	for _, event := range slices.Backward(events) {
		key := id + "\x00" + event.ID
		fact := lessonFact(event, file)
		if fact == "" || c.told[key] {
			continue
		}
		c.told[key] = true
		// Ook wat boven het maximum valt telt als gehoord: anders druppelen oudere lessen na bij elke volgende bewerking.
		if len(facts) < maxFileLessons {
			facts = append(facts, fact)
		}
	}

	return facts
}

// lessonFact is de zin over event voor wie file gaat veranderen; leeg als de gebruiker er niets over zei.
func lessonFact(event settings.LessonEvent, file string) string {
	if !containsFile(event.Files, file) {
		return ""
	}
	words := fmt.Sprintf("%q", textutil.Cut(redact.Secrets(event.Note), maxLessonWords))

	// Bij een bestand buiten de opdracht heeft de gebruiker het zelf aangewezen, ook zonder woorden.
	if event.Kind == LessonScope {
		fact := fmt.Sprintf("Earlier work: the user marked the change to %s in %s as outside the request", quotedName(file), quotedName(event.Branch))
		if event.Note != "" {
			fact += " and wrote: " + words
		}

		return fact + "."
	}
	if event.Note == "" || len(event.Files) > maxLessonScatter {
		return ""
	}

	switch event.Kind {
	case LessonRejected:
		return fmt.Sprintf("Earlier work: the user rejected %s, which changed %s, and wrote: %s.", quotedName(event.Branch), quotedName(file), words)
	case LessonRepair:
		return fmt.Sprintf("Earlier work: the user sent %s, which changed %s, back for repair and wrote: %s.", quotedName(event.Branch), quotedName(file), words)
	case LessonComment:
		return fmt.Sprintf("Earlier work: the user commented on %s, which changed %s: %s.", quotedName(event.Branch), quotedName(file), words)
	default:
		return ""
	}
}
