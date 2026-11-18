package desktop

import (
	"strings"
	"testing"
	"time"
)

func TestSplashRemaining(t *testing.T) {
	shown := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name string
		now  time.Time
		want time.Duration
	}{
		{"net getoond", shown, SplashMinimum},
		{"halverwege", shown.Add(SplashMinimum / 2), SplashMinimum / 2},
		{"precies de minimumduur", shown.Add(SplashMinimum), 0},
		{"langer dan het minimum", shown.Add(SplashMinimum * 3), 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SplashRemaining(shown, tt.now); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSplashHTMLIsSelfContained(t *testing.T) {
	page := SplashHTML()

	for _, external := range []string{"http://", "https://", "<script", "<link", "<img", "url("} {
		if strings.Contains(page, external) {
			t.Errorf("het splash screen mag niets van buiten laden, maar bevat %q", external)
		}
	}
	if !strings.Contains(page, "Client") {
		t.Error("het woordmerk ontbreekt")
	}
}
