package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/textutil"
)

// De acties voor de assistent in de app. Dezelfde tools als voor een MCP-client, met dezelfde bewakingen (de controle na de
// vraag, de vingerafdrukken, het auditlog), maar met twee verschillen die in actGuarded zitten: de groepen die aan staan zijn die
// van de assistent, en de vraag gaat niet naar het venster van het endpoint maar naar het plan van het gesprek.

// assistantRun hangt aan de context van een aanroep voor de assistent.
type assistantRun struct {
	// actions zijn de groepen die de assistent mag gebruiken (niet die van de MCP-clients).
	actions settings.MCPActions
	// confirm beantwoordt de vraag van de tool; nil bij een proefaanroep.
	confirm func(ctx context.Context, request ConfirmRequest) (bool, error)
	// dry: alleen de vraag opvragen, niets uitvoeren; request is dan wat de tool zou vragen.
	dry     bool
	request ConfirmRequest
}

type assistantRunKey struct{}

func assistantRunOf(ctx context.Context) *assistantRun {
	run, _ := ctx.Value(assistantRunKey{}).(*assistantRun)

	return run
}

// errDryRun is wat actGuarded teruggeeft bij een proefaanroep, nadat het de vraag bewaarde.
var errDryRun = errors.New("dry run")

// PreviewProblem is waarom een stap niet getoond kon worden. Soft: een voorwaarde die nog niet geldt omdat een eerdere stap van
// het plan hem pas vervult (een commit na het stagen); de stap blijft dan in het plan zonder voorbeeld. Anders klopt de stap zelf niet.
type PreviewProblem struct {
	Text string
	Soft bool
}

// softCodes zijn de fouten van een service die bij een proefaanroep nog kunnen verdwijnen door een stap die eerder in het plan staat.
var softCodes = []string{services.CodeNothingToCommit, services.CodeNothingToStash}

// ActionsForAssistant zijn de acties die de assistent aan Claude aanbiedt: van de groepen die in actions aan staan. Ze draaien alleen
// als stap van een goedgekeurd plan.
func (t *Tools) ActionsForAssistant(actions settings.MCPActions) []Tool {
	var list []Tool
	for _, item := range t.tools {
		if item.group != "" && !notForAssistant[item.Name] && allowed(actions, item.group) {
			list = append(list, item.Tool)
		}
	}

	return list
}

// actionOf zoekt een actie die de assistent mag gebruiken.
func (t *Tools) actionOf(name string, actions settings.MCPActions) (tool, bool) {
	index := slices.IndexFunc(t.tools, func(item tool) bool {
		return item.Name == name && item.group != "" && !notForAssistant[name] && allowed(actions, item.group)
	})
	if index < 0 {
		return tool{}, false
	}

	return t.tools[index], true
}

// PreviewForAssistant geeft wat de tool de gebruiker zou vragen, zonder iets uit te voeren: de titel en de regels voor het plan.
func (t *Tools) PreviewForAssistant(ctx context.Context, root, name string, args json.RawMessage, actions settings.MCPActions) (ConfirmRequest, *PreviewProblem) {
	item, ok := t.actionOf(name, actions)
	if !ok {
		return ConfirmRequest{}, &PreviewProblem{Text: "Unknown or turned-off action: " + textutil.Cut(name, 100)}
	}
	if root == "" {
		return ConfirmRequest{}, &PreviewProblem{Text: "No repository is open."}
	}

	run := &assistantRun{actions: actions, dry: true}
	_, err := item.run(context.WithValue(ctx, assistantRunKey{}, run), call{client: "assistant", root: root, args: args})
	if errors.Is(err, errDryRun) {
		return run.request, nil
	}
	if err == nil {
		// Een tool die zonder vraag klaar is, is niet getoond: geen stap die het plan kan beschrijven.
		return ConfirmRequest{}, &PreviewProblem{Text: name + " did not ask for confirmation, so it cannot be part of a plan."}
	}

	var serviceErr *services.Error
	var precondition preconditionError
	soft := errors.As(err, &precondition) || (errors.As(err, &serviceErr) && slices.Contains(softCodes, serviceErr.Code))

	return ConfirmRequest{}, &PreviewProblem{Text: describe(err), Soft: soft}
}

// PerformForAssistant voert een actie uit. De vraag van de tool gaat naar confirm; de bewakingen van de tool blijven gelden.
func (t *Tools) PerformForAssistant(ctx context.Context, root, name string, args json.RawMessage, actions settings.MCPActions, confirm func(context.Context, ConfirmRequest) (bool, error)) (string, bool) {
	item, ok := t.actionOf(name, actions)
	if !ok {
		return "Unknown or turned-off action: " + textutil.Cut(name, 100), true
	}

	run := &assistantRun{actions: actions, confirm: confirm}
	outcome := t.callIn(context.WithValue(ctx, assistantRunKey{}, run), root, "assistant", item, args)

	return outcome.Text, outcome.IsError
}

// ForAssistant, CallForAssistant en de rest van het endpoint, voor main.

// ActionsForAssistant geeft de acties voor de assistent (zie Tools.ActionsForAssistant).
func (e *Endpoint) ActionsForAssistant(actions settings.MCPActions) []Tool {
	return e.tools.ActionsForAssistant(actions)
}

// PreviewForAssistant geeft wat een actie zou vragen, zonder iets uit te voeren (zie Tools.PreviewForAssistant).
func (e *Endpoint) PreviewForAssistant(ctx context.Context, root, name string, args json.RawMessage, actions settings.MCPActions) (ConfirmRequest, *PreviewProblem) {
	return e.tools.PreviewForAssistant(ctx, root, name, args, actions)
}

// PerformForAssistant voert een actie uit, met de vraag van de tool naar confirm (zie Tools.PerformForAssistant).
func (e *Endpoint) PerformForAssistant(ctx context.Context, root, name string, args json.RawMessage, actions settings.MCPActions, confirm func(context.Context, ConfirmRequest) (bool, error)) (string, bool) {
	return e.tools.PerformForAssistant(ctx, root, name, args, actions, confirm)
}
