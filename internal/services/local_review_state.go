package services

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"git-client-mx/internal/git"
)

// De stand van een gesprek (nice 65, tweede stap): is de regel waarbij het stond veranderd sinds de commit van het gesprek?
// De regel wordt gevolgd met gewone diffs: voor elke commit van de eerste-ouderketen tussen het gesprek en de tip een
// `git diff -U0` van het bestand, met rename-detectie, en een eenvoudige regeltoewijzing (alles vóór de regel schuift mee,
// raakt een hunk de regel dan is hij veranderd, tenzij git de regels als verplaatst blok herkent, of dezelfde tekst zonder witruimte elders staat: dan lopen ze mee). De eerste
// commit die de regel raakt is de oplossing. Wat niet te volgen is,
// krijgt de stand "unknown": we verzinnen nooit een stand.

// Standen van een gesprek.
const (
	// ThreadOpen: de regel is nog zoals hij was.
	ThreadOpen = "open"
	// ThreadAddressed: de regel is veranderd of verdwenen.
	ThreadAddressed = "addressed"
	// ThreadUnknown: de regel kon niet gevolgd worden; Reason zegt waarom.
	ThreadUnknown = "unknown"

	// maxFollowSteps is uit hoeveel commits de keten hoogstens bestaat; langer wordt het één diff van begin tot tip.
	maxFollowSteps = 100
)

// LocalThreadStatus is de stand van één gesprek.
type LocalThreadStatus struct {
	ID string `json:"id"`
	// State is de geldende stand: de handmatige als de gebruiker die koos, anders Auto.
	State string `json:"state"`
	// Auto is de stand die uit de commits volgt: ThreadOpen, ThreadAddressed of ThreadUnknown.
	Auto string `json:"auto"`
	// Manual zegt dat de gebruiker de stand zelf koos en State dus niet uit de commits komt.
	Manual bool `json:"manual"`
	// Commit en Subject: de commit die de regel veranderde; leeg als dat niet aan één commit toe te schrijven is.
	Commit  string `json:"commit"`
	Subject string `json:"subject"`
	// Reason legt uit waarom de stand unknown is.
	Reason string `json:"reason"`
}

// Statuses geeft de stand van elk gesprek bij branch, in de volgorde van Threads.
func (s *LocalReviewService) Statuses(ctx context.Context, root, branch string) ([]LocalThreadStatus, error) {
	file, err := s.read(ctx, root, branch)
	if err != nil {
		return nil, err
	}
	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return nil, toError(err)
	}

	statuses := make([]LocalThreadStatus, 0, len(file.Threads))
	for i := range file.Threads {
		statuses = append(statuses, s.status(ctx, root, tip, &file.Threads[i]))
	}

	return statuses, nil
}

// Mark zet de stand van het gesprek met id op state ("open" of "addressed"), met de hand. Komt dat overeen met wat de
// commits zeggen, dan vervalt de handmatige stand weer. Een gesprek dat er niet (meer) is, is een fout.
func (s *LocalReviewService) Mark(ctx context.Context, root, branch, id, state string) error {
	if state != ThreadOpen && state != ThreadAddressed {
		return invalidArgument(`state is "open" or "addressed"`)
	}
	tip, err := s.workspace.git.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return toError(err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	file, place, err := s.readLocked(ctx, root, branch)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(file.Threads, func(thread LocalThread) bool { return thread.ID == id })
	if index < 0 {
		return &Error{Code: CodeNotFound, Detail: "the comment is gone; refresh the list"}
	}

	thread := &file.Threads[index]
	thread.Manual = state
	if s.autoStatus(ctx, root, tip, thread).Auto == state {
		thread.Manual = ""
	}

	return writeJSONState(place.path, file)
}

// status is de stand van thread, met de handmatige keuze erbovenop.
func (s *LocalReviewService) status(ctx context.Context, root, tip string, thread *LocalThread) LocalThreadStatus {
	status := s.autoStatus(ctx, root, tip, thread)
	if thread.Manual == ThreadOpen || thread.Manual == ThreadAddressed {
		status.State, status.Manual = thread.Manual, true
	}

	return status
}

// autoStatus volgt de regels van thread van zijn commit naar tip.
func (s *LocalReviewService) autoStatus(ctx context.Context, root, tip string, thread *LocalThread) LocalThreadStatus {
	status := LocalThreadStatus{ID: thread.ID}
	unknown := func(reason string) LocalThreadStatus {
		status.State, status.Auto, status.Reason = ThreadUnknown, ThreadUnknown, reason

		return status
	}

	switch {
	case thread.Side == sideScreenshot:
		// Er is geen regel om te volgen: open tot de gebruiker hem afvinkt.
		status.State, status.Auto = ThreadOpen, ThreadOpen

		return status
	case thread.Side != "new":
		return unknown("the comment is on the old version of the file, which this branch no longer has a line for")
	case !git.ValidHash(thread.Commit):
		return unknown("the comment has no commit to follow the line from")
	}
	// De commit moet in deze repository nog bestaan (een herschreven branch kan hem verwijderd hebben).
	if _, err := s.workspace.git.ResolveCommit(ctx, root, thread.Commit); err != nil {
		return unknown("the commit the comment was written on is gone from this repository")
	}

	end := thread.EndLine
	if end < thread.Line {
		end = thread.Line
	}
	result, err := s.followLines(ctx, root, thread.Commit, tip, thread.Path, thread.Line, end)
	if err != nil {
		return unknown("could not follow the line: " + err.Error())
	}

	switch result.outcome {
	case followKept:
		status.State, status.Auto = ThreadOpen, ThreadOpen
	case followChanged:
		status.State, status.Auto, status.Commit = ThreadAddressed, ThreadAddressed, result.commit
		if result.commit != "" {
			if out, err := s.workspace.git.Read(ctx, root, "log", "-1", "--format=%s", result.commit); err == nil {
				status.Subject = literalLine(strings.TrimSpace(string(out)), 200)
			}
		}
	default:
		return unknown(result.reason)
	}

	return status
}

// followOutcome is waar het volgen van de regels op uitkwam.
type followOutcome int

const (
	followKept followOutcome = iota
	followChanged
	followLost
)

// followResult is de uitkomst van followLines.
type followResult struct {
	outcome followOutcome
	// commit is de eerste commit die de regels raakte (alleen bij followChanged, en leeg bij één diff van begin tot tip).
	commit string
	// reason zegt waarom de regels niet te volgen waren (bij followLost).
	reason string
}

// followLines volgt de regels start tot en met end van path van from naar to. Is from een voorganger van to via de eerste
// ouders, in hoogstens maxFollowSteps commits, dan commit voor commit, zodat we weten welke commit de regel raakte; anders in
// één diff van from naar to.
func (s *LocalReviewService) followLines(ctx context.Context, root, from, to, path string, start, end int) (followResult, error) {
	if from == to {
		return followResult{outcome: followKept}, nil
	}

	steps, chain, err := s.firstParentChain(ctx, root, from, to)
	if err != nil {
		return followResult{}, err
	}
	// steps[0] is het begin; elke volgende is de stand na een commit (of de tip, als er geen keten is).
	if chain {
		steps = append([]string{from}, steps...)
	} else {
		steps = []string{from, to}
	}
	for i := 1; i < len(steps); i++ {
		next, err := s.followStep(ctx, root, steps[i-1], steps[i], path, start, end)
		if err != nil {
			return followResult{}, err
		}

		switch next.outcome {
		case followKept:
			path, start, end = next.path, next.start, next.end
		case followChanged:
			commit := steps[i]
			if !chain {
				commit = ""
			}

			return followResult{outcome: followChanged, commit: commit}, nil
		default:
			return followResult{outcome: followLost, reason: next.reason}, nil
		}
	}

	return followResult{outcome: followKept}, nil
}

// firstParentChain geeft de commits na from tot en met to, oudste eerst, als die een rechte keten over de eerste ouders vormen
// vanaf from; chain is onwaar als dat niet zo is (from zit niet in de eerste-ouderketen van to) of als het er te veel zijn.
func (s *LocalReviewService) firstParentChain(ctx context.Context, root, from, to string) (steps []string, chain bool, err error) {
	out, err := s.workspace.git.Read(ctx, root, "rev-list", "--first-parent", "--reverse", "--parents", "--end-of-options", from+".."+to)
	if err != nil {
		return nil, false, toError(err)
	}

	previous := from
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[1] != previous {
			return nil, false, nil
		}
		previous = fields[0]
		steps = append(steps, previous)
		if len(steps) > maxFollowSteps {
			return nil, false, nil
		}
	}

	return steps, previous == to && len(steps) > 0, nil
}

// stepResult is wat één diff met de regels deed.
type stepResult struct {
	outcome    followOutcome
	path       string
	start, end int
	reason     string
}

// hunkHeader is de kopregel van een hunk van `git diff -U0`: "@@ -a,b +c,d @@", waarbij ",1" soms weggelaten is.
var hunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

// followStep volgt de regels van a naar b: gewijzigd, ongewijzigd (met hun nieuwe plek), of niet te volgen.
func (s *LocalReviewService) followStep(ctx context.Context, root, a, b, path string, start, end int) (stepResult, error) {
	kept := stepResult{outcome: followKept, path: path, start: start, end: end}

	// Eerst welk pad het bestand in b heeft: hernoemd, verwijderd of gelijk.
	out, err := s.workspace.git.Read(ctx, root, "diff", "--name-status", "-z", "-M", "--no-ext-diff", "--end-of-options", a, b)
	if err != nil {
		return stepResult{}, toError(err)
	}

	newPath := path
	fields := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	for i := 0; i < len(fields); i++ {
		code := fields[i]
		if code == "" || i+1 >= len(fields) {
			break
		}
		switch code[0] {
		case 'R', 'C':
			if i+2 >= len(fields) {
				break
			}
			if fields[i+1] == path && code[0] == 'R' {
				newPath = fields[i+2]
			}
			i += 2
		default:
			if fields[i+1] == path {
				switch code[0] {
				case 'D':
					return s.changedOrMoved(ctx, root, a, b, path, newPath, start, end), nil
				case 'M':
				default:
					return stepResult{outcome: followLost, reason: "the file changed in a way that cannot be followed (" + code + ")"}, nil
				}
			}
			i++
		}
	}

	renamed := newPath != path
	args := []string{"--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--end-of-options", a, b, "--", path}
	if renamed {
		// Zonder rename-detectie staat een hernoeming als verwijderen plus toevoegen: vergelijk de twee versies zelf.
		args = []string{
			"--literal-pathspecs", "diff", "-U0", "--no-color", "--no-ext-diff", "--no-textconv", "--end-of-options",
			a + ":" + path, b + ":" + newPath,
		}
	}
	diff, err := s.workspace.git.Read(ctx, root, args...)
	if err != nil {
		return stepResult{}, toError(err)
	}
	text := string(diff)
	if strings.Contains(text, "\nBinary files ") || strings.HasPrefix(text, "Binary files ") || strings.Contains(text, "\nGIT binary patch") {
		return stepResult{outcome: followLost, reason: "the file is binary"}, nil
	}

	shift := 0
	for line := range strings.SplitSeq(text, "\n") {
		match := hunkHeader.FindStringSubmatch(line)
		if match == nil {
			continue
		}

		oldStart, oldCount := atoiOr(match[1], 0), atoiOr(match[2], 1)
		newCount := atoiOr(match[4], 1)

		if oldCount == 0 {
			// Alleen toegevoegd, na regel oldStart: raakt de regels als dat tussen twee ervan in zit.
			switch {
			case oldStart >= start && oldStart < end:
				return s.changedOrMoved(ctx, root, a, b, path, newPath, start, end), nil
			case oldStart < start:
				shift += newCount
			}

			continue
		}

		oldEnd := oldStart + oldCount - 1
		switch {
		case oldEnd < start:
			shift += newCount - oldCount
		case oldStart > end:
			// Erachter: beïnvloedt de plek niet.
		default:
			return s.changedOrMoved(ctx, root, a, b, path, newPath, start, end), nil
		}
	}
	kept.path, kept.start, kept.end = newPath, start+shift, end+shift

	return kept, nil
}

// changedOrMoved beslist wat er met de regels gebeurde die een diff raakte: zijn ze als blok verplaatst (naar elders in het
// bestand of naar een ander bestand), dan lopen ze mee en is er niets veranderd; anders zijn ze veranderd. Git herkent een
// verplaatsing alleen als de regels aan beide kanten gelijk zijn en het blok groot genoeg is (zie git.Structure), en we eisen dat
// alle regels van het gesprek in één blok liggen: een halve verplaatsing is een wijziging.
func (s *LocalReviewService) changedOrMoved(ctx context.Context, root, a, b, path, newPath string, start, end int) stepResult {
	changed := stepResult{outcome: followChanged}
	if !git.ValidHash(a) || !git.ValidHash(b) {
		return changed
	}

	structure, err := s.workspace.git.StructureRange(ctx, root, a, b)
	if err == nil && !structure.TooLarge {
		for _, block := range structure.Blocks {
			if block.FromPath == path && start >= block.FromStart && end < block.FromStart+block.Lines {
				offset := block.ToStart - block.FromStart

				return stepResult{outcome: followKept, path: block.ToPath, start: start + offset, end: end + offset}
			}
		}
	}

	if first, last, ok := s.reflowed(ctx, root, a, b, path, newPath, start, end); ok {
		return stepResult{outcome: followKept, path: newPath, start: first, end: last}
	}

	return changed
}

// reflowed zoekt de regels start tot en met end van path in a terug in newPath in b, als dezelfde tekst met andere regelafbreking of
// inspringing (zie findReflow). ok is onwaar als dat niet ondubbelzinnig kan, of als een van de versies ontbreekt of te groot is.
func (s *LocalReviewService) reflowed(ctx context.Context, root, a, b, path, newPath string, start, end int) (first, last int, ok bool) {
	before, err := s.workspace.git.BlobAt(ctx, root, a+":"+path, maxReflowBytes)
	if err != nil || before == nil {
		return 0, 0, false
	}
	after, err := s.workspace.git.BlobAt(ctx, root, b+":"+newPath, maxReflowBytes)
	if err != nil || after == nil {
		return 0, 0, false
	}

	oldLines := splitLines(string(before))
	if start < 1 || end > len(oldLines) || start > end {
		return 0, 0, false
	}

	return findReflow(oldLines[start-1:end], splitLines(string(after)))
}

// atoiOr is de waarde van text als getal, of def als text leeg is.
func atoiOr(text string, def int) int {
	if text == "" {
		return def
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return def
	}

	return n
}
