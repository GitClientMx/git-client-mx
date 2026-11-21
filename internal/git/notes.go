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

// ProvenanceNotes is de notes-ref waarin de app bij een commit uit een agent-worktree de herkomst bewaart
// (ROADMAP 71): agent, model en tijd. Een eigen ref naast IntentNotes: die bevat de vraag van de agent en
// gaat bij Release... mee als de gebruiker dat kiest; de herkomst blijft lokaal en gaat nooit mee.
const ProvenanceNotes = "refs/notes/agents-origin"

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

// IntentRequests geeft de vragen uit een note van record_intent, in volgorde, zonder de aanpak: per
// vraag "Request: …" en eventueel "Approach: …". Een regel die met geen van beide begint, hoort bij het
// veld erboven; tekst zonder "Request:" telt als vraag. Voor de release-notes, waar alleen de vraag in
// komt: de aanpak is voor wie de merge leest.
func IntentRequests(note string) []string {
	var requests []string
	inApproach := false

	for line := range strings.SplitSeq(strings.ReplaceAll(note, "\r\n", "\n"), "\n") {
		last := len(requests) - 1

		switch {
		case strings.HasPrefix(line, "Request:"):
			requests = append(requests, strings.TrimPrefix(line, "Request:"))
			inApproach = false
		case strings.HasPrefix(line, "Approach:") && last >= 0 && !inApproach:
			inApproach = true
		case last >= 0 && inApproach:
			// Hoort bij de aanpak.
		case last >= 0:
			requests[last] += "\n" + line
		case strings.TrimSpace(line) != "":
			requests = append(requests, line)
		}
	}

	clean := requests[:0]
	for _, request := range requests {
		if request = strings.Join(strings.Fields(request), " "); request != "" {
			clean = append(clean, request)
		}
	}

	return clean
}

// NotesRefExists zegt of ref (zoals IntentNotes) in deze repository bestaat.
func (r *Runner) NotesRefExists(ctx context.Context, root, ref string) bool {
	if !validNotesRef(ref) {
		return false
	}
	_, err := r.Read(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", ref)

	return err == nil
}

// PushNotes pusht de notes-ref ref naar remote, zonder te forceren: heeft de remote notes die hier
// niet zijn, dan geeft het ErrPushRejected. Een ref die er niet is, is niets te pushen (nil).
func (r *Runner) PushNotes(ctx context.Context, root, remote, ref string) error {
	if remote == "" || strings.HasPrefix(remote, "-") || !validNotesRef(ref) {
		return ErrInvalidRevision
	}
	if !r.NotesRefExists(ctx, root, ref) {
		return nil
	}

	out, err := r.Run(ctx, root, "push", "--porcelain", "--end-of-options", remote, ref+":"+ref)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "!\t") {
			return ErrPushRejected
		}
	}

	return err
}
