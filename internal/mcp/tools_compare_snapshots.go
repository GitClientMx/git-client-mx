package mcp

import (
	"context"
	"strings"
	"time"

	"git-client-mx/internal/services"
)

// Twee refs vergelijken (roadmap 28) en de snapshots van ongecommit werk lezen (roadmap 30). Alles
// hier leest alleen: geen groep en geen bevestiging. Een snapshot terugzetten (SnapshotService.Restore)
// is bewust geen tool: het schrijft bestanden in de werkmap en past dus bij een actiegroep met
// bevestiging, en die groep bestaat niet in settings.MCPActions. Dat is een besluit voor de gebruiker.

const (
	// defaultCompareCommits en maxCompareCommits: commits per kant bij compare_refs.
	defaultCompareCommits = 30
	maxCompareCommits     = 100
	// maxCompareFiles: bestanden die compare_refs noemt; de rest staat in moreFiles.
	maxCompareFiles = 200
	// defaultSnapshotList en maxSnapshotList: snapshots per aanroep van list_snapshots.
	defaultSnapshotList = 30
	maxSnapshotList     = 100
	// maxSnapshotShownFiles: bestanden die get_snapshot noemt.
	maxSnapshotShownFiles = 200
)

// compareSnapshotTools: compare_refs altijd (History is er altijd), de snapshots alleen met een
// SnapshotService.
func (t *Tools) compareSnapshotTools() []tool {
	list := []tool{
		{
			Tool: Tool{
				Name: "compare_refs",
				Description: "Compare two branches, tags or commits: how many commits each has that the other lacks (with the newest of them), " +
					"the merge base, and the files that differ with their change kind and the total line counts. By default the files are what b " +
					"brings in since the merge base, like a pull request shows them (mode merge_base); mode direct shows how the files of b differ " +
					"from those of a. Use get_commit on a listed commit for its diff. Big comparisons are cut off: hasMoreA, hasMoreB and moreFiles say so. Changes nothing.",
				InputSchema: schema(map[string]any{
					"a":     stringProperty("The base side: a branch, remote branch, tag or (abbreviated) commit hash"),
					"b":     stringProperty("The side that is compared with a: a branch, remote branch, tag or (abbreviated) commit hash"),
					"mode":  map[string]any{"type": "string", "enum": []string{"merge_base", "direct"}, "description": "merge_base (default): what b changed since it split from a; direct: the plain difference between a and b"},
					"limit": map[string]any{"type": "integer", "description": "Commits to list per side, 1 to 100 (default 30)"},
				}, "a", "b"),
				ReadOnly: true,
			},
			run: t.compareRefs,
		},
	}

	if t.services.Snapshots == nil {
		return list
	}

	return append(list,
		tool{
			Tool: Tool{
				Name: "list_snapshots",
				Description: "The safety net of Git Client MX: snapshots of uncommitted work (including untracked files) that the app took before " +
					"risky actions and every ten minutes, kept for seven days, newest first. Each has a hash, time, reason, worktree and branch, " +
					"the commit that was HEAD then, and its first files. Use it to find lost uncommitted work; only the user can bring it back, " +
					"with Restore in the app. Changes nothing.",
				InputSchema: schema(map[string]any{
					"limit": map[string]any{"type": "integer", "description": "Snapshots to list, 1 to 100 (default 30)"},
				}),
				ReadOnly: true,
			},
			run: t.listSnapshots,
		},
		tool{
			Tool: Tool{
				Name:        "get_snapshot",
				Description: "The files one snapshot from list_snapshots holds, with their change kind compared to the commit that was HEAD then. Changes nothing; it does not restore anything.",
				InputSchema: schema(map[string]any{"hash": stringProperty("The hash of the snapshot, from list_snapshots (at least 4 characters)")}, "hash"),
				ReadOnly:    true,
			},
			run: t.getSnapshot,
		},
	)
}

// --- compare_refs ---

type compareSide struct {
	Rev  string `json:"rev"`
	Hash string `json:"hash"`
}

type compareCommit struct {
	Hash    string    `json:"hash"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
	Subject string    `json:"subject"`
	Refs    []string  `json:"refs"`
}

type compareFile struct {
	Path     string `json:"path"`
	OrigPath string `json:"origPath,omitempty"`
	Change   string `json:"change"`
}

type compareResult struct {
	A         compareSide `json:"a"`
	B         compareSide `json:"b"`
	MergeBase string      `json:"mergeBase"`
	// Mode is wat er gebruikt is: zonder merge-base valt merge_base terug op direct.
	Mode string `json:"mode"`
	// OnlyA en OnlyB tellen de commits aan één kant; de lijsten zijn de nieuwste, hoogstens limit.
	OnlyA        int             `json:"onlyA"`
	OnlyB        int             `json:"onlyB"`
	OnlyACommits []compareCommit `json:"onlyACommits"`
	OnlyBCommits []compareCommit `json:"onlyBCommits"`
	HasMoreA     bool            `json:"hasMoreA"`
	HasMoreB     bool            `json:"hasMoreB"`
	Files        []compareFile   `json:"files"`
	MoreFiles    int             `json:"moreFiles"`
	Insertions   int             `json:"insertions"`
	Deletions    int             `json:"deletions"`
}

func (t *Tools) compareRefs(ctx context.Context, c call) (any, error) {
	var in struct {
		A     string `json:"a"`
		B     string `json:"b"`
		Mode  string `json:"mode"`
		Limit *int   `json:"limit"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	limit := defaultCompareCommits
	if in.Limit != nil {
		limit = *in.Limit
	}
	if limit < 1 || limit > maxCompareCommits {
		return nil, toolError("limit must be 1 to 100.")
	}

	var mode services.CompareMode
	switch in.Mode {
	case "", "merge_base":
		mode = services.CompareMergeBase
	case "direct":
		mode = services.CompareDirect
	default:
		return nil, toolError("mode must be merge_base or direct.")
	}

	a, b := strings.TrimSpace(in.A), strings.TrimSpace(in.B)
	if a == "" || b == "" {
		return nil, toolError("Give both a and b: a branch, tag or commit hash.")
	}

	// De service valideert de namen zelf: een optie of revisie-syntax als "main~3" is een onbekende ref.
	comparison, err := t.services.History.Compare(ctx, c.root, a, b, mode)
	if err != nil {
		return nil, err
	}

	result := compareResult{
		A:            compareSide(comparison.A),
		B:            compareSide(comparison.B),
		MergeBase:    comparison.MergeBase,
		Mode:         "merge_base",
		OnlyA:        comparison.OnlyA,
		OnlyB:        comparison.OnlyB,
		OnlyACommits: compareCommits(comparison.OnlyACommits, limit),
		OnlyBCommits: compareCommits(comparison.OnlyBCommits, limit),
		HasMoreA:     comparison.OnlyA > min(len(comparison.OnlyACommits.Entries), limit),
		HasMoreB:     comparison.OnlyB > min(len(comparison.OnlyBCommits.Entries), limit),
		Files:        make([]compareFile, 0, min(len(comparison.Files), maxCompareFiles)),
		MoreFiles:    comparison.MoreFiles,
		Insertions:   comparison.Insertions,
		Deletions:    comparison.Deletions,
	}
	if comparison.Mode == services.CompareDirect {
		result.Mode = "direct"
	}

	files := comparison.Files
	if len(files) > maxCompareFiles {
		result.MoreFiles += len(files) - maxCompareFiles
		files = files[:maxCompareFiles]
	}
	for _, f := range files {
		result.Files = append(result.Files, compareFile{Path: f.Path, OrigPath: f.OrigPath, Change: string(f.Change)})
	}

	return result, nil
}

func compareCommits(page services.LogPage, limit int) []compareCommit {
	entries := page.Entries[:min(len(page.Entries), limit)]
	commits := make([]compareCommit, 0, len(entries))
	for _, e := range entries {
		commits = append(commits, compareCommit{Hash: e.Hash, Author: e.AuthorName, Date: e.AuthorTime, Subject: e.Subject, Refs: refNames(e.Refs)})
	}

	return commits
}

// --- Snapshots ---

func (t *Tools) listSnapshots(ctx context.Context, c call) (any, error) {
	var in struct {
		Limit *int `json:"limit"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	limit := defaultSnapshotList
	if in.Limit != nil {
		limit = *in.Limit
	}
	if limit < 1 || limit > maxSnapshotList {
		return nil, toolError("limit must be 1 to 100.")
	}

	list, err := t.services.Snapshots.List(ctx, c.root)
	if err != nil {
		return nil, err
	}

	result := struct {
		Snapshots []services.Snapshot `json:"snapshots"`
		HasMore   bool                `json:"hasMore"`
	}{Snapshots: list[:min(len(list), limit)], HasMore: len(list) > limit}

	return result, nil
}

func (t *Tools) getSnapshot(ctx context.Context, c call) (any, error) {
	var in struct {
		Hash string `json:"hash"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	hash := strings.ToLower(strings.TrimSpace(in.Hash))
	if len(hash) < 4 {
		return nil, toolError("Give at least 4 characters of the hash; see list_snapshots.")
	}

	list, err := t.services.Snapshots.List(ctx, c.root)
	if err != nil {
		return nil, err
	}

	// Alleen een hash uit de lijst: History.Commit leest elke commit, ook die geen snapshot is.
	var found []services.Snapshot
	for _, s := range list {
		if strings.HasPrefix(s.Hash, hash) {
			found = append(found, s)
		}
	}
	switch {
	case len(found) == 0:
		return nil, toolError("There is no such snapshot; see list_snapshots.")
	case len(found) > 1:
		return nil, toolError("That matches more than one snapshot; give more characters of the hash.")
	}

	// De snapshot is een commit met de HEAD van toen als ouder: zijn bestanden zijn wat hij daarop wijzigt.
	details, err := t.services.History.Commit(ctx, c.root, found[0].Hash)
	if err != nil {
		return nil, err
	}

	shown := details.Files[:min(len(details.Files), maxSnapshotShownFiles)]
	result := struct {
		services.Snapshot
		// Files en FileCount hier zijn die van de commit: alle bestanden, niet de eerste twintig van de lijst.
		Files     []compareFile `json:"files"`
		FileCount int           `json:"fileCount"`
		MoreFiles int           `json:"moreFiles"`
	}{Snapshot: found[0], Files: make([]compareFile, 0, len(shown)), FileCount: len(details.Files), MoreFiles: len(details.Files) - len(shown)}
	for _, f := range shown {
		result.Files = append(result.Files, compareFile{Path: f.Path, OrigPath: f.OrigPath, Change: string(f.Change)})
	}

	return result, nil
}
