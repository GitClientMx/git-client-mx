package services

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Repository tour (ROADMAP 79, vervolg): het voorstel als diff op ARCHITECTURE.md, de melding dat de kaart in dat
// bestand verouderd is, en welke bestanden vaak samen met een bestand veranderen. De app schrijft zelf nooit naar
// ARCHITECTURE.md, net als bij Suggest rules (62): het voorstel is een diff die de gebruiker leest en zelf overneemt.

// Wat de kaart in ARCHITECTURE.md herkenbaar maakt, en wanneer hij verouderd heet.
const (
	// ArchitectureFile is het bestand waarvoor de kaart een voorstel doet.
	ArchitectureFile = "ARCHITECTURE.md"
	// tourMarkEnd sluit het stuk af dat de app beheert; wat erbuiten staat blijft van de gebruiker.
	tourMarkEnd = "<!-- map-from-history:end -->"
	// staleCommits en staleDays: zoveel commits of dagen na het maken heet de kaart verouderd.
	staleCommits = 50
	staleDays    = 30

	// Per bestand: zoveel commits van het bestand worden bekeken, zoveel bestanden in een commit tellen
	// nog mee (daarboven is het een opruiming), zoveel gezamenlijke commits zijn nodig en zoveel
	// bestanden worden genoemd.
	tourFileCommits = 300
	tourFileBulk    = 40
	tourFileMin     = 3
	tourFilePartner = 5
)

// tourMarkStart opent het stuk; commit en datum erin zijn waaruit de verouderingsmelding rekent.
var tourMarkStart = regexp.MustCompile(`^<!-- map-from-history:start commit=([0-9a-f]{7,64}) date=(\d{4}-\d{2}-\d{2}) -->\s*$`)

// TourMapStatus zegt of ARCHITECTURE.md een kaart van de app bevat, en hoe oud die is.
type TourMapStatus struct {
	File string `json:"file"`
	// Exists: het bestand is er; HasMap: het bevat een kaart van de app.
	Exists bool `json:"exists"`
	HasMap bool `json:"hasMap"`
	// Commit en Date zijn wanneer de kaart is gemaakt. Behind is het aantal commits op HEAD sinds die commit, -1 als
	// die commit niet (meer) in de geschiedenis staat. Days is zijn leeftijd.
	Commit string `json:"commit"`
	Date   string `json:"date"`
	Behind int    `json:"behind"`
	Days   int    `json:"days"`
	// Stale: de kaart is te oud, of de commit is weg; tijd voor een nieuw voorstel.
	Stale bool `json:"stale"`
}

// TourProposal is het voorstel voor ARCHITECTURE.md: een diff die de app nooit zelf toepast.
type TourProposal struct {
	File string `json:"file"`
	// Diff is een unified diff; leeg als het bestand al precies zo is (zelfde HEAD, zelfde dag).
	Diff string `json:"diff"`
	// Section is het stuk dat de diff toevoegt of vervangt, om te kopiëren.
	Section string        `json:"section"`
	Status  TourMapStatus `json:"status"`
}

// TourCoFile is een bestand dat vaak in dezelfde commits veranderde als een ander.
type TourCoFile struct {
	Path    string `json:"path"`
	Commits int    `json:"commits"`
}

// MapStatus leest ARCHITECTURE.md in root en zegt of de kaart erin verouderd is. Zonder bestand of zonder kaart
// is er niets om te melden. Het verandert niets.
func (s *TourService) MapStatus(ctx context.Context, root string) (TourMapStatus, error) {
	if err := s.workspace.require(root); err != nil {
		return TourMapStatus{}, err
	}

	current, exists := readArchitecture(root)

	return s.mapStatus(ctx, root, current, exists), nil
}

func (s *TourService) mapStatus(ctx context.Context, root, current string, exists bool) TourMapStatus {
	status := TourMapStatus{File: ArchitectureFile, Exists: exists}
	if !exists {
		return status
	}

	start, _, ok := findTourSection(splitKeepEOL(current))
	if !ok {
		return status
	}

	match := tourMarkStart.FindStringSubmatch(strings.TrimRight(splitKeepEOL(current)[start], "\r\n"))
	status.HasMap = true
	status.Commit, status.Date = match[1], match[2]

	if made, err := time.ParseInLocation(time.DateOnly, status.Date, time.Local); err == nil {
		status.Days = max(0, int(time.Since(made).Hours()/24))
	}

	status.Behind = -1
	if git.ValidHash(status.Commit) {
		out, err := s.workspace.git.Read(ctx, root, "rev-list", "--count", status.Commit+"..HEAD")
		if n, convErr := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && convErr == nil {
			status.Behind = n
		}
	}
	status.Stale = status.Behind < 0 || status.Behind >= staleCommits || status.Days >= staleDays

	return status
}

// Propose maakt de kaart van query en daarvan het voorstel voor ARCHITECTURE.md in root: de kaart komt tussen twee
// markeringen, onderaan een bestaand bestand of vervangend voor een eerdere kaart; de rest van het bestand blijft
// zoals het is. De app schrijft niets.
func (s *TourService) Propose(ctx context.Context, root string, query TourQuery) (TourProposal, error) {
	tour, err := s.Tour(ctx, root, query)
	if err != nil {
		return TourProposal{}, err
	}

	current, exists := readArchitecture(root)
	section := tourSection(tour, strings.Contains(current, "\r\n"))
	updated := withTourSection(current, section)

	return TourProposal{
		File:    ArchitectureFile,
		Diff:    unifiedDiff(ArchitectureFile, current, updated),
		Section: strings.ReplaceAll(section, "\r\n", "\n"),
		Status:  s.mapStatus(ctx, root, current, exists),
	}, nil
}

// FileCoChange geeft de bestanden die in minstens tourFileMin commits samen met path veranderden en nu nog bestaan,
// de meeste commits eerst. Opruimingen (commits met meer dan tourFileBulk bestanden) tellen niet mee.
func (s *TourService) FileCoChange(ctx context.Context, root, path string) ([]TourCoFile, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}
	if err := validPath(path); err != nil {
		return nil, err
	}

	runner := s.workspace.git
	// Eerst de commits die path raakten, dan alle bestanden van die commits: met een pad achter `log --name-only`
	// toont git alleen dat pad.
	hashes, err := runner.Read(ctx, root, "log", "-n", strconv.Itoa(tourFileCommits), "--no-merges", "--format=%H", "HEAD", "--", path)
	if err != nil {
		return nil, toError(err)
	}
	if len(bytes.TrimSpace(hashes)) == 0 {
		return []TourCoFile{}, nil
	}
	out, err := runner.RunInput(ctx, root, hashes, "log", "--no-walk=unsorted", "--stdin", "--name-only", "-z", "--format=%x01")
	if err != nil {
		return nil, toError(err)
	}

	counts := map[string]int{}
	for _, commit := range bytes.Split(out, []byte{1}) {
		var names []string
		for _, name := range strings.Split(string(commit), "\x00") {
			if name = strings.Trim(name, "\n"); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > tourFileBulk {
			continue
		}
		for _, name := range names {
			if name != path {
				counts[name]++
			}
		}
	}

	var candidates []string
	for name, n := range counts {
		if n >= tourFileMin {
			candidates = append(candidates, name)
		}
	}
	// Alleen wat nu nog bestaat: een bestand dat weg is, helpt niemand die de code leest.
	candidates = existingAtHead(ctx, runner, root, candidates)

	files := make([]TourCoFile, 0, len(candidates))
	for _, name := range candidates {
		files = append(files, TourCoFile{Path: name, Commits: counts[name]})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].Commits != files[j].Commits {
			return files[i].Commits > files[j].Commits
		}

		return files[i].Path < files[j].Path
	})

	return files[:min(len(files), tourFilePartner)], nil
}

// existingAtHead houdt van names de bestanden over die op HEAD bestaan. Bij een fout blijft de lijst zoals hij was.
func existingAtHead(ctx context.Context, runner *git.Runner, root string, names []string) []string {
	if len(names) == 0 {
		return names
	}

	args := append([]string{"ls-tree", "-r", "--name-only", "-z", "HEAD", "--"}, names...)
	out, err := runner.Read(ctx, root, args...)
	if err != nil {
		return names
	}

	var present []string
	for _, name := range strings.Split(string(out), "\x00") {
		if name != "" {
			present = append(present, name)
		}
	}

	return present
}

// readArchitecture leest ARCHITECTURE.md in root; exists is false als hij er niet is.
func readArchitecture(root string) (text string, exists bool) {
	data, err := os.ReadFile(filepath.Join(root, ArchitectureFile))
	if err != nil {
		return "", false
	}

	return string(data), true
}

// tourSection is de kaart als stuk voor ARCHITECTURE.md: tussen twee markeringen met de commit en de datum, en met
// de koppen een niveau lager dan in de losse tekst.
func tourSection(tour Tour, crlf bool) string {
	var lines []string

	lines = append(lines, fmt.Sprintf("<!-- map-from-history:start commit=%s date=%s -->", tour.Head, tour.GeneratedAt.Format(time.DateOnly)))
	for _, line := range strings.Split(strings.TrimRight(tour.Markdown, "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			line = "#" + line
		}
		lines = append(lines, line)
	}
	lines = append(lines, tourMarkEnd)

	eol := "\n"
	if crlf {
		eol = "\r\n"
	}

	return strings.Join(lines, eol) + eol
}

// withTourSection zet section in current: een eerdere kaart (van de start- tot de eindmarkering) wordt vervangen,
// anders komt hij onderaan. Een bestand zonder inhoud begint met een kop.
func withTourSection(current, section string) string {
	lines := splitKeepEOL(current)

	if start, end, ok := findTourSection(lines); ok {
		return strings.Join(lines[:start], "") + section + strings.Join(lines[end+1:], "")
	}

	switch {
	case strings.TrimSpace(current) == "":
		eol := "\n"
		if strings.Contains(section, "\r\n") {
			eol = "\r\n"
		}

		return "# Architecture" + eol + eol + section
	case strings.HasSuffix(current, "\n"):
		return current + eolOf(current) + section
	}

	return current + eolOf(current) + eolOf(current) + section
}

func eolOf(text string) string {
	if strings.Contains(text, "\r\n") {
		return "\r\n"
	}

	return "\n"
}

// findTourSection zoekt de eerste kaart van de app: de regel van de startmarkering en die van de eindmarkering. Een
// startmarkering zonder einde telt niet: dan weten we niet wat van de app is.
func findTourSection(lines []string) (start, end int, ok bool) {
	start = slices.IndexFunc(lines, func(line string) bool {
		return tourMarkStart.MatchString(strings.TrimRight(line, "\r\n"))
	})
	if start < 0 {
		return 0, 0, false
	}

	for i := start + 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], "\r\n") == tourMarkEnd {
			return start, i, true
		}
	}

	return 0, 0, false
}

// splitKeepEOL splitst text in regels met hun regeleinde; de laatste mist het als de tekst niet op een regeleinde eindigt.
func splitKeepEOL(text string) []string {
	var lines []string
	for text != "" {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			lines = append(lines, text)

			break
		}
		lines = append(lines, text[:i+1])
		text = text[i+1:]
	}

	return lines
}

// unifiedContext is het aantal regels context rond een wijziging.
const unifiedContext = 3

// unifiedDiff is de unified diff van file van oldText naar newText, als één hunk: wat vooraan en achteraan gelijk
// is, valt weg. Is oldText leeg, dan is het een nieuw bestand. Een laatste regel zonder regeleinde krijgt de
// melding van git. De app voert de diff nooit uit.
func unifiedDiff(file, oldText, newText string) string {
	if oldText == newText {
		return ""
	}

	before, after := splitKeepEOL(oldText), splitKeepEOL(newText)

	prefix := 0
	for prefix < len(before) && prefix < len(after) && before[prefix] == after[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(before)-prefix && suffix < len(after)-prefix && before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}

	ctxBefore := min(prefix, unifiedContext)
	ctxAfter := min(suffix, unifiedContext)
	removed := before[prefix : len(before)-suffix]
	added := after[prefix : len(after)-suffix]

	oldCount := ctxBefore + len(removed) + ctxAfter
	newCount := ctxBefore + len(added) + ctxAfter
	start := prefix - ctxBefore + 1
	oldStart, newStart := start, start
	if oldCount == 0 {
		oldStart--
	}
	if newCount == 0 {
		newStart--
	}

	var b strings.Builder

	if oldText == "" {
		b.WriteString("--- /dev/null\n")
	} else {
		fmt.Fprintf(&b, "--- a/%s\n", file)
	}
	fmt.Fprintf(&b, "+++ b/%s\n@@ -%d,%d +%d,%d @@\n", file, oldStart, oldCount, newStart, newCount)

	write := func(sign string, lines []string) {
		for _, line := range lines {
			b.WriteString(sign + line)
			if !strings.HasSuffix(line, "\n") {
				b.WriteString("\n\\ No newline at end of file\n")
			}
		}
	}
	write(" ", before[prefix-ctxBefore:prefix])
	write("-", removed)
	write("+", added)
	write(" ", before[len(before)-suffix:len(before)-suffix+ctxAfter])

	return b.String()
}
