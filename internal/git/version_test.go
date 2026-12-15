package git

import (
	"context"
	"testing"
)

func TestParseVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want Version
	}{
		{"git version 2.54.0.windows.1\n", Version{2, 54, 0, "2.54.0.windows.1"}},
		{"git version 2.39.3 (Apple Git-146)", Version{2, 39, 3, "2.39.3"}},
		{"git version 2.40.0", Version{2, 40, 0, "2.40.0"}},
		{"git version 2.45", Version{2, 45, 0, "2.45"}},
		{"git version 2.47.rc1", Version{2, 47, 0, "2.47.rc1"}},
	}

	for _, tt := range tests {
		got, err := ParseVersion(tt.in)
		if err != nil {
			t.Errorf("ParseVersion(%q) error = %v", tt.in, err)

			continue
		}
		if got != tt.want {
			t.Errorf("ParseVersion(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestParseVersionRejectsGarbage(t *testing.T) {
	t.Parallel()

	for _, in := range []string{"", "hg version 6.0", "git version", "git version x.y", "git version 2"} {
		if _, err := ParseVersion(in); err == nil {
			t.Errorf("ParseVersion(%q): verwachtte een fout", in)
		}
	}
}

func TestAtLeast(t *testing.T) {
	t.Parallel()

	tests := []struct {
		v, other Version
		want     bool
	}{
		{Version{Major: 2, Minor: 40}, MinimumVersion, true},
		{Version{Major: 2, Minor: 54, Patch: 1}, MinimumVersion, true},
		{Version{Major: 2, Minor: 39, Patch: 9}, MinimumVersion, false},
		{Version{Major: 3}, MinimumVersion, true},
		{Version{Major: 1, Minor: 99}, MinimumVersion, false},
		{Version{Major: 2, Minor: 40, Patch: 1}, Version{Major: 2, Minor: 40, Patch: 2}, false},
	}

	for _, tt := range tests {
		if got := tt.v.AtLeast(tt.other); got != tt.want {
			t.Errorf("%+v.AtLeast(%+v) = %v, want %v", tt.v, tt.other, got, tt.want)
		}
	}
}

func TestVersionOfInstalledGit(t *testing.T) {
	t.Parallel()

	requireGit(t)

	v, err := NewRunner().Version(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if v.Major < 2 {
		t.Errorf("Version() = %+v: onverwacht oud", v)
	}
}

func TestSafeForSubmoduleClone(t *testing.T) {
	t.Parallel()

	cases := map[string]bool{
		"git version 2.39.4":                 false, // geen fix voor CVE-2025-48384 in deze lijn
		"git version 2.40.2":                 false,
		"git version 2.43.0":                 false,
		"git version 2.43.7":                 true,
		"git version 2.44.3":                 false,
		"git version 2.45.4":                 true,
		"git version 2.47.2":                 false,
		"git version 2.47.3":                 true,
		"git version 2.49.0":                 false,
		"git version 2.49.1":                 true,
		"git version 2.50.0":                 false,
		"git version 2.50.1.windows.1":       true,
		"git version 2.51.0":                 true,
		"git version 2.54.0.windows.1":       true,
		"git version 3.0.0":                  true,
		"git version 2.39.3 (Apple Git-146)": false,
	}
	for output, want := range cases {
		version, err := ParseVersion(output)
		if err != nil {
			t.Fatalf("ParseVersion(%q): %v", output, err)
		}
		if got := version.SafeForSubmoduleClone(); got != want {
			t.Errorf("%s: SafeForSubmoduleClone = %v, want %v", output, got, want)
		}
	}
}
