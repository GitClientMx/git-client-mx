package services

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/secretscan"
)

// Geheimen vóór de commit (docs/ONTWIKKELEN.md, 73): Changes scant de gestagede diff op herkenbare
// geheimen en toont per vondst bestand, regel, soort en een gemaskeerd begin. Een vondst blokkeert niets; wat de
// gebruiker kan doen (toch committen, unstagen, aan .gitignore toevoegen) is bestaande functionaliteit van
// ChangesService. Dit bestand heeft de scan, het afzetten van een melding per regel en het zoeken naar dezelfde
// waarde in de historie.

// maxSecretHistory is hoeveel commits FindInHistory teruggeeft.
const maxSecretHistory = 50

// SecretStore bewaart per repository welke regels de gebruiker als "geen geheim" markeerde; in de desktop-app de
// instellingen.
type SecretStore interface {
	SecretDismissals(repository string) ([]string, error)
	SetSecretDismissals(repository string, keys []string) error
}

// SecretFinding is een vondst in de gestagede diff. De waarde zelf zit er nooit in: alleen een gemaskeerd begin.
type SecretFinding struct {
	Path string `json:"path"`
	// Line is het regelnummer in het nieuwe bestand; 0 bij een .env-bestand als geheel.
	Line int `json:"line"`
	// Kind zegt wat het lijkt, Masked het begin van de waarde.
	Kind   string `json:"kind"`
	Masked string `json:"masked"`
	// Low is waar bij een vermoedelijk voorbeeld (documentatie, test): de melding is dan zachter.
	Low bool `json:"low"`
	// Key kenmerkt de regel, voor Dismiss.
	Key string `json:"key"`
	// Searchable is waar als er een waarde is om in de historie te zoeken (niet bij een .env-bestand als geheel).
	Searchable bool `json:"searchable"`
	// Commit is de commit die de regel toevoegde, als de waarde in het eindresultaat niet meer staat maar wel in de
	// historie; Line is dan het regelnummer in die commit. Anders leeg.
	Commit string `json:"commit"`
}

// SecretScan is de uitkomst van Scan.
type SecretScan struct {
	// Findings staan met de zekere vondsten eerst, daarna op pad en regel.
	Findings []SecretFinding `json:"findings"`
	// Dismissed is hoeveel vondsten de gebruiker eerder afzette en dus ontbreken.
	Dismissed int `json:"dismissed"`
	// Partial is waar als een scan van commits niet elke commit apart naliep (meer dan maxSecretCommits): wat een
	// oudere commit toevoegde en weer weghaalde, kan dan ontbreken.
	Partial bool `json:"partial"`
}

// SecretCommit is een commit waarin dezelfde waarde voorkwam of verdween.
type SecretCommit struct {
	Hash    string    `json:"hash"`
	Subject string    `json:"subject"`
	Date    time.Time `json:"date"`
}

// SecretHistory is waar een waarde in de historie staat.
type SecretHistory struct {
	Commits []SecretCommit `json:"commits"`
	// Truncated is waar als er meer commits zijn dan hier staan.
	Truncated bool `json:"truncated"`
}

// SecretService scant de gestagede wijzigingen op geheimen.
type SecretService struct {
	workspace *Workspace
	store     SecretStore

	mu sync.Mutex
}

// NewSecretService maakt een SecretService.
func NewSecretService(workspace *Workspace, store SecretStore) *SecretService {
	return &SecretService{workspace: workspace, store: store}
}

// Scan zoekt geheimen in de gestagede diff van root, zonder de regels die de gebruiker afzette.
func (s *SecretService) Scan(ctx context.Context, root string) (SecretScan, error) {
	main, matches, err := s.matches(ctx, root)
	if err != nil {
		return SecretScan{}, err
	}

	dismissed, err := s.store.SecretDismissals(main)
	if err != nil {
		return SecretScan{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return presentSecrets(matches, dismissed), nil
}

// presentSecrets maakt van de vondsten wat de frontend krijgt: zonder de waarde en zonder de regels die de
// gebruiker afzette, met de zekere vondsten eerst.
func presentSecrets(matches []secretscan.Match, dismissed []string) SecretScan {
	result := SecretScan{Findings: []SecretFinding{}}
	for _, m := range matches {
		if slices.Contains(dismissed, m.Key) {
			result.Dismissed++

			continue
		}
		result.Findings = append(result.Findings, SecretFinding{
			Path: m.Path, Line: m.Line, Kind: m.Kind, Masked: m.Masked, Low: m.Confidence == secretscan.ConfidenceLow,
			Key: m.Key, Searchable: m.Value != "", Commit: m.Commit,
		})
	}

	slices.SortStableFunc(result.Findings, func(a, b SecretFinding) int {
		switch {
		case a.Low != b.Low && a.Low:
			return 1
		case a.Low != b.Low:
			return -1
		case a.Path != b.Path:
			return strings.Compare(a.Path, b.Path)
		default:
			return a.Line - b.Line
		}
	})

	return result
}

// ScanBranch zoekt geheimen in wat de branch van de worktree op path sinds de basis (HEAD van root) toevoegde:
// de toegevoegde regels van base...head, en wat alleen onderweg in een commit stond (zie rangeMatches). Het wijzigt niets en houdt geen rekening met wat de gebruiker in
// Changes afzette: dit is een controle van de hele branch, geen werklijst.
func (s *SecretService) ScanBranch(ctx context.Context, root, path string) (SecretScan, error) {
	matches, partial, err := s.branchMatches(ctx, root, path)
	if err != nil {
		return SecretScan{}, err
	}

	result := presentSecrets(matches, nil)
	result.Partial = partial

	return result, nil
}

// ScanPush zoekt geheimen in wat een push van branch publiceert, voor een request naar base: de commits vanaf branch op de remote als
// die daar al is, anders vanaf base op de remote, anders vanaf de lokale base. Zonder de regels die de gebruiker afzette, zoals Scan: een
// valse melding zet de gebruiker in de app af. Het wijzigt niets. Een functie en geen methode: alleen het MCP-endpoint gebruikt het, dus
// het hoort geen binding van de frontend te worden.
func ScanPush(ctx context.Context, s *SecretService, root, branch, base string) (SecretScan, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return SecretScan{}, err
	}

	runner := s.workspace.git
	head, err := runner.ResolveCommit(ctx, root, "refs/heads/"+branch)
	if err != nil {
		return SecretScan{}, &Error{Code: CodeNotFound, Detail: branch}
	}
	remote, err := runner.RemoteName(ctx, root)
	if err != nil {
		return SecretScan{}, toError(err)
	}

	from := ""
	for _, candidate := range []string{"refs/remotes/" + remote + "/" + branch, "refs/remotes/" + remote + "/" + base, "refs/heads/" + base} {
		if remote == "" && strings.HasPrefix(candidate, "refs/remotes/") {
			continue
		}
		if hash, err := runner.ResolveCommit(ctx, root, candidate); err == nil {
			from = hash

			break
		}
	}
	if from == "" {
		return SecretScan{}, &Error{Code: CodeNotFound, Detail: base}
	}

	matches, partial, err := rangeMatches(ctx, runner, root, from, head, maxSecretCommits)
	if err != nil {
		return SecretScan{}, err
	}
	dismissed, err := s.store.SecretDismissals(main)
	if err != nil {
		return SecretScan{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	result := presentSecrets(matches, dismissed)
	result.Partial = partial

	return result, nil
}

// FindBranchInHistory is FindInHistory voor een vondst van ScanBranch: de commits (over alle branches, remotes en
// tags) waarin de waarde voorkwam of verdween. Voor een geheim dat in de branch zelf staat, zijn dat meestal de
// commits van de branch; staat het ook in de historie van main of een remote, dan is het al gelekt.
func (s *SecretService) FindBranchInHistory(ctx context.Context, root, path, key string) (SecretHistory, error) {
	matches, _, err := s.branchMatches(ctx, root, path)
	if err != nil {
		return SecretHistory{}, err
	}

	return s.historyOf(ctx, root, matches, key)
}

// Dismiss zet de meldingen voor de regels met deze sleutels af, voor deze repository. Het is geen blokkade die
// terugkomt: de regel blijft uit de scan tot RestoreDismissed.
func (s *SecretService) Dismiss(ctx context.Context, root string, keys []string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	current, err := s.store.SecretDismissals(main)
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	for _, key := range keys {
		if key != "" && !slices.Contains(current, key) {
			current = append(current, key)
		}
	}

	if err := s.store.SetSecretDismissals(main, current); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// RestoreDismissed haalt alle afgezette meldingen van deze repository terug.
func (s *SecretService) RestoreDismissed(ctx context.Context, root string) error {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.store.SetSecretDismissals(main, nil); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return nil
}

// FindInHistory zoekt de commits waarin de waarde van de vondst met deze sleutel voorkwam of verdween
// (git log -S, over alle branches, remotes en tags). De waarde blijft in de backend; de frontend krijgt alleen
// de commits. Staat de waarde al in de historie, dan is het geheim gelekt: eerst roteren.
func (s *SecretService) FindInHistory(ctx context.Context, root, key string) (SecretHistory, error) {
	_, matches, err := s.matches(ctx, root)
	if err != nil {
		return SecretHistory{}, err
	}

	return s.historyOf(ctx, root, matches, key)
}

// historyOf zoekt de waarde van de vondst met deze sleutel in de historie.
func (s *SecretService) historyOf(ctx context.Context, root string, matches []secretscan.Match, key string) (SecretHistory, error) {
	var value string
	for _, m := range matches {
		if m.Key == key {
			value = m.Value

			break
		}
	}
	if value == "" {
		return SecretHistory{}, &Error{Code: CodeNotFound, Detail: key}
	}

	// De waarde gaat als argument naar git, maar komt niet in het commandolog en niet in een foutmelding: argument 1
	// (na "log") is het -S-argument.
	out, err := s.workspace.git.Read(git.WithHiddenArgs(ctx, 1), root, "log", "-S"+value, "--no-textconv", "--branches", "--remotes", "--tags",
		"--max-count="+strconv.Itoa(maxSecretHistory+1), "--format=%H%x00%ct%x00%s%x1e")
	if err != nil {
		return SecretHistory{}, toError(err)
	}

	history := SecretHistory{Commits: []SecretCommit{}}
	for _, record := range strings.Split(string(out), "\x1e") {
		fields := strings.SplitN(strings.TrimSpace(record), "\x00", 3)
		if len(fields) != 3 {
			continue
		}
		seconds, _ := strconv.ParseInt(fields[1], 10, 64)
		history.Commits = append(history.Commits, SecretCommit{Hash: fields[0], Subject: fields[2], Date: time.Unix(seconds, 0).UTC()})
	}
	if len(history.Commits) > maxSecretHistory {
		history.Commits = history.Commits[:maxSecretHistory]
		history.Truncated = true
	}

	return history, nil
}

// matches geeft de vondsten in de gestagede diff, met de hoofdwerkmap van de repository voor de instellingen.
func (s *SecretService) matches(ctx context.Context, root string) (string, []secretscan.Match, error) {
	main, err := s.workspace.mainWorktree(ctx, root)
	if err != nil {
		return "", nil, err
	}

	matches, err := s.stagedMatches(ctx, root)
	if err != nil {
		return "", nil, err
	}

	return main, matches, nil
}

// branchMatches geeft de vondsten in de commits van de branch van de worktree op path, tegenover HEAD van root.
func (s *SecretService) branchMatches(ctx context.Context, root, path string) ([]secretscan.Match, bool, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, false, err
	}
	worktrees, err := s.workspace.git.Worktrees(ctx, root)
	if err != nil {
		return nil, false, toError(err)
	}

	var head string
	for _, wt := range worktrees {
		if samePath(wt.Path, path) && !wt.Prunable {
			head = wt.Head
		}
	}
	base, err := s.workspace.git.Head(ctx, root)
	if err != nil {
		return nil, false, toError(err)
	}
	if head == "" || base.Commit == "" {
		return nil, false, &Error{Code: CodeNotFound, Detail: path}
	}

	return rangeMatches(ctx, s.workspace.git, root, base.Commit, head, maxSecretCommits)
}
