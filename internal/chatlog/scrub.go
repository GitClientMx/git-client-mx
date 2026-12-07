// Package chatlog bewaart gesprekken lokaal (roadmap 106): die met de assistent van de app, en uittreksels uit de
// transcripten van Claude Code bij een commit. Alles staat in de map van de app, buiten elke repository, en gaat nooit
// naar een remote. Alles gaat eerst door Scrub.
package chatlog

import (
	"strings"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/secretscan"
)

// scrubFile is de naam waaronder secretscan de tekst leest: geen voorbeeld- of testbestand, dus met alle regels.
const scrubFile = "conversation"

// Scrub haalt wachtwoorden en tokens uit text: eerst met redact, daarna wat de geheimenscan nog ziet. Een geheim in een
// gewone zin ("het wachtwoord is hunter2") herkent geen van beide.
func Scrub(text string) string {
	text = redact.Secrets(strings.ToValidUTF8(text, ""))

	var diff strings.Builder
	diff.WriteString("diff --git a/" + scrubFile + " b/" + scrubFile + "\n+++ b/" + scrubFile + "\n@@ -0,0 +1 @@\n")
	for line := range strings.SplitSeq(text, "\n") {
		diff.WriteString("+" + line + "\n")
	}

	for _, match := range secretscan.ScanDiff(diff.String()) {
		if match.Value != "" {
			text = strings.ReplaceAll(text, match.Value, redact.Marker)
		}
	}

	return text
}
