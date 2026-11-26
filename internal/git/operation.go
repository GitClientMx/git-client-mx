package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// OperationKind is een bewerking die halverwege kan stoppen voor conflicten.
type OperationKind string

// De bewerkingen. OperationApply is `git am`; die kan de app alleen herkennen. OperationBisect
// stopt niet voor conflicten, maar loopt net zo goed tot je hem afrondt (zie bisect.go).
const (
	OperationNone       OperationKind = ""
	OperationMerge      OperationKind = "merge"
	OperationRebase     OperationKind = "rebase"
	OperationCherryPick OperationKind = "cherry-pick"
	OperationRevert     OperationKind = "revert"
	OperationApply      OperationKind = "am"
	OperationBisect     OperationKind = "bisect"
)

// ErrNoOperation betekent dat er geen merge, rebase, cherry-pick of revert bezig is.
var ErrNoOperation = errors.New("git: no operation in progress")

// ErrOperationUnsupported betekent dat de app deze bewerking niet kan voortzetten (zoals `git am`).
var ErrOperationUnsupported = errors.New("git: operation not supported")

// Operation is de bewerking die bezig is, gelezen uit de bestanden die git er in de .git-map voor
// bijhoudt.
type Operation struct {
	Kind OperationKind
	// HeadName is bij een rebase de branch die opnieuw wordt opgebouwd, zonder "refs/heads/"; leeg
	// als HEAD los stond. Bij een bisect de branch waar Stop naar teruggaat.
	HeadName string
	// Onto is bij een rebase de commit waarop wordt opgebouwd.
	Onto string
	// OrigHead is bij een rebase de tip van de branch zoals die was voordat de rebase begon; leeg als git dat
	// niet bijhoudt. Samen met Onto geeft hij het afsplitspunt van wat opnieuw wordt opgebouwd.
	OrigHead string
	// Incoming is de commit die binnenkomt: MERGE_HEAD, CHERRY_PICK_HEAD, REVERT_HEAD, of bij een
	// rebase de commit die nu wordt toegepast. Bij een bisect de commit die getest wordt, zodra
	// HEAD daarvoor los staat. Leeg als git dat niet bijhoudt.
	Incoming string
	// Step en Total zijn bij een rebase de stap waarbij hij stopte, en het aantal stappen.
	Step, Total int
	// Message is het voorgestelde commitbericht (MERGE_MSG), zonder commentaarregels.
	Message string
	// Interactive betekent een rebase met een todo-lijst (`rebase -i`).
	Interactive bool
	// Edit betekent dat een interactieve rebase stopte bij een `edit`: de commit is toegepast en
	// kan aangepast worden voordat de rebase verder gaat.
	Edit bool
}

// Operation leest welke bewerking er bezig is. Zonder bewerking is Kind OperationNone.
func (r *Runner) Operation(ctx context.Context, root string) (Operation, error) {
	gitDir, _, err := r.GitDirs(ctx, root)
	if err != nil {
		return Operation{}, err
	}

	return ReadOperation(gitDir), nil
}

// ReadOperation leest de bewerking uit gitDir. Een rebase gaat voor: tijdens een rebase kan git
// ook MERGE_MSG of CHERRY_PICK_HEAD achterlaten. Een bisect komt als laatste: tijdens een bisect
// kan iemand een commit cherry-picken, en dat conflict moet eerst af.
func ReadOperation(gitDir string) Operation {
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(gitDir, name))
		if err != nil {
			return ""
		}

		return strings.TrimSpace(string(data))
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(gitDir, name))

		return err == nil
	}

	switch {
	case exists("rebase-merge"):
		return Operation{
			Kind:        OperationRebase,
			HeadName:    headName(read("rebase-merge/head-name")),
			Onto:        read("rebase-merge/onto"),
			OrigHead:    firstLineOf(read("rebase-merge/orig-head")),
			Incoming:    firstLineOf(read("REBASE_HEAD")),
			Step:        number(read("rebase-merge/msgnum")),
			Total:       number(read("rebase-merge/end")),
			Interactive: exists("rebase-merge/interactive"),
			// git schrijft "amend" alleen als een edit-stap zonder conflict stopte.
			Edit: exists("rebase-merge/amend"),
		}
	case exists("rebase-apply/applying"):
		return Operation{Kind: OperationApply, Step: number(read("rebase-apply/next")), Total: number(read("rebase-apply/last"))}
	case exists("rebase-apply"):
		return Operation{
			Kind:     OperationRebase,
			HeadName: headName(read("rebase-apply/head-name")),
			Onto:     read("rebase-apply/onto"),
			OrigHead: firstLineOf(read("rebase-apply/orig-head")),
			Incoming: firstLineOf(read("REBASE_HEAD")),
			Step:     number(read("rebase-apply/next")),
			Total:    number(read("rebase-apply/last")),
		}
	case exists("CHERRY_PICK_HEAD"):
		return Operation{Kind: OperationCherryPick, Incoming: read("CHERRY_PICK_HEAD"), Message: cleanMessage(read("MERGE_MSG"))}
	case exists("REVERT_HEAD"):
		return Operation{Kind: OperationRevert, Incoming: read("REVERT_HEAD"), Message: cleanMessage(read("MERGE_MSG"))}
	case exists("MERGE_HEAD"):
		// Een octopus-merge heeft meerdere regels; de eerste is genoeg om te tonen.
		return Operation{Kind: OperationMerge, Incoming: firstLineOf(read("MERGE_HEAD")), Message: cleanMessage(read("MERGE_MSG"))}
	case exists("BISECT_START"):
		op := Operation{Kind: OperationBisect, HeadName: BisectBranch(read("BISECT_START"))}
		// Een losse HEAD staat als hash in het bestand; een branch als "ref: refs/heads/…".
		if head := read("HEAD"); ValidHash(head) {
			op.Incoming = head
		}
		if exists("BISECT_HEAD") {
			op.Incoming = read("BISECT_HEAD")
		}

		return op
	default:
		return Operation{}
	}
}

// ContinueOperation zet de bewerking voort na het oplossen van de conflicten. De commitberichten
// blijven zoals git ze voorstelt: GIT_EDITOR doet niets.
func (r *Runner) ContinueOperation(ctx context.Context, root string, kind OperationKind) error {
	return r.operationCommand(ctx, root, kind, "--continue")
}

// AbortOperation breekt de bewerking af en zet alles terug zoals het ervoor was.
func (r *Runner) AbortOperation(ctx context.Context, root string, kind OperationKind) error {
	return r.operationCommand(ctx, root, kind, "--abort")
}

// SkipOperation slaat de commit over waarbij de bewerking stopte. Een merge kent dat niet.
func (r *Runner) SkipOperation(ctx context.Context, root string, kind OperationKind) error {
	if kind == OperationMerge {
		return ErrOperationUnsupported
	}

	return r.operationCommand(ctx, root, kind, "--skip")
}

func (r *Runner) operationCommand(ctx context.Context, root string, kind OperationKind, option string) error {
	switch kind {
	case OperationMerge, OperationRebase, OperationCherryPick, OperationRevert:
		_, err := r.Run(ctx, root, string(kind), option)

		return err
	case OperationNone:
		return ErrNoOperation
	default:
		return ErrOperationUnsupported
	}
}

// RefNameFor geeft een leesbare naam voor commit: een lokale branch, anders een remote branch,
// anders een tag die erop staat. Zonder naam is het resultaat leeg.
func (r *Runner) RefNameFor(ctx context.Context, root, commit string) (string, error) {
	if !ValidHash(commit) {
		return "", nil
	}

	out, err := r.Read(ctx, root, "for-each-ref", "--points-at="+commit, "--format=%(refname)", "refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return "", err
	}

	best, bestRank := "", 4
	for _, ref := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		for rank, prefix := range []string{"refs/heads/", "refs/remotes/", "refs/tags/"} {
			name, ok := strings.CutPrefix(ref, prefix)
			// refs/remotes/origin/HEAD is een verwijzing naar een andere remote branch.
			if ok && rank < bestRank && !strings.HasSuffix(name, "/HEAD") {
				best, bestRank = name, rank
			}
		}
	}

	return best, nil
}

// CommitSubject geeft de onderwerpregel van commit.
func (r *Runner) CommitSubject(ctx context.Context, root, commit string) (string, error) {
	if !ValidHash(commit) {
		return "", nil
	}

	out, err := r.Read(ctx, root, "log", "-1", "--format=%s", commit)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

func headName(value string) string {
	name, ok := strings.CutPrefix(value, "refs/heads/")
	if !ok {
		// "detached HEAD"
		return ""
	}

	return name
}

func firstLineOf(value string) string {
	line, _, _ := strings.Cut(value, "\n")

	return strings.TrimSpace(line)
}

func number(value string) int {
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}

	return n
}

// cleanMessage haalt de commentaarregels weg die git in MERGE_MSG zet (zoals de lijst met
// conflicten), net als `git commit` dat standaard doet.
func cleanMessage(message string) string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// RewrittenCommits geeft bij een rebase welke commit uit welke is ontstaan: de sleutel is de nieuwe hash, de waarde
// de originele. Git schrijft die paren op terwijl hij commits opnieuw toepast (rebase-merge/rewritten-list, bij het
// apply-backend rebase-apply/rewritten); een commit die nog niet is toegepast, of een rebase die dit niet bijhoudt,
// staat er niet in. Zonder rebase is de uitkomst leeg.
func (r *Runner) RewrittenCommits(ctx context.Context, root string) map[string]string {
	gitDir, _, err := r.GitDirs(ctx, root)
	if err != nil {
		return map[string]string{}
	}

	return ReadRewritten(gitDir)
}

// ReadRewritten leest de paren "oud nieuw" uit de bestanden van een rebase in gitDir, en geeft ze als nieuw naar oud.
func ReadRewritten(gitDir string) map[string]string {
	origins := map[string]string{}

	for _, name := range []string{"rebase-merge/rewritten-list", "rebase-apply/rewritten"} {
		data, err := os.ReadFile(filepath.Join(gitDir, name))
		if err != nil {
			continue
		}

		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			// Een regel is "oud nieuw"; wat erachter staat, telt niet.
			if len(fields) >= 2 && ValidHash(fields[0]) && ValidHash(fields[1]) && fields[0] != fields[1] {
				origins[fields[1]] = fields[0]
			}
		}
	}

	return origins
}
