package git

import (
	"bytes"
	"context"
	"strconv"
	"strings"
)

// NotedCommits geeft de commits die in de notes-ref ref een note hebben. Een ref die er nog niet is,
// geeft niets.
func (r *Runner) NotedCommits(ctx context.Context, root, ref string) ([]string, error) {
	if !validNotesRef(ref) {
		return nil, ErrInvalidNotesRef
	}
	if !r.NotesRefExists(ctx, root, ref) {
		return nil, nil
	}

	out, err := r.Read(ctx, root, "notes", "--ref="+ref, "list")
	if err != nil {
		return nil, err
	}

	// Per regel "<note-object> <commit>".
	var commits []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if _, commit, ok := strings.Cut(strings.TrimSpace(line), " "); ok && ValidHash(commit) {
			commits = append(commits, commit)
		}
	}

	return commits, nil
}

// AddedLines geeft per commit hoeveel regels hij toevoegde, per pad (git log --numstat, zonder
// hernoemingen). Een binair bestand telt niet mee. Commits die niet bestaan, ontbreken.
func (r *Runner) AddedLines(ctx context.Context, root string, commits []string) (map[string]map[string]int, error) {
	for _, commit := range commits {
		if !ValidHash(commit) {
			return nil, ErrInvalidRevision
		}
	}

	added := map[string]map[string]int{}
	for start := 0; start < len(commits); start += maxNotesPerCall {
		batch := commits[start:min(start+maxNotesPerCall, len(commits))]
		// Per commit "\x1e<hash>\n" en dan de regels "<toegevoegd>\t<verwijderd>\t<pad>\0".
		// --ignore-missing: een note overleeft zijn commit (herschreven geschiedenis, opgeruimde branch); zonder
		// deze vlag stopt git op de eerste hash die er niet meer is.
		args := append([]string{"log", "--no-walk=unsorted", "--ignore-missing", "--no-renames", "--numstat", "-z", "--format=%x1e%H", "--end-of-options"}, batch...)
		out, err := r.Read(ctx, root, args...)
		if err != nil {
			return nil, err
		}
		for _, record := range bytes.Split(out, []byte{0x1e}) {
			head, rest, _ := strings.Cut(string(record), "\n")
			hash := strings.TrimSpace(strings.TrimRight(head, "\x00"))
			if !ValidHash(hash) {
				continue
			}

			files := map[string]int{}
			for entry := range strings.SplitSeq(rest, "\x00") {
				entry = strings.TrimLeft(entry, "\r\n")
				plus, tail, ok := strings.Cut(entry, "\t")
				_, path, ok2 := strings.Cut(tail, "\t")
				if n, err := strconv.Atoi(plus); ok && ok2 && err == nil && path != "" {
					files[path] += n
				}
			}
			added[hash] = files
		}
	}

	return added, nil
}

// FilesUnder geeft de paden van de bestanden onder dir (leeg is de hele repository) in de index, in
// de volgorde van git. Een pad met bijzondere tekens komt zoals het is (zonder quotes).
func (r *Runner) FilesUnder(ctx context.Context, root, dir string) ([]string, error) {
	args := []string{"ls-files", "-z", "--"}
	if dir != "" {
		args = append(args, dir)
	}
	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	var files []string
	for path := range strings.SplitSeq(string(out), "\x00") {
		if path != "" {
			files = append(files, path)
		}
	}

	return files, nil
}
