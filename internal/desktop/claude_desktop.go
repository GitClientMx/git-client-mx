package desktop

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// claudeDesktopLink is de link die in Claude Desktop een nieuwe Claude Code-sessie opent met dir
// als werkmap (claude://code/new, zie support.claude.com, "Open Claude Desktop with a link").
//
// Claude Desktop wil een absoluut pad, en de waarde gecodeerd zoals in een URL. QueryEscape maakt
// van een spatie een "+", en of Claude Desktop dat als spatie of als plusteken leest, staat
// nergens; "%20" is in elke lezing een spatie. Een "+" in de map zelf is dan al "%2B".
func claudeDesktopLink(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("not an absolute path: %q", dir)
	}
	folder := strings.ReplaceAll(url.QueryEscape(filepath.Clean(dir)), "+", "%20")

	return "claude://code/new?folder=" + folder, nil
}
