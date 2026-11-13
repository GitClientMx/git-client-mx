package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestMCPDefaultsAndUpdateKeepRecent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	store := NewStore(path)

	got, err := store.MCP()
	if err != nil || got.Enabled || got.Port != DefaultMCPPort || got.Actions != (MCPActions{}) {
		t.Fatalf("MCP() = %+v, %v; want off on the default port without actions", got, err)
	}

	if err := store.AddRecent(filepath.Join("C:", "repo"), "repo", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateMCP(func(m *MCP) {
		m.Enabled = true
		m.Actions.Commit = true
	}); err != nil {
		t.Fatal(err)
	}

	again := NewStore(path)
	got, _ = again.MCP()
	recent, _ := again.Recent()
	if !got.Enabled || !got.Actions.Commit || got.Actions.Sync || got.Port != DefaultMCPPort || len(recent) != 1 {
		t.Errorf("after update: MCP = %+v, recent = %v", got, recent)
	}
}

func TestVaultRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI is er alleen op Windows")
	}

	path := filepath.Join(t.TempDir(), "sub", "mcp-secrets.dat")
	if err := OpenVault(path).Set("token", "geheim"); err != nil {
		t.Fatal(err)
	}

	if got := OpenVault(path).Get("token"); got != "geheim" {
		t.Errorf("Get = %q", got)
	}
	data, _ := os.ReadFile(path)
	if len(data) == 0 || string(data) == `{"token":"geheim"}` {
		t.Errorf("the file is not encrypted: %q", data)
	}
}

func TestBrokenVaultIsNotOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp-secrets.dat")
	if err := os.WriteFile(path, []byte("geen DPAPI"), 0o600); err != nil {
		t.Fatal(err)
	}

	vault := OpenVault(path)
	if err := vault.Set("token", "nieuw"); err == nil {
		t.Fatal("Set on a broken vault = nil, want an error")
	}
	if data, _ := os.ReadFile(path); string(data) != "geen DPAPI" {
		t.Errorf("file = %q, want it untouched", data)
	}
}
