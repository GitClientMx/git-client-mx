package git

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// ChangeKind is wat er met een bestand gebeurd is, in de index of in de werkmap.
type ChangeKind string

// De soorten wijzigingen. None betekent: geen wijziging aan deze kant.
const (
	ChangeNone       ChangeKind = ""
	ChangeModified   ChangeKind = "modified"
	ChangeTypeChange ChangeKind = "typechange"
	ChangeAdded      ChangeKind = "added"
	ChangeDeleted    ChangeKind = "deleted"
	ChangeRenamed    ChangeKind = "renamed"
	ChangeCopied     ChangeKind = "copied"
	ChangeUntracked  ChangeKind = "untracked"
)

// ConflictKind beschrijft een conflict tijdens een merge of rebase, vanuit "ons" (HEAD) en
// "hun" (wat binnenkomt).
type ConflictKind string

// De soorten conflicten, met de XY-code van `git status` erachter.
const (
	ConflictNone          ConflictKind = ""
	ConflictBothDeleted   ConflictKind = "both-deleted"    // DD
	ConflictAddedByUs     ConflictKind = "added-by-us"     // AU
	ConflictDeletedByThem ConflictKind = "deleted-by-them" // UD
	ConflictAddedByThem   ConflictKind = "added-by-them"   // UA
	ConflictDeletedByUs   ConflictKind = "deleted-by-us"   // DU
	ConflictBothAdded     ConflictKind = "both-added"      // AA
	ConflictBothModified  ConflictKind = "both-modified"   // UU
)

// FileStatus is één bestand met wijzigingen.
type FileStatus struct {
	// Path is relatief aan de hoofdmap van de werkmap, met / als scheidingsteken.
	Path string
	// OrigPath is het oude pad bij een hernoemd of gekopieerd bestand.
	OrigPath string
	// Staged is de wijziging in de index ten opzichte van HEAD.
	Staged ChangeKind
	// Unstaged is de wijziging in de werkmap ten opzichte van de index.
	Unstaged  ChangeKind
	Conflict  ConflictKind
	Submodule bool
	// Bij een submodule (<sub> is S<c><m><u>): SubmoduleCommit als hij op een andere commit staat
	// dan de index vastlegt, SubmoduleModified bij eigen wijzigingen in gevolgde bestanden, en
	// SubmoduleUntracked bij nieuwe bestanden erin.
	SubmoduleCommit    bool
	SubmoduleModified  bool
	SubmoduleUntracked bool
}

// Status is de uitvoer van `git status`.
type Status struct {
	Head     Head
	Upstream string
	Ahead    int
	Behind   int
	Files    []FileStatus
}

// Status vraagt de status van de werkmap op, inclusief alle bestanden in niet-gevolgde mappen.
func (r *Runner) Status(ctx context.Context, root string) (Status, error) {
	out, err := r.Read(ctx, root, "status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all", "--find-renames")
	if err != nil {
		return Status{}, err
	}

	return ParseStatus(out)
}

// ParseStatus leest de uitvoer van `git status --porcelain=v2 -z --branch`.
func ParseStatus(out []byte) (Status, error) {
	var status Status

	records := strings.Split(string(out), "\x00")
	for i := 0; i < len(records); i++ {
		record := records[i]
		if record == "" {
			continue
		}

		switch record[0] {
		case '#':
			if err := parseBranchHeader(&status, record); err != nil {
				return Status{}, err
			}
		case '1':
			// 1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>
			fields := strings.SplitN(record, " ", 9)
			if len(fields) != 9 {
				return Status{}, fmt.Errorf("git status: unexpected record %q", record)
			}
			if len(fields[1]) != 2 {
				return Status{}, fmt.Errorf("git status: unexpected record %q", record)
			}
			status.Files = append(status.Files, changed(fields[1], fields[2], fields[8], ""))
		case '2':
			// 2 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <X><score> <path>, gevolgd door <origPath> als
			// apart record.
			fields := strings.SplitN(record, " ", 10)
			if len(fields) != 10 || len(fields[1]) != 2 || i+1 >= len(records) || records[i+1] == "" {
				return Status{}, fmt.Errorf("git status: unexpected record %q", record)
			}
			i++
			status.Files = append(status.Files, changed(fields[1], fields[2], fields[9], records[i]))
		case 'u':
			// u <XY> <sub> <m1> <m2> <m3> <mW> <h1> <h2> <h3> <path>
			fields := strings.SplitN(record, " ", 11)
			if len(fields) != 11 {
				return Status{}, fmt.Errorf("git status: unexpected record %q", record)
			}
			status.Files = append(status.Files, FileStatus{
				Path:      fields[10],
				Conflict:  conflictKind(fields[1]),
				Submodule: strings.HasPrefix(fields[2], "S"),
			})
		case '?':
			// ? <path>
			if len(record) < 3 || record[1] != ' ' {
				return Status{}, fmt.Errorf("git status: unexpected record %q", record)
			}
			status.Files = append(status.Files, FileStatus{Path: record[2:], Unstaged: ChangeUntracked})
		case '!':
			// Genegeerde bestanden vragen we niet op.
		default:
			return Status{}, fmt.Errorf("git status: unexpected record %q", record)
		}
	}

	return status, nil
}

func parseBranchHeader(status *Status, record string) error {
	key, value, _ := strings.Cut(strings.TrimPrefix(record, "# "), " ")

	switch key {
	case "branch.oid":
		if value == "(initial)" {
			status.Head.Unborn = true
		} else {
			status.Head.Commit = value
		}
	case "branch.head":
		if value == "(detached)" {
			status.Head.Detached = true
		} else {
			status.Head.Branch = value
		}
	case "branch.upstream":
		status.Upstream = value
	case "branch.ab":
		// "+<ahead> -<behind>"
		var ahead, behind string
		if _, err := fmt.Sscan(value, &ahead, &behind); err != nil {
			return fmt.Errorf("git status: unexpected header %q", record)
		}
		a, errA := strconv.Atoi(strings.TrimPrefix(ahead, "+"))
		b, errB := strconv.Atoi(strings.TrimPrefix(behind, "-"))
		if errA != nil || errB != nil {
			return fmt.Errorf("git status: unexpected header %q", record)
		}
		status.Ahead, status.Behind = a, b
	}

	// Onbekende headers (zoals branch.stash in nieuwere versies) slaan we over.
	return nil
}

func changed(xy, sub, path, origPath string) FileStatus {
	file := FileStatus{
		Path:      path,
		OrigPath:  origPath,
		Staged:    changeKind(xy[0]),
		Unstaged:  changeKind(xy[1]),
		Submodule: strings.HasPrefix(sub, "S"),
	}
	if file.Submodule && len(sub) == 4 {
		file.SubmoduleCommit = sub[1] == 'C'
		file.SubmoduleModified = sub[2] == 'M'
		file.SubmoduleUntracked = sub[3] == 'U'
	}

	return file
}

func changeKind(c byte) ChangeKind {
	switch c {
	case 'M':
		return ChangeModified
	case 'T':
		return ChangeTypeChange
	case 'A':
		return ChangeAdded
	case 'D':
		return ChangeDeleted
	case 'R':
		return ChangeRenamed
	case 'C':
		return ChangeCopied
	default:
		return ChangeNone
	}
}

func conflictKind(xy string) ConflictKind {
	switch xy {
	case "DD":
		return ConflictBothDeleted
	case "AU":
		return ConflictAddedByUs
	case "UD":
		return ConflictDeletedByThem
	case "UA":
		return ConflictAddedByThem
	case "DU":
		return ConflictDeletedByUs
	case "AA":
		return ConflictBothAdded
	default:
		return ConflictBothModified
	}
}
