package osv

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"git-client-mx/internal/registry"
)

// Versies vergelijken zoals het ecosysteem dat doet. Wat niet te lezen is, levert nooit "niet
// geraakt" op maar "niet te zeggen".

type verdict int

const (
	miss verdict = iota
	unsure
	hit
)

// version is een gelezen versie. De velden worden in deze volgorde vergeleken.
type version struct {
	epoch   int
	release []int
	// stage is waar de versie staat ten opzichte van de gewone release: eronder of erboven.
	stage int
	// pre zijn de delen van een voorversie.
	pre  []string
	post int
	dev  int
}

const (
	stageDev     = -4
	stageAlpha   = -3
	stageBeta    = -2
	stagePre     = -1
	stageRelease = 0
	stagePatch   = 1
	// Een versie zonder .dev staat boven een met, zonder .post eronder.
	noDev  = math.MaxInt
	noPost = -1
)

var (
	semverPattern = regexp.MustCompile(`^[vV]?(\d+(?:\.\d+){0,3})(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.+-]*)?$`)
	pypiPattern   = regexp.MustCompile(`^v?(?:(\d+)!)?(\d+(?:\.\d+)*)` +
		`(?:[._-]?(a|b|c|rc|alpha|beta|pre|preview)[._-]?(\d*))?` +
		`(-\d+|[._-]?(?:post|rev|r)[._-]?\d*)?` +
		`([._-]?dev[._-]?\d*)?(?:\+[a-z0-9._-]+)?$`)
	composerPattern = regexp.MustCompile(`^v?(\d+(?:\.\d+){0,3})(?:[._-]?(dev|alpha|a|beta|b|rc|patch|pl|p)[.-]?(\d*))?(?:[.-](dev))?(?:\+.*)?$`)
	trailingDigits  = regexp.MustCompile(`\d*$`)
)

// number is een cijferreeks, leeg is nul; wat niet past, telt als heel groot.
func number(text string) int {
	n, err := strconv.Atoi(text)
	if err != nil && text != "" {
		return math.MaxInt - 1
	}

	return n
}

func numbers(text string) []int {
	var release []int
	for part := range strings.SplitSeq(text, ".") {
		release = append(release, number(part))
	}
	for len(release) > 0 && release[len(release)-1] == 0 {
		release = release[:len(release)-1]
	}

	return release
}

// parseVersion leest text; semver zegt dat het bereik SemVer-volgorde vraagt.
func parseVersion(eco registry.Ecosystem, text string, semver bool) (version, bool) {
	parsed := version{post: noPost, dev: noDev}
	if text == "" || len(text) > maxVersion {
		return parsed, false
	}
	switch {
	case !semver && eco == registry.PyPI:
		return parsePyPI(strings.ToLower(text))
	case !semver && eco == registry.Packagist:
		return parseComposer(strings.ToLower(text))
	}
	// NuGet vergelijkt voorversies zonder op hoofdletters te letten.
	if eco == registry.NuGet {
		text = strings.ToLower(text)
	}
	parts := semverPattern.FindStringSubmatch(text)
	if parts == nil {
		return parsed, false
	}
	parsed.release = numbers(parts[1])
	if parts[2] != "" {
		parsed.stage, parsed.pre = stagePre, strings.Split(parts[2], ".")
	}

	return parsed, true
}

// parsePyPI leest een versie volgens PEP 440.
func parsePyPI(text string) (version, bool) {
	parsed := version{post: noPost, dev: noDev}
	parts := pypiPattern.FindStringSubmatch(text)
	if parts == nil {
		return parsed, false
	}
	parsed.epoch, parsed.release = number(parts[1]), numbers(parts[2])
	if parts[5] != "" {
		parsed.post = number(trailingDigits.FindString(parts[5]))
	}
	if parts[6] != "" {
		parsed.dev = number(trailingDigits.FindString(parts[6]))
	}
	switch parts[3] {
	case "a", "alpha":
		parsed.stage = stageAlpha
	case "b", "beta":
		parsed.stage = stageBeta
	case "c", "rc", "pre", "preview":
		parsed.stage = stagePre
	default:
		// Alleen .dev, zonder voorversie of post, staat onder de alpha's.
		if parsed.dev != noDev && parsed.post == noPost {
			parsed.stage = stageDev
		}
	}
	if parts[3] != "" {
		parsed.pre = []string{strconv.Itoa(number(parts[4]))}
	}

	return parsed, true
}

// parseComposer leest een versie zoals Composer die ordent: dev, alpha, beta, RC, gewoon, patch.
func parseComposer(text string) (version, bool) {
	parsed := version{post: noPost, dev: noDev}
	parts := composerPattern.FindStringSubmatch(text)
	if parts == nil {
		return parsed, false
	}
	parsed.release = numbers(parts[1])
	switch parts[2] {
	case "":
		parsed.stage = stageRelease
	case "dev":
		parsed.stage = stageDev
	case "alpha", "a":
		parsed.stage = stageAlpha
	case "beta", "b":
		parsed.stage = stageBeta
	case "rc":
		parsed.stage = stagePre
	default:
		parsed.stage = stagePatch
	}
	if parts[2] != "" {
		parsed.pre = []string{strconv.Itoa(number(parts[3]))}
	}
	if parts[4] != "" {
		parsed.dev = 0
	}

	return parsed, true
}

// compareIdentifier vergelijkt twee delen van een voorversie volgens SemVer: getallen als getal en
// onder de woorden.
func compareIdentifier(a, b string) int {
	x, errA := strconv.Atoi(a)
	y, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil:
		return cmp.Compare(x, y)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	}

	return cmp.Compare(a, b)
}

func compare(a, b version) int {
	return cmp.Or(
		cmp.Compare(a.epoch, b.epoch),
		slices.Compare(a.release, b.release),
		cmp.Compare(a.stage, b.stage),
		slices.CompareFunc(a.pre, b.pre, compareIdentifier),
		cmp.Compare(a.post, b.post),
		cmp.Compare(a.dev, b.dev),
	)
}

// judge zegt of found geldt voor de versie text; leeg is onbekend.
func judge(eco registry.Ecosystem, found entry, text string) verdict {
	if slices.ContainsFunc(found.Ranges, everyVersion) {
		return hit
	}
	// Zonder versie, of zonder bereik en lijst (alleen commits), is er niets te zeggen.
	if text == "" || (len(found.Ranges) == 0 && len(found.Versions) == 0) {
		return unsure
	}
	if listed(eco, found.Versions, text) {
		return hit
	}
	result := miss
	for _, ranged := range found.Ranges {
		result = max(result, within(eco, ranged, text))
	}

	return result
}

// everyVersion zegt of het bereik alle versies raakt, zoals bij een kwaadaardig pakket.
func everyVersion(ranged span) bool {
	return len(ranged.Events) == 1 && ranged.Events[0] == [2]string{"introduced", "0"}
}

func listed(eco registry.Ecosystem, versions []string, text string) bool {
	want, ok := parseVersion(eco, text, false)

	return slices.ContainsFunc(versions, func(candidate string) bool {
		if strings.EqualFold(strings.TrimPrefix(candidate, "v"), strings.TrimPrefix(text, "v")) {
			return true
		}
		have, readable := parseVersion(eco, candidate, false)

		return ok && readable && compare(want, have) == 0
	})
}

// event is een gebeurtenis in een bereik; start is "introduced: 0", vóór elke versie.
type event struct {
	kind  string
	start bool
	at    version
}

func compareEvents(a, b event) int {
	switch {
	case a.start && b.start:
		return 0
	case a.start:
		return -1
	case b.start:
		return 1
	}

	return compare(a.at, b.at)
}

// within is het algoritme van het OSV-schema voor één bereik: de gebeurtenissen op volgorde aflopen.
func within(eco registry.Ecosystem, ranged span, text string) verdict {
	semver := ranged.Type == "SEMVER"
	want, ok := parseVersion(eco, text, semver)
	if !ok {
		return unsure
	}

	var events []event
	var limits []version
	for _, raw := range ranged.Events {
		one := event{kind: raw[0], start: raw[0] == "introduced" && raw[1] == "0"}
		if raw[0] == "limit" && raw[1] == "*" {
			continue
		}
		if !one.start {
			if one.at, ok = parseVersion(eco, raw[1], semver); !ok {
				return unsure
			}
		}
		if raw[0] == "limit" {
			limits = append(limits, one.at)
		} else {
			events = append(events, one)
		}
	}
	if len(limits) > 0 && !slices.ContainsFunc(limits, func(limit version) bool { return compare(want, limit) < 0 }) {
		return miss
	}
	slices.SortStableFunc(events, compareEvents)

	result := miss
	for _, one := range events {
		switch {
		case one.kind == "introduced" && (one.start || compare(want, one.at) >= 0):
			result = hit
		case one.kind == "fixed" && compare(want, one.at) >= 0:
			result = miss
		case one.kind == "last_affected" && compare(want, one.at) > 0:
			result = miss
		}
	}

	return result
}
