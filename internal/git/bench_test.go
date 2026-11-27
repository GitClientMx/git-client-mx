package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
)

// Prestatiemeting (issue 52). Go-benchmarks voor Log, Status en de graph op een testrepository met veel
// commits. Draaien met `scripts/bench.sh` (in WSL, zie docs/ONTWIKKELEN.md) of met de hand:
//
//	go test -tags purego -run '^$' -bench . -benchtime 3x ./internal/git/
//
// GITMX_BENCH_COMMITS zet het aantal commits (standaard 100.000). De repository wordt één keer
// gegenereerd, met `git fast-import`, in de cachemap van de gebruiker en niet in de repo; een volgende run
// gebruikt hem opnieuw.

const (
	benchDefaultCommits = 100_000
	// Elke benchMergeEvery-ste commit is een merge van een zijtak, zodat de graph ook banen moet
	// toewijzen en niet alleen een rechte lijn ziet.
	benchMergeEvery = 50
	// Het aantal bestanden in de werkmap: elke commit wijzigt er één.
	benchFiles = 1000
)

func benchCommits(b *testing.B) int {
	b.Helper()

	value := os.Getenv("GITMX_BENCH_COMMITS")
	if value == "" {
		return benchDefaultCommits
	}

	n, err := strconv.Atoi(value)
	if err != nil || n < 10 {
		b.Fatalf("GITMX_BENCH_COMMITS=%q: verwacht een getal van minstens 10", value)
	}

	return n
}

// benchRepo geeft een repository met n commits op main, uit de cache of nieuw gemaakt.
func benchRepo(b *testing.B) string {
	b.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		b.Skip("git is niet geïnstalleerd")
	}

	n := benchCommits(b)
	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	dir := filepath.Join(cache, "git-client-mx", "bench", fmt.Sprintf("commits-%d", n))
	// De markering wordt als laatste geschreven, in .git zodat ze niet als untracked bestand in de status
	// staat: een afgebroken generatie wordt dan opnieuw gedaan.
	marker := filepath.Join(dir, ".git", "bench-complete")
	if _, err := os.Stat(marker); err == nil {
		return dir
	}

	if err := os.RemoveAll(dir); err != nil {
		b.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		b.Fatal(err)
	}
	generateBenchRepo(b, dir, n)
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		b.Fatal(err)
	}

	return dir
}

// generateBenchRepo bouwt een repository van n commits met `git fast-import`: een stream van minuten werk
// per commit met `git commit` wordt zo een kwestie van seconden.
func generateBenchRepo(b *testing.B, dir string, n int) {
	b.Helper()

	run := func(stdin *bytes.Buffer, args ...string) {
		cmd := exec.CommandContext(context.Background(), "git", args...)
		cmd.Dir = dir
		if stdin != nil {
			cmd.Stdin = stdin
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			b.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run(nil, "init", "--quiet", "--initial-branch=main")

	var stream bytes.Buffer
	w := bufio.NewWriter(&stream)
	mark := 0
	tip := 0 // het mark van de laatste commit op main
	emit := func(ref string, from int, merge int, i int) int {
		mark++
		fmt.Fprintf(w, "commit %s\nmark :%d\n", ref, mark)
		// Een vaste, oplopende tijd: de volgorde van date-order is zo altijd dezelfde.
		fmt.Fprintf(w, "author Bench <bench@example.invalid> %d +0000\n", 1_600_000_000+i*60)
		fmt.Fprintf(w, "committer Bench <bench@example.invalid> %d +0000\n", 1_600_000_000+i*60)
		msg := fmt.Sprintf("commit %d", i)
		fmt.Fprintf(w, "data %d\n%s\n", len(msg), msg)
		if from > 0 {
			fmt.Fprintf(w, "from :%d\n", from)
		}
		if merge > 0 {
			fmt.Fprintf(w, "merge :%d\n", merge)
		}
		content := fmt.Sprintf("inhoud %d\n", i)
		fmt.Fprintf(w, "M 100644 inline dir%d/bestand%d.txt\ndata %d\n%s\n", (i%benchFiles)%10, i%benchFiles, len(content), content)

		return mark
	}

	for i := 1; i <= n; i++ {
		if i > 1 && i%benchMergeEvery == 0 {
			side := emit("refs/heads/zij", tip, 0, i)
			tip = emit("refs/heads/main", tip, side, i)

			continue
		}
		tip = emit("refs/heads/main", tip, 0, i)
	}
	if err := w.Flush(); err != nil {
		b.Fatal(err)
	}

	run(&stream, "fast-import", "--quiet", "--force")
	run(nil, "checkout", "--quiet", "--force", "main")
}

// BenchmarkLog meet een pagina van de log (de eerste, en een diep in de geschiedenis: git telt dan
// de commits ervoor mee), en de hele log in één keer.
func BenchmarkLog(b *testing.B) {
	dir := benchRepo(b)
	n := benchCommits(b)
	runner := NewRunner()

	cases := []struct {
		name string
		opt  LogOptions
	}{
		{"pagina-eerste", LogOptions{Limit: 500}},
		{"pagina-diep", LogOptions{Skip: n / 2, Limit: 500}},
		{"alles", LogOptions{All: true}},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				commits, err := runner.Log(context.Background(), dir, c.opt)
				if err != nil {
					b.Fatal(err)
				}
				if len(commits) == 0 {
					b.Fatal("lege log")
				}
			}
		})
	}
}

// BenchmarkStatus meet `git status` met een schone werkmap en met wijzigingen: gewijzigde en nieuwe
// bestanden, zoals in een werkmap waar iets aan het gebeuren is.
func BenchmarkStatus(b *testing.B) {
	dir := benchRepo(b)
	runner := NewRunner()

	status := func(b *testing.B, want int) {
		b.Helper()
		b.ReportAllocs()
		for b.Loop() {
			got, err := runner.Status(context.Background(), dir)
			if err != nil {
				b.Fatal(err)
			}
			if len(got.Files) != want {
				b.Fatalf("%d bestanden in de status, verwacht %d", len(got.Files), want)
			}
		}
	}

	b.Run("schoon", func(b *testing.B) { status(b, 0) })

	b.Run("wijzigingen", func(b *testing.B) {
		const modified, added = 50, 50
		for i := range modified {
			path := filepath.Join(dir, fmt.Sprintf("dir%d", i%10), fmt.Sprintf("bestand%d.txt", i))
			if err := os.WriteFile(path, []byte("gewijzigd\n"), 0o600); err != nil {
				b.Fatal(err)
			}
		}
		if err := os.MkdirAll(filepath.Join(dir, "nieuw"), 0o750); err != nil {
			b.Fatal(err)
		}
		for i := range added {
			if err := os.WriteFile(filepath.Join(dir, "nieuw", fmt.Sprintf("n%d.txt", i)), []byte("nieuw\n"), 0o600); err != nil {
				b.Fatal(err)
			}
		}
		// De gecachte repository moet schoon terugkomen voor de volgende run.
		b.Cleanup(func() {
			for _, args := range [][]string{{"checkout", "--quiet", "--force", "--", "."}, {"clean", "--quiet", "-fd"}} {
				if _, err := runner.Run(context.Background(), dir, args...); err != nil {
					b.Error(err)
				}
			}
		})

		status(b, modified+added)
	})
}

// BenchmarkGraph meet het toewijzen van banen aan de hele log, zonder git: alleen Graph.Next.
func BenchmarkGraph(b *testing.B) {
	dir := benchRepo(b)

	commits, err := NewRunner().Log(context.Background(), dir, LogOptions{All: true})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()

	for b.Loop() {
		var graph Graph
		for _, c := range commits {
			graph.Next(c.Hash, c.Parents)
		}
	}
}
