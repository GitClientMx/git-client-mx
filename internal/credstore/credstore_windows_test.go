package credstore

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procCredWriteW = advapi32.NewProc("CredWriteW")

// credPersistLocalMachine is CRED_PERSIST_LOCAL_MACHINE, zoals de Git Credential Manager schrijft.
const credPersistLocalMachine = 2

// write zet een referentie zoals de Git Credential Manager dat doet; alleen voor de test.
func write(t *testing.T, target, user string) {
	t.Helper()

	secret := []byte("niet-geheim")
	cred := credential{
		Type:               credTypeGeneric,
		TargetName:         windows.StringToUTF16Ptr(target),
		UserName:           windows.StringToUTF16Ptr(user),
		CredentialBlobSize: uint32(len(secret)),
		CredentialBlob:     &secret[0],
		Persist:            credPersistLocalMachine,
	}
	if ok, _, err := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0); ok == 0 {
		t.Fatalf("CredWriteW: %v", err)
	}
}

// Schrijft echt in Windows Referentiebeheer van de gebruiker (en ruimt het op); alleen met
// GIT_CLIENT_MX_CREDENTIAL_TEST=1.
func TestListAndDelete(t *testing.T) {
	if os.Getenv("GIT_CLIENT_MX_CREDENTIAL_TEST") != "1" {
		t.Skip("schrijft in Windows Referentiebeheer; zet GIT_CLIENT_MX_CREDENTIAL_TEST=1")
	}

	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix)
	prefix := "git-client-mx-test-" + hex.EncodeToString(suffix) + ":"
	target := prefix + "https://example.invalid"
	t.Cleanup(func() { _ = remove(target) })

	before := time.Now().Add(-time.Minute)
	write(t, target, "jan")

	entries, err := Store{}.List(prefix)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Target != target || entries[0].UserName != "jan" || entries[0].Written.Before(before) {
		t.Fatalf("List = %+v", entries)
	}

	if err := (Store{}).Delete(target); err != nil {
		t.Fatal(err)
	}
	if err := (Store{}).Delete(target); err != nil {
		t.Fatalf("Delete van iets wat weg is = %v", err)
	}
	if entries, err := (Store{}).List(prefix); err != nil || len(entries) != 0 {
		t.Fatalf("List na Delete = %+v, %v", entries, err)
	}
}
