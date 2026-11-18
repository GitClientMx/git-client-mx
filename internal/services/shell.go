package services

import (
	"errors"
	"os"
	"os/exec"
)

// ShellEnv is de omgeving van een testcommando: die van de app, met CI=true. Veel testtools
// (vitest, ng test, jest) wachten anders in watch-modus op wijzigingen en stoppen nooit.
func ShellEnv() []string {
	return append(os.Environ(), "CI=true")
}

// exitCode zet de uitkomst van exec.Cmd.Run om naar een exitcode. Een fout is er alleen als het
// commando niet startte of afgebroken werd.
func exitCode(err error) (int, error) {
	var exit *exec.ExitError
	switch {
	case err == nil:
		return 0, nil
	case errors.As(err, &exit) && exit.ExitCode() >= 0:
		return exit.ExitCode(), nil
	default:
		return -1, err
	}
}
