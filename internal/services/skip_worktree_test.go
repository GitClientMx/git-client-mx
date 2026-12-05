package services

import (
	"context"
	"slices"
	"testing"
)

func TestSkipWorktreeHidesALocalChangeUntilTrackedAgain(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("met spatie.txt", "een\n")
	ctx := context.Background()
	service := e.changes
	e.write("met spatie.txt", "lokaal\n")

	if err := service.SkipWorktree(ctx, e.root, []string{"met spatie.txt"}); err != nil {
		t.Fatal(err)
	}
	e.assertStatus()
	if list, err := service.SkippedFiles(ctx, e.root); err != nil || !slices.Equal(list, []string{"met spatie.txt"}) {
		t.Errorf("SkippedFiles = %v, %v", list, err)
	}

	if err := service.TrackAgain(ctx, e.root, []string{"met spatie.txt"}); err != nil {
		t.Fatal(err)
	}
	e.assertStatus("/modified met spatie.txt")
	if list, err := service.SkippedFiles(ctx, e.root); err != nil || len(list) != 0 {
		t.Errorf("SkippedFiles na TrackAgain = %v, %v", list, err)
	}
	if err := service.SkipWorktree(ctx, e.root, []string{"bestaat-niet.txt"}); err == nil {
		t.Error("een onbekend bestand hoort een fout te geven")
	}
	assertCode(t, service.SkipWorktree(ctx, e.root, []string{"../buiten"}), CodeInvalidArgument)
}
