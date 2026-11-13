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
	"os"
	"os/exec"
	"strings"
	"sync"
)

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
	// lookPath is te vervangen in tests.
	lookPath func(string) (string, error)
}

// NewRunner maakt een Runner. Het pad naar git wordt pas bij de eerste aanroep opgezocht, zodat
// de app ook start als git ontbreekt en dat dan netjes kan melden.
func NewRunner() *Runner {
	return &Runner{lookPath: exec.LookPath}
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
	return r.run(ctx, dir, false, args)
}

// Read voert een git-commando uit dat alleen leest.
//
// Met --no-optional-locks schrijft git onderweg niets terug (zoals de index-cache bij `status`), zodat
// een verversing op de achtergrond een git-commando in de terminal van de gebruiker niet blokkeert.
func (r *Runner) Read(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return r.run(ctx, dir, true, args)
}

func (r *Runner) run(ctx context.Context, dir string, readOnly bool, args []string) ([]byte, error) {
	binary, err := r.Binary()
	if err != nil {
		return nil, err
	}

	cmd := exec.CommandContext(ctx, binary, append(baseArgs(readOnly), args...)...)
	cmd.Dir = dir
	cmd.Env = environment()
	cmd.SysProcAttr = sysProcAttr()

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return stdout.Bytes(), &Error{Args: args, ExitCode: exitErr.ExitCode(), Stderr: strings.TrimSpace(stderr.String())}
	}
	if err != nil {
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}

	return stdout.Bytes(), nil
}

// baseArgs zijn de opties die vóór elk subcommando staan.
func baseArgs(readOnly bool) []string {
	args := []string{
		// Paden met niet-ASCII-tekens letterlijk in de uitvoer, niet als "\303\251".
		"-c", "core.quotepath=false",
		// Geen kleurcodes, ook niet als de gebruiker color.ui=always heeft staan.
		"-c", "color.ui=false",
	}
	if readOnly {
		args = append(args, "--no-optional-locks")
	}

	return args
}

// environment is de omgeving van de app, met een paar vaste waarden erbij.
func environment() []string {
	return append(os.Environ(),
		// Zonder terminal kan niemand een prompt beantwoorden: git moet dan falen in plaats van
		// eeuwig te wachten. Credentials lopen via de credential manager of later via askpass.
		"GIT_TERMINAL_PROMPT=0",
		// Een editor openen kan evenmin; commando's die er een willen, krijgen hun tekst mee.
		"GIT_EDITOR=true",
		"GIT_PAGER=cat",
	)
}
