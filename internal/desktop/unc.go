package desktop

import "strings"

// isUNC zegt of dir een netwerkpad is, zoals \\server\share of een map in WSL. cmd.exe kan daar niet in starten: hij begint
// dan zonder fout in de map van Windows.
func isUNC(dir string) bool {
	dir = strings.ReplaceAll(dir, "/", `\`)
	if rest, ok := strings.CutPrefix(dir, `\\?\`); ok {
		return strings.HasPrefix(strings.ToUpper(rest), `UNC\`)
	}

	return strings.HasPrefix(dir, `\\`)
}
