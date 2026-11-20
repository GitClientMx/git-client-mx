package redact

import (
	"strings"
	"testing"
)

func TestSecrets(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{
			"origin\thttps://jan:ghp_abcdefghijklmnopqrstuvwxyz0123456789@github.com/team/repo.git (fetch)",
			"origin\thttps://jan:<redacted>@github.com/team/repo.git (fetch)",
		},
		{
			"remote.origin.url=https://x-access-token:ghs_geheim123@github.com/team/repo.git",
			"remote.origin.url=https://x-access-token:<redacted>@github.com/team/repo.git",
		},
		{
			"remote.werk.url=https://ghp_abcdefghijklmnopqrstuvwxyz0123456789@github.com/team/repo.git",
			"remote.werk.url=https://<redacted>@github.com/team/repo.git",
		},
		{
			"https://oauth2:glpat-xyz@gitlab.com/team/repo.git",
			"https://oauth2:<redacted>@gitlab.com/team/repo.git",
		},
		{
			"http.https://dev.azure.com/.extraheader=AUTHORIZATION: bearer eyJhbGciOi.payload.sig",
			"http.https://dev.azure.com/.extraheader=<redacted>",
		},
		{
			"AUTHORIZATION: basic eDp5",
			"AUTHORIZATION: basic <redacted>",
		},
		{
			"credential.https://example.invalid.password geheim",
			"credential.https://example.invalid.password <redacted>",
		},
		{
			"use token ghp_abcdefghijklmnopqrstuvwxyz0123456789 to push, or glpat-abcdefghij0123456789",
			"use token <redacted> to push, or <redacted>",
		},
		{
			"export ANTHROPIC_API_KEY=sk-ant-api03-abcdefghijklmnop-qrstuvwx and AWS AKIAABCDEFGHIJKLMNOP",
			"export ANTHROPIC_API_KEY=<redacted> and AWS <redacted>",
		},
	}
	for _, tt := range tests {
		if got := Secrets(tt.in); got != tt.want {
			t.Errorf("Secrets(%q)\n = %q\nwant %q", tt.in, got, tt.want)
		}
	}

	// Gewone uitvoer blijft zoals hij is.
	unchanged := strings.Join([]string{
		"origin\tgit@github.com:team/repo.git (fetch)",
		"origin\tssh://git@codeberg.org/team/repo.git (push)",
		"upstream\thttps://jan@github.com/team/repo.git (fetch)",
		"credential.helper=manager",
		"user.email=jan@example.invalid",
		"core.autocrlf=true",
		"commit 0123456789abcdef: fix token refresh in the login code",
	}, "\n")
	if got := Secrets(unchanged); got != unchanged {
		t.Errorf("Secrets veranderde gewone uitvoer:\n%s", got)
	}
}
