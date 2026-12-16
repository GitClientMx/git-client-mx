package desktop

import "errors"

// ErrClaudeScript betekent dat Claude Code een batchbestand is (claude.cmd of claude.bat) dat de
// app niet naar een programma kon herleiden. Een opdracht gaat dan niet mee: Windows start een
// batchbestand via cmd.exe, en die leest tekens als &, |, % en ^ in een argument als commando.
var ErrClaudeScript = errors.New("claude is a batch script that the app cannot pass a task to")

// modelOptions zijn de opties voor Claude Code met model als `--model` (leeg: geen, dan kiest Claude Code zelf). model is een
// alias die de services al controleerden; hij staat vóór "--" (zie claudeArgs), en is één los argument.
func modelOptions(model string) []string {
	if model == "" {
		return nil
	}

	return []string{"--model", model}
}
