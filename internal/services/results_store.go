package services

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// Bewaarde resultaten: wat een agent of Claude als uitkomst gaf en wat de gebruiker daarna nog wil zien, zoals het oordeel
// van Claude over de diff tegenover de opdracht (nice 67) en de bevinding van de tegenspeler (nice 68). Zonder dit is het
// weg na een herstart van de app, en kost het opnieuw vragen geld of tijd.
//
// Net als het notitieblok staan ze niet in de repository maar in de .git-map, zodat ze nooit in een commit of push komen:
// <gemeenschappelijke .git>/git-client-mx/results/<naam>.json, een lijst met een sleutel per resultaat. Alle worktrees van
// een repository delen het bestand. Het zijn gegevens uit een eerdere sessie, geen waarheid: wie ze toont, zegt bij welke
// commit ze hoorden en of die nog de huidige is.

// maxSavedResults is hoeveel resultaten één bestand houdt; de oudste vallen weg.
const maxSavedResults = 50

// resultsMu serialiseert het lezen en schrijven van alle resultbestanden. Eén slot voor allemaal: het zijn kleine bestanden,
// en er is zelden iets dat tegelijk schrijft.
var resultsMu sync.Mutex

// savedResult is één bewaard resultaat in een bestand.
type savedResult struct {
	Key   string          `json:"key"`
	At    time.Time       `json:"at"`
	Value json.RawMessage `json:"value"`
}

// resultsPath is het bestand voor resultaten met deze naam, in de gemeenschappelijke .git-map van de repository van root.
func resultsPath(ctx context.Context, workspace *Workspace, root, name string) (string, error) {
	if err := workspace.require(root); err != nil {
		return "", err
	}

	_, common, err := workspace.git.GitDirs(ctx, root)
	if err != nil {
		return "", toError(err)
	}

	return filepath.Join(common, "git-client-mx", "results", name+".json"), nil
}

// readResults leest het bestand; een bestand dat er niet is of kapot is, geeft een lege lijst: een resultaat is een gemak en
// hoort niets te breken.
func readResults(path string) []savedResult {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var results []savedResult
	if err := json.Unmarshal(data, &results); err != nil {
		return nil
	}

	return results
}

// saveResult bewaart value onder key in het bestand op path en vervangt wat er al onder die sleutel stond. Het schrijft in één
// keer weg, zodat een afgebroken schrijfactie het oude laat staan.
func saveResult(path, key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	resultsMu.Lock()
	defer resultsMu.Unlock()

	results := slices.DeleteFunc(readResults(path), func(r savedResult) bool { return r.Key == key })
	results = append(results, savedResult{Key: key, At: time.Now().UTC(), Value: raw})
	if len(results) > maxSavedResults {
		results = results[len(results)-maxSavedResults:]
	}

	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	if err := os.Rename(temp, path); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// deleteResult haalt het resultaat onder key weg; een resultaat dat er niet is, is geen fout.
func deleteResult(path, key string) {
	resultsMu.Lock()
	defer resultsMu.Unlock()

	results := readResults(path)
	kept := slices.DeleteFunc(slices.Clone(results), func(r savedResult) bool { return r.Key == key })
	if len(kept) == len(results) {
		return
	}

	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return
	}
	temp := path + ".tmp"
	if os.WriteFile(temp, data, 0o600) == nil {
		_ = os.Rename(temp, path)
	}
}

// loadResult leest het resultaat onder key in into en zegt wanneer het bewaard is. found is onwaar als er niets is of het niet
// te lezen is.
func loadResult(path, key string, into any) (at time.Time, found bool) {
	resultsMu.Lock()
	defer resultsMu.Unlock()

	for _, r := range readResults(path) {
		if r.Key != key {
			continue
		}
		if err := json.Unmarshal(r.Value, into); err != nil {
			return time.Time{}, false
		}

		return r.At, true
	}

	return time.Time{}, false
}
