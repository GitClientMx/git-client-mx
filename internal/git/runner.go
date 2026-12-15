// Package git voert git-commando's uit en zet de uitvoer om naar Go-structuren.
//
// Het package weet niets van Wails of van de frontend: de services in internal/services
// gebruiken het, en een latere MCP-server kan dat ook. Daardoor is alles hier met een
// gewone `go test` en een echte git-installatie te testen.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// hiddenArg staat in het commandolog en in een foutmelding op de plek van een argument dat er niet in hoort.
// gitWaitDelay is hoe lang een aanroep na annuleren of afloop nog op de uitvoerpijpen wacht. Een
// achtergebleven kindproces (hook, credential helper, ssh-ControlPersist) houdt ze anders open.
const gitWaitDelay = 5 * time.Second

const hiddenArg = "<hidden>"

type hiddenArgsKey struct{}

// WithHiddenArgs zegt dat de argumenten op deze plaatsen (nul-gebaseerd, in de args die aan Run of Read gaan) wel naar
// git gaan, maar niet in het commandolog en niet in een foutmelding komen. Voor een waarde die een geheim kan zijn,
// zoals de zoekwaarde van `git log -S`. Git zelf krijgt het argument gewoon.
func WithHiddenArgs(ctx context.Context, indexes ...int) context.Context {
	return context.WithValue(ctx, hiddenArgsKey{}, indexes)
}

// shownArgs geeft args met de verborgen plaatsen vervangen door hiddenArg; zonder verborgen plaatsen is het args zelf.
func shownArgs(ctx context.Context, args []string) []string {
	indexes, _ := ctx.Value(hiddenArgsKey{}).([]int)
	if len(indexes) == 0 {
		return args
	}

	shown := slices.Clone(args)
	for _, index := range indexes {
		if index >= 0 && index < len(shown) {
			shown[index] = hiddenArg
		}
	}

	return shown
}

// ErrGitNotFound betekent dat er geen git-binary op het PATH staat.
var ErrGitNotFound = errors.New("git: executable not found in PATH")

// Error is een git-aanroep die met een andere exitcode dan 0 eindigde.
type Error struct {
	Args     []string
	ExitCode int
	Stderr   string
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: exit %d: %s", strings.Join(e.Args, " "), e.ExitCode, e.Stderr)
}

// Runner start git met vaste opties en omgeving. Een Runner is veilig voor gelijktijdig gebruik.
type Runner struct {
	mu     sync.Mutex
	binary string
	// extraEnv komt bovenop de vaste omgeving, zoals de variabelen voor askpass.
	extraEnv []string
	// lookPath is te vervangen in tests.
	lookPath func(string) (string, error)
	// pause wacht tussen twee pogingen, zie wait. Nil betekent echt wachten; te vervangen in tests.
	pause func(ctx context.Context, d time.Duration) error
	// treeDiffArgBytes vervangt de constante met die naam als hij groter is dan 0; voor tests.
	treeDiffArgBytes int
	// guard geeft per map de -c-opties die niet-vertrouwde commando's uit de config dempen; nil als er geen is.
	guard func(ctx context.Context, dir string) []string
	// log onthoudt elke aanroep voor het commandolog; nil als er geen is.
	log *CommandLog
}

// wait wacht d, of korter als ctx eerder afloopt; dan is de fout die van ctx.
func (r *Runner) wait(ctx context.Context, d time.Duration) error {
	if r.pause != nil {
		return r.pause(ctx, d)
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// SetExtraEnv zet omgevingsvariabelen ("NAAM=waarde") die elk git-commando meekrijgt, bovenop de
// vaste. Bedoeld voor bij het starten van de app.
func (r *Runner) SetExtraEnv(env []string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.extraEnv = append([]string(nil), env...)
}

// NewRunner maakt een Runner. Het pad naar git wordt pas bij de eerste aanroep opgezocht, zodat
// de app ook start als git ontbreekt en dat dan netjes kan melden.
func NewRunner() *Runner {
	return &Runner{lookPath: exec.LookPath, log: NewCommandLog()}
}

// Binary geeft het pad naar de git-binary.
func (r *Runner) Binary() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Alleen een gevonden pad onthouden: installeert de gebruiker git terwijl de app draait, dan
	// werkt de volgende aanroep gewoon.
	if r.binary != "" {
		return r.binary, nil
	}

	path, err := r.lookPath("git")
	if err != nil {
		return "", ErrGitNotFound
	}
	r.binary = path

	return path, nil
}

// Run voert git uit in dir en geeft stdout terug. Bij een exitcode anders dan 0 is de fout een *Error.
//
// Gebruik Run voor commando's die iets veranderen; voor alleen lezen is Read beter.
func (r *Runner) Run(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return r.run(ctx, dir, false, nil, args)
}

// RunInput is Run met input op stdin, zoals een commitbericht of een lijst paden.
func (r *Runner) RunInput(ctx context.Context, dir string, input []byte, args ...string) ([]byte, error) {
	return r.run(ctx, dir, false, input, args)
}

// Read voert een git-commando uit dat alleen leest.
//
// Met --no-optional-locks schrijft git onderweg niets terug (zoals de index-cache bij `status`), zodat
// een verversing op de achtergrond een git-commando in de terminal van de gebruiker niet blokkeert.
func (r *Runner) Read(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return r.run(ctx, dir, true, nil, args)
}

func (r *Runner) run(ctx context.Context, dir string, readOnly bool, input []byte, args []string) ([]byte, error) {
	return r.runEnv(ctx, dir, readOnly, input, args, nil)
}

// quietEnv laat git en wat het aanroept niets vragen: geen askpass-dialoog van de app, geen
// venster van de Git Credential Manager, geen ssh-wachtwoord. Wat een vraag nodig heeft, mislukt.
// Later in de omgeving telt: dit overschrijft de askpass-variabelen van SetExtraEnv.
var quietEnv = []string{"GIT_ASKPASS=", "SSH_ASKPASS=", "SSH_ASKPASS_REQUIRE=never", "GCM_INTERACTIVE=never", "GIT_TERMINAL_PROMPT=0"}

// RunQuietly is Run zonder dat git iets aan de gebruiker kan vragen; voor werk op de
// achtergrond, zoals vanzelf ophalen.
func (r *Runner) RunQuietly(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return r.runEnv(ctx, dir, false, nil, args, quietEnv)
}

func (r *Runner) runEnv(ctx context.Context, dir string, readOnly bool, input []byte, args, extraEnv []string) ([]byte, error) {
	return r.runTee(ctx, dir, readOnly, input, args, extraEnv, nil)
}

// ReadTee is Read, maar geeft ook alles wat git op stdout schrijft aan tee terwijl het binnenkomt:
// voor een commando dat lang duurt en waarvan de uitvoer iets over de voortgang zegt. tee mag niet
// blokkeren en wordt niet gelijktijdig aangeroepen.
func (r *Runner) ReadTee(ctx context.Context, dir string, tee io.Writer, args ...string) ([]byte, error) {
	return r.runTee(ctx, dir, true, nil, args, nil, tee)
}

func (r *Runner) runTee(ctx context.Context, dir string, readOnly bool, input []byte, args, extraEnv []string, tee io.Writer) ([]byte, error) {
	binary, err := r.Binary()
	if err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, binary, append(r.baseArgsFor(ctx, dir, readOnly), withSafeDiff(args)...)...)
	cmd.Dir = dir
	cmd.Env = append(r.environment(), extraEnv...)
	cmd.SysProcAttr = sysProcAttr()
	cmd.WaitDelay = gitWaitDelay
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	if tee != nil {
		cmd.Stdout = io.MultiWriter(&stdout, tee)
	}
	cmd.Stderr = &stderr

	// shown is wat het commandolog en een foutmelding van de argumenten laten zien (zie WithHiddenArgs).
	shown := shownArgs(ctx, args)

	started := time.Now()
	err = cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		r.note(dir, readOnly, shown, started, -1, ctxErr.Error())

		return nil, ctxErr
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		text := message(stderr.Bytes(), stdout.Bytes())
		r.note(dir, readOnly, shown, started, exitErr.ExitCode(), text)

		return stdout.Bytes(), &Error{Args: shown, ExitCode: exitErr.ExitCode(), Stderr: text}
	}
	if err != nil {
		r.note(dir, readOnly, shown, started, -1, err.Error())

		return nil, fmt.Errorf("git %s: %w", strings.Join(shown, " "), err)
	}
	r.note(dir, readOnly, shown, started, 0, "")

	return stdout.Bytes(), nil
}

// Result is alles wat een aanroep opleverde: uitvoer, foutuitvoer en exitcode.
type Result struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// noAbbreviations laat git een afgekorte lange optie weigeren. Git leest "--del" anders als
// --delete en "--forc" als --force, en de controle van de assistent (assistant.Check) kent alleen
// de volledige namen: zo'n afkorting zou er ongezien langs gaan. Git kent deze variabele sinds
// 2.24; hij heet een testvariabele, maar doet precies dit.
const noAbbreviations = "GIT_TEST_DISALLOW_ABBREVIATED_OPTIONS=true"

// Exec voert git uit en geeft alles terug, ook bij een andere exitcode dan 0: voor de assistent,
// die zelf moet lezen wat git zei. De fout is alleen gezet als git niet kon starten of ctx afliep.
// Met readOnly komt --no-optional-locks erbij, zoals bij Read. De argumenten komen van Claude,
// dus afgekorte opties weigert git hier (zie noAbbreviations).
func (r *Runner) Exec(ctx context.Context, dir string, readOnly bool, args ...string) (Result, error) {
	binary, err := r.Binary()
	if err != nil {
		return Result{}, err
	}

	cmd := exec.CommandContext(ctx, binary, append(r.baseArgsFor(ctx, dir, readOnly), withSafeDiff(args)...)...)
	cmd.Dir = dir
	cmd.Env = append(r.environment(), noAbbreviations)
	cmd.SysProcAttr = sysProcAttr()
	cmd.WaitDelay = gitWaitDelay

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	started := time.Now()
	err = cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		r.note(dir, readOnly, args, started, -1, ctxErr.Error())

		return Result{}, ctxErr
	}

	result := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		result.ExitCode = exitErr.ExitCode()
		r.note(dir, readOnly, args, started, result.ExitCode, message(stderr.Bytes(), stdout.Bytes()))
	case err != nil:
		r.note(dir, readOnly, args, started, -1, err.Error())

		return Result{}, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	default:
		r.note(dir, readOnly, args, started, 0, "")
	}

	return result, nil
}

// baseArgs zijn de opties die vóór elk subcommando staan.
func baseArgs(readOnly bool) []string {
	args := []string{
		// Paden met niet-ASCII-tekens letterlijk in de uitvoer, niet als "\303\251".
		"-c", "core.quotepath=false",
		// Geen kleurcodes, ook niet als de gebruiker color.ui=always heeft staan.
		"-c", "color.ui=false",
		// core.fsmonitor kan een commando zijn. Een agent die in een worktree werkt, kan dat in de
		// gedeelde .git/config zetten; de app zou het dan zelf uitvoeren bij een `git status`.
		"-c", "core.fsmonitor=false",
	}
	if readOnly {
		args = append(args, "--no-optional-locks")
	}

	return args
}

type guardSkipKey struct{}

// WithoutConfigGuard geeft een context waarin de config-bewaking (SetConfigGuard) niet meedoet: voor de aanroep die zelf de
// config van de repository leest om te bepalen wat er gedempt moet worden.
func WithoutConfigGuard(ctx context.Context) context.Context {
	return context.WithValue(ctx, guardSkipKey{}, true)
}

// SetConfigGuard zet een functie die per map de -c-opties geeft waarmee commando's uit de eigen config van een repository (filter.<x>.clean,
// alias.lfs) worden gedempt, zolang de gebruiker die niet vertrouwt. Zonder bewaking draait alles zoals git het uit de config leest.
func (r *Runner) SetConfigGuard(guard func(ctx context.Context, dir string) []string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.guard = guard
}

// baseArgsFor zijn baseArgs, voorafgegaan door de opties van de config-bewaking voor dir.
func (r *Runner) baseArgsFor(ctx context.Context, dir string, readOnly bool) []string {
	r.mu.Lock()
	guard := r.guard
	r.mu.Unlock()

	args := baseArgs(readOnly)
	if guard == nil || ctx.Value(guardSkipKey{}) != nil {
		return args
	}

	return append(guard(ctx, dir), args...)
}

// maxMessage is hoeveel van de uitvoer van een mislukte aanroep in Error terechtkomt.
const maxMessage = 4096

// message is de melding bij een mislukte aanroep. Meestal staat die op stderr, maar sommige
// commando's (zoals `commit` zonder gestagede wijzigingen) melden het op stdout.
func message(stderr, stdout []byte) string {
	text := strings.TrimSpace(string(stderr))
	if text == "" {
		text = strings.TrimSpace(string(stdout))
	}
	if len(text) > maxMessage {
		// Afkappen kan midden in een UTF-8-teken vallen; dat halve teken valt weg.
		text = strings.ToValidUTF8(text[:maxMessage], "") + "…"
	}

	return text
}

// environment is de omgeving van de app, met een paar vaste waarden en extraEnv erbij.
func (r *Runner) environment() []string {
	r.mu.Lock()
	extra := r.extraEnv
	r.mu.Unlock()

	env := append(os.Environ(),
		// Zonder terminal kan niemand een prompt beantwoorden: git moet dan falen in plaats van
		// eeuwig te wachten. Credentials lopen via de credential manager of via askpass.
		"GIT_TERMINAL_PROMPT=0",
		// Een editor openen kan evenmin; commando's die er een willen, krijgen hun tekst mee.
		"GIT_EDITOR=true",
		"GIT_PAGER=cat",
		// Paden zijn altijd letterlijk. Anders is een bestand dat ":(glob)*" heet een patroon
		// dat naar andere bestanden kan wijzen.
		"GIT_LITERAL_PATHSPECS=1",
	)

	return append(env, extra...)
}
