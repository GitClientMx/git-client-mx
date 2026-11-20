package services

import (
	"context"
	"reflect"
	"testing"
)

// Zoeken in de wijzigingen van één bestand loopt door over hernoemingen heen (--follow). Zonder dat
// zou de hernoem-commit als treffer verschijnen en de commit waarin de tekst onder de oude naam erbij
// kwam ontbreken. git kan --follow niet met --no-walk, dus dit gaat niet in stappen: zonder voortgang,
// en een volgende pagina is --skip vanaf het begin.
func TestContentSearchFollowsARenamedFile(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	history := NewHistoryService(e.repos.workspace)

	e.commit("oud.txt", "een\ntwee\nneedle\nvier\nvijf\nzes\n")
	e.git("mv", "oud.txt", "nieuw.txt")
	e.git("commit", "--quiet", "-m", "hernoemd")
	e.commit("nieuw.txt", "een\ntwee\nvier\nvijf\nzes\nzeven\n")

	query := HistoryQuery{Content: "needle", Path: "nieuw.txt"}

	page, err := history.Log(ctx, e.root, query, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	// De commit die de tekst weghaalde, en die waarin ze onder de oude naam erbij kwam; niet de hernoeming.
	if want := []string{"commit nieuw.txt", "commit oud.txt"}; !reflect.DeepEqual(subjects(page), want) {
		t.Errorf("treffers = %v, wil %v", subjects(page), want)
	}

	// Niet in stappen: er is geen voortgang om te tonen.
	if progress := history.SearchProgress(e.root); progress.Total != 0 {
		t.Errorf("voortgang = %+v, wil niets: dit zoekt zonder stappen", progress)
	}

	// Een volgende pagina is --skip: dezelfde commits, vanaf de tweede.
	next, err := history.Log(ctx, e.root, query, 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"commit oud.txt"}; !reflect.DeepEqual(subjects(next), want) {
		t.Errorf("tweede pagina = %v, wil %v", subjects(next), want)
	}

	// Een map heeft geen bestandshistorie: die zoekt wel in stappen, met voortgang.
	dir := HistoryQuery{Content: "needle", Path: "."}
	if _, err := history.Log(ctx, e.root, dir, 0, 10); err != nil {
		t.Fatal(err)
	}
	if progress := history.SearchProgress(e.root); progress.Total == 0 {
		t.Errorf("voortgang van een map = %+v, wil een totaal", progress)
	}
}
