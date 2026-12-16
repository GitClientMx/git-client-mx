package desktop

import (
	"slices"
	"testing"
)

func TestModelOptions(t *testing.T) {
	t.Parallel()

	if options := modelOptions(""); options != nil {
		t.Errorf("zonder model = %q, wil geen opties: Claude Code kiest zelf", options)
	}
	if options := modelOptions("sonnet"); !slices.Equal(options, []string{"--model", "sonnet"}) {
		t.Errorf("met model = %q", options)
	}
}
