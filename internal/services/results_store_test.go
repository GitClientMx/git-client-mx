package services

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestSavedResultsReplaceByKeyAndKeepTheNewest(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "results", "x.json")

	var value struct{ N int }
	if _, found := loadResult(path, "a", &value); found {
		t.Fatal("zonder bestand hoort er niets te zijn")
	}

	if err := saveResult(path, "a", struct{ N int }{1}); err != nil {
		t.Fatal(err)
	}
	if err := saveResult(path, "a", struct{ N int }{2}); err != nil {
		t.Fatal(err)
	}
	at, found := loadResult(path, "a", &value)
	if !found || value.N != 2 || at.IsZero() {
		t.Fatalf("a = %+v, %v, %v", value, found, at)
	}
	if got := len(readResults(path)); got != 1 {
		t.Errorf("dezelfde sleutel hoort te vervangen: %d resultaten", got)
	}

	for i := range maxSavedResults + 5 {
		if err := saveResult(path, "k"+strconv.Itoa(i), struct{ N int }{i}); err != nil {
			t.Fatal(err)
		}
	}
	if got := len(readResults(path)); got != maxSavedResults {
		t.Errorf("%d resultaten, verwacht %d", got, maxSavedResults)
	}
	if _, found := loadResult(path, "a", &value); found {
		t.Error("het oudste resultaat hoort weg te zijn")
	}
	if _, found := loadResult(path, "k"+strconv.Itoa(maxSavedResults+4), &value); !found {
		t.Error("het nieuwste resultaat hoort er te zijn")
	}
}

func TestSavedResultsSurviveAKapotBestand(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "x.json")
	if err := saveResult(path, "a", 1); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	var n int
	if _, found := loadResult(path, "a", &n); found {
		t.Error("een kapot bestand hoort niets te geven")
	}
	if err := saveResult(path, "b", 2); err != nil {
		t.Fatalf("opslaan na een kapot bestand: %v", err)
	}
	if _, found := loadResult(path, "b", &n); !found || n != 2 {
		t.Errorf("b = %d, %v", n, found)
	}
}
