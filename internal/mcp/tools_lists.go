package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"git-client-mx/internal/services"
	"git-client-mx/internal/textutil"
)

// Kleine lijsten om te lezen: remotes, submodules, tags en de stand van de merge-wachtrij. Ze veranderen niets, dus geen groep en geen
// bevestiging. Adressen van remotes en submodules zijn al zonder wachtwoord of token (de services weigeren en verwijderen die).

const (
	// defaultTags en maxTags: tags per aanroep van list_tags.
	defaultTags = 50
	maxTags     = 500
)

// RemoteLister geeft de remotes; services.RemoteService doet dat.
type RemoteLister interface {
	List(ctx context.Context, root string) ([]services.Remote, error)
}

// SubmoduleLister geeft de submodules; services.SubmoduleService doet dat.
type SubmoduleLister interface {
	List(ctx context.Context, root string) ([]services.Submodule, error)
}

// QueueLister geeft de merge-wachtrij van een repository; services.MergeQueue doet dat.
type QueueLister interface {
	List(ctx context.Context, root string) (services.MergeQueueList, error)
}

// listTools zijn er alleen als de services erbij zijn meegegeven; list_tags gebruikt Branches.
func (t *Tools) listTools() []tool {
	list := []tool{
		{
			Tool: Tool{
				Name: "list_tags",
				Description: "The tags of the open repository, newest first (higher version first on the same date): name, the commit it points to, a subject (the tag message of an annotated tag, " +
					"otherwise the subject of the commit), its time (of the tag, or of the commit for a lightweight tag), whether it is annotated " +
					"and whether it is signed (not checked). Use prefix to find, for instance, release tags (\"v1.\"). list_branches only gives their names.",
				InputSchema: schema(map[string]any{
					"prefix": stringProperty("Only tags whose name starts with this text"),
					"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": maxTags, "description": fmt.Sprintf("Number of tags (default %d)", defaultTags)},
					"offset": offsetProperty("tags"),
				}),
				ReadOnly: true,
			},
			run:    t.listTags,
			output: tagsResult{},
		},
	}

	if t.services.Remotes != nil {
		list = append(list, tool{
			Tool: Tool{
				Name: "list_remotes",
				Description: "The remotes of the open repository with their addresses: name, the URL to fetch from and, when it differs, the URL to push to. " +
					"Addresses never contain a password or token. After a fork there is an upstream next to origin.",
				InputSchema: schema(nil),
				ReadOnly:    true,
			},
			run: t.listRemotes,
		})
	}

	if t.services.Submodules != nil {
		list = append(list, tool{
			Tool: Tool{
				Name: "list_submodules",
				Description: "The submodules of the open repository, also nested ones: path, URL, branch, the commit the repository records and the one that is " +
					"checked out, and the state (uninitialized, clean, different, modified, conflict, missing). Changes nothing: it does not update or initialize them.",
				InputSchema: schema(nil),
				ReadOnly:    true,
			},
			run: t.listSubmodules,
		})
	}

	if t.services.MergeQueue != nil {
		list = append(list, tool{
			Tool: Tool{
				Name: "get_merge_queue",
				Description: "The merge queue of Git Client MX for the open repository: the base branch, whether there is a test command, and per agent branch its " +
					"position, state (waiting, testing, ready, conflict, failed), conflicting files, whether the tests passed, the review state, how many " +
					"smells it has and how many rounds it took. Without test output or review text: for what failed on your own branch, call " +
					"get_queue_feedback. Use it to see what is ahead of you. Changes nothing.",
				InputSchema: schema(nil),
				ReadOnly:    true,
			},
			run:    t.getMergeQueue,
			output: mergeQueueResult{},
		})
	}

	return list
}

// tagResult is een tag zoals list_tags hem geeft.
type tagResult struct {
	Name      string    `json:"name"`
	Commit    string    `json:"commit"`
	Subject   string    `json:"subject"`
	Time      time.Time `json:"time"`
	Annotated bool      `json:"annotated"`
	Signed    string    `json:"signed,omitempty"`
}

type tagsResult struct {
	Tags    []tagResult `json:"tags"`
	HasMore bool        `json:"hasMore"`
	// NextOffset is de offset voor de volgende pagina; ontbreekt als er geen volgt.
	NextOffset int `json:"nextOffset,omitempty"`
}

func (t *Tools) listTags(ctx context.Context, c call) (any, error) {
	var in struct {
		Prefix string `json:"prefix"`
		Limit  int    `json:"limit"`
		Offset int    `json:"offset"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if in.Limit < 0 || in.Limit > maxTags {
		return nil, toolError(fmt.Sprintf("limit must be between 1 and %d.", maxTags))
	}
	if in.Limit == 0 {
		in.Limit = defaultTags
	}
	if err := checkOffset(in.Offset); err != nil {
		return nil, err
	}

	branches, err := t.services.Branches.List(ctx, c.root)
	if err != nil {
		return nil, err
	}

	// De service geeft ze al de nieuwste eerst (datum van het tag-object, bij gelijke datum de hoogste versie): niet opnieuw sorteren.
	matching := make([]tagResult, 0, len(branches.Tags))
	for _, tag := range branches.Tags {
		if strings.HasPrefix(tag.Name, in.Prefix) {
			matching = append(matching, tagResult{
				Name: tag.Name, Commit: tag.Commit, Subject: tag.Subject, Time: tag.CommitTime, Annotated: tag.Annotated, Signed: tag.Signed,
			})
		}
	}
	page, next := window(matching, in.Offset, in.Limit)

	return tagsResult{Tags: page, HasMore: next != 0, NextOffset: next}, nil
}

func (t *Tools) listRemotes(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	remotes, err := t.services.Remotes.List(ctx, c.root)
	if err != nil {
		return nil, err
	}
	if remotes == nil {
		remotes = []services.Remote{}
	}

	return remotes, nil
}

func (t *Tools) listSubmodules(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	submodules, err := t.services.Submodules.List(ctx, c.root)
	if err != nil {
		return nil, err
	}

	// De volledige paden (Root) op de schijf van de gebruiker horen niet in het antwoord: de agent werkt met Path.
	type submoduleResult struct {
		Name      string                  `json:"name"`
		Path      string                  `json:"path"`
		Parent    string                  `json:"parent,omitempty"`
		URL       string                  `json:"url"`
		Branch    string                  `json:"branch,omitempty"`
		Recorded  string                  `json:"recorded"`
		Current   string                  `json:"current"`
		State     services.SubmoduleState `json:"state"`
		Modified  bool                    `json:"modified"`
		Untracked bool                    `json:"untracked"`
		Nested    bool                    `json:"nested"`
		Unsafe    string                  `json:"unsafeUrl,omitempty"`
	}

	result := make([]submoduleResult, 0, len(submodules))
	for _, s := range submodules {
		result = append(result, submoduleResult{
			Name: s.Name, Path: s.Path, Parent: s.Parent, URL: s.URL, Branch: s.Branch, Recorded: s.Recorded, Current: s.Current,
			State: s.State, Modified: s.Modified, Untracked: s.Untracked, Nested: s.Nested, Unsafe: s.UnsafeURL,
		})
	}

	return result, nil
}

// queueItemResult is een item van de wachtrij zonder wat privé of groot is: geen testuitvoer, geen reviewtekst, geen pad op de schijf.
type queueItemResult struct {
	Position    int                  `json:"position"`
	Branch      string               `json:"branch"`
	Name        string               `json:"name"`
	State       services.QueueState  `json:"state"`
	Conflicts   []string             `json:"conflicts"`
	TestsPassed *bool                `json:"testsPassed"`
	ReviewState services.ReviewState `json:"reviewState,omitempty"`
	Smells      int                  `json:"smells"`
	Rounds      int                  `json:"rounds"`
	QueuedAt    time.Time            `json:"queuedAt"`
	Error       string               `json:"error,omitempty"`
}

type mergeQueueResult struct {
	Base           string            `json:"base"`
	HasTestCommand bool              `json:"hasTestCommand"`
	Items          []queueItemResult `json:"items"`
}

func (t *Tools) getMergeQueue(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	queue, err := t.services.MergeQueue.List(ctx, c.root)
	if err != nil {
		return nil, err
	}

	result := mergeQueueResult{Base: queue.Base, HasTestCommand: queue.TestCommand != "", Items: []queueItemResult{}}
	for i, item := range queue.Items {
		shown := queueItemResult{
			Position: i + 1, Branch: item.Branch, Name: item.Name, State: item.State, Conflicts: item.Conflicts,
			ReviewState: item.ReviewState, Smells: len(item.Smells), Rounds: item.Rounds, QueuedAt: item.QueuedAt, Error: textutil.Cut(item.Error, 300),
		}
		if shown.Conflicts == nil {
			shown.Conflicts = []string{}
		}
		if item.Test != nil {
			passed := item.Test.Passed
			shown.TestsPassed = &passed
		}
		result.Items = append(result.Items, shown)
	}

	return result, nil
}
