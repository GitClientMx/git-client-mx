package voice

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sum(data []byte) string {
	h := sha256.Sum256(data)

	return hex.EncodeToString(h[:])
}

// zipOf bouwt een zip-bestand met de gegeven bestanden, in volgorde.
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)

	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	return buffer.Bytes()
}

// engineWith zet een Engine op die van een testserver downloadt.
func engineWith(t *testing.T, archive, model []byte) (*Engine, *httptest.Server) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/whisper.zip":
			_, _ = w.Write(archive)
		case "/model.bin":
			_, _ = w.Write(model)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	return &Engine{
		Dir:       t.TempDir(),
		Archive:   Asset{URL: server.URL + "/whisper.zip", SHA256: sum(archive), Size: int64(len(archive))},
		Model:     Asset{URL: server.URL + "/model.bin", SHA256: sum(model), Size: int64(len(model))},
		ModelFile: "model.bin",
		Program:   "whisper-cli.exe",
		HTTP:      server.Client(),
	}, server
}

func validArchive(t *testing.T) []byte {
	t.Helper()

	return zipOf(t, map[string]string{
		"Release/whisper-cli.exe": "program",
		"Release/whisper.dll":     "dll",
		"Release/ggml.dll":        "dll",
		"Release/bench.exe":       "not needed",
		"Release/readme.txt":      "not needed",
	})
}

func TestInstallPlacesProgramAndModel(t *testing.T) {
	engine, _ := engineWith(t, validArchive(t), []byte("model data"))

	if engine.Installed() {
		t.Fatal("Installed before Install")
	}

	if err := engine.Install(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !engine.Installed() {
		t.Fatal("not Installed after Install")
	}

	for _, name := range []string{"whisper-cli.exe", "whisper.dll", "ggml.dll"} {
		if _, err := os.Stat(filepath.Join(engine.Dir, "bin", name)); err != nil {
			t.Errorf("%s missing: %v", name, err)
		}
	}

	for _, name := range []string{"bench.exe", "readme.txt"} {
		if _, err := os.Stat(filepath.Join(engine.Dir, "bin", name)); err == nil {
			t.Errorf("%s should not be extracted", name)
		}
	}

	done, total, installing := engine.Progress()
	if installing || done != total {
		t.Errorf("Progress() = %d of %d, installing %v; want complete and idle", done, total, installing)
	}
}

func TestInstallRejectsAChangedModel(t *testing.T) {
	engine, _ := engineWith(t, validArchive(t), []byte("model data"))
	engine.Model.SHA256 = sum([]byte("something else"))

	err := engine.Install(context.Background())

	if !errors.Is(err, ErrChecksum) {
		t.Fatalf("Install() = %v, want ErrChecksum", err)
	}
	if engine.Installed() {
		t.Error("a model with the wrong checksum must not count as installed")
	}

	entries, _ := os.ReadDir(engine.Dir)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".part") && !entry.IsDir() {
			t.Errorf("leftover download %s", entry.Name())
		}
	}
}

func TestInstallRejectsAChangedArchive(t *testing.T) {
	engine, _ := engineWith(t, validArchive(t), []byte("model data"))
	engine.Archive.SHA256 = sum([]byte("something else"))

	if err := engine.Install(context.Background()); !errors.Is(err, ErrChecksum) {
		t.Fatalf("Install() = %v, want ErrChecksum", err)
	}

	if _, err := os.Stat(filepath.Join(engine.Dir, "bin", "whisper-cli.exe")); err == nil {
		t.Error("nothing from an unverified archive may be extracted")
	}
}

func TestInstallIgnoresPathsInTheArchive(t *testing.T) {
	archive := zipOf(t, map[string]string{
		"../../evil.dll":          "escape",
		"Release/whisper-cli.exe": "program",
	})
	engine, _ := engineWith(t, archive, []byte("model data"))

	if err := engine.Install(context.Background()); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(filepath.Dir(engine.Dir), "evil.dll")); err == nil {
		t.Error("a dll with ../ in its name was written outside the folder")
	}
	if _, err := os.Stat(filepath.Join(engine.Dir, "bin", "evil.dll")); err != nil {
		t.Errorf("the dll should be extracted by its file name only: %v", err)
	}
}

func TestInstallFailsWithoutTheProgram(t *testing.T) {
	engine, _ := engineWith(t, zipOf(t, map[string]string{"Release/other.dll": "x"}), []byte("model data"))

	if err := engine.Install(context.Background()); err == nil {
		t.Fatal("Install() succeeded with an archive that has no whisper-cli")
	}
}

func TestInstallKeepsWhatIsThere(t *testing.T) {
	engine, server := engineWith(t, validArchive(t), []byte("model data"))

	if err := engine.Install(context.Background()); err != nil {
		t.Fatal(err)
	}

	server.Close()

	if err := engine.Install(context.Background()); err != nil {
		t.Fatalf("a second Install must not download again: %v", err)
	}
}

func TestInstallFailsOnAnHTTPError(t *testing.T) {
	engine, _ := engineWith(t, validArchive(t), []byte("model data"))
	engine.Archive.URL += "-missing"

	if err := engine.Install(context.Background()); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("Install() = %v, want a 404 error", err)
	}
}

func TestInstallCancelled(t *testing.T) {
	engine, _ := engineWith(t, validArchive(t), []byte("model data"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := engine.Install(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Install() = %v, want context.Canceled", err)
	}
	if _, _, installing := engine.Progress(); installing {
		t.Error("still installing after cancel")
	}
}

func TestRemove(t *testing.T) {
	engine, _ := engineWith(t, validArchive(t), []byte("model data"))

	if err := engine.Install(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := engine.Remove(); err != nil {
		t.Fatal(err)
	}
	if engine.Installed() {
		t.Error("still installed after Remove")
	}
}

// wavFile is een geldige kop plus wat stilte.
func wavFile() []byte {
	data := make([]byte, 64)
	copy(data[0:4], "RIFF")
	copy(data[8:12], "WAVE")

	return data
}

func installed(t *testing.T) *Engine {
	t.Helper()

	engine, _ := engineWith(t, validArchive(t), []byte("model data"))
	if err := engine.Install(context.Background()); err != nil {
		t.Fatal(err)
	}

	return engine
}

func TestTranscribeRunsWhisperOnTheRecording(t *testing.T) {
	engine := installed(t)

	var gotDir, gotExe string
	var gotArgs []string
	var recorded []byte

	engine.Run = func(_ context.Context, dir, exe string, args []string) ([]byte, error) {
		gotDir, gotExe, gotArgs = dir, exe, args

		// Het bestand moet er nu zijn, onder de naam uit de argumenten, relatief aan dir.
		for i, arg := range args {
			if arg == "-f" {
				recorded, _ = os.ReadFile(filepath.Join(dir, args[i+1]))
			}
		}

		return []byte(" Hello  world.\n[BLANK_AUDIO]\n"), nil
	}

	text, err := engine.Transcribe(context.Background(), wavFile(), "nl")
	if err != nil {
		t.Fatal(err)
	}

	if text != "Hello world." {
		t.Errorf("text = %q, want %q", text, "Hello world.")
	}
	if gotDir != engine.Dir || gotExe != filepath.Join("bin", "whisper-cli.exe") {
		t.Errorf("ran %q in %q", gotExe, gotDir)
	}
	if !bytes.Equal(recorded, wavFile()) {
		t.Error("whisper did not get the recording")
	}

	joined := strings.Join(gotArgs, " ")
	for _, want := range []string{"-m model.bin", "-l nl", "-nt", "-np", "--prompt " + VocabularyDutch} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q lack %q", joined, want)
		}
	}

	left, _ := filepath.Glob(filepath.Join(engine.Dir, "dictation-*.wav"))
	if len(left) != 0 {
		t.Errorf("the recording was left behind: %v", left)
	}
}

func TestTranscribeUsesAnOverridingPrompt(t *testing.T) {
	engine := installed(t)
	engine.Prompt = func(language string) string { return "custom " + language }

	var gotArgs []string
	engine.Run = func(_ context.Context, _, _ string, args []string) ([]byte, error) {
		gotArgs = args

		return []byte("ok"), nil
	}

	if _, err := engine.Transcribe(context.Background(), wavFile(), "en"); err != nil {
		t.Fatal(err)
	}

	if joined := strings.Join(gotArgs, " "); !strings.Contains(joined, "--prompt custom en") {
		t.Errorf("args %q lack the overriding prompt", joined)
	}
}

func TestTranscribeKeepsTheRecordingOnlyWhenAsked(t *testing.T) {
	engine := installed(t)
	engine.Run = func(context.Context, string, string, []string) ([]byte, error) {
		return []byte(" Hallo wereld.\n"), nil
	}

	if _, err := engine.Transcribe(context.Background(), wavFile(), "nl"); err != nil {
		t.Fatal(err)
	}

	engine.KeepDir = filepath.Join(t.TempDir(), "kept")
	if _, err := engine.Transcribe(context.Background(), wavFile(), "nl"); err != nil {
		t.Fatal(err)
	}

	wavs, _ := filepath.Glob(filepath.Join(engine.KeepDir, "*.wav"))
	texts, _ := filepath.Glob(filepath.Join(engine.KeepDir, "*.txt"))

	if len(wavs) != 1 || len(texts) != 1 {
		t.Fatalf("kept %d recordings and %d texts, want 1 and 1", len(wavs), len(texts))
	}

	if text, _ := os.ReadFile(texts[0]); string(text) != "Hallo wereld.\n" {
		t.Errorf("kept text = %q", text)
	}

	if kept, _ := os.ReadFile(wavs[0]); !bytes.Equal(kept, wavFile()) {
		t.Error("the kept recording differs from the one transcribed")
	}
}

func TestPromptForFollowsTheLanguage(t *testing.T) {
	cases := map[string]string{
		"nl":   VocabularyDutch,
		"en":   Vocabulary,
		"auto": Vocabulary,
		"de":   Vocabulary,
	}

	for language, want := range cases {
		if got := PromptFor(language); got != want {
			t.Errorf("PromptFor(%q) = %q, want %q", language, got, want)
		}
	}

	// Elk git-woord dat de Engelse prompt leert, hoort ook in de Nederlandse te staan.
	for _, term := range []string{"git status", "git diff", "commit", "branch", "merge", "rebase", "stash", "cherry-pick", "pull request", "push", "pull", "fetch", "worktree", "repository", "Claude Code", "bisect", "refactor", "squash", "amend", "revert", "reflog", "blame", "changelog"} {
		if !strings.Contains(VocabularyDutch, term) {
			t.Errorf("the Dutch prompt lacks %q", term)
		}
	}
}

func TestTranscribeChecksItsInput(t *testing.T) {
	engine := installed(t)
	engine.Run = func(context.Context, string, string, []string) ([]byte, error) {
		t.Fatal("whisper must not run for invalid input")

		return nil, nil
	}

	tooBig := append(wavFile(), make([]byte, MaxWav)...)
	notWav := []byte(strings.Repeat("x", 64))

	cases := []struct {
		name     string
		wav      []byte
		language string
		want     error
	}{
		{"empty", nil, "nl", ErrBadAudio},
		{"not a wav", notWav, "nl", ErrBadAudio},
		{"too big", tooBig, "nl", ErrBadAudio},
		{"option as language", wavFile(), "--print-colors", ErrBadLanguage},
		{"uppercase language", wavFile(), "NL", ErrBadLanguage},
		{"empty language", wavFile(), "", ErrBadLanguage},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := engine.Transcribe(context.Background(), c.wav, c.language); !errors.Is(err, c.want) {
				t.Errorf("Transcribe() = %v, want %v", err, c.want)
			}
		})
	}
}

func TestTranscribeNeedsAnInstallation(t *testing.T) {
	engine, _ := engineWith(t, validArchive(t), []byte("model data"))

	if _, err := engine.Transcribe(context.Background(), wavFile(), "auto"); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("Transcribe() = %v, want ErrNotInstalled", err)
	}
}

func TestTranscribePassesOnAFailure(t *testing.T) {
	engine := installed(t)
	boom := errors.New("boom")
	engine.Run = func(context.Context, string, string, []string) ([]byte, error) { return nil, boom }

	if _, err := engine.Transcribe(context.Background(), wavFile(), "auto"); !errors.Is(err, boom) {
		t.Fatalf("Transcribe() = %v, want boom", err)
	}
}

func TestClean(t *testing.T) {
	cases := map[string]string{
		"":                                  "",
		" [BLANK_AUDIO]\n":                  "",
		" Hallo wereld.\n":                  "Hallo wereld.",
		"[MUZIEK] Dit is  een\ntest [KLAP]": "Dit is een test",
		"Use [the] array":                   "Use [the] array",
		"(lachen) ja":                       "(lachen) ja",
		"Zoek met git-beleem wie dit deed":  "Zoek met git-blame wie dit deed",
		"Beleem de regel":                   "blame de regel",
		"Ik moet het revioven":              "Ik moet het reviewen",
		"De beleemde regel":                 "De beleemde regel",
		"Doe een stage en zet een tag":      "Doe een stage en zet een tag",
	}

	for raw, want := range cases {
		if got := Clean(raw); got != want {
			t.Errorf("Clean(%q) = %q, want %q", raw, got, want)
		}
	}
}
