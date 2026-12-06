package services

import (
	"context"
	"testing"
)

func TestReplaceAndRemoveReplacement(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	e.commit("a.txt", "twee\n")
	e.git("branch", "oud")
	e.git("commit", "--quiet", "--amend", "-m", "beter")
	ctx := context.Background()
	service := NewCommitService(e.workspace)
	old, replacement := e.revParse("oud"), e.revParse("HEAD")

	assertCode(t, service.Replace(ctx, e.root, "oud", "oud"), CodeInvalidArgument)
	assertCode(t, service.Replace(ctx, e.root, "bestaat-niet", "HEAD"), CodeInvalidArgument)
	if err := service.Replace(ctx, e.root, "oud", "HEAD"); err != nil {
		t.Fatal(err)
	}

	list, err := service.Replacements(ctx, e.root)
	if err != nil || len(list) != 1 {
		t.Fatalf("Replacements = %+v, %v", list, err)
	}
	// De onderwerpen zijn die van de commits zelf, niet van wat git er door de vervanging voor toont.
	if got := list[0]; got.Original.Hash != old || got.Original.Subject != "commit a.txt" || got.Replacement.Hash != replacement || got.Replacement.Subject != "beter" {
		t.Errorf("vervanging = %+v", got)
	}
	if err := service.Replace(ctx, e.root, "oud", "HEAD"); err == nil {
		t.Error("een tweede vervanging voor dezelfde commit hoort te weigeren")
	}

	if err := service.RemoveReplacement(ctx, e.root, old); err != nil {
		t.Fatal(err)
	}
	if list, err := service.Replacements(ctx, e.root); err != nil || len(list) != 0 {
		t.Errorf("na verwijderen: %+v, %v", list, err)
	}
	assertCode(t, service.RemoveReplacement(ctx, e.root, "--all"), CodeInvalidArgument)
}
