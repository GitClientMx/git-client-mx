package assistant

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// newService maakt een service met een nagebootste models-endpoint: alleen testKey is geldig.
func newService(t *testing.T) *Service {
	t.Helper()

	if runtime.GOOS != "windows" {
		t.Skip("de kluis versleutelt alleen op Windows")
	}

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`))

			return
		}
		_, _ = w.Write([]byte(`{"type":"model","id":"claude-opus-5-5","display_name":"Claude Opus 5.5","created_at":"2026-01-01T00:00:00Z"}`))
	}))
	t.Cleanup(api.Close)

	dir := t.TempDir()

	return NewService(ServiceOptions{
		Settings: settings.NewStore(filepath.Join(dir, "settings.json")),
		Dir:      dir,
		IsOpen:   func(string) bool { return false },
		Client:   []option.RequestOption{option.WithBaseURL(api.URL), option.WithMaxRetries(0)},
	})
}

func code(err error) string {
	var serviceErr *services.Error
	if errors.As(err, &serviceErr) {
		return serviceErr.Code
	}

	return ""
}

func TestSaveKey(t *testing.T) {
	s := newService(t)
	ctx := context.Background()

	if _, err := s.SaveKey(ctx, "geen sleutel"); code(err) != CodeKeyShape {
		t.Errorf("SaveKey(shape) = %v", err)
	}
	if _, err := s.SaveKey(ctx, "sk-ant-wrong-0123456789abcdefghij"); code(err) != CodeKeyRejected {
		t.Errorf("SaveKey(wrong) = %v", err)
	}
	if s.Status(ctx).HasKey {
		t.Fatal("HasKey after a rejected key")
	}

	// Met spaties en een regeleinde eromheen, zoals uit een klembord.
	status, err := s.SaveKey(ctx, "  "+testKey+"\n")
	if err != nil || !status.HasKey || status.Model != DefaultModel {
		t.Fatalf("SaveKey = %+v, %v", status, err)
	}

	// Een nieuwe service leest de sleutel uit de kluis.
	again := NewService(ServiceOptions{Settings: s.options.Settings, Dir: s.options.Dir})
	if again.currentKey() != testKey {
		t.Error("key not kept in the vault")
	}

	if status, _ := s.RemoveKey(ctx); status.HasKey {
		t.Error("HasKey after RemoveKey")
	}
}

func TestSaveModelAndClosedRepositories(t *testing.T) {
	s := newService(t)
	ctx := context.Background()

	if status, err := s.SaveModel(ctx, "claude-sonnet-5-5"); err != nil || status.Model != "claude-sonnet-5-5" {
		t.Errorf("SaveModel = %+v, %v", status, err)
	}
	if _, err := s.SaveModel(ctx, "gpt"); code(err) != services.CodeInvalidArgument {
		t.Errorf("SaveModel(unknown) = %v", err)
	}

	if _, err := s.Start(ctx, "C:/elders", Trouble{}); code(err) != services.CodeNotOpen {
		t.Errorf("Start(closed) = %v", err)
	}
	if err := s.Restore(ctx, "C:/elders", "x"); code(err) != services.CodeNotOpen {
		t.Errorf("Restore(closed) = %v", err)
	}
	if err := s.Ask(ctx, "onbekend", "hoi"); code(err) != CodeNoKey {
		t.Errorf("Ask without a key = %v", err)
	}
}
