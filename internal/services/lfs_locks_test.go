package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/lfsfake"
)

// lfsLockEnv is een repository met een LFS-bestand a.psd en een nepserver voor de sloten. Zonder
// git-lfs slaat de test over: de sloten doet git-lfs, niet de app.
func lfsLockEnv(t *testing.T) (*env, *LFSService, *lfsfake.Server) {
	t.Helper()

	e := openRepo(t)
	if version, err := e.workspace.git.LFSVersion(context.Background(), e.dir); err != nil || version == "" {
		t.Skip("git-lfs is niet geïnstalleerd")
	}

	server := lfsfake.New(t)
	e.commit(".gitattributes", "*.psd filter=lfs diff=lfs merge=lfs -text lockable\n")
	e.commit("a.psd", "een")
	e.git("config", "lfs.url", server.URL)

	return e, NewLFSService(e.workspace), server
}

func lockOf(t *testing.T, locks LFSLocks, file string) LFSLockInfo {
	t.Helper()

	for _, lock := range locks.Locks {
		if lock.Path == file {
			return lock
		}
	}
	t.Fatalf("geen slot op %s in %+v", file, locks)

	return LFSLockInfo{}
}

func TestLFSLocksService(t *testing.T) {
	t.Parallel()

	e, lfs, server := lfsLockEnv(t)
	ctx := context.Background()
	other := server.Seed("b.psd", "Ander")

	locks, err := lfs.Locks(ctx, e.root)
	if err != nil || len(locks.Locks) != 1 || !locks.OwnershipKnown || locks.Locks[0].Mine || locks.Locks[0].Owner != "Ander" {
		t.Fatalf("Locks = %+v, %v", locks, err)
	}

	if err := lfs.Lock(ctx, e.root, "a.psd"); err != nil {
		t.Fatal(err)
	}
	locks, err = lfs.Locks(ctx, e.root)
	if err != nil || len(locks.Locks) != 2 {
		t.Fatalf("Locks na Lock = %+v, %v", locks, err)
	}
	mine := lockOf(t, locks, "a.psd")
	if !mine.Mine || mine.Owner != "Jan" || mine.LockedAt.IsZero() {
		t.Errorf("eigen slot = %+v", mine)
	}

	// Twee keer hetzelfde bestand: de reden van de server komt mee.
	if err := lfs.Lock(ctx, e.root, "a.psd"); errorCode(err) != CodeLFSLocksFailed || !strings.Contains(err.Error(), "already created lock") {
		t.Errorf("tweede Lock = %v; wil %s met de reden", err, CodeLFSLocksFailed)
	}

	// Een bestand met ongecommitte wijzigingen ontgrendelt git-lfs niet zonder force.
	e.write("a.psd", "veranderd")
	if err := lfs.Unlock(ctx, e.root, mine.ID, false); errorCode(err) != CodeLFSUnlockUncommitted {
		t.Errorf("Unlock met wijzigingen = %v; wil %s", err, CodeLFSUnlockUncommitted)
	}
	if held := server.Held(); len(held) != 2 {
		t.Errorf("het slot is toch weg: %v", held)
	}
	if err := lfs.Unlock(ctx, e.root, mine.ID, true); err != nil {
		t.Errorf("Unlock met force: %v", err)
	}

	// Een slot van een ander kan alleen met force. Het bestand staat hier niet in de werkmap: git-lfs
	// meldt dan zelf een fout nadat het slot weg is, en de service kijkt of het slot echt weg is.
	if err := lfs.Unlock(ctx, e.root, other.ID, false); errorCode(err) != CodeInvalidArgument {
		t.Errorf("Unlock van een ander zonder force = %v; wil %s", err, CodeInvalidArgument)
	}
	if held := server.Held(); len(held) != 1 {
		t.Errorf("het slot van een ander is weg zonder force: %v", held)
	}
	if err := lfs.Unlock(ctx, e.root, other.ID, true); err != nil {
		t.Errorf("Unlock van een ander met force: %v", err)
	}
	if held := server.Held(); len(held) != 0 {
		t.Errorf("sloten na force unlock: %v", held)
	}

	if err := lfs.Unlock(ctx, e.root, "999", false); errorCode(err) != CodeNotFound {
		t.Errorf("Unlock van een slot dat er niet is = %v; wil %s", err, CodeNotFound)
	}
}

func TestLFSLockPaths(t *testing.T) {
	t.Parallel()

	e, lfs, server := lfsLockEnv(t)
	ctx := context.Background()

	if err := os.Mkdir(filepath.Join(e.dir, "art"), 0o750); err != nil {
		t.Fatal(err)
	}
	e.commit("art/b.psd", "twee")

	for name, file := range map[string]string{
		"buiten de repository": "../buiten.psd",
		"absoluut":             "/etc/passwd",
		"schijfletter":         "C:/Windows/x.psd",
		"leeg":                 "  ",
		"een map":              "art",
	} {
		if err := lfs.Lock(ctx, e.root, file); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s: Lock(%q) = %v; wil %s", name, file, err, CodeInvalidArgument)
		}
	}
	if err := lfs.Lock(ctx, e.root, "bestaat-niet.psd"); errorCode(err) != CodeNotFound {
		t.Errorf("Lock van een bestand dat er niet is = %v; wil %s", err, CodeNotFound)
	}
	if held := server.Held(); len(held) != 0 {
		t.Errorf("een geweigerd pad gaf toch een slot: %v", held)
	}

	// Backslashes en ./ van een Windows-gebruiker worden het pad dat git-lfs wil.
	if err := lfs.Lock(ctx, e.root, `.\art\b.psd`); err != nil {
		t.Fatalf("Lock van .\\art\\b.psd: %v", err)
	}
	if held := server.Held(); len(held) != 1 || held[0] != "art/b.psd" {
		t.Errorf("sloten = %v; wil art/b.psd", held)
	}
}

// Zonder verify-API zijn de sloten te lezen maar weet niemand van wie ze zijn: dan beslist de
// server bij het ontgrendelen.
func TestLFSLocksWithoutVerifyService(t *testing.T) {
	t.Parallel()

	e, lfs, server := lfsLockEnv(t)
	ctx := context.Background()
	server.NoVerify()
	other := server.Seed("b.psd", "Ander")

	locks, err := lfs.Locks(ctx, e.root)
	if err != nil || len(locks.Locks) != 1 || locks.OwnershipKnown || locks.Locks[0].Mine {
		t.Fatalf("Locks zonder verify = %+v, %v", locks, err)
	}
	// De server weigert; de service meldt dat als iets waarvoor de gebruiker kan kiezen te forceren.
	err = lfs.Unlock(ctx, e.root, other.ID, false)
	if errorCode(err) != CodeLFSUnlockRefused || !strings.Contains(err.Error(), "not your lock") {
		t.Errorf("Unlock van een slot van een ander zonder force = %v; wil %s met de reden van de server", err, CodeLFSUnlockRefused)
	}
	if held := server.Held(); len(held) != 1 {
		t.Errorf("het slot van een ander is toch weg: %v", held)
	}

	// Met force gaat het op id: de server vertelde niet van wie het slot is.
	if err := lfs.Unlock(ctx, e.root, other.ID, true); err != nil {
		t.Errorf("Unlock met force: %v", err)
	}
	if held := server.Held(); len(held) != 0 {
		t.Errorf("sloten na force unlock: %v", held)
	}
}

// Een server die niet antwoordt, is een fout en geen lege lijst.
func TestLFSLocksServerDown(t *testing.T) {
	t.Parallel()

	e, lfs, _ := lfsLockEnv(t)
	e.git("config", "lfs.url", "http://"+closedAddress(t)+"/x/info/lfs")

	_, err := lfs.Locks(context.Background(), e.root)
	if errorCode(err) != CodeLFSLocksFailed || !strings.Contains(err.Error(), "retrieving locks") {
		t.Errorf("Locks met een server die weg is = %v; wil %s met de melding van git-lfs", err, CodeLFSLocksFailed)
	}
}

// De controle van het pad hangt niet van git-lfs of van het besturingssysteem af: een schijfletter is
// ook op Linux geen pad in de repository, want een Windows-gebruiker kan hem typen.
func TestLFSLockPathValidation(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.psd"), []byte("een"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, file := range map[string]string{
		"schijfletter met /":    "C:/Windows/x.psd",
		"schijfletter met \\":   `C:\Windows\x.psd`,
		"schijfletter klein":    "d:x.psd",
		"UNC-pad":               `\server\share\x.psd`,
		"absoluut":              "/etc/passwd",
		"buiten de repository":  "../buiten.psd",
		"buiten, met backslash": `..\buiten.psd`,
		"in een map terug":      "art/../../buiten.psd",
		"leeg":                  "  ",
		"met een NUL":           "a\x00.psd",
	} {
		if _, err := lfsLockPath(root, file); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s: lfsLockPath(%q) = %v; wil %s", name, file, err, CodeInvalidArgument)
		}
	}

	for _, test := range []struct{ file, want string }{
		{"a.psd", "a.psd"},
		{"./a.psd", "a.psd"},
		{"." + "\\" + "a.psd", "a.psd"},
		{" a.psd ", "a.psd"},
	} {
		if got, err := lfsLockPath(root, test.file); err != nil || got != test.want {
			t.Errorf("lfsLockPath(%q) = %q, %v; wil %q", test.file, got, err, test.want)
		}
	}

	if _, err := lfsLockPath(root, "bestaat-niet.psd"); errorCode(err) != CodeNotFound {
		t.Errorf("een bestand dat er niet is = %v; wil %s", err, CodeNotFound)
	}
}

// lfsRealEnv is een repository waarin git-lfs echt filtert (een bestand dat je commit, wordt een
// pointer), met een nepserver en een remote origin.
func lfsRealEnv(t *testing.T, attributes string) (*env, *LFSService, *lfsfake.Server) {
	t.Helper()

	e := openRepo(t)
	if version, err := e.workspace.git.LFSVersion(context.Background(), e.dir); err != nil || version == "" {
		t.Skip("git-lfs is niet geïnstalleerd")
	}

	server := lfsfake.New(t)
	e.git("lfs", "install", "--local")
	e.git("config", "lfs.url", server.URL)
	e.git("remote", "add", "origin", "https://example.invalid/repo.git")
	e.commit(".gitattributes", attributes)

	return e, NewLFSService(e.workspace), server
}

func TestLFSLockableFilesThatAreReadOnly(t *testing.T) {
	t.Parallel()

	e, lfs, _ := lfsRealEnv(t, "*.psd filter=lfs diff=lfs merge=lfs -text lockable\n*.png filter=lfs diff=lfs merge=lfs -text\n")
	ctx := context.Background()
	e.commit("a.psd", "een")
	e.commit("b.psd", "twee")
	e.commit("c.png", "drie")
	e.commit("d.txt", "vier")

	// De post-commit-hook van git-lfs zet lockable bestanden alleen-lezen; niet-lockable bestanden
	// blijven schrijfbaar.
	got, err := lfs.Lockable(ctx, e.root)
	if err != nil || got.Truncated || len(got.Files) != 2 || got.Files[0] != "a.psd" || got.Files[1] != "b.psd" {
		t.Fatalf("Lockable = %+v, %v; wil a.psd en b.psd", got, err)
	}

	// Schrijfbaar: dan zijn ze niet meer van belang.
	for _, file := range []string{"a.psd", "b.psd"} {
		if err := os.Chmod(filepath.Join(e.dir, file), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := lfs.Lockable(ctx, e.root); err != nil || len(got.Files) != 0 {
		t.Errorf("Lockable met schrijfbare bestanden = %+v, %v", got, err)
	}

	// Een niet-lockable LFS-bestand en een gewoon bestand tellen niet mee, ook niet alleen-lezen.
	for _, file := range []string{"b.psd", "c.png", "d.txt"} {
		if err := os.Chmod(filepath.Join(e.dir, file), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := lfs.Lockable(ctx, e.root); err != nil || len(got.Files) != 1 || got.Files[0] != "b.psd" {
		t.Errorf("Lockable = %+v, %v; wil alleen b.psd", got, err)
	}
}

func TestLFSLockMakesALockableFileWritable(t *testing.T) {
	t.Parallel()

	e, lfs, _ := lfsRealEnv(t, "*.psd filter=lfs diff=lfs merge=lfs -text lockable\n")
	ctx := context.Background()
	e.commit("a.psd", "een")
	if err := os.Chmod(filepath.Join(e.dir, "a.psd"), 0o444); err != nil {
		t.Fatal(err)
	}

	if got, err := lfs.Lockable(ctx, e.root); err != nil || len(got.Files) != 1 {
		t.Fatalf("Lockable voor Lock = %+v, %v", got, err)
	}
	if err := lfs.Lock(ctx, e.root, "a.psd"); err != nil {
		t.Fatal(err)
	}
	if got, err := lfs.Lockable(ctx, e.root); err != nil || len(got.Files) != 0 {
		t.Errorf("Lockable na Lock = %+v, %v; het bestand is schrijfbaar", got, err)
	}
}

func TestLFSPushSendsTheObjects(t *testing.T) {
	t.Parallel()

	e, lfs, server := lfsRealEnv(t, "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	ctx := context.Background()
	e.commit("data.bin", "inhoud van het bestand")

	if err := lfs.Push(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if objects := server.Objects(); len(objects) != 1 {
		t.Fatalf("objecten op de server = %v; wil er één", objects)
	}

	// Een tweede keer stuurt niets opnieuw: de server heeft het object.
	if err := lfs.Push(ctx, e.root); err != nil {
		t.Errorf("tweede Push: %v", err)
	}
}

func TestLFSPushErrors(t *testing.T) {
	t.Parallel()

	e, lfs, _ := lfsRealEnv(t, "*.bin filter=lfs diff=lfs merge=lfs -text\n")
	ctx := context.Background()
	e.commit("data.bin", "inhoud")

	// Een server die niet antwoordt, is een fout met de melding van git-lfs.
	e.git("config", "lfs.url", "http://"+closedAddress(t)+"/x/info/lfs")
	if err := lfs.Push(ctx, e.root); errorCode(err) != CodeLFSPushFailed {
		t.Errorf("Push met een server die weg is = %v; wil %s", err, CodeLFSPushFailed)
	}

	// Zonder branch.
	e.git("checkout", "--quiet", "--detach")
	if err := lfs.Push(ctx, e.root); errorCode(err) != CodeDetached {
		t.Errorf("Push met een losgekoppelde HEAD = %v; wil %s", err, CodeDetached)
	}

	// Zonder remote.
	e.git("checkout", "--quiet", "-")
	e.git("remote", "remove", "origin")
	if err := lfs.Push(ctx, e.root); errorCode(err) != CodeNoRemote {
		t.Errorf("Push zonder remote = %v; wil %s", err, CodeNoRemote)
	}
}
