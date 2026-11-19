package git

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// hashBlob slaat content op als blob, zonder filters of omzetting van regeleinden, en geeft de
// hash.
func hashBlob(t *testing.T, dir, content string) string {
	t.Helper()

	out, err := NewRunner().RunInput(context.Background(), dir, []byte(content), "hash-object", "-w", "--stdin")
	if err != nil {
		t.Fatal(err)
	}

	return trim(out)
}

func TestTrackedFiles(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()
	git(t, dir, "config", "core.autocrlf", "false")
	write(t, dir, ".gitattributes", "*.sh text eol=lf\n*.dat -text\n")

	crlf := hashBlob(t, dir, "a\r\nb\r\n")
	mixed := hashBlob(t, dir, "a\r\nb\n")
	binary := hashBlob(t, dir, "\x00\x01\x02\x03")
	script := hashBlob(t, dir, "echo hoi\n")
	link := hashBlob(t, dir, "doel.txt")
	commitHash := strings.Repeat("1", len(crlf))
	// Meerdere --cacheinfo in één aanroep: één proces voor alle paden. Een submodule (160000) en
	// een link (120000) hoeven niet op schijf te staan.
	git(t, dir, "update-index", "--add",
		"--cacheinfo", "100644,"+crlf+",crlf.txt",
		"--cacheinfo", "100644,"+mixed+",map met spatie/mixed.txt",
		"--cacheinfo", "100644,"+binary+",data.dat",
		"--cacheinfo", "100755,"+script+",run.sh",
		"--cacheinfo", "120000,"+link+",link",
		"--cacheinfo", "160000,"+commitHash+",sub",
	)

	files, err := NewRunner().TrackedFiles(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}

	want := []TrackedFile{
		{Path: "crlf.txt", Mode: "100644", Hash: crlf, EOL: "crlf", Attr: "", Size: 6},
		{Path: "data.dat", Mode: "100644", Hash: binary, EOL: "-text", Attr: "-text", Size: 4},
		{Path: "link", Mode: "120000", Hash: link, EOL: "", Attr: "", Size: 8},
		{Path: "map met spatie/mixed.txt", Mode: "100644", Hash: mixed, EOL: "mixed", Attr: "", Size: 5},
		{Path: "run.sh", Mode: "100755", Hash: script, EOL: "lf", Attr: "text eol=lf", Size: 9},
		{Path: "sub", Mode: "160000", Hash: commitHash, EOL: "", Attr: "", Size: -1},
	}
	if !slices.Equal(files, want) {
		t.Errorf("TrackedFiles =\n%+v\nwant\n%+v", files, want)
	}
	if !files[0].IsFile() || files[2].IsFile() || files[5].IsFile() {
		t.Error("IsFile hoort alleen voor gewone bestanden waar te zijn")
	}
}

func TestTrackedFilesConflictOnce(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	base := hashBlob(t, dir, "basis\n")
	ours := hashBlob(t, dir, "ons\n")
	theirs := hashBlob(t, dir, "hun\n")
	// Een conflict: hetzelfde pad in stage 1, 2 en 3.
	input := "100644 " + base + " 1\ta.txt\n100644 " + ours + " 2\ta.txt\n100644 " + theirs + " 3\ta.txt\n"
	if _, err := NewRunner().RunInput(context.Background(), dir, []byte(input), "update-index", "--index-info"); err != nil {
		t.Fatal(err)
	}

	files, err := NewRunner().TrackedFiles(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "a.txt" {
		t.Errorf("TrackedFiles = %+v, want a.txt één keer", files)
	}
}

func TestTrackedFilesEmptyRepository(t *testing.T) {
	t.Parallel()

	files, err := NewRunner().TrackedFiles(context.Background(), newRepo(t))
	if err != nil || len(files) != 0 {
		t.Errorf("TrackedFiles = %+v, %v; want niets", files, err)
	}
}

func TestParseTrackedFiles(t *testing.T) {
	t.Parallel()

	out := "100644 aaaa 0\ti/lf    w/crlf  attr/text=auto eol=crlf\tmap/a b.txt\x00" +
		"100644 bbbb 1\ti/lf    w/      attr/                 \tc.txt\x00" +
		"100644 cccc 2\ti/crlf  w/      attr/                 \tc.txt\x00" +
		"kapot\x00"
	want := []TrackedFile{
		{Path: "map/a b.txt", Mode: "100644", Hash: "aaaa", EOL: "lf", Attr: "text=auto eol=crlf", Size: -1},
		{Path: "c.txt", Mode: "100644", Hash: "bbbb", EOL: "lf", Attr: "", Size: -1},
	}
	if got := parseTrackedFiles([]byte(out)); !slices.Equal(got, want) {
		t.Errorf("parseTrackedFiles =\n%+v\nwant\n%+v", got, want)
	}
}

func TestHealthConfig(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	ctx := context.Background()

	config, err := NewRunner().HealthConfig(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if config != (HealthConfig{}) {
		t.Errorf("HealthConfig zonder instellingen = %+v", config)
	}

	git(t, dir, "config", "core.longpaths", "yes")
	git(t, dir, "config", "core.autocrlf", "input")

	config, err = NewRunner().HealthConfig(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := (HealthConfig{LongPaths: true, AutoCRLF: "input", AutoCRLFScope: "local"}); config != want {
		t.Errorf("HealthConfig = %+v, want %+v", config, want)
	}
}

func TestAutoCRLFValue(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{"true": "true", "On": "true", "": "true", "1": "true", "no": "false", "INPUT": "input", "raar": "raar"} {
		if got := autoCRLFValue(in); got != want {
			t.Errorf("autoCRLFValue(%q) = %q, want %q", in, got, want)
		}
	}
}
