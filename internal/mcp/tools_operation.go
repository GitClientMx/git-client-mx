package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// Een lopende merge, rebase, cherry-pick of revert afronden: doorgaan, de commit overslaan of afbreken. Zonder deze
// tools kan een agent na een conflict niet verder.
//
// Besluiten:
//   - Een eigen groep, standaard uit: de lopende bewerking kan ook van de gebruiker zijn, met zijn eigen oplossingen.
//   - Oplossen doet de agent in zijn bestanden en met stage_files. continue_operation weigert onopgeloste bestanden en
//     gestagede conflictmarkeringen.
//   - Afbreken en overslaan gooien werk weg: de vraag is als gevaarlijk gemarkeerd. Vóór het afbreken komt er een snapshot.
//   - Een bisect hoort bij bisect_stop.

const groupOperation = "operation"

// operationTools zijn er alleen met een OperationService.
func (t *Tools) operationTools() []tool {
	if t.services.Operations == nil {
		return nil
	}

	describe := func(name, description string, run func(context.Context, call) (any, error)) tool {
		return tool{
			Tool:  Tool{Name: name, Description: description + confirmNote2, InputSchema: schema(nil), Destructive: true},
			group: groupOperation,
			run:   run,
		}
	}

	return []tool{
		describe("continue_operation", "Continue the merge, rebase, cherry-pick or revert that is in progress (see get_status), after you resolved the "+
			"conflicts: edit the files, then stage_files them. A merge gets its default message. It refuses while files are still conflicted or "+
			"staged files still hold conflict markers. A rebase can stop again at the next commit; the answer says so.", t.continueOperation),
		describe("skip_commit", "Leave out the commit a rebase, cherry-pick or revert stopped at, and go on with the next one. "+
			"The changes of that commit are not applied.", t.skipCommit),
		describe("abort_operation", "Abort the merge, rebase, cherry-pick or revert that is in progress: everything goes back to how it was before. "+
			"Conflict resolutions made since are lost; a snapshot is taken first.", t.abortOperation),
	}
}

// runningOperation leest de status en weigert zonder bewerking die deze tools kennen.
func (t *Tools) runningOperation(ctx context.Context, c call) (services.Status, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return services.Status{}, err
	}

	status, err := t.services.Changes.Status(ctx, c.root)
	if err != nil {
		return services.Status{}, err
	}
	switch status.Operation.Kind {
	case services.OperationNone:
		return status, toolError("Nothing is in progress.")
	case services.OperationBisect:
		return status, toolError("A bisect is in progress; use bisect_mark or bisect_stop.")
	default:
		return status, nil
	}
}

// operationDetails zegt voor de vraag welke bewerking het is en bij welke commit hij staat.
func operationDetails(status services.Status) []string {
	op := status.Operation

	var details []string
	if op.Commit != "" {
		details = append(details, "At commit "+git.ShortHash(op.Commit)+": "+op.Subject)
	}
	if op.Total > 0 {
		details = append(details, fmt.Sprintf("Step %d of %d.", op.Step, op.Total))
	}

	return details
}

func (t *Tools) continueOperation(ctx context.Context, c call) (any, error) {
	status, err := t.runningOperation(ctx, c)
	if err != nil {
		return nil, err
	}

	kind := status.Operation.Kind
	staged, _, conflicted := split(status.Files)
	if len(conflicted) > 0 {
		return nil, toolError("Still conflicted; resolve and stage_files these first: " + strings.Join(paths(conflicted), ", "))
	}
	if err := t.requireNoMarkers(ctx, c.root); err != nil {
		return nil, err
	}

	details := operationDetails(status)
	if len(staged) > 0 {
		details = append(details, "", countFiles(len(staged))+" staged:")
		details = append(details, listPaths(paths(staged))...)
	}
	request := ConfirmRequest{Title: fmt.Sprintf("Continue the %s", kind), Details: details}

	return t.actGuarded(ctx, c, groupOperation, "continue_operation", request, t.stateGuard(c.root, stagedFingerprint, status), func() (any, error) {
		// Nog eens vlak voor het uitvoeren: de inhoud van een gestaged bestand zit niet in de vingerafdruk.
		if err := t.requireNoMarkers(ctx, c.root); err != nil {
			return nil, err
		}

		return t.afterStep(ctx, c.root, "continued the "+string(kind), t.services.Operations.Continue(ctx, c.root))
	})
}

func (t *Tools) skipCommit(ctx context.Context, c call) (any, error) {
	status, err := t.runningOperation(ctx, c)
	if err != nil {
		return nil, err
	}

	kind := status.Operation.Kind
	if kind == services.OperationMerge || kind == services.OperationApply {
		return nil, toolError(fmt.Sprintf("A %s has no commit to skip; continue or abort it.", kind))
	}

	request := ConfirmRequest{
		Title:   fmt.Sprintf("Skip this commit of the %s", kind),
		Details: append(operationDetails(status), "", "Its changes are not applied, and conflict resolutions for it are lost."),
		Danger:  true,
	}

	return t.actGuarded(ctx, c, groupOperation, "skip_commit", request, t.stateGuard(c.root, stagedFingerprint, status), func() (any, error) {
		return t.afterStep(ctx, c.root, "skipped the commit", t.services.Operations.Skip(ctx, c.root))
	})
}

func (t *Tools) abortOperation(ctx context.Context, c call) (any, error) {
	status, err := t.runningOperation(ctx, c)
	if err != nil {
		return nil, err
	}

	kind := status.Operation.Kind
	request := ConfirmRequest{
		Title:   fmt.Sprintf("Abort the %s", kind),
		Details: append(operationDetails(status), "", "Everything goes back to how it was before. Conflict resolutions made since are lost; a snapshot is taken first."),
		Danger:  true,
	}

	return t.actGuarded(ctx, c, groupOperation, "abort_operation", request, t.stateGuard(c.root, stagedFingerprint, status), func() (any, error) {
		if err := t.services.Operations.Abort(ctx, c.root); err != nil {
			return nil, err
		}

		return fmt.Sprintf("Done: aborted the %s.", kind), nil
	})
}

func (t *Tools) requireNoMarkers(ctx context.Context, root string) error {
	marked, err := t.services.Operations.StagedConflictMarkers(ctx, root)
	if err != nil {
		return err
	}
	if len(marked) > 0 {
		return toolError("These staged files still hold conflict markers; resolve them and stage_files again: " + strings.Join(marked, ", "))
	}

	return nil
}

// afterStep maakt van de uitkomst van doorgaan of overslaan een antwoord: stopt een rebase bij de volgende commit, dan
// is de stap wel gelukt.
func (t *Tools) afterStep(ctx context.Context, root, did string, stepErr error) (any, error) {
	var serviceErr *services.Error
	if errors.As(stepErr, &serviceErr) && serviceErr.Code == services.CodeEmptyStep {
		return nil, toolError("This commit adds nothing anymore; use skip_commit.")
	}
	conflicts := serviceErr != nil && serviceErr.Code == services.CodeConflict
	if stepErr != nil && !conflicts {
		return nil, stepErr
	}

	status, err := t.services.Changes.Status(ctx, root)
	if err != nil {
		return nil, err
	}
	if status.Operation.Kind == services.OperationNone {
		return fmt.Sprintf("Done: %s; it is finished.", did), nil
	}

	_, _, conflicted := split(status.Files)
	answer := fmt.Sprintf("Done: %s. The %s is still in progress", did, status.Operation.Kind)
	if len(conflicted) > 0 {
		answer += " with conflicts in: " + strings.Join(paths(conflicted), ", ")
	}

	return answer + ".", nil
}

func paths(files []fileChange) []string {
	result := make([]string, 0, len(files))
	for _, f := range files {
		result = append(result, f.Path)
	}

	return result
}
