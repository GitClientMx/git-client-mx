package desktop

import (
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudeDesktopLink(t *testing.T) {
	// Een spatie, een plus en een ampersand: die laatste twee betekenen iets in een query.
	dir := filepath.Join(t.TempDir(), "my project+one&two")

	link, err := claudeDesktopLink(dir)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Scheme != "claude" || parsed.Host != "code" || parsed.Path != "/new" {
		t.Errorf("link %q opent geen nieuwe Claude Code-sessie", link)
	}
	if got := parsed.Query(); len(got) != 1 || got.Get("folder") != dir {
		t.Errorf("query %v, verwacht alleen folder=%q", got, dir)
	}
	// Een spatie als %20: of Claude Desktop een "+" als spatie leest, staat nergens.
	if strings.Contains(parsed.RawQuery, "+") || !strings.Contains(parsed.RawQuery, "%20") || !strings.Contains(parsed.RawQuery, "%2B") {
		t.Errorf("query %q", parsed.RawQuery)
	}
}

func TestClaudeDesktopLinkNeedsAnAbsolutePath(t *testing.T) {
	if link, err := claudeDesktopLink(filepath.Join("relative", "dir")); err == nil {
		t.Errorf("een relatief pad gaf %q", link)
	}
}
