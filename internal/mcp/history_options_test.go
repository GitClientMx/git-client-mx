package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestLogContentSearch zoekt in de wijzigingen via get_log: tekst (-S) en regex (-G), samen met
// een pad, en de fouten van de invoer.
func TestLogContentSearch(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.write("b.txt", "uniek_token_42\n")
	r.git("add", "b.txt")
	r.git("commit", "--quiet", "-m", "Voeg token toe")

	subjects := func(args string) []string {
		t.Helper()

		var log logResult
		if err := json.Unmarshal([]byte(r.ok("get_log", args)), &log); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range log.Commits {
			out = append(out, c.Subject)
		}

		return out
	}

	if got := subjects(`{"content":"uniek_token"}`); len(got) != 1 || got[0] != "Voeg token toe" {
		t.Errorf("-S = %v", got)
	}
	if got := subjects(`{"content":"uniek_[a-z]+_4.","contentRegex":true}`); len(got) != 1 || got[0] != "Voeg token toe" {
		t.Errorf("-G = %v", got)
	}
	if got := subjects(`{"content":"uniek_token","path":"a.txt"}`); len(got) != 0 {
		t.Errorf("-S met een ander pad = %v", got)
	}
	if got := subjects(`{"content":"uniek_token","search":"Voeg"}`); len(got) != 1 {
		t.Errorf("-S met bericht = %v", got)
	}

	for name, args := range map[string]string{
		"regex zonder tekst": `{"contentRegex":true}`,
		"ongeldige regex":    `{"content":"(","contentRegex":true}`,
		"te lang":            `{"content":"` + strings.Repeat("x", 501) + `"}`,
		"NUL":                `{"content":"a\u0000b"}`,
	} {
		if text, failed := r.call("get_log", args); !failed {
			t.Errorf("%s: get_log lukte: %s", name, text)
		}
	}
}

// TestBlameOptions kiest in get_blame de keuzes van Slimmere Blame: opmaakcommits overslaan met
// .git-blame-ignore-revs, en verplaatste regels volgen.
func TestBlameOptions(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	r.write("f.txt", "eerste regel met genoeg tekst\ntweede regel met genoeg tekst\n")
	r.git("add", "f.txt")
	r.git("commit", "--quiet", "-m", "Maak f")
	r.write("f.txt", "eerste regel met genoeg tekst\ntweede regel met genoeg tekst  \n")
	r.git("commit", "--quiet", "-am", "Opmaak van f")
	format := r.git("rev-parse", "HEAD")

	// Zonder bestand: de vraag wordt gemeld, de blame blijft.
	if text := r.ok("get_blame", `{"path":"f.txt","ignoreRevs":true}`); !strings.Contains(text, "Not skipped: the repository has no .git-blame-ignore-revs") || !strings.Contains(text, "Opmaak van f") {
		t.Errorf("zonder bestand:\n%s", text)
	}

	r.write(".git-blame-ignore-revs", "# opmaak\n"+format+"\n")
	if text := r.ok("get_blame", `{"path":"f.txt","ignoreRevs":true}`); !strings.Contains(text, "Skipped the commits listed in .git-blame-ignore-revs") || strings.Contains(text, "Opmaak van f") || !strings.Contains(text, "Maak f") {
		t.Errorf("met ignoreRevs:\n%s", text)
	}
	if text := r.ok("get_blame", `{"path":"f.txt","ignoreRevs":false}`); strings.Contains(text, "Skipped") || !strings.Contains(text, "Opmaak van f") {
		t.Errorf("met ignoreRevs uit:\n%s", text)
	}
	if text := r.ok("get_blame", `{"path":"f.txt"}`); strings.Contains(text, "Skipped") || !strings.Contains(text, "Opmaak van f") {
		t.Errorf("zonder keuzes:\n%s", text)
	}

	// Een ongeldig bestand: de blame komt zonder overslaan, met de reden.
	r.write(".git-blame-ignore-revs", format[:7]+"\n")
	if text := r.ok("get_blame", `{"path":"f.txt","ignoreRevs":true}`); !strings.Contains(text, "Not skipped:") || !strings.Contains(text, "Opmaak van f") {
		t.Errorf("met ongeldig bestand:\n%s", text)
	}

	// Verplaatste regels: het blok wisselt van plek binnen het bestand.
	r.write("m.txt", "alfa regel met genoeg tekst\nbeta regel met genoeg tekst\ngamma regel met genoeg tekst\n")
	r.git("add", "m.txt")
	r.git("commit", "--quiet", "-m", "Maak m")
	r.write("m.txt", "gamma regel met genoeg tekst\nalfa regel met genoeg tekst\nbeta regel met genoeg tekst\n")
	r.git("commit", "--quiet", "-am", "Verplaats in m")

	if text := r.ok("get_blame", `{"path":"m.txt"}`); !strings.Contains(text, "Verplaats in m") {
		t.Errorf("zonder moves:\n%s", text)
	}
	for _, moves := range []string{"file", "files"} {
		if text := r.ok("get_blame", `{"path":"m.txt","moves":"`+moves+`"}`); strings.Contains(text, "Verplaats in m") || !strings.Contains(text, "Maak m") {
			t.Errorf("moves %s:\n%s", moves, text)
		}
	}

	for name, args := range map[string]string{
		"onbekende moves":      `{"path":"m.txt","moves":"alles"}`,
		"ignoreRevs geen bool": `{"path":"m.txt","ignoreRevs":"ja"}`,
		// Een pad voor het bestand met over te slaan commits bestaat niet: onbekend veld.
		"eigen bestand": `{"path":"m.txt","ignoreRevsFile":"/etc/passwd"}`,
	} {
		if text, failed := r.call("get_blame", args); !failed {
			t.Errorf("%s: get_blame lukte: %s", name, text)
		}
	}
}
