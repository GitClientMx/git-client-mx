package desktop

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"git-client-mx/internal/agentcli"
)

// agentCommand is het programma en de argumenten waarmee de app de terminal-agent van start start (agentcli), met de
// opdracht als eerste prompt. Is het programma niet te vinden, dan wikkelt de fout exec.ErrNotFound in.
func agentCommand(start agentcli.Start) (string, []string, error) {
	cli, err := agentcli.Lookup(start.CLI)
	if err != nil {
		return "", nil, err
	}

	program, err := exec.LookPath(cli.Program())
	if err != nil {
		return "", nil, err
	}

	return resolveAgent(program, cli.Args(start))
}

// resolveAgent maakt van het gevonden programma en zijn argumenten wat de app start, zonder shell.
//
// Een .exe (zoals de installer van Anthropic claude.exe neerzet) krijgt de opdracht als los argument; CreateProcess geeft
// dat door zoals het is. Een batchbestand niet: Windows start dat via cmd.exe, en cmd.exe leest &, |, %, ^ en regeleinden
// in een argument als commando, hoe je het ook quote. Een shim van npm (claude.cmd, later ook gemini.cmd en codex.cmd)
// herleidt de app daarom naar wat die zelf zou starten, node met het script, en start dat rechtstreeks. Lukt dat niet,
// dan ErrClaudeScript.
//
// Zonder argumenten start ook een batchbestand zoals voorheen: dan staat er niets van de gebruiker op de commandoregel.
func resolveAgent(program string, args []string) (string, []string, error) {
	if len(args) == 0 || isProgram(program) {
		return program, args, nil
	}
	if !isBatch(program) {
		return "", nil, fmt.Errorf("%w: %s", ErrClaudeScript, filepath.Base(program))
	}

	node, script, err := npmShim(program)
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
