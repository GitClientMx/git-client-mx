package services

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/redact"
	"git-client-mx/internal/textutil"
)

// Diagnosepakket (roadmap 60): één tekst met wat iemand nodig heeft om een fout te begrijpen, die de gebruiker zelf leest
// en verstuurt. Er is geen telemetrie: de app stuurt niets, en de tekst bevat geen paden, repositorynamen, hosts of
// tokens. Wat in de commandolog staat, is al van geheimen ontdaan; het pakket haalt het er nog eens door.

const (
	// maxDiagnosticFailures is hoeveel mislukte aanroepen van git het pakket noemt.
	maxDiagnosticFailures = 15
	// maxDiagnosticOutput kapt de uitvoer van één mislukte aanroep in.
	maxDiagnosticOutput = 300
	// diagnosticsTimeout is hoe lang het meten van een repository mag duren.
	diagnosticsTimeout = 20 * time.Second
)

// DiagnosticSettings geeft de instellingen als regels zonder geheimen; in de desktop-app de instellingen.
type DiagnosticSettings interface {
	Diagnostics() ([]string, error)
}

// DiagnosticsService maakt het diagnosepakket.
type DiagnosticsService struct {
	workspace *Workspace
	settings  DiagnosticSettings
	version   string
}

// NewDiagnosticsService maakt een DiagnosticsService voor de app met versie version. settings mag nil zijn.
func NewDiagnosticsService(workspace *Workspace, settings DiagnosticSettings, version string) *DiagnosticsService {
	return &DiagnosticsService{workspace: workspace, settings: settings, version: version}
}

// Report maakt het pakket als tekst: de versie van de app en van git, het besturingssysteem, de instellingen (alleen
// schakelaars en aantallen), de laatste mislukte aanroepen van git en, als root een open repository is, hoe groot die
// is (aantallen, geen namen). Een onderdeel dat niet te lezen is, staat als "unknown" in de tekst: het pakket faalt
// niet om één regel.
func (s *DiagnosticsService) Report(ctx context.Context, root string) (string, error) {
	var out strings.Builder

	out.WriteString("Git Client MX diagnostics\n")
	out.WriteString("Review this before you send it; the app sends nothing by itself.\n\n")

	section(&out, "App")
	line(&out, "Version", s.version)
	line(&out, "Go", runtime.Version())
	line(&out, "Platform", runtime.GOOS+"/"+runtime.GOARCH)
	line(&out, "System", osVersion())
	line(&out, "CPUs", strconv.Itoa(runtime.NumCPU()))

	section(&out, "Git")
	if info, err := (&SystemService{git: s.workspace.git}).GitInfo(ctx); err != nil {
		line(&out, "Git", "not found or not usable")
	} else {
		line(&out, "Version", info.Version)
		line(&out, "Supported", fmt.Sprintf("%t (minimum %s)", info.Supported, info.Minimum))
	}

	if s.settings != nil {
		section(&out, "Settings")
		if lines, err := s.settings.Diagnostics(); err != nil {
			out.WriteString("unknown\n")
		} else {
			for _, text := range lines {
				out.WriteString(text + "\n")
			}
		}
	}

	if root != "" {
		if err := s.workspace.require(root); err != nil {
			return "", err
		}

		section(&out, "Repository")
		s.repository(ctx, &out, root)
	}

	section(&out, fmt.Sprintf("Recent failed git commands (up to %d, newest first)", maxDiagnosticFailures))
	failures := 0
	for _, entry := range s.workspace.git.Commands().Entries() {
		if !entry.Failed() {
			continue
		}
		if failures++; failures > maxDiagnosticFailures {
			break
		}

		fmt.Fprintf(&out, "%s  exit %d  %d ms  git %s\n", entry.Start.Format("2006-01-02 15:04:05"), entry.ExitCode, entry.DurationMs, entry.Command)
		if text := strings.TrimSpace(entry.Output); text != "" {
			out.WriteString("    " + strings.ReplaceAll(textutil.Clip(text, maxDiagnosticOutput), "\n", "\n    ") + "\n")
		}
	}
	if failures == 0 {
		out.WriteString("none\n")
	}

	return redact.Secrets(out.String()), nil
}

// repository schrijft hoe groot de repository in root is: aantallen en groottes, zonder namen of paden.
func (s *DiagnosticsService) repository(ctx context.Context, out *strings.Builder, root string) {
	ctx, cancel := context.WithTimeout(ctx, diagnosticsTimeout)
	defer cancel()

	runner := s.workspace.git
	read := func(args ...string) string {
		data, err := runner.Read(ctx, root, args...)
		if err != nil {
			return ""
		}

		return strings.TrimSpace(string(data))
	}
	count := func(args ...string) string {
		text := read(args...)
		if text == "" {
			return "unknown"
		}

		return strconv.Itoa(strings.Count(text, "\n") + 1)
	}

	commits := read("rev-list", "--count", "HEAD")
	line(out, "Commits on HEAD", orUnknown(commits))
	line(out, "Branches", count("for-each-ref", "--format=%(refname)", "refs/heads"))
	line(out, "Remote branches", count("for-each-ref", "--format=%(refname)", "refs/remotes"))
	line(out, "Tags", count("for-each-ref", "--format=%(refname)", "refs/tags"))
	if worktrees, err := runner.Worktrees(ctx, root); err == nil {
		line(out, "Worktrees", strconv.Itoa(len(worktrees)))
	}
	line(out, "Tracked files", count("ls-files"))
	line(out, "Shallow clone", orUnknown(read("rev-parse", "--is-shallow-repository")))
	line(out, "Partial clone filter", orNone(read("config", "--get", "remote.origin.partialclonefilter")))

	for _, size := range strings.Split(read("count-objects", "-vH"), "\n") {
		if name, value, found := strings.Cut(size, ": "); found && (name == "size-pack" || name == "size" || name == "count" || name == "in-pack") {
			line(out, "Objects "+name, strings.TrimSpace(value))
		}
	}
}

func section(out *strings.Builder, title string) {
	out.WriteString("\n== " + title + " ==\n")
}

func line(out *strings.Builder, name, value string) {
	out.WriteString(name + ": " + value + "\n")
}

func orUnknown(text string) string {
	if text == "" {
		return "unknown"
	}

	return text
}

func orNone(text string) string {
	if text == "" {
		return "none"
	}

	return text
}
