package services

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"git-client-mx/internal/devtools"
	"git-client-mx/internal/settings"
)

// Routes en stappen van het schermbewijs (102). Ze komen uit de instellingen van de app, en wat een stap
// invult is alleen wat de gebruiker daar intypte: nooit iets uit de kluis of van een credential helper.

const (
	// maxShotRoutes en maxShotSteps begrenzen een configuratie; maxShotField een selector of waarde.
	maxShotRoutes = 10
	maxShotSteps  = 20
	maxShotField  = 500
)

// validRoutes controleert de routes. Een foutmelding noemt nooit een ingevulde waarde.
func validRoutes(routes []settings.ShotRoute) ([]settings.ShotRoute, error) {
	if len(routes) > maxShotRoutes {
		return nil, invalidArgument(fmt.Sprintf("at most %d routes", maxShotRoutes))
	}

	var clean []settings.ShotRoute
	for i, route := range routes {
		where := fmt.Sprintf("route %d", i+1)
		route.Page = strings.TrimSpace(route.Page)
		if err := validPage(route.Page); err != nil {
			return nil, invalidArgument(where + ": the page must be a path on the site, such as /login")
		}
		if len(route.Steps) > maxShotSteps {
			return nil, invalidArgument(fmt.Sprintf("%s: at most %d steps", where, maxShotSteps))
		}

		var steps []settings.ShotStep
		for j, step := range route.Steps {
			checked, err := validStep(step)
			if err != nil {
				return nil, invalidArgument(fmt.Sprintf("%s, step %d: %s", where, j+1, err.Error()))
			}
			steps = append(steps, checked)
		}
		route.Steps = steps
		clean = append(clean, route)
	}

	return clean, nil
}

func validStep(step settings.ShotStep) (settings.ShotStep, error) {
	step.Target = strings.TrimSpace(step.Target)
	if step.Action != devtools.Fill {
		step.Value = ""
	}
	for _, field := range []string{step.Target, step.Value} {
		if len(field) > maxShotField || strings.ContainsFunc(field, unicode.IsControl) {
			return step, fmt.Errorf("one line of at most %d characters", maxShotField)
		}
	}

	switch step.Action {
	case devtools.Goto:
		if step.Target == "" || validPage(step.Target) != nil {
			return step, errors.New("go to needs a path on the site, such as /settings")
		}
	case devtools.Click, devtools.Wait, devtools.Fill:
		if step.Target == "" {
			return step, errors.New("it needs a CSS selector")
		}
		if step.Action == devtools.Fill && step.Value == "" {
			return step, errors.New("fill in needs a value")
		}
	default:
		return step, errors.New("not a known step")
	}

	return step, nil
}

func devtoolsSteps(steps []settings.ShotStep) []devtools.Step {
	converted := make([]devtools.Step, 0, len(steps))
	for _, step := range steps {
		converted = append(converted, devtools.Step(step))
	}

	return converted
}
