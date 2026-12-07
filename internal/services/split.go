package services

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"git-client-mx/internal/git"
	"git-client-mx/internal/textutil"
)

// Een grote commit, of een hoop `wip`, opnieuw verdelen over logische commits: de refactor, dan de
// feature, dan de tests (roadmap 40). De gebruiker verdeelt de hunks van de commits vanaf een gekozen
// commit tot HEAD over nieuwe commits. De app bouwt die zonder de werkmap of de index aan te raken
// (zie git.TreeAfter) en zet de branch pas om als de boom van de laatste nieuwe commit gelijk is aan
// die van de oude kop: dat is de garantie dat er niets verloren ging.

const (
	// maxSplitCommits is in hoeveel commits een bereik hoogstens uiteen valt.
	maxSplitCommits = 20
	// maxSplitPreview is hoeveel regels van een hunk het plan als voorproefje meegeeft.
	maxSplitPreview = 6
	// maxSplitPreviewWidth is hoe lang een regel van het voorproefje hoogstens is.
	maxSplitPreviewWidth = 120
)

// SplitHunk is een blok wijzigingen dat in één commit gaat.
type SplitHunk struct {
	// Header is de kop van de hunk ("@@ -1,3 +1,4 @@"); hij hoort terug te komen in SplitUnit.
	Header  string `json:"header"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	// Preview zijn de eerste veranderde regels, elk met + of - ervoor.
	Preview string `json:"preview"`
}

// SplitFile is een bestand dat het bereik wijzigt.
type SplitFile struct {
	Path string `json:"path"`
	// OldPath is het pad voor een hernoeming; anders leeg.
	OldPath string `json:"oldPath"`
	// Change is hoe het bestand veranderde (added, modified, deleted, renamed, …).
	Change string `json:"change"`
	// Whole betekent dat het bestand als geheel in één commit gaat: nieuw, verwijderd, hernoemd,
	// binair, met een andere modus, of te groot om op te delen. Dan is Hunks leeg.
	Whole bool        `json:"whole"`
	Hunks []SplitHunk `json:"hunks"`
}

// SplitPlan is wat een gebruiker te verdelen heeft.
type SplitPlan struct {
	Branch string `json:"branch"`
	// Head is de kop van de branch; hij hoort terug te komen in SplitRequest.
	Head string `json:"head"`
	// Base is de commit waarop de nieuwe commits komen: de ouder van de oudste commit.
	Base string `json:"base"`
	// Commits zijn de commits die vervangen worden, de oudste eerst.
	Commits []RebaseCommit `json:"commits"`
	Files   []SplitFile    `json:"files"`
}

// SplitUnit wijst één hunk (of een heel bestand) aan een commit toe. Hunk is -1 voor een bestand als
// geheel (SplitFile.Whole).
type SplitUnit struct {
	Path string `json:"path"`
	Hunk int    `json:"hunk"`
	// Header is de kop van de hunk zoals de gebruiker hem zag; leeg bij een heel bestand.
	Header string `json:"header"`
}

// SplitCommit is één nieuwe commit: zijn bericht en wat erin gaat.
type SplitCommit struct {
	Message string      `json:"message"`
	Units   []SplitUnit `json:"units"`
}

// SplitRequest is de verdeling die de gebruiker koos.
type SplitRequest struct {
	// From is de oudste commit, zoals bij SplitPlan; Head de kop uit het plan.
	From string `json:"from"`
	Head string `json:"head"`
	// Commits zijn de nieuwe commits, de oudste eerst. Elke hunk en elk heel bestand van het plan
	// staat in er precies één.
	Commits []SplitCommit `json:"commits"`
	// AllowPushed betekent dat de gebruiker weet dat gepushte commits vervangen worden, en dat de
	// branch daarna geforceerd gepusht moet worden.
	AllowPushed bool `json:"allowPushed"`
}

// splitFile is een bestand uit het plan met zijn diff, voor het bouwen van patches.
type splitFile struct {
	info SplitFile
	diff git.FileDiff
}

// SplitPlan geeft de bestanden en hunks van de commits vanaf from tot HEAD, om over nieuwe commits
// te verdelen. from moet op de huidige branch staan, met een commit eronder, en er mag geen
// merge-commit tussen zitten.
func (s *OperationService) SplitPlan(ctx context.Context, root, from string) (SplitPlan, error) {
	if err := s.workspace.require(root); err != nil {
		return SplitPlan{}, err
	}

	head, err := s.currentBranch(ctx, root)
	if err != nil {
		return SplitPlan{}, err
	}
	rng, files, err := splitRange(ctx, s.workspace.git, root, from)
	if err != nil {
		return SplitPlan{}, err
	}

	plan := SplitPlan{Branch: head.Branch, Head: rng.Head, Base: rng.Base, Commits: make([]RebaseCommit, 0, len(rng.Commits))}
	for _, c := range rng.Commits {
		plan.Commits = append(plan.Commits, RebaseCommit{
			Hash:    c.Hash,
			Subject: c.Subject,
			Message: c.Message,
			Author:  c.AuthorName,
			Date:    c.AuthorTime,
			Pushed:  c.Pushed,
		})
	}
	for _, file := range files {
		plan.Files = append(plan.Files, file.info)
	}

	return plan, nil
}

// SplitContent is wat een voorstel voor een verdeling te lezen heeft (roadmap 105): het bereik vanaf
// een commit tot HEAD, met per bestand de vorm waarin het te verdelen is en zijn diff.
type SplitContent struct {
	Head    string
	Commits []git.RebaseCommit
	Files   []SplitContentFile
}

// SplitContentFile is een bestand van SplitContent. Diff is leeg voor een verwijderd bestand.
type SplitContentFile struct {
	File SplitFile
	Diff git.FileDiff
}

// ReadSplitContent leest het bereik zoals SplitPlan het ziet. Het is een functie en geen methode van de
// service, zodat het niet als binding naar de frontend gaat.
func ReadSplitContent(ctx context.Context, runner *git.Runner, root, from string) (SplitContent, error) {
	rng, files, err := splitRange(ctx, runner, root, from)
	if err != nil {
		return SplitContent{}, err
	}

	content := SplitContent{Head: rng.Head, Commits: rng.Commits, Files: make([]SplitContentFile, 0, len(files))}
	for _, file := range files {
		content.Files = append(content.Files, SplitContentFile{File: file.info, Diff: file.diff})
	}

	return content, nil
}

// splitRange geeft het bereik vanaf from en zijn bestanden, met de vorm waarin ze te verdelen zijn.
func splitRange(ctx context.Context, runner *git.Runner, root, from string) (git.RebaseRange, []splitFile, error) {
	rng, err := runner.RebaseRange(ctx, root, from, maxRebaseCommits)
	if err != nil {
		return git.RebaseRange{}, nil, rebaseError(err)
	}
	if rng.Base == "" {
		return git.RebaseRange{}, nil, &Error{Code: CodeUnsupported, Detail: "the first commit of a repository cannot be split"}
	}

	changed, err := runner.TreeFiles(ctx, root, rng.Base, rng.Head)
	if err != nil {
		return git.RebaseRange{}, nil, toError(err)
	}
	diffs, err := runner.TreeDiff(ctx, root, rng.Base, rng.Head, changed)
	if err != nil {
		return git.RebaseRange{}, nil, toError(err)
	}
	byPath := map[string]git.FileDiff{}
	for _, diff := range diffs {
		byPath[diff.NewPath] = diff
	}

	files := make([]splitFile, 0, len(changed))
	for _, file := range changed {
		diff, found := byPath[file.Path]
		files = append(files, newSplitFile(file, diff, found))
	}

	return rng, files, nil
}

// newSplitFile bepaalt of een bestand per hunk of als geheel te verdelen is.
func newSplitFile(file git.CommitFile, diff git.FileDiff, found bool) splitFile {
	info := SplitFile{Path: file.Path, OldPath: file.OrigPath, Change: string(file.Change), Hunks: []SplitHunk{}}

	whole := file.Change != git.ChangeModified || !found || diff.Binary || diff.TooLarge || diff.Submodule != nil || diff.LFS != nil ||
		len(diff.Hunks) == 0 || (diff.OldMode != "" && diff.NewMode != "" && diff.OldMode != diff.NewMode)
	if whole {
		info.Whole = true

		return splitFile{info: info, diff: diff}
	}

	for _, hunk := range diff.Hunks {
		info.Hunks = append(info.Hunks, splitHunk(hunk))
	}

	return splitFile{info: info, diff: diff}
}

func splitHunk(hunk git.Hunk) SplitHunk {
	result := SplitHunk{Header: hunk.Header}

	var preview []string
	for _, line := range hunk.Lines {
		var mark string
		switch line.Kind {
		case git.LineAdded:
			result.Added++
			mark = "+"
		case git.LineDeleted:
			result.Removed++
			mark = "-"
		case git.LineContext:
			continue
		}
		if len(preview) < maxSplitPreview {
			preview = append(preview, textutil.Clip(mark+literalLine(line.Content, -1), maxSplitPreviewWidth))
		}
	}
	result.Preview = strings.Join(preview, "\n")

	return result
}

// SplitCommits vervangt de commits van request.From tot HEAD door de commits van request.Commits. De
// werkmap en de index veranderen niet. Klopt het resultaat niet met de oude boom, dan verschuift de
// branch niet en is de fout CodeSplitMismatch. Is het gelukt, dan kan het geheel terug met Undo.
//
// De nieuwe commits krijgen de naam en het e-mailadres uit de config van de gebruiker en de tijd van
// nu, en geen hooks: ze zijn gemaakt met commit-tree. Is commit.gpgsign aan, dan zijn ze ondertekend.
func (s *OperationService) SplitCommits(ctx context.Context, root string, request SplitRequest) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if err := s.requireIdle(ctx, root); err != nil {
		return err
	}
	before, err := s.currentBranch(ctx, root)
	if err != nil {
		return err
	}

	rng, files, err := splitRange(ctx, s.workspace.git, root, request.From)
	if err != nil {
		return err
	}
	if rng.Head != request.Head || before.Commit != request.Head {
		return &Error{Code: CodeRebaseStale}
	}
	if !request.AllowPushed && containsPushed(rng.Commits) {
		return &Error{Code: CodePushedCommits}
	}

	groups, err := assignSplit(files, request)
	if err != nil {
		return err
	}

	runner := s.workspace.git
	baseTree, err := runner.TreeOf(ctx, root, rng.Base)
	if err != nil {
		return toError(err)
	}
	targetTree, err := runner.TreeOf(ctx, root, rng.Head)
	if err != nil {
		return toError(err)
	}
	if baseTree == "" || targetTree == "" {
		return toError(git.ErrInvalidRevision)
	}

	// Elke nieuwe boom is de basis met alle wijzigingen tot en met die commit: tegen de basis zijn
	// de regelnummers van de hunks kloppend, en de volgorde van de commits doet er niet toe.
	parent, tree := rng.Base, ""
	for k, commit := range request.Commits {
		patches, whole, err := splitParts(files, groups, k)
		if err != nil {
			return err
		}
		if tree, err = runner.TreeAfter(ctx, root, baseTree, targetTree, patches, whole); err != nil {
			return toError(err)
		}
		if parent, err = runner.CommitTree(ctx, root, tree, parent, strings.TrimSpace(commit.Message)+"\n"); err != nil {
			return toError(err)
		}
	}

	// De garantie: samen leveren de commits precies de oude boom op.
	if tree != targetTree {
		return &Error{Code: CodeSplitMismatch}
	}

	title := fmt.Sprintf("Split %d %s into %d", len(rng.Commits), textutil.Plural(len(rng.Commits), "commit", "commits"), len(request.Commits))
	if err := runner.MoveBranch(ctx, root, before.Branch, parent, before.Commit, "split: "+title); err != nil {
		return toError(err)
	}
	s.workspace.recordHeadChange(ctx, root, UndoSplit, title+" commits", before)

	return nil
}

func containsPushed(commits []git.RebaseCommit) bool {
	for _, c := range commits {
		if c.Pushed {
			return true
		}
	}

	return false
}

// assignSplit controleert request tegen het plan en geeft per eenheid (bestand en hunk) de index van
// de commit waarin het gaat. Elke eenheid moet precies één keer voorkomen, en elke commit heeft een
// bericht en iets om te committen.
func assignSplit(files []splitFile, request SplitRequest) (map[string]int, error) {
	if len(request.Commits) == 0 || len(request.Commits) > maxSplitCommits {
		return nil, invalidArgument("split into 1 to " + strconv.Itoa(maxSplitCommits) + " commits")
	}

	expected := map[string]string{}
	for _, file := range files {
		if file.info.Whole {
			expected[unitKey(file.info.Path, -1)] = ""

			continue
		}
		for i, hunk := range file.info.Hunks {
			expected[unitKey(file.info.Path, i)] = hunk.Header
		}
	}

	groups := map[string]int{}
	for k, commit := range request.Commits {
		message := strings.TrimSpace(commit.Message)
		switch {
		case message == "":
			return nil, invalidArgument("every commit needs a message")
		case len(message) > maxRebaseMessage:
			return nil, invalidArgument("a commit message is too long")
		case strings.ContainsRune(message, 0):
			return nil, invalidArgument("a commit message contains a NUL character")
		case len(commit.Units) == 0:
			return nil, invalidArgument("every commit needs at least one change")
		}

		for _, unit := range commit.Units {
			key := unitKey(unit.Path, unit.Hunk)
			header, known := expected[key]
			if !known || header != unit.Header {
				return nil, &Error{Code: CodeRebaseStale, Detail: unit.Path}
			}
			if _, twice := groups[key]; twice {
				return nil, invalidArgument("a change is in more than one commit: " + unit.Path)
			}
			groups[key] = k
		}
	}

	for key := range expected {
		if _, ok := groups[key]; !ok {
			path, _, _ := strings.Cut(key, "\x00")

			return nil, invalidArgument("a change is in no commit: " + path)
		}
	}

	return groups, nil
}

func unitKey(path string, hunk int) string {
	return path + "\x00" + strconv.Itoa(hunk)
}

// splitParts maakt wat nodig is voor de boom na commit k: de patches voor de hunks van de commits
// tot en met k, en de bestanden die als geheel in die commits gaan.
func splitParts(files []splitFile, groups map[string]int, k int) (patches [][]byte, whole []git.WholeFile, err error) {
	for _, file := range files {
		if file.info.Whole {
			if groups[unitKey(file.info.Path, -1)] <= k {
				whole = append(whole, git.WholeFile{Path: file.info.Path, OldPath: file.info.OldPath})
			}

			continue
		}

		var choices []git.LineSelection
		for i, hunk := range file.diff.Hunks {
			if groups[unitKey(file.info.Path, i)] > k {
				continue
			}
			var lines []int
			for j, line := range hunk.Lines {
				if line.Kind != git.LineContext {
					lines = append(lines, j)
				}
			}
			choices = append(choices, git.LineSelection{Hunk: i, Header: hunk.Header, Lines: lines})
		}
		if len(choices) == 0 {
			continue
		}

		patch, err := git.BuildPatch(file.diff, file.info.Path, choices, git.Forward)
		if err != nil {
			return nil, nil, toError(err)
		}
		patches = append(patches, patch)
	}

	return patches, whole, nil
}
