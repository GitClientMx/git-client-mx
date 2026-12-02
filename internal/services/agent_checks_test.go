package services

import (
	"strings"
	"testing"
)

func TestChecksAreCleanedAndSurviveALaterReport(t *testing.T) {
	reporter := NewAgentReporter(nil, NewAgentStatuses(nil))
	if _, err := reporter.CleanChecks([]string{"een\ntwee"}); !isCode(err, CodeInvalidArgument) {
		t.Errorf("CleanChecks(two lines) = %v", err)
	}
	if _, err := reporter.CleanChecks([]string{"1", "2", "3", "4", "5", "6", "7", "8", "9"}); !isCode(err, CodeInvalidArgument) {
		t.Errorf("CleanChecks(nine) = %v", err)
	}
	checks, err := reporter.CleanChecks([]string{" Open Settings ", "", "Open Settings"})
	if err != nil || len(checks) != 1 || checks[0] != "Open Settings" {
		t.Fatalf("CleanChecks = %q, %v", checks, err)
	}

	reporter.statuses.set("/w", AgentDone, "klaar")
	reporter.SetChecks("/w", checks)
	reporter.statuses.set("/w", AgentWorking, "verder")
	status, _ := reporter.statuses.get("/w")
	if len(status.Checks) != 1 {
		t.Errorf("Checks = %q", status.Checks)
	}

	prompt := checksPrompt([]FailedCheck{{Step: "Open Settings", Note: "blanco scherm"}}, "abc")
	for _, want := range []string{"1. Open Settings", "The user saw: blanco scherm", "(checks abc)"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt misses %q: %s", want, prompt)
		}
	}
}
