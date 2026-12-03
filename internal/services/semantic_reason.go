package services

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// De zin bij een semantische waarschuwing (roadmap 81): "one removes or renames Foo, two uses it".
// Hij komt uit de twee diffs sinds het afsplitspunt, zonder parser: een naam die de ene kant uit
// zijn regels haalde (voorkomt in verwijderde regels en nergens in toegevoegde) en die de andere
// kant in toegevoegde regels gebruikt. Het is een aanwijzing bij een bouw die al faalde, geen
// bewijs; een naam die op beide kanten alleen in een commentaar staat, kan ook meetellen.

const (
	// maxReasonDiff is de grootste diff per kant die de zin leest; daarboven blijft de zin weg.
	maxReasonDiff = 2 << 20
	// maxReasonNames is hoeveel namen de zin noemt.
	maxReasonNames = 3
	// minNameLength: kortere woorden (i, err, ok) zijn geen aanwijzing.
	minNameLength = 3
)

var (
	// identifier is een naam zoals talen die schrijven.
	identifier = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]{2,}`)
	// keywords zijn woorden die in bijna elke diff voorkomen en dus niets zeggen.
	keywords = map[string]bool{
		"func": true, "return": true, "const": true, "package": true, "import": true, "string": true, "error": true, "bool": true,
		"true": true, "false": true, "nil": true, "null": true, "this": true, "self": true, "else": true, "type": true, "struct": true,
		"interface": true, "var": true, "let": true, "class": true, "public": true, "private": true, "protected": true,
		"static": true, "void": true, "int": true, "undefined": true, "export": true, "default": true, "function": true,
		"await": true, "async": true, "from": true, "with": true, "that": true, "then": true, "when": true, "for": true,
		"range": true, "err": true, "ctx": true, "req": true, "res": true, "msg": true, "the": true, "and": true, "not": true, "break": true, "continue": true, "switch": true, "case": true, "defer": true, "context": true,
	}
)

// nameUse is waar een naam in een diff staat: het eerste bestand.
type nameUse map[string]string

// diffNames leest uit een unified diff de namen in verwijderde en in toegevoegde regels, elk met
// het bestand waar ze het eerst staan. Binaire delen en kopregels tellen niet.
func diffNames(patch []byte) (removed, added nameUse) {
	removed, added = nameUse{}, nameUse{}

	scanner := bufio.NewScanner(bytes.NewReader(patch))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	file := ""
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(line, "+++ "), "b/")
		case strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "diff "), strings.HasPrefix(line, "index "):
			continue
		case strings.HasPrefix(line, "-"):
			collectNames(removed, line[1:], file)
		case strings.HasPrefix(line, "+"):
			collectNames(added, line[1:], file)
		}
	}

	return removed, added
}

// collectNames zet de namen van line in uses, als ze er nog niet staan.
func collectNames(uses nameUse, line, file string) {
	for _, name := range identifier.FindAllString(line, -1) {
		if keywords[strings.ToLower(name)] || len(name) < minNameLength {
			continue
		}
		if _, ok := uses[name]; !ok {
			uses[name] = file
		}
	}
}

// goneAndUsed zijn de namen die de ene kant uit zijn regels haalde (patchGone) en de andere in
// nieuwe regels gebruikt (patchUsed), alfabetisch, met per naam het bestand van de gebruiker.
func goneAndUsed(patchGone, patchUsed []byte) (names, files []string) {
	removed, added := diffNames(patchGone)
	_, used := diffNames(patchUsed)

	for name := range removed {
		if _, still := added[name]; still {
			continue
		}
		if _, ok := used[name]; ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		files = append(files, used[name])
	}

	return names, files
}

// semanticReason is de zin bij een paar dat samen niet bouwt, uit de diffs van beide kanten sinds
// hun afsplitspunt; leeg als geen van beide richtingen een naam oplevert.
func semanticReason(first, second SemanticSide, diffFirst, diffSecond []byte) string {
	for _, direction := range []struct {
		gone, user SemanticSide
		goneDiff   []byte
		userDiff   []byte
	}{
		{first, second, diffFirst, diffSecond},
		{second, first, diffSecond, diffFirst},
	} {
		names, files := goneAndUsed(direction.goneDiff, direction.userDiff)
		if len(names) == 0 {
			continue
		}

		shown := names[:min(len(names), maxReasonNames)]
		text := direction.gone.Name + " removes or renames " + strings.Join(shown, ", ")
		if len(names) > len(shown) {
			text += " and more"
		}

		return text + ", and " + direction.user.Name + " uses " + pronoun(len(shown)) + " in new lines (" + files[0] + ")"
	}

	return ""
}

func pronoun(count int) string {
	if count == 1 {
		return "it"
	}

	return "them"
}

// reasonFor leest de twee diffs sinds het afsplitspunt van het paar en maakt er de zin van. Wat
// niet te lezen is, geeft een lege zin: de waarschuwing blijft dan zoals hij was.
func reasonFor(ctx context.Context, runner *git.Runner, root string, pair *semanticPair) string {
	base, err := runner.MergeBase(ctx, root, pair.headA, pair.headB)
	if err != nil {
		return ""
	}
	diffA, err := runner.DiffPatch(ctx, root, base, pair.headA, maxReasonDiff)
	if err != nil {
		return ""
	}
	diffB, err := runner.DiffPatch(ctx, root, base, pair.headB, maxReasonDiff)
	if err != nil {
		return ""
	}

	return semanticReason(pair.first, pair.second, diffA, diffB)
}

// SuggestBuildCommand stelt een controlecommando voor uit de projectbestanden in de hoofdwerkmap
// van de repository in root: go.mod geeft `go build ./...`, Cargo.toml `cargo check`, en
// package.json het build-script, anders het typecheck-script. Leeg als niets past; er wordt niets
// bewaard en niets gedraaid.
func (s *SemanticService) SuggestBuildCommand(ctx context.Context, root string) (string, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return "", err
	}

	return suggestBuildCommand(main), nil
}

// suggestBuildCommand kiest het commando voor de projectbestanden in dir. Een Go-module wint van
// een frontend in een submap: de basis van de repository is wat de controle bouwt.
func suggestBuildCommand(dir string) string {
	has := func(name string) bool {
		info, err := os.Stat(filepath.Join(dir, name))

		return err == nil && !info.IsDir()
	}

	switch {
	case has("go.mod"):
		return "go build ./..."
	case has("Cargo.toml"):
		return "cargo check"
	case has("package.json"):
		raw, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil {
			return ""
		}
		var manifest struct {
			Scripts map[string]string `json:"scripts"`
		}
		if json.Unmarshal(raw, &manifest) != nil {
			return ""
		}
		for _, script := range []string{"build", "typecheck", "type-check", "tsc"} {
			if _, ok := manifest.Scripts[script]; ok {
				return "npm run " + script
			}
		}
	}

	return ""
}
