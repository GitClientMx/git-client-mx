package services

import "testing"

func TestMoveAddressHelpers(t *testing.T) {
	t.Parallel()

	for address, want := range map[string]string{
		"https://github.com/me/app.git":         "app",
		"https://github.com/me/app":             "app",
		"git@github.com:me/app.git":             "app",
		"ssh://git@host:2222/Martijn/tool.git":  "tool",
		"https://gitlab.com/group/sub/app.git/": "app",
	} {
		if got := projectName(address); got != want {
			t.Errorf("projectName(%q) = %q, want %q", address, got, want)
		}
	}

	for address, want := range map[string]bool{
		"git@github.com:me/app.git":     true,
		"ssh://git@host/me/app.git":     true,
		"https://github.com/me/app.git": false,
		`C:\repos\app`:                  false,
		"../sibling.git":                false,
	} {
		if got := isSSHAddress(address); got != want {
			t.Errorf("isSSHAddress(%q) = %v", address, got)
		}
	}

	if got := addressOn("codeberg.org", "me/app", true); got != "git@codeberg.org:me/app.git" {
		t.Errorf("addressOn ssh = %q", got)
	}
	if got := addressOn("codeberg.org", "me/app", false); got != "https://codeberg.org/me/app.git" {
		t.Errorf("addressOn https = %q", got)
	}
}
