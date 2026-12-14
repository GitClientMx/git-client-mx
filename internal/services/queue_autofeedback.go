package services

import (
	"context"
	"fmt"
	"time"
)

// De wachtrij geeft een agent zijn fout vanzelf door (roadmap 22, de instelling per repository).
// Faalt de proef-merge op een test of een conflict, dan doet de app wat Send to agent doet, zonder
// dat de gebruiker erop klikt: de opdracht gaat naar de Claude Code van de agent in een terminal
// van de app. Om te voorkomen dat een agent eindeloos rondjes draait, geldt per item een maximum
// aantal pogingen, en gaat er alleen een opdracht als de agent sinds de vorige keer weer done
// meldde (of de gebruiker hem opnieuw in de rij zette).

const (
	// DefaultAutoFeedback is het aantal pogingen dat de frontend voorstelt bij het aanzetten.
	DefaultAutoFeedback = 2
	// MaxAutoFeedback is het hoogste aantal pogingen dat de instelling toelaat.
	MaxAutoFeedback = 10
)

// AutoFeedbackSettings bewaart per repository hoe vaak de wachtrij een fout vanzelf doorgeeft; in
// de desktop-app de instellingen. De implementatie van TestCommands hoeft dit niet te kennen: dan
// is het uit.
type AutoFeedbackSettings interface {
	AutoFeedbackAttempts(repository string) (int, error)
	SetAutoFeedbackAttempts(repository string, attempts int) error
}

// AutoFeedback is het maximum aantal keren dat de wachtrij de agent van de repository in root een
// fout vanzelf doorgeeft; 0 is uit.
func (q *MergeQueue) AutoFeedback(ctx context.Context, root string) (int, error) {
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return 0, err
	}

	return q.autoAttempts(rq.main), nil
}

// SetAutoFeedback bewaart het maximum aantal keren (0 tot MaxAutoFeedback; 0 zet het uit). Een
// teller die al loopt, blijft staan: de grens geldt direct.
func (q *MergeQueue) SetAutoFeedback(ctx context.Context, root string, attempts int) error {
	if attempts < 0 || attempts > MaxAutoFeedback {
		return invalidArgument(fmt.Sprintf("the number of attempts is between 0 and %d", MaxAutoFeedback))
	}
	rq, _, err := q.queueOf(ctx, root)
	if err != nil {
		return err
	}
	settings, ok := q.tests.(AutoFeedbackSettings)
	if !ok {
		return &Error{Code: CodeUnsupported, Detail: "sending feedback automatically is only possible in the desktop app"}
	}
	if err := settings.SetAutoFeedbackAttempts(rq.main, attempts); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	q.changed(rq)

	return nil
}

// autoAttempts is het maximum voor de repository met hoofdwerkmap main; zonder instellingen 0.
func (q *MergeQueue) autoAttempts(main string) int {
	settings, ok := q.tests.(AutoFeedbackSettings)
	if !ok {
		return 0
	}
	attempts, err := settings.AutoFeedbackAttempts(main)
	if err != nil {
		return 0
	}

	return min(max(attempts, 0), MaxAutoFeedback)
}

// autoFeedbackPrompt is de opdracht die de wachtrij vanzelf geeft: alleen voor een conflict of
// een falende test. De smells en de review niet: een review is niet stabiel genoeg om een agent
// vanzelf mee op te sturen, en een smell vraagt eerst een oordeel van de gebruiker. Leeg als er
// niets te herstellen is.
func autoFeedbackPrompt(item QueueItem, base, id string) string {
	if item.State != QueueConflict && item.State != QueueFailed {
		return ""
	}
	item.Smells, item.Review = nil, nil

	return feedbackPrompt(item, base, id)
}

// autoFeedbackDue zegt of de wachtrij het item entry nu vanzelf aan zijn agent doorgeeft, en legt
// die poging dan vast. Alleen onder q.mu aanroepen.
func (q *MergeQueue) autoFeedbackDue(entry *queueEntry, attempts int) bool {
	if attempts <= 0 || !entry.fresh || entry.sent >= attempts {
		return false
	}
	if autoFeedbackPrompt(entry.item, "the base branch", "") == "" {
		return false
	}
	entry.fresh = false
	entry.sent++
	// Wacht de agent al met wait_for_queue_event, dan krijgt hij de uitslag daar (claimRepair): een opdracht in zijn terminal erbij
	// zou hem twee keer aan het werk zetten. Alleen onder q.mu, net als q.waiters.
	entry.handed = q.waiters[pathKey(entry.item.Path)] > 0

	return true
}

// sendAuto geeft de agent van entry de opdracht, in een terminal van de app. Lukt dat niet, omdat
// de agent daar niet draait of Claude Code de opdracht niet aannam, dan telt de poging niet: de
// gebruiker ziet de fout op de kaart en kan zelf Send to agent kiezen.
func (q *MergeQueue) sendAuto(rq *repoQueue, entry *queueEntry, generation int) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	q.mu.Lock()
	root, item, handed := rq.root, entry.item, entry.handed
	q.mu.Unlock()

	// De wachtende agent haalt de uitslag zelf op; de poging telt, en er gaat niets naar zijn terminal.
	if handed {
		return
	}

	sent := false
	if base, err := q.workspace.git.Head(ctx, root); err == nil && q.worktrees != nil && q.worktrees.terminals != nil {
		id := feedbackID()
		if prompt := autoFeedbackPrompt(item, base.Branch, id); prompt != "" {
			_, sent = q.worktrees.terminals.submit(item.Path, prompt, "request "+id)
		}
	}

	q.mu.Lock()
	if !sent {
		entry.sent--
		entry.fresh = entry.fresh || entry.generation == generation
	}
	q.mu.Unlock()
	q.announce(rq)
}
