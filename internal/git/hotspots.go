package git

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Hotspots: per bestand tellen hoe vaak het in de geschiedenis veranderde, door hoeveel mensen en
// hoe vaak in een fix of revert. Alles komt uit één `git log --numstat`, als stroom gelezen: de
// uitvoer wordt per regel verwerkt en nooit als geheel in het geheugen gehouden, en een
// commit-limiet houdt een lange geschiedenis binnen de perken.

// Grenzen van de telling.
const (
	// DefaultHotspotCommits is hoeveel commits de telling hoogstens bekijkt als de aanroeper niets kiest.
	DefaultHotspotCommits = 5000
	// BulkCommitFiles is vanaf hoeveel bestanden een commit een massale wijziging is (een
	// herformattering, een import van een bibliotheek). Zo'n commit telt niet mee: hij zegt niets
	// over de bestanden die erin zaten, en hij zou elk getal vertekenen.
	BulkCommitFiles = 300
	// maxHotspotLine is de langste regel in de uitvoer die de lezer aankan (een lang onderwerp).
	maxHotspotLine = 1 << 20
)

// HotspotOptions bepalen welk deel van de geschiedenis meetelt.
type HotspotOptions struct {
	// Since laat alleen commits vanaf dit moment meetellen; nul betekent: de hele geschiedenis.
	Since time.Time
	// MaxCommits is het grootste aantal commits dat meetelt, de nieuwste eerst; 0 is
	// DefaultHotspotCommits.
	MaxCommits int
	// FollowRenames telt de geschiedenis van een hernoemd bestand onder zijn nieuwe naam mee. Zonder
	// begint een hernoemd bestand opnieuw.
	FollowRenames bool
	// AllBranches telt de commits van alle lokale branches (en HEAD), niet alleen die van HEAD. Een
	// bestand telt alleen mee als het op HEAD bestaat.
	AllBranches bool
}

// FileChurn is wat de geschiedenis van één bestand zegt.
type FileChurn struct {
	Path string
	// Commits is het aantal commits dat het bestand raakte.
	Commits int
	// Authors is het aantal verschillende auteurs (op e-mailadres, zonder hoofdletters).
	Authors int
	// Fixes zijn de commits met "fix" in de titel, Reverts die met "revert".
	Fixes   int
	Reverts int
	// Added en Deleted zijn de regels die erbij kwamen en verdwenen; een binair bestand telt niet mee.
	Added   int
	Deleted int
	// Size is de grootte in bytes op HEAD; -1 als het bestand daar niet meer is.
	Size int64
	// LastChange is de nieuwste commit die het bestand raakte.
	LastChange time.Time
}

// ChurnReport is de uitkomst van FileChurns.
type ChurnReport struct {
	// Files zijn de bestanden die op HEAD nog bestaan, op volgorde van git; de aanroeper sorteert.
	Files []FileChurn
	// Commits is het aantal commits dat meetelde, Bulk het aantal dat te groot was om mee te tellen.
	Commits int
	Bulk    int
	// Truncated betekent: de telling stopte bij MaxCommits, er was dus meer geschiedenis.
	Truncated bool
}

// IsFixSubject zegt of een commit-titel een fix is: "fix", "fixes", "fixed", "bugfix" of "hotfix"
// als woord of begin van een woord. "prefix" telt niet.
func IsFixSubject(subject string) bool {
	return fixPattern.MatchString(subject) && !IsRevertSubject(subject)
}

// IsRevertSubject zegt of een commit-titel een revert is ("Revert ...", "reverts", "reverted").
func IsRevertSubject(subject string) bool {
	return revertPattern.MatchString(subject)
}

var (
	fixPattern    = regexp.MustCompile(`(?i)\b(fix\w*|bugfix\w*|hotfix\w*)`)
	revertPattern = regexp.MustCompile(`(?i)\brevert\w*`)
)

// hotspotRecord begint elke commit in de uitvoer van FileChurns; een veldscheider (0x1f) staat
// tussen de velden. Beide komen niet in een bericht voor.
const (
	hotspotRecord = "\x1e"
	hotspotSep    = "\x1f"
)

// churnAcc telt voor één bestand tijdens het lezen.
type churnAcc struct {
	FileChurn
	authors map[string]struct{}
}

// FileChurns telt per bestand de veranderingen in de geschiedenis van HEAD (zonder merge-commits;
// een hernoemd bestand begint opnieuw, tenzij opt.FollowRenames staat). Het leest `git log
// --numstat` als stroom en stopt bij ctx. Een repository zonder commits geeft een leeg rapport.
func (r *Runner) FileChurns(ctx context.Context, root string, opt HotspotOptions) (ChurnReport, error) {
	born, err := r.hasHead(ctx, root)
	if err != nil || !born {
		return ChurnReport{}, err
	}

	limit := opt.MaxCommits
	if limit <= 0 {
		limit = DefaultHotspotCommits
	}

	// Eén commit meer vragen dan er meetellen, om te weten of er meer was.
	renames := "--no-renames"
	if opt.FollowRenames {
		renames = "--find-renames"
	}
	args := []string{
		"log", "--no-merges", renames, "--numstat", "--date-order",
		"--max-count=" + strconv.Itoa(limit+1),
		"--format=" + hotspotRecord + "%H" + hotspotSep + "%aE" + hotspotSep + "%at" + hotspotSep + "%s",
	}
	if !opt.Since.IsZero() {
		args = append(args, "--since="+opt.Since.UTC().Format(time.RFC3339))
	}
	if opt.AllBranches {
		args = append(args, "--branches")
	}
	args = append(args, "HEAD", "--")

	files := map[string]*churnAcc{}
	// movedTo onthoudt voor een oud pad onder welk pad het nu leeft. De log loopt van nieuw naar oud,
	// dus een hernoeming is bekend voordat de oudere commits van het oude pad komen.
	movedTo := map[string]string{}
	var order []string
	var report ChurnReport
	var current []numstatLine
	var subject, author string
	var when time.Time
	open := false

	// flush verwerkt de commit die net compleet is.
	flush := func() {
		if !open {
			return
		}
		open = false

		if report.Commits >= limit {
			report.Truncated = true

			return
		}
		report.Commits++

		if len(current) >= BulkCommitFiles {
			report.Bulk++

			return
		}
		fix, revert := IsFixSubject(subject), IsRevertSubject(subject)
		for _, entry := range current {
			path := resolveMoved(movedTo, entry.path)
			if entry.oldPath != "" {
				movedTo[entry.oldPath] = path
			}
			acc := files[path]
			if acc == nil {
				acc = &churnAcc{FileChurn: FileChurn{Path: path, Size: -1, LastChange: when}, authors: map[string]struct{}{}}
				files[path] = acc
				order = append(order, path)
			}
			acc.Commits++
			acc.Added += entry.added
			acc.Deleted += entry.deleted
			acc.authors[author] = struct{}{}
			if fix {
				acc.Fixes++
			}
			if revert {
				acc.Reverts++
			}
			if when.After(acc.LastChange) {
				acc.LastChange = when
			}
		}
	}

	// De bestanden van een commit staan na zijn kop; ze worden bewaard tot flush.
	err = r.streamLines(ctx, root, args, func(line string) {
		if rest, ok := strings.CutPrefix(line, hotspotRecord); ok {
			flush()
			current = current[:0]
			fields := strings.SplitN(rest, hotspotSep, 4)
			if len(fields) != 4 {
				return
			}
			open = true
			author = strings.ToLower(fields[1])
			secs, _ := strconv.ParseInt(fields[2], 10, 64)
			when = time.Unix(secs, 0)
			subject = fields[3]

			return
		}
		if !open || line == "" {
			return
		}
		path, add, del, ok := parseChurnLine(line)
		if !ok {
			return
		}
		entry := numstatLine{path: path, added: add, deleted: del}
		if opt.FollowRenames {
			if oldPath, newPath, renamed := splitRename(path); renamed {
				entry.path, entry.oldPath = newPath, oldPath
			}
		}
		current = append(current, entry)
	})
	if err != nil {
		return ChurnReport{}, err
	}
	flush()

	for _, path := range order {
		acc := files[path]
		acc.Authors = len(acc.authors)
		report.Files = append(report.Files, acc.FileChurn)
	}

	if err := r.fillSizes(ctx, root, report.Files); err != nil {
		return ChurnReport{}, err
	}

	kept := report.Files[:0]
	for _, file := range report.Files {
		if file.Size >= 0 {
			kept = append(kept, file)
		}
	}
	report.Files = kept

	return report, nil
}

// parseChurnLine leest een regel van --numstat: "<toegevoegd>\t<verwijderd>\t<pad>", met "-" voor
// een binair bestand. Een pad tussen aanhalingstekens (git citeert tabs en nieuwe regels) wordt
// zo goed mogelijk uitgepakt.
func parseChurnLine(line string) (path string, added, deleted int, ok bool) {
	a, rest, found := strings.Cut(line, "\t")
	if !found {
		return "", 0, 0, false
	}
	d, path, found := strings.Cut(rest, "\t")
	if !found || path == "" {
		return "", 0, 0, false
	}
	added, _ = strconv.Atoi(a)
	deleted, _ = strconv.Atoi(d)
	if strings.HasPrefix(path, `"`) {
		if unquoted, err := strconv.Unquote(path); err == nil {
			path = unquoted
		}
	}

	return path, added, deleted, true
}

// fillSizes zet Size van elk bestand: de grootte van de blob op HEAD, of -1 als het er niet meer
// is. Eén `cat-file --batch-check` voor alle bestanden samen.
func (r *Runner) fillSizes(ctx context.Context, root string, files []FileChurn) error {
	var input bytes.Buffer
	index := make([]int, 0, len(files))
	for i, file := range files {
		// Een pad met een nieuwe regel past niet in de invoer; zo'n bestand telt als verdwenen.
		if strings.ContainsAny(file.Path, "\r\n") {
			continue
		}
		input.WriteString("HEAD:" + file.Path + "\n")
		index = append(index, i)
	}
	if input.Len() == 0 {
		return nil
	}

	out, err := r.runEnv(ctx, root, true, input.Bytes(), []string{"cat-file", "--batch-check"}, noLazyFetch)
	if err != nil {
		return err
	}

	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	for n, i := range index {
		if n >= len(lines) {
			break
		}
		// "<hash> blob <grootte>", of "HEAD:<pad> missing".
		fields := strings.Fields(lines[n])
		if len(fields) == 3 && fields[1] == "blob" {
			if size, err := strconv.ParseInt(fields[2], 10, 64); err == nil {
				files[i].Size = size
			}
		}
	}

	return nil
}

// streamLines voert git uit en geeft elke regel van stdout aan onLine, terwijl git loopt. Anders
// dan Read bewaart het de uitvoer niet: een lange geschiedenis kost geen geheugen. Stopt ctx, dan
// stopt git en is de fout die van ctx.
func (r *Runner) streamLines(ctx context.Context, dir string, args []string, onLine func(string)) error {
	binary, err := r.Binary()
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, binary, append(r.baseArgsFor(ctx, dir, true), args...)...)
	cmd.Dir = dir
	cmd.Env = r.environment()
	cmd.SysProcAttr = sysProcAttr()
	cmd.WaitDelay = gitWaitDelay

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}

	started := time.Now()
	if err := cmd.Start(); err != nil {
		r.note(dir, true, args, started, -1, err.Error())

		return fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), maxHotspotLine)
	for scanner.Scan() {
		onLine(strings.TrimSuffix(scanner.Text(), "\r"))
	}
	scanErr := scanner.Err()
	if scanErr != nil {
		// Een te lange regel: de rest van de uitvoer legen, anders wacht git op een volle pijp.
		_, _ = io.Copy(io.Discard, stdout)
	}

	waitErr := cmd.Wait()
	if ctxErr := ctx.Err(); ctxErr != nil {
		r.note(dir, true, args, started, -1, ctxErr.Error())

		return ctxErr
	}
	if scanErr != nil {
		r.note(dir, true, args, started, -1, scanErr.Error())

		return scanErr
	}
	if waitErr != nil {
		text := message(stderr.Bytes(), nil)
		code := -1
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			code = exitErr.ExitCode()
			r.note(dir, true, args, started, code, text)

			return &Error{Args: args, ExitCode: code, Stderr: text}
		}
		r.note(dir, true, args, started, code, waitErr.Error())

		return fmt.Errorf("git %s: %w", strings.Join(args, " "), waitErr)
	}
	r.note(dir, true, args, started, 0, "")

	return nil
}

// numstatLine is één regel van --numstat. oldPath is gevuld bij een hernoeming, en path is dan de nieuwe naam.
type numstatLine struct {
	path, oldPath  string
	added, deleted int
}

// splitRename leest het pad van een hernoeming zoals --numstat het schrijft: "oud => nieuw", of
// "voor/{oud => nieuw}/na" als een deel gelijk blijft. Een gewoon pad geeft renamed false.
func splitRename(spec string) (oldPath, newPath string, renamed bool) {
	open := strings.Index(spec, "{")
	closing := strings.LastIndex(spec, "}")
	if open >= 0 && closing > open {
		inner := spec[open+1 : closing]
		before, after, found := strings.Cut(inner, " => ")
		if !found {
			return "", "", false
		}
		prefix, suffix := spec[:open], spec[closing+1:]
		join := func(middle string) string {
			// Een leeg deel ("{ => sub}") laat een dubbele slash achter.
			return strings.ReplaceAll(prefix+middle+suffix, "//", "/")
		}

		return join(before), join(after), true
	}

	before, after, found := strings.Cut(spec, " => ")
	if !found {
		return "", "", false
	}

	return before, after, true
}

// resolveMoved volgt een pad langs de hernoemingen naar het pad waaronder het bestand nu leeft.
func resolveMoved(movedTo map[string]string, path string) string {
	// Een hernoeming kan een keten zijn (a -> b -> c); de grens voorkomt een eindeloze lus bij een kring.
	for range len(movedTo) + 1 {
		next, ok := movedTo[path]
		if !ok || next == path {
			break
		}
		path = next
	}

	return path
}
