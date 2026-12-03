package mcp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
)

// Twee refs vergelijken (roadmap 28) en proefmergen (predict_merge, zoals `git merge-tree`), en de
// snapshots van ongecommit werk lezen (roadmap 30). Alles
// hier leest alleen: geen groep en geen bevestiging. Een snapshot terugzetten (restore_snapshot)
// schrijft bestanden in de werkmap en is dus een actie: alleen als de gebruiker de groep Snapshots
// aanzette, en na bevestiging in de app.

const (
	groupSnapshots = "snapshots"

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
					"the merge base, and the files that differ with their change kind, lines added and deleted per file (like git diff --stat; " +
					"none for binary files) and the total line counts. By default the files are what b " +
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
			run:    t.compareRefs,
			output: compareResult{},
		},
		{
			Tool: Tool{
				Name: "predict_merge",
				Description: "Would merging ref into another branch conflict? A trial merge in memory, like git merge-tree --write-tree: " +
					"up_to_date (into already holds everything of ref), fast_forward (into is behind ref), clean (both sides have new commits " +
					"and they merge without conflicts) or conflicts, with the files that would conflict. into and ref are branches, remote " +
					"branches, tags or (abbreviated) commit hashes; into defaults to HEAD, the branch open in the app. Use it to check an agent " +
					"branch against main, or two agent branches against each other, before anyone merges. Uncommitted work does not count. " +
					"Changes nothing: no working tree, index or branch is touched.",
				InputSchema: schema(map[string]any{
					"ref":  stringProperty("The branch, remote branch, tag or (abbreviated) commit hash that would be merged"),
					"into": stringProperty("The branch, remote branch, tag or commit it would be merged into (default HEAD)"),
				}, "ref"),
				ReadOnly: true,
			},
			run:    t.predictMerge,
			output: predictResult{},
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
					"limit":  map[string]any{"type": "integer", "description": "Snapshots to list, 1 to 100 (default 30)"},
					"offset": offsetProperty("snapshots"),
				}),
				ReadOnly: true,
			},
			run:    t.listSnapshots,
			output: snapshotsResult{},
		},
		tool{
			Tool: Tool{
				Name:        "get_snapshot",
				Description: "The files one snapshot from list_snapshots holds, with their change kind compared to the commit that was HEAD then. Changes nothing; it does not restore anything.",
				InputSchema: schema(map[string]any{"hash": stringProperty("The hash of the snapshot, from list_snapshots (at least 4 characters)")}, "hash"),
				ReadOnly:    true,
			},
			output: snapshotDetail{},
			run:    t.getSnapshot,
		},
		tool{
			Tool: Tool{
				Name: "restore_snapshot",
				Description: "Put the files of one snapshot from list_snapshots back in the working tree of the open repository, as they were then. " +
					"It never overwrites work that changed since: if a file differs from the snapshot, from its HEAD then and from the current HEAD, " +
					"it refuses and names those files. Otherwise it first saves the current state as a new snapshot, so the user can bring it back " +
					"with Undo. What was staged comes back unstaged. Only snapshots of the open worktree." + confirmNote2,
				InputSchema: schema(map[string]any{"hash": stringProperty("The hash of the snapshot, from list_snapshots (at least 4 characters)")}, "hash"),
			},
			group: groupSnapshots,
			run:   t.restoreSnapshot,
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
	// Lines zijn de regels erbij en eraf (compare_refs); nil bij een binair bestand en bij get_snapshot.
	Lines *services.LineCount `json:"lines,omitempty"`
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
		result.Files = append(result.Files, compareFile{Path: f.Path, OrigPath: f.OrigPath, Change: string(f.Change), Lines: f.Lines})
	}

	return result, nil
}

// --- predict_merge ---

type predictResult struct {
	Into compareSide `json:"into"`
	Ref  compareSide `json:"ref"`
	// Kind is up_to_date, fast_forward, clean of conflicts; Files zijn de botsende bestanden.
	Kind  string   `json:"kind"`
	Files []string `json:"files"`
}

func (t *Tools) predictMerge(ctx context.Context, c call) (any, error) {
	var in struct {
		Into string `json:"into"`
		Ref  string `json:"ref"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	into, ref := strings.TrimSpace(in.Into), strings.TrimSpace(in.Ref)
	if ref == "" {
		return nil, toolError("Give ref: the branch, tag or commit hash that would be merged.")
	}
	if into == "" {
		into = "HEAD"
	}

	// De service valideert de namen zelf, zoals bij compare_refs.
	trial, err := t.services.History.PredictMergeOf(ctx, c.root, into, ref)
	if err != nil {
		return nil, err
	}

	return predictResult{
		Into:  compareSide(trial.Into),
		Ref:   compareSide(trial.Ref),
		Kind:  string(trial.Outlook.Kind),
		Files: trial.Outlook.Files,
	}, nil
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

// snapshotsResult is wat list_snapshots teruggeeft.
type snapshotsResult struct {
	Snapshots  []services.Snapshot `json:"snapshots"`
	HasMore    bool                `json:"hasMore"`
	NextOffset int                 `json:"nextOffset,omitempty"`
}

func (t *Tools) listSnapshots(ctx context.Context, c call) (any, error) {
	var in struct {
		Limit  *int `json:"limit"`
		Offset int  `json:"offset"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if err := checkOffset(in.Offset); err != nil {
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

	page, next := window(list, in.Offset, limit)

	return snapshotsResult{Snapshots: page, HasMore: next != 0, NextOffset: next}, nil
}

// snapshotDetail is het antwoord van get_snapshot: de snapshot uit de lijst, met de bestanden die hij wijzigt.
type snapshotDetail struct {
	services.Snapshot
	// Files en FileCount hier zijn die van de commit: alle bestanden, niet de eerste twintig van de lijst. Ze gaan voor die van de snapshot.
	Files     []compareFile `json:"files"`
	FileCount int           `json:"fileCount"`
	MoreFiles int           `json:"moreFiles"`
}

func (t *Tools) getSnapshot(ctx context.Context, c call) (any, error) {
	var in struct {
		Hash string `json:"hash"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	snapshot, err := t.findSnapshot(ctx, c.root, in.Hash)
	if err != nil {
		return nil, err
	}

	// De snapshot is een commit met de HEAD van toen als ouder: zijn bestanden zijn wat hij daarop wijzigt.
	details, err := t.services.History.Commit(ctx, c.root, snapshot.Hash)
	if err != nil {
		return nil, err
	}

	shown := details.Files[:min(len(details.Files), maxSnapshotShownFiles)]
	result := snapshotDetail{
		Snapshot: snapshot, Files: make([]compareFile, 0, len(shown)), FileCount: len(details.Files), MoreFiles: len(details.Files) - len(shown),
	}
	for _, f := range shown {
		result.Files = append(result.Files, compareFile{Path: f.Path, OrigPath: f.OrigPath, Change: string(f.Change)})
	}

	return result, nil
}

// findSnapshot zoekt een snapshot op een (begin van een) hash. Alleen een hash uit de lijst: een
// andere commit is geen snapshot, en History.Commit leest elke commit.
func (t *Tools) findSnapshot(ctx context.Context, root, prefix string) (services.Snapshot, error) {
	hash := strings.ToLower(strings.TrimSpace(prefix))
	if len(hash) < 4 {
		return services.Snapshot{}, toolError("Give at least 4 characters of the hash; see list_snapshots.")
	}

	list, err := t.services.Snapshots.List(ctx, root)
	if err != nil {
		return services.Snapshot{}, err
	}

	var found []services.Snapshot
	for _, s := range list {
		if strings.HasPrefix(s.Hash, hash) {
			found = append(found, s)
		}
	}
	switch {
	case len(found) == 0:
		return services.Snapshot{}, toolError("There is no such snapshot; see list_snapshots.")
	case len(found) > 1:
		return services.Snapshot{}, toolError("That matches more than one snapshot; give more characters of the hash.")
	}

	return found[0], nil
}

func (t *Tools) restoreSnapshot(ctx context.Context, c call) (any, error) {
	var in struct {
		Hash string `json:"hash"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	snapshot, err := t.findSnapshot(ctx, c.root, in.Hash)
	if err != nil {
		return nil, err
	}
	// Een snapshot van een andere worktree zou bestanden van dáár in deze werkmap zetten.
	if !snapshot.Current {
		return nil, toolError("That snapshot belongs to another worktree; only snapshots of the open worktree can be restored.")
	}

	details := []string{
		fmt.Sprintf("Taken %s", snapshot.Time.Local().Format("2 Jan 2006 15:04")),
		fmt.Sprintf("%s changed in it", countFiles(snapshot.FileCount)),
	}
	details = append(details, listPaths(snapshot.Files)...)
	details = append(details, "Files that changed since are not overwritten. The current state is saved as a snapshot first, so Undo brings it back.")

	// Terug te halen met Undo, dus geen Danger.
	request := ConfirmRequest{Title: "Restore snapshot " + git.ShortHash(snapshot.Hash), Details: details}

	return t.act(ctx, c, groupSnapshots, "restore_snapshot", request, func() (any, error) {
		paths, err := t.services.Snapshots.Restore(ctx, c.root, snapshot.Hash)
		if err != nil {
			return nil, err
		}
		if len(paths) == 0 {
			return "Nothing to restore: the working tree already matches the snapshot.", nil
		}

		return fmt.Sprintf("Restored %s from the snapshot. list_undo shows how to bring the previous state back.", countFiles(len(paths))), nil
	})
}
