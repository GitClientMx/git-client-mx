package services

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"git-client-mx/internal/settings"
)

// Deze tests hebben geen WSL nodig: fakeWSL speelt wsl.exe. Het script dat in WSL draait, testen
// wsl_script_test.go (met sh op Linux) en wsl_real_windows_test.go (met echte WSL, op verzoek).

func TestWSLPath(t *testing.T) {
	t.Parallel()

	for dir, want := range map[string]string{
		`C:\Users\marti\AppData\Local\Temp\git-client-mx-trials\46eef2100995`: "/mnt/c/Users/marti/AppData/Local/Temp/git-client-mx-trials/46eef2100995",
		`D:/repo/met spatie/`:      "/mnt/d/repo/met spatie",
		`c:\`:                      "/mnt/c",
		`C:\a\..\b\.\c`:            "/mnt/c/b/c",
		`\\?\C:\heel\lang\pad`:     "/mnt/c/heel/lang/pad",
		`E:\map met 'quote' en $x`: "/mnt/e/map met 'quote' en $x",
	} {
		if got, err := wslPath(dir); err != nil || got != want {
			t.Errorf("wslPath(%q) = %q, %v; wil %q", dir, got, err, want)
		}
	}

	for _, dir := range []string{
		`\\server\share\map`,
		`\\wsl$\Ubuntu-24.04\home\x`,
		`\\wsl.localhost\Ubuntu-24.04\home\x`,
		`\\?\UNC\server\share`,
		`relatief\pad`,
		`C:relatief`,
		`/tmp/linux`,
		`1:\geen\letter`,
		``,
	} {
		if got, err := wslPath(dir); err == nil {
			t.Errorf("wslPath(%q) = %q, wil een fout", dir, got)
		}
	}
}

func TestWSLArgs(t *testing.T) {
	t.Parallel()

	// Het commando gaat ongewijzigd mee: --exec zet er geen shell van de gebruiker tussen.
	command := `npm ci && echo "a b" | tee 'log' > %TEMP% \x`
	got := wslArgs("Ubuntu-24.04", "/mnt/c/t/1", `C:\t\1`, command)
	want := []string{"--distribution", "Ubuntu-24.04", "--exec", "sh", "-c", wslScript, "git-client-mx", "/mnt/c/t/1", `C:\t\1`, command}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wslArgs = %q", got)
	}

	// De standaarddistributie: dan geen --distribution, en de rest hetzelfde.
	if got := wslArgs("", "/mnt/c/t/1", `C:\t\1`, command); !reflect.DeepEqual(got, want[2:]) {
		t.Errorf("wslArgs zonder distributie = %q", got)
	}

	// Het script zet de git-config uit voor het commando, en gebruikt nooit --cd (zie wslArgs). Het
	// proefscript doet hetzelfde, in zijn kopie.
	for name, script := range map[string]string{"wslScript": wslScript, "wslTrialScript": wslTrialScript} {
		for _, want := range []string{"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "CI=true", "setsid sh -lc"} {
			if !strings.Contains(script, want) {
				t.Errorf("%s mist %q", name, want)
			}
		}
	}
	if slices.Contains(got, "--cd") {
		t.Error("wslArgs gebruikt --cd")
	}
	// Alleen het proefscript kopieert: wslScript draait ook in de werkmap van de gebruiker (bisect).
	if strings.Contains(wslScript, "mktemp") || !strings.Contains(wslTrialScript, "mktemp -d") {
		t.Error("alleen wslTrialScript hoort een kopie te maken")
	}
	// Oude kopieën gaan weg na dezelfde tijd als de proefwerkmappen op Windows.
	if !strings.Contains(wslTrialScript, fmt.Sprintf("-mmin +%d ", int(staleTrialAge.Minutes()))) {
		t.Errorf("wslTrialScript ruimt niet op na %s", staleTrialAge)
	}
}

// utf16le is s zoals wsl.exe het zonder WSL_UTF8 schrijft.
func utf16le(s string) []byte {
	var b []byte
	for _, unit := range utf16.Encode([]rune(s)) {
		b = append(b, byte(unit), byte(unit>>8))
	}

	return b
}

func TestParseWSLList(t *testing.T) {
	t.Parallel()

	want := []string{"Ubuntu-24.04", "docker-desktop", "Debian"}
	for name, data := range map[string][]byte{
		"UTF-16LE, zoals wsl.exe zonder WSL_UTF8": utf16le("Ubuntu-24.04\r\ndocker-desktop\r\nDebian\r\n"),
		"UTF-16LE met BOM":                        append([]byte{0xFF, 0xFE}, utf16le("Ubuntu-24.04\r\ndocker-desktop\r\n\r\nDebian")...),
		"UTF-8, met WSL_UTF8=1":                   []byte("Ubuntu-24.04\r\ndocker-desktop\r\nDebian\r\n"),
		"UTF-8 met BOM en spaties":                []byte("\xEF\xBB\xBF Ubuntu-24.04 \n\ndocker-desktop\nDebian\n"),
	} {
		if got := parseWSLList(data); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q", name, got)
		}
	}
	if got := parseWSLList(nil); len(got) != 0 {
		t.Errorf("lege lijst = %q", got)
	}
	if got := wslText(utf16le("Fout: géén distributie\r\n")); got != "Fout: géén distributie\r\n" {
		t.Errorf("wslText = %q", got)
	}
}

// fakeWSL speelt wsl.exe: --list geeft list met listCode of listErr; een testcommando gaat naar
// during als die er is, en geeft anders code.
type fakeWSL struct {
	mu       sync.Mutex
	list     []byte
	listCode int
	listErr  error
	code     int
	during   func(ctx context.Context, args []string, out io.Writer) (int, error)
	runs     [][]string
}

func (f *fakeWSL) run(ctx context.Context, args []string, out io.Writer) (int, error) {
	f.mu.Lock()
	if slices.Equal(args, []string{"--list", "--quiet"}) {
		defer f.mu.Unlock()
		_, _ = out.Write(f.list) //nolint:errcheck // Een buffer.

		return f.listCode, f.listErr
	}
	f.runs = append(f.runs, slices.Clone(args))
	during, code := f.during, f.code
	f.mu.Unlock()

	if during != nil {
		return during(ctx, args, out)
	}
	fmt.Fprintln(out, "uit wsl")

	return code, nil
}

func (f *fakeWSL) ran() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.runs)
}

// newWSLQueue is een wachtrij met fake als wsl.exe. De shell van de app mag niet draaien: er is
// geen stille val terug op Windows. Op Linux is de proefmap geen Windows-pad; wslDir geeft hem
// daarom een vast voorvoegsel.
func newWSLQueue(t *testing.T, fake *fakeWSL) *queueEnv {
	t.Helper()

	q := newQueueEnv(t, func(_ context.Context, _, command string, _ io.Writer) (int, error) {
		t.Errorf("de shell van de app draaide %q, terwijl WSL gekozen is", command)

		return 1, nil
	})
	if fake != nil {
		UseWSL(q.queue, fake.run)
	}
	q.queue.wslDir = func(dir string) (string, error) { return "/mnt/test" + filepath.ToSlash(dir), nil }

	return q
}

func TestMergeQueueRunsTheTestCommandInWSL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	command := `go test ./... && echo "klaar"`
	checkedOut := make(chan string, 1)
	fake := &fakeWSL{list: utf16le("Debian\r\nUbuntu-24.04\r\n")}
	fake.during = func(_ context.Context, args []string, out io.Writer) (int, error) {
		// args: --distribution, distro, --exec, sh, -c, script, $0, linux, windows, command. De
		// proef-merge draait in WSL in een kopie op het Linux-bestandssysteem (wslPersistentScript).
		windows := args[8]
		want := []string{"--distribution", "Ubuntu-24.04", "--exec", "sh", "-c", wslPersistentScript, "git-client-mx", "/mnt/test" + filepath.ToSlash(windows), windows, command, "0"}
		if !reflect.DeepEqual(args, want) {
			t.Errorf("wsl.exe kreeg %q", args)
		}
		// De proef-merge staat uitgecheckt in de map die WSL krijgt.
		data, err := os.ReadFile(filepath.Join(windows, "b.txt"))
		if err != nil {
			t.Error(err)
		}
		checkedOut <- string(data)
		fmt.Fprintln(out, "ok in WSL")

		return 0, nil
	}
	q := newWSLQueue(t, fake)
	one := q.create("one")
	q.commitIn(one, "b.txt", "uit one\n")

	environment := settings.TestEnvironment{WSL: true, Distro: "Ubuntu-24.04"}
	if err := q.queue.SetTestCommand(ctx, q.root, command); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.SetTestEnvironment(ctx, q.root, environment); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	list := q.waitFor("klaar", itemState("one", QueueReady))
	if got := <-checkedOut; got != "uit one\n" {
		t.Errorf("b.txt in de proef = %q", got)
	}
	item := itemOf(t, list, "one")
	if test := item.Test; test == nil || !test.Passed || !test.WSL || test.Distro != "Ubuntu-24.04" ||
		test.Command != command || !strings.Contains(test.Output, "ok in WSL") || test.Where() != "WSL (Ubuntu-24.04)" {
		t.Errorf("Test = %+v", item.Test)
	}
	if list.TestEnvironment != environment || !list.WSLSupported {
		t.Errorf("de lijst zegt %+v, WSLSupported %v", list.TestEnvironment, list.WSLSupported)
	}
	if left := leftoverTrials(t, q.service.trials); len(left) > 0 {
		t.Errorf("wegwerp-proefmappen over: %v", left)
	}
	if worktrees := q.out("worktree", "list"); strings.Count(worktrees, "trials") > 1 {
		t.Errorf("meer dan de ene blijvende proefwerkmap in git worktree list:\n%s", worktrees)
	}
}

func TestMergeQueueSaysWhenWSLIsMissing(t *testing.T) {
	t.Parallel()

	for name, c := range map[string]struct {
		fake   *fakeWSL
		distro string
		want   string
	}{
		"geen wsl.exe": {
			fake: &fakeWSL{listErr: &exec.Error{Name: "wsl.exe", Err: exec.ErrNotFound}},
			want: "WSL is not installed: wsl.exe was not found",
		},
		"WSL zonder distributie": {
			fake: &fakeWSL{listCode: -1, list: utf16le("Windows Subsystem for Linux has no installed distributions.\r\n")},
			want: "WSL is not ready: Windows Subsystem for Linux has no installed distributions.",
		},
		"een lege lijst": {
			fake: &fakeWSL{},
			want: "WSL has no Linux distribution",
		},
		"een andere distributie": {
			fake:   &fakeWSL{list: []byte("Debian\r\ndocker-desktop\r\n")},
			distro: "Ubuntu-24.04",
			want:   `the WSL distribution "Ubuntu-24.04" is not installed (installed: Debian, docker-desktop)`,
		},
		"zonder WSL in de app": {
			want: errWSLUnsupported.Error(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			q := newWSLQueue(t, c.fake)
			ctx := context.Background()
			one := q.create("one")
			q.commitIn(one, "b.txt", "uit one\n")
			if err := q.queue.SetTestCommand(ctx, q.root, "go test ./..."); err != nil {
				t.Fatal(err)
			}
			// Zo kan het ook zonder WSL in de app in de instellingen staan, zoals na een overstap.
			if err := q.tests.SetTestEnvironment(q.root, settings.TestEnvironment{WSL: true, Distro: c.distro}); err != nil {
				t.Fatal(err)
			}
			if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
				t.Fatal(err)
			}

			item := itemOf(t, q.waitFor("gefaald", itemState("one", QueueFailed)), "one")
			if !strings.Contains(item.Error, c.want) || item.Test != nil {
				t.Errorf("Error = %q, Test = %+v; wil %q", item.Error, item.Test, c.want)
			}
			// Het ligt niet aan de branch: de agent krijgt niets vanzelf, en er draaide niets in WSL.
			if prompt := autoFeedbackPrompt(item, "main", ""); prompt != "" {
				t.Errorf("opdracht voor de agent:\n%s", prompt)
			}
			if c.fake != nil && c.fake.ran() != 0 {
				t.Errorf("er draaide toch iets in WSL: %q", c.fake.runs)
			}
		})
	}
}

// Een code buiten 0-255 komt van wsl.exe zelf, niet van het commando: de tests konden niet draaien.
func TestMergeQueueWhenWSLItselfFails(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := &fakeWSL{list: []byte("Ubuntu-24.04\n"), code: 0xFFFFFFFF}
	q := newWSLQueue(t, fake)
	one := q.create("one")
	q.commitIn(one, "b.txt", "uit one\n")
	if err := q.queue.SetTestCommand(ctx, q.root, "go test ./..."); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.SetTestEnvironment(ctx, q.root, settings.TestEnvironment{WSL: true}); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}

	item := itemOf(t, q.waitFor("gefaald", itemState("one", QueueFailed)), "one")
	if test := item.Test; test == nil || test.Passed || test.ExitCode != -1 || !test.WSL || test.Where() != "WSL" ||
		!strings.Contains(test.Output, "wsl.exe failed with exit code 0xffffffff") {
		t.Errorf("Test = %+v", item.Test)
	}
	if prompt := autoFeedbackPrompt(item, "main", ""); prompt != "" {
		t.Errorf("opdracht voor de agent:\n%s", prompt)
	}
}

func TestSetTestEnvironment(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := &fakeWSL{list: []byte("Ubuntu-24.04\n")}
	native := 0
	var mu sync.Mutex
	q := newQueueEnv(t, func(_ context.Context, _, _ string, _ io.Writer) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		native++

		return 0, nil
	})

	// Zonder WSL in de app kan het niet; de shell van de app kiezen wel.
	assertCode(t, q.queue.SetTestEnvironment(ctx, q.root, settings.TestEnvironment{WSL: true}), CodeUnsupported)
	if err := q.queue.SetTestEnvironment(ctx, q.root, settings.TestEnvironment{}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.queue.WSLDistributions(ctx); err == nil {
		t.Error("WSLDistributions zonder WSL in de app gaf geen fout")
	}

	UseWSL(q.queue, fake.run)
	q.queue.wslDir = func(dir string) (string, error) { return "/mnt/test" + filepath.ToSlash(dir), nil }
	for _, distro := range []string{"-d", "Ubuntu 24.04", "a;b", strings.Repeat("a", maxDistroName+1)} {
		assertCode(t, q.queue.SetTestEnvironment(ctx, q.root, settings.TestEnvironment{WSL: true, Distro: distro}), CodeInvalidArgument)
	}

	// Zonder WSL telt een distributie niet.
	if err := q.queue.SetTestEnvironment(ctx, q.root, settings.TestEnvironment{Distro: "Debian"}); err != nil {
		t.Fatal(err)
	}
	if environment, _ := q.tests.TestEnvironment(q.root); environment != (settings.TestEnvironment{}) {
		t.Errorf("bewaard = %+v", environment)
	}

	one := q.create("one")
	q.commitIn(one, "b.txt", "uit one\n")
	if err := q.queue.SetTestCommand(ctx, q.root, "exit 0"); err != nil {
		t.Fatal(err)
	}
	if err := q.queue.Enqueue(ctx, q.root, one); err != nil {
		t.Fatal(err)
	}
	q.waitFor("klaar in de shell van de app", itemState("one", QueueReady))

	// Het aanbod afslaan wordt onthouden, maar verandert niets aan waar de tests draaien: er begint niets opnieuw.
	if err := q.queue.SetTestEnvironment(ctx, q.root, settings.TestEnvironment{Declined: true}); err != nil {
		t.Fatal(err)
	}
	if environment, _ := q.tests.TestEnvironment(q.root); environment != (settings.TestEnvironment{Declined: true}) {
		t.Errorf("na het afslaan bewaard = %+v", environment)
	}
	list, err := q.queue.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	if item := itemOf(t, list, "one"); item.State != QueueReady || !list.TestEnvironment.Declined {
		t.Errorf("na het afslaan: %s, %+v", item.State, list.TestEnvironment)
	}

	// Naar WSL: wat klaarstond, begint opnieuw, nu in WSL.
	wsl := settings.TestEnvironment{WSL: true, Distro: " Ubuntu-24.04 "}
	if err := q.queue.SetTestEnvironment(ctx, q.root, wsl); err != nil {
		t.Fatal(err)
	}
	list = q.waitFor("klaar in WSL", func(l MergeQueueList) bool {
		item := itemOf(t, l, "one")

		return item.State == QueueReady && item.Test != nil && item.Test.WSL
	})
	if list.TestEnvironment.Distro != "Ubuntu-24.04" || list.TestEnvironment.Declined || fake.ran() != 1 {
		t.Errorf("TestEnvironment = %+v, %d keer in WSL", list.TestEnvironment, fake.ran())
	}

	// Niets veranderd: dan begint er ook niets opnieuw.
	if err := q.queue.SetTestEnvironment(ctx, q.root, wsl); err != nil {
		t.Fatal(err)
	}
	list, err = q.queue.List(ctx, q.root)
	if err != nil {
		t.Fatal(err)
	}
	if item := itemOf(t, list, "one"); item.State != QueueReady {
		t.Errorf("na dezelfde keuze begon het opnieuw: %s", item.State)
	}
	mu.Lock()
	defer mu.Unlock()
	if native != 1 {
		t.Errorf("de shell van de app draaide %d keer", native)
	}
}

func TestWSLDistributions(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	q := newWSLQueue(t, &fakeWSL{list: utf16le("Ubuntu-24.04\r\ndocker-desktop\r\ndocker-desktop-data\r\nDebian\r\n")})
	got, err := q.queue.WSLDistributions(ctx)
	if err != nil || !reflect.DeepEqual(got, []string{"Ubuntu-24.04", "Debian"}) {
		t.Errorf("WSLDistributions = %q, %v", got, err)
	}

	missing := newWSLQueue(t, &fakeWSL{listErr: &exec.Error{Name: "wsl.exe", Err: exec.ErrNotFound}})
	_, err = missing.queue.WSLDistributions(ctx)
	assertCode(t, err, CodeUnsupported)
	if err == nil || !strings.Contains(err.Error(), "WSL is not installed") {
		t.Errorf("zonder wsl.exe: %v", err)
	}
}

func TestFeedbackPromptSaysTheTestsRanInWSL(t *testing.T) {
	t.Parallel()

	for test, want := range map[QueueTest]string{
		{Command: "go test ./...", ExitCode: 1, WSL: true, Distro: "Ubuntu-24.04"}: "The test command, run on Linux in WSL (Ubuntu-24.04):\n\n    go test ./...\n",
		{Command: "go test ./...", ExitCode: 1, WSL: true}:                         "The test command, run on Linux in WSL:\n\n    go test ./...\n",
		{Command: "go test ./...", ExitCode: 1}:                                    "The test command:\n\n    go test ./...\n",
	} {
		prompt := feedbackPrompt(QueueItem{Branch: "agent/one", State: QueueFailed, Test: &test}, "main", "")
		if !strings.Contains(prompt, want) {
			t.Errorf("de opdracht mist %q:\n%s", want, prompt)
		}
	}
}

// Bisect draait hetzelfde testcommando als de wachtrij op de plek die de repository koos: in WSL,
// met de werkmap van de bisect als map. De shell van de app mag niet draaien.
func TestBisectRunsTheTestCommandInWSL(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := &fakeWSL{list: utf16le("Ubuntu-24.04\r\n")}
	fake.during = func(_ context.Context, args []string, out io.Writer) (int, error) {
		// args: --distribution, distro, --exec, sh, -c, script, $0, linux, windows, command. Bisect
		// kan in de werkmap van de gebruiker testen: daarom in de map zelf, zonder kopie.
		if args[5] != wslScript {
			t.Errorf("bisect draaide een ander script dan wslScript:\n%s", args[5])
		}
		if _, err := os.Stat(filepath.Join(args[8], "bug.txt")); err == nil {
			fmt.Fprintln(out, "bug in WSL")

			return 1, nil
		}

		return 0, nil
	}
	e := newBisectEnv(t, 8, 5, nil, func(_ context.Context, _, command string, _ io.Writer) (int, error) {
		t.Errorf("de shell van de app draaide %q, terwijl WSL gekozen is", command)

		return 1, nil
	})
	UseWSL(e.queue, fake.run)
	e.queue.wslDir = func(dir string) (string, error) { return "/mnt/test" + filepath.ToSlash(dir), nil }

	if err := e.queue.SetTestCommand(ctx, e.root, "make test"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue.SetTestEnvironment(ctx, e.root, settings.TestEnvironment{WSL: true, Distro: "Ubuntu-24.04"}); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Start(ctx, e.root, "main", e.hashes[0]); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Run(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	state := e.waitForRun("klaar", finished)
	if state.Phase != BisectFound || state.FirstBad.Hash != e.hashes[5] || state.Run.Problem != "" {
		t.Errorf("phase = %s, first bad = %+v, problem = %q", state.Phase, state.FirstBad, state.Run.Problem)
	}
	if fake.ran() == 0 {
		t.Error("wsl.exe kreeg geen testcommando")
	}
}

// Ontbreekt de gekozen distributie, dan zegt bisect dat en markeert hij niets.
func TestBisectInWSLStopsWhenTheDistributionIsMissing(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	fake := &fakeWSL{list: utf16le("Debian\r\n")}
	e := newBisectEnv(t, 6, 4, nil, func(_ context.Context, _, command string, _ io.Writer) (int, error) {
		t.Errorf("de shell van de app draaide %q, terwijl WSL gekozen is", command)

		return 1, nil
	})
	UseWSL(e.queue, fake.run)

	if err := e.queue.SetTestCommand(ctx, e.root, "make test"); err != nil {
		t.Fatal(err)
	}
	if err := e.queue.SetTestEnvironment(ctx, e.root, settings.TestEnvironment{WSL: true, Distro: "Ubuntu-24.04"}); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Start(ctx, e.root, "main", e.hashes[0]); err != nil {
		t.Fatal(err)
	}
	if err := e.bisect.Run(ctx, e.root); err != nil {
		t.Fatal(err)
	}

	state := e.waitForRun("klaar", finished)
	if !strings.Contains(state.Run.Problem, `"Ubuntu-24.04" is not installed`) || fake.ran() != 0 {
		t.Errorf("problem = %q, wsl runs = %d", state.Run.Problem, fake.ran())
	}
}
