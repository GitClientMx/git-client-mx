package git

import (
	"context"
	"strconv"
	"strings"
)

// IsShallow zegt of de repository in root een shallow clone is: oudere commits ontbreken.
func (r *Runner) IsShallow(ctx context.Context, root string) (bool, error) {
	out, err := r.Read(ctx, root, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}

	return strings.TrimSpace(string(out)) == "true", nil
}

// Deepen haalt van remote depth commits meer historie op, of met depth 0 alles (--unshallow).
// Alleen voor een shallow clone.
func (r *Runner) Deepen(ctx context.Context, root, remote string, depth int, onProgress func(Progress)) error {
	how := "--unshallow"
	if depth > 0 {
		how = "--deepen=" + strconv.Itoa(depth)
	}
	_, err := r.RunProgress(ctx, root, onProgress, "fetch", "--progress", how, "--end-of-options", remote)

	return err
}
