package toolchain

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"git-client-mx/internal/textutil"
)

// Fouten met een stacktrace herkennen in de uitvoer van een programma (de terminal van "Try this
// branch", een testrun): een uitzondering van .NET, de JVM of Node, een panic van Go of Rust, een
// Traceback van Python. Taalneutraal: het kijkt naar de vorm van de tekst, niet naar het project. Wat
// het niet herkent, blijft gewone uitvoer; het raadt niet.

// Language is de taal waarvan een stacktrace de vorm heeft. De JVM-talen (Java, Kotlin, Scala) delen
// één vorm.
type Language string

// De talen die Faults herkent.
const (
	LangDotNet Language = "dotnet"
	LangJVM    Language = "jvm"
	LangGo     Language = "go"
	LangPython Language = "python"
	LangRust   Language = "rust"
	LangNode   Language = "node"
)

const (
	// maxFaults is hoeveel verschillende fouten Faults hoogstens geeft.
	maxFaults = 50
	// maxFrames is hoeveel regels van de stack een fout hoogstens bewaart, de binnenste eerst.
	maxFrames = 20
	// maxMessage is hoeveel tekens van de melding blijven.
	maxMessage = 500
	// maxGap is hoeveel regels melding er tussen de kop en de eerste stackregel mogen staan.
	maxGap = 3
)

// Frame is één plek in de stack.
type Frame struct {
	Function string `json:"function"`
	// File is het pad zoals de uitvoer het noemt; leeg als de stack het niet weet (Native Method).
	File string `json:"file"`
	// Line is 0 als het onbekend is.
	Line int `json:"line"`
}

// Fault is een fout met stacktrace.
type Fault struct {
	Language Language `json:"language"`
	// Message is de kop: het type met de melding, zoals "System.NullReferenceException: Object
	// reference not set to an instance of an object." of "panic: runtime error: index out of range".
	Message string `json:"message"`
	// Frames is de stack, de binnenste plek eerst. Bij Rust alleen de plek van de panic.
	Frames []Frame `json:"frames"`
	// Count is hoe vaak dezelfde fout (melding en binnenste plek) in de uitvoer stond.
	Count int `json:"count"`
}

var (
	ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)

	// exceptionHead is de kop van een uitzondering in .NET, de JVM en Node: een type dat eindigt op Exception, Error
	// of Throwable, met een melding erachter. Met de voorvoegsels die .NET en Java ervoor zetten.
	exceptionHead = regexp.MustCompile(`^(?:Unhandled [Ee]xception\.\s+|Exception in thread "[^"]*"\s+|Uncaught\s+)?` +
		`((?:[A-Za-z_$][\w$]*\.)*[A-Za-z_$][\w$]*(?:Exception|Error|Throwable|Failure))(?:: (.*))?$`)
	// javaFrame: "\tat shop.Cart.total(Cart.java:42)", met tussen haakjes een bronbestand van de JVM, Native Method of
	// Unknown Source. Zo is "at Shop.Cart.Total()" van .NET geen Java.
	javaFrame = regexp.MustCompile(`^\s+at ([\w$.<>/\-]+)\(((?:[\w$.\-]+\.(?:java|kt|kts|scala|groovy|clj)|Unknown Source)(?::\d+)?|Native Method)\)$`)
	// nodeFrame: "    at total (/app/src/cart.js:12:5)" of "    at /app/src/cart.js:12:5".
	nodeFrame = regexp.MustCompile(`^\s+at (?:(.+?) \()?((?:[A-Za-z]:)?[^():]+):(\d+):(\d+)\)?$`)
	// dotnetFrame: "   at Shop.Pricing.Vat(Order o) in C:\src\Pricing.cs:line 42"; zonder pdb zonder " in ...". De
	// functie heeft altijd haakjes, zodat "at least" in gewone tekst geen stackregel is.
	dotnetFrame = regexp.MustCompile(`^\s+at ([^\s(]+\(.*?\))(?: in (.+):line (\d+))?$`)

	goPanic     = regexp.MustCompile(`^(?:panic|fatal error): .+`)
	goFunction  = regexp.MustCompile(`^\S.*\(.*\)$`)
	goFileLine  = regexp.MustCompile(`^\s+(.+\.go):(\d+)(?: \+0x[0-9a-f]+)?$`)
	pyFrame     = regexp.MustCompile(`^\s+File "(.+)", line (\d+)(?:, in (.+))?$`)
	pyMessage   = regexp.MustCompile(`^[A-Za-z_][\w.]*(?::.*)?$`)
	rustPanic   = regexp.MustCompile(`^thread '([^']*)' panicked at (.+):(\d+):(\d+):$`)
	rustPanicV1 = regexp.MustCompile(`^thread '([^']*)' panicked at '(.*)', (.+):(\d+):(\d+)$`)
)

// Faults geeft de fouten met een stacktrace in output, in de volgorde van hun eerste keer; dezelfde
// fout telt op in Count. Kleurcodes en \r tellen niet mee.
func Faults(output string) []Fault {
	lines := strings.Split(strings.ReplaceAll(ansi.ReplaceAllString(output, ""), "\r", ""), "\n")

	var faults []Fault
	index := map[string]int{}
	for i := 0; i < len(lines); {
		fault, next, ok := faultAt(lines, i)
		if !ok {
			i++

			continue
		}
		i = next
		fault.Message = textutil.Clip(strings.TrimSpace(fault.Message), maxMessage)
		if len(fault.Frames) > maxFrames {
			fault.Frames = fault.Frames[:maxFrames]
		}
		key := string(fault.Language) + "\x00" + fault.Message
		if len(fault.Frames) > 0 {
			key += "\x00" + fault.Frames[0].File + ":" + strconv.Itoa(fault.Frames[0].Line)
		}
		if at, seen := index[key]; seen {
			faults[at].Count++

			continue
		}
		if len(faults) == maxFaults {
			continue
		}
		fault.Count = 1
		index[key] = len(faults)
		faults = append(faults, fault)
	}

	return faults
}

// faultAt probeert bij regel i een fout te lezen; next is de eerste regel erna.
func faultAt(lines []string, i int) (fault Fault, next int, ok bool) {
	line := lines[i]
	switch {
	case strings.TrimSpace(line) == "Traceback (most recent call last):":
		return pythonFault(lines, i)
	case goPanic.MatchString(line):
		return goFault(lines, i)
	case strings.HasPrefix(line, "thread '"):
		return rustFault(lines, i)
	case exceptionHead.MatchString(strings.TrimSpace(line)):
		return exceptionFault(lines, i)
	}

	return Fault{}, 0, false
}

// exceptionFault leest een uitzondering van .NET, de JVM of Node: de kop, hoogstens maxGap regels melding, dan de stack.
// De vorm van de eerste stackregel zegt welke taal het is. Zonder stack is het geen fout met stacktrace.
func exceptionFault(lines []string, i int) (Fault, int, bool) {
	head := strings.TrimSpace(lines[i])
	message := []string{head}
	j := i + 1
	for ; j < len(lines) && j <= i+maxGap && !isFrame(lines[j]); j++ {
		message = append(message, strings.TrimSpace(lines[j]))
	}
	if j >= len(lines) || !isFrame(lines[j]) {
		return Fault{}, 0, false
	}
	language := frameLanguage(lines[j])
	fault := Fault{Language: language, Message: strings.Join(slices.DeleteFunc(message, isBlank), "\n")}
	for ; j < len(lines); j++ {
		line := lines[j]
		if frame, ok := parseFrame(language, line); ok {
			fault.Frames = append(fault.Frames, frame)

			continue
		}
		if !continuesException(language, line) {
			break
		}
	}

	return fault, j, true
}

func isBlank(s string) bool { return strings.TrimSpace(s) == "" }

func isFrame(line string) bool {
	return javaFrame.MatchString(line) || nodeFrame.MatchString(line) || dotnetFrame.MatchString(line)
}

// frameLanguage: eerst Java (geen spaties in de functie), dan Node (bestand:regel:kolom), anders .NET.
func frameLanguage(line string) Language {
	switch {
	case javaFrame.MatchString(line):
		return LangJVM
	case nodeFrame.MatchString(line):
		return LangNode
	default:
		return LangDotNet
	}
}

func parseFrame(language Language, line string) (Frame, bool) {
	switch language {
	case LangJVM:
		m := javaFrame.FindStringSubmatch(line)
		if m == nil {
			return Frame{}, false
		}
		frame := Frame{Function: m[1]}
		file, lineNo, _ := strings.Cut(m[2], ":")
		if file != "Native Method" && file != "Unknown Source" {
			frame.File = file
		}
		frame.Line = atoi(lineNo)

		return frame, true
	case LangNode:
		m := nodeFrame.FindStringSubmatch(line)
		if m == nil {
			return Frame{}, false
		}

		return Frame{Function: m[1], File: m[2], Line: atoi(m[3])}, true
	default:
		m := dotnetFrame.FindStringSubmatch(line)
		if m == nil {
			return Frame{}, false
		}

		return Frame{Function: m[1], File: m[2], Line: atoi(m[3])}, true
	}
}

// continuesException zijn de regels tussen de stackregels die bij dezelfde fout horen: een oorzaak, een ingekorte rest,
// een binnenste uitzondering van .NET.
func continuesException(language Language, line string) bool {
	trimmed := strings.TrimSpace(line)
	switch language {
	case LangJVM:
		return strings.HasPrefix(trimmed, "Caused by: ") || strings.HasPrefix(trimmed, "Suppressed: ") ||
			(strings.HasPrefix(trimmed, "... ") && strings.HasSuffix(trimmed, " more"))
	case LangDotNet:
		return strings.HasPrefix(trimmed, "--- End of") || strings.HasPrefix(trimmed, "---> ")
	}

	return false
}

// goFault leest een panic van Go: de melding, dan de goroutine met paren functie en bestand:regel.
func goFault(lines []string, i int) (Fault, int, bool) {
	fault := Fault{Language: LangGo, Message: lines[i]}
	j := i + 1
	// Tot de eerste goroutine: "[recovered]", een lege regel.
	for j < len(lines) && j <= i+maxGap+1 && !strings.HasPrefix(lines[j], "goroutine ") {
		j++
	}
	if j >= len(lines) || !strings.HasPrefix(lines[j], "goroutine ") {
		return Fault{}, 0, false
	}
	for j++; j+1 < len(lines) && goFunction.MatchString(lines[j]); j += 2 {
		m := goFileLine.FindStringSubmatch(lines[j+1])
		if m == nil {
			break
		}
		function := lines[j]
		if open := strings.LastIndex(function, "("); open > 0 {
			function = function[:open]
		}
		fault.Frames = append(fault.Frames, Frame{Function: function, File: m[1], Line: atoi(m[2])})
	}

	return fault, j, len(fault.Frames) > 0
}

// pythonFault leest een Traceback: paren "File ..., line N, in f" met de code eronder, en als laatste de melding zonder
// inspringen. Python zet de binnenste plek onderaan; Frames draait dat om.
func pythonFault(lines []string, i int) (Fault, int, bool) {
	var frames []Frame
	j := i + 1
	for ; j < len(lines); j++ {
		line := lines[j]
		if m := pyFrame.FindStringSubmatch(line); m != nil {
			frames = append(frames, Frame{Function: m[3], File: m[1], Line: atoi(m[2])})

			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}

		break
	}
	if j >= len(lines) || len(frames) == 0 || !pyMessage.MatchString(lines[j]) {
		return Fault{}, 0, false
	}
	slices.Reverse(frames)

	return Fault{Language: LangPython, Message: lines[j], Frames: frames}, j + 1, true
}

// rustFault leest een panic van Rust: sinds 1.73 de plek in de kop en de melding op de regels eronder (tot een lege regel of
// "note:"), daarvoor alles op één regel.
func rustFault(lines []string, i int) (Fault, int, bool) {
	if m := rustPanicV1.FindStringSubmatch(lines[i]); m != nil {
		return Fault{Language: LangRust, Message: m[2], Frames: []Frame{{File: m[3], Line: atoi(m[4])}}}, i + 1, true
	}
	m := rustPanic.FindStringSubmatch(lines[i])
	if m == nil {
		return Fault{}, 0, false
	}
	var message []string
	j := i + 1
	for ; j < len(lines) && strings.TrimSpace(lines[j]) != "" && !strings.HasPrefix(lines[j], "note:"); j++ {
		message = append(message, lines[j])
	}

	return Fault{Language: LangRust, Message: strings.Join(message, "\n"), Frames: []Frame{{File: m[2], Line: atoi(m[3])}}}, j, true
}

func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}

	return n
}
