package assistant

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
)

// maxRestorePoints: zoveel herstelpunten per repository; het oudste gaat eruit.
const maxRestorePoints = 20

// ErrNoRestorePoint betekent dat er geen herstelpunt met dat id is.
var ErrNoRestorePoint = errors.New("assistant: no such restore point")

// RestorePoint is de stand van een repository vlak voordat de assistent iets veranderde. Terugzetten
// maakt van elke lokale branch, HEAD, de index en de werkmap weer wat ze toen waren. Een push is er
// niet mee terug te draaien.
type RestorePoint struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
	// Note is wat de assistent ging doen: de samenvatting van het plan.
	Note string `json:"note"`
	// Head is de commit van HEAD, leeg zonder commits; Branch de branch, leeg als HEAD los stond.
	Head   string `json:"head"`
	Branch string `json:"branch"`
	// Branches zijn de lokale branches en hun commit.
	Branches map[string]string `json:"branches"`
	// Worktree is een stash-commit met de wijzigingen in index en werkmap, of leeg als er geen waren.
	Worktree string `json:"worktree"`
	// Incomplete: de wijzigingen in de werkmap konden niet mee (git kan geen stash maken zolang er
	// conflicten zijn).
	Incomplete bool `json:"incomplete"`
}

// restoreMu houdt het lezen en schrijven van het bestand met herstelpunten op volgorde.
var restoreMu sync.Mutex

// CreateRestorePoint legt de stand van root vast. De refs onder refs/git-client-mx/restore houden de
// commits vast, zodat git ze niet opruimt; ze gaan niet mee met een push.
func CreateRestorePoint(ctx context.Context, runner *git.Runner, root, note string) (RestorePoint, error) {
	point := RestorePoint{ID: newID(), At: time.Now().UTC(), Note: cut(note, 300), Branches: map[string]string{}}

	head, err := runner.Exec(ctx, root, true, "rev-parse", "--verify", "-q", "HEAD")
	if err != nil {
		return RestorePoint{}, err
	}
	point.Head = strings.TrimSpace(string(head.Stdout))

	branch, err := runner.Exec(ctx, root, true, "symbolic-ref", "-q", "--short", "HEAD")
	if err != nil {
		return RestorePoint{}, err
	}
	point.Branch = strings.TrimSpace(string(branch.Stdout))

	refs, err := runner.Read(ctx, root, "for-each-ref", "--format=%(refname:short)%00%(objectname)", "refs/heads")
	if err != nil {
		return RestorePoint{}, err
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(refs)), "\n") {
		if name, commit, ok := strings.Cut(line, "\x00"); ok {
			point.Branches[name] = commit
		}
	}

	if point.Head != "" {
		stash, err := runner.Exec(ctx, root, false, "stash", "create", "restore point of Git Client MX")
		switch {
		case err != nil:
			return RestorePoint{}, err
		case stash.ExitCode != 0:
			point.Incomplete = true
		default:
			point.Worktree = strings.TrimSpace(string(stash.Stdout))
		}
	}

	for name, commit := range map[string]string{"head": point.Head, "worktree": point.Worktree} {
		if commit == "" {
			continue
		}
		if _, err := runner.Run(ctx, root, "update-ref", "refs/git-client-mx/restore/"+point.ID+"/"+name, commit); err != nil {
			return RestorePoint{}, err
		}
	}

	if err := saveRestorePoint(ctx, runner, root, point); err != nil {
		return RestorePoint{}, err
	}

	return point, nil
}

// RestorePoints zijn de herstelpunten van root, het nieuwste eerst.
func RestorePoints(ctx context.Context, runner *git.Runner, root string) ([]RestorePoint, error) {
	restoreMu.Lock()
	defer restoreMu.Unlock()

	path, err := restoreFile(ctx, runner, root)
	if err != nil {
		return nil, err
	}

	return readRestorePoints(path), nil
}

// Restore zet root terug naar herstelpunt id. Een lopende merge of rebase wordt eerst afgebroken.
// Branches die er later bij kwamen, blijven staan.
func Restore(ctx context.Context, runner *git.Runner, root, id string) error {
	points, err := RestorePoints(ctx, runner, root)
	if err != nil {
		return err
	}

	var point *RestorePoint
	for i := range points {
		if points[i].ID == id {
			point = &points[i]
		}
	}
	if point == nil {
		return ErrNoRestorePoint
	}
	// Head en Branch komen uit een bestand en gaan hieronder zonder --end-of-options naar git (zie
	// daar). Git zelf maakt geen branchnaam die met "-" begint, en HEAD is altijd een hash.
	if strings.HasPrefix(point.Branch, "-") {
		return git.ErrInvalidBranchName
	}
	if point.Head != "" && !git.ValidHash(point.Head) {
		return git.ErrInvalidRevision
	}

	if op, err := runner.Operation(ctx, root); err == nil && op.Kind != git.OperationNone {
		// Lukt afbreken niet, dan doet de checkout hieronder het alsnog grof.
		_ = runner.AbortOperation(ctx, root, op.Kind)
	}

	for name, commit := range point.Branches {
		if _, err := runner.Run(ctx, root, "update-ref", "refs/heads/"+name, commit); err != nil {
			return err
		}
	}

	// Geen --end-of-options: checkout en reset kennen dat pas sinds git 2.44 en weigeren het
	// daarvoor (de app ondersteunt 2.40). Een "--" achter de naam of hash zegt dat het een branch of
	// revisie is en geen pad; dat het geen optie is, staat hierboven vast. Niet switch, dat
	// --end-of-options wel kent: switch weigert zolang een merge of rebase loopt, en checkout -f is
	// hier juist de grove terugval als afbreken mislukte.
	switch {
	case point.Branch != "":
		if _, err := runner.Run(ctx, root, "checkout", "-f", point.Branch, "--"); err != nil {
			return err
		}
	case point.Head != "":
		if _, err := runner.Run(ctx, root, "checkout", "-f", "--detach", point.Head, "--"); err != nil {
			return err
		}
	}

	if point.Head != "" {
		if _, err := runner.Run(ctx, root, "reset", "--hard", point.Head, "--"); err != nil {
			return err
		}
	}

	if point.Worktree != "" {
		// Met --index komt ook terug wat gestaged was; lukt dat niet, dan alleen de werkmap.
		if _, err := runner.Run(ctx, root, "stash", "apply", "--index", point.Worktree); err != nil {
			if _, err := runner.Run(ctx, root, "stash", "apply", point.Worktree); err != nil {
				return fmt.Errorf("the branches are back, but the changes in the working tree could not be applied: %w", err)
			}
		}
	}

	return nil
}

func saveRestorePoint(ctx context.Context, runner *git.Runner, root string, point RestorePoint) error {
	restoreMu.Lock()
	defer restoreMu.Unlock()

	path, err := restoreFile(ctx, runner, root)
	if err != nil {
		return err
	}

	points := append([]RestorePoint{point}, readRestorePoints(path)...)
	if len(points) > maxRestorePoints {
		for _, old := range points[maxRestorePoints:] {
			_, _ = runner.Run(ctx, root, "update-ref", "-d", "refs/git-client-mx/restore/"+old.ID+"/head")
			_, _ = runner.Run(ctx, root, "update-ref", "-d", "refs/git-client-mx/restore/"+old.ID+"/worktree")
		}
		points = points[:maxRestorePoints]
	}

	data, err := json.MarshalIndent(points, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}

	return os.Rename(temp, path)
}

// restoreFile is het bestand met herstelpunten, in de .git-map: het hoort bij de repository en gaat
// nergens mee naartoe.
func restoreFile(ctx context.Context, runner *git.Runner, root string) (string, error) {
	gitDir, _, err := runner.GitDirs(ctx, root)
	if err != nil {
		return "", err
	}

	return filepath.Join(gitDir, "git-client-mx", "restore-points.json"), nil
}

// readRestorePoints leest de lijst; een bestand dat er niet is of kapot is, is een lege lijst.
func readRestorePoints(path string) []RestorePoint {
	data, err := os.ReadFile(path)
	if err != nil {
		return []RestorePoint{}
	}

	var points []RestorePoint
	if json.Unmarshal(data, &points) != nil {
		return []RestorePoint{}
	}

	return points
}

func newID() string {
	data := make([]byte, 3)
	if _, err := rand.Read(data); err != nil {
		panic(err)
	}

	return time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(data)
}
