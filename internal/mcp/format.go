package mcp

import (
	"fmt"
	"strings"

	"git-client-mx/internal/services"
)

// unifiedDiff maakt van een FileDiff weer een unified diff, zoals git hem geeft: dat leest een
// model beter dan hunks in JSON. path is het pad als de diff er zelf geen heeft (geen hunks).
func unifiedDiff(diff services.FileDiff, path string) string {
	oldPath, newPath := diff.OldPath, diff.NewPath
	if oldPath == "" && newPath == "" {
		oldPath, newPath = path, path
	}

	var b strings.Builder
	fmt.Fprintf(&b, "diff --git a/%s b/%s\n", or(oldPath, newPath), or(newPath, oldPath))

	switch {
	case diff.OldMode != "" && diff.NewMode != "" && diff.OldMode != diff.NewMode:
		fmt.Fprintf(&b, "old mode %s\nnew mode %s\n", diff.OldMode, diff.NewMode)
	case oldPath == "" && diff.NewMode != "":
		fmt.Fprintf(&b, "new file mode %s\n", diff.NewMode)
	case newPath == "" && diff.OldMode != "":
		fmt.Fprintf(&b, "deleted file mode %s\n", diff.OldMode)
	}
	if oldPath != "" && newPath != "" && oldPath != newPath {
		fmt.Fprintf(&b, "rename from %s\nrename to %s\n", oldPath, newPath)
	}

	switch {
	case diff.Binary:
		b.WriteString("Binary file; no text diff.\n")

		return b.String()
	case diff.TooLarge:
		b.WriteString("The diff is larger than 4 MB; not shown.\n")

		return b.String()
	case len(diff.Hunks) == 0:
		b.WriteString("No changes in the content.\n")

		return b.String()
	}

	fmt.Fprintf(&b, "--- %s\n+++ %s\n", side("a/", oldPath), side("b/", newPath))
	for _, hunk := range diff.Hunks {
		b.WriteString(hunk.Header)
		b.WriteByte('\n')
		for _, line := range hunk.Lines {
			switch line.Kind {
			case services.LineAdded:
				b.WriteByte('+')
			case services.LineDeleted:
				b.WriteByte('-')
			default:
				b.WriteByte(' ')
			}
			b.WriteString(strings.TrimSuffix(line.Content, "\r"))
			b.WriteByte('\n')
			if line.NoNewline {
				b.WriteString("\\ No newline at end of file\n")
			}
		}
	}

	return b.String()
}

func side(prefix, path string) string {
	if path == "" {
		return "/dev/null"
	}

	return prefix + path
}

func or(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}
