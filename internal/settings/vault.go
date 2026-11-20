package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Vault bewaart losse geheimen op naam in een eigen bestand, met DPAPI versleuteld voor het
// Windows-account van de gebruiker. Voor het token van het MCP-endpoint (mcp-secrets.dat).
// Overgenomen van docker-swarm-mx.
type Vault struct {
	path string

	mu     sync.Mutex
	values map[string]string
	// broken: het bestand is er, maar laat zich niet ontsleutelen (een ander profiel, of kapot).
	// Dan schrijft de kluis niet: anders gaat wat er nog in stond voorgoed verloren.
	broken bool
}

// OpenVault leest een kluis; een bestand dat er niet is, is een lege kluis.
func OpenVault(path string) *Vault {
	vault := &Vault{path: path, values: map[string]string{}}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return vault
	}
	if err != nil {
		vault.broken = true
		return vault
	}

	plain, err := unprotect(data)
	if err != nil {
		vault.broken = true
		return vault
	}

	var values map[string]string
	if json.Unmarshal(plain, &values) != nil || values == nil {
		vault.broken = true
		return vault
	}
	vault.values = values

	return vault
}

// Get geeft een geheim, of leeg.
func (v *Vault) Get(name string) string {
	v.mu.Lock()
	defer v.mu.Unlock()

	return v.values[name]
}

// Set bewaart een geheim; leeg haalt het weg. Lukt het schrijven niet, dan blijft alles zoals het
// was.
func (v *Vault) Set(name, value string) error {
	v.mu.Lock()
	defer v.mu.Unlock()

	if v.broken {
		return fmt.Errorf("the secrets stored in %s cannot be read on this Windows account, so they are not overwritten", filepath.Base(v.path))
	}

	next := maps.Clone(v.values)
	if value == "" {
		delete(next, name)
	} else {
		next[name] = value
	}

	plain, err := json.Marshal(next)
	if err != nil {
		return err
	}
	data, err := protect(plain)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		return err
	}
	temp := v.path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(temp, v.path); err != nil {
		return err
	}
	v.values = next

	return nil
}

// Names geeft de namen van de geheimen in de kluis, gesorteerd; nooit de waarden.
func (v *Vault) Names() []string {
	v.mu.Lock()
	defer v.mu.Unlock()

	return slices.Sorted(maps.Keys(v.values))
}
