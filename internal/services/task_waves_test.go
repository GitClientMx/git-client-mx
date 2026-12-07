package services

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func planned(after []int, files ...string) PlannedTask {
	return PlannedTask{Title: "t", Task: "t", Files: files, After: after}
}

func TestPlanWaves(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		tasks    []PlannedTask
		foldCase bool
		waves    [][]int
	}{
		"separate files":       {[]PlannedTask{planned(nil, "a.go"), planned(nil, "b.go")}, false, [][]int{{1, 2}}},
		"same file":            {[]PlannedTask{planned(nil, "a.go"), planned(nil, "./a.go"), planned(nil, "b.go")}, false, [][]int{{1, 3}, {2}}},
		"folder and file":      {[]PlannedTask{planned(nil, "src/app/**"), planned(nil, `src\app\x.ts`), planned(nil, "src/apple.ts")}, false, [][]int{{1, 3}, {2}}},
		"file before folder":   {[]PlannedTask{planned(nil, "src/app/x.ts"), planned(nil, "src/")}, false, [][]int{{1}, {2}}},
		"case on Windows":      {[]PlannedTask{planned(nil, "Src/A.go"), planned(nil, "src/a.go")}, true, [][]int{{1}, {2}}},
		"case elsewhere":       {[]PlannedTask{planned(nil, "Src/A.go"), planned(nil, "src/a.go")}, false, [][]int{{1, 2}}},
		"dependency":           {[]PlannedTask{planned([]int{2}, "a"), planned(nil, "b"), planned([]int{1}, "c")}, false, [][]int{{2}, {1}, {3}}},
		"without files, alone": {[]PlannedTask{planned(nil, "a"), planned(nil), planned(nil, "b")}, false, [][]int{{1, 3}, {2}}},
		"unusable path, alone": {[]PlannedTask{planned(nil, "../x"), planned(nil, "b")}, false, [][]int{{1}, {2}}},
		"no tasks":             {nil, false, [][]int{}},
	} {
		if got := planWaves(test.tasks, test.foldCase).Waves; !reflect.DeepEqual(got, test.waves) {
			t.Errorf("%s: waves = %v, want %v", name, got, test.waves)
		}
	}
}

func TestPlanWavesReportsWhatCannotBePlaced(t *testing.T) {
	t.Parallel()

	plan := planWaves([]PlannedTask{
		planned([]int{2}, "a"),
		planned([]int{1}, "b"),
		planned([]int{9, 0}, "c"),
		planned([]int{3}, "d"),
		planned([]int{5}, "e"),
		planned(nil, "f"),
	}, false)

	if !reflect.DeepEqual(plan.Waves, [][]int{{6}}) {
		t.Fatalf("waves = %v", plan.Waves)
	}
	if !plan.Tasks[0].Cycle || !plan.Tasks[1].Cycle || !plan.Tasks[4].Cycle || plan.Tasks[3].Cycle {
		t.Errorf("cycles = %+v", plan.Tasks)
	}
	if !reflect.DeepEqual(plan.Tasks[2].Unknown, []int{9, 0}) || !reflect.DeepEqual(plan.Tasks[3].Blocked, []int{3}) {
		t.Errorf("unknown and blocked = %+v", plan.Tasks)
	}
}

func TestExpectedPath(t *testing.T) {
	t.Parallel()

	for _, good := range []string{"a.go", "app/[id]/page.tsx", ".github/workflows/ci.yml"} {
		if path, ok := expectedPath(good); !ok || path != good {
			t.Errorf("%q: %q, %v", good, path, ok)
		}
	}
	for _, bad := range []string{"", ".", "/etc/passwd", "C:/x", "a/../b", "..", "src/*.ts", "a.go.", ".GIT/config", "a\nb"} {
		if _, ok := expectedPath(bad); ok {
			t.Errorf("%q is accepted", bad)
		}
	}
}

func TestPlanTasksSaysWhatExistsAndWhichAgentWorksThere(t *testing.T) {
	t.Parallel()

	w := newWorktreeEnv(t)
	busy := w.create("busy")
	if err := os.MkdirAll(filepath.Join(busy, "src"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(busy, "src", "new.go"), []byte("package src\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.root, "here.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	plan, err := w.service.PlanTasks(context.Background(), w.root, []PlannedTask{planned(nil, "src/new.go", "here.txt", "../out")})
	if err != nil {
		t.Fatal(err)
	}

	files := plan.Tasks[0].Files
	if files[0].Kind != "" || !reflect.DeepEqual(files[0].Agents, []string{"busy"}) {
		t.Errorf("src/new.go = %+v", files[0])
	}
	if files[1].Kind != "file" || len(files[1].Agents) != 0 {
		t.Errorf("here.txt = %+v", files[1])
	}
	if files[2].Valid || !plan.Tasks[0].Unpredictable {
		t.Errorf("../out = %+v", files[2])
	}

	_, err = w.service.PlanTasks(context.Background(), w.root, make([]PlannedTask, MaxPlannedTasks+1))
	assertCode(t, err, CodeInvalidArgument)
}
