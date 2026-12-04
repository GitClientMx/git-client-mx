package redact

import (
	"strings"
	"testing"
)

// Gewone code over geheimen blijft in een diff van broncode heel: de review van de wachtrij zag anders afgebroken regels en
// meldde dat het bestand niet compileerde.
func TestFileLeavesSourceWhole(t *testing.T) {
	t.Parallel()

	for _, line := range []string{
		"+\tresult.Secrets.add(out.Secrets, \"committed\")",
		"+\t\tt.Errorf(\"secrets = %+v\", ahead.Secrets)",
		"+\tsecrets := services.NewSecretService(r.workspace, store)",
		"+\tSecrets []SecretFinding `json:\"secrets\"`",
		"+\t\tseen[sameSecret(m)] = true",
		"     \"secrets\": SecretFinding[];",
		" describe('SecretWarning', () => {",
		"+        secrets: [{ path: 'config.go', line: 4, kind: 'GitHub token' }],",
		"+\t\tt.Error(\"scan_secrets zonder SecretService\")",
		"+\toptions.Services.Secrets = secrets",
		"+\tmessage := \"token: \" + name + \"!\"",
		"+\tif password == \"\" {",
		"+\tToken string `json:\"token\"`",
	} {
		if got := File(line, "a/b.go"); got != line {
			t.Errorf("File(%q) = %q, want unchanged", line, got)
		}
	}
}

// Een waarde in broncode gaat nog steeds weg, en alleen die: de aanhalingstekens en de rest blijven.
func TestFileStillHidesValuesInSource(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		`password = "hunter2"`:                            `password = "<redacted>"`,
		`+    token := "abc"`:                             `+    token := "<redacted>"`,
		`const apiKey: string = 'k3y';`:                   `const apiKey: string = '<redacted>';`,
		`var dbPassword string = "p w"`:                   `var dbPassword string = "<redacted>"`,
		`  "api_key": "abc123",`:                          `  "api_key": "<redacted>",`,
		`env["TOKEN"] = "x1"`:                             `env["TOKEN"] = "<redacted>"`,
		`if secret != "letmein" {`:                        `if secret != "<redacted>" {`,
		`os.Setenv("API_TOKEN", "abc123")`:                `os.Setenv("API_TOKEN", "<redacted>")`,
		`define('DB_PASSWORD', 'hunter2');`:               `define('DB_PASSWORD', '<redacted>');`,
		`db := "Server=a;Password=hunter2;Timeout=3"`:     `db := "Server=a;Password=<redacted>;Timeout=3"`,
		`use("ghp_abcdefghijklmnopqrstuvwxyz0123456789")`: `use("<redacted>")`,
		`url := "https://jan:hunter2@host.example/r"`:     `url := "https://jan:<redacted>@host.example/r"`,
	} {
		if got := File(in, "x.go"); got != want {
			t.Errorf("File(%q)\n = %q\nwant %q", in, got, want)
		}
	}
}

// Wat geen broncode is, of niet zeker alleen broncode, houdt de strenge regel.
func TestFileIsStrictForEverythingElse(t *testing.T) {
	t.Parallel()

	line := "+PASSWORD=abc"
	for _, paths := range [][]string{
		{".env"}, {"deploy.sh"}, {"config.yml"}, {"app.json"}, {"notes.md"}, {"Dockerfile"}, {"run.ps1"},
		{"old.env", "config.go"}, {`"b/vreemd.go"`}, nil,
	} {
		if got := File(line, paths...); !strings.Contains(got, Marker) {
			t.Errorf("File(%q, %q) = %q, want the value gone", line, paths, got)
		}
	}
}
