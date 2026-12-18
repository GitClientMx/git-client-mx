package mcp

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// Meer tools om te lezen: de worktrees van de agent-cockpit, stashes en blame. Ze veranderen niets
// aan de geschiedenis of de bestanden, dus geen groep en geen bevestiging.

const (
	// minStashHash: zo kort mag de hash van een stash hoogstens zijn.
	minStashHash = 4
	// maxBlameLines: zoveel regels geeft get_blame per keer; voor meer geef je een bereik.
	maxBlameLines = 2000
	// defaultReflog: zoveel regels geeft get_reflog als limit ontbreekt.
	defaultReflog = 50
)

// inspectTools zijn er alleen als de services erbij zijn meegegeven.
func (t *Tools) inspectTools() []tool {
	var list []tool

	if t.services.Worktrees != nil {
		list = append(list,
			tool{
				Tool: Tool{
					Name: "list_worktrees",
					Description: "The worktrees of the open repository, as in the agent cockpit of Git Client MX: per worktree its branch, " +
						"ahead/behind against the branch the app has open, the number of uncommitted files, the last activity, the files that would " +
						"conflict when it is merged, the other agent branches it would conflict with, the other worktrees that change the same files " +
						"right now (editing), and the status other agents reported with report_status. Use it to see what parallel agents are doing.",
					InputSchema: schema(nil),
					ReadOnly:    true,
				},
				run: t.listWorktrees,
			},
			tool{
				Tool: Tool{
					Name: "who_edits",
					Description: "Before you change files, ask which other worktrees already change them: with uncommitted work in their working " +
						"directory, or in commits on their branch that are not merged yet. Another agent (or the user) working in the same file means a " +
						"merge conflict later. It also names the boundaries the user set for agents, with the reason: files you must not change " +
						"without asking the user first. Pass the absolute path of your own worktree and the files you are about to change. " +
						"Changes nothing in the repository.",
					InputSchema: schema(map[string]any{
						"worktree": stringProperty("Absolute path of the worktree you work in: your working directory"),
						"paths": map[string]any{
							"type":        "array",
							"items":       map[string]any{"type": "string"},
							"minItems":    1,
							"maxItems":    services.MaxWhoEditsFiles,
							"description": "The files you are about to change: relative to the root of your worktree, or absolute paths in it",
						},
					}, "worktree", "paths"),
					ReadOnly: true,
				},
				// Zoals report_status: de agent zegt zelf in welke worktree hij zit, en die hoeft niet de
				// repository te zijn die in de app open staat.
				noRepository: true,
				run:          t.whoEdits,
			},
		)
	}

	if t.services.Stashes != nil {
		list = append(list,
			tool{
				Tool: Tool{
					Name:        "list_stashes",
					Description: "The stashes of the open repository, newest first: index, hash, branch, message, time and whether untracked files are in it.",
					InputSchema: schema(nil),
					ReadOnly:    true,
				},
				run: t.listStashes,
			},
			tool{
				Tool: Tool{
					Name:        "get_stash",
					Description: "One stash: the files it holds (without path), or the diff of one of those files (with path).",
					InputSchema: schema(map[string]any{
						"hash": stringProperty("The hash of the stash, from list_stashes (at least 4 characters)"),
						"path": stringProperty("A file in the stash, for its diff"),
					}, "hash"),
					ReadOnly: true,
				},
				run: t.getStash,
			},
		)
	}

	list = append(list, tool{
		Tool: Tool{
			Name: "get_reflog",
			Description: "Lost & found: where HEAD and the local branches stood during the last " + strconv.Itoa(services.ReflogDays) + " days, newest first: " +
				"ref, hash, time, action, message and commit subject. lost: true means the commit is on no branch or tag any more; only the reflog " +
				"still knows it, until git cleans it up. Use it to find work that seems gone after a reset, amend or rebase, also when that was " +
				"done in a terminal. To recover a commit, call create_branch with its hash as start_point. Changes nothing.",
			InputSchema: schema(map[string]any{
				"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": services.MaxReflogEntries, "description": fmt.Sprintf("Number of entries (default %d)", defaultReflog)},
				"offset":   offsetProperty("entries"),
				"lostOnly": map[string]any{"type": "boolean", "description": "Only entries whose commit is on no branch or tag any more"},
				"ref":      stringProperty("Only entries of this ref: HEAD, a local branch name, or \"worktree <name>\""),
			}),
			ReadOnly: true,
		},
		run:    t.getReflog,
		output: reflogResult{},
	})

	list = append(list, tool{
		Tool: Tool{
			Name: "get_blame",
			Description: "Who last changed each line of a file: the commits that occur in it, and per line the short hash, line number and text. " +
				"Of the working tree (default) or at a commit (rev). Lines that are not committed yet show as uncommitted. " +
				"Binary and very large files are refused; for a long file, give a line range. " +
				"Options: ignoreRevs: true skips the commits listed in the repository's own .git-blame-ignore-revs (for instance formatting-only commits), so their lines show the commit before; " +
				"the file cannot be chosen. moves follows lines that were moved or copied: \"file\" within the file (git blame -M), \"files\" also from other files changed in the same commit (-C). " +
				"Without these options git's own default applies; with only moves, ignoreRevs is false.",
			InputSchema: schema(map[string]any{
				"path":       stringProperty("Path of the file, relative to the repository root"),
				"rev":        stringProperty("A commit hash to look at instead of the working tree"),
				"from":       map[string]any{"type": "integer", "minimum": 1, "description": "First line to show (default 1)"},
				"to":         map[string]any{"type": "integer", "minimum": 1, "description": fmt.Sprintf("Last line to show (default: up to %d lines from from)", maxBlameLines)},
				"ignoreRevs": map[string]any{"type": "boolean", "description": "Skip the commits listed in .git-blame-ignore-revs, if the repository has that file"},
				"moves":      map[string]any{"type": "string", "enum": []string{"off", "file", "files"}, "description": "Follow moved or copied lines: off (default), file (within the file) or files (also from other files)"},
			}, "path"),
			ReadOnly: true,
		},
		run: t.getBlame,
	})

	return list
}

// reflogResult is wat get_reflog teruggeeft: Limited als er meer was dan de service teruggeeft of dan limit.
type reflogResult struct {
	Entries []services.ReflogEntry `json:"entries"`
	Limited bool                   `json:"limited"`
	// NextOffset is de offset voor de volgende pagina; ontbreekt als er geen volgt (ook als de service zelf al afkapte: Limited).
	NextOffset int `json:"nextOffset,omitempty"`
}

func (t *Tools) getReflog(ctx context.Context, c call) (any, error) {
	var in struct {
		Limit    int    `json:"limit"`
		LostOnly bool   `json:"lostOnly"`
		Ref      string `json:"ref"`
		Offset   int    `json:"offset"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	if err := checkOffset(in.Offset); err != nil {
		return nil, err
	}
	if in.Limit < 0 || in.Limit > services.MaxReflogEntries {
		return nil, toolError(fmt.Sprintf("limit must be between 1 and %d.", services.MaxReflogEntries))
	}
	if in.Limit == 0 {
		in.Limit = defaultReflog
	}

	reflog, err := t.services.History.Reflog(ctx, c.root)
	if err != nil {
		return nil, err
	}

	matching := make([]services.ReflogEntry, 0, len(reflog.Entries))
	for _, entry := range reflog.Entries {
		if (in.LostOnly && !entry.Lost) || (in.Ref != "" && entry.Ref != in.Ref) {
			continue
		}
		matching = append(matching, entry)
	}
	page, next := window(matching, in.Offset, in.Limit)

	return reflogResult{Entries: page, Limited: reflog.Limited || next != 0, NextOffset: next}, nil
}

func (t *Tools) listWorktrees(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	return t.services.Worktrees.List(ctx, c.root)
}

// whoEdits zegt per bestand wie het nog meer verandert, in gewone zinnen: de agent moet er meteen
// op kunnen handelen.
func (t *Tools) whoEdits(ctx context.Context, c call) (any, error) {
	var in struct {
		Worktree string   `json:"worktree"`
		Paths    []string `json:"paths"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	files, err := t.services.Worktrees.WhoEdits(ctx, in.Worktree, in.Paths)
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	busy, guarded := false, false
	for _, file := range files {
		if file.Boundary != nil {
			guarded = true
			fmt.Fprintf(&b, "%s is inside a boundary the user set for agents: %s\n", file.File, boundaryText(*file.Boundary))
		}
		if len(file.Editors) == 0 {
			fmt.Fprintf(&b, "%s: no other worktree changes it.\n", file.File)

			continue
		}

		busy = true
		fmt.Fprintf(&b, "%s is also changed in:\n", file.File)
		for _, editor := range file.Editors {
			fmt.Fprintf(&b, "- %s: %s\n", editorName(editor), editorDetails(editor))
		}
	}
	if guarded {
		b.WriteString("\nDo not change a file inside a boundary on your own: ask the user first, explain why you need to, " +
			"and wait for their answer. The app shows these files when the user merges your branch.\n")
	}
	if busy {
		b.WriteString("\nSomeone else is working in these files. Avoid them if you can; otherwise tell the user before you change them, " +
			"so the merge conflict does not come as a surprise.")
	}

	return strings.TrimRight(b.String(), "\n"), nil
}

// boundaryText is een grens in één regel: het patroon en de reden die de gebruiker gaf.
func boundaryText(boundary settings.AgentBoundary) string {
	if boundary.Reason == "" {
		return strconv.Quote(boundary.Pattern) + " (no reason given)"
	}

	return strconv.Quote(boundary.Pattern) + ", because: " + strconv.Quote(boundary.Reason)
}

// editorName is de naam van de worktree, met de branch erbij als die er is.
func editorName(editor services.FileEditor) string {
	if editor.Branch == "" {
		return editor.Name
	}

	return editor.Name + " (" + editor.Branch + ")"
}

// editorDetails zegt hoe die worktree het bestand verandert, en wat er in draait.
func editorDetails(editor services.FileEditor) string {
	var parts []string
	if editor.Uncommitted {
		parts = append(parts, "uncommitted changes")
	}
	if editor.Committed {
		parts = append(parts, "in commits that are not merged yet")
	}
	if editor.Running {
		parts = append(parts, "an agent is running there")
	}
	if editor.Status != nil {
		status := "it reported " + string(editor.Status.State)
		if editor.Status.Message != "" {
			status += ": " + strconv.Quote(editor.Status.Message)
		}
		parts = append(parts, status)
	}

	return strings.Join(parts, "; ")
}

func (t *Tools) listStashes(ctx context.Context, c call) (any, error) {
	if err := decode(c.args, &struct{}{}); err != nil {
		return nil, err
	}

	stashes, err := t.services.Stashes.List(ctx, c.root)
	if err != nil {
		return nil, err
	}
	if stashes == nil {
		stashes = []services.Stash{}
	}

	return stashes, nil
}

// findStash zoekt de stash met deze hash (of het begin ervan) in de lijst, zodat een hash die geen
// stash is nooit bij git terechtkomt.
func (t *Tools) findStash(ctx context.Context, root, hash string) (services.Stash, error) {
	hash = strings.ToLower(strings.TrimSpace(hash))
	if len(hash) < minStashHash {
		return services.Stash{}, toolError(fmt.Sprintf("Give at least %d characters of the stash hash; see list_stashes.", minStashHash))
	}

	stashes, err := t.services.Stashes.List(ctx, root)
	if err != nil {
		return services.Stash{}, err
	}

	var found []services.Stash
	for _, s := range stashes {
		if strings.HasPrefix(s.Hash, hash) {
			found = append(found, s)
		}
	}

	switch len(found) {
	case 0:
		return services.Stash{}, toolError("There is no stash with that hash; see list_stashes.")
	case 1:
		return found[0], nil
	default:
		return services.Stash{}, toolError("That hash matches more than one stash; give more characters.")
	}
}

type stashResult struct {
	Hash    string               `json:"hash"`
	Branch  string               `json:"branch,omitempty"`
	Message string               `json:"message"`
	Files   []services.StashFile `json:"files"`
}

func (t *Tools) getStash(ctx context.Context, c call) (any, error) {
	var in struct {
		Hash string `json:"hash"`
		Path string `json:"path"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}

	stash, err := t.findStash(ctx, c.root, in.Hash)
	if err != nil {
		return nil, err
	}

	files, err := t.services.Stashes.Files(ctx, c.root, stash.Hash)
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []services.StashFile{}
	}

	if in.Path == "" {
		return stashResult{Hash: stash.Hash, Branch: stash.Branch, Message: stash.Message, Files: files}, nil
	}

	index := slices.IndexFunc(files, func(f services.StashFile) bool { return f.Path == in.Path })
	if index < 0 {
		return nil, toolError("That stash does not hold " + in.Path + "; call get_stash without path for its files.")
	}

	diff, err := t.services.Stashes.Diff(ctx, c.root, stash.Hash, in.Path, files[index].OrigPath, files[index].Untracked, false)
	if err != nil {
		return nil, err
	}

	return unifiedDiff(diff, in.Path), nil
}

func (t *Tools) getBlame(ctx context.Context, c call) (any, error) {
	var in struct {
		Path string `json:"path"`
		Rev  string `json:"rev"`
		From int    `json:"from"`
		To   int    `json:"to"`
		// IgnoreRevs en Moves zijn de keuzes van Slimmere Blame. Het bestand met over te slaan
		// commits kiest de service zelf (alleen .git-blame-ignore-revs in de repository): de agent
		// geeft nooit een pad, zodat --ignore-revs-file geen bestand van buiten kan lezen.
		IgnoreRevs *bool  `json:"ignoreRevs"`
		Moves      string `json:"moves"`
	}
	if err := decode(c.args, &in); err != nil {
		return nil, err
	}
	switch in.Moves {
	case "", "off", "file", "files":
	default:
		return nil, toolError(`moves must be "off", "file" or "files".`)
	}
	if in.From < 0 || in.To < 0 || (in.To != 0 && in.To < max(in.From, 1)) {
		return nil, toolError("from and to are line numbers from 1, with to not before from.")
	}

	// Zonder keuzes blijft het gedrag van git zelf (ook blame.ignoreRevsFile uit de config).
	var blame services.Blame
	var err error
	if in.IgnoreRevs == nil && in.Moves == "" {
		blame, err = t.services.History.Blame(ctx, c.root, in.Path, in.Rev)
	} else {
		blame, err = t.services.History.BlameWith(ctx, c.root, in.Path, in.Rev, services.BlameOptions{
			IgnoreRevs: in.IgnoreRevs != nil && *in.IgnoreRevs,
			Moves:      services.BlameMoves(in.Moves),
		})
	}
	if err != nil {
		return nil, err
	}

	from := max(in.From, 1)
	to := in.To
	if to == 0 || to > from+maxBlameLines-1 {
		to = from + maxBlameLines - 1
	}

	var lines []services.BlameLine
	for _, line := range blame.Lines {
		if line.Line >= from && line.Line <= to {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil, toolError(fmt.Sprintf("%s has %d line(s); there is nothing in that range.", in.Path, len(blame.Lines)))
	}

	// Alleen de commits die in dit bereik voorkomen.
	used := map[string]bool{}
	for _, line := range lines {
		used[line.Commit] = true
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Blame of %s, lines %d-%d of %d.\n", blame.Path, lines[0].Line, lines[len(lines)-1].Line, len(blame.Lines))
	switch {
	case blame.IgnoredRevs:
		b.WriteString("Skipped the commits listed in " + services.IgnoreRevsFile + "; their lines show the commit before.\n")
	case in.IgnoreRevs != nil && *in.IgnoreRevs && !blame.IgnoreRevsFile:
		b.WriteString("Not skipped: the repository has no " + services.IgnoreRevsFile + ".\n")
	case in.IgnoreRevs != nil && *in.IgnoreRevs && blame.IgnoreRevsProblem != "":
		b.WriteString("Not skipped: " + blame.IgnoreRevsProblem + ".\n")
	}
	b.WriteString("\nCommits:\n")
	for _, commit := range blame.Commits {
		if used[commit.Hash] {
			fmt.Fprintf(&b, "%s %s <%s>, %s: %s\n", git.ShortHash(commit.Hash), commit.AuthorName, commit.AuthorEmail, commit.AuthorTime.Format("2006-01-02"), commit.Summary)
			// De vraag waarop een agent de commit schreef (record_intent), ingesprongen eronder, met wie het schreef: een agent,
			// niet de gebruiker of de app (#143).
			if commit.Intent != "" {
				fmt.Fprintf(&b, "  %s\n    %s\n", intentLabel, strings.ReplaceAll(commit.Intent, "\n", "\n    "))
			}
		}
	}
	if used[git.UncommittedHash] {
		b.WriteString("uncommitted: lines that are not committed yet\n")
	}

	b.WriteString("\nLines (hash, number, text):\n")
	for _, line := range lines {
		hash := git.ShortHash(line.Commit)
		if line.Commit == git.UncommittedHash {
			hash = "uncommit"
		}
		fmt.Fprintf(&b, "%-8s %5d  %s\n", hash, line.Line, line.Text)
	}
	if lines[len(lines)-1].Line < len(blame.Lines) {
		fmt.Fprintf(&b, "… %d more line(s); give from to continue.\n", len(blame.Lines)-lines[len(lines)-1].Line)
	}

	return b.String(), nil
}

// maxStatFiles: zoveel bestanden telt een diffstat; voor de rest staat alleen de naam.
const maxStatFiles = 200

type statFile struct {
	Path     string `json:"path"`
	OrigPath string `json:"origPath,omitempty"`
	Change   string `json:"change,omitempty"`
	Added    int    `json:"added"`
	Deleted  int    `json:"deleted"`
	// Note zegt waarom er geen regels geteld zijn: binary, too large of not counted.
	Note string `json:"note,omitempty"`
}

type statResult struct {
	Area    string     `json:"area"`
	Files   []statFile `json:"files"`
	Added   int        `json:"added"`
	Deleted int        `json:"deleted"`
	// Conflicted zijn bestanden met een merge-conflict; die staan niet in Files (zie get_conflict).
	Conflicted []string `json:"conflicted,omitempty"`
}

// countLines telt de toegevoegde en verwijderde regels van een diff.
func countLines(diff services.FileDiff) (added, deleted int) {
	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			switch line.Kind {
			case services.LineAdded:
				added++
			case services.LineDeleted:
				deleted++
			}
		}
	}

	return added, deleted
}

// diffStat telt per bestand de regels in dezelfde ruimte als get_diff met een pad: de werkmap, de
// index of een commit.
func (t *Tools) diffStat(ctx context.Context, root string, staged bool, commit string) (any, error) {
	var (
		result  statResult
		entries []statFile
		diffOf  func(f statFile) (services.FileDiff, error)
	)

	if commit != "" {
		details, err := t.services.History.Commit(ctx, root, commit)
		if err != nil {
			return nil, err
		}

		result.Area = "commit " + git.ShortHash(details.Hash)
		for _, f := range details.Files {
			entries = append(entries, statFile{Path: f.Path, OrigPath: f.OrigPath, Change: string(f.Change)})
		}
		diffOf = func(f statFile) (services.FileDiff, error) {
			return t.services.History.CommitDiff(ctx, root, details.Hash, f.Path, f.OrigPath, false)
		}
	} else {
		status, err := t.services.Changes.Status(ctx, root)
		if err != nil {
			return nil, err
		}

		result.Area = "unstaged"
		if staged {
			result.Area = "staged"
		}
		untracked := map[string]bool{}
		for _, f := range status.Files {
			switch {
			case f.Conflict != services.ConflictNone:
				result.Conflicted = append(result.Conflicted, f.Path)
			case staged && f.Staged != services.ChangeNone:
				entries = append(entries, statFile{Path: f.Path, OrigPath: f.OrigPath, Change: string(f.Staged)})
			case !staged && f.Unstaged != services.ChangeNone:
				entries = append(entries, statFile{Path: f.Path, Change: string(f.Unstaged)})
				untracked[f.Path] = f.Unstaged == services.ChangeUntracked
			}
		}
		diffOf = func(f statFile) (services.FileDiff, error) {
			area := services.AreaUnstaged
			switch {
			case staged:
				area = services.AreaStaged
			case untracked[f.Path]:
				area = services.AreaUntracked
			}

			return t.services.Changes.Diff(ctx, root, f.Path, f.OrigPath, area, false)
		}
	}

	result.Files = make([]statFile, 0, len(entries))
	for i, f := range entries {
		switch {
		case i >= maxStatFiles:
			f.Note = "not counted"
		default:
			diff, err := diffOf(f)
			if err != nil {
				return nil, err
			}

			switch {
			case diff.Binary:
				f.Note = "binary"
			case diff.TooLarge:
				f.Note = "too large"
			default:
				f.Added, f.Deleted = countLines(diff)
			}
		}

		result.Added += f.Added
		result.Deleted += f.Deleted
		result.Files = append(result.Files, f)
	}

	return result, nil
}
