package mcp

import (
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// Het auditlog houdt de laatste maxAudit acties bij. Een client die tegen een uitgezette groep blijft aanlopen, of steeds dezelfde geweigerde vraag
// stelt, zou die 200 regels vullen en de echte geschiedenis wegduwen. Daarom worden dezelfde aanvragen die niet doorgingen, achter elkaar, één regel
// met een teller.
//
// Besluiten:
//   - Alleen wat niet doorging: een uitgevoerde actie (done) is elke keer een eigen regel, want elke keer is er iets gebeurd.
//   - "Dezelfde" is: dezelfde client, tool, repository, titel, tekst van de client, uitkomst en fout. Een andere titel (andere bestanden, een ander bericht) is een andere
//     aanvraag. Alleen de nieuwste regel telt: een andere aanvraag ertussen breekt de reeks.
//   - Een reeks loopt door zolang elke herhaling binnen auditRepeatWindow van de vorige komt; de tijd van de regel is die van de laatste.
//   - Het slog-regeltje per aanroep (Endpoint.Audit) blijft staan: de teller is voor het log in de app, niet voor het logbestand van de app.

// maxAuditText: zoveel tekens van de tekst van de client bewaart het auditlog: een reactie op een issue past er helemaal in
// (maxIssueText), een lange beschrijving van een request (maxRequestText) wordt ingekort. Met maxAudit regels blijft het log klein.
const maxAuditText = 2000

// auditQuote is ConfirmRequest.Quote voor het auditlog: zonder geheimen, ook die van meer regels, en daarna ingekort.
func auditQuote(request ConfirmRequest) string {
	return textutil.Clip(redact.Secrets(request.Quote), maxAuditText)
}

// auditRepeatWindow is hoe lang na een aanvraag een gelijke herhaling er nog bij komt.
const auditRepeatWindow = 10 * time.Minute

// repeats zegt of entry dezelfde aanvraag is als previous, en die niet doorging.
func repeats(previous, entry AuditEntry) bool {
	if entry.Outcome == OutcomeDone || entry.At.Before(previous.At) || entry.At.Sub(previous.At) > auditRepeatWindow {
		return false
	}

	return previous.Outcome == entry.Outcome && previous.Client == entry.Client && previous.Tool == entry.Tool &&
		previous.Repository == entry.Repository && previous.Title == entry.Title && previous.Detail == entry.Detail &&
		previous.Quote == entry.Quote
}

// recorded geeft de lijst (nieuwste eerst) met entry erbij: bij de nieuwste regel als het een herhaling is, anders als nieuwe regel.
func recorded(list []AuditEntry, entry AuditEntry) []AuditEntry {
	entry.Count = max(entry.Count, 1)

	if len(list) > 0 && repeats(list[0], entry) {
		merged := list[0]
		merged.Count = max(merged.Count, 1) + entry.Count
		merged.At = entry.At

		return append([]AuditEntry{merged}, list[1:]...)
	}

	return append([]AuditEntry{entry}, list...)
}
