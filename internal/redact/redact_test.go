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

// Code over tokens is geen geheim: een aanroep zonder argumenten, een veld van iets anders en een type blijven staan. De
// review van de wachtrij zag anders "secret <redacted>" en meldde dat de code niet compileerde.
func TestSecretsLeavesCodeAboutTokensAlone(t *testing.T) {
	unchanged := []string{
		"+\t\tsecret := s.currentSecret()",
		"-\tsecret := s.currentSecret()\r",
		"+\t\ttoken := env.token",
		"+\ttoken := NewToken()",
		"\ttoken = s.next()",
		"\ttoken string",
		"+\tsecret []byte",
		"\tToken string `json:\"token\"`",
	}
	for _, line := range unchanged {
		if got := Secrets(line); got != line {
			t.Errorf("Secrets(%q) = %q, want unchanged", line, got)
		}
	}

	// Wat op code lijkt maar een waarde kan zijn, gaat nog steeds weg.
	hidden := []string{
		"TOKEN := abc123def456",
		"TOKEN := eyJhbGciOi.eyJzdWIi.c2ln",
		"token := \"hunter2\"",
		"secret = decode(\"hunter2\")",
		"PASSWORD=abc(def)",
		"password: correct.horse",
		"password = correct.horse",
		"api_token stringofthings",
		"+    token := hunter2",
		// Lijkt op een zin tussen aanhalingstekens, maar met cijfers of zonder sluitende dubbele punt.
		"\"token hunter2\": x",
		"\"password hunter\" extra",
	}
	for _, line := range hidden {
		if got := Secrets(line); !strings.Contains(got, Marker) {
			t.Errorf("Secrets(%q) = %q, want the value gone", line, got)
		}
	}
}

// De naam van een testgeval die met "token" begint, is geen geheim: de review kreeg zo een afgebroken regel te zien en
// meldde dat het bestand niet compileerde.
func TestSecretsLeavesQuotedPhrasesAlone(t *testing.T) {
	t.Parallel()

	for _, line := range []string{
		"\t\t\"token kapot\": {401, `{}`, \"did not accept the token\"},",
		"+\t\t\"password too short\": 400,",
		"  \"secret missing\",",
	} {
		if got := Secrets(line); got != line {
			t.Errorf("Secrets(%q) = %q, want it unchanged", line, got)
		}
	}
}

// Vormen die secretscan ook kent: de preview voor de assistent gaat alleen door Secrets.
func TestSecretsSecretscanForms(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"OpenAI", "key sk-proj-abcdefghijklmnopqrstuvwxyz0123456789ABCD", "key <redacted>"},
		{"Google", "key AIzaSyA1234567890abcdefghijklmnopqrstuv", "key <redacted>"},
		{"Stripe", "stripe sk_live_abcdefghij0123456789", "stripe <redacted>"},
		{"npm", "//registry:_authToken=npm_abcdefghijklmnopqrstuvwxyz0123456789", "//registry:_authToken=<redacted>"},
		{"AWS tijdelijk", "id ASIAABCDEFGHIJKLMNOP", "id <redacted>"},
		{"ingesprongen toewijzing in diff", "+    password = \"hunter2\"", "+    password <redacted>"},
		{"tab voor sleutel", "\tapi_token: abc", "\tapi_token: <redacted>"},
		{"toewijzing midden in regel", `client.connect(host, password="correcthorsebatterystaple")`, `client.connect(host, password="<redacted>")`},
		{"@ in wachtwoord", "origin\thttps://jan:p@ss@host.example/team/repo.git (fetch)", "origin\thttps://jan:<redacted>@host.example/team/repo.git (fetch)"},
		{
			"PEM-blok",
			"before\n-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk\nAAAA\n-----END OPENSSH PRIVATE KEY-----\nafter",
			"before\n<redacted>\nafter",
		},
		{"PEM zonder einde", "+-----BEGIN RSA PRIVATE KEY-----\n+MIIEow", "+<redacted>"},
	}
	for _, tt := range tests {
		if got := Secrets(tt.in); got != tt.want {
			t.Errorf("%s: Secrets(%q)\n = %q\nwant %q", tt.name, tt.in, got, tt.want)
		}
	}
}

// Een variabele in een script, Dockerfile of compose-lijst staat niet aan het begin van de regel.
func TestSecretsHidesValuesSetByAScript(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"export DB_PASSWORD=hunter2":         "export DB_PASSWORD=<redacted>",
		"+export DB_PASSWORD=hunter2":        "+export DB_PASSWORD=<redacted>",
		"  declare -x API_TOKEN='abc'":       "  declare -x API_TOKEN=<redacted>",
		"local secret=abc":                   "local secret=<redacted>",
		"set PASSWORD=abc":                   "set PASSWORD=<redacted>",
		"ENV NPM_TOKEN=abc123":               "ENV NPM_TOKEN=<redacted>",
		"ARG apikey=abc123":                  "ARG apikey=<redacted>",
		"+  - POSTGRES_PASSWORD=hunter2":     "+  - POSTGRES_PASSWORD=<redacted>",
		"set password for the user":          "set password for the user",
		"export the token before you start":  "export the token before you start",
		"export PATH=/usr/bin":               "export PATH=/usr/bin",
		"echo export DB_PASSWORD is not set": "echo export DB_PASSWORD is not set",
	} {
		if got := Secrets(in); got != want {
			t.Errorf("Secrets(%q) = %q, want %q", in, got, want)
		}
	}
}
