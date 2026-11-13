package desktop

import (
	"errors"
	"testing"
)

func TestIsCancelled(t *testing.T) {
	if !isCancelled(errors.New("cancelled by user")) {
		t.Error("annuleren hoort herkend te worden")
	}
	if isCancelled(nil) || isCancelled(errors.New("access denied")) {
		t.Error("andere fouten zijn geen annulering")
	}
}
