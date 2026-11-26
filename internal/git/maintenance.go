package git

import (
	"bytes"
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Onderhoud van een grote repository: sparse checkout, `count-objects`, de caches voor een snelle
// `status` en `git maintenance`. Alles hier werkt op de config of de werkmap van één repository,
// behalve `maintenance start` en `stop`: die raken de planner van het systeem.

// ObjectCounts is de uitvoer van `git count-objects -v`. Groottes zijn in kibibytes, zoals git ze geeft.
type ObjectCounts struct {
	// Loose zijn de losse objecten en LooseKiB hun schijfgebruik.
	Loose    int64
	LooseKiB int64
	// Packed zijn de objecten in packfiles, Packs het aantal packfiles en PackKiB hun schijfgebruik.
	Packed  int64
	Packs   int64
	PackKiB int64
	// Prunable zijn de losse objecten die ook in een pack zitten; `git prune-packed` ruimt ze op.
	Prunable int64
	// Garbage zijn de bestanden in de objectmap die geen object zijn, en GarbageKiB hun grootte.
	Garbage    int64
	GarbageKiB int64
}

// CountObjects leest `git count-objects -v`.
func (r *Runner) CountObjects(ctx context.Context, root string) (ObjectCounts, error) {
	out, err := r.Read(ctx, root, "count-objects", "-v")
	if err != nil {
		return ObjectCounts{}, err
	}

	return parseCountObjects(out), nil
}

// parseCountObjects leest "sleutel: getal" per regel; wat git erbij zet dat we niet kennen (de
// regel "alternate:") slaat hij over.
func parseCountObjects(out []byte) ObjectCounts {
	var counts ObjectCounts

	for line := range strings.SplitSeq(string(out), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			continue
		}

		switch strings.TrimSpace(key) {
		case "count":
			counts.Loose = n
		case "size":
			counts.LooseKiB = n
		case "in-pack":
			counts.Packed = n
		case "packs":
			counts.Packs = n
		case "size-pack":
			counts.PackKiB = n
		case "prune-packable":
			counts.Prunable = n
		case "garbage":
			counts.Garbage = n
		case "size-garbage":
			counts.GarbageKiB = n
		}
	}

	return counts
}

// Setting is een bool in de config van de repository: de waarde zoals git hem gebruikt uit welke scope
// ook, en wat er in de eigen config van de repository staat.
type Setting struct {
	// Enabled is de waarde die git gebruikt.
	Enabled bool
	// Local is wat in .git/config staat: "true", "false", de ruwe waarde, of leeg als de sleutel daar
	// niet staat.
	Local string
	// Custom is de waarde als die geen bool is: core.fsmonitor kan het pad van een hook zijn. Git leest
	// dat als aan, en de app laat zo'n waarde met rust.
	Custom string
}

// BoolSetting leest key (een bool) in root, per scope: system, global, local en worktree (daar zet
// `sparse-checkout` zijn instellingen), waarvan de laatste die
// de sleutel heeft wint, zoals bij git. Niet met een gewone `config --get`: de runner zet
// core.fsmonitor=false op elke aanroep (zie baseArgs), en dat zou hier altijd "uit" geven. Een
// waarde die geen bool is, is Custom en telt als aan.
func (r *Runner) BoolSetting(ctx context.Context, root, key string) (Setting, error) {
	var setting Setting

	for _, scope := range []string{"--system", "--global", "--local", "--worktree"} {
		value, found, err := r.rawSetting(ctx, root, scope, "--get", key)
		if err != nil {
			// Een systeem- of globale config die er niet is of niet te lezen is, zegt niets over de sleutel.
			if scope != "--local" && ctx.Err() == nil {
				continue
			}

			return Setting{}, err
		}
		if !found {
			continue
		}

		setting.Enabled, setting.Custom = boolValue(value)
		if scope == "--local" {
			switch {
			case setting.Custom != "":
				setting.Local = setting.Custom
			case setting.Enabled:
				setting.Local = "true"
			default:
				setting.Local = "false"
			}
		}
	}

	return setting, nil
}

func (r *Runner) rawSetting(ctx context.Context, root string, args ...string) (string, bool, error) {
	out, err := r.Read(ctx, root, append([]string{"config"}, args...)...)
	if isExit(err, 1) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}

	return strings.TrimSpace(string(out)), true, nil
}

// boolValue leest een waarde zoals git een bool leest: "true", "yes", "on", "1" en een sleutel zonder
// waarde zijn waar; "false", "no", "off", "0" onwaar. Al het andere is waar, met de waarde als custom.
func boolValue(value string) (enabled bool, custom string) {
	switch strings.ToLower(value) {
	case "", "true", "yes", "on", "1":
		return true, ""
	case "false", "no", "off", "0":
		return false, ""
	}

	return true, value
}

// IsPartialClone zegt of de repository een partial clone is: er is een promisor-remote, dus git haalt
// ontbrekende objecten op wanneer een blame, een diff of een checkout ze nodig heeft.
func (r *Runner) IsPartialClone(ctx context.Context, root string) (bool, error) {
	out, err := r.Read(ctx, root, "config", "--local", "--get-regexp", `^(extensions\.partialclone|remote\..*\.promisor)$`)
	if isExit(err, 1) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	return len(bytes.TrimSpace(out)) > 0, nil
}

// SparseState is hoe sparse checkout in een repository staat.
type SparseState struct {
	// Enabled is core.sparseCheckout.
	Enabled bool
	// Cone is core.sparseCheckoutCone: de mappen zijn dan de lijst; anders zijn het patronen en kan de
	// app ze niet als mappen tonen.
	Cone bool
	// Dirs zijn de mappen van de lijst (alleen met Cone), met "/" als scheidingsteken.
	Dirs []string
}

// Sparse leest de sparse checkout van root.
func (r *Runner) Sparse(ctx context.Context, root string) (SparseState, error) {
	enabled, err := r.BoolSetting(ctx, root, "core.sparseCheckout")
	if err != nil {
		return SparseState{}, err
	}
	cone, err := r.BoolSetting(ctx, root, "core.sparseCheckoutCone")
	if err != nil {
		return SparseState{}, err
	}

	state := SparseState{Enabled: enabled.Enabled, Cone: cone.Enabled, Dirs: []string{}}
	if !state.Enabled || !state.Cone {
		return state, nil
	}

	out, err := r.Read(ctx, root, "sparse-checkout", "list")
	if err != nil {
		return SparseState{}, err
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if line = strings.TrimRight(line, "\r"); line != "" {
			state.Dirs = append(state.Dirs, line)
		}
	}

	return state, nil
}

// SparseSet zet de sparse checkout van root op dirs (cone-modus): git checkt alleen die mappen uit,
// met alles daarin, plus de bestanden direct in de mappen erboven. Geen mappen geeft alleen de
// bestanden in de root. In een partial clone haalt git de bestanden van nieuwe mappen op.
func (r *Runner) SparseSet(ctx context.Context, root string, dirs []string) error {
	args := []string{"sparse-checkout", "set", "--cone", "--"}
	for _, dir := range dirs {
		args = append(args, filepath.ToSlash(dir))
	}
	_, err := r.Run(ctx, root, args...)

	return err
}

// SparseDisable zet sparse checkout uit (`git sparse-checkout disable`): alle bestanden komen terug in
// de werkmap.
func (r *Runner) SparseDisable(ctx context.Context, root string) error {
	_, err := r.Run(ctx, root, "sparse-checkout", "disable")

	return err
}

// MaxSparseDirs is het grootste aantal mappen dat SparseTree geeft; een repository met meer mappen
// krijgt een lijst die daar afbreekt (Truncated).
const MaxSparseDirs = 20_000

// SparseTree geeft de mappen in de boom van HEAD, ook die buiten de sparse checkout: de boom is wat in
// de repository staat, niet wat in de werkmap staat. Een submodule is geen map. Het gaat met één
// `ls-tree`; in een partial clone zonder bomen (--filter=tree:0) haalt git ze daarvoor op.
func (r *Runner) SparseTree(ctx context.Context, root string) (dirs []string, truncated bool, err error) {
	out, err := r.Read(ctx, root, "ls-tree", "-d", "-r", "-z", "--name-only", "HEAD")
	if err != nil {
		return nil, false, err
	}

	dirs = []string{}
	for name := range bytes.SplitSeq(out, []byte{0}) {
		if len(name) == 0 {
			continue
		}
		if len(dirs) >= MaxSparseDirs {
			return dirs, true, nil
		}
		dirs = append(dirs, string(name))
	}

	return dirs, false, nil
}

// MaintenanceRepos zijn de repositories waarvoor `git maintenance` op de achtergrond draait
// (maintenance.repo in de globale config).
func (r *Runner) MaintenanceRepos(ctx context.Context, root string) ([]string, error) {
	out, err := r.Read(ctx, root, "config", "--global", "-z", "--get-all", "maintenance.repo")
	if isExit(err, 1) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var repos []string
	for value := range strings.SplitSeq(string(out), "\x00") {
		if value != "" {
			repos = append(repos, value)
		}
	}

	return repos, nil
}

// MaintenanceRegistered zegt of root een van de repositories van MaintenanceRepos is.
func (r *Runner) MaintenanceRegistered(ctx context.Context, root string) (bool, error) {
	repos, err := r.MaintenanceRepos(ctx, root)
	if err != nil {
		return false, err
	}

	want := normalizeRepoPath(root)

	return slices.ContainsFunc(repos, func(repo string) bool { return normalizeRepoPath(repo) == want }), nil
}

// normalizeRepoPath maakt paden vergelijkbaar: git schrijft maintenance.repo met "/", en een schijfletter
// kan in hoofdletters of kleine letters staan.
func normalizeRepoPath(p string) string {
	p = strings.TrimRight(filepath.ToSlash(p), "/")
	if len(p) >= 2 && p[1] == ':' {
		p = strings.ToLower(p[:1]) + p[1:]
	}

	return p
}

// MaintenanceStart doet `git maintenance start`: de repository komt in maintenance.repo en git zet een
// planning klaar die elk uur, dag en week onderhoud doet. Op Windows is dat een geplande taak in de
// Taakplanner (voor alle repositories die onderhoud hebben), op macOS een launchd-agent, op Linux
// een systemd-timer of crontab.
func (r *Runner) MaintenanceStart(ctx context.Context, root string) error {
	_, err := r.Run(ctx, root, "maintenance", "start")

	return err
}

// MaintenanceStop doet `git maintenance stop`: de planning gaat weg voor alle repositories. Wat in
// maintenance.repo staat, blijft staan; `start` zet de planning terug.
func (r *Runner) MaintenanceStop(ctx context.Context, root string) error {
	_, err := r.Run(ctx, root, "maintenance", "stop")

	return err
}

// MaintenanceUnregister haalt root uit maintenance.repo, zodat de planning hem niet meer doet. De
// planning zelf blijft voor de andere repositories.
func (r *Runner) MaintenanceUnregister(ctx context.Context, root string) error {
	_, err := r.Run(ctx, root, "maintenance", "unregister", "--force")

	return err
}

// OptimiseTasks zijn de taken van Optimise: de commit-graph (snelle log en graph), losse objecten in een
// pack, en de packs samenvoegen. Geen `gc` en geen `prune`: wat bereikbaar is of kort geleden is
// gemaakt, blijft, en er gaat niets over het netwerk.
var OptimiseTasks = []string{"commit-graph", "loose-objects", "incremental-repack"}

// Optimise draait de OptimiseTasks één keer, nu. Het kan op een grote repository minuten duren.
// incremental-repack komt pas na loose-objects, en alleen als er een pack is: zonder faalt hij in git
// ("no pack files to index").
func (r *Runner) Optimise(ctx context.Context, root string) error {
	if err := r.runTasks(ctx, root, OptimiseTasks[:2]); err != nil {
		return err
	}

	counts, err := r.CountObjects(ctx, root)
	if err != nil || counts.Packs == 0 {
		return err
	}

	return r.runTasks(ctx, root, OptimiseTasks[2:])
}

func (r *Runner) runTasks(ctx context.Context, root string, tasks []string) error {
	args := []string{"maintenance", "run"}
	for _, task := range tasks {
		args = append(args, "--task="+task)
	}
	_, err := r.Run(ctx, root, args...)

	return err
}
