package chatlog

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"time"

	"git-client-mx/internal/textutil"
)

// Grenzen van de uittreksels.
const (
	maxExcerpts      = 500
	maxExcerptBytes  = 32 << 10
	maxExcerptsBytes = 10 << 20
	maxTurnText      = 2000
	maxDeleted       = 2000
)

// deletedName is het bestand met de commits waarvan de gebruiker het uittreksel wiste; geen .json, zodat het niet als
// uittreksel telt.
const deletedName = "deleted.list"

var validCommit = regexp.MustCompile(`^[0-9a-f]{40}$|^[0-9a-f]{64}$`)

// Excerpt is het stuk gesprek waarin een commit ontstond.
type Excerpt struct {
	Commit string    `json:"commit"`
	Time   time.Time `json:"time"`
	Turns  []Turn    `json:"turns"`
	// Shortened: het begin van het gesprek paste er niet bij.
	Shortened bool `json:"shortened"`
}

// Excerpts bewaart de uittreksels, per volledige hash een bestand in dir.
type Excerpts struct {
	dir string
	mu  sync.Mutex
}

// NewExcerpts maakt de opslag in dir.
func NewExcerpts(dir string) *Excerpts {
	return &Excerpts{dir: dir}
}

// Add bewaart het gesprek bij commit, geredigeerd en begrensd. Wat er al is of door de gebruiker gewist is, blijft zo.
func (e *Excerpts) Add(commit string, found Found) error {
	if !validCommit.MatchString(commit) || len(found.Turns) == 0 {
		return nil
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if _, err := os.Stat(e.path(commit)); err == nil || slices.Contains(e.deleted(), commit) {
		return nil
	}

	excerpt := Excerpt{Commit: commit, Time: found.Time.UTC()}
	for _, turn := range found.Turns {
		// Eerst redigeren, dan afkappen: een half token herkent niemand.
		excerpt.Turns = append(excerpt.Turns, Turn{Role: turn.Role, Text: textutil.Cut(Scrub(turn.Text), maxTurnText)})
	}

	content, err := json.Marshal(excerpt)
	// De vraag blijft staan; wat erna komt valt van voren af.
	for err == nil && len(content) > maxExcerptBytes && len(excerpt.Turns) > 2 {
		excerpt.Turns = slices.Delete(excerpt.Turns, 1, 2)
		excerpt.Shortened = true
		content, err = json.Marshal(excerpt)
	}
	if err != nil {
		return err
	}

	if err := writeFile(e.path(commit), content); err != nil {
		return err
	}
	// De tijd van het gesprek, zodat het opruimen het oudste gesprek wist en niet het oudste kopietje.
	if !excerpt.Time.IsZero() {
		if err := os.Chtimes(e.path(commit), excerpt.Time, excerpt.Time); err != nil {
			return err
		}
	}
	prune(e.dir, maxExcerpts, maxExcerptsBytes)

	return nil
}

// Get geeft het uittreksel van commit, of ErrNotFound.
func (e *Excerpts) Get(commit string) (Excerpt, error) {
	if !validCommit.MatchString(commit) {
		return Excerpt{}, ErrNotFound
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	var excerpt Excerpt
	err := readJSON(e.path(commit), &excerpt)

	return excerpt, err
}

// Count is hoeveel uittreksels er bewaard zijn.
func (e *Excerpts) Count() (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	files, err := list(e.dir)

	return len(files), err
}

// Delete wist het uittreksel van commit en onthoudt dat, zodat het niet opnieuw gekopieerd wordt.
func (e *Excerpts) Delete(commit string) error {
	if !validCommit.MatchString(commit) {
		return ErrNotFound
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	return e.remove(commit)
}

// DeleteAll wist alle uittreksels; ook die komen niet terug.
func (e *Excerpts) DeleteAll() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	files, err := list(e.dir)
	if err != nil {
		return err
	}

	var commits []string
	for _, file := range files {
		commits = append(commits, file.name[:len(file.name)-len(".json")])
	}

	return e.remove(commits...)
}

func (e *Excerpts) remove(commits ...string) error {
	if len(commits) == 0 {
		return nil
	}

	deleted := append(e.deleted(), commits...)
	if len(deleted) > maxDeleted {
		deleted = deleted[len(deleted)-maxDeleted:]
	}
	content, err := json.Marshal(deleted)
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(e.dir, deletedName), content); err != nil {
		return err
	}

	for _, commit := range commits {
		if err := os.Remove(e.path(commit)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	return nil
}

func (e *Excerpts) deleted() []string {
	var commits []string
	if err := readJSON(filepath.Join(e.dir, deletedName), &commits); err != nil {
		return nil
	}

	return commits
}

func (e *Excerpts) path(commit string) string {
	return filepath.Join(e.dir, commit+".json")
}
