package services

import (
	"testing"
)

func TestSemanticReasonNamesWhatOneSideRemovedAndTheOtherUses(t *testing.T) {
	t.Parallel()

	a := SemanticSide{Name: "one"}
	b := SemanticSide{Name: "two"}
	renamed := []byte("diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1 +1 @@\n-func LoadConfig() {}\n+func ReadConfig() {}\n")
	calls := []byte("diff --git a/y.go b/y.go\n--- a/y.go\n+++ b/y.go\n@@ -1 +1,2 @@\n context\n+\tLoadConfig()\n")
	unrelated := []byte("diff --git a/z.go b/z.go\n--- a/z.go\n+++ b/z.go\n@@ -1 +1 @@\n-x := 1\n+x := 2\n")

	cases := []struct {
		name         string
		first, other []byte
		want         string
	}{
		{"first renames, second uses", renamed, calls, "one removes or renames LoadConfig, and two uses it in new lines (y.go)"},
		{"second renames, first uses", calls, renamed, "two removes or renames LoadConfig, and one uses it in new lines (y.go)"},
		{"nothing in common", renamed, unrelated, ""},
		{"a name that is also added is not gone", []byte("-func LoadConfig() {}\n+func LoadConfig(x int) {}\n"), calls, ""},
	}
	for _, tc := range cases {
		if got := semanticReason(a, b, tc.first, tc.other); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
