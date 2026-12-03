package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// stage_lines en unstage_lines: regels van een bestand in de index zetten of eruit halen (docs/ONTWIKKELEN.md). Het zijn acties in de groep
// Stage and unstage: uit tenzij de gebruiker haar aanzet, een bevestiging die de gekozen regels zelf toont (buildStagePreview), en een
// controle dat wat er gestaged wordt precies is wat de gebruiker zag. De regels komen uit get_hunks.

// errFileChangedDuringConfirm: de diff is veranderd tussen het tonen van de regels en het toepassen ervan.
var errFileChangedDuringConfirm = toolError("The file changed while the user was being asked (the lines that were shown are not what its diff holds now); nothing was staged. Call get_hunks again and choose again.")

// stageLineTools zijn er altijd: ze lezen en schrijven met Changes, net als stage_files.
func (t *Tools) stageLineTools() []tool {
	hunks := map[string]any{
		"type":     "array",
		"minItems": 1,
		"maxItems": maxStageHunks,
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"hunk":   map[string]any{"type": "integer", "minimum": 0, "description": "The number of the hunk, as get_hunks gives it"},
				"header": stringProperty("The header of that hunk, exactly as get_hunks gives it (@@ -10,3 +10,4 @@ …): it proves the diff is still the one you looked at"),
				"lines": map[string]any{
					"type": "array", "items": map[string]any{"type": "integer", "minimum": 0},
					"description": "The numbers i of the added or deleted lines to take, as get_hunks gives them; not context lines",
				},
				"all": map[string]any{"type": "boolean", "description": "Take every added and deleted line of this hunk instead of lines"},
			},
			"required":             []string{"hunk", "header"},
			"additionalProperties": false,
		},
		"description": "The hunks to take lines from, each with its lines or all: true",
	}
	path := stringProperty("Path relative to the repository root, with / as separator")

	return []tool{
		{
			Tool: Tool{
				Name: "stage_lines",
				Description: "Stage some lines of one file instead of the whole file: the added and deleted lines you choose from get_hunks, in one or more of its hunks " +
					"(lines, or all: true for a whole hunk). The rest of the file stays unstaged and the working tree is not touched. The user sees the chosen lines " +
					"themselves in the confirmation, with the lines around them and how many changes stay behind. A new file that git does not track yet works too: " +
					"it enters the index with only the lines you chose, and the rest stays in the working tree. It refuses a " +
					"binary, LFS, submodule or conflicted file, and a choice that no longer fits the diff (call get_hunks again). At most " + fmt.Sprint(maxStageHunks) + " hunks and " +
					fmt.Sprint(maxStageLines) + " changed lines at a time, so that the user can read them all." + confirmNote2,
				InputSchema: schema(map[string]any{"path": path, "hunks": hunks}, "path", "hunks"),
			},
			group: groupStage,
			run:   t.stageLines,
		},
		{
			Tool: Tool{
				Name: "unstage_lines",
				Description: "Take some lines of one file out of the index again, keeping the changes in the working tree: the opposite of stage_lines. Choose from get_hunks with " +
					"staged: true. A renamed or copied file can only be unstaged as a whole, with unstage_files. The user sees the chosen lines in the confirmation." + confirmNote2,
				InputSchema: schema(map[string]any{"path": path, "hunks": hunks}, "path", "hunks"),
			},
			group: groupStage,
			run:   t.unstageLines,
		},
	}
}

func (t *Tools) stageLines(ctx context.Context, c call) (any, error) {
	return t.changeLines(ctx, c, false)
}

func (t *Tools) unstageLines(ctx context.Context, c call) (any, error) {
	return t.changeLines(ctx, c, true)
}

// changeLines is stage_lines (unstage onwaar) en unstage_lines. De volgorde is wat het veilig maakt:
//  1. De diff lezen en de keuze eraan toetsen, zonder iets te vragen of te veranderen.
//  2. De tekst voor de gebruiker uit díe diff bouwen, en een vingerafdruk nemen van de gekozen regels.
//  3. Pas na het antwoord de service aanroepen, met een controle die de diff waaruit de patch gebouwd wordt aan die vingerafdruk houdt.
func (t *Tools) changeLines(ctx context.Context, c call, unstage bool) (any, error) {
	var in struct {
		Path  string       `json:"path"`
		Hunks []hunkChoice `json:"hunks"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	diff, area, origPath, err := t.hunkSource(ctx, c.root, in.Path, unstage)
	if err != nil {
		return nil, err
	}
	if unstage && origPath != "" && origPath != in.Path {
		return nil, toolError(in.Path + " is renamed or copied: it can only be unstaged as a whole with unstage_files.")
	}

	preview, err := buildStagePreviewOf(unstage, area == services.AreaUntracked, in.Path, diff, in.Hunks)
	if err != nil {
		return nil, err
	}

	want := selectionFingerprint(in.Path, area, diff, preview.Selection)
	verify := func(shown services.FileDiff) error {
		if selectionFingerprint(in.Path, area, shown, preview.Selection) != want {
			return errFileChangedDuringConfirm
		}

		return nil
	}

	name := "stage_lines"
	if unstage {
		name = "unstage_lines"
	}

	return t.act(ctx, c, groupStage, name, ConfirmRequest{Title: preview.Title, Details: preview.Details}, func() (any, error) {
		if unstage {
			err = t.services.Changes.UnstageLinesVerified(ctx, c.root, in.Path, preview.Selection, verify)
		} else {
			err = t.services.Changes.StageLinesVerified(ctx, c.root, in.Path, preview.Selection, verify)
		}
		if err != nil {
			return nil, err
		}

		return doneText(unstage, in.Path, preview), nil
	})
}

// doneText is wat het model terugkrijgt: hoeveel regels, en wat er in dit bestand overblijft.
func doneText(unstage bool, path string, preview stagePreview) string {
	verb, left := "Staged", "unstaged"
	if unstage {
		verb, left = "Unstaged", "staged"
	}

	text := fmt.Sprintf("%s %d changed %s of %s.", verb, preview.Selected, textutil.Plural(preview.Selected, "line", "lines"), path)
	if preview.Remaining == 0 {
		return text + " No other changes are left in this file."
	}

	return text + fmt.Sprintf(" %d other changed %s in %d %s stay %s.", preview.Remaining, textutil.Plural(preview.Remaining, "line", "lines"),
		preview.RemainingHunks, textutil.Plural(preview.RemainingHunks, "hunk", "hunks"), left)
}

// selectionFingerprint is een SHA-256 over wat de gebruiker te zien kreeg van de keuze: het pad, het gebied (gestaged of niet) en per gekozen
// hunk zijn kop en per gekozen regel zijn nummer, soort, regelnummers, inhoud en of het bestand erna zonder regeleinde eindigt. De inhoud is de ruwe
// inhoud van git, met \r. Een andere diff geeft een andere vingerafdruk, ook als de kop gelijk blijft. Klopt een hunk of regel niet meer
// (er is er geen, of de kop is anders), dan is de uitkomst leeg, en dat is nooit gelijk aan een echte vingerafdruk.
//
// Wat niet gekozen is, telt niet mee: verandert een regel waar de gebruiker niet naar keek, dan verandert wat er gestaged wordt niet.
func selectionFingerprint(path string, area services.DiffArea, diff services.FileDiff, selection []services.LineSelection) string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%q\x00%s\x00", path, area)

	for _, item := range selection {
		if item.Hunk < 0 || item.Hunk >= len(diff.Hunks) || diff.Hunks[item.Hunk].Header != item.Header {
			return ""
		}

		hunk := diff.Hunks[item.Hunk]
		fmt.Fprintf(hash, "hunk\x00%d\x00%q\x00", item.Hunk, hunk.Header)
		for _, index := range item.Lines {
			if index < 0 || index >= len(hunk.Lines) {
				return ""
			}

			line := hunk.Lines[index]
			fmt.Fprintf(hash, "%d\x00%s\x00%d\x00%d\x00%t\x00%q\x00", index, line.Kind, line.OldNumber, line.NewNumber, line.NoNewline, line.Content)
		}
	}

	return hex.EncodeToString(hash.Sum(nil))
}
