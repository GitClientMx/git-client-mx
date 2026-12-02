//go:build unix

package queuetest

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// QUEUE_LOCAL_FALLBACK=0 van scripts/queue-remote.sh: de tests draaien op de thuisserver of niet. Het echte script, met de nepversie van docker uit
// remote_test.go.

// Elke reden om terug te vallen is met de instelling een weigering: niets lokaal, exitcode 75, en een melding dat het niet aan de branch ligt.
func TestWithoutLocalFallbackNothingRunsOnThisMachine(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		env    []string
		reason string
	}{
		"de server is niet bereikbaar": {env: []string{"QT_VERSION_EXIT=1"}, reason: "de thuisserver is niet bereikbaar"},
		"de image is niet te bouwen":   {env: []string{"QT_IMAGE_EXIT=1", "QT_BUILD_EXIT=1"}, reason: "de image bouwen op de thuisserver mislukte"},
		"de verbinding valt weg":       {env: []string{"QT_RUN=drop"}, reason: "de verbinding met de thuisserver viel weg"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := newRemote(t)
			output, calls, err := r.run(append(test.env, "QUEUE_LOCAL_FALLBACK=0")...)

			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 75 {
				t.Errorf("exitcode: %v\n%s", err, output)
			}
			if len(localCalls(calls)) != 0 {
				t.Errorf("er draaide iets lokaal: %q", calls)
			}
			for _, want := range []string{"GEEN TESTS GEDRAAID: " + test.reason, "Dit ligt niet aan de branch"} {
				if !strings.Contains(output, want) {
					t.Errorf("de uitvoer mist %q:\n%s", want, output)
				}
			}

			log, err := os.ReadFile(filepath.Join(r.cache, "git-client-mx", "queue-test.log"))
			if err != nil || !strings.Contains(string(log), "mode=refused") || !strings.Contains(string(log), "exit=75 where=none:"+test.reason) {
				t.Errorf("het log: %v\n%s", err, log)
			}
		})
	}
}

// QUEUE_LOCAL=1 is een keuze en geen terugval: die draait lokaal, ook met de instelling.
func TestAskingForALocalRunStillRunsLocally(t *testing.T) {
	t.Parallel()

	output, calls, err := newRemote(t).run("QUEUE_LOCAL=1", "QUEUE_LOCAL_FALLBACK=0")
	if err != nil || !ranLocally(calls, "go test") || strings.Contains(output, "GEEN TESTS GEDRAAID") {
		t.Errorf("%v\n%s\n%q", err, output, calls)
	}
}
