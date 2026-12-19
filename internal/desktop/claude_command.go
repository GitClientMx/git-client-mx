package desktop

import "errors"

// ErrClaudeScript betekent dat Claude Code een batchbestand is (claude.cmd of claude.bat) dat de
// app niet naar een programma kon herleiden. Een opdracht gaat dan niet mee: Windows start een
// batchbestand via cmd.exe, en die leest tekens als &, |, % en ^ in een argument als commando.
var ErrClaudeScript = errors.New("claude is a batch script that the app cannot pass a task to")
