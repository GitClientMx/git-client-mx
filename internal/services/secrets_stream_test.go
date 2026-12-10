package services

import (
	"context"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"
)

// peakHeap geeft hoeveel de heap tijdens run hoogstens groeide.
func peakHeap(run func()) uint64 {
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	start, peak := stats.HeapAlloc, stats.HeapAlloc

	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)

		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				var now runtime.MemStats
				runtime.ReadMemStats(&now)
				peak = max(peak, now.HeapAlloc)
			}
		}
	}()

	run()
	close(stop)
	<-done

	return peak - start
}

// De scan houdt de uitvoer van git niet in het geheugen: een grote commit kost niet zijn grootte. Niet parallel: de
// meting telt de hele heap.
func TestSecretScanDoesNotHoldTheWholeDiff(t *testing.T) {
	const size = 8 << 20

	e := openRepo(t)
	e.commit("a.txt", "een\n")
	from := e.revParse("HEAD")

	var big strings.Builder
	for i := 0; big.Len() < size; i++ {
		big.WriteString("regel " + strconv.Itoa(i) + " " + strings.Repeat("x", 2000) + "\n")
	}
	// Het geheim staat achteraan, ver voorbij het eerste stuk dat de scan bekijkt.
	big.WriteString("var token = \"" + secretToken + "\"\n")
	lines := strings.Count(big.String(), "\n")
	e.commit("groot.go", big.String())
	e.commit("groot.go", "package x\n")
	added := e.revParse("HEAD~1")
	e.write("staged.go", big.String())
	e.git("add", "staged.go")
	big.Reset()

	defer debug.SetGCPercent(debug.SetGCPercent(20))

	var found, staged int
	grew := peakHeap(func() {
		matches, _, err := rangeMatches(context.Background(), e.workspace.git, e.root, from, e.revParse("HEAD"), maxSecretCommits)
		if err != nil || len(matches) != 1 || matches[0].Line != lines || matches[0].Commit != added {
			t.Errorf("commits: %+v, %v; want regel %d in %s", matches, err, lines, added)
		}
		found = len(matches)

		inIndex, err := NewSecretService(e.workspace, nil).stagedMatches(context.Background(), e.root)
		if err != nil || len(inIndex) != 1 || inIndex[0].Line != lines {
			t.Errorf("index: %+v, %v; want regel %d", inIndex, err, lines)
		}
		staged = len(inIndex)
	})

	if grew > 2*size {
		t.Errorf("de heap groeide %d MB voor een diff van %d MB (%d en %d vondsten)", grew>>20, size>>20, found, staged)
	}
}

// Een groot bestand gaat in stukken naar de scan: een .env-bestand wordt toch maar één keer als geheel gemeld, en de
// regelnummers lopen door. De uitvoer komt in willekeurige brokken binnen.
func TestDiffScannerAcrossChunks(t *testing.T) {
	t.Parallel()

	var diff strings.Builder
	diff.WriteString("diff --git a/.env b/.env\n--- /dev/null\n+++ b/.env\n@@ -0,0 +1,3 @@\n")
	lines := 0
	for diff.Len() < 3*scanChunk {
		lines++
		diff.WriteString("+NAAM_" + strconv.Itoa(lines) + "=waarde\n")
	}
	diff.WriteString("+TOKEN=" + secretToken + "\n")

	scanner := &diffScanner{}
	for rest := diff.String(); rest != ""; {
		part := rest[:min(len(rest), 1000)]
		rest = rest[len(part):]
		if _, err := scanner.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	found := scanner.finish()

	if len(found) != 2 || found[0].Value != "" || found[1].Line != lines+1 || found[1].Path != ".env" {
		t.Errorf("vondsten = %+v; want het bestand en regel %d", found, lines+1)
	}
}
