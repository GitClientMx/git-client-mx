package services

import (
	"path/filepath"
	"testing"
)

func TestRemoved(t *testing.T) {
	dir := t.TempDir()

	for name, test := range map[string]struct {
		path string
		want bool
	}{
		"map die er staat":          {dir, false},
		"verwijderd uit een map":    {filepath.Join(dir, "weg"), true},
		"ook de map erboven is weg": {filepath.Join(dir, "weg", "repo"), false},
	} {
		if got := removed(test.path); got != test.want {
			t.Errorf("%s: removed(%q) = %v, want %v", name, test.path, got, test.want)
		}
	}
}
