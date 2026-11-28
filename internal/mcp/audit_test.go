package mcp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"git-client-mx/internal/settings"
)

var auditStart = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// auditEndpoint is een endpoint met een eigen map, voor het auditlog.
func auditEndpoint(t *testing.T, dir string) *Endpoint {
	t.Helper()

	return NewEndpoint(Options{Settings: settings.NewStore(filepath.Join(dir, "s.json")), Dir: dir, Token: NewToken()})
}

func auditEntry(outcome string, minutes int) AuditEntry {
	return AuditEntry{
		At: auditStart.Add(time.Duration(minutes) * time.Minute), Client: "claude-code", Tool: "stage_files", Repository: "demo", Title: "Stage 2 files", Outcome: outcome,
	}
}

func TestRepeatedRequestsThatDidNotGoThroughBecomeOneLineWithACount(t *testing.T) {
	t.Parallel()

	for _, outcome := range []string{OutcomeDisabled, OutcomeRefused, OutcomeNoAnswer, OutcomeFailed} {
		endpoint := auditEndpoint(t, t.TempDir())
		for minute := range 5 {
			endpoint.Audit(auditEntry(outcome, minute))
		}

		log := NewEndpointService(endpoint).AuditLog(context.Background())
		if len(log) != 1 || log[0].Count != 5 || log[0].Outcome != outcome {
			t.Errorf("%s: %+v, verwacht één regel met teller 5", outcome, log)

			continue
		}
		// De tijd is die van de laatste herhaling: zo ziet de gebruiker wanneer het voor het laatst gebeurde.
		if want := auditStart.Add(4 * time.Minute); !log[0].At.Equal(want) {
			t.Errorf("%s: tijd %s, verwacht %s", outcome, log[0].At, want)
		}
	}
}

// Een uitgevoerde actie is elke keer iets dat gebeurde: dat worden nooit één regel.
func TestDoneActionsAreNeverMerged(t *testing.T) {
	t.Parallel()

	endpoint := auditEndpoint(t, t.TempDir())
	for minute := range 4 {
		endpoint.Audit(auditEntry(OutcomeDone, minute))
	}

	log := NewEndpointService(endpoint).AuditLog(context.Background())
	if len(log) != 4 {
		t.Fatalf("%d regels, verwacht 4: %+v", len(log), log)
	}
	for _, entry := range log {
		if entry.Count != 1 {
			t.Errorf("teller %d bij een uitgevoerde actie", entry.Count)
		}
	}
}

// Alleen dezelfde aanvraag telt als herhaling, en alleen als hij de nieuwste regel herhaalt.
func TestOnlyTheSameRequestRightAfterItIsARepeat(t *testing.T) {
	t.Parallel()

	for name, other := range map[string]func(AuditEntry) AuditEntry{
		"een andere client":     func(e AuditEntry) AuditEntry { e.Client = "andere-client"; return e },
		"een andere tool":       func(e AuditEntry) AuditEntry { e.Tool = "unstage_files"; return e },
		"een andere repository": func(e AuditEntry) AuditEntry { e.Repository = "elders"; return e },
		"een andere titel":      func(e AuditEntry) AuditEntry { e.Title = "Stage 3 files"; return e },
		"een andere uitkomst":   func(e AuditEntry) AuditEntry { e.Outcome = OutcomeRefused; return e },
		"een andere fout":       func(e AuditEntry) AuditEntry { e.Detail = "iets anders"; return e },
		"na het venster":        func(e AuditEntry) AuditEntry { e.At = e.At.Add(auditRepeatWindow + time.Minute); return e },
	} {
		endpoint := auditEndpoint(t, t.TempDir())
		first := auditEntry(OutcomeDisabled, 0)
		endpoint.Audit(first)
		endpoint.Audit(other(first))

		if log := NewEndpointService(endpoint).AuditLog(context.Background()); len(log) != 2 {
			t.Errorf("%s: %d regels, verwacht 2: %+v", name, len(log), log)
		}
	}

	// Een andere aanvraag ertussen breekt de reeks: A, B, A is drie regels, geen twee.
	endpoint := auditEndpoint(t, t.TempDir())
	a, b := auditEntry(OutcomeDisabled, 0), auditEntry(OutcomeDisabled, 1)
	b.Title = "Commit"
	endpoint.Audit(a)
	endpoint.Audit(b)
	a.At = auditStart.Add(2 * time.Minute)
	endpoint.Audit(a)
	if log := NewEndpointService(endpoint).AuditLog(context.Background()); len(log) != 3 {
		t.Errorf("A, B, A gaf %d regels: %+v", len(log), log)
	}

	// Een tijd die terugloopt (de klok, of een oud log) voegt niets samen met een nieuwere regel.
	endpoint = auditEndpoint(t, t.TempDir())
	endpoint.Audit(auditEntry(OutcomeDisabled, 5))
	endpoint.Audit(auditEntry(OutcomeDisabled, 1))
	if log := NewEndpointService(endpoint).AuditLog(context.Background()); len(log) != 2 {
		t.Errorf("een terugvallende tijd gaf %d regels: %+v", len(log), log)
	}
}

// Een reeks loopt door zolang elke herhaling binnen het venster van de vorige komt, ook als de eerste al lang geleden was.
func TestARunKeepsGoingWhileEachRepeatIsCloseToThePreviousOne(t *testing.T) {
	t.Parallel()

	endpoint := auditEndpoint(t, t.TempDir())
	for minute := 0; minute <= 40; minute += 8 {
		endpoint.Audit(auditEntry(OutcomeDisabled, minute))
	}

	log := NewEndpointService(endpoint).AuditLog(context.Background())
	if len(log) != 1 || log[0].Count != 6 {
		t.Errorf("zes herhalingen van 8 minuten gaven %+v, verwacht één regel met teller 6", log)
	}
}

// Een client die blijft aanlopen, veegt het log niet leeg: dat was de reden voor de teller.
func TestAClientThatKeepsTryingDoesNotPushTheHistoryOut(t *testing.T) {
	t.Parallel()

	endpoint := auditEndpoint(t, t.TempDir())
	for minute := range 5 {
		done := auditEntry(OutcomeDone, minute)
		done.Title = "Commit " + string(rune('a'+minute))
		endpoint.Audit(done)
	}
	for second := range 3 * maxAudit {
		spam := auditEntry(OutcomeDisabled, 10)
		spam.At = spam.At.Add(time.Duration(second) * time.Second)
		endpoint.Audit(spam)
	}

	log := NewEndpointService(endpoint).AuditLog(context.Background())
	if len(log) != 6 || log[0].Count != 3*maxAudit {
		t.Fatalf("%d regels, de nieuwste met teller %d: verwacht 6 regels, teller %d", len(log), log[0].Count, 3*maxAudit)
	}
}

// Het log houdt hooguit maxAudit regels, ook met tellers.
func TestTheLogStaysWithinItsLimit(t *testing.T) {
	t.Parallel()

	endpoint := auditEndpoint(t, t.TempDir())
	for i := range maxAudit + 50 {
		entry := auditEntry(OutcomeDone, i)
		entry.Title = "Actie " + string(rune('A'+i%26)) + string(rune('a'+i/26))
		endpoint.Audit(entry)
	}

	if log := NewEndpointService(endpoint).AuditLog(context.Background()); len(log) != maxAudit {
		t.Errorf("%d regels, verwacht %d", len(log), maxAudit)
	}
}

// De teller overleeft het opslaan: een nieuw endpoint op dezelfde map leest hem terug, en een regel van vóór de teller telt als één.
func TestTheCountSurvivesSavingAndAnOldLogCountsAsOne(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	endpoint := auditEndpoint(t, dir)
	for minute := range 3 {
		endpoint.Audit(auditEntry(OutcomeRefused, minute))
	}

	again := NewEndpointService(auditEndpoint(t, dir)).AuditLog(context.Background())
	if len(again) != 1 || again[0].Count != 3 {
		t.Fatalf("na het terugladen: %+v", again)
	}

	// Een log van vóór de teller: Count is 0. De volgende herhaling telt het als één regel en komt op 2, niet op 1.
	old := auditEndpoint(t, t.TempDir())
	legacy := auditEntry(OutcomeDisabled, 0)
	old.audit = []AuditEntry{legacy}
	old.Audit(auditEntry(OutcomeDisabled, 1))
	if log := NewEndpointService(old).AuditLog(context.Background()); len(log) != 1 || log[0].Count != 2 {
		t.Errorf("een regel van vóór de teller: %+v, verwacht teller 2", log)
	}
}
