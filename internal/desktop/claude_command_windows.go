package desktop

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// claudeArgs zijn de argumenten voor Claude Code met task als eerste prompt. Zonder opdracht geen
// argumenten, zoals voorheen.
//
// "--" gaat ervoor: dan leest Claude Code een opdracht die met "-" begint niet als optie, zoals
// "--dangerously-skip-permissions". De opdracht is één los argument; windows.ComposeCommandLine
// zet er aanhalingstekens omheen die alleen het programma zelf leest, geen shell.
//
// options zijn opties voor Claude Code (zoals "--settings", bestand); ze staan vóór "--".
func claudeArgs(task string, options ...string) []string {
	args := slices.Clone(options)
	if task != "" {
		args = append(args, "--", task)
	}
	if len(args) == 0 {
		return nil
	}

	return args
}

// claudeCommand is het programma en de argumenten waarmee de app Claude Code start, met task als
// eerste prompt (leeg: zonder). Is Claude Code niet te vinden, dan wikkelt de fout
// exec.ErrNotFound in.
func claudeCommand(task string, options ...string) (string, []string, error) {
	claude, err := exec.LookPath("claude")
	if err != nil {
		return "", nil, err
	}

	return resolveClaude(claude, task, options...)
}

// resolveClaude maakt van het gevonden claude het programma en de argumenten, zonder shell.
//
// claude.exe (de installer van Anthropic) krijgt de opdracht als los argument; CreateProcess geeft
// dat door zoals het is. Een batchbestand niet: Windows start dat via cmd.exe, en cmd.exe leest &,
// |, %, ^ en regeleinden in een argument als commando, hoe je het ook quote. Een shim van npm
// (claude.cmd) herleidt de app daarom naar wat die zelf zou starten, node met het script van
// Claude Code, en start dat rechtstreeks. Lukt dat niet, dan ErrClaudeScript.
//
// Zonder opdracht start ook een batchbestand zoals voorheen: dan staat er niets van de gebruiker
// op de commandoregel.
func resolveClaude(claude, task string, options ...string) (string, []string, error) {
	args := claudeArgs(task, options...)
	if len(args) == 0 || isProgram(claude) {
		return claude, args, nil
	}
	if !isBatch(claude) {
		return "", nil, fmt.Errorf("%w: %s", ErrClaudeScript, filepath.Base(claude))
	}

	node, script, err := npmShim(claude)
	if err != nil {
		return "", nil, err
	}

	return node, append([]string{script}, args...), nil
}

// isProgram zegt of path een programma is dat CreateProcess zelf start, zonder cmd.exe.
func isProgram(path string) bool {
	ext := filepath.Ext(path)

	return strings.EqualFold(ext, ".exe") || strings.EqualFold(ext, ".com")
}

func isBatch(path string) bool {
	ext := filepath.Ext(path)

	return strings.EqualFold(ext, ".cmd") || strings.EqualFold(ext, ".bat")
}

// shimScript vindt in een shim van npm of pnpm het script dat hij met node start, zoals
// "%dp0%\node_modules\@anthropic-ai\claude-code\cli.js" (npm) of
// "%~dp0\..\@anthropic-ai\claude-code\cli.js" (pnpm).
var shimScript = regexp.MustCompile(`"%~?dp0%?\\([^"%\r\n]+?\.(?:js|cjs|mjs))"`)

// maxShim is hoe groot een shim mag zijn; die van npm is een paar honderd bytes.
const maxShim = 8 << 10

// npmShim leest de shim shim en geeft node en het script dat de shim ermee zou starten. Node is
// node.exe naast de shim (zoals de shim zelf eerst kijkt), of anders node.exe op het PATH. Het
// script volgt de shim, ook naar boven (pnpm): de app start niets anders dan wat de shim al zou
// starten.
func npmShim(shim string) (node, script string, err error) {
	file, err := os.Open(shim)
	if err != nil {
		return "", "", err
	}
	defer file.Close() //nolint:errcheck // Alleen gelezen.

	content, err := io.ReadAll(io.LimitReader(file, maxShim))
	if err != nil {
		return "", "", err
	}
	match := shimScript.FindSubmatch(content)
	if match == nil {
		return "", "", fmt.Errorf("%w: %s", ErrClaudeScript, filepath.Base(shim))
	}

	dir := filepath.Dir(shim)
	script = filepath.Join(dir, filepath.FromSlash(string(match[1])))
	if stat, err := os.Stat(script); err != nil || !stat.Mode().IsRegular() {
		return "", "", fmt.Errorf("%w: %s points to %s, which does not exist", ErrClaudeScript, filepath.Base(shim), script)
	}

	node = filepath.Join(dir, "node.exe")
	if _, err := os.Stat(node); err != nil {
		node, err = exec.LookPath("node")
		if err != nil {
			return "", "", err
		}
	}
	if !isProgram(node) {
		return "", "", fmt.Errorf("%w: node is not an executable (%s)", ErrClaudeScript, filepath.Base(node))
	}

	return node, script, nil
}
