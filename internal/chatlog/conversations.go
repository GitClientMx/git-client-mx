package chatlog

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/textutil"
)

// Grenzen van de bewaarde gesprekken. Wat erboven komt, valt weg: het oudste eerst.
const (
	maxConversations     = 200
	maxConversationBytes = 256 << 10
	maxTotalBytes        = 20 << 20
	maxEntryText         = 20_000
	maxTitle             = 120
	maxSnippet           = 160
)

// ErrNotFound betekent dat er geen bewaard gesprek met dat id is.
var ErrNotFound = errors.New("chatlog: not found")

var validID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// Entry is één regel van een bewaard gesprek.
type Entry struct {
	// Kind is "question", "answer", "command", "plan" of "note".
	Kind string `json:"kind"`
	Text string `json:"text"`
}

// Conversation is een bewaard gesprek.
type Conversation struct {
	ID string `json:"id"`
	// Repository is de map waarover het gesprek ging.
	Repository string    `json:"repository"`
	Title      string    `json:"title"`
	Created    time.Time `json:"created"`
	Updated    time.Time `json:"updated"`
	Entries    []Entry   `json:"entries"`
}

// Summary is een gesprek in de lijst. Snippet is het stuk waarin de zoekterm staat, of leeg zonder zoekterm.
type Summary struct {
	ID         string    `json:"id"`
	Repository string    `json:"repository"`
	Title      string    `json:"title"`
	Updated    time.Time `json:"updated"`
	Snippet    string    `json:"snippet"`
}

// Conversations bewaart de gesprekken, elk in een eigen bestand in dir.
type Conversations struct {
	dir string
	now func() time.Time

	mu sync.Mutex
}

// NewConversations maakt de opslag in dir; de map komt er bij het eerste gesprek.
func NewConversations(dir string) *Conversations {
	return &Conversations{dir: dir, now: time.Now}
}

// Append voegt regels aan gesprek id toe. Alleen met create ontstaat een gesprek: zo komt een antwoord op een gesprek dat
// de gebruiker intussen wiste, niet terug.
func (c *Conversations) Append(id, repository string, create bool, entries ...Entry) error {
	if !validID.MatchString(id) || len(entries) == 0 {
		return nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	conversation, err := c.read(id)
	switch {
	case errors.Is(err, ErrNotFound) && create:
		conversation = Conversation{ID: id, Repository: repository, Created: c.now().UTC()}
	case errors.Is(err, ErrNotFound):
		return nil
	case err != nil:
		return err
	}

	for _, entry := range entries {
		entry.Text = textutil.Cut(strings.TrimSpace(Scrub(entry.Text)), maxEntryText)
		if entry.Text == "" {
			continue
		}
		if conversation.Title == "" && entry.Kind == "question" {
			conversation.Title = textutil.Cut(strings.Join(strings.Fields(entry.Text), " "), maxTitle)
		}
		conversation.Entries = append(conversation.Entries, entry)
	}
	conversation.Updated = c.now().UTC()

	content, err := json.Marshal(conversation)
	for err == nil && len(content) > maxConversationBytes && len(conversation.Entries) > 1 {
		conversation.Entries = conversation.Entries[1:]
		content, err = json.Marshal(conversation)
	}
	if err != nil {
		return err
	}

	if err := writeFile(c.path(id), content); err != nil {
		return err
	}
	prune(c.dir, maxConversations, maxTotalBytes)

	return nil
}

// Search geeft de gesprekken waarin query voorkomt (hoofdletters tellen niet), de nieuwste eerst; zonder query alle.
func (c *Conversations) Search(query string) ([]Summary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	files, err := list(c.dir)
	if err != nil {
		return nil, err
	}

	needle := strings.ToLower(strings.TrimSpace(query))
	found := []Summary{}
	for _, file := range files {
		conversation, err := c.read(strings.TrimSuffix(file.name, ".json"))
		if err != nil {
			continue // Een kapot bestand hoort de rest niet te verbergen.
		}

		summary := Summary{ID: conversation.ID, Repository: conversation.Repository, Title: conversation.Title, Updated: conversation.Updated}
		if needle != "" {
			var matched bool
			summary.Snippet, matched = snippet(conversation, needle)
			if !matched {
				continue
			}
		}
		found = append(found, summary)
	}

	slices.SortStableFunc(found, func(a, b Summary) int { return cmp.Compare(b.Updated.UnixNano(), a.Updated.UnixNano()) })

	return found, nil
}

// Get geeft één gesprek.
func (c *Conversations) Get(id string) (Conversation, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.read(id)
}

// Delete wist één gesprek; een gesprek dat er niet is, is al gewist.
func (c *Conversations) Delete(id string) error {
	if !validID.MatchString(id) {
		return ErrNotFound
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if err := os.Remove(c.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// DeleteAll wist alle gesprekken.
func (c *Conversations) DeleteAll() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	return removeAll(c.dir)
}

func (c *Conversations) path(id string) string {
	return filepath.Join(c.dir, id+".json")
}

func (c *Conversations) read(id string) (Conversation, error) {
	if !validID.MatchString(id) {
		return Conversation{}, ErrNotFound
	}

	var conversation Conversation
	if err := readJSON(c.path(id), &conversation); err != nil {
		return Conversation{}, err
	}
	conversation.ID = id

	return conversation, nil
}

// snippet geeft de omgeving van needle in het gesprek.
func snippet(conversation Conversation, needle string) (string, bool) {
	for _, entry := range conversation.Entries {
		text := strings.Join(strings.Fields(entry.Text), " ")
		lower := strings.ToLower(text)
		at := strings.Index(lower, needle)
		if at < 0 {
			continue
		}

		// ToLower kan de lengte veranderen; dan klopt de plek niet en komt het begin.
		start := 0
		if len(lower) == len(text) {
			start = max(0, at-40)
		}

		return textutil.Cut(strings.ToValidUTF8(text[start:], ""), maxSnippet), true
	}

	return "", strings.Contains(strings.ToLower(conversation.Title), needle)
}
