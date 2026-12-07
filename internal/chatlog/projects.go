package chatlog

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Claude Code bewaart de transcripten in <config>/projects/<map>/<sessie>.jsonl, die van subagents in
// <map>/<sessie>/subagents/. De mapnaam is het pad van de werkmap met een streepje voor elk ander teken dan een letter of
// cijfer. De app leest alleen daar, via os.Root: een koppeling die naar buiten wijst, gaat niet open.

// maxTranscript: een groter transcript leest de app niet.
const maxTranscript = 200 << 20

var notAlphanumeric = regexp.MustCompile(`[^A-Za-z0-9]`)

// ProjectsDir is de map met transcripten: onder CLAUDE_CONFIG_DIR als die gezet is, en anders onder ~/.claude.
func ProjectsDir() string {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".claude")
	}

	return filepath.Join(dir, "projects")
}

// Transcript is een transcriptbestand, met zijn pad vanaf de map met transcripten.
type Transcript struct {
	Name     string
	Size     int64
	Modified time.Time
	Subagent bool
}

// Transcripts geeft de transcripten van een repository: van de sessies in een van zijn worktrees (main is de
// hoofdwerkmap), en van agent-worktrees onder main die er niet meer zijn.
func Transcripts(dir, main string, worktrees []string) ([]Transcript, error) {
	if dir == "" || main == "" {
		return nil, nil
	}

	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()

	wanted := map[string]bool{}
	for _, worktree := range append([]string{main}, worktrees...) {
		wanted[projectName(worktree)] = true
	}
	agents := projectName(main) + "--claude-worktrees-"

	var found []Transcript
	files := root.FS()
	for _, project := range readDir(files, ".") {
		name := strings.ToLower(project.Name())
		if !project.IsDir() || (!wanted[name] && !strings.HasPrefix(name, agents)) {
			continue
		}

		for _, entry := range readDir(files, project.Name()) {
			if !entry.IsDir() {
				found = appendTranscript(found, project.Name(), entry, false)

				continue
			}

			sub := path.Join(project.Name(), entry.Name(), "subagents")
			for _, agent := range readDir(files, sub) {
				found = appendTranscript(found, sub, agent, true)
			}
		}
	}

	return found, err
}

// OpenTranscript opent een transcript uit Transcripts.
func OpenTranscript(dir, name string) (*os.File, error) {
	return os.OpenInRoot(dir, filepath.FromSlash(name))
}

func projectName(worktree string) string {
	return strings.ToLower(notAlphanumeric.ReplaceAllString(filepath.Clean(worktree), "-"))
}

// readDir leest een map; wat er niet is of niet gelezen kan worden, is leeg.
func readDir(files fs.FS, name string) []fs.DirEntry {
	entries, err := fs.ReadDir(files, name)
	if err != nil {
		return nil
	}

	return entries
}

func appendTranscript(found []Transcript, dir string, entry fs.DirEntry, subagent bool) []Transcript {
	if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".jsonl") {
		return found
	}

	info, err := entry.Info()
	if err != nil || info.Size() > maxTranscript {
		return found
	}

	return append(found, Transcript{Name: path.Join(dir, entry.Name()), Size: info.Size(), Modified: info.ModTime(), Subagent: subagent})
}
