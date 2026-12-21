package toolchain

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Een deel van de tests draaien ("Run these" bij de diff): voor .NET, Maven, Gradle, pytest en Cargo.
// Go, JavaScript en PHP doet het dossier nog zelf, omdat het daar per module of package.json kijkt.
// Elk commando draait in de hoofdmap, zonder `cd`, in elke shell (ook cmd.exe): daarom gaan alleen
// namen en paden met veilige tekens erin, en alleen tests waarvoor het commando eenduidig is.

var (
	// safeName is een klasse- of bestandsnaam zonder pad: wat als filter of target in een commando mag.
	safeName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// safePath is een pad met / dat zonder aanhalingstekens door elke shell gaat.
	safePath = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]*$`)
	// safeSegment is één map in een Gradle-projectpad.
	safeSegment = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
)

var (
	dotnetExts = []string{".cs", ".fs", ".vb"}
	jvmExts    = []string{".java", ".kt", ".groovy", ".scala"}
)

// Runs zegt of RunTests het testbestand test kan draaien: een pad vanaf de hoofdmap, met /, dat de
// aanroeper al als test herkende. Altijd false voor Go, Node en PHP, en voor een project zonder
// testcommando.
func (p Project) Runs(test string) bool {
	if p.Test == "" || strings.Contains(test, "..") || !safePath.MatchString(test) {
		return false
	}
	ext := path.Ext(test)
	class := strings.TrimSuffix(path.Base(test), ext)

	switch p.Ecosystem {
	case DotNet:
		return slices.Contains(dotnetExts, ext) && safeName.MatchString(class)
	case Maven:
		return slices.Contains(jvmExts, ext) && safeName.MatchString(class) && strings.Contains("/"+test, "/src/test/")
	case Gradle:
		_, ok := gradleTask(test)

		return slices.Contains(jvmExts, ext) && safeName.MatchString(class) && ok
	case Python:
		return ext == ".py"
	case Rust:
		// Alleen integratietests van het pakket in de hoofdmap: tests/<naam>.rs is target <naam>.
		return ext == ".rs" && path.Dir(test) == "tests" && safeName.MatchString(class)
	}

	return false
}

// RunTests is het commando dat alleen tests draait, of leeg als er geen bij zit die Runs kan. De
// volgorde van tests telt niet: hetzelfde stel geeft hetzelfde commando.
func (p Project) RunTests(tests []string) string {
	var runnable []string
	for _, test := range tests {
		if p.Runs(test) && !slices.Contains(runnable, test) {
			runnable = append(runnable, test)
		}
	}
	if len(runnable) == 0 {
		return ""
	}
	slices.Sort(runnable)
	program := strings.TrimSuffix(p.Test, " test")

	switch p.Ecosystem {
	case DotNet:
		// Op de klassenaam met de punt erachter: FooTests. past op Shop.FooTests.Method, niet op FooTestsExtra.
		filters := mapUnique(runnable, func(test string) string { return "FullyQualifiedName~" + className(test) + "." })

		return `dotnet test --filter "` + strings.Join(filters, "|") + `"`
	case Maven:
		// Zonder de vlag faalt een module waarin geen van de klassen staat.
		return program + " test -Dtest=" + strings.Join(mapUnique(runnable, className), ",") + " -Dsurefire.failIfNoSpecifiedTests=false"
	case Gradle:
		// Per (sub)project zijn eigen test-taak met --tests: een filter dat in een project niets vindt, laat die taak falen.
		byTask := map[string][]string{}
		var tasks []string
		for _, test := range runnable {
			task, _ := gradleTask(test)
			if _, ok := byTask[task]; !ok {
				tasks = append(tasks, task)
			}
			if class := className(test); !slices.Contains(byTask[task], class) {
				byTask[task] = append(byTask[task], class)
			}
		}
		slices.Sort(tasks)
		parts := []string{program}
		for _, task := range tasks {
			parts = append(parts, task)
			for _, class := range byTask[task] {
				parts = append(parts, "--tests", class)
			}
		}

		return strings.Join(parts, " ")
	case Python:
		return p.Test + " " + strings.Join(runnable, " ")
	case Rust:
		parts := []string{"cargo test"}
		for _, name := range mapUnique(runnable, className) {
			parts = append(parts, "--test", name)
		}

		return strings.Join(parts, " ")
	}

	return ""
}

// gradleTask is de test-taak van het (sub)project van een test onder src/test/: ":test" in de
// hoofdmap, ":app:test" voor app/src/test/... Gradle noemt een subproject naar zijn map; een project
// met een andere naam in settings.gradle valt hier dus mis, en dan meldt Gradle dat de taak niet bestaat.
func gradleTask(test string) (string, bool) {
	index := strings.Index("/"+test, "/src/test/")
	if index < 0 {
		return "", false
	}
	dir := strings.Trim(test[:index], "/")
	if dir == "" {
		return ":test", true
	}
	segments := strings.Split(dir, "/")
	for _, segment := range segments {
		if !safeSegment.MatchString(segment) {
			return "", false
		}
	}

	return ":" + strings.Join(segments, ":") + ":test", true
}

// className is de naam van het bestand zonder map en extensie: de klasse in Java, C# en Kotlin.
func className(test string) string {
	return strings.TrimSuffix(path.Base(test), path.Ext(test))
}

// mapUnique past f toe op elk element en laat dubbele uitkomsten weg, in volgorde.
func mapUnique(items []string, f func(string) string) []string {
	var out []string
	for _, item := range items {
		if value := f(item); !slices.Contains(out, value) {
			out = append(out, value)
		}
	}

	return out
}
