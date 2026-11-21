package git

import (
	"fmt"
	"strings"
)

// movedRun is een reeks opeenvolgende verplaatste regels van één soort in één bestand.
type movedRun struct {
	path  string
	start int
	lines []string
}

// parseMovedBlocks leest `git diff --color=always --color-moved=blocks` met de kleuren van colorConfig, en geeft
// per bestand de regels die git als verplaatst markeerde, de blokken waarvan we de herkomst terugvonden, en het
// aantal verplaatste regels aan de nieuwe kant.
//
// Een nieuw blok hoort bij een oud blok als hun regels precies gelijk zijn. Dat controleren we zelf, zodat een
// genoemde herkomst klopt; een blok dat git anders afgrenst dan wij (bijvoorbeeld doordat een stuk van het oude
// blok ergens anders landde) blijft zonder herkomst, maar wel gedempt in Lines.
func parseMovedBlocks(out []byte) ([]MovedLines, []MovedBlock, int, error) {
	var (
		files    []MovedLines
		index    = map[string]int{}
		oldRuns  []movedRun
		newRuns  []movedRun
		current  *movedRun
		currentK byte
		count    int

		oldPath, newPath string
		inHunk           bool
		oldLeft, newLeft int
		oldNo, newNo     int
	)

	file := func(path string) *MovedLines {
		i, ok := index[path]
		if !ok {
			i = len(files)
			index[path] = i
			files = append(files, MovedLines{Path: path})
		}

		return &files[i]
	}
	key := func() string {
		if newPath != "" {
			return newPath
		}

		return oldPath
	}
	endRun := func() {
		if current == nil {
			return
		}
		if currentK == '-' {
			oldRuns = append(oldRuns, *current)
		} else {
			newRuns = append(newRuns, *current)
		}
		current = nil
	}

	for _, raw := range strings.Split(string(out), "\n") {
		color, line := splitColor(raw)

		if inHunk && (oldLeft > 0 || newLeft > 0) {
			if line == "" {
				// Een contextregel zonder spatie.
				line = " "
			}

			switch line[0] {
			case ' ':
				endRun()
				oldNo, newNo, oldLeft, newLeft = oldNo+1, newNo+1, oldLeft-1, newLeft-1
			case '-', '+':
				added := line[0] == '+'
				moved := (added && color == movedNewColor) || (!added && color == movedOldColor)

				number := oldNo
				if added {
					number = newNo
				}

				switch {
				case !moved:
					endRun()
				case current != nil && currentK == line[0] && current.path == key():
					current.lines = append(current.lines, line[1:])
				default:
					endRun()
					current = &movedRun{path: key(), start: number, lines: []string{line[1:]}}
					currentK = line[0]
				}

				if moved {
					target := file(key())
					if added {
						target.New = appendLine(target.New, number)
						count++
					} else {
						target.Old = appendLine(target.Old, number)
					}
				}

				if added {
					newNo, newLeft = newNo+1, newLeft-1
				} else {
					oldNo, oldLeft = oldNo+1, oldLeft-1
				}
			case '\\':
				// "\ No newline at end of file": geen regel.
			default:
				return nil, nil, 0, fmt.Errorf("git diff: unexpected line in hunk %q", line)
			}

			continue
		}

		endRun()
		inHunk = false

		switch {
		case strings.HasPrefix(line, "diff --git "):
			oldPath, newPath = "", ""
		case strings.HasPrefix(line, "@@ "):
			hunk, err := parseHunkHeader(line)
			if err != nil {
				return nil, nil, 0, err
			}
			inHunk = true
			oldLeft, newLeft, oldNo, newNo = hunk.OldLines, hunk.NewLines, hunk.OldStart, hunk.NewStart
		case strings.HasPrefix(line, "--- "):
			oldPath = diffPath(strings.TrimPrefix(line, "--- "), "a/")
		case strings.HasPrefix(line, "+++ "):
			newPath = diffPath(strings.TrimPrefix(line, "+++ "), "b/")
		}
	}
	endRun()

	return files, pairRuns(oldRuns, newRuns), count, nil
}

// pairRuns koppelt elk nieuw blok aan een oud blok met precies dezelfde regels; elk oud blok hoogstens één keer.
func pairRuns(oldRuns, newRuns []movedRun) []MovedBlock {
	byText := map[string][]int{}
	for i, run := range oldRuns {
		text := strings.Join(run.lines, "\n")
		byText[text] = append(byText[text], i)
	}

	blocks := []MovedBlock{}
	for _, run := range newRuns {
		text := strings.Join(run.lines, "\n")
		candidates := byText[text]
		if len(candidates) == 0 || len(blocks) >= maxStructureBlocks {
			continue
		}

		from := oldRuns[candidates[0]]
		byText[text] = candidates[1:]
		blocks = append(blocks, MovedBlock{FromPath: from.path, FromStart: from.start, ToPath: run.path, ToStart: run.start, Lines: len(run.lines)})
	}

	return blocks
}

// appendLine voegt regel n toe aan de reeksen, en rekt de laatste reeks op als n er direct op volgt.
func appendLine(ranges []StructureRange, n int) []StructureRange {
	if last := len(ranges) - 1; last >= 0 && ranges[last].End == n-1 {
		ranges[last].End = n

		return ranges
	}

	return append(ranges, StructureRange{Start: n, End: n})
}

// splitColor haalt de kleurcodes uit een regel en geeft de eerste kleur ("35") en de regel zonder codes. Een regel
// zonder kleur, of met alleen de reset, geeft een lege kleur.
func splitColor(line string) (string, string) {
	color := ""
	var plain strings.Builder

	for i := 0; i < len(line); i++ {
		if line[i] == 0x1b && i+1 < len(line) && line[i+1] == '[' {
			end := strings.IndexByte(line[i:], 'm')
			if end < 0 {
				plain.WriteString(line[i:])

				break
			}
			if code := line[i+2 : i+end]; color == "" && plain.Len() == 0 && code != "" && code != "0" {
				color = code
			}
			i += end

			continue
		}
		plain.WriteByte(line[i])
	}

	return color, plain.String()
}
