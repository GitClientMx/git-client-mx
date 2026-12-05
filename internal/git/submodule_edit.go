package git

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrPathExists betekent dat de map voor een nieuwe submodule er al is.
var ErrPathExists = errors.New("git: path already exists")

// ErrModuleDirExists betekent dat .git/modules al een repository van een eerdere submodule op dit
// pad heeft, met een ander adres. Daar kunnen commits in staan die nergens anders zijn.
var ErrModuleDirExists = errors.New("git: a git directory for this submodule is left over")

// AddSubmodule voegt de repository op url toe als submodule in path (`git submodule add`), op
// branch als die er is. De wijzigingen (.gitmodules en de submodule) staan daarna gestaged. path mag
// nog niet bestaan; een mislukking laat niets achter van wat deze aanroep maakte.
//
// Controleer url vooraf met CheckSubmoduleURL en path met ValidSubmodulePath.
func (r *Runner) AddSubmodule(ctx context.Context, root, url, path, branch string, onProgress func(Progress)) error {
	if !ValidSubmodulePath(path) {
		return fmt.Errorf("git: invalid submodule path %q", path)
	}
	target := filepath.Join(root, filepath.FromSlash(path))
	if _, err := os.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}

		return ErrPathExists
	}

	moduleDir, err := r.moduleDir(ctx, root, path)
	if err != nil {
		return err
	}
	_, statErr := os.Stat(moduleDir)
	leftover := statErr == nil

	args := append(slices.Clone(noExtProtocol), "submodule", "add", "--progress")
	if leftover {
		// De achtergebleven repository mag alleen terug als hij van hetzelfde adres kwam.
		out, err := r.Read(ctx, root, "config", "--file", filepath.Join(moduleDir, "config"), "--get", "remote.origin.url")
		if err != nil || strings.TrimSpace(string(out)) != url {
			return ErrModuleDirExists
		}
		args = append(args, "--force")
	}
	if branch != "" {
		args = append(args, "--branch", branch)
	}

	_, err = r.RunProgress(ctx, root, onProgress, append(args, "--", url, path)...)
	if err == nil {
		return nil
	}

	// target bestond niet, dus wat er nu staat is van deze aanroep; de repository in .git/modules
	// alleen als die er niet al was.
	cleanup := []error{err, os.RemoveAll(target)}
	if !leftover {
		cleanup = append(cleanup, os.RemoveAll(moduleDir))
	}

	return errors.Join(cleanup...)
}

// moduleDir is de map in de git-map waar de repository van de submodule op path staat.
func (r *Runner) moduleDir(ctx context.Context, root, path string) (string, error) {
	out, err := r.Read(ctx, root, "rev-parse", "--git-path", "modules/"+path)
	if err != nil {
		return "", err
	}

	dir := filepath.FromSlash(strings.TrimRight(string(out), "\r\n"))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}

	return dir, nil
}

// RemoveSubmodule haalt de submodule op path weg: uit de config, de werkmap, de index en
// .gitmodules, met de wijzigingen gestaged. Zijn repository blijft in .git/modules staan, ook als
// die nog in de submodule zelf zat. Het gooit werk in de werkmap van de submodule zonder vragen weg;
// de aanroeper controleert dat vooraf.
func (r *Runner) RemoveSubmodule(ctx context.Context, root, path string) error {
	if !ValidSubmodulePath(path) {
		return fmt.Errorf("git: invalid submodule path %q", path)
	}

	// Een oude submodule met een eigen .git-map zou die met de werkmap verliezen.
	if Populated(filepath.Join(root, filepath.FromSlash(path))) {
		if _, err := r.Run(ctx, root, "submodule", "absorbgitdirs", "--", path); err != nil {
			return err
		}
	}
	if _, err := r.Run(ctx, root, "submodule", "deinit", "--force", "--", path); err != nil {
		return err
	}
	_, err := r.Run(ctx, root, "rm", "--force", "--quiet", "--", path)

	return err
}
