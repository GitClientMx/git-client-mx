//go:build unix

package queuetest

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// De PreToolUse-hook scripts/hooks/deny-bare-tests.mjs (docs/PLAN-test-wachtrij.md, fase 4): weigert een brede kale testrun en laat de rest door.

// hookDecision draait de hook met command als Bash-opdracht en geeft de beslissing ("deny" of "" als hij niets zegt) en de reden.
func hookDecision(t *testing.T, command string) (decision, reason string) {
	t.Helper()

	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is nodig voor de hook en staat niet op het pad: %v", err)
	}

	input, err := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "Bash",
		"tool_input":      map[string]string{"command": command},
	})
	if err != nil {
		t.Fatal(err)
	}

	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "hooks", "deny-bare-tests.mjs"))
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), node, script)
	cmd.Stdin = bytes.NewReader(input)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("hook faalde voor %q: %v\n%s", command, err, stderr.String())
	}

	if strings.TrimSpace(stdout.String()) == "" {
		return "", ""
	}

	var out struct {
		HookSpecificOutput struct {
			PermissionDecision       string `json:"permissionDecision"`
			PermissionDecisionReason string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("uitvoer van de hook is geen JSON voor %q: %v\n%s", command, err, stdout.String())
	}

	return out.HookSpecificOutput.PermissionDecision, out.HookSpecificOutput.PermissionDecisionReason
}

func TestTheHookDeniesABroadBareTestRunAndPointsToTheScript(t *testing.T) {
	t.Parallel()

	denied := []string{
		"go test ./...",
		"go test ./internal/... -count=1",
		"cd /x && go test -race ./internal/...",
		"GOOS=linux go test ./...",
		"ng test",
		"cd frontend && npx ng test --watch=false",
		"npm test",
		"npm run test",
		"npx vitest run",
		"task test",
		"task test:linux",
		"wails3 task test:linux",
		"wsl.exe -d Ubuntu-24.04 -- bash -lc 'cd /x && go test ./internal/...'",
		"bash -c \"cd frontend && ng test\"",
		"echo klaar; go test ./...",
	}

	for _, command := range denied {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			decision, reason := hookDecision(t, command)
			if decision != "deny" {
				t.Fatalf("%q werd niet geweigerd (beslissing %q)", command, decision)
			}

			if !strings.Contains(reason, "scripts/agent-test.sh") {
				t.Errorf("de reden wijst niet naar het script: %s", reason)
			}
		})
	}
}

func TestTheHookLetsLegitimateCommandsThrough(t *testing.T) {
	t.Parallel()

	allowed := []string{
		"bash scripts/agent-test.sh",
		"bash scripts/agent-test.sh --all",
		"bash scripts/test-linux.sh ./internal/textutil/",
		"bash scripts/queue-test.sh",
		"go test ./internal/textutil/",
		"go test -run TestX ./internal/textutil/",
		"go build ./...",
		"go vet ./...",
		"npm ci",
		"npm run build",
		"ng build",
		"task build",
		"git status",
		"git commit -m \"Fase 4: weiger go test ./... en ng test\"",
		"echo go test ./...",
		"AGENT_TEST_BYPASS=1 go test ./...",
		"AGENT_TEST_BYPASS=1 ng test",
		"",
	}

	for _, command := range allowed {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			if decision, reason := hookDecision(t, command); decision != "" {
				t.Fatalf("%q werd geweigerd: %s", command, reason)
			}
		})
	}
}

// Een kapotte of lege invoer mag een agent nooit blokkeren.
func TestTheHookNeverBlocksOnUnusableInput(t *testing.T) {
	t.Parallel()

	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is nodig voor de hook en staat niet op het pad: %v", err)
	}

	script, err := filepath.Abs(filepath.Join("..", "..", "scripts", "hooks", "deny-bare-tests.mjs"))
	if err != nil {
		t.Fatal(err)
	}

	for _, input := range []string{"", "geen json", "{}", `{"tool_input":{}}`, `{"tool_input":{"command":42}}`} {
		cmd := exec.CommandContext(t.Context(), node, script)
		cmd.Stdin = strings.NewReader(input)

		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("hook faalde voor invoer %q: %v", input, err)
		}

		if strings.TrimSpace(string(out)) != "" {
			t.Errorf("invoer %q gaf een beslissing: %s", input, out)
		}
	}
}
