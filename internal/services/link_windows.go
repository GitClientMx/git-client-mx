//go:build windows

package services

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// linkTimeout is hoe lang mklink hoogstens mag duren; het kost normaal milliseconden.
const linkTimeout = 30 * time.Second

// linkDirectory maakt van link een verwijzing naar de map target: een junction (`mklink /J`), want een symbolische link vraagt op Windows
// beheerdersrechten of de ontwikkelaarsmodus, en een junction niet. Verwijderen van link raakt target niet: gebruik os.Remove en nooit
// os.RemoveAll (zie unlinkAll).
func linkDirectory(target, link string) error {
	ctx, cancel := context.WithTimeout(context.Background(), linkTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, shellPath(), "/d", "/c", "mklink", "/J", link, target)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}

	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("mklink /J: %w: %s", err, strings.TrimSpace(string(out)))
	}

	return nil
}
