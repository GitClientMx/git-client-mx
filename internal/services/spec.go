package services

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"git-client-mx/internal/textutil"
)

// Spec eerst (101): een opdracht die begint met "# Spec: <titel>" en een kopje "## Acceptance criteria" heeft. Claude
// schrijft hem (assistant, PreviewSpec), de gebruiker past hem aan en start zelf een agent. CreateAgents bewaart hem
// dan bij de branch: de criteria worden de controlestappen (98) en de spec de intentie in het merge-dossier (67).
// Er gaat niets naar de bestanden van de repository of naar CLAUDE.md.

const (
	// MaxSpec is de langste spec in tekens; de rest van MaxAgentTask blijft vrij voor wat de gebruiker erbij zet.
	MaxSpec = 5000
	// SpecPrefix begint de eerste regel van een spec.
	SpecPrefix = "# Spec: "
	// SpecHeading is het kopje boven de criteria.
	SpecHeading = "## Acceptance criteria"
)

// criterionMark is het opsommingsteken voor een criterium, met een eventueel vinkvakje.
var criterionMark = regexp.MustCompile(`^(?:[-*]|\d+[.)])\s+(?:\[[ xX]\]\s*)?`)

// SpecCriteria geeft de acceptatiecriteria van een spec: de opsomming onder SpecHeading, tot het volgende kopje.
// Zonder SpecPrefix op de eerste regel is de tekst geen spec en is het resultaat leeg.
func SpecCriteria(text string) []string {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	if !strings.HasPrefix(lines[0], SpecPrefix) {
		return nil
	}

	var criteria []string
	inside := false
	for _, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			inside = strings.EqualFold(line, SpecHeading)

			continue
		}
		mark := criterionMark.FindString(line)
		if !inside || mark == "" {
			continue
		}
		if criterion := strings.TrimSpace(line[len(mark):]); criterion != "" {
			criteria = append(criteria, criterion)
		}
	}

	return criteria
}

// savedSpec is wat er per branch bewaard wordt.
type savedSpec struct {
	Spec string `json:"spec"`
}

func specKey(branch string) string { return "spec:" + branch }

// saveSpecs bewaart de spec bij elke branch, of vergeet een oude als de opdracht geen spec is: een branchnaam kan
// opnieuw gebruikt worden. Lukt het niet, dan start de agent toch.
func (w *Workspace) saveSpecs(ctx context.Context, root, task string, branches []string) {
	path, err := resultsPath(ctx, w, root, "specs")
	if err != nil {
		return
	}
	for _, branch := range branches {
		if len(SpecCriteria(task)) == 0 {
			deleteResult(path, specKey(branch))
		} else if err := saveResult(path, specKey(branch), savedSpec{Spec: task}); err != nil {
			return
		}
	}
}

// specOf geeft de spec die bij branch bewaard is, of leeg.
func (w *Workspace) specOf(ctx context.Context, root, branch string) string {
	if branch == "" {
		return ""
	}
	path, err := resultsPath(ctx, w, root, "specs")
	if err != nil {
		return ""
	}

	var value savedSpec
	if _, found := loadResult(path, specKey(branch), &value); !found {
		return ""
	}

	return value.Spec
}

// specRequests zijn de eerste vragen van een dossier: de spec van de branch, als die er is.
func (w *Workspace) specRequests(ctx context.Context, root, branch string) []DossierRequest {
	spec := w.specOf(ctx, root, branch)
	if spec == "" {
		return []DossierRequest{}
	}

	// Zonder het "# " van de kop: de eerste regel wordt het onderwerp van een merge-bericht.
	return []DossierRequest{{Request: strings.TrimPrefix(spec, "# "), Approaches: []string{}, Commits: []string{}}}
}

// specChecks zijn de criteria van een spec als controlestappen: elk hoogstens MaxAgentCheck tekens.
func specChecks(spec string) []string {
	var checks []string
	for _, criterion := range SpecCriteria(spec) {
		checks = append(checks, textutil.Clip(strings.ReplaceAll(criterion, "\t", " "), MaxAgentCheck-1))
	}

	return mergeChecks(checks, nil)
}

// mergeChecks zet de criteria van de spec voorop en vult aan met de stappen van de agent, tot MaxAgentChecks.
func mergeChecks(criteria, agent []string) []string {
	merged := []string{}
	for _, check := range slices.Concat(criteria, agent) {
		if len(merged) < MaxAgentChecks && !slices.Contains(merged, check) {
			merged = append(merged, check)
		}
	}

	return merged
}
