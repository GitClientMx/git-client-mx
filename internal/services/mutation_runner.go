package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// Mutaties buiten Go (roadmap 119): elke mutant draait het hele testcommando van de wachtrij, in een proef-worktree op de
// kop van de branch, in dezelfde omgeving als de wachtrij (ook WSL, met de caches van de blijvende proef-worktree). Eerst
// draait de suite één keer zonder mutatie: faalt hij dan al, dan zegt een mutatie niets. Bij een testvangnet schrijft die
// eerste run ook de dekkingsrapporten, zodat de mutaties op app-regels komen die een test uitvoert.

// textRunner draait het testcommando voor de mutaties buiten Go.
type textRunner struct {
	q       *MergeQueue
	env     settings.TestEnvironment
	lease   trialLease
	command string
	// warm: de caches in de proef-worktree zijn er, na de eerste run. ran: baseline draaide al.
	warm, ran bool
	// verdict is de uitkomst zonder mutatie: leeg als de suite slaagde, anders MutationFailing, MutationTimedOut of
	// MutationUntested; detail zegt waarom.
	verdict, detail string
	// timeout is hoe lang één mutant mag duren: ruim boven de duur zonder mutatie.
	timeout time.Duration
}

// openText maakt de proef-worktree op head klaar; zonder testcommando komt er een runner die alles untested noemt.
func (s *MutationService) openText(ctx context.Context, root, head string) (*textRunner, error) {
	q := s.queue
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return nil, err
	}
	command, err := q.testCommand(main)
	if err != nil {
		return nil, err
	}
	t := &textRunner{q: q, command: command, timeout: mutationTimeout}
	if command == "" {
		t.verdict, t.detail = MutationUntested, "the merge queue has no test command"

		return t, nil
	}
	if t.env, err = q.testEnvironment(main); err != nil {
		return nil, err
	}
	if t.env.WSL {
		if err := q.wslReady(ctx, t.env.Distro); err != nil {
			return nil, err
		}
	}
	if t.lease, err = q.leaseTrial(ctx, t.env, main, root, head); err != nil {
		return nil, err
	}

	return t, nil
}

// release geeft de proef-worktree terug.
func (t *textRunner) release() {
	if t != nil && t.lease.release != nil {
		t.lease.release()
	}
}

// run draait het testcommando, hoogstens timeout, en schrijft wat reports noemt terug in de proef-worktree.
func (t *textRunner) run(ctx context.Context, timeout time.Duration, reports ...string) (code int, output string, timedOut bool) {
	out := &tailWriter{limit: mutationOutputLimit}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var err error
	if t.lease.persistent {
		code, err = t.q.runPersistentIn(runCtx, t.env, t.lease.dir, t.command, out, t.lease.keptCaches || t.warm, reports...)
	} else {
		code, err = t.q.runTrialIn(runCtx, t.env, t.lease.dir, t.command, out, reports...)
	}
	t.warm = true
	timedOut = errors.Is(runCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil
	if err != nil && code == 0 {
		code = -1
	}

	return code, out.String(), timedOut
}

// baseline draait de suite zonder mutatie, met de rapporten van coverage als die er is, en zet verdict en timeout.
func (t *textRunner) baseline(ctx context.Context, coverage *coverageRun) {
	if t.verdict != "" || t.ran {
		return
	}
	t.ran = true
	var reports []string
	if coverage != nil {
		coverage.prepare(t.lease.dir)
		reports = coverage.reports
	}
	start := time.Now()
	code, out, timedOut := t.run(ctx, mutationTotalTimeout, reports...)
	took := time.Since(start)
	if coverage != nil {
		coverage.read(t.lease.dir)
	}
	switch {
	case ctx.Err() != nil:
	case timedOut:
		t.verdict, t.detail = MutationTimedOut, "the tests are too slow without any mutation"
	case code != 0:
		t.verdict, t.detail = MutationFailing, "the tests already fail without a mutation: "+lineWith(out, "fail")
	}
	t.timeout = max(mutationTimeout, 2*took+30*time.Second)
}

// try draait de suite met de mutatie van site.
func (t *textRunner) try(ctx context.Context, site mutationSite) MutationResult {
	result := MutationResult{File: site.File, Line: site.Line, Original: textutil.ClipBytes(site.Original, 60), Replacement: textutil.ClipBytes(site.Replacement, 60), Snippet: site.Snippet}
	if t.verdict != "" {
		result.Outcome, result.Detail = t.verdict, t.detail

		return result
	}

	file, err := joinReadable(t.lease.dir, site.File)
	if err != nil {
		result.Outcome, result.Detail = MutationUntested, err.Error()

		return result
	}
	original, err := os.ReadFile(file)
	if err != nil {
		result.Outcome, result.Detail = MutationUntested, "could not read the file"

		return result
	}
	mutated, err := applyMutation(original, site)
	if err != nil {
		result.Outcome, result.Detail = MutationUntested, err.Error()

		return result
	}
	if err := os.WriteFile(file, mutated, 0o600); err != nil {
		result.Outcome, result.Detail = MutationUntested, "could not write the mutation"

		return result
	}
	// Terugzetten ook bij afbreken: de volgende mutatie moet van het origineel uitgaan.
	defer func() {
		if err := os.WriteFile(file, original, 0o600); err != nil {
			slog.Warn("mutation check: restoring a file failed", "file", site.File, "error", err)
		}
	}()

	start := time.Now()
	code, out, timedOut := t.run(ctx, t.timeout)
	result.DurationMs = time.Since(start).Milliseconds()

	switch {
	case ctx.Err() != nil:
	case timedOut:
		result.Outcome, result.Detail = MutationTimedOut, fmt.Sprintf("the tests did not finish in %s", t.timeout.Round(time.Second))
	case code == 0:
		result.Outcome = MutationSurvived
	case compileError.MatchString(out):
		result.Outcome, result.Detail = MutationNotCompiling, textutil.Clip(compileError.FindString(out), 200)
	default:
		result.Outcome, result.Detail = MutationKilled, firstFailure(out)
	}

	return result
}

// firstFailure is de eerste regel die een falende test noemt, in de woorden van de gangbare runners.
func firstFailure(out string) string {
	for _, needle := range []string{"FAIL", "✗", "×", "Failed", "failed", "Error"} {
		if line := lineWith(out, needle); line != "" {
			return line
		}
	}

	return ""
}
