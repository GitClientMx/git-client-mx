package services

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// fakeTester is een testronde die onthoudt wat hij kreeg, zonder een echt testcommando.
type fakeTester struct {
	commits []string
	test    *QueueTest
	err     error
}

func (f *fakeTester) testCommit(_ context.Context, _, commit string) (*QueueTest, error) {
	f.commits = append(f.commits, commit)

	return f.test, f.err
}

// twoReleases voegt een tweede release-tak toe aan backportRepo.
func twoReleases(t *testing.T) (*env, *BackportService, string) {
	t.Helper()

	e, service, fix := backportRepo(t)
	e.git("branch", "release/1.3", "release/1.4")

	return e, service, fix
}

func TestBranchListMarksABranchWhoseChangeIsAlreadyInHeadUnderAnotherHash(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("switch", "--quiet", "-c", "picked")
	e.commit("p.txt", "gekozen\n")
	e.git("switch", "--quiet", "-c", "own", "main")
	e.commit("o.txt", "eigen werk\n")
	e.git("switch", "--quiet", "main")
	e.commit("b.txt", "main loopt door\n")
	e.git("cherry-pick", "picked")

	list, err := NewBranchService(e.workspace).List(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	same := map[string]bool{}
	for _, b := range list.Branches {
		same[b.Name] = b.SameChange
	}
	if !same["picked"] || same["own"] || same["main"] {
		t.Errorf("sameChange = %v, want only picked", same)
	}
}

func TestBranchListLeavesAMergedBranchWithoutTheLabel(t *testing.T) {
	t.Parallel()

	e := sameChangeRepo(t)
	e.git("branch", "merged")

	list, err := NewBranchService(e.workspace).List(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range list.Branches {
		if b.SameChange {
			t.Errorf("%s is marked same-change, but it is plainly merged", b.Name)
		}
	}
}

func TestBackportCheckNamesTheBranchesThatHaveTheChangeUnderAnotherHash(t *testing.T) {
	t.Parallel()

	e, service, fix := twoReleases(t)
	e.git("switch", "--quiet", "release/1.3")
	// Een eigen commit eerst: anders is de cherry-pick bit voor bit dezelfde commit als de fix zelf.
	e.commit("r.txt", "eigen werk op 1.3\n")
	e.git("cherry-pick", fix)
	e.git("switch", "--quiet", "main")

	check, err := service.Check(context.Background(), e.root, "release/1.4", []string{fix})
	if err != nil {
		t.Fatal(err)
	}
	if len(check.Commits) != 1 || check.Commits[0].AlreadyThere {
		t.Fatalf("check = %+v, want release/1.4 without the change", check)
	}
	if got := check.Commits[0].SameChangeIn; !slices.Equal(got, []string{"release/1.3"}) {
		t.Errorf("sameChangeIn = %v, want only release/1.3: main has the commit itself, release/1.4 is the target", got)
	}
}

func TestBackportRunManyMakesABranchPerTarget(t *testing.T) {
	t.Parallel()

	e, service, fix := twoReleases(t)
	mainBefore := e.rev("main")

	results, err := service.RunMany(context.Background(), e.root, BackportManyRequest{
		Targets: []string{"release/1.4", "release/1.3"}, Commits: []string{fix}, Name: "fix",
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 2 {
		t.Fatalf("results = %+v, want one per target", results)
	}
	for i, branch := range []string{"backport/release/1.4/fix", "backport/release/1.3/fix"} {
		if results[i].Status != BackportClean || results[i].Branch != branch || results[i].Tip != e.rev(branch) {
			t.Errorf("results[%d] = %+v, want a clean %s", i, results[i], branch)
		}
	}
	if got := e.rev("main"); got != mainBefore {
		t.Errorf("main moved to %s", got)
	}
	assertNoBackportLeftovers2(t, e, service)
}

func TestBackportRunManyKeepsGoingAfterATargetFails(t *testing.T) {
	t.Parallel()

	e, service, fix := twoReleases(t)

	results, err := service.RunMany(context.Background(), e.root, BackportManyRequest{
		Targets: []string{"release/nope", "release/1.3"}, Commits: []string{fix}, Name: "fix",
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(results) != 2 || results[0].Error == "" || results[0].Target != "release/nope" {
		t.Fatalf("results = %+v, want an error for the first target", results)
	}
	if results[1].Status != BackportClean || results[1].Error != "" {
		t.Errorf("results[1] = %+v, want the second target to be made anyway", results[1])
	}
}

func TestBackportRunManyChecksTheRequest(t *testing.T) {
	t.Parallel()

	e, service, fix := twoReleases(t)

	for name, targets := range map[string][]string{
		"none":     nil,
		"twice":    {"release/1.4", "release/1.4"},
		"too many": {"a", "b", "c", "d", "e", "f", "g", "h", "i"},
	} {
		if _, err := service.RunMany(context.Background(), e.root, BackportManyRequest{Targets: targets, Commits: []string{fix}}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	assertNoBackportLeftovers(t, e, service)
}

func TestBackportRunManyTestsEveryCleanBackportOnItsTip(t *testing.T) {
	t.Parallel()

	e, service, fix := twoReleases(t)
	tester := &fakeTester{test: &QueueTest{Command: "make test", Passed: true}}
	service.tests = tester

	results, err := service.RunMany(context.Background(), e.root, BackportManyRequest{
		Targets: []string{"release/1.4", "release/1.3"}, Commits: []string{fix}, Name: "fix", Test: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(tester.commits) != 2 || tester.commits[0] != results[0].Tip || tester.commits[1] != results[1].Tip {
		t.Errorf("tested %v, want the tip of each backport", tester.commits)
	}
	for _, r := range results {
		if r.Test == nil || !r.Test.Passed || r.TestError != "" {
			t.Errorf("result = %+v, want a passed test", r)
		}
	}
}

func TestBackportRunManyKeepsABackportWhoseTestsCouldNotRun(t *testing.T) {
	t.Parallel()

	e, service, fix := twoReleases(t)
	service.tests = &fakeTester{err: errors.New("WSL is missing")}

	results, err := service.RunMany(context.Background(), e.root, BackportManyRequest{Targets: []string{"release/1.4"}, Commits: []string{fix}, Name: "fix", Test: true})
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != BackportClean || results[0].TestError != "WSL is missing" || results[0].Test != nil {
		t.Errorf("result = %+v, want a clean backport with the reason the tests did not run", results[0])
	}
	e.rev("backport/release/1.4/fix")
}

func TestBackportRunManyWithoutTestsAsksForNone(t *testing.T) {
	t.Parallel()

	e, service, fix := twoReleases(t)
	tester := &fakeTester{}
	service.tests = tester

	if _, err := service.RunMany(context.Background(), e.root, BackportManyRequest{Targets: []string{"release/1.4"}, Commits: []string{fix}, Name: "fix"}); err != nil {
		t.Fatal(err)
	}
	if len(tester.commits) != 0 {
		t.Errorf("tested %v, want no test round when Test is false", tester.commits)
	}
}
