// Package rebaseedit laat de app de editor zijn van een interactieve rebase.
//
// `git rebase -i` vraagt twee keer om een editor: GIT_SEQUENCE_EDITOR voor de todo-lijst, en
// GIT_EDITOR voor een commitbericht (bij reword, en aan het eind van een groep met squash). Beide
// zijn de app-binary zelf, net als bij askpass: Env zet de variabelen zo dat git hem aanroept met
// een vast eerste argument (SequenceEditorArg of EditorArg), en main start dan Run in plaats van
// de app.
//
// Er gaat geen invoer van de gebruiker door een shell: git start de editor via `sh -c`, maar de
// opdracht is alleen het pad naar de binary en het vaste argument. De todo-lijst en de berichten
// staan in bestanden.
//
//   - De sequence editor krijgt het plan uit het bestand in PlanEnv, controleert dat git dezelfde
//     commits wil herschrijven, schrijft de todo-lijst en zet de berichten in MessagesFile in de
//     map van de rebase (DirEnv). git ruimt die map zelf op als de rebase af is of afgebroken wordt.
//   - De editor kijkt in `done` in die map welke stap git nu uitvoert, en schrijft het bericht dat
//     bij die commit hoort. Heeft die commit geen nieuw bericht (een pick die na een conflict
//     verder gaat), dan blijft het bestand zoals git het voorstelde.
package rebaseedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// De vaste eerste argumenten waaraan de binary herkent dat git hem als editor start.
const (
	SequenceEditorArg = "--git-client-mx-sequence-editor"
	EditorArg         = "--git-client-mx-editor"
)

// Omgevingsvariabelen voor de editor.
const (
	// PlanEnv is het bestand met het plan; alleen bij het starten van de rebase.
	PlanEnv = "GIT_CLIENT_MX_REBASE_PLAN"
	// DirEnv is de map van de rebase: <git-dir>/rebase-merge.
	DirEnv = "GIT_CLIENT_MX_REBASE_DIR"
)

// MessagesFile is het bestand in de map van de rebase met de nieuwe berichten. Zolang het er is,
// is de rebase door de app gestart, en hoort `rebase --continue` de app als editor te krijgen.
const MessagesFile = "git-client-mx-messages.json"

// commitMessageFile is het bestand waarin git een commitbericht laat bewerken. Een ander bestand
// (zoals de todo-lijst bij `rebase --edit-todo`) laat de editor ongemoeid.
const commitMessageFile = "COMMIT_EDITMSG"

// Action is wat een stap in de todo-lijst met een commit doet.
type Action string

// De stappen die de app aanbiedt.
const (
	Pick   Action = "pick"
	Reword Action = "reword"
	Edit   Action = "edit"
	Squash Action = "squash"
	Fixup  Action = "fixup"
	Drop   Action = "drop"
)

// Valid zegt of a een stap is die de app aanbiedt.
func (a Action) Valid() bool {
	switch a {
	case Pick, Reword, Edit, Squash, Fixup, Drop:
		return true
	default:
		return false
	}
}

// Step is één regel van de todo-lijst.
type Step struct {
	Action Action `json:"action"`
	// Commit is de volledige hash.
	Commit string `json:"commit"`
	// Message is het bericht dat git bij deze stap in de editor krijgt: bij reword het nieuwe
	// bericht, bij de laatste stap van een groep met squash dat van de samengevoegde commit.
	Message string `json:"message,omitempty"`
	// Branches zijn andere branches die met deze commit meegaan (update-ref).
	Branches []string `json:"branches,omitempty"`
}

// Plan is wat de app git laat doen.
type Plan struct {
	// Steps zijn de stappen op volgorde: de oudste commit bovenaan, zoals in git.
	Steps []Step `json:"steps"`
	// CommentChar is het teken waarmee git commentaarregels herkent (core.commentChar). De
	// aanroeper kiest er een waarmee geen regel van een bericht begint; zie CommentChar.
	CommentChar string `json:"commentChar"`
}

// Todo is de todo-lijst voor git.
func (p Plan) Todo() string {
	var b strings.Builder
	var branches []string
	for i, step := range p.Steps {
		b.WriteString(string(step.Action) + " " + step.Commit + "\n")

		// Een branch komt pas na de hele groep: tussen een pick en zijn squash zou hij naar de
		// versie zonder die squash wijzen.
		branches = append(branches, step.Branches...)
		if i+1 < len(p.Steps) && joins(p.Steps[i+1].Action) {
			continue
		}
		for _, name := range branches {
			b.WriteString("update-ref refs/heads/" + name + "\n")
		}
		branches = nil
	}

	return b.String()
}

// joins zegt of een stap bij de commit ervoor hoort: hij maakt zelf geen nieuwe.
func joins(action Action) bool {
	return action == Squash || action == Fixup || action == Drop
}

// messages is wat de editor later nodig heeft.
type messages struct {
	CommentChar string            `json:"commentChar"`
	Messages    map[string]string `json:"messages"`
}

// commentCandidates zijn de tekens die git als commentaarteken toestaat en die geen betekenis
// hebben in een todo-lijst; '#' eerst, zodat het meestal gewoon dat blijft.
const commentCandidates = "#;@!$%^&|:~"

// CommentChar kiest een commentaarteken waarmee geen regel van de berichten begint. git haalt
// regels die met dat teken beginnen uit een bericht dat in de editor stond; een regel als "#12
// opgelost" zou anders verdwijnen. Ok is onwaar als elk teken al gebruikt wordt.
func CommentChar(texts []string) (string, bool) {
	// git kijkt alleen naar het allereerste teken van een regel; spaties ervoor slaat hij niet over.
	used := map[byte]bool{}
	for _, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			if line != "" {
				used[line[0]] = true
			}
		}
	}

	for i := range len(commentCandidates) {
		if !used[commentCandidates[i]] {
			return commentCandidates[i : i+1], true
		}
	}

	return "", false
}

// WritePlan schrijft plan naar path, voor de sequence editor.
func WritePlan(path string, plan Plan) error {
	data, err := json.Marshal(plan)
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o600)
}

// Env geeft de variabelen voor het starten van de rebase: git vraagt executable om de todo-lijst
// en de berichten. planPath is het bestand van WritePlan, rebaseDir de map <git-dir>/rebase-merge.
func Env(executable, planPath, rebaseDir string) []string {
	return []string{
		"GIT_SEQUENCE_EDITOR=" + command(executable, SequenceEditorArg),
		"GIT_EDITOR=" + command(executable, EditorArg),
		PlanEnv + "=" + planPath,
		DirEnv + "=" + rebaseDir,
	}
}

// ContinueEnv geeft de variabelen voor `rebase --continue` en `--skip` van een rebase die de app
// startte: git vraagt executable om de berichten die nog komen.
func ContinueEnv(executable, rebaseDir string) []string {
	return []string{
		"GIT_EDITOR=" + command(executable, EditorArg),
		DirEnv + "=" + rebaseDir,
	}
}

// Started zegt of de rebase in rebaseDir door de app gestart is, met het commentaarteken dat
// daarbij hoort.
func Started(rebaseDir string) (commentChar string, ok bool) {
	stored, err := readMessages(rebaseDir)
	if err != nil {
		return "", false
	}

	return stored.CommentChar, true
}

// command is de opdracht voor git: git voert hem uit met `sh -c`, met het bestand als laatste
// argument. Alleen het pad naar de binary staat erin, tussen enkele aanhalingstekens.
func command(executable, arg string) string {
	if runtime.GOOS == "windows" {
		// De sh van Git for Windows kan beide aan; met / hoeft er niets ge-escaped te worden.
		executable = filepath.ToSlash(executable)
	}

	return "'" + strings.ReplaceAll(executable, "'", `'\''`) + "' " + arg
}

// HelperMode zegt of dit proces door git als editor gestart is (args zonder de programmanaam).
func HelperMode(args []string) bool {
	return len(args) == 2 && (args[0] == SequenceEditorArg || args[0] == EditorArg) && os.Getenv(DirEnv) != ""
}

// Run doet het werk van de editor en geeft de exitcode: 0 als het gelukt is, anders 1; git
// breekt de rebase dan af (sequence editor) of stopt bij deze commit (editor).
func Run(args []string, stderr io.Writer) int {
	var err error
	switch args[0] {
	case SequenceEditorArg:
		err = writeTodo(os.Getenv(PlanEnv), os.Getenv(DirEnv), args[1])
	case EditorArg:
		err = writeMessage(os.Getenv(DirEnv), args[1])
	default:
		err = errors.New("unknown mode")
	}

	if err != nil {
		fmt.Fprintln(stderr, "git-client-mx rebase editor:", err) //nolint:errcheck // Naar stderr; mislukt dat, dan is er niemand om het te vertellen.

		return 1
	}

	return 0
}

// writeTodo vervangt de todo-lijst in todoPath door die van het plan, als git dezelfde commits
// voorstelt als de app verwacht: is de branch intussen verschoven, dan weigert hij.
func writeTodo(planPath, rebaseDir, todoPath string) error {
	if planPath == "" {
		return errors.New("no plan")
	}
	if !sameFile(filepath.Dir(todoPath), rebaseDir) {
		return errors.New("todo list outside the rebase directory")
	}

	data, err := os.ReadFile(planPath)
	if err != nil {
		return err
	}
	var plan Plan
	if err := json.Unmarshal(data, &plan); err != nil {
		return err
	}

	proposed, err := os.ReadFile(todoPath)
	if err != nil {
		return err
	}
	if err := sameCommits(todoCommits(string(proposed), plan.CommentChar), plan.Steps); err != nil {
		return err
	}

	stored := messages{CommentChar: plan.CommentChar, Messages: map[string]string{}}
	for _, step := range plan.Steps {
		if step.Message != "" {
			stored.Messages[step.Commit] = step.Message
		}
	}
	data, err = json.Marshal(stored)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(rebaseDir, MessagesFile), data, 0o600); err != nil {
		return err
	}

	return os.WriteFile(todoPath, []byte(plan.Todo()), 0o600)
}

// todoCommits geeft de (verkorte) hashes uit een todo-lijst van git, zonder commentaar.
func todoCommits(todo, commentChar string) []string {
	if commentChar == "" {
		commentChar = "#"
	}

	var commits []string
	for _, line := range strings.Split(strings.ReplaceAll(todo, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, commentChar) {
			continue
		}
		if hash := lineCommit(line); hash != "" {
			commits = append(commits, hash)
		}
	}

	return commits
}

// lineCommit is de commit op een regel als "pick 1a2b3c4 onderwerp" of "fixup -C 1a2b3c4": het
// eerste woord na het commando dat geen optie is. Leeg als de regel geen commit noemt.
func lineCommit(line string) string {
	fields := strings.Fields(line)
	for _, field := range fields[min(1, len(fields)):] {
		if strings.HasPrefix(field, "-") {
			continue
		}
		if isHex(field) {
			return field
		}

		return ""
	}

	return ""
}

// sameCommits controleert dat de voorgestelde commits precies die van de stappen zijn: elke
// verkorte hash past bij één stap, en geen stap blijft over.
func sameCommits(proposed []string, steps []Step) error {
	if len(proposed) != len(steps) {
		return fmt.Errorf("git proposes %d commits, the plan has %d", len(proposed), len(steps))
	}

	matched := make([]bool, len(steps))
	for _, short := range proposed {
		i := slices.IndexFunc(steps, func(step Step) bool { return strings.HasPrefix(step.Commit, short) })
		if i < 0 || matched[i] {
			return fmt.Errorf("commit %s is not in the plan", short)
		}
		matched[i] = true
	}

	return nil
}

// writeMessage schrijft het nieuwe bericht voor de stap die git nu uitvoert naar path. Zonder
// nieuw bericht (of zonder berichten van de app) blijft path zoals het is.
func writeMessage(rebaseDir, path string) error {
	if filepath.Base(path) != commitMessageFile {
		return nil
	}

	stored, err := readMessages(rebaseDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	done, err := os.ReadFile(filepath.Join(rebaseDir, "done"))
	if err != nil {
		return err
	}
	current := lastCommit(string(done), stored.CommentChar)
	if current == "" {
		return nil
	}

	for commit, message := range stored.Messages {
		if strings.HasPrefix(commit, current) || strings.HasPrefix(current, commit) {
			return os.WriteFile(path, []byte(message+"\n"), 0o600)
		}
	}

	return nil
}

// lastCommit is de commit van de laatste stap in `done`: de stap die git nu uitvoert.
func lastCommit(done, commentChar string) string {
	commits := todoCommits(done, commentChar)
	if len(commits) == 0 {
		return ""
	}

	return commits[len(commits)-1]
}

func readMessages(rebaseDir string) (messages, error) {
	data, err := os.ReadFile(filepath.Join(rebaseDir, MessagesFile))
	if err != nil {
		return messages{}, err
	}

	var stored messages
	if err := json.Unmarshal(data, &stored); err != nil {
		return messages{}, err
	}

	return stored, nil
}

// sameFile zegt of a en b dezelfde map zijn, ook als de een het pad met / en de ander met \ of
// een ander hoofdlettergebruik schrijft (Windows).
func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)

	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

func isHex(s string) bool {
	return len(s) >= 4 && strings.Trim(s, "0123456789abcdef") == ""
}
