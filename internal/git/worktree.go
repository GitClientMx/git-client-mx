package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrNoMergeBase betekent dat twee commits geen gemeenschappelijke voorouder hebben.
var ErrNoMergeBase = errors.New("git: no merge base")

// Worktree is een werkmap van een repository: de hoofdwerkmap of een gekoppelde (`git worktree add`).
type Worktree struct {
	// Path is het absolute pad, met de scheidingstekens van het systeem.
	Path string
	// Head is de commit van HEAD; leeg in een kale repository of op een branch zonder commits.
	Head string
	// Branch is de korte naam, zoals "main"; leeg als HEAD detached is.
	Branch   string
	Detached bool
	Bare     bool
	// Locked staat aan na `git worktree lock`. Claude Code doet dat zolang een agent erin werkt.
	Locked     bool
	LockReason string
	// Prunable betekent dat de map er niet meer is; `git worktree prune` ruimt de vermelding op.
	Prunable       bool
	PrunableReason string
}

// worktreeListAttempts is hoe vaak Worktrees `git worktree list` probeert als een werkmap
// onder het lezen veranderde (zie listRaced). Tussen de pogingen wacht het 20 ms, 40 ms, enzovoort.
const worktreeListAttempts = 5

// Worktrees geeft de werkmappen van de repository waar root in ligt; de hoofdwerkmap eerst.
func (r *Runner) Worktrees(ctx context.Context, root string) ([]Worktree, error) {
	for attempt := 1; ; attempt++ {
		out, err := r.Read(ctx, root, "worktree", "list", "--porcelain", "-z")
		if err == nil {
			return ParseWorktrees(out)
		}
		if attempt == worktreeListAttempts || !listRaced(err) {
			return nil, err
		}

		if err := r.wait(ctx, time.Duration(attempt)*20*time.Millisecond); err != nil {
			return nil, err
		}
	}
}

// listRaced zegt of `git worktree list` stopte omdat een werkmap veranderde terwijl git hem las. `git worktree add`
// schrijft de administratie in `worktrees/<id>` niet in één keer:
//
//   - Het zet tijdens het aanmaken een lock ("initializing") en haalt die daarna weg. List kijkt eerst of
//     `<id>/locked` bestaat en leest het daarna; valt het weghalen daartussen, dan stopt git met
//     "fatal: failed to read '…/locked'".
//   - `<id>/commondir` bestaat even voor het gevuld is; git stopt dan met "fatal: failed to read …/commondir: Success".
//
// Een paar milliseconden later lukt list gewoon. De merge-wachtrij maakt zulke werkmappen om te testen, terwijl de
// cockpit de lijst steeds opnieuw leest en Land er de werkmap van de agent in opzoekt.
func listRaced(err error) bool {
	var gitErr *Error
	if !errors.As(err, &gitErr) || gitErr.ExitCode != 128 || !strings.Contains(gitErr.Stderr, "failed to read ") {
		return false
	}

	return strings.Contains(gitErr.Stderr, "/locked'") || strings.Contains(gitErr.Stderr, "/commondir")
}

// ParseWorktrees leest `git worktree list --porcelain -z`: per werkmap regels als "worktree <pad>"
// en "branch refs/heads/main", elk afgesloten met NUL, en een lege regel na elke werkmap.
func ParseWorktrees(out []byte) ([]Worktree, error) {
	var list []Worktree
	var current *Worktree

	flush := func() {
		if current != nil {
			list = append(list, *current)
			current = nil
		}
	}

	for _, line := range strings.Split(string(out), "\x00") {
		if line == "" {
			flush()

			continue
		}

		key, value, _ := strings.Cut(line, " ")
		if key == "worktree" {
			flush()
			current = &Worktree{Path: filepath.FromSlash(value)}

			continue
		}
		if current == nil {
			return nil, fmt.Errorf("git worktree list: unexpected output near %q", line)
		}

		switch key {
		case "HEAD":
			// Een branch zonder commits heeft als HEAD alleen nullen.
			if strings.Trim(value, "0") != "" {
				current.Head = value
			}
		case "branch":
			current.Branch = strings.TrimPrefix(value, "refs/heads/")
		case "detached":
			current.Detached = true
		case "bare":
			current.Bare = true
		case "locked":
			current.Locked = true
			current.LockReason = value
		case "prunable":
			current.Prunable = true
			current.PrunableReason = value
		}
	}
	flush()

	return list, nil
}

// Divergence telt de commits die head heeft en base niet (ahead), en andersom (behind). Anders dan
// AheadBehind, dat HEAD met zijn upstream vergelijkt, gaat het hier om twee willekeurige commits.
func (r *Runner) Divergence(ctx context.Context, root, base, head string) (ahead, behind int, err error) {
	if !ValidHash(base) || !ValidHash(head) {
		return 0, 0, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "rev-list", "--left-right", "--count", "--end-of-options", base+"..."+head)
	if err != nil {
		return 0, 0, err
	}

	// "<links>\t<rechts>": links zijn de commits van base, rechts die van head.
	fields := strings.Fields(string(out))
	if len(fields) != 2 {
		return 0, 0, fmt.Errorf("git rev-list: unexpected output %q", strings.TrimSpace(string(out)))
	}
	if behind, err = strconv.Atoi(fields[0]); err != nil {
		return 0, 0, err
	}
	if ahead, err = strconv.Atoi(fields[1]); err != nil {
		return 0, 0, err
	}

	return ahead, behind, nil
}

// MergeBase geeft de beste gemeenschappelijke voorouder van a en b, of ErrNoMergeBase.
func (r *Runner) MergeBase(ctx context.Context, root, a, b string) (string, error) {
	if !ValidHash(a) || !ValidHash(b) {
		return "", ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "merge-base", "--end-of-options", a, b)
	if isExit(err, 1) {
		return "", ErrNoMergeBase
	}
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// RangeFiles geeft de bestanden die head veranderde sinds hij van base afsplitste: wat een merge
// van head in base zou binnenbrengen, net als `git diff base...head`.
func (r *Runner) RangeFiles(ctx context.Context, root, base, head string) ([]CommitFile, error) {
	from, err := r.MergeBase(ctx, root, base, head)
	if err != nil {
		return nil, err
	}

	return r.TreeFiles(ctx, root, from, head)
}

// DiffStat telt wat een branch veranderde: bestanden, en toegevoegde en verwijderde regels.
type DiffStat struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Deleted int `json:"deleted"`
}

// RangeStat telt wat head veranderde sinds het afsplitspunt met base, dezelfde bestanden als
// RangeFiles. Een binair bestand telt als bestand, zonder regels; een hernoeming als één bestand.
func (r *Runner) RangeStat(ctx context.Context, root, base, head string) (DiffStat, error) {
	from, err := r.MergeBase(ctx, root, base, head)
	if err != nil {
		return DiffStat{}, err
	}

	return r.TreeStat(ctx, root, from, head)
}

// RangeFileStats telt per bestand de regels die head veranderde sinds het afsplitspunt met base,
// dezelfde bestanden als RangeFiles, op hun (nieuwe) pad.
func (r *Runner) RangeFileStats(ctx context.Context, root, base, head string) (map[string]LineStat, error) {
	from, err := r.MergeBase(ctx, root, base, head)
	if err != nil {
		return nil, err
	}

	_, files, err := r.TreeFileStats(ctx, root, from, head)

	return files, err
}

// LineStat is wat één bestand aan regels erbij en eraf kreeg. Een binair bestand heeft geen
// regels: dan is Binary waar en zijn de getallen 0.
type LineStat struct {
	Added   int
	Deleted int
	Binary  bool
}

// parseNumstat telt de uitvoer van --numstat -z bij elkaar; zie parseNumstatFiles.
func parseNumstat(out []byte) (DiffStat, error) {
	stat, _, err := parseNumstatFiles(out)

	return stat, err
}

// parseNumstatFiles leest de uitvoer van --numstat -z: per bestand "toegevoegd<TAB>verwijderd<TAB>pad",
// of bij een hernoeming "toegevoegd<TAB>verwijderd<TAB>" met daarna het oude en het nieuwe pad. Een
// binair bestand heeft "-" in plaats van getallen.
// De telling per bestand staat op het (nieuwe) pad.
func parseNumstatFiles(out []byte) (DiffStat, map[string]LineStat, error) {
	var stat DiffStat
	files := map[string]LineStat{}

	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		if fields[i] == "" {
			continue
		}
		entry := fields[i]
		parts := strings.SplitN(entry, "\t", 3)
		if len(parts) != 3 {
			return DiffStat{}, nil, fmt.Errorf("git: unexpected numstat entry %q", entry)
		}
		path := parts[2]
		if path == "" {
			// Een hernoeming: daarna volgen het oude en het nieuwe pad.
			if i+2 >= len(fields) || fields[i+1] == "" || fields[i+2] == "" {
				return DiffStat{}, nil, fmt.Errorf("git: numstat rename without both paths: %q", entry)
			}
			path = fields[i+2]
			i += 2
		}
		stat.Files++
		if parts[0] == "-" {
			files[path] = LineStat{Binary: true}
			continue
		}

		added, errAdded := strconv.Atoi(parts[0])
		deleted, errDeleted := strconv.Atoi(parts[1])
		if errAdded != nil || errDeleted != nil {
			return DiffStat{}, nil, fmt.Errorf("git: unexpected numstat entry %q", entry)
		}
		stat.Added += added
		stat.Deleted += deleted
		files[path] = LineStat{Added: added, Deleted: deleted}
	}

	return stat, files, nil
}

// RangeDiff geeft de diff van één bestand tussen het afsplitspunt van head en base, en head.
func (r *Runner) RangeDiff(ctx context.Context, root, base, head, path, origPath string, opts DiffOptions) (FileDiff, error) {
	from, err := r.MergeBase(ctx, root, base, head)
	if err != nil {
		return FileDiff{}, err
	}

	args := append([]string{"diff-tree", "-p", "-r", "--no-commit-id"}, opts.args()...)
	args = append(args, "--end-of-options", from, head, "--", path)
	if origPath != "" {
		args = append(args, origPath)
	}

	return r.diffOne(ctx, root, args, false)
}

// MergeConflicts zegt welke bestanden conflicteren als a en b samengevoegd worden, zonder iets aan
// een werkmap of branch te veranderen. Een lege lijst betekent dat de merge schoon zou zijn.
//
// git merge-tree schrijft de tree van het resultaat wel als objecten in de repository; die ruimt
// git gc later op.
func (r *Runner) MergeConflicts(ctx context.Context, root, a, b string) ([]string, error) {
	if !ValidHash(a) || !ValidHash(b) {
		return nil, ErrInvalidRevision
	}

	_, files, err := r.mergeTree(ctx, root, a, b)

	return files, err
}

// mergeTree voegt a en b samen met `git merge-tree`, zonder werkmap. Zonder conflict is tree de
// tree van het resultaat en files leeg; met conflicten zijn files de bestanden die botsen.
func (r *Runner) mergeTree(ctx context.Context, root, a, b string, options ...string) (tree string, files []string, err error) {
	args := append([]string{"merge-tree", "--write-tree", "--name-only", "--no-messages", "-z"}, options...)
	out, err := r.Read(ctx, root, append(args, "--end-of-options", a, b)...)
	if err != nil && !isExit(err, 1) {
		return "", nil, err
	}

	// "<tree>\0" en bij conflicten daarna "<pad>\0" per bestand. Een bestand kan vaker voorkomen.
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	files = []string{}
	for _, path := range fields[1:] {
		if path != "" && (len(files) == 0 || files[len(files)-1] != path) {
			files = append(files, path)
		}
	}
	if err != nil && len(files) == 0 {
		return "", nil, fmt.Errorf("git merge-tree: conflict without files: %w", err)
	}
	if len(files) > 0 {
		return "", files, nil
	}

	return fields[0], files, nil
}

// AddsNothing zegt of het mergen van head in base geen enkel bestand zou veranderen: de merge slaagt
// zonder conflict en zijn tree is die van base. De commits van head kunnen dan best nog niet in base
// zitten, zoals wanneer dezelfde wijziging er langs een andere weg kwam.
func (r *Runner) AddsNothing(ctx context.Context, root, base, head string) (bool, error) {
	if !ValidHash(base) || !ValidHash(head) {
		return false, ErrInvalidRevision
	}

	tree, conflicts, err := r.mergeTree(ctx, root, base, head)
	if err != nil || len(conflicts) > 0 {
		return false, err
	}
	out, err := r.Read(ctx, root, "rev-parse", "--verify", "--end-of-options", base+"^{tree}")
	if err != nil {
		return false, err
	}

	return tree == strings.TrimSpace(string(out)), nil
}

// TrialMerge maakt de merge-commit die `git merge --no-ff head` op base zou maken, met message als
// bericht, zonder een werkmap of branch aan te raken: merge-tree maakt de tree, commit-tree de
// commit. Botst het, dan is commit leeg en zijn conflicts de bestanden.
//
// De commit hangt aan geen enkele branch; git gc ruimt hem op als niemand hem gebruikt.
func (r *Runner) TrialMerge(ctx context.Context, root, base, head, message string) (commit string, conflicts []string, err error) {
	if !ValidHash(base) || !ValidHash(head) {
		return "", nil, ErrInvalidRevision
	}

	tree, conflicts, err := r.mergeTree(ctx, root, base, head)
	if err != nil || len(conflicts) > 0 {
		return "", conflicts, err
	}
	if !ValidHash(tree) {
		return "", nil, fmt.Errorf("git merge-tree: unexpected output %q", tree)
	}

	out, err := r.Run(ctx, root, "commit-tree", "-p", base, "-p", head, "-m", message, tree)
	if err != nil {
		return "", nil, err
	}
	commit = strings.TrimSpace(string(out))
	if !ValidHash(commit) {
		return "", nil, fmt.Errorf("git commit-tree: unexpected output %q", commit)
	}

	return commit, nil, nil
}

// AddDetachedWorktree maakt een gekoppelde werkmap op path met commit uitgecheckt, zonder branch.
func (r *Runner) AddDetachedWorktree(ctx context.Context, root, path, commit string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("git worktree add: path must be absolute: %s", path)
	}

	_, err := r.Run(ctx, root, "worktree", "add", "--quiet", "--detach", "--", path, commit)

	return err
}

// AddDetachedWorktreeLF is AddDetachedWorktree voor een werkmap waarin Linux werkt, zoals een
// testcommando in WSL. De bestanden komen eruit zoals git op Linux ze uitcheckt: tekst met LF,
// wat core.autocrlf van de gebruiker ook zegt (anders breekt een shellscript op zijn CR), en alleen
// een eol=crlf uit .gitattributes geeft CRLF. Het pad naar de repository in het .git-bestand blijft
// absoluut, ook met worktree.useRelativePaths (git 2.48): een Windows-pad kan git in WSL niet
// volgen, zodat git daar nooit bij de echte repository en zijn worktrees uitkomt.
func (r *Runner) AddDetachedWorktreeLF(ctx context.Context, root, path, commit string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("git worktree add: path must be absolute: %s", path)
	}

	// Een git voor 2.48 kent worktree.useRelativePaths niet, en slaat hem over.
	_, err := r.Run(ctx, root, "-c", "core.autocrlf=false", "-c", "core.eol=lf", "-c", "worktree.useRelativePaths=false",
		"worktree", "add", "--quiet", "--detach", "--", path, commit)

	return err
}

// ResetDetachedWorktree zet de gekoppelde werkmap dir, die een eerdere proef achterliet, op commit: een
// blijvende proef-worktree (roadmap A3). Het geeft dezelfde werkmap als AddDetachedWorktree (of, met lf,
// AddDetachedWorktreeLF), behalve dat de bestanden in keep (namen, op elke diepte, zoals "node_modules") blijven
// staan: dat zijn de caches die de volgende ronde warm houdt.
//
// Tegen een test die slaagt op een overblijfsel: checkout --force en reset --hard zetten elk gevolgd bestand terug,
// en clean -ffdx haalt elk niet-gevolgd en elk genegeerd bestand weg, behalve keep. Daarna moet HEAD commit zijn en
// moet status schoon zijn; anders is het een fout, en maakt de aanroeper de map opnieuw. Verandert een bestand uit
// lockfiles tussen de vorige commit en commit, dan gaat ook keep weg (keptCaches is dan false): de caches passen
// niet meer bij wat de ronde installeert.
func (r *Runner) ResetDetachedWorktree(ctx context.Context, dir, commit string, lf bool, keep, lockfiles []string) (keptCaches bool, err error) {
	if !ValidHash(commit) {
		return false, ErrInvalidRevision
	}
	if !filepath.IsAbs(dir) {
		return false, fmt.Errorf("git checkout: path must be absolute: %s", dir)
	}

	keptCaches = true
	previous, err := r.Read(ctx, dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || !ValidHash(strings.TrimSpace(string(previous))) {
		keptCaches = false
	} else if changed, err := r.Read(ctx, dir, "diff", "--name-only", "-z", "--no-ext-diff", strings.TrimSpace(string(previous)), commit, "--"); err != nil || touchesAny(string(changed), lockfiles) {
		keptCaches = false
	}

	var prefix []string
	if lf {
		prefix = []string{"-c", "core.autocrlf=false", "-c", "core.eol=lf"}
	}
	git := func(args ...string) error {
		_, err := r.Run(ctx, dir, append(append([]string{}, prefix...), args...)...)

		return err
	}

	if err := git("checkout", "--quiet", "--force", "--detach", commit, "--"); err != nil {
		return false, err
	}
	if err := git("reset", "--quiet", "--hard", commit, "--"); err != nil {
		return false, err
	}
	clean := []string{"clean", "--quiet", "-ffdx"}
	if keptCaches {
		for _, name := range keep {
			clean = append(clean, "-e", name)
		}
	}
	if err := git(clean...); err != nil {
		return false, err
	}

	head, err := r.Read(ctx, dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(string(head)) != commit {
		return false, fmt.Errorf("git checkout: %s is on %s, not %s", dir, strings.TrimSpace(string(head)), commit)
	}
	status, err := r.Read(ctx, dir, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return false, err
	}
	if len(status) > 0 {
		return false, fmt.Errorf("git checkout: %s is not clean after the reset", dir)
	}

	return keptCaches, nil
}

// touchesAny zegt of een van de paden in names (door NUL gescheiden, zoals diff -z) een van de bestandsnamen in
// files is, op elke diepte.
func touchesAny(names string, files []string) bool {
	for _, path := range strings.Split(names, "\x00") {
		if path == "" {
			continue
		}
		base := path[strings.LastIndex(path, "/")+1:]
		for _, file := range files {
			if base == file {
				return true
			}
		}
	}

	return false
}

// ForceRemoveWorktree haalt een gekoppelde werkmap weg, ook met wijzigingen of niet-gevolgde
// bestanden erin: voor een werkmap die de app zelf maakte om te testen.
func (r *Runner) ForceRemoveWorktree(ctx context.Context, root, path string) error {
	_, err := r.Run(ctx, root, "worktree", "remove", "--force", "--", path)

	return err
}

// AddWorktree maakt een gekoppelde werkmap op path met een nieuwe branch op commit base.
func (r *Runner) AddWorktree(ctx context.Context, root, path, branch, base string) error {
	if !ValidHash(base) {
		return ErrInvalidRevision
	}
	if _, err := r.CheckBranchName(ctx, root, branch); err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("git worktree add: path must be absolute: %s", path)
	}

	_, err := r.Run(ctx, root, "worktree", "add", "--quiet", "-b", branch, "--", path, base)

	return err
}

// HasIgnored zegt of de werkmap op root bestanden heeft die git negeert (zoals .env of
// node_modules). `git worktree remove` gooit die zonder waarschuwing weg, en ze staan niet in
// Status.
func (r *Runner) HasIgnored(ctx context.Context, root string) (bool, error) {
	out, err := r.Read(ctx, root, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "--no-empty-directory", "-z")
	if err != nil {
		return false, err
	}

	return len(out) > 0, nil
}

// RemoveWorktree haalt een schone gekoppelde werkmap weg. Met wijzigingen of een lock weigert git.
func (r *Runner) RemoveWorktree(ctx context.Context, root, path string) error {
	_, err := r.Run(ctx, root, "worktree", "remove", "--", path)

	return err
}

// LockWorktree zet een lock op de gekoppelde werkmap op path, met reason als uitleg. Zolang die
// lock er is, weigert git remove, move en prune. Heeft de werkmap al een lock, dan weigert git.
func (r *Runner) LockWorktree(ctx context.Context, root, path, reason string) error {
	_, err := r.Run(ctx, root, "worktree", "lock", "--reason", reason, "--", path)

	return err
}

// UnlockWorktree haalt de lock van de gekoppelde werkmap op path weg.
func (r *Runner) UnlockWorktree(ctx context.Context, root, path string) error {
	_, err := r.Run(ctx, root, "worktree", "unlock", "--", path)

	return err
}

// PruneWorktrees ruimt de vermeldingen op van werkmappen waarvan de map weg is.
func (r *Runner) PruneWorktrees(ctx context.Context, root string) error {
	_, err := r.Run(ctx, root, "worktree", "prune")

	return err
}

// ExcludeLocally zet pattern in .git/info/exclude, als die regel er nog niet staat. Dat bestand is
// lokaal en gaat niet mee in commits, anders dan .gitignore. Staat het patroon al in .gitignore,
// dan kan de regel geen kwaad. (git check-ignore kan hier niet: dat weigert met
// GIT_LITERAL_PATHSPECS, en die zet de runner altijd.)
func (r *Runner) ExcludeLocally(ctx context.Context, root, pattern string) error {
	_, commonDir, err := r.GitDirs(ctx, root)
	if err != nil {
		return err
	}

	info := filepath.Join(commonDir, "info")
	if err := os.MkdirAll(info, 0o755); err != nil {
		return err
	}

	path := filepath.Join(info, "exclude")
	existing, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, line := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(line) == pattern {
			return nil
		}
	}

	line := pattern + "\n"
	if len(existing) > 0 && !strings.HasSuffix(string(existing), "\n") {
		line = "\n" + line
	}

	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(line); err != nil {
		file.Close() //nolint:errcheck,gosec // De schrijffout is de fout die telt.

		return err
	}

	return file.Close()
}
