package services

import (
	"context"
	"crypto/sha1" //nolint:gosec // Geen beveiliging: alleen een kort kenmerk voor een bestandsnaam.
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Statusbestanden: wat de app per repository onthoudt zonder het in de repository te zetten. Ze staan onder
// <.git>/git-client-mx/, zodat ze nooit in een commit of een push komen, en worden overal op dezelfde manier gelezen en
// geschreven.

// stateDir is de map van de app in een .git-map.
const stateDir = "git-client-mx"

// unsafeFileChars zijn de tekens die niet in de bestandsnaam van een branch komen.
var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// statePath is het statusbestand parts in de gemeenschappelijke .git-map van de repository van root: alle worktrees
// delen het.
func (w *Workspace) statePath(ctx context.Context, root string, parts ...string) (string, error) {
	if err := w.require(root); err != nil {
		return "", err
	}

	_, common, err := w.git.GitDirs(ctx, root)
	if err != nil {
		return "", toError(err)
	}

	return filepath.Join(append([]string{common, stateDir}, parts...)...), nil
}

// branchFileName is de bestandsnaam voor branch: de branch met alleen veilige tekens, plus een kenmerk van de echte
// naam, zodat "a/b" en "a-b" niet botsen.
func branchFileName(branch string) string {
	sum := sha1.Sum([]byte(branch)) //nolint:gosec // Zie de import.

	return unsafeFileChars.ReplaceAllString(branch, "-") + "-" + hex.EncodeToString(sum[:4]) + ".json"
}

// readJSONState leest het statusbestand op path; empty maakt de waarde van een bestand dat er niet is. Een bestand dat
// geen geldige JSON is, maakt niets onbruikbaar: het gaat opzij (".corrupt-<tijd>") en telt als niet aanwezig, zodat de
// volgende schrijfactie niet wist wat erin stond. Lukt het opzij zetten niet, dan is dat een fout.
func readJSONState[T any](path string, empty func() T) (T, error) {
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return empty(), nil
	case err != nil:
		return empty(), &Error{Code: CodeInternal, Detail: err.Error()}
	}

	value := empty()
	if parseErr := json.Unmarshal(data, &value); parseErr != nil {
		aside := path + ".corrupt-" + time.Now().UTC().Format("20060102T150405.000")
		if err := os.Rename(path, aside); err != nil {
			return empty(), &Error{Code: CodeInternal, Detail: err.Error()}
		}
		slog.Warn("unreadable state file set aside", "file", aside, "error", parseErr)

		// Wat er half gelezen is, telt niet.
		return empty(), nil
	}

	return value, nil
}

// writeJSONState schrijft value in één keer weg, zodat een afgebroken schrijfactie het oude bestand laat staan.
func writeJSONState(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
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
		_ = os.Remove(temp)

		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}
