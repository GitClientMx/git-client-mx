package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryArgument(t *testing.T) {
	t.Parallel()

	work := t.TempDir()
	project := filepath.Join(work, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(work, "bestand.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, test := range map[string]struct {
		args       []string
		workingDir string
		want       string
	}{
		"geen argumenten":                  {nil, work, ""},
		"een punt is de werkmap":           {[]string{"."}, project, project},
		"een relatief pad":                 {[]string{"project"}, work, project},
		"een absoluut pad":                 {[]string{project}, "", project},
		"met een omweg":                    {[]string{filepath.Join(project, "..", "project")}, work, project},
		"opties tellen niet mee":           {[]string{MinimisedFlag, "--andere", project}, work, project},
		"een bestand is geen map":          {[]string{file}, work, ""},
		"een map die er niet is":           {[]string{"bestaat-niet"}, work, ""},
		"relatief zonder werkmap":          {[]string{"project"}, "", ""},
		"een leeg argument":                {[]string{"", project}, work, project},
		"niet het volgende argument raden": {[]string{"bestaat-niet", project}, work, ""},
	} {
		if got := RepositoryArgument(test.args, test.workingDir); got != test.want {
			t.Errorf("%s: RepositoryArgument(%q, %q) = %q, want %q", name, test.args, test.workingDir, got, test.want)
		}
	}
}
