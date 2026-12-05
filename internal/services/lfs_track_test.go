package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// lfsStandIn is genoeg van git-lfs voor track, voor een machine zonder git-lfs. Hij
// schrijft de regels zoals git-lfs 3.7 dat doet.
const lfsStandIn = `#!/bin/sh
cmd=$1; shift
case $cmd in
version) echo "git-lfs/3.7.1 (stand-in)" ;;
track)
	literal=
	if [ "$1" = --filename ]; then literal=1; shift; fi
	shift
	line=$1
	if [ -n "$literal" ]; then line=$(printf '%s' "$line" | sed 's/[][*?]/\\&/g'); fi
	line=$(printf '%s' "$line" | sed 's/ /[[:space:]]/g')
	printf '%s filter=lfs diff=lfs merge=lfs -text\n' "$line" >> .gitattributes ;;
*) exit 1 ;;
esac
`

// lfsTrackEnv geeft een repository waarin `git lfs` werkt: de echte als die er is, anders de
// stand-in vooraan in PATH.
func lfsTrackEnv(t *testing.T) (*env, *LFSService) {
	t.Helper()

	e := openRepo(t)
	version, err := e.workspace.git.LFSVersion(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}
	if version == "" {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "git-lfs"), []byte(lfsStandIn), 0o700); err != nil {
			t.Fatal(err)
		}
		e.workspace.git.SetExtraEnv([]string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")})
	}

	return e, NewLFSService(e.workspace)
}

func TestLFSTrackAndUntrack(t *testing.T) {
	t.Parallel()

	e, service := lfsTrackEnv(t)
	ctx := context.Background()

	// Zonder filter in de config zou het patroon niets doen. Een lege waarde in de repository telt
	// voor git als gezet, dus alleen als er van buiten ook geen filter is.
	if configured, err := e.workspace.git.LFSFilterConfigured(ctx, e.root); err != nil {
		t.Fatal(err)
	} else if !configured {
		assertCode(t, service.Track(ctx, e.root, "*.psd", false), CodeLFSRefused)
		e.git("config", "filter.lfs.clean", "cat")
	}

	assertPatterns := func(want ...string) {
		t.Helper()

		got, err := service.Patterns(ctx, e.root)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("Patterns = %q, want %q", got, want)
		}
	}

	assertPatterns()
	if err := service.Track(ctx, e.root, "*.psd", false); err != nil {
		t.Fatal(err)
	}
	if err := service.Track(ctx, e.root, "art/big [1].bin", true); err != nil {
		t.Fatal(err)
	}
	assertPatterns("*.psd", `art/big \[1\].bin`)

	assertCode(t, service.Untrack(ctx, e.root, "*.zip"), CodeNotFound)
	if err := service.Untrack(ctx, e.root, `art/big \[1\].bin`); err != nil {
		t.Fatal(err)
	}
	assertPatterns("*.psd")

	// Wat niet van LFS is, en de regeleinden, blijven bij untrack zoals ze waren.
	e.write(".gitattributes", "# beeld\r\n*.txt text\r\n*.psd filter=lfs -text\r\n")
	if err := service.Untrack(ctx, e.root, "*.psd"); err != nil {
		t.Fatal(err)
	}
	e.assertContent(".gitattributes", "# beeld\r\n*.txt text\r\n")

	assertCode(t, service.Track(ctx, e.root, " ", false), CodeInvalidArgument)
	assertCode(t, service.Track(ctx, e.root, "a\nb", false), CodeInvalidArgument)
	assertCode(t, service.Track(ctx, e.root, "--filename", false), CodeLFSRefused)
}
