// Package doctable houdt een tabel in een document gelijk aan de code. Een test maakt de tabel uit de broncode en geeft hem aan
// Check; die vergelijkt hem met wat er in het document tussen twee markeringen staat:
//
//	<!-- naam:begin (een toelichting mag) -->
//	| de | tabel |
//	<!-- naam:end -->
//
// Wijkt het document af, dan faalt de test en zegt hij hoe je het bijwerkt. Met UPDATE_DOCS=1 schrijft Check de tabel in het
// document. Zo kan een tabel niet ongemerkt verouderen.
package doctable

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// UpdateVariable is de omgevingsvariabele waarmee Check het document bijwerkt in plaats van te falen.
const UpdateVariable = "UPDATE_DOCS"

// Check vergelijkt table met het deel van het document op path tussen de markeringen van section. hint is de opdracht waarmee
// de ontwikkelaar het document bijwerkt; hij komt in de foutmelding.
func Check(t *testing.T, path, section, table, hint string) {
	t.Helper()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// De werkkopie kan CRLF hebben; de tabel wordt met LF gemaakt en bij het schrijven weer omgezet.
	crlf := strings.Contains(string(raw), "\r\n")
	doc := strings.ReplaceAll(string(raw), "\r\n", "\n")

	begin := regexp.MustCompile(`<!-- ` + regexp.QuoteMeta(section) + `:begin[^>]*-->`).FindStringIndex(doc)
	endMarker := "<!-- " + section + ":end -->"

	if begin == nil {
		t.Fatalf("%s mist de markering <!-- %s:begin -->", path, section)
	}

	end := strings.Index(doc[begin[1]:], endMarker)
	if end < 0 {
		t.Fatalf("%s mist de markering %s", path, endMarker)
	}

	end += begin[1]

	if strings.TrimSpace(doc[begin[1]:end]) == strings.TrimSpace(table) {
		return
	}

	if os.Getenv(UpdateVariable) == "" {
		t.Fatalf("de tabel %q in %s klopt niet meer met de code.\nWerk hem bij met: %s\n\nverwacht:\n%s", section, path, hint, table)
	}

	updated := doc[:begin[1]] + "\n" + strings.TrimSpace(table) + "\n" + doc[end:]
	if crlf {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}

	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Logf("%s: tabel %q bijgewerkt", path, section)
}
