package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-client-mx/internal/git"
)

// brokenSigning zet ondertekenen aan met een sleutel die er niet meer is, zodat elke commit met
// signing_key_missing mislukt, en geeft de hash van de commit die daarna terug te draaien is.
func (e *signingEnv) brokenSigning() {
	e.t.Helper()

	e.apply(SigningRequest{Action: SigningEnable, Scope: SigningLocal, Key: "id_test"})

	for _, name := range []string{"id_test.pub", "id_test"} {
		if err := os.Remove(filepath.Join(e.sshDir, name)); err != nil {
			e.t.Fatal(err)
		}
	}
}

// stagedPaths zijn de bestanden met een gestagede wijziging.
func (e *signingEnv) stagedPaths() []string {
	e.t.Helper()

	status, err := e.workspace.git.Status(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}

	var paths []string
	for _, file := range status.Files {
		if file.Staged != "" {
			paths = append(paths, file.Path)
		}
	}

	return paths
}

func TestFailedRevertCanBeDiscarded(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	first, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	second, err := e.commitFile("b.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.brokenSigning()

	if err := e.operations.Revert(ctx, e.root, second); errorCode(err) != CodeSigningKeyMissing {
		t.Fatalf("Revert = %v, want %s", err, CodeSigningKeyMissing)
	}
	if got := e.stagedPaths(); len(got) != 1 || got[0] != "b.txt" {
		t.Fatalf("staged after the failed revert = %v, want b.txt", got)
	}

	pick, err := e.operations.FailedPick(ctx, e.root)
	if err != nil || pick.Kind != FailedPickRevert || pick.Hash != second || pick.Subject != "add b.txt" {
		t.Fatalf("FailedPick = %+v, %v; want the revert of %s", pick, err, second)
	}

	if err := e.operations.DiscardFailedPick(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if got := e.stagedPaths(); len(got) != 0 {
		t.Errorf("staged after discarding = %v, want nothing", got)
	}
	if _, err := os.Stat(filepath.Join(e.root, "b.txt")); err != nil {
		t.Errorf("b.txt after discarding: %v; the revert deleted it and the reset must bring it back", err)
	}
	if got := e.rev("HEAD"); got != second {
		t.Errorf("HEAD = %s, want it unchanged at %s (first was %s)", got, second, first)
	}

	// Het is weg: nog een keer kan niet, want er is niets meer om weg te gooien.
	if pick, _ := e.operations.FailedPick(ctx, e.root); pick.Hash != "" {
		t.Errorf("FailedPick after discarding = %+v, want nothing", pick)
	}
	if err := e.operations.DiscardFailedPick(ctx, e.root); errorCode(err) != CodeNotFound {
		t.Errorf("DiscardFailedPick twice = %v, want %s", err, CodeNotFound)
	}
}

func TestFailedRevertCanBeRetriedWhenSigningWorksAgain(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	if _, err := e.commitFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	second, err := e.commitFile("b.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.brokenSigning()

	if err := e.operations.Revert(ctx, e.root, second); errorCode(err) != CodeSigningKeyMissing {
		t.Fatalf("Revert = %v, want %s", err, CodeSigningKeyMissing)
	}

	// Nog stuk: opnieuw proberen mislukt weer, en de wijzigingen staan er weer, klaar voor een
	// volgende poging.
	if err := e.operations.RetryFailedPick(ctx, e.root); errorCode(err) != CodeSigningKeyMissing {
		t.Fatalf("RetryFailedPick while broken = %v, want %s", err, CodeSigningKeyMissing)
	}
	if pick, _ := e.operations.FailedPick(ctx, e.root); pick.Hash != second {
		t.Fatalf("FailedPick after a second failure = %+v, want %s", pick, second)
	}

	// Ondertekenen uit: nu lukt het, als een gewone revert.
	e.apply(SigningRequest{Action: SigningDisable, Scope: SigningLocal})
	if err := e.operations.RetryFailedPick(ctx, e.root); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.workspace.git.CommitSubject(ctx, e.root, e.rev("HEAD")); !strings.HasPrefix(got, "Revert \"add b.txt\"") {
		t.Errorf("HEAD is %q, want the revert commit", got)
	}
	if _, err := os.Stat(filepath.Join(e.root, "b.txt")); !os.IsNotExist(err) {
		t.Errorf("b.txt after the revert: %v, want it gone", err)
	}
	if pick, _ := e.operations.FailedPick(ctx, e.root); pick.Hash != "" {
		t.Errorf("FailedPick after a good retry = %+v, want nothing", pick)
	}
}

// Een cherry-pick die niet ondertekend kon worden, blijft voor git een lopende bewerking
// (CHERRY_PICK_HEAD): de balk met Continue en Abort dekt dat al, dus de app onthoudt er niets van.
func TestFailedCherryPickStaysARunningOperation(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	if _, err := e.commitFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	e.git("switch", "--quiet", "-c", "side")
	side, err := e.commitFile("side.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.git("switch", "--quiet", "-")
	e.brokenSigning()

	if err := e.operations.CherryPick(ctx, e.root, side); errorCode(err) != CodeSigningKeyMissing {
		t.Fatalf("CherryPick = %v, want %s", err, CodeSigningKeyMissing)
	}
	if op, err := e.workspace.operation(ctx, e.root); err != nil || op.Kind != git.OperationCherryPick {
		t.Errorf("operation = %+v, %v; want a running cherry-pick", op, err)
	}
	if pick, _ := e.operations.FailedPick(ctx, e.root); pick.Hash != "" {
		t.Errorf("FailedPick = %+v, want nothing: the operation bar handles this", pick)
	}
}

// Stond er al iets in de werkmap, dan weet de app niet meer wat van wie is: hij onthoudt niets en
// weigert weg te gooien, zodat een harde reset geen eigen werk meeneemt.
func TestFailedRevertIsNotDiscardableWithOwnChanges(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	if _, err := e.commitFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	second, err := e.commitFile("b.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.brokenSigning()
	e.write("a.txt", "eigen werk\n")

	if err := e.operations.Revert(ctx, e.root, second); errorCode(err) != CodeSigningKeyMissing {
		t.Fatalf("Revert = %v, want %s", err, CodeSigningKeyMissing)
	}
	if pick, _ := e.operations.FailedPick(ctx, e.root); pick.Hash != "" {
		t.Errorf("FailedPick = %+v, want nothing with changes of your own", pick)
	}
	if err := e.operations.DiscardFailedPick(ctx, e.root); errorCode(err) != CodeNotFound {
		t.Errorf("DiscardFailedPick = %v, want %s", err, CodeNotFound)
	}
	if got, _ := os.ReadFile(filepath.Join(e.root, "a.txt")); string(got) != "eigen werk\n" {
		t.Errorf("a.txt = %q, want the own changes untouched", got)
	}
}

// Komt er na de mislukte actie nog iets bij (een bestand gewijzigd), dan geldt het niet meer.
func TestFailedPickExpiresWhenTheWorktreeChanges(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	if _, err := e.commitFile("a.txt"); err != nil {
		t.Fatal(err)
	}
	second, err := e.commitFile("b.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.brokenSigning()

	if err := e.operations.Revert(ctx, e.root, second); errorCode(err) != CodeSigningKeyMissing {
		t.Fatalf("Revert = %v, want %s", err, CodeSigningKeyMissing)
	}
	e.write("a.txt", "daarna gewijzigd\n")

	if pick, _ := e.operations.FailedPick(ctx, e.root); pick.Hash != "" {
		t.Errorf("FailedPick = %+v, want nothing after a new change", pick)
	}
	if err := e.operations.DiscardFailedPick(ctx, e.root); errorCode(err) != CodeNotFound {
		t.Errorf("DiscardFailedPick = %v, want %s", err, CodeNotFound)
	}
}
