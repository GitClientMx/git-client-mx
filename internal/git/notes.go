package git

import (
	"bytes"
	"context"
	"errors"
	"strings"
)

// IntentNotes is de notes-ref waarin de app bij een commit van een agent bewaart op welke vraag
// hij die schreef (ROADMAP 18). Een note hangt aan de commit zonder zijn hash te veranderen, en
// git pusht notes alleen als je erom vraagt: ze blijven lokaal.
const IntentNotes = "refs/notes/agents"

// maxNotesPerCall: zoveel commits vraagt Notes per keer aan git, zodat de commandoregel op
// Windows (32.767 tekens) niet te lang wordt.
const maxNotesPerCall = 200

// ErrInvalidNotesRef zegt dat een notes-ref niet onder refs/notes/ staat.
var ErrInvalidNotesRef = errors.New("git notes: ref must be under refs/notes/")

// AppendNote zet text bij commit in de notes-ref ref. Staat daar al een note, dan komt text eronder,
// met een lege regel ertussen.
func (r *Runner) AppendNote(ctx context.Context, root, ref, commit, text string) error {
	if !ValidHash(commit) {
		return ErrInvalidRevision
	}
	if !validNotesRef(ref) {
		return ErrInvalidNotesRef
	}

	// Via stdin (-F -): een vraag kan met "-" beginnen of meer regels hebben.
	_, err := r.RunInput(ctx, root, []byte(text), "notes", "--ref="+ref, "append", "-F", "-", commit)

	return err
}

// Notes geeft de notes van commits in ref, per volledige hash. Commits zonder note ontbreken; een
// ref die er nog niet is, geeft een lege map.
func (r *Runner) Notes(ctx context.Context, root, ref string, commits []string) (map[string]string, error) {
	if !validNotesRef(ref) {
		return nil, ErrInvalidNotesRef
	}
	for _, commit := range commits {
		if !ValidHash(commit) {
			return nil, ErrInvalidRevision
		}
	}

	notes := map[string]string{}
	for start := 0; start < len(commits); start += maxNotesPerCall {
		batch := commits[start:min(start+maxNotesPerCall, len(commits))]
		// Alleen deze ref (--no-notes zet de standaardnotes uit), per commit "<hash>\0<note>\x1e".
		args := append([]string{"log", "--no-walk=unsorted", "--no-notes", "--notes=" + ref, "--format=%H%x00%N%x1e", "--end-of-options"}, batch...)
		out, err := r.Read(ctx, root, args...)
		if err != nil {
			return nil, err
		}
		for _, record := range bytes.Split(out, []byte{0x1e}) {
			hash, note, ok := strings.Cut(strings.TrimLeft(string(record), "\r\n"), "\x00")
			note = strings.TrimSpace(note)
			if ok && ValidHash(hash) && note != "" {
				notes[hash] = note
			}
		}
	}

	return notes, nil
}

func validNotesRef(ref string) bool {
	return strings.HasPrefix(ref, "refs/notes/") && len(ref) > len("refs/notes/") && !strings.ContainsAny(ref, " \t\r\n:~^?*[\\")
}
