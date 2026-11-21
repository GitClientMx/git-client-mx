package git

import (
	"context"
	"strings"
)

// Absorb: elke gestagede hunk naar de commit die de regels het laatst veranderde. Dit bestand heeft
// het git-deel: welke bestanden en welke regels van HEAD een hunk raakt.

// StagedModified geeft de bestanden waarvan de gestagede wijziging een gewone aanpassing is, in de
// volgorde van git. Nieuwe, verwijderde en hernoemde bestanden ontbreken: die hebben geen regels in
// HEAD om op te blameren.
func (r *Runner) StagedModified(ctx context.Context, root string) ([]string, error) {
	return r.StagedPaths(ctx, root, "M")
}

// StagedPaths geeft de gestagede bestanden met een van de soorten wijziging in filter (de letters van
// `git diff --diff-filter`, zoals "M" of "ACDTUXB"), zonder hernoemingen te herkennen.
func (r *Runner) StagedPaths(ctx context.Context, root, filter string) ([]string, error) {
	out, err := r.Read(ctx, root, "diff", "--cached", "--name-only", "-z", "--no-renames", "--diff-filter="+filter)
	if err != nil {
		return nil, err
	}

	var paths []string
	for _, path := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}

	return paths, nil
}

// HunkAnchors zijn de regels van HEAD waarop een hunk steunt, bedoeld voor blame. Bij een hunk die
// regels verandert of weghaalt zijn dat die regels. Voegt een hunk alleen regels toe, dan zijn het de
// bestaande regels er direct boven en eronder: de toevoeging hoort bij een commit als die twee
// dezelfde commit hebben. Aan het begin of einde van een bestand is er maar één buurman.
//
// Is er niets om op te steunen (een hunk in een leeg bestand), dan is de uitkomst leeg.
func HunkAnchors(hunk Hunk) []int {
	var deleted []int
	for _, line := range hunk.Lines {
		if line.Kind == LineDeleted && line.OldNumber > 0 {
			deleted = append(deleted, line.OldNumber)
		}
	}
	if len(deleted) > 0 {
		return deleted
	}

	var anchors []int

	// De regel boven de eerste toevoeging, en de regel onder de laatste.
	above, below := 0, 0
	seenAdd := false
	for _, line := range hunk.Lines {
		switch {
		case line.Kind == LineAdded:
			seenAdd = true
			below = 0
		case line.Kind == LineContext && line.OldNumber > 0 && !seenAdd:
			above = line.OldNumber
		case line.Kind == LineContext && line.OldNumber > 0 && below == 0:
			below = line.OldNumber
		}
	}
	if !seenAdd {
		return nil
	}
	if above > 0 {
		anchors = append(anchors, above)
	}
	if below > 0 {
		anchors = append(anchors, below)
	}

	return anchors
}
