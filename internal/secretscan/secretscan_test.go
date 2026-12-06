package secretscan

import (
	"strings"
	"testing"
)

// Alle sleutels hieronder zijn verzonnen: ze hebben de vorm van een echte sleutel en niets meer. Voorvoegsel en rest
// staan los van elkaar, zodat de secret scanning van een forge (GitHub push protection) de bron niet als lek leest.
const (
	fakeGitHub = "ghp_" + "Q8vL2mXz7RtK4nBw9YcD3hFa6JsE1uPo5GxT"
	fakeGitLab = "glpat-" + "Zk3Rm8Tq5Wn2Vb7Yd4Hc"
	fakeAWS    = "AKIA" + "J3KQ7WMZ5VN2XB4R"
	fakeSK     = "sk-" + "Hq3Zr8Lm5Tw2Vn7Yb4Dc9Fk6Jp1Xs0Ge"
)

func diffOf(file string, lines ...string) string {
	var b strings.Builder
	b.WriteString("diff --git a/" + file + " b/" + file + "\nnew file mode 100644\nindex 0000000..1111111\n--- /dev/null\n+++ b/" + file + "\n")
	b.WriteString("@@ -0,0 +1," + string(rune('0'+len(lines))) + " @@\n")
	for _, l := range lines {
		b.WriteString("+" + l + "\n")
	}

	return b.String()
}

func TestScanDiffTokensWithPlaceAndMask(t *testing.T) {
	diff := diffOf("config/app.go",
		"package config",
		`var token = "`+fakeGitHub+`"`,
		"// niets bijzonders",
		`const k = "`+fakeAWS+`"`,
	)

	got := ScanDiff(diff)
	if len(got) != 2 {
		t.Fatalf("vondsten = %+v, want 2", got)
	}
	if got[0].Kind != kindGitHub || got[0].Line != 2 || got[0].Path != "config/app.go" || got[0].Masked != "ghp_••••" {
		t.Errorf("eerste vondst = %+v", got[0].Finding)
	}
	if got[1].Kind != kindAWS || got[1].Line != 4 {
		t.Errorf("tweede vondst = %+v", got[1].Finding)
	}
	for _, m := range got {
		if strings.Contains(m.Masked, m.Value[8:]) || m.Confidence != ConfidenceHigh || m.Key == "" {
			t.Errorf("masker of zekerheid klopt niet: %+v", m.Finding)
		}
	}
}

func TestScanDiffPrefixes(t *testing.T) {
	tests := map[string]string{
		kindGitLab:     "export X=" + fakeGitLab,
		kindOpenAI:     "OPENAI=" + fakeSK,
		kindPrivateKey: "-----BEGIN OPENSSH PRIVATE KEY-----",
		kindAnthropic:  "key sk-ant-api03-Vb7Yd4HcZk3Rm8Tq5Wn2Xs0Ge",
		kindRedact:     "origin https://jan:Hq3Zr8Lm5Tw2Vn@example.invalid/team/repo.git",
	}
	for kind, line := range tests {
		got := ScanDiff(diffOf("a.sh", line))
		if len(got) != 1 || got[0].Kind != kind {
			t.Errorf("%q: vondsten = %+v, want soort %q", line, got, kind)
		}
	}
}

func TestScanDiffSkipsPlaceholdersAndPlainText(t *testing.T) {
	diff := diffOf("a.go",
		"key := \"AKIAIOSFODNN7EXAMPLE\"",
		"token := \"ghp_abcdefghijklmnopqrstuvwxyz0123456789\"",
		"password = \"changeme-please-now\"",
		`password = "${DB_PASSWORD_VALUE}"`,
		"// the token refresh runs every hour",
		`name := "internationalization-support"`,
		`secret: "aaaaaaaaaaaaaaaaaaaa"`,
	)

	if got := ScanDiff(diff); len(got) != 0 {
		t.Errorf("vondsten = %+v, want geen", got)
	}
}

func TestScanDiffAssignmentNeedsEntropy(t *testing.T) {
	got := ScanDiff(diffOf("a.go", `apiKey = "k8Zr3Qm7Xv2Lp9Wd5Tb"`, `title = "plain-words-here-ok"`))
	if len(got) != 1 || got[0].Kind != kindAssign {
		t.Fatalf("vondsten = %+v", got)
	}
}

func TestScanDiffLowersConfidenceInDocsAndTests(t *testing.T) {
	for _, file := range []string{"docs/setup.md", "internal/x_test.go", "src/app/a.spec.ts", "testdata/keys.txt"} {
		got := ScanDiff(diffOf(file, "use "+fakeGitHub, `password = "k8Zr3Qm7Xv2Lp9Wd5Tb"`))
		if len(got) != 1 || got[0].Confidence != ConfidenceLow {
			t.Errorf("%s: vondsten = %+v, want één met lage zekerheid", file, got)
		}
	}
}

func TestScanDiffEnvFileAsAWhole(t *testing.T) {
	got := ScanDiff(diffOf(".env", "# comment", "DB_HOST=localhost", "APP_KEY="))
	if len(got) != 1 || got[0].Kind != kindEnvFile || got[0].Line != 0 || got[0].Confidence != ConfidenceHigh {
		t.Fatalf("vondsten = %+v", got)
	}

	for _, file := range []string{".env.example", "config/.env.sample", ".envrc"} {
		if got := ScanDiff(diffOf(file, "DB_HOST=localhost")); len(got) != 0 {
			t.Errorf("%s: vondsten = %+v, want geen", file, got)
		}
	}
	if got := ScanDiff(diffOf(".env.local", "# alleen commentaar")); len(got) != 0 {
		t.Errorf("leeg .env: vondsten = %+v", got)
	}
}

func TestScanDiffLineNumbersAndOnlyAddedLines(t *testing.T) {
	diff := "diff --git a/s.go b/s.go\nindex 1..2 100644\n--- a/s.go\n+++ b/s.go\n" +
		"@@ -3,2 +10,3 @@\n" +
		"-old := \"" + fakeGitHub + "\"\n" +
		"+// nieuw\n" +
		" context " + fakeAWS + "\n" +
		"+new := \"" + fakeGitLab + "\"\n"

	got := ScanDiff(diff)
	if len(got) != 1 || got[0].Line != 12 || got[0].Kind != kindGitLab {
		t.Errorf("vondsten = %+v, want één op regel 12", got)
	}
}

func TestScanDiffContentLookingLikeHeader(t *testing.T) {
	diff := "diff --git a/n.txt b/n.txt\n--- a/n.txt\n+++ b/n.txt\n@@ -1 +1,2 @@\n+++ b/evil.go\n+" + fakeGitHub + "\n"

	got := ScanDiff(diff)
	if len(got) != 1 || got[0].Path != "n.txt" {
		t.Errorf("vondsten = %+v, want pad n.txt", got)
	}
}

func TestKeyIsStableAndHidesSecret(t *testing.T) {
	a := ScanDiff(diffOf("a.go", `t := "`+fakeGitHub+`"`))
	b := ScanDiff("diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +40 @@\n+" + `t := "` + fakeGitHub + `"` + "\n")
	if len(a) != 1 || len(b) != 1 || a[0].Key != b[0].Key {
		t.Fatalf("sleutel hoort niet van het regelnummer af te hangen: %+v %+v", a, b)
	}
	if strings.Contains(a[0].Key, fakeGitHub[:6]) {
		t.Error("sleutel bevat het geheim")
	}
}

// Argumenten achter een naam als maxSecretCommits zijn geen waarde: de wachtrij meldde zo'n regel als geheim.
func TestScanDiffSourceCodeAboutSecretsIsNoFinding(t *testing.T) {
	line := `"--max-count="+strconv.Itoa(maxSecretCommits), "--diff-merges=remerge", "--format=%x01%H",`
	if got := ScanDiff(diffOf("a.go", line)); len(got) != 0 {
		t.Errorf("broncode = %+v, want niets", got)
	}
	// In een script is dezelfde vorm niet te onderscheiden van een waarde; daar blijft de strenge regel.
	for _, set := range []string{"DB_PASSWORD=", "export DB_PASSWORD="} {
		if got := ScanDiff(diffOf("deploy.sh", set+"Zk8r3Qm7Xv2Lp9")); len(got) != 1 {
			t.Errorf("script %q = %+v, want een vondst", set, got)
		}
	}
	// Een verwijzing of een opdracht is geen waarde.
	for _, value := range []string{"$OTHER_TOKEN_9x", "$(gh auth token)"} {
		if got := ScanDiff(diffOf("deploy.sh", "export GH_TOKEN="+value)); len(got) != 0 {
			t.Errorf("%q = %+v, want niets", value, got)
		}
	}
}

// Meer vervangingen op een regel zijn aparte waarden: samen lazen twee voorbeelden in commentaar als een lang geheim.
func TestScanDiffJudgesEveryRemovedValueByItself(t *testing.T) {
	if got := ScanDiff(diffOf("a.go", `// password = "…", token: '…', env["TOKEN"] == "…".`)); len(got) != 0 {
		t.Errorf("voorbeelden = %+v, want niets", got)
	}
	// Een echte waarde achter een korte wordt nog gevonden.
	got := ScanDiff(diffOf("a.go", `password = "…"; token = "Zk8r3Qm7Xv2Lp9"`))
	if len(got) != 1 || got[0].Value != "Zk8r3Qm7Xv2Lp9" {
		t.Errorf("tweede waarde = %+v, want een vondst", got)
	}
}
