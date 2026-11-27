package desktop

import (
	"context"
	"errors"
	"os/exec"
	"testing"
)

func TestRunToolZonderCommando(t *testing.T) {
	if err := RunTool(context.Background(), nil); !errors.Is(err, ErrEditorCommand) {
		t.Fatalf("RunTool(nil) = %v, wil ErrEditorCommand", err)
	}
}

func TestRunToolOnbekendProgramma(t *testing.T) {
	err := RunTool(context.Background(), []string{"git-client-mx-bestaat-niet"})
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("RunTool = %v, wil exec.ErrNotFound", err)
	}
}
