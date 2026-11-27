package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"git-client-mx/internal/services"
)

func readHunks(t *testing.T, r *repo, args string) hunksResult {
	t.Helper()

	var result hunksResult
	if err := json.Unmarshal([]byte(r.ok("get_hunks", args)), &result); err != nil {
		t.Fatal(err)
	}

	return result
}

func TestGetHunksNumbersTheLines(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	hunks := readHunks(t, r, `{"path":"a.txt"}`)
	if hunks.Path != "a.txt" || hunks.Area != "unstaged" || len(hunks.Hunks) != 1 || hunks.MoreHunks != 0 || hunks.RenamedFrom != "" {
		t.Fatalf("hunks = %+v", hunks)
	}

	hunk := hunks.Hunks[0]
	if hunk.Hunk != 0 || hunk.Header != "@@ -1,2 +1,3 @@" || len(hunk.Lines) != 3 {
		t.Fatalf("hunk = %+v", hunk)
	}
	want := []hunkLine{
		{I: 0, Kind: "context", Old: 1, New: 1, Text: "een"},
		{I: 1, Kind: "context", Old: 2, New: 2, Text: "TWEE"},
		{I: 2, Kind: "added", New: 3, Text: "drie"},
	}
	for i, line := range hunk.Lines {
		if line != want[i] {
			t.Errorf("line %d = %+v, want %+v", i, line, want[i])
		}
	}
}

// De nummers zijn bedoeld om aan stage_lines te geven: ze moeten dezelfde zijn als die van de service waar die op leunt. Dit bewijst het met
// de service zelf: kies met de nummers uit get_hunks, stage, en kijk wat er in de index staat.
func TestGetHunksNumbersAreTheIndexesTheServiceStagesWith(t *testing.T) {
	t.Parallel()

	r := newRepo(t)
	hunks := readHunks(t, r, `{"path":"a.txt"}`)

	var selection []services.LineSelection
	for _, hunk := range hunks.Hunks {
		choice := services.LineSelection{Hunk: hunk.Hunk, Header: hunk.Header}
		for _, line := range hunk.Lines {
			if line.Kind == "added" && line.Text == "drie" {
				choice.Lines = append(choice.Lines, line.I)
			}
		}
		selection = append(selection, choice)
	}

	if err := r.tools.services.Changes.StageLines(t.Context(), r.app.state.Root, "a.txt", selection); err != nil {
		t.Fatal(err)
	}
	if staged := r.git("show", ":a.txt"); staged != "een\nTWEE\ndrie" {
		t.Errorf("index = %q, want de regel drie erbij", staged)
	}

	// Nu staat alles van a.txt in de index: de gestagede hunks hebben dezelfde nummering, en de ongestagede zijn er niet meer.
	staged := readHunks(t, r, `{"path":"a.txt","staged":true}`)
	if staged.Area != "staged" || len(staged.Hunks) != 1 {
		t.Fatalf("staged = %+v", staged)
	}
	if text, failed := r.call("get_hunks", `{"path":"a.txt"}`); !failed || !strings.Contains(text, "no unstaged changes; use staged: true") {
		t.Errorf("get_hunks zonder ongestagede wijzigingen = %q, failed=%v", text, failed)
	}
}

func TestGetHunksRefusesWhatCannotBeSplit(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	r.write("data.bin", "ab\x00cd\x00")
	r.git("add", "data.bin")
	r.git("commit", "--quiet", "-m", "Binair")
	r.write("data.bin", "ab\x00cd\x00ef\x00")
	r.write("plat.txt", "x\n")
	r.git("add", "plat.txt")
	r.git("commit", "--quiet", "-m", "Plat")
	r.git("update-index", "--chmod=+x", "plat.txt")

	cases := []struct{ args, want string }{
		{`{"path":"nieuw.txt"}`, "new file that git does not track yet"},
		{`{"path":"data.bin"}`, "binary file"},
		{`{"path":"bestaat-niet.txt"}`, "has no changes"},
		{`{"path":"a.txt","staged":true}`, "has no staged changes"},
		{`{"path":"plat.txt","staged":true}`, "only its mode or name changed"},
		{`{"path":""}`, "path must not be empty"},
		{`{}`, "path must not be empty"},
		{`{"path":"a.txt","nope":1}`, "Invalid arguments"},
	}

	for _, item := range cases {
		if text, failed := r.call("get_hunks", item.args); !failed || !strings.Contains(text, item.want) {
			t.Errorf("get_hunks(%s) = %q, failed=%v, want an error with %q", item.args, text, failed, item.want)
		}
	}
}

func TestGetHunksKeepsCRLFAndCutsLongLines(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	r.write("dos.txt", "een\r\ntwee\r\n")
	r.git("-c", "core.autocrlf=false", "add", "dos.txt")
	r.git("-c", "core.autocrlf=false", "commit", "--quiet", "-m", "CRLF")
	long := strings.Repeat("x", maxHunkText+50)
	r.write("dos.txt", "een\r\nTWEE\r\n"+long+"\r\nzonder eind")

	hunks := readHunks(t, r, `{"path":"dos.txt"}`)
	if len(hunks.Hunks) != 1 {
		t.Fatalf("hunks = %+v", hunks)
	}

	var added, deleted, cut, last *hunkLine
	for i := range hunks.Hunks[0].Lines {
		line := &hunks.Hunks[0].Lines[i]
		switch {
		case line.Kind == "added" && line.Text == "TWEE":
			added = line
		case line.Kind == "deleted" && line.Text == "twee":
			deleted = line
		case line.Kind == "added" && strings.HasPrefix(line.Text, "xxx"):
			cut = line
		case line.Kind == "added" && line.Text == "zonder eind":
			last = line
		}
	}

	if added == nil || !added.CR || deleted == nil || !deleted.CR {
		t.Errorf("CRLF: added %+v, deleted %+v", added, deleted)
	}
	if cut == nil || !strings.HasSuffix(cut.Text, "…") || len([]rune(cut.Text)) != maxHunkText+1 || !cut.CR {
		t.Errorf("de lange regel is niet ingekort of heeft zijn CR verloren: %+v", cut)
	}
	if last == nil || !last.NoNewline || last.CR {
		t.Errorf("de laatste regel zonder regeleinde: %+v", last)
	}
}

func TestGetHunksOfARenamedFile(t *testing.T) {
	t.Parallel()

	r := newRepo(t)

	r.git("add", "a.txt")
	r.git("commit", "--quiet", "-m", "a")
	r.git("mv", "a.txt", "b.txt")
	r.write("b.txt", "een\nTWEE\ndrie\nvier\n")
	r.git("add", "b.txt")

	hunks := readHunks(t, r, `{"path":"b.txt","staged":true}`)
	if hunks.RenamedFrom != "a.txt" || len(hunks.Hunks) != 1 {
		t.Errorf("hunks = %+v", hunks)
	}
}

// Een diff met meer regels dan maxHunkLines wordt in hele hunks afgekapt, zodat de uitvoer geldig JSON blijft en elke hunk compleet is.
func TestHunksOfStopsAtWholeHunks(t *testing.T) {
	t.Parallel()

	makeHunk := func(lines int) services.Hunk {
		hunk := services.Hunk{Header: "@@ -1 +1 @@"}
		for range lines {
			hunk.Lines = append(hunk.Lines, services.DiffLine{Kind: services.LineAdded, Content: "x"})
		}

		return hunk
	}

	diff := services.FileDiff{Hunks: []services.Hunk{makeHunk(1000), makeHunk(1000), makeHunk(1000), makeHunk(1000), makeHunk(1000)}}
	result := hunksOf(diff, "a.txt", "unstaged", "")
	if len(result.Hunks) != 3 || result.MoreHunks != 2 || result.Hunks[2].Hunk != 2 || len(result.Hunks[2].Lines) != 1000 {
		t.Errorf("3000 regels: %d hunks, moreHunks %d", len(result.Hunks), result.MoreHunks)
	}

	// Een eerste hunk die alleen al te groot is, wordt toch gegeven: anders was er niets te kiezen.
	big := hunksOf(services.FileDiff{Hunks: []services.Hunk{makeHunk(maxHunkLines + 500), makeHunk(10)}}, "a.txt", "unstaged", "")
	if len(big.Hunks) != 1 || len(big.Hunks[0].Lines) != maxHunkLines+500 || big.MoreHunks != 1 {
		t.Errorf("grote eerste hunk: %d hunks, moreHunks %d", len(big.Hunks), big.MoreHunks)
	}

	// Het nummer van de hunk blijft dat in de hele diff, ook als er een stuk is weggelaten.
	if last := result.Hunks[len(result.Hunks)-1]; last.Hunk != len(result.Hunks)-1 {
		t.Errorf("hunk %d staat op plek %d", last.Hunk, len(result.Hunks)-1)
	}
}
