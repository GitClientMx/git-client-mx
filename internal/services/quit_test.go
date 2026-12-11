package services

import (
	"context"
	"testing"
)

func TestQuitServiceSluit(t *testing.T) {
	calls := 0
	service := NewQuitService(func() { calls++ })

	if !service.Available(context.Background()) {
		t.Fatal("Available = false, want true")
	}
	if err := service.Quit(context.Background()); err != nil || calls != 1 {
		t.Fatalf("Quit = %v, calls = %d, want nil en 1", err, calls)
	}
}

func TestQuitServiceZonderTray(t *testing.T) {
	service := NewQuitService(nil)

	if service.Available(context.Background()) {
		t.Error("Available = true, want false")
	}
	if err := service.Quit(context.Background()); err == nil {
		t.Error("Quit = nil, want een fout")
	}
}
