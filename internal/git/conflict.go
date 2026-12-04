package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ErrNotConflicted betekent dat een bestand (inmiddels) geen conflict heeft.
var ErrNotConflicted = errors.New("git: path is not conflicted")

// IndexEntry is één versie van een bestand in de index.
type IndexEntry struct {
	Mode   string
	Object string
}

// Exists zegt of deze versie er is. Bij een conflict ontbreekt een versie als die kant het
// bestand verwijderd heeft (of, voor de basis, als beide kanten het nieuw toevoegden).
func (e IndexEntry) Exists() bool {
	return e.Object != ""
}

// ConflictStages zijn de drie versies van een bestand met een conflict.
type ConflictStages struct {
	// Base is de gemeenschappelijke voorouder (stage 1).
	Base IndexEntry
	// Ours is de versie van HEAD (stage 2). Let op: bij een rebase is HEAD de branch waarop
	// opnieuw wordt opgebouwd, niet de eigen branch.
	Ours IndexEntry
	// Theirs is de versie die binnenkomt (stage 3).
	Theirs IndexEntry
}

// ConflictStages leest de versies van path uit de index. Zonder conflict is de fout
// ErrNotConflicted.
func (r *Runner) ConflictStages(ctx context.Context, root, path string) (ConflictStages, error) {
	out, err := r.Read(ctx, root, "ls-files", "--unmerged", "-z", "--", path)
	if err != nil {
		return ConflictStages{}, err
	}

	var stages ConflictStages
	found := false
	for _, record := range strings.Split(string(out), "\x00") {
		// <mode> SP <object> SP <stage> TAB <path>
		meta, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		// Een pad als patroon kan ook bestanden in een gelijknamige map raken; alleen het pad zelf telt.
		if !ok || name != path || len(fields) != 3 {
			continue
		}

		entry := IndexEntry{Mode: fields[0], Object: fields[1]}
		switch fields[2] {
		case "1":
			stages.Base = entry
		case "2":
			stages.Ours = entry
		case "3":
			stages.Theirs = entry
		default:
			continue
		}
		found = true
	}

	if !found {
		return ConflictStages{}, ErrNotConflicted
	}

	return stages, nil
}

// Blob geeft de inhoud van een object, zonder filters of regeleinde-conversie: zoals het in de
// repository staat.
func (r *Runner) Blob(ctx context.Context, root, object string) ([]byte, error) {
	if !ValidHash(object) {
		return nil, fmt.Errorf("git cat-file: invalid object %q", object)
	}

	return r.Read(ctx, root, "cat-file", "blob", object)
}

// MergeLabels zijn de namen achter de conflictmarkeringen.
type MergeLabels struct {
	Ours, Base, Theirs string
}

// MergeFile voegt de drie versies samen zoals git dat bij een merge doet, met conflictmarkeringen
// in de zdiff3-stijl (de basis staat er ook in). conflicts is het aantal conflicten.
func (r *Runner) MergeFile(ctx context.Context, root string, ours, base, theirs []byte, labels MergeLabels) (merged []byte, conflicts int, err error) {
	dir, err := os.MkdirTemp("", "git-client-mx-merge-")
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	paths := make([]string, 3)
	for i, content := range [][]byte{ours, base, theirs} {
		paths[i] = filepath.Join(dir, strconv.Itoa(i))
		if err := os.WriteFile(paths[i], content, 0o600); err != nil {
			return nil, 0, err
		}
	}

	out, err := r.Read(ctx, root, "merge-file", "--stdout", "--zdiff3",
		"-L", labels.Ours, "-L", labels.Base, "-L", labels.Theirs, "--", paths[0], paths[1], paths[2])

	// De exitcode is het aantal conflicten; pas vanaf 128 is het een echte fout.
	var gitErr *Error
	if errors.As(err, &gitErr) && gitErr.ExitCode > 0 && gitErr.ExitCode < 128 {
		return out, gitErr.ExitCode, nil
	}
	if err != nil {
		return nil, 0, err
	}

	return out, 0, nil
}

// WriteBlob slaat content op als object, precies zoals het is, en geeft de hash.
func (r *Runner) WriteBlob(ctx context.Context, root string, content []byte) (string, error) {
	out, err := r.RunInput(ctx, root, content, "hash-object", "-w", "--no-filters", "--stdin")
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// ResolveTo lost het conflict in path op met object: dat komt als enige versie in de index, en de
// werkmap krijgt dezelfde inhoud (met de regeleinden en filters die bij een checkout horen).
func (r *Runner) ResolveTo(ctx context.Context, root, path, mode, object string) error {
	if !ValidHash(object) || !validMode(mode) {
		return fmt.Errorf("git update-index: invalid entry %s %s", mode, object)
	}

	// Een versie zonder stage-nummer vervangt in de index alle conflictversies van het pad.
	entry := fmt.Sprintf("%s %s\t%s\x00", mode, object, path)
	if _, err := r.RunInput(ctx, root, []byte(entry), "update-index", "-z", "--index-info"); err != nil {
		return err
	}

	_, err := r.Run(ctx, root, "checkout-index", "--force", "--", path)

	return err
}

func validMode(mode string) bool {
	switch mode {
	case "100644", "100755", "120000":
		return true
	default:
		return false
	}
}

// HasConflictMarkers zegt of content nog conflictmarkeringen bevat: een regel die begint met
// zeven keer "<", later een met zeven keer "=", en daarna een met zeven keer ">".
func HasConflictMarkers(content []byte) bool {
	state := 0
	for _, line := range bytes.Split(content, []byte("\n")) {
		switch {
		case state == 0 && isMarker(line, '<'):
			state = 1
		case state == 1 && isMarker(line, '='):
			state = 2
		case state == 2 && isMarker(line, '>'):
			return true
		}
	}

	return false
}

func isMarker(line []byte, c byte) bool {
	line = bytes.TrimSuffix(line, []byte("\r"))
	if len(line) < 7 || !bytes.Equal(line[:7], bytes.Repeat([]byte{c}, 7)) {
		return false
	}

	// "=======" staat alleen; de andere markeringen mogen een naam achter een spatie hebben.
	if c == '=' {
		return len(line) == 7
	}

	return len(line) == 7 || line[7] == ' '
}

// ErrBlobTooLarge betekent dat een object groter is dan de aanroeper wil lezen.
var ErrBlobTooLarge = errors.New("git: object too large")

// BlobAt geeft de inhoud van spec (zoals "HEAD:pad", ":pad" of "<hash>:pad"), of nil als dat
// object niet bestaat. Groter dan limit geeft ErrBlobTooLarge zonder het te lezen.
func (r *Runner) BlobAt(ctx context.Context, root, spec string, limit int64) ([]byte, error) {
	if strings.HasPrefix(spec, "-") {
		return nil, ErrInvalidRevision
	}

	size, found, err := r.BlobSize(ctx, root, spec)
	if err != nil || !found {
		return nil, err
	}
	if size > limit {
		return nil, ErrBlobTooLarge
	}

	return r.Read(ctx, root, "cat-file", "blob", spec)
}

// BlobSize geeft de grootte van spec zonder de inhoud te lezen; found is onwaar als dat object niet
// bestaat.
func (r *Runner) BlobSize(ctx context.Context, root, spec string) (size int64, found bool, err error) {
	if strings.HasPrefix(spec, "-") {
		return 0, false, ErrInvalidRevision
	}

	out, err := r.Read(ctx, root, "cat-file", "-s", spec)
	if isExit(err, 128) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	size, err = strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, false, err
	}

	return size, true, nil
}
