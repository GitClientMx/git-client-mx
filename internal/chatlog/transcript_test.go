package chatlog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Zelfgemaakte regels in de vorm van een transcript; geen echte gesprekken.
const transcript = `{"type":"user","message":{"content":"Voeg een knop toe. Token: ghp_Zk3J9qLm2Xv8Rt5Yb1Nc7Wd4Hf6Sg0Pa"},"timestamp":"2026-01-02T10:00:00Z"}
{"type":"user","isMeta":true,"message":{"content":"meta"}}
{"type":"user","isSidechain":true,"message":{"content":"zijspoor"}}
dit is geen JSON
{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"denkwerk"},{"type":"text","text":"Ik doe het."},{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/repo/a.ts"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"[main 1111111] uit een bestand, geen commit"}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"git add a.ts && git commit -m knop","description":"Commit"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":"[main abc1234] knop\n 1 file changed"}]},"timestamp":"2026-01-02T10:05:00Z"}
{"type":"assistant","message":{"content":[{"type":"text","text":"Nu de test."}]}}
{"type":"user","toolUseResult":{"gitOperation":{"commit":{"sha":"def5678","kind":"committed"}}},"message":{"content":[{"type":"tool_result","tool_use_id":"t3","content":""}]},"timestamp":"2026-01-02T10:09:00Z"}
`

func TestReadTranscript(t *testing.T) {
	found, err := ReadTranscript(strings.NewReader(transcript), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].Hash != "abc1234" || found[1].Hash != "def5678" {
		t.Fatalf("found = %+v", found)
	}

	var all []string
	for _, turn := range found[0].Turns {
		all = append(all, turn.Role+": "+turn.Text)
	}
	text := strings.Join(all, "\n")
	for _, absent := range []string{"meta", "zijspoor", "denkwerk", "uit een bestand"} {
		if strings.Contains(text, absent) {
			t.Errorf("%q in %q", absent, text)
		}
	}
	if !strings.Contains(text, "tool: Read /repo/a.ts") || !strings.Contains(text, "claude: Ik doe het.") {
		t.Errorf("turns = %q", text)
	}

	// De tweede commit begint na de eerste, met de vraag erbij.
	if turns := found[1].Turns; len(turns) != 2 || turns[0].Role != "you" || turns[1].Text != "Nu de test." {
		t.Errorf("second = %+v", turns)
	}
}

func TestExcerpts(t *testing.T) {
	store := NewExcerpts(t.TempDir())
	commit := strings.Repeat("a", 40)
	found := Found{Time: time.Now(), Turns: []Turn{{Role: "you", Text: "vraag ghp_Zk3J9qLm2Xv8Rt5Yb1Nc7Wd4Hf6Sg0Pa"}}}
	for range 100 {
		found.Turns = append(found.Turns, Turn{Role: "claude", Text: strings.Repeat("woord ", 500)})
	}

	if err := store.Add(commit, found); err != nil {
		t.Fatal(err)
	}
	excerpt, err := store.Get(commit)
	if err != nil {
		t.Fatal(err)
	}
	if !excerpt.Shortened || excerpt.Turns[0].Role != "you" || strings.Contains(excerpt.Turns[0].Text, "ghp_") {
		t.Errorf("excerpt = %v %+v", excerpt.Shortened, excerpt.Turns[0])
	}
	if info, err := os.Stat(store.path(commit)); err != nil || info.Size() > maxExcerptBytes {
		t.Errorf("size = %v, %v", info, err)
	}

	if err := store.DeleteAll(); err != nil {
		t.Fatal(err)
	}
	if err := store.Add(commit, found); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(commit); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted excerpt is back: %v", err)
	}
}

func TestTranscriptsStayInsideTheProjects(t *testing.T) {
	base := t.TempDir()
	projects := filepath.Join(base, "projects")
	repo := filepath.Join(base, "winkel")

	write := func(path string) {
		t.Helper()
		if err := writeFile(path, []byte("{}\n")); err != nil {
			t.Fatal(err)
		}
	}
	mine := filepath.Join(projects, projectName(repo))
	write(filepath.Join(mine, "een.jsonl"))
	write(filepath.Join(mine, "sessie", "subagents", "agent-1.jsonl"))
	write(filepath.Join(projects, projectName(repo)+"--claude-worktrees-weg", "twee.jsonl"))
	write(filepath.Join(projects, projectName(repo)+"-ander", "drie.jsonl"))

	outside := filepath.Join(base, "buiten.jsonl")
	write(outside)
	linked := os.Symlink(outside, filepath.Join(mine, "link.jsonl")) == nil

	found, err := Transcripts(projects, repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 3 {
		t.Errorf("found = %+v", found)
	}

	names := []string{"../buiten.jsonl"}
	if linked {
		names = append(names, projectName(repo)+"/link.jsonl")
	}
	for _, name := range names {
		if file, err := OpenTranscript(projects, name); err == nil {
			t.Errorf("opened %s", name)
			if err := file.Close(); err != nil {
				t.Error(err)
			}
		}
	}
}
