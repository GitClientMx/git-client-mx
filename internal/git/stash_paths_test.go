package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// content leest een bestand uit de werkmap; "" als het er niet is.
func content(t *testing.T, dir, file string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(file)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}

	return string(data)
}

func discard(t *testing.T, dir, path string) {
	t.Helper()

	if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(path))); err != nil {
		t.Fatal(err)
	}
}

// Een stash van gekozen paden mag niets weggooien dat er niet in staat.
func TestPushStashPathsKeepsWhatIsInTheWay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// change maakt van een repository met a en d/f de toestand van het geval.
		change   func(t *testing.T, dir string)
		selected string
		kept     string
	}{
		{
			name: "een bestand op de plek van een map",
			change: func(t *testing.T, dir string) {
				discard(t, dir, "d")
				write(t, dir, "d", "kostbaar")
			},
			selected: "d/f",
			kept:     "d",
		},
		{
			name: "een map op de plek van een bestand",
			change: func(t *testing.T, dir string) {
				discard(t, dir, "a")
				write(t, dir, "a/new", "kostbaar")
			},
			selected: "a",
			kept:     "a/new",
		},
		{
			name: "een nieuw bestand op de oude naam van een hernoeming",
			change: func(t *testing.T, dir string) {
				git(t, dir, "mv", "a", "b")
				write(t, dir, "a", "kostbaar")
			},
			selected: "b",
			kept:     "a",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := newRepo(t)
			commit(t, dir, "a", "a\n")
			commit(t, dir, "d/f", "f\n")
			tt.change(t, dir)

			_, err := NewRunner().PushStashPaths(context.Background(), dir, "", []string{tt.selected})

			if !errors.Is(err, ErrStashWouldOverwrite) {
				t.Errorf("fout = %v, wil ErrStashWouldOverwrite", err)
			}
			if got := content(t, dir, tt.kept); got != "kostbaar" {
				t.Errorf("%s = %q, wil %q", tt.kept, got, "kostbaar")
			}
			if list := git(t, dir, "stash", "list"); len(list) != 0 {
				t.Errorf("er is toch een stash gemaakt: %s", list)
			}
		})
	}
}

// Is het bestand dat in de weg staat ook gekozen, dan gaat het mee de stash in en komt het terug.
func TestPushStashPathsWithWhatIsInTheWaySelected(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		change   func(t *testing.T, dir string)
		selected []string
		file     string
	}{
		{
			name: "een bestand op de plek van een map",
			change: func(t *testing.T, dir string) {
				discard(t, dir, "d")
				write(t, dir, "d", "kostbaar")
			},
			selected: []string{"d/f", "d"},
			file:     "d",
		},
		{
			name: "een nieuw bestand op de oude naam van een hernoeming",
			change: func(t *testing.T, dir string) {
				git(t, dir, "mv", "a", "b")
				write(t, dir, "a", "kostbaar")
			},
			selected: []string{"b", "a"},
			file:     "a",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := newRepo(t)
			commit(t, dir, "a", "a\n")
			commit(t, dir, "d/f", "f\n")
			tt.change(t, dir)

			if _, err := NewRunner().PushStashPaths(context.Background(), dir, "", tt.selected); err != nil {
				t.Fatal(err)
			}
			if status := git(t, dir, "status", "--porcelain"); len(status) != 0 {
				t.Fatalf("na het stashen niet schoon: %s", status)
			}

			git(t, dir, "stash", "pop", "--index")
			if got := content(t, dir, tt.file); got != "kostbaar" {
				t.Errorf("na pop is %s = %q, wil %q", tt.file, got, "kostbaar")
			}
		})
	}
}
