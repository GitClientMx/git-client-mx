package services

import (
	"context"
	"path"
	"runtime"
	"slices"
	"strings"
	"time"

	"git-client-mx/internal/git"
)

// Onderhoud van een grote repository, onder Repository health: sparse checkout, wat de objecten in
// de repository kosten, de caches voor een snelle `status`, en `git maintenance`.

// optimiseTimeout is hoe lang Optimise hoogstens duurt; op een grote repository kan het minuten zijn.
const optimiseTimeout = 10 * time.Minute

// Setting-namen in de config die de app aan- en uitzet.
const (
	settingFSMonitor      = "core.fsmonitor"
	settingUntrackedCache = "core.untrackedCache"
)

// MaintenanceStatus is hoe het onderhoud van de repository ervoor staat.
type MaintenanceStatus struct {
	Objects ObjectCounts `json:"objects"`
	// Partial: de repository is een partial clone. Git haalt dan ontbrekende objecten op wanneer een
	// blame, een diff of een checkout ze nodig heeft; dat kost tijd en is geen fout.
	Partial bool `json:"partial"`
	// FSMonitor is core.fsmonitor: git laat dan een achtergrondproces de wijzigingen in de werkmap
	// bijhouden, zodat `status` niet elke map hoeft te doorlopen.
	FSMonitor ConfigSwitch `json:"fsmonitor"`
	// UntrackedCache is core.untrackedCache: git onthoudt wat er in elke map aan niet-gevolgde
	// bestanden stond.
	UntrackedCache ConfigSwitch `json:"untrackedCache"`
	// Background zegt of `git maintenance` voor deze repository op de achtergrond draait.
	Background BackgroundMaintenance `json:"background"`
	// OptimiseTasks zijn de taken van Optimise, in de woorden van git.
	OptimiseTasks []string `json:"optimiseTasks"`
}

// ObjectCounts is `git count-objects -v`, met groottes in bytes.
type ObjectCounts struct {
	Loose        int64 `json:"loose"`
	LooseBytes   int64 `json:"looseBytes"`
	Packed       int64 `json:"packed"`
	Packs        int64 `json:"packs"`
	PackBytes    int64 `json:"packBytes"`
	Prunable     int64 `json:"prunable"`
	Garbage      int64 `json:"garbage"`
	GarbageBytes int64 `json:"garbageBytes"`
}

// ConfigSwitch is een instelling die de app aan en uit zet, in de config van de repository.
type ConfigSwitch struct {
	// Enabled is wat git gebruikt, uit welke scope ook.
	Enabled bool `json:"enabled"`
	// Custom is een waarde die geen bool is, zoals het pad van een hook voor core.fsmonitor; de app
	// laat die met rust.
	Custom string `json:"custom"`
	// Supported is onwaar als git de instelling op dit systeem niet kan gebruiken.
	Supported bool `json:"supported"`
}

// BackgroundMaintenance is `git maintenance` op de achtergrond.
type BackgroundMaintenance struct {
	// Registered: deze repository staat in maintenance.repo in de globale config.
	Registered bool `json:"registered"`
	// Scheduler zegt waarmee git de planning maakt: "a scheduled task in Task Scheduler" op Windows.
	Scheduler string `json:"scheduler"`
}

// SparseTree is de boom van mappen waaruit de gebruiker kiest, en wat nu is uitgecheckt.
type SparseTree struct {
	// Enabled is core.sparseCheckout; Cone zegt of de lijst mappen zijn. Staat sparse checkout aan met
	// patronen (geen cone-modus), dan kan de app ze niet als mappen tonen en zijn Dirs leeg.
	Enabled bool `json:"enabled"`
	Cone    bool `json:"cone"`
	// Selected zijn de mappen van de lijst; alles daarin is uitgecheckt.
	Selected []string `json:"selected"`
	// Dirs zijn alle mappen in de boom van HEAD, ook die buiten de sparse checkout.
	Dirs []string `json:"dirs"`
	// Truncated: er zijn meer mappen dan git.MaxSparseDirs; de lijst breekt af.
	Truncated bool `json:"truncated"`
	// Partial: zie MaintenanceStatus.Partial; kiezen haalt dan bestanden op.
	Partial bool `json:"partial"`
}

// Maintenance leest hoe het onderhoud van root ervoor staat. Hij verandert niets.
func (s *HealthService) Maintenance(ctx context.Context, root string) (MaintenanceStatus, error) {
	if err := s.workspace.require(root); err != nil {
		return MaintenanceStatus{}, err
	}

	runner := s.workspace.git

	counts, err := runner.CountObjects(ctx, root)
	if err != nil {
		return MaintenanceStatus{}, toError(err)
	}
	partial, err := runner.IsPartialClone(ctx, root)
	if err != nil {
		return MaintenanceStatus{}, toError(err)
	}
	fsmonitor, err := runner.BoolSetting(ctx, root, settingFSMonitor)
	if err != nil {
		return MaintenanceStatus{}, toError(err)
	}
	untracked, err := runner.BoolSetting(ctx, root, settingUntrackedCache)
	if err != nil {
		return MaintenanceStatus{}, toError(err)
	}
	registered, err := runner.MaintenanceRegistered(ctx, root)
	if err != nil {
		return MaintenanceStatus{}, toError(err)
	}

	return MaintenanceStatus{
		Objects: ObjectCounts{
			Loose: counts.Loose, LooseBytes: counts.LooseKiB << 10,
			Packed: counts.Packed, Packs: counts.Packs, PackBytes: counts.PackKiB << 10,
			Prunable: counts.Prunable, Garbage: counts.Garbage, GarbageBytes: counts.GarbageKiB << 10,
		},
		Partial:        partial,
		FSMonitor:      ConfigSwitch{Enabled: fsmonitor.Enabled, Custom: fsmonitor.Custom, Supported: fsmonitorSupported()},
		UntrackedCache: ConfigSwitch{Enabled: untracked.Enabled, Custom: untracked.Custom, Supported: true},
		Background:     BackgroundMaintenance{Registered: registered, Scheduler: schedulerName()},
		OptimiseTasks:  slices.Clone(git.OptimiseTasks),
	}, nil
}

// fsmonitorSupported: de ingebouwde fsmonitor van git bestaat voor Windows en macOS.
func fsmonitorSupported() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

// schedulerName is waarmee `git maintenance start` op dit systeem de planning maakt.
func schedulerName() string {
	switch runtime.GOOS {
	case "windows":
		return "a scheduled task in Task Scheduler"
	case "darwin":
		return "launchd agents"
	default:
		return "a systemd timer or a crontab entry"
	}
}

// SetFSMonitor zet core.fsmonitor aan of uit in de config van de repository (niet globaal).
func (s *HealthService) SetFSMonitor(ctx context.Context, root string, on bool) error {
	return s.setSwitch(ctx, root, settingFSMonitor, "Turn "+onOff(on)+" the file system monitor", on)
}

// SetUntrackedCache zet core.untrackedCache aan of uit in de config van de repository.
func (s *HealthService) SetUntrackedCache(ctx context.Context, root string, on bool) error {
	return s.setSwitch(ctx, root, settingUntrackedCache, "Turn "+onOff(on)+" the untracked cache", on)
}

func onOff(on bool) string {
	if on {
		return "on"
	}

	return "off"
}

// setSwitch zet key aan ("true") of uit in de config van de repository. Uit haalt de sleutel daar
// weg; geeft een andere scope hem dan nog aan, dan wordt het "false", anders blijft die scope winnen.
// Een waarde die geen bool is (een hook voor core.fsmonitor) zet de app niet over.
func (s *HealthService) setSwitch(ctx context.Context, root, key, title string, on bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	runner := s.workspace.git

	before, err := runner.ScopedConfig(ctx, root, "local", key)
	if err != nil {
		return toError(err)
	}

	if on {
		if key == settingFSMonitor && !fsmonitorSupported() {
			return invalidArgument("the file system monitor of git only exists on Windows and macOS")
		}
		err = runner.SetScopedConfig(ctx, root, "local", key, "true")
	} else {
		err = runner.SetScopedConfig(ctx, root, "local", key, "")
		if err == nil {
			if setting, readErr := runner.BoolSetting(ctx, root, key); readErr == nil && setting.Enabled {
				err = runner.SetScopedConfig(ctx, root, "local", key, "false")
			}
		}
	}
	if err != nil {
		return toError(err)
	}

	after, err := runner.ScopedConfig(ctx, root, "local", key)
	if err != nil {
		return toError(err)
	}
	if after != before {
		s.workspace.record(ctx, root, undoRecord{Kind: UndoRepoConfig, Title: title, Name: key, Before: before, After: after})
	}

	return nil
}

// SparseTree geeft de mappen van HEAD en de sparse checkout zoals die nu is. In een partial clone
// zonder bomen kan het even duren, omdat git de bomen dan ophaalt.
func (s *HealthService) SparseTree(ctx context.Context, root string) (SparseTree, error) {
	if err := s.workspace.require(root); err != nil {
		return SparseTree{}, err
	}

	runner := s.workspace.git

	state, err := runner.Sparse(ctx, root)
	if err != nil {
		return SparseTree{}, toError(err)
	}
	partial, err := runner.IsPartialClone(ctx, root)
	if err != nil {
		return SparseTree{}, toError(err)
	}

	tree := SparseTree{Enabled: state.Enabled, Cone: state.Cone, Selected: state.Dirs, Dirs: []string{}, Partial: partial}
	if tree.Selected == nil {
		tree.Selected = []string{}
	}

	// Een repository zonder commit heeft geen boom.
	if _, err := runner.Head(ctx, root); err != nil {
		return tree, nil
	}
	dirs, truncated, err := runner.SparseTree(ctx, root)
	if err != nil {
		return SparseTree{}, toError(err)
	}
	tree.Dirs, tree.Truncated = dirs, truncated

	return tree, nil
}

// SetSparse zet de sparse checkout van root op dirs (cone-modus): alleen die mappen, met alles
// daarin, komen in de werkmap, plus de bestanden direct in de mappen erboven. Wat niet meer
// meedoet, verdwijnt uit de werkmap; wijzigingen daarin houden git tegen. In een partial clone
// haalt git de bestanden van nieuwe mappen op, en dat duurt.
func (s *HealthService) SetSparse(ctx context.Context, root string, dirs []string) error {
	cleaned := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		dir = strings.Trim(strings.ReplaceAll(dir, `\`, "/"), "/")
		if !validSparseDir(dir) {
			return invalidArgument("not a folder in the repository: " + dir)
		}
		cleaned = append(cleaned, dir)
	}
	slices.Sort(cleaned)
	cleaned = slices.Compact(cleaned)

	return s.changeSparse(ctx, root, "Choose folders for sparse checkout", func() error {
		return s.workspace.git.SparseSet(ctx, root, cleaned)
	}, cleaned)
}

// DisableSparse zet sparse checkout uit: alle bestanden komen terug in de werkmap.
func (s *HealthService) DisableSparse(ctx context.Context, root string) error {
	return s.changeSparse(ctx, root, "Turn off sparse checkout", func() error {
		return s.workspace.git.SparseDisable(ctx, root)
	}, nil)
}

// changeSparse voert change uit onder het slot van de repository en bewaart de oude lijst voor
// Ongedaan maken. want is de lijst na afloop, of nil voor uitgezet.
func (s *HealthService) changeSparse(ctx context.Context, root, title string, change func() error, want []string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	// Een partial clone kan veel bestanden ophalen; geen eigen grens, de gebruiker kan afbreken.
	before, err := s.workspace.git.Sparse(ctx, root)
	if err != nil {
		return toError(err)
	}
	if err := change(); err != nil {
		return toError(err)
	}

	// Stond sparse checkout aan met patronen, dan is er geen lijst mappen om terug te zetten.
	if before.Enabled && !before.Cone {
		return nil
	}
	rec := undoRecord{Kind: UndoSparse, Title: title, Text: strings.Join(before.Dirs, "\n"), Existed: before.Enabled, Mode: "set"}
	if want == nil {
		rec.Mode = "disable"
	}
	if rec.Mode == "disable" && !before.Enabled {
		return nil
	}
	// De lijst zoals git hem na afloop heeft: in cone-modus laat git een map weg waarvan een bovenliggende
	// map al in de lijst staat.
	after, err := s.workspace.git.Sparse(ctx, root)
	if err != nil {
		return toError(err)
	}
	rec.After = strings.Join(after.Dirs, "\n")
	if rec.Mode == "set" && before.Enabled && slices.Equal(before.Dirs, after.Dirs) {
		return nil
	}
	s.workspace.record(ctx, root, rec)

	return nil
}

// validSparseDir zegt of dir (met "/", zonder slash aan de randen) een map in de repository kan
// zijn: geen ".." of ".git", en niets dat git niet in een pad zet.
func validSparseDir(dir string) bool {
	if dir == "" || strings.ContainsAny(dir, "\x00\r\n") || path.IsAbs(dir) {
		return false
	}
	for part := range strings.SplitSeq(dir, "/") {
		switch strings.ToLower(part) {
		case "", ".", "..", ".git":
			return false
		}
	}

	return true
}

// StartMaintenance doet `git maintenance start` voor root. Git zet daarbij een planning klaar voor
// alle repositories met onderhoud; op Windows is dat een geplande taak in de Taakplanner. Het
// onderhoud zelf is niets anders dan wat Optimise ook doet, elk uur of elke dag op de achtergrond.
func (s *HealthService) StartMaintenance(ctx context.Context, root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	runner := s.workspace.git
	was, err := runner.MaintenanceRegistered(ctx, root)
	if err != nil {
		return toError(err)
	}
	if err := runner.MaintenanceStart(ctx, root); err != nil {
		return toError(err)
	}
	if !was {
		s.workspace.record(ctx, root, undoRecord{Kind: UndoMaintenance, Title: "Start background maintenance", Mode: "start"})
	}

	return nil
}

// StopMaintenance haalt root uit het onderhoud op de achtergrond. Is het de laatste repository, dan
// gaat de planning zelf ook weg (`git maintenance stop`): zo blijft het onderhoud van andere
// repositories draaien.
func (s *HealthService) StopMaintenance(ctx context.Context, root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	runner := s.workspace.git
	was, err := runner.MaintenanceRegistered(ctx, root)
	if err != nil {
		return toError(err)
	}
	if err := stopMaintenance(ctx, runner, root); err != nil {
		return toError(err)
	}
	if was {
		s.workspace.record(ctx, root, undoRecord{Kind: UndoMaintenance, Title: "Stop background maintenance", Mode: "stop"})
	}

	return nil
}

// stopMaintenance haalt root uit het onderhoud en, als dat de laatste repository was, de planning.
func stopMaintenance(ctx context.Context, runner *git.Runner, root string) error {
	if err := runner.MaintenanceUnregister(ctx, root); err != nil {
		return err
	}

	repos, err := runner.MaintenanceRepos(ctx, root)
	if err != nil {
		return err
	}
	if len(repos) > 0 {
		return nil
	}

	return runner.MaintenanceStop(ctx, root)
}

// Optimise draait één keer het onderhoud dat git op de achtergrond zou doen: de commit-graph bijwerken
// (snellere log en graph), losse objecten in een pack zetten en packs samenvoegen. Er wordt niets
// weggegooid en er gaat niets over het netwerk. Dit kan niet ongedaan, en het is ook niet nodig:
// de repository bevat daarna dezelfde objecten.
func (s *HealthService) Optimise(ctx context.Context, root string) error {
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	ctx, cancel := context.WithTimeout(ctx, optimiseTimeout)
	defer cancel()

	return toError(s.workspace.git.Optimise(ctx, root))
}

// IsPartialClone zegt of root een partial clone is: git haalt dan ontbrekende objecten op de remote op
// wanneer een blame of een diff ze nodig heeft. De weergaven laten dat als wachten zien, niet als fout.
func (s *HealthService) IsPartialClone(ctx context.Context, root string) (bool, error) {
	if err := s.workspace.require(root); err != nil {
		return false, err
	}

	partial, err := s.workspace.git.IsPartialClone(ctx, root)

	return partial, toError(err)
}
