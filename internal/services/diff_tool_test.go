package services

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// De nep-tool is het testprogramma zelf: TestFakeTool doet alleen iets als het als tool wordt gestart (FAKE_TOOL=1, door
// fakeRunner gezet), en leest dan zijn opdracht achter "--".
//
//	diff   <local> <remote> <record>                      schrijft op wat het zag
//	merge  <mode> <base> <local> <remote> <merged> <record>  mode: edit, same of fail
func TestFakeTool(t *testing.T) {
	if os.Getenv("FAKE_TOOL") != "1" {
		t.Skip("alleen als nep-tool")
	}

	args := os.Args[slices.Index(os.Args, "--")+1:]
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}

	switch args[0] {
	case "diff":
		info, err := os.Stat(args[1])
		if err != nil {
			t.Fatal(err)
		}
		record := "local=" + read(args[1]) + "|remote=" + read(args[2]) + "|readonly=" + boolText(info.Mode().Perm()&0o200 == 0)
		if err := os.WriteFile(args[3], []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
	case "merge":
		record := "base=" + read(args[2]) + "|local=" + read(args[3]) + "|remote=" + read(args[4])
		if err := os.WriteFile(args[6], []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
		switch args[1] {
		case "edit":
			if err := os.WriteFile(args[5], []byte("een\nopgelost door de tool\ndrie\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		case "fail":
			os.Exit(3)
		}
	}
}

func boolText(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

// fakeRunner start argv als nep-tool: het testprogramma met FAKE_TOOL=1, zonder shell.
func fakeRunner(ctx context.Context, argv []string) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(), "FAKE_TOOL=1")

	return cmd.Run()
}

// fakeCommand is de commandoregel voor de nep-tool met de gegeven opdracht.
func fakeCommand(args ...string) string {
	return `"` + os.Args[0] + `" -test.run=^TestFakeTool$ -- ` + strings.Join(args, " ")
}

func newDiffTool(e *env) *DiffToolService {
	return NewDiffToolService(e.workspace, e.conflicts, fakeRunner)
}

func TestOpenDiffGeeftBeideKantenAlsAlleenLezenKopie(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "oud\n")
	first := e.rev("HEAD")
	e.commit("a.txt", "nieuw\n")
	second := e.rev("HEAD")
	record := filepath.Join(t.TempDir(), "record")

	err := newDiffTool(e).OpenDiff(context.Background(), e.root, fakeCommand("diff", "{local}", "{remote}", `"`+record+`"`),
		DiffSide{Rev: first, Path: "a.txt"}, DiffSide{Rev: second, Path: "a.txt"})
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "local=oud\n|remote=nieuw\n|readonly=yes" {
		t.Errorf("de tool zag %q", got)
	}
}

func TestOpenDiffWerkmapEnNieuweKant(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "oud\n")
	e.write("a.txt", "in de werkmap\n")
	record := filepath.Join(t.TempDir(), "record")

	// Een nieuw bestand heeft geen oude kant: de tool krijgt een leeg bestand.
	err := newDiffTool(e).OpenDiff(context.Background(), e.root, fakeCommand("diff", "{local}", "{remote}", `"`+record+`"`),
		DiffSide{}, DiffSide{Path: "a.txt"})
	if err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(record)
	if string(got) != "local=|remote=in de werkmap\n|readonly=yes" {
		t.Errorf("de tool zag %q", got)
	}
}

func TestOpenDiffWeigertEenOnveiligeOfOnvolledigeOpdracht(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "oud\n")
	tool := newDiffTool(e)
	ctx := context.Background()
	side := DiffSide{Path: "a.txt"}

	assertCode(t, tool.OpenDiff(ctx, e.root, "meld {local}", side, side), CodeInvalidArgument)
	assertCode(t, tool.OpenDiff(ctx, e.root, "", side, side), CodeInvalidArgument)
	assertCode(t, tool.OpenDiff(ctx, e.root, "meld {local} {remote}", DiffSide{Path: "../x"}, side), CodeInvalidArgument)
	assertCode(t, tool.OpenDiff(ctx, e.root, "meld {local} {remote}", DiffSide{Rev: "--output=x", Path: "a.txt"}, side), CodeInvalidArgument)
}

func TestOpenDiffToolDieNietBestaatGeeftToolNotFound(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "oud\n")
	side := DiffSide{Path: "a.txt"}

	assertCode(t, newDiffTool(e).OpenDiff(context.Background(), e.root, "git-client-mx-bestaat-niet {local} {remote}", side, side), CodeToolNotFound)
}

func TestOpenDiffNegeertEenFoutcodeVanDeTool(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "oud\n")
	side := DiffSide{Path: "a.txt"}

	// Een diff-tool geeft met een foutcode vaak aan dat de bestanden verschillen: dat is geen fout.
	failing := NewDiffToolService(e.workspace, e.conflicts, func(context.Context, []string) error {
		return exec.CommandContext(context.Background(), "false").Run()
	})
	if err := failing.OpenDiff(context.Background(), e.root, "x {local} {remote}", side, side); err != nil {
		t.Errorf("OpenDiff = %v, wil nil", err)
	}
}

func TestOpenDiffAlleenInDeDesktopApp(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "oud\n")
	side := DiffSide{Path: "a.txt"}

	assertCode(t, NewDiffToolService(e.workspace, e.conflicts, nil).OpenDiff(context.Background(), e.root, "x {local} {remote}", side, side), CodeUnsupported)
}

// conflictingFile geeft een repository met een conflict in a.txt (ons "twee van main", hun "TWEE van feature").
func conflictingFile(t *testing.T) *env {
	t.Helper()

	e, _ := conflictingWithMessages(t)
	assertCode(t, e.operations.Merge(context.Background(), e.root, "feature", false), CodeConflict)

	return e
}

func TestOpenMergeGeeftHetResultaatVanDeToolTerugZonderHetBestandTeWijzigen(t *testing.T) {
	t.Parallel()

	e := conflictingFile(t)
	before, _ := os.ReadFile(filepath.Join(e.root, "a.txt"))
	record := filepath.Join(t.TempDir(), "record")
	tool := fakeCommand("merge", "edit", "{base}", "{local}", "{remote}", "{merged}", `"`+record+`"`)

	result, err := newDiffTool(e).OpenMerge(context.Background(), e.root, tool, "a.txt")
	if err != nil {
		t.Fatal(err)
	}

	if !result.Changed || result.Text != "een\nopgelost door de tool\ndrie\n" || result.MarkersLeft {
		t.Errorf("result = %+v", result)
	}
	got, _ := os.ReadFile(record)
	if want := "base=een\ntwee\ndrie\n|local=een\ntwee van main\ndrie\n|remote=een\nTWEE van feature\ndrie\n"; string(got) != want {
		t.Errorf("de tool zag %q, wil %q", got, want)
	}

	// Het bestand in de repository is nog het conflict: pas "Use the result" bewaart het.
	after, _ := os.ReadFile(filepath.Join(e.root, "a.txt"))
	if string(after) != string(before) {
		t.Errorf("a.txt veranderde: %q", after)
	}

	// Er is een snapshot van het werk van voor de tool.
	snapshots, err := NewSnapshotService(e.workspace, nil).List(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(snapshots, func(s Snapshot) bool { return s.Reason == SnapshotMergeTool }) {
		t.Errorf("geen snapshot met reden mergeTool: %+v", snapshots)
	}
}

func TestOpenMergeZonderWijzigingIsChangedFalse(t *testing.T) {
	t.Parallel()

	e := conflictingFile(t)
	record := filepath.Join(t.TempDir(), "record")
	tool := fakeCommand("merge", "same", "{base}", "{local}", "{remote}", "{merged}", `"`+record+`"`)

	result, err := newDiffTool(e).OpenMerge(context.Background(), e.root, tool, "a.txt")
	if err != nil {
		t.Fatal(err)
	}

	// De tool liet het resultaat staan zoals git het samenvoegde: met de conflictmarkeringen, en niets om te bewaren.
	if result.Changed || !result.MarkersLeft {
		t.Errorf("result = %+v", result)
	}
}

func TestOpenMergeToolDieFaaltLaatAllesZoalsHetWas(t *testing.T) {
	t.Parallel()

	e := conflictingFile(t)
	before, _ := os.ReadFile(filepath.Join(e.root, "a.txt"))
	record := filepath.Join(t.TempDir(), "record")
	tool := fakeCommand("merge", "fail", "{base}", "{local}", "{remote}", "{merged}", `"`+record+`"`)

	_, err := newDiffTool(e).OpenMerge(context.Background(), e.root, tool, "a.txt")
	assertCode(t, err, CodeToolFailed)

	after, _ := os.ReadFile(filepath.Join(e.root, "a.txt"))
	if string(after) != string(before) {
		t.Errorf("a.txt veranderde: %q", after)
	}
	if _, err := e.conflicts.File(context.Background(), e.root, "a.txt"); err != nil {
		t.Errorf("het conflict is niet meer open: %v", err)
	}
}

func TestOpenMergeToolDieNietBestaat(t *testing.T) {
	t.Parallel()

	e := conflictingFile(t)

	_, err := newDiffTool(e).OpenMerge(context.Background(), e.root, "git-client-mx-bestaat-niet {merged}", "a.txt")
	assertCode(t, err, CodeToolNotFound)
}

func TestOpenMergeVraagtOmMergedEnEenConflict(t *testing.T) {
	t.Parallel()

	e := conflictingFile(t)
	tool := newDiffTool(e)
	ctx := context.Background()

	_, err := tool.OpenMerge(ctx, e.root, "meld {local} {remote}", "a.txt")
	assertCode(t, err, CodeInvalidArgument)

	// Een bestand zonder conflict.
	_, err = tool.OpenMerge(ctx, e.root, "meld {merged}", "zonder-conflict.txt")
	if err == nil {
		t.Error("een bestand zonder conflict is geen merge")
	}
}

func TestExpandToolHoudtEenBestandsnaamMetSpatiesEenArgument(t *testing.T) {
	t.Parallel()

	argv := expandTool([]string{"meld", "--out={merged}", "{local}"}, map[string]string{"{merged}": `/tmp/a b & c/x.txt`, "{local}": "/tmp/l"})

	if want := []string{"meld", "--out=/tmp/a b & c/x.txt", "/tmp/l"}; !slices.Equal(argv, want) {
		t.Errorf("argv = %q, wil %q", argv, want)
	}
}
