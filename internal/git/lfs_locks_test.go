package git

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git-client-mx/internal/lfsfake"
)

// lfsLockRepo is een repository met een LFS-bestand a.psd, dat naar een nepserver wijst. Zonder
// git-lfs slaat de test over: de sloten doet git-lfs, niet de app.
func lfsLockRepo(t *testing.T) (*Runner, string, *lfsfake.Server) {
	t.Helper()

	r := NewRunner()
	if version, err := r.LFSVersion(context.Background(), t.TempDir()); err != nil || version == "" {
		t.Skip("git-lfs is niet geïnstalleerd")
	}

	server := lfsfake.New(t)
	dir := newRepo(t)
	commit(t, dir, ".gitattributes", "*.psd filter=lfs diff=lfs merge=lfs -text lockable\n")
	commit(t, dir, "a.psd", "een")
	if _, err := r.Run(context.Background(), dir, "config", "lfs.url", server.URL); err != nil {
		t.Fatal(err)
	}

	return r, dir, server
}

func lockByPath(t *testing.T, list LFSLockList, path string) LFSLock {
	t.Helper()

	for _, lock := range list.Locks {
		if lock.Path == path {
			return lock
		}
	}
	t.Fatalf("geen slot op %s in %+v", path, list)

	return LFSLock{}
}

func TestLFSLocks(t *testing.T) {
	t.Parallel()

	r, dir, server := lfsLockRepo(t)
	ctx := context.Background()
	other := server.Seed("b.psd", "Ander")

	list, err := r.LFSLocks(ctx, dir)
	if err != nil || len(list.Locks) != 1 || !list.OwnershipKnown {
		t.Fatalf("LFSLocks = %+v, %v", list, err)
	}
	if got := list.Locks[0]; got.Owner != "Ander" || got.Mine || got.ID != other.ID || got.LockedAt.IsZero() {
		t.Errorf("slot van een ander = %+v", got)
	}

	// Zelf een slot leggen, en wie wat heeft.
	if err := r.LFSLock(ctx, dir, "a.psd"); err != nil {
		t.Fatal(err)
	}
	list, err = r.LFSLocks(ctx, dir)
	if err != nil || len(list.Locks) != 2 {
		t.Fatalf("LFSLocks na lock = %+v, %v", list, err)
	}
	if mine := lockByPath(t, list, "a.psd"); !mine.Mine || mine.Owner != "Jan" {
		t.Errorf("eigen slot = %+v", mine)
	}
	if theirs := lockByPath(t, list, "b.psd"); theirs.Mine {
		t.Errorf("slot van een ander staat als eigen: %+v", theirs)
	}

	// Twee keer hetzelfde bestand: een fout met de reden van de server.
	var gitErr *Error
	if err := r.LFSLock(ctx, dir, "a.psd"); !errors.As(err, &gitErr) || !strings.Contains(gitErr.Stderr, "already created lock") {
		t.Errorf("tweede lock = %v; wil 'already created lock'", err)
	}

	// Een bestand met ongecommitte wijzigingen ontgrendelt git-lfs niet zonder force.
	write(t, dir, "a.psd", "veranderd")
	if err := r.LFSUnlockPath(ctx, dir, "a.psd", false); !errors.As(err, &gitErr) || !UncommittedUnlock(gitErr.Stderr) {
		t.Errorf("unlock met wijzigingen = %v; wil de weigering van git-lfs", err)
	}
	if held := server.Held(); len(held) != 2 {
		t.Errorf("het slot is toch weg: %v", held)
	}
	if err := r.LFSUnlockPath(ctx, dir, "a.psd", true); err != nil {
		t.Errorf("unlock met force: %v", err)
	}
	if held := server.Held(); len(held) != 1 || held[0] != "b.psd" {
		t.Errorf("na unlock: %v", held)
	}

	// Een slot van een ander: niet zonder force; met force op id, ook al staat b.psd hier niet in de
	// werkmap (git-lfs meldt dan achteraf een fout, het slot is wel weg: zie de aantekening bovenaan).
	if err := r.LFSUnlockID(ctx, dir, other.ID, false); !errors.As(err, &gitErr) || !strings.Contains(gitErr.Stderr, "not your lock") {
		t.Errorf("unlock van een ander = %v; wil 'not your lock'", err)
	}
	_ = r.LFSUnlockID(ctx, dir, other.ID, true)
	if held := server.Held(); len(held) != 0 {
		t.Errorf("force unlock liet een slot staan: %v", held)
	}

	list, err = r.LFSLocks(ctx, dir)
	if err != nil || len(list.Locks) != 0 {
		t.Errorf("LFSLocks zonder sloten = %+v, %v", list, err)
	}
}

// Een server zonder verify-API: de sloten zijn te lezen, van wie ze zijn niet.
func TestLFSLocksWithoutVerify(t *testing.T) {
	t.Parallel()

	r, dir, server := lfsLockRepo(t)
	ctx := context.Background()
	server.NoVerify()
	server.Seed("b.psd", "Ander")

	list, err := r.LFSLocks(ctx, dir)
	if err != nil || len(list.Locks) != 1 || list.OwnershipKnown {
		t.Fatalf("LFSLocks zonder verify = %+v, %v; wil één slot met onbekende eigenaar", list, err)
	}
	if list.Locks[0].Mine {
		t.Error("een slot staat als eigen terwijl de server dat niet zei")
	}
}

// `git lfs locks --json` meldt een fout niet; LFSLocks mag er dus geen lege lijst van maken.
func TestLFSLocksErrors(t *testing.T) {
	t.Parallel()

	r, dir, _ := lfsLockRepo(t)
	r.SetExtraEnv(quietEnv)
	ctx := context.Background()

	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }))
	t.Cleanup(notFound.Close)
	login := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Lfs-Authenticate", "Basic realm=test")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(login.Close)

	for name, test := range map[string]struct{ url, want string }{
		"server weg":       {"http://" + closedAddress(t) + "/x/info/lfs", "Error while retrieving locks"},
		"404":              {notFound.URL + "/x/info/lfs", "not found"},
		"inloggen vereist": {login.URL + "/x/info/lfs", "credentials"},
		"geen adres":       {"", "missing protocol"},
	} {
		if test.url == "" {
			if _, err := r.Run(ctx, dir, "config", "--unset", "lfs.url"); err != nil {
				t.Fatal(err)
			}
		} else if _, err := r.Run(ctx, dir, "config", "lfs.url", test.url); err != nil {
			t.Fatal(err)
		}

		list, err := r.LFSLocks(ctx, dir)

		var gitErr *Error
		if !errors.As(err, &gitErr) || !strings.Contains(strings.ToLower(gitErr.Stderr), strings.ToLower(test.want)) {
			t.Errorf("%s: LFSLocks = %+v, %v; wil een fout met %q", name, list, err, test.want)
		}
	}
}

func TestLFSLockArguments(t *testing.T) {
	t.Parallel()

	r, dir, server := lfsLockRepo(t)
	ctx := context.Background()

	for _, id := range []string{"", "-x", "--force", "a b", "a;b", strings.Repeat("1", 200)} {
		if err := r.LFSUnlockID(ctx, dir, id, false); !errors.Is(err, ErrInvalidLockID) {
			t.Errorf("LFSUnlockID(%q) = %v; wil ErrInvalidLockID", id, err)
		}
	}
	if err := r.LFSLock(ctx, dir, ""); err == nil {
		t.Error("lock zonder pad lukte")
	}

	// Een pad dat met - begint, is een pad en geen optie.
	commit(t, dir, "-x.psd", "min")
	if err := r.LFSLock(ctx, dir, "-x.psd"); err != nil {
		t.Fatalf("lock van -x.psd: %v", err)
	}
	if held := server.Held(); len(held) != 1 || held[0] != "-x.psd" {
		t.Errorf("sloten = %v", held)
	}
}

func TestLFSPushRefusesOptionLikeArguments(t *testing.T) {
	t.Parallel()

	r := NewRunner()
	for _, args := range [][2]string{{"-x", "main"}, {"origin", "-x"}, {"", "main"}, {"origin", ""}} {
		if err := r.LFSPush(context.Background(), t.TempDir(), args[0], args[1]); !errors.Is(err, ErrInvalidRevision) {
			t.Errorf("LFSPush(%q, %q) = %v; wil ErrInvalidRevision", args[0], args[1], err)
		}
	}
}
