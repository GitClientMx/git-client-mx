package mcp

import (
	"context"
	"fmt"
	"time"

	"git-client-mx/internal/services"
)

// Inzicht in de repository: welke bestanden riskant zijn om te wijzigen (hotspots) en of de repository overal goed uitcheckt (health). Alleen
// lezen; het zijn de tellingen en controles van de app zelf, geen oordeel van een model. De herkomst van een commit (provenance) staat als
// veld origin in get_commit en get_log, niet in een eigen tool.

const (
	// defaultHotspots en maxHotspots: bestanden per aanroep van get_hotspots.
	defaultHotspots = 25
	maxHotspots     = 100
	// maxHealthPaths: zoveel paden noemt get_health per controle; de aantallen zijn altijd volledig.
	maxHealthPaths = 20
)

// HotspotReader telt de hotspots; services.HotspotService doet dat.
type HotspotReader interface {
	Hotspots(ctx context.Context, root string, query services.HotspotQuery) (services.HotspotReport, error)
	DiffHotspots(ctx context.Context, root string, paths []string) (services.DiffHotspots, error)
}

// HealthChecker controleert de repository; services.HealthService doet dat.
type HealthChecker interface {
	Check(ctx context.Context, root string) (services.HealthReport, error)
}

// insightTools zijn er alleen met de bijbehorende service.
func (t *Tools) insightTools() []tool {
	var list []tool

	if t.services.Hotspots != nil {
		list = append(list, tool{
			Tool: Tool{
				Name: "get_hotspots",
				Description: "Which files are risky to change, counted from the history of the open repository: how many commits, authors and fix or revert commits " +
					"each file had, its size, and a risk hint (low, medium, high) with the reasons in words, such as \"14 commits\". It comes from fixed rules, not from a " +
					"model, and it is not a chance of bugs. Highest risk first. Use months (default 12), allBranches and followRenames to change what counts. " +
					"Or pass paths, the files you are about to change: you then get only those of them with risk medium or high over the last 12 months; a path that is " +
					"not in the answer is low risk or did not change. The count can take a while on a large repository. Changes nothing.",
				InputSchema: schema(map[string]any{
					"months":        map[string]any{"type": "integer", "minimum": 1, "maximum": services.MaxHotspotMonths, "description": fmt.Sprintf("Months of history that count (default %d)", services.DefaultHotspotMonths)},
					"allBranches":   map[string]any{"type": "boolean", "description": "Count the commits of all local branches, not only those of HEAD"},
					"followRenames": map[string]any{"type": "boolean", "description": "Count the history of a renamed file under its new name"},
					"limit":         map[string]any{"type": "integer", "minimum": 1, "maximum": maxHotspots, "description": fmt.Sprintf("Number of files (default %d)", defaultHotspots)},
					"offset":        offsetProperty("files"),
					"paths": map[string]any{
						"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": maxPaths,
						"description": "Only these files (from the repository root, with / as separator), with risk medium or high; cannot be combined with the other options",
					},
				}),
				ReadOnly: true,
			},
			run: t.getHotspots,
		})
	}

	if t.services.Health != nil {
		list = append(list, tool{
			Tool: Tool{
				Name: "get_health",
				Description: "Whether the open repository checks out well everywhere, such as on Windows or macOS: paths that are too long for Windows, names that differ " +
					"only in case or in Unicode normalization, names Windows does not allow, text files with CRLF in the index and lines in .gitattributes missing for them, " +
					"large files, and whether Git LFS is used and installed. Per check the count and the first " + fmt.Sprint(maxHealthPaths) + " paths. Changes nothing: " +
					"turning on long paths or writing .gitattributes is for the user in the app.",
				InputSchema: schema(nil),
				ReadOnly:    true,
			},
			run:    t.getHealth,
			output: healthResult{},
		})
	}

	return list
}

// hotspotsPage is het rapport met de pagina waarop de tool het afkapte; Total blijft het aantal van het hele rapport.
type hotspotsPage struct {
	services.HotspotReport
	HasMore    bool `json:"hasMore"`
	NextOffset int  `json:"nextOffset,omitempty"`
}

func (t *Tools) getHotspots(ctx context.Context, c call) (any, error) {
	var in struct {
		Months        int      `json:"months"`
		AllBranches   bool     `json:"allBranches"`
		FollowRenames bool     `json:"followRenames"`
		Limit         int      `json:"limit"`
		Offset        int      `json:"offset"`
		Paths         []string `json:"paths"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if err := checkOffset(in.Offset); err != nil {
		return nil, err
	}
	if in.Months < 0 || in.Months > services.MaxHotspotMonths {
		return nil, toolError(fmt.Sprintf("months must be between 1 and %d.", services.MaxHotspotMonths))
	}
	if in.Limit < 0 || in.Limit > maxHotspots {
		return nil, toolError(fmt.Sprintf("limit must be between 1 and %d.", maxHotspots))
	}

	if len(in.Paths) > 0 {
		if in.Months != 0 || in.AllBranches || in.FollowRenames || in.Limit != 0 || in.Offset != 0 {
			return nil, toolError("paths cannot be combined with months, allBranches, followRenames, limit or offset.")
		}
		if len(in.Paths) > maxPaths {
			return nil, toolError(fmt.Sprintf("give at most %d paths.", maxPaths))
		}

		found, err := t.services.Hotspots.DiffHotspots(ctx, c.root, in.Paths)
		if err != nil {
			return nil, err
		}
		if found.Files == nil {
			found.Files = []services.Hotspot{}
		}

		return found, nil
	}

	if in.Limit == 0 {
		in.Limit = defaultHotspots
	}

	report, err := t.services.Hotspots.Hotspots(ctx, c.root, services.HotspotQuery{
		Months: in.Months, AllBranches: in.AllBranches, FollowRenames: in.FollowRenames,
	})
	if err != nil {
		return nil, err
	}

	page, next := window(report.Files, in.Offset, in.Limit)
	report.Files = page

	return hotspotsPage{HotspotReport: report, HasMore: next != 0, NextOffset: next}, nil
}

// healthResult is de uitkomst van get_health zonder wat privé of groot is: geen .gitattributes en geen voorstel erbij (de gebruiker beslist in de
// app), en niet de map waarvandaan de padlengte gemeten is (die staat op de schijf van de gebruiker).
type healthResult struct {
	Files          int                `json:"files"`
	Windows        bool               `json:"windows"`
	LongPaths      pathCheck          `json:"longPaths"`
	CaseCollisions groupCheck         `json:"caseCollisions"`
	Normalization  groupCheck         `json:"normalization"`
	ReservedNames  pathCheck          `json:"reservedNames"`
	LineEndings    lineEndingResult   `json:"lineEndings"`
	LargeFiles     pathCheck          `json:"largeFiles"`
	LFS            services.LFSStatus `json:"lfs"`
}

// pathCheck is een controle met paden: het aantal, en de eerste.
type pathCheck struct {
	Count int      `json:"count"`
	Paths []string `json:"paths"`
	// More zegt dat er meer waren dan Paths.
	More bool `json:"more"`
}

// groupCheck is een controle met groepen namen die samenvallen.
type groupCheck struct {
	Count  int        `json:"count"`
	Groups [][]string `json:"groups"`
	More   bool       `json:"more"`
}

type lineEndingResult struct {
	AutoCRLF string `json:"autoCrlf"`
	// TextFiles zijn de tekstbestanden in de index, Unruled die zonder regel over regeleinden in .gitattributes.
	TextFiles int       `json:"textFiles"`
	Unruled   int       `json:"unruled"`
	CRLF      pathCheck `json:"crlf"`
}

func (t *Tools) getHealth(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	report, err := t.services.Health.Check(ctx, c.root)
	if err != nil {
		return nil, err
	}

	caseGroups := make([][]string, 0, len(report.CaseCollisions.Groups))
	for _, group := range report.CaseCollisions.Groups {
		caseGroups = append(caseGroups, group.Paths)
	}
	normalizationGroups := make([][]string, 0, len(report.Normalization.Groups))
	for _, group := range report.Normalization.Groups {
		normalizationGroups = append(normalizationGroups, group.Paths)
	}

	return healthResult{
		Files:          report.Files,
		Windows:        report.Windows,
		LongPaths:      longPathsOf(report.LongPaths),
		CaseCollisions: groupsOf(report.CaseCollisions.Count, caseGroups),
		Normalization:  groupsOf(report.Normalization.Count, normalizationGroups),
		ReservedNames:  reservedOf(report.ReservedNames),
		LineEndings: lineEndingResult{
			AutoCRLF: report.LineEndings.AutoCRLF, TextFiles: report.LineEndings.TextFiles, Unruled: report.LineEndings.Unruled,
			CRLF: crlfOf(report.LineEndings),
		},
		LargeFiles: largeOf(report.LargeFiles),
		LFS:        report.LFS,
	}, nil
}

// firstPaths knipt een lijst tot maxHealthPaths; more zegt dat er meer waren (de service kapt zelf ook af, op MaxHealthPaths).
func firstPaths(paths []string, count int) pathCheck {
	more := count > len(paths) || len(paths) > maxHealthPaths
	if len(paths) > maxHealthPaths {
		paths = paths[:maxHealthPaths]
	}
	if paths == nil {
		paths = []string{}
	}

	return pathCheck{Count: count, Paths: paths, More: more}
}

func longPathsOf(check services.LongPathCheck) pathCheck {
	paths := make([]string, 0, len(check.Paths))
	for _, item := range check.Paths {
		paths = append(paths, fmt.Sprintf("%s (%d)", item.Path, item.Length))
	}

	return firstPaths(paths, check.Count)
}

func reservedOf(check services.ReservedNameCheck) pathCheck {
	paths := make([]string, 0, len(check.Paths))
	for _, item := range check.Paths {
		paths = append(paths, fmt.Sprintf("%s (%s: %s)", item.Path, item.Problem, item.Name))
	}

	return firstPaths(paths, check.Count)
}

func crlfOf(check services.LineEndingCheck) pathCheck {
	paths := make([]string, 0, len(check.CRLF))
	for _, item := range check.CRLF {
		if item.Mixed {
			paths = append(paths, item.Path+" (mixed)")
		} else {
			paths = append(paths, item.Path)
		}
	}

	return firstPaths(paths, check.CRLFCount)
}

func largeOf(check services.LargeFileCheck) pathCheck {
	paths := make([]string, 0, len(check.Files))
	for _, item := range check.Files {
		paths = append(paths, fmt.Sprintf("%s (%d bytes)", item.Path, item.Size))
	}

	return firstPaths(paths, check.Count)
}

func groupsOf(count int, groups [][]string) groupCheck {
	more := count > len(groups) || len(groups) > maxHealthPaths
	if len(groups) > maxHealthPaths {
		groups = groups[:maxHealthPaths]
	}

	return groupCheck{Count: count, Groups: groups, More: more}
}

// originResult is de herkomst van een commit zoals een model hem krijgt: welke agent en welk model, en wanneer. Niet de opdracht
// (Origin.Request): die staat er alleen als de gebruiker dat aanzette, en is voor hem om te lezen.
type originResult struct {
	Agent string    `json:"agent"`
	Model string    `json:"model,omitempty"`
	Time  time.Time `json:"time"`
}

func originOf(origin *services.Origin) *originResult {
	if origin == nil {
		return nil
	}

	return &originResult{Agent: origin.Agent, Model: origin.Model, Time: origin.Time}
}
