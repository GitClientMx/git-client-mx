// Package voice zet gesproken tekst om in getypte tekst, op de machine zelf: whisper.cpp
// (whisper-cli) met een ggml-model. De audio verlaat de computer niet.
//
// De app bevat het programma en het model niet; Install haalt ze op bij hun uitgever en
// controleert ze op een vaste SHA-256, zodat een gewijzigd bestand nooit start. Er is geen cgo
// nodig: whisper-cli draait als los programma.
package voice

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var (
	// ErrNotInstalled betekent: whisper-cli of het model ontbreekt; Install lost het op.
	ErrNotInstalled = errors.New("voice: speech recognition is not installed")
	// ErrChecksum betekent: een gedownload bestand heeft niet de verwachte SHA-256; het is weggegooid.
	ErrChecksum = errors.New("voice: downloaded file does not match its checksum")
	// ErrBusy betekent: er loopt al een installatie.
	ErrBusy = errors.New("voice: an installation is already running")
	// ErrBadAudio betekent: de opname is geen WAV die whisper kan lezen, of te groot.
	ErrBadAudio = errors.New("voice: the recording is not a usable 16-bit WAV file")
	// ErrBadLanguage betekent: de taalcode is geen "auto" of twee of drie letters.
	ErrBadLanguage = errors.New("voice: invalid language code")
	// ErrBadQuality betekent: de kwaliteit is niet Fast of Accurate.
	ErrBadQuality = errors.New("voice: invalid quality")
)

// Quality is welk model er herkent wordt: Fast is klein en snel, Accurate groot en veel beter in Nederlands, maar ongeveer
// vier keer trager.
type Quality string

const (
	// Fast is het small-model (190 MB).
	Fast Quality = "fast"
	// Accurate is het large-v3-turbo-model (574 MB).
	Accurate Quality = "accurate"
)

// MaxWav is de grootste opname die we transcriberen: bijna vijf minuten 16 kHz mono 16 bit.
const MaxWav = 10 << 20

// maxEntry begrenst wat er uit één bestand van het zip-bestand wordt geschreven.
const maxEntry = 64 << 20

// Asset is een bestand dat Install ophaalt, met de SHA-256 die de uitgever ervan geeft.
type Asset struct {
	URL    string
	SHA256 string
	// Size is de grootte in bytes; alleen voor de voortgang.
	Size int64
}

// Runner start whisper-cli in dir en geeft wat het op stdout schreef. Tests vervangen hem.
type Runner func(ctx context.Context, dir, exe string, args []string) ([]byte, error)

// Engine bewaart het programma en het model in Dir en draait ze.
type Engine struct {
	// Dir is de map met bin\ (whisper-cli en zijn DLL's) en het model.
	Dir string
	// Archive is het zip-bestand met whisper-cli; Model het ggml-model van Fast en AccurateModel dat van Accurate.
	Archive       Asset
	Model         Asset
	AccurateModel Asset
	// ModelFile is de naam van het model van Fast in Dir; AccurateModelFile die van Accurate.
	ModelFile         string
	AccurateModelFile string
	// Program is de naam van whisper-cli in het zip-bestand, zoals "whisper-cli.exe".
	Program string
	HTTP    *http.Client
	Run     Runner
	// Prompt kiest de beginprompt bij een taalcode; nil is PromptFor. De meetrun zet hem om prompts te vergelijken.
	Prompt func(language string) string
	// KeepDir is een map waar elke opname met de herkende tekst in wordt bewaard (zie keep), of leeg: dan wordt
	// er niets bewaard. Alleen voor wie de herkenning wil meten.
	KeepDir string

	installing atomic.Bool
	done       atomic.Int64
	total      atomic.Int64
}

// KeepEnv is de omgevingsvariabele met een map waarin de app elke opname bewaart, met de herkende tekst ernaast. Zonder
// de variabele bewaart de app niets: een opname van je stem blijft alleen staan als je dat zelf aanzet.
const KeepEnv = "GIT_CLIENT_MX_VOICE_KEEP"

// New maakt een Engine voor dit platform, of false als er voor dit platform geen programma is.
func New(dir string) (*Engine, bool) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return nil, false
	}

	return &Engine{
		Dir: dir,
		// whisper.cpp b5907, de CPU-build voor Windows x64.
		Archive: Asset{
			URL:    "https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-x64.zip",
			SHA256: "ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b",
			Size:   9168428,
		},
		// Het multitalige small-model, gequantiseerd: veel beter in Nederlands dan base, en nog
		// snel genoeg op een CPU.
		Model: Asset{
			URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-small-q5_1.bin",
			SHA256: "ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb",
			Size:   190085487,
		},
		// Het large-v3-turbo-model, gequantiseerd: in de meting ruim twee keer minder woordfouten dan small op
		// spontane zinnen, maar ongeveer vier keer trager. De decoder is klein, daarom is het niet trager dan medium.
		AccurateModel: Asset{
			URL:    "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-large-v3-turbo-q5_0.bin",
			SHA256: "394221709cd5ad1f40c46e6031ca61bce88931e6e088c188294c6d5a55ffa7e2",
			Size:   574041195,
		},
		ModelFile:         "ggml-small-q5_1.bin",
		AccurateModelFile: "ggml-large-v3-turbo-q5_0.bin",
		Program:           "whisper-cli.exe",
		HTTP:              &http.Client{Timeout: 30 * time.Minute},
		KeepDir:           os.Getenv(KeepEnv),
	}, true
}

func (e *Engine) binDir() string { return filepath.Join(e.Dir, "bin") }

// model geeft het model en de bestandsnaam bij een kwaliteit.
func (e *Engine) model(quality Quality) (Asset, string, error) {
	switch quality {
	case Fast:
		return e.Model, e.ModelFile, nil
	case Accurate:
		return e.AccurateModel, e.AccurateModelFile, nil
	}

	return Asset{}, "", ErrBadQuality
}

// HasModel zegt of het model van deze kwaliteit er staat.
func (e *Engine) HasModel(quality Quality) bool {
	_, file, err := e.model(quality)

	return err == nil && file != "" && fileExists(filepath.Join(e.Dir, file))
}

// Installed zegt of whisper-cli en minstens één model er staan: dan kan er gedicteerd worden.
func (e *Engine) Installed() bool {
	return fileExists(filepath.Join(e.binDir(), e.Program)) && (e.HasModel(Fast) || e.HasModel(Accurate))
}

func fileExists(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info.Mode().IsRegular()
}

// Progress geeft hoeveel bytes er van de installatie binnen zijn, hoeveel het er samen zijn, en
// of er een installatie loopt.
func (e *Engine) Progress() (done, total int64, installing bool) {
	return e.done.Load(), e.total.Load(), e.installing.Load()
}

// Install haalt whisper-cli en het model van deze kwaliteit op en zet ze klaar. Wat er al staat blijft staan. Het
// annuleren van ctx stopt de download en laat geen half bestand achter.
func (e *Engine) Install(ctx context.Context, quality Quality) error {
	asset, modelFile, err := e.model(quality)
	if err != nil {
		return err
	}

	if !e.installing.CompareAndSwap(false, true) {
		return ErrBusy
	}
	defer e.installing.Store(false)

	e.done.Store(0)
	e.total.Store(0)

	programMissing := !fileExists(filepath.Join(e.binDir(), e.Program))
	modelMissing := !fileExists(filepath.Join(e.Dir, modelFile))

	if programMissing {
		e.total.Add(e.Archive.Size)
	}

	if modelMissing {
		e.total.Add(asset.Size)
	}

	if err := os.MkdirAll(e.Dir, 0o755); err != nil {
		return err
	}

	if programMissing {
		if err := e.installProgram(ctx); err != nil {
			return err
		}
	}

	if modelMissing {
		part := filepath.Join(e.Dir, modelFile+".part")
		defer os.Remove(part)

		if err := e.download(ctx, asset, part); err != nil {
			return err
		}
		if err := os.Rename(part, filepath.Join(e.Dir, modelFile)); err != nil {
			return err
		}
	}

	return nil
}

// Remove haalt alles weg wat Install neerzette.
func (e *Engine) Remove() error {
	if e.installing.Load() {
		return ErrBusy
	}

	return errors.Join(
		os.RemoveAll(e.binDir()),
		removeIfThere(filepath.Join(e.Dir, e.ModelFile)),
		removeIfThere(filepath.Join(e.Dir, e.AccurateModelFile)),
	)
}

// removeIfThere haalt een bestand weg en vindt het niet erg als het er niet was.
func removeIfThere(path string) error {

	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

// installProgram haalt het zip-bestand op en zet whisper-cli met zijn DLL's in bin\. Het zip-bestand
// is al gecontroleerd; alleen de bestanden die whisper-cli nodig heeft gaan eruit, op hun
// bestandsnaam, zodat een pad in het archief nergens heen schrijft.
func (e *Engine) installProgram(ctx context.Context) error {
	archive := filepath.Join(e.Dir, "whisper.zip.part")
	defer os.Remove(archive)

	if err := e.download(ctx, e.Archive, archive); err != nil {
		return err
	}

	staging := e.binDir() + ".part"
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	if err := os.MkdirAll(staging, 0o755); err != nil {
		return err
	}

	reader, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer reader.Close()

	found := false
	for _, entry := range reader.File {
		name := filepath.Base(filepath.FromSlash(entry.Name))
		isProgram := strings.EqualFold(name, e.Program)

		if entry.FileInfo().IsDir() || (!isProgram && !strings.EqualFold(filepath.Ext(name), ".dll")) {
			continue
		}

		if err := extract(entry, filepath.Join(staging, name)); err != nil {
			return err
		}
		found = found || isProgram
	}

	if !found {
		return fmt.Errorf("voice: %s is not in the downloaded archive", e.Program)
	}

	if err := os.RemoveAll(e.binDir()); err != nil {
		return err
	}

	return os.Rename(staging, e.binDir())
}

func extract(entry *zip.File, to string) error {
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}

	_, err = io.Copy(out, io.LimitReader(in, maxEntry))

	return errors.Join(err, out.Close())
}

// download haalt asset op naar path en controleert de SHA-256. Bij een afwijking of fout blijft
// er niets staan.
func (e *Engine) download(ctx context.Context, asset Asset, path string) (err error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return err
	}

	response, err := e.HTTP.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("voice: %s answered %s", asset.URL, response.Status)
	}

	out, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(path)
		}
	}()

	hash := sha256.New()

	if _, err = io.Copy(io.MultiWriter(out, hash, progressWriter{engine: e}), response.Body); err != nil {
		out.Close()

		return err
	}

	if err := out.Close(); err != nil {
		return err
	}

	if !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), asset.SHA256) {
		return ErrChecksum
	}

	return nil
}

// progressWriter telt mee hoeveel bytes er binnen zijn.
type progressWriter struct {
	engine *Engine
}

func (w progressWriter) Write(p []byte) (int, error) {
	w.engine.done.Add(int64(len(p)))

	return len(p), nil
}

var languagePattern = regexp.MustCompile(`^(auto|[a-z]{2,3})$`)

// Transcribe zet een opname (16 kHz mono 16 bit WAV) om in tekst. language is "auto" of een
// taalcode als "nl" of "en"; quality kiest het model. Een opname zonder spraak geeft een lege tekst.
func (e *Engine) Transcribe(ctx context.Context, wav []byte, language string, quality Quality) (string, error) {
	_, modelFile, err := e.model(quality)
	if err != nil {
		return "", err
	}

	if !fileExists(filepath.Join(e.binDir(), e.Program)) || !e.HasModel(quality) {
		return "", ErrNotInstalled
	}

	if !languagePattern.MatchString(language) {
		return "", ErrBadLanguage
	}

	if len(wav) < 44 || len(wav) > MaxWav || string(wav[0:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return "", ErrBadAudio
	}

	// Bestandsnamen relatief aan Dir: whisper-cli opent ze met de ANSI-codepage, waar een
	// gebruikersnaam met een accent in een absoluut pad op stukloopt.
	file, err := os.CreateTemp(e.Dir, "dictation-*.wav")
	if err != nil {
		return "", err
	}
	name := filepath.Base(file.Name())
	defer os.Remove(file.Name())

	if _, err := file.Write(wav); err != nil {
		file.Close()

		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	run := e.Run
	if run == nil {
		run = runProgram
	}

	prompt := PromptFor
	if e.Prompt != nil {
		prompt = e.Prompt
	}

	args := []string{"-m", modelFile, "-f", name, "-l", language, "-nt", "-np", "-t", strconv.Itoa(threads()), "--prompt", prompt(language)}
	out, err := run(ctx, e.Dir, filepath.Join("bin", e.Program), args)
	if err != nil {
		return "", err
	}

	text := Clean(string(out))
	e.keep(wav, text)

	return text, nil
}

// keep zet de opname en de herkende tekst in KeepDir, als <tijd>.wav en <tijd>.txt. De tekst is wat whisper hoorde: wie
// de meetset wil maken, verbetert hem naar wat er gezegd is. Een fout hier is niet erg genoeg om een dictaat te laten
// mislukken, dus bewaren is best effort.
func (e *Engine) keep(wav []byte, text string) {
	if e.KeepDir == "" {
		return
	}

	if err := os.MkdirAll(e.KeepDir, 0o700); err != nil {
		return
	}

	base := filepath.Join(e.KeepDir, time.Now().Format("20060102-150405.000"))

	if err := os.WriteFile(base+".wav", wav, 0o600); err != nil {
		return
	}

	_ = os.WriteFile(base+".txt", []byte(text+"\n"), 0o600)
}

// Vocabulary is de beginprompt voor whisper. Zonder kent het git-termen niet en maakt het van
// "git status" bijvoorbeeld "gittestaltes"; woorden in de prompt worden waarschijnlijker en
// goed gespeld. De prompt hoeft geen zin te zijn.
const Vocabulary = "Git, git status, git diff, git log, commit, branch, merge, rebase, stash, " +
	"cherry-pick, pull request, push, pull, fetch, worktree, repository, staged, Claude Code."

// VocabularyDutch is de beginprompt bij Nederlands. Whisper pakt de taal en de schrijfwijze uit de prompt op:
// een Nederlandse zin met de Engelse git-termen erin leert het dat "commit" en "branch" Engelse woorden blijven
// in een Nederlandse zin, en niet "kommit" of "brensj" worden.
//
// De tweede helft zet de termen die whisper anders verkeerd schrijft (bisect, refactor, amend, revert, squash, reflog)
// in zinnen: uit een zin pakt whisper schrijfwijze en vervoeging beter op dan uit een rij. In de meting scheelde dat
// ongeveer drie procentpunt woordfouten ten opzichte van alleen de eerste helft. Houd de prompt onder de ca. 224 tokens
// die whisper meeneemt.
const VocabularyDutch = "Maak een nieuwe branch en doe een rebase op main. Bekijk de git status en de git diff, " +
	"stage de wijzigingen, commit ze en push de commit. Open een pull request voor de worktree van Claude Code. " +
	"Doe een merge, een stash, een cherry-pick, een fetch en een pull in de repository. " +
	"Ik doe een bisect om de bug te vinden en een refactor om de code op te schonen. " +
	"De branch is gemerged met de hoofdbranch, dus ik squash de commits, amend de laatste en push naar origin/main. " +
	"Ik maak een changelog, zet er een tag op en kijk in de reflog en de blame wie de revert deed."

// PromptFor is de beginprompt voor een taalcode: de Nederlandse bij "nl", anders de Engelse. Een Engelse prompt
// bij een andere taal is bewust: zonder prompt kent whisper de git-termen niet, en de termen zelf zijn Engels.
func PromptFor(language string) string {
	if language == "nl" {
		return VocabularyDutch
	}

	return Vocabulary
}

// threads is het aantal threads voor whisper: de helft van de kernen, 2 tot 8. De app moet
// bruikbaar blijven terwijl er getranscribeerd wordt.
func threads() int {
	return max(2, min(8, runtime.NumCPU()/2))
}

func runProgram(ctx context.Context, dir, exe string, args []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = dir
	cmd.SysProcAttr = sysProcAttr()

	var stderr strings.Builder
	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, fmt.Errorf("voice: whisper-cli failed: %w: %s", err, strings.TrimSpace(tail(stderr.String(), 400)))
	}

	return out, nil
}

func tail(text string, n int) string {
	if len(text) <= n {
		return text
	}

	return text[len(text)-n:]
}

var annotation = regexp.MustCompile(`\[[A-Z_ ]+\]`)

// misheard zijn woorden die whisper (small) steeds verkeerd verstaat, ook met het goede woord in de prompt, en die
// in gewone tekst niet voorkomen. Houd de lijst kort en alleen voor woorden die nergens anders voor kunnen staan:
// "stage" of "tag" horen er niet in, die zijn zelf echte woorden.
var misheard = []struct {
	pattern *regexp.Regexp
	right   string
}{
	{regexp.MustCompile(`(?i)\bbeleem\b`), "blame"},
	{regexp.MustCompile(`(?i)\brevioven\b`), "reviewen"},
}

// Clean maakt van de uitvoer van whisper-cli de tekst: één regel, zonder markeringen als
// [BLANK_AUDIO] voor stilte en geluiden, en met de woorden van `misheard` verbeterd.
func Clean(raw string) string {
	text := annotation.ReplaceAllString(raw, " ")

	for _, fix := range misheard {
		text = fix.pattern.ReplaceAllString(text, fix.right)
	}

	return strings.Join(strings.Fields(text), " ")
}
