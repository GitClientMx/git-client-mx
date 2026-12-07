package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"strconv"
	"strings"
)

// Het lezen van dekkingsrapporten (dekking van de diff, nice 103): de coverprofile van Go, lcov en de
// coverage-final.json van istanbul (ook wat de v8-provider van Vitest zo schrijft). Zuivere functies.
//
// De paden in een rapport zijn onbetrouwbare invoer: de branch bepaalt wat het testcommando schrijft.
// Daarom opent de app nooit een bestand dat een rapport noemt. Een pad wordt alleen als tekst
// vergeleken met de bestanden die git in de diff kent.

// De formaten die de app kent.
const (
	coverageGo       = "go"
	coverageLcov     = "lcov"
	coverageIstanbul = "istanbul"
)

// coverageSpan is een stuk van een bestand dat het rapport kent, van de eerste tot en met de laatste
// regel, en of een test het uitvoerde. lcov en istanbul geven spans van één regel.
type coverageSpan struct {
	from, to int
	hit      bool
}

// coverageData zijn de spans per bestand, op de naam die het rapport gebruikt.
type coverageData struct {
	format string
	files  map[string][]coverageSpan
}

var errUnknownCoverage = errors.New("not a Go cover profile, an lcov file or an istanbul coverage-final.json")

// parseCoverage herkent het formaat aan de inhoud en leest het.
func parseCoverage(content []byte) (coverageData, error) {
	content = bytes.TrimPrefix(content, []byte{0xEF, 0xBB, 0xBF})
	trimmed := bytes.TrimSpace(content)
	switch {
	case bytes.HasPrefix(trimmed, []byte("mode:")):
		return parseGoCover(string(trimmed))
	case bytes.HasPrefix(trimmed, []byte("{")):
		return parseIstanbul(trimmed)
	case bytes.HasPrefix(trimmed, []byte("SF:")) || bytes.HasPrefix(trimmed, []byte("TN:")):
		return parseLcov(string(trimmed))
	}

	return coverageData{}, errUnknownCoverage
}

// parseGoCover leest regels als "module/pkg/file.go:3.14,5.2 1 0": van regel.kolom tot regel.kolom,
// het aantal statements en hoe vaak ze liepen.
func parseGoCover(text string) (coverageData, error) {
	data := coverageData{format: coverageGo, files: map[string][]coverageSpan{}}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		colon := strings.LastIndexByte(line, ':')
		if colon <= 0 {
			return coverageData{}, errUnknownCoverage
		}
		fields := strings.Fields(line[colon+1:])
		if len(fields) != 3 {
			return coverageData{}, errUnknownCoverage
		}
		start, end, ok := strings.Cut(fields[0], ",")
		from, errFrom := leadingLine(start)
		to, errTo := leadingLine(end)
		count, errCount := strconv.ParseUint(fields[2], 10, 64)
		if !ok || errFrom != nil || errTo != nil || errCount != nil || from < 1 || to < from {
			return coverageData{}, errUnknownCoverage
		}
		// Een blok zonder statements, zoals een lege functie, zegt niets over de regels.
		if fields[1] == "0" {
			continue
		}
		name := line[:colon]
		data.files[name] = append(data.files[name], coverageSpan{from: from, to: to, hit: count > 0})
	}

	return data, nil
}

// leadingLine is het regelnummer uit "12.3".
func leadingLine(position string) (int, error) {
	line, _, _ := strings.Cut(position, ".")

	return strconv.Atoi(line)
}

// parseLcov leest de SF- en DA-regels.
func parseLcov(text string) (coverageData, error) {
	data := coverageData{format: coverageLcov, files: map[string][]coverageSpan{}}
	name := ""
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "SF:"):
			name = strings.TrimPrefix(line, "SF:")
			if _, ok := data.files[name]; !ok {
				data.files[name] = []coverageSpan{}
			}
		case line == "end_of_record":
			name = ""
		case strings.HasPrefix(line, "DA:") && name != "":
			number, rest, ok := strings.Cut(strings.TrimPrefix(line, "DA:"), ",")
			hits, _, _ := strings.Cut(rest, ",")
			at, errAt := strconv.Atoi(number)
			count, errCount := strconv.ParseFloat(hits, 64)
			if !ok || errAt != nil || errCount != nil || at < 1 {
				return coverageData{}, errUnknownCoverage
			}
			data.files[name] = append(data.files[name], coverageSpan{from: at, to: at, hit: count > 0})
		}
	}

	return data, nil
}

// parseIstanbul leest per bestand statementMap en s. Een statement telt op zijn eerste regel, zoals
// istanbul zelf de regeldekking telt.
func parseIstanbul(content []byte) (coverageData, error) {
	var report map[string]struct {
		Path         string `json:"path"`
		StatementMap map[string]struct {
			Start struct {
				Line int `json:"line"`
			} `json:"start"`
		} `json:"statementMap"`
		S map[string]float64 `json:"s"`
	}
	if err := json.Unmarshal(content, &report); err != nil {
		return coverageData{}, errUnknownCoverage
	}

	data := coverageData{format: coverageIstanbul, files: map[string][]coverageSpan{}}
	for key, file := range report {
		if file.StatementMap == nil {
			return coverageData{}, errUnknownCoverage
		}
		name := file.Path
		if name == "" {
			name = key
		}
		spans := make([]coverageSpan, 0, len(file.StatementMap))
		for id, statement := range file.StatementMap {
			if statement.Start.Line < 1 {
				continue
			}
			spans = append(spans, coverageSpan{from: statement.Start.Line, to: statement.Start.Line, hit: file.S[id] > 0})
		}
		data.files[name] = spans
	}

	return data, nil
}

// trialCopyMarker staat in elk pad van een kopie van de proef-merge in WSL (wslTrialCopies).
const trialCopyMarker = "/git-client-mx/trials/"

// coverageFileName maakt van een naam uit een lcov- of istanbul-rapport het pad in de repository,
// of leeg als dat er geen is. roots zijn de mappen waarin het commando draaide (met schuine strepen),
// report het pad van het rapport in de repository, en known de bestanden die de branch veranderde.
// Een relatief pad is dat vanaf de map van het rapport of een map erboven (de root van Vitest).
func coverageFileName(name, report string, roots []string, known func(string) bool) string {
	name = strings.ReplaceAll(name, `\`, "/")
	absolute := strings.HasPrefix(name, "/") || (len(name) > 2 && name[1] == ':' && name[2] == '/')
	if absolute {
		inside, ok := insideRun(path.Clean(name), roots)
		if !ok || !known(inside) {
			return ""
		}

		return inside
	}

	for dir := path.Dir(report); ; dir = path.Dir(dir) {
		candidate := path.Join(dir, name)
		if known(candidate) {
			return candidate
		}
		if dir == "." {
			return ""
		}
	}
}

// insideRun is het deel van het absolute pad name onder een van de mappen waarin getest is.
func insideRun(name string, roots []string) (string, bool) {
	for _, root := range roots {
		prefix := strings.TrimSuffix(root, "/") + "/"
		// Windows-paden vergelijken zonder op hoofdletters te letten.
		windows := len(prefix) > 1 && prefix[1] == ':'
		if len(name) > len(prefix) && (name[:len(prefix)] == prefix || windows && strings.EqualFold(name[:len(prefix)], prefix)) {
			return name[len(prefix):], true
		}
	}
	// In WSL draait het commando in een kopie met een eigen naam onder wslTrialCopies.
	if _, after, ok := strings.Cut(name, trialCopyMarker); ok {
		if _, inside, ok := strings.Cut(after, "/"); ok {
			return inside, true
		}
	}

	return "", false
}
