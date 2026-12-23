// Package settings bewaart wat de app tussen sessies onthoudt, zoals de recente repositories,
// als JSON in de configuratiemap van de gebruiker.
package settings

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
)

// SecretDismissals zijn de sleutels van de regels waarvoor de geheimenscan van de repository met hoofdwerkmap
// repository niet meer waarschuwt (roadmap 73).
func (s *Store) SecretDismissals(repository string) ([]string, error) {
	return read(s, func(d data) []string { return d.SecretDismissals[repositoryKey(repository)] })
}

// SetSecretDismissals bewaart de sleutels voor de repository; een lege lijst haalt ze weg.
func (s *Store) SetSecretDismissals(repository string, keys []string) error {
	return s.update(func(d *data) { setEntry(&d.SecretDismissals, repositoryKey(repository), keys, len(keys) == 0) })
}

// ConfirmBeforeSending zegt of de app, voordat er iets naar Claude gaat, eerst de tekst laat zien en om
// bevestiging vraagt (roadmap 72), voor de repository met hoofdwerkmap repository. Standaard uit: de preview
// is er dan op verzoek. Het staat in de instellingen van de app en niet in de repository.
func (s *Store) ConfirmBeforeSending(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.ConfirmSend[repositoryKey(repository)] })
}

// SetConfirmBeforeSending bewaart de keuze voor de repository; uit haalt hem weg.
func (s *Store) SetConfirmBeforeSending(repository string, confirm bool) error {
	return s.update(func(d *data) { setEntry(&d.ConfirmSend, repositoryKey(repository), true, !confirm) })
}

// CopyTranscripts zegt of de app stukken uit de transcripten van Claude Code bij commits bewaart (roadmap 106).
// Standaard uit.
func (s *Store) CopyTranscripts() (bool, error) {
	return read(s, func(d data) bool { return d.CopyTranscripts })
}

// SetCopyTranscripts bewaart die keuze.
func (s *Store) SetCopyTranscripts(on bool) error {
	return s.update(func(d *data) { d.CopyTranscripts = on })
}

// MaxRecent is hoeveel recente repositories we onthouden.
const MaxRecent = 12

// Recent is een repository die eerder geopend is.
type Recent struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	OpenedAt time.Time `json:"openedAt"`
}

type data struct {
	Recent    []Recent  `json:"recent"`
	MCP       MCP       `json:"mcp"`
	Assistant Assistant `json:"assistant"`
	Updates   Updates   `json:"updates"`
	Snapshots Snapshots `json:"snapshots"`
	// Window is de stand van het hoofdvenster (zie window.go).
	Window WindowState `json:"window,omitzero"`
	// CopyTranscripts: de gebruiker zette het kopiëren van transcripten van Claude Code aan.
	CopyTranscripts bool `json:"copyTranscripts,omitempty"`
	// AgentParents is per repository (zie repositoryKey) van elke agent-branch die op een andere agent-branch
	// begon, die andere: de keten van een agent die voortbouwt op het werk van een ander.
	AgentParents map[string]map[string]string `json:"agentParents,omitempty"`
	// TaskQueue is per repository (zie repositoryKey) de rij opdrachten die klaarstaan voor agents.
	TaskQueue map[string][]QueuedTask `json:"taskQueue,omitempty"`
	// MutedNotices zijn de soorten melding die uit staan (zie services.AttentionKind); standaard staan ze aan.
	MutedNotices []string `json:"mutedNotices,omitempty"`
	// AgentGroups is per repository (zie repositoryKey) de groepen pogingen van Best-of-N.
	AgentGroups map[string][]AgentGroup `json:"agentGroups,omitempty"`
	// TestCommands is per repository (het pad van de hoofdwerkmap, zie repositoryKey) het
	// testcommando van de merge-wachtrij.
	TestCommands map[string]string `json:"testCommands,omitempty"`
	// WorktreeSetups is per repository (zie repositoryKey) hoe een agent-worktree klaargezet en
	// geprobeerd wordt.
	WorktreeSetups map[string]WorktreeSetup `json:"worktreeSetups,omitempty"`
	// TestEnvironments is per repository (zie repositoryKey) waar dat testcommando draait; ontbreekt
	// de repository, dan in de shell van de app.
	TestEnvironments map[string]TestEnvironment `json:"testEnvironments,omitempty"`
	// BuildCommands is per repository (zie repositoryKey) het snelle controlecommando voor de
	// semantische controle van paren agent-branches (81): alleen compileren, type-check of linter.
	BuildCommands map[string]string `json:"buildCommands,omitempty"`
	// BuildWithTests is per repository (zie repositoryKey) of de semantische controle na het
	// controlecommando ook het testcommando van de merge-wachtrij draait.
	BuildWithTests map[string]bool `json:"buildWithTests,omitempty"`
	// AutoFeedback is per repository (zie repositoryKey) hoe vaak de merge-wachtrij een agent zijn
	// fout vanzelf doorgeeft; ontbreekt de repository, dan is het uit.
	AutoFeedback map[string]int `json:"autoFeedback,omitempty"`
	// SkipRetest is per repository (zie repositoryKey) of een klaar item in de merge-wachtrij na Land
	// niet opnieuw getest wordt als zijn merge schoon past en zijn bestanden niet overlappen.
	SkipRetest map[string]bool `json:"skipRetest,omitempty"`
	// Schedule zijn de limieten van de scheduler (111); een nulwaarde betekent de standaard.
	Schedule ScheduleLimits `json:"schedule,omitzero"`
	// ScheduleLog is wat de scheduler deed (111), zodat het overzicht en de ochtendsamenvatting een herstart overleven.
	ScheduleLog ScheduleLog `json:"scheduleLog,omitzero"`
	// TestRounds is per repository (zie repositoryKey) of en hoe vaak de scheduler het testcommando op main draait (114).
	TestRounds map[string]TestRound `json:"testRounds,omitempty"`
	// NightOnlyTests is per repository (zie repositoryKey) of de merge-wachtrij alleen in het nachtvenster test (113).
	NightOnlyTests map[string]bool `json:"nightOnlyTests,omitempty"`
	// SpeculativeDepth is per repository (zie repositoryKey) hoeveel items van de merge-wachtrij tegelijk testen, elk op de proef-merge
	// van het vorige (de merge-trein, brainstorm 91). Alleen repositories met meer dan 1 staan erin: standaard is het 1, uit.
	SpeculativeDepth map[string]int `json:"speculativeDepth,omitempty"`
	// SecretSmellOff is per repository (zie repositoryKey) of de merge-wachtrij de smell "possible secret"
	// niet meldt. Alleen de repositories die hem uitzetten staan erin: standaard staat hij aan.
	SecretSmellOff map[string]bool `json:"secretSmellOff,omitempty"`
	// NotesToAgents is per repository (zie repositoryKey) of een nieuwe agent de onderwerpen van het gedeelde
	// notitieblok in zijn eerste prompt krijgt. Alleen de repositories die het aanzetten staan erin: standaard uit.
	NotesToAgents map[string]bool `json:"notesToAgents,omitempty"`
	// QuickRound is per repository (zie repositoryKey) of de merge-wachtrij eerst de Go-tests draait die bij de wijziging horen, vóór het
	// volledige testcommando. Alleen de repositories die het aanzetten staan erin: standaard uit.
	QuickRound map[string]bool `json:"quickRound,omitempty"`
	// RoundTests is per repository (zie repositoryKey) of de app na elke beurt van een agent in een terminal de tests draait (115).
	// Alleen de repositories die het aanzetten staan erin: standaard uit.
	RoundTests map[string]bool `json:"roundTests,omitempty"`
	// RoundCommands is per repository (zie repositoryKey) het eigen testcommando voor die rondes, met waar het draait. Ontbreekt de
	// repository, dan draait een ronde de geraakte tests of het testcommando van de merge-wachtrij.
	RoundCommands map[string]RoundCommand `json:"roundCommands,omitempty"`
	// CoverageReports is per repository (zie repositoryKey) waar het testcommando van de merge-wachtrij zijn dekkingsrapporten schrijft,
	// vanaf de wortel van de repository.
	CoverageReports map[string][]string `json:"coverageReports,omitempty"`
	// AgentBoundaries zijn per repository (zie repositoryKey) de grenzen voor agents.
	AgentBoundaries map[string][]AgentBoundary `json:"agentBoundaries,omitempty"`
	// Lessons zijn per repository (zie repositoryKey) de gebeurtenissen waarvan een agent kan leren: een
	// afgewezen branch, een herstelronde (zie services.LessonService).
	Lessons map[string][]LessonEvent `json:"lessons,omitempty"`
	// AdoptedRules zijn per repository (zie repositoryKey) de regels die de gebruiker uit de leerlus in CLAUDE.md zette, met het
	// moment en de notitie erachter (zie services.LessonService).
	AdoptedRules map[string][]AdoptedRule `json:"adoptedRules,omitempty"`
	// Routines zijn per repository (zie repositoryKey) de routines voor achtergrond-agents (zie routines.go).
	Routines map[string]RoutineSet `json:"routines,omitempty"`
	// Prompts zijn per repository (zie repositoryKey) de opdrachten van de agent-branches (zie prompts.go).
	Prompts map[string][]PromptRecord `json:"prompts,omitempty"`
	// Forges is per host (met poort als die niet de standaard is) de forge die de app herkende,
	// zoals "gitlab", of "none" (zie internal/forge).
	Forges map[string]string `json:"forges,omitempty"`
	// IssueTrackers is per repository (zie repositoryKey) de trackers buiten de forge waarvan de issues in de app
	// klikbaar zijn, zoals Jira of Linear.
	IssueTrackers map[string][]IssueTracker `json:"issueTrackers,omitempty"`
	// ShareNotes is per repository (zie repositoryKey) of de notes van agents bij een release meegaan.
	ShareNotes map[string]bool `json:"shareNotes,omitempty"`
	// GraphViews is per repository (zie repositoryKey) welke branches de graph van Historie verbergt en vastpint (zie graphview.go).
	GraphViews map[string]GraphView `json:"graphViews,omitempty"`
	// RepositoryGroups zijn de groepen repositories: een naam en een lijst mappen (zie groups.go).
	RepositoryGroups []RepositoryGroup `json:"repositoryGroups,omitempty"`
	// ConfirmSend is per repository (zie repositoryKey) of de app eerst laat zien en bevestigen wat er naar Claude gaat.
	ConfirmSend map[string]bool `json:"confirmSend,omitempty"`
	// SecretDismissals is per repository (zie repositoryKey) de sleutels van regels waarvan de gebruiker zei dat het geen
	// geheim is (zie secretscan.Finding.Key). Er staat geen geheim in.
	SecretDismissals map[string][]string `json:"secretDismissals,omitempty"`
	// OriginRequest is per repository (zie repositoryKey) of de herkomst van een commit uit een agent-worktree ook de
	// opdracht aan de agent bewaart (zie services.Origin).
	OriginRequest map[string]bool `json:"originRequest,omitempty"`
	// ConfigTrust is per repository (zie repositoryKey) de vingerafdruk van de risicovolle instellingen in de eigen
	// config die de gebruiker vertrouwt (zie git.RiskyConfigFingerprint). Verandert die set, dan klopt de afdruk niet meer.
	ConfigTrust map[string]string `json:"configTrust,omitempty"`
}

// IssueTracker is een tracker buiten de forge: een issue met sleutel Prefix-nummer (PROJ-45) is een link naar URL, waarin
// {id} de hele sleutel wordt.
type IssueTracker struct {
	Prefix string `json:"prefix"`
	URL    string `json:"url"`
	// Kind is de optionele API-koppeling: "jira-cloud", "jira-dc" of "linear"; leeg voor alleen een link. De sleutel
	// staat in de kluis, nooit hier.
	Kind string `json:"kind,omitempty"`
	// Base is het adres van Jira (https://acme.atlassian.net); leeg voor Linear.
	Base string `json:"base,omitempty"`
	// Email hoort bij het API-token van Jira Cloud.
	Email string `json:"email,omitempty"`
	// AllowPrivate: de gebruiker bevestigde dat deze tracker op een privé-adres staat en de app er mag vragen.
	AllowPrivate bool `json:"allowPrivate,omitempty"`
}

// IssueTrackers zijn de trackers van de repository met hoofdwerkmap repository, in de volgorde van de gebruiker.
func (s *Store) IssueTrackers(repository string) ([]IssueTracker, error) {
	return read(s, func(d data) []IssueTracker { return d.IssueTrackers[repositoryKey(repository)] })
}

// SetIssueTrackers bewaart de trackers van de repository; een lege lijst haalt ze weg.
func (s *Store) SetIssueTrackers(repository string, trackers []IssueTracker) error {
	return s.update(func(d *data) { setEntry(&d.IssueTrackers, repositoryKey(repository), trackers, len(trackers) == 0) })
}

// AgentBoundary is een grens voor agents: een patroon zoals in .gitignore (database/migrations/**,
// composer.lock; zie package pathglob) voor bestanden waar een agent niet zonder akkoord van de
// gebruiker aan komt, en waarom.
type AgentBoundary struct {
	Pattern string `json:"pattern"`
	Reason  string `json:"reason"`
}

// AgentBoundaries zijn de grenzen voor agents van de repository met hoofdwerkmap repository, in
// de volgorde van de gebruiker; leeg als er geen zijn.
//
// Ze staan in de instellingen van de app en niet in de repository, net als het testcommando. Een
// agent werkt in een eigen branch: stond er een bestand met grenzen in de repository, dan kon hij
// het daar zelf versoepelen, en gold zijn versie in zijn worktree, en na een merge overal. Wat
// hier staat, kan alleen de gebruiker veranderen.
func (s *Store) AgentBoundaries(repository string) ([]AgentBoundary, error) {
	return read(s, func(d data) []AgentBoundary { return d.AgentBoundaries[repositoryKey(repository)] })
}

// SetAgentBoundaries bewaart de grenzen voor agents van de repository; een lege lijst haalt ze weg.
func (s *Store) SetAgentBoundaries(repository string, boundaries []AgentBoundary) error {
	return s.update(func(d *data) {
		setEntry(&d.AgentBoundaries, repositoryKey(repository), boundaries, len(boundaries) == 0)
	})
}

// LessonEvent is een gebeurtenis die zegt "dit ging niet goed": een afgewezen branch uit de
// merge-wachtrij, of een herstelronde die de gebruiker toelichtte. De store bewaart ze lokaal, per
// repository; de app stuurt ze nooit zonder opdracht van de gebruiker ergens heen.
type LessonEvent struct {
	ID string `json:"id"`
	// Kind is "rejected" of "repair".
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
	// Branch is de branch van de agent; Note de tekst van de gebruiker (mag leeg zijn).
	Branch string `json:"branch"`
	Note   string `json:"note"`
	// Files zijn de bestanden die de branch veranderde, Smells de soorten smell (zie
	// services.SmellKind) die de wachtrij erin vond.
	Files  []string `json:"files"`
	Smells []string `json:"smells"`
	// Found zijn de eerste plekken van die smells: wat er stond. Leeg bij gebeurtenissen van vóór dit veld.
	Found []LessonFinding `json:"found,omitempty"`
}

// LessonFinding is één plek waar de wachtrij een smell zag. Text is de regel, of bij een smell zonder regel wat er gevonden werd;
// een geheim staat er alleen gemaskeerd in.
type LessonFinding struct {
	Kind string `json:"kind"`
	File string `json:"file"`
	Line int    `json:"line,omitempty"`
	Text string `json:"text,omitempty"`
}

// AdoptedRule is een regel die de gebruiker uit een voorstel van de leerlus in CLAUDE.md zette. At is het moment van toevoegen;
// Patterns zijn de sleutels ("smell:<soort>" of "file:<pad>", zie services.LessonCandidate) die de bronnen van de regel gemeen
// hadden. Ze worden bij het toevoegen vastgelegd: de bronnen zelf kunnen later wegvallen (Remove, of de grens van het aantal).
type AdoptedRule struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	Rule string    `json:"rule"`
	// Note is de tekst van de notitie waaruit de regel kwam; leeg als er geen was.
	Note string `json:"note,omitempty"`
	// Event is het ID van die notitie (LessonEvent.ID); leeg als er geen was, en bij regels van vóór dit veld.
	Event string `json:"event,omitempty"`
}

// AdoptedRules zijn de regels van de repository met hoofdwerkmap repository die uit de leerlus kwamen, de oudste eerst.
func (s *Store) AdoptedRules(repository string) ([]AdoptedRule, error) {
	return read(s, func(d data) []AdoptedRule { return d.AdoptedRules[repositoryKey(repository)] })
}

// SetAdoptedRules bewaart de regels van de repository; een lege lijst haalt ze weg.
func (s *Store) SetAdoptedRules(repository string, rules []AdoptedRule) error {
	return s.update(func(d *data) { setEntry(&d.AdoptedRules, repositoryKey(repository), rules, len(rules) == 0) })
}

// LessonEvents zijn de gebeurtenissen van de repository met hoofdwerkmap repository, de oudste eerst.
func (s *Store) LessonEvents(repository string) ([]LessonEvent, error) {
	return read(s, func(d data) []LessonEvent { return d.Lessons[repositoryKey(repository)] })
}

// SetLessonEvents bewaart de gebeurtenissen van de repository; een lege lijst haalt ze weg.
func (s *Store) SetLessonEvents(repository string, events []LessonEvent) error {
	return s.update(func(d *data) { setEntry(&d.Lessons, repositoryKey(repository), events, len(events) == 0) })
}

// ForgeKind geeft de forge die voor host onthouden is; leeg als er niets is.
func (s *Store) ForgeKind(host string) (string, error) {
	return read(s, func(d data) string { return d.Forges[strings.ToLower(host)] })
}

// SetForgeKind onthoudt de forge van host; leeg haalt hem weg.
func (s *Store) SetForgeKind(host, kind string) error {
	return s.update(func(d *data) { setEntry(&d.Forges, strings.ToLower(host), kind, kind == "") })
}

// WorktreeSetup is hoe een worktree van een repository klaargezet en geprobeerd wordt.
type WorktreeSetup struct {
	// Files zijn paden in de hoofdwerkmap die een nieuwe worktree meekrijgt, zoals .env.
	Files []string `json:"files"`
	// Command zet de worktree klaar (zoals npm ci), Run start hem; {port} wordt de poort van de
	// worktree en {project} zijn eigen projectnaam.
	Command string `json:"command"`
	Run     string `json:"run"`
	URL     string `json:"url"`
	// Window: de app is een desktopvenster (Electron, Wails). Voor het schermbewijs is {port} in Run dan
	// de DevTools-poort die de app openzet, en is URL niet nodig.
	Window bool `json:"window,omitempty"`
	// Wait is hoeveel seconden het schermbewijs na het eerste teken van leven wacht, zodat de app zijn
	// gegevens kan laden; 0 is de standaard.
	Wait int `json:"wait,omitempty"`
	// Routes zijn de pagina's van het schermbewijs, elk met stappen vooraf. De waarden van die stappen
	// (testgegevens) staan hier onversleuteld: ze komen alleen van wat de gebruiker intypte.
	Routes []ShotRoute `json:"routes,omitempty"`
}

// ShotRoute is een pagina van het schermbewijs: een pad als "/login" (leeg is het adres uit de
// instellingen) en wat er voor de foto op gedaan wordt.
type ShotRoute struct {
	Page  string     `json:"page"`
	Steps []ShotStep `json:"steps,omitempty"`
}

// ShotStep is een stap voor de foto: "goto" (Target is een pad), "click", "fill" (Value wordt
// ingetypt) of "wait" (tot het element er is). Target is verder een CSS-selector.
type ShotStep struct {
	Action string `json:"action"`
	Target string `json:"target"`
	Value  string `json:"value,omitempty"`
}

// WorktreeSetup is de instelling voor de repository met hoofdwerkmap repository.
func (s *Store) WorktreeSetup(repository string) (WorktreeSetup, error) {
	return read(s, func(d data) WorktreeSetup { return d.WorktreeSetups[repositoryKey(repository)] })
}

// SetWorktreeSetup bewaart de instelling; helemaal leeg haalt hem weg.
func (s *Store) SetWorktreeSetup(repository string, setup WorktreeSetup) error {
	empty := len(setup.Files) == 0 && setup.Command == "" && setup.Run == "" && setup.URL == "" && !setup.Window && setup.Wait == 0 && len(setup.Routes) == 0

	return s.update(func(d *data) { setEntry(&d.WorktreeSetups, repositoryKey(repository), setup, empty) })
}

// TestCommand is het testcommando van de merge-wachtrij voor de repository met hoofdwerkmap
// repository; leeg als er geen is. Het staat in de instellingen van de app en niet in de
// repository: een repository die je kloont, kan zo niet bepalen wat er op je machine draait.
func (s *Store) TestCommand(repository string) (string, error) {
	return read(s, func(d data) string { return d.TestCommands[repositoryKey(repository)] })
}

// SetTestCommand bewaart het testcommando voor de repository; leeg haalt het weg.
func (s *Store) SetTestCommand(repository, command string) error {
	return s.update(func(d *data) { setEntry(&d.TestCommands, repositoryKey(repository), command, command == "") })
}

// CoverageReports zijn de paden waar het testcommando van de repository met hoofdwerkmap repository
// zijn dekkingsrapporten schrijft. Net als het testcommando staan ze in de app en niet in de repository.
func (s *Store) CoverageReports(repository string) ([]string, error) {
	return read(s, func(d data) []string { return slices.Clone(d.CoverageReports[repositoryKey(repository)]) })
}

// SetCoverageReports bewaart die paden; een lege lijst haalt ze weg.
func (s *Store) SetCoverageReports(repository string, reports []string) error {
	return s.update(func(d *data) { setEntry(&d.CoverageReports, repositoryKey(repository), reports, len(reports) == 0) })
}

// TestEnvironment is waar het testcommando van de merge-wachtrij draait. De nulwaarde is de shell
// van de app: cmd.exe op Windows, sh op Linux en macOS.
type TestEnvironment struct {
	// WSL laat het testcommando in WSL draaien in plaats van in cmd.exe; alleen op Windows.
	WSL bool `json:"wsl"`
	// Distro is de WSL-distributie, zoals "Ubuntu-24.04"; leeg is de standaarddistributie van WSL.
	Distro string `json:"distro"`
	// Declined onthoudt dat de gebruiker het aanbod "Run tests in WSL (faster)" afsloeg, zodat het niet
	// terugkomt. Alleen zonder WSL: wie WSL aanzet, heeft het aanbod aangenomen.
	Declined bool `json:"declined"`
}

// TestEnvironment is waar het testcommando van de repository met hoofdwerkmap repository draait;
// de nulwaarde als er niets is ingesteld.
func (s *Store) TestEnvironment(repository string) (TestEnvironment, error) {
	return read(s, func(d data) TestEnvironment { return d.TestEnvironments[repositoryKey(repository)] })
}

// SetTestEnvironment bewaart waar het testcommando van de repository draait; de nulwaarde haalt
// de instelling weg, behalve dat het aanbod voor WSL is afgeslagen (Declined). Een distributie zonder WSL telt niet: die valt weg.
func (s *Store) SetTestEnvironment(repository string, environment TestEnvironment) error {
	return s.update(func(d *data) {
		setEntry(&d.TestEnvironments, repositoryKey(repository), environment, !environment.WSL && !environment.Declined)
	})
}

// BuildCommand is het snelle controlecommando (bouwen, type-check, linter; geen tests) waarmee de
// app op de achtergrond paren agent-branches controleert, voor de repository met hoofdwerkmap
// repository; leeg als er geen is. Net als het testcommando staat het in de instellingen van de
// app en niet in de repository.
func (s *Store) BuildCommand(repository string) (string, error) {
	return read(s, func(d data) string { return d.BuildCommands[repositoryKey(repository)] })
}

// SetBuildCommand bewaart het controlecommando voor de repository; leeg haalt het weg.
func (s *Store) SetBuildCommand(repository, command string) error {
	return s.update(func(d *data) { setEntry(&d.BuildCommands, repositoryKey(repository), command, command == "") })
}

// BuildWithTests zegt of de semantische controle van de repository met hoofdwerkmap repository na
// het controlecommando ook het testcommando van de merge-wachtrij draait.
func (s *Store) BuildWithTests(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.BuildWithTests[repositoryKey(repository)] })
}

// SetBuildWithTests bewaart BuildWithTests; uit haalt de instelling weg.
func (s *Store) SetBuildWithTests(repository string, enabled bool) error {
	return s.update(func(d *data) { setEntry(&d.BuildWithTests, repositoryKey(repository), true, !enabled) })
}

// AutoFeedbackAttempts is hoe vaak de merge-wachtrij de agent van de repository met hoofdwerkmap
// repository zijn fout vanzelf doorgeeft (roadmap 22); 0 is uit.
func (s *Store) AutoFeedbackAttempts(repository string) (int, error) {
	return read(s, func(d data) int { return d.AutoFeedback[repositoryKey(repository)] })
}

// SetAutoFeedbackAttempts bewaart hoe vaak de wachtrij een fout vanzelf doorgeeft; 0 zet het uit.
func (s *Store) SetAutoFeedbackAttempts(repository string, attempts int) error {
	return s.update(func(d *data) { setEntry(&d.AutoFeedback, repositoryKey(repository), attempts, attempts <= 0) })
}

// SkipRetest is of de merge-wachtrij van de repository met hoofdwerkmap repository na Land een
// klaar item niet opnieuw test als het schoon past en niet overlapt; standaard niet.
func (s *Store) SkipRetest(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.SkipRetest[repositoryKey(repository)] })
}

// ScheduleLimits zijn de instelbare grenzen van de scheduler. Elke nulwaarde is de standaard van de app.
type ScheduleLimits struct {
	// MaxAgents is hoeveel door de scheduler gestarte agents tegelijk draaien.
	MaxAgents int `json:"maxAgents"`
	// DailyCap is hoeveel starts de scheduler per dag doet, alle bronnen samen.
	DailyCap int `json:"dailyCap"`
	// NightStart en NightEnd zijn het begin en eind van het nachtvenster in hele uren (0 tot 23); allebei 0 is de standaard.
	NightStart int `json:"nightStart"`
	NightEnd   int `json:"nightEnd"`
	// NightStarts is hoeveel taken het venster per nacht start.
	NightStarts int `json:"nightStarts"`
	// PublishByItself laat de scheduler ook de publiceerroutine starten, die main en tags naar buiten pusht. Standaard uit.
	PublishByItself bool `json:"publishByItself"`
}

// ScheduleRun is één uitkomst van de scheduler.
type ScheduleRun struct {
	At     time.Time `json:"at"`
	Root   string    `json:"root"`
	Source string    `json:"source"`
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Result string    `json:"result"`
	Detail string    `json:"detail"`
	// Paths en Outcome zijn de worktrees van de gestarte agents en wat er van de run werd; leeg in een log van voor ze.
	Paths   []string `json:"paths,omitempty"`
	Outcome string   `json:"outcome,omitempty"`
}

// ScheduleLog is de geschiedenis van de scheduler en hoe ver de ochtendsamenvatting reikte.
type ScheduleLog struct {
	// Runs zijn de uitkomsten, de oudste eerst.
	Runs []ScheduleRun `json:"runs,omitempty"`
	// SummarizedAt en SummaryDay zijn tot wanneer de laatste samenvatting reikte en op welke dag (YYYY-MM-DD) ze kwam.
	SummarizedAt time.Time `json:"summarizedAt,omitzero"`
	SummaryDay   string    `json:"summaryDay,omitempty"`
}

// ScheduleLog geeft de geschiedenis van de scheduler.
func (s *Store) ScheduleLog() (ScheduleLog, error) {
	return read(s, func(d data) ScheduleLog { return d.ScheduleLog })
}

// SetScheduleLog bewaart de geschiedenis van de scheduler.
func (s *Store) SetScheduleLog(log ScheduleLog) error {
	return s.update(func(d *data) { d.ScheduleLog = log })
}

// ScheduleLimits geeft de limieten van de scheduler; de nulwaarde is de standaard.
func (s *Store) ScheduleLimits() (ScheduleLimits, error) {
	return read(s, func(d data) ScheduleLimits { return d.Schedule })
}

// SetScheduleLimits bewaart de limieten van de scheduler.
func (s *Store) SetScheduleLimits(limits ScheduleLimits) error {
	return s.update(func(d *data) { d.Schedule = limits })
}

// TestRound is de geplande testronde op main van één repository.
type TestRound struct {
	// Mode is "" (uit), "nightly" of "weekly".
	Mode string `json:"mode"`
	// LastNight is de nacht (de datum waarop hij begon, YYYY-MM-DD) waarin de laatste ronde begon; leeg als er nog geen was.
	LastNight string `json:"lastNight"`
	// TriedNight is de nacht waarin een ronde begon maar niets kon draaien (de testserver was uit). LastNight gaat dan terug,
	// zodat een wekelijkse ronde de volgende nacht opnieuw aan de beurt is; deze nacht zelf niet meer.
	TriedNight string `json:"triedNight,omitempty"`
	// Red is waar zolang de laatste ronde rood was en de herstelroutine daarvoor nog niet startte.
	Red bool `json:"red,omitempty"`
}

// TestRound geeft de geplande testronde van de repository met hoofdwerkmap repository; de nulwaarde is uit.
func (s *Store) TestRound(repository string) (TestRound, error) {
	return read(s, func(d data) TestRound { return d.TestRounds[repositoryKey(repository)] })
}

// SetTestRound bewaart de geplande testronde; modus "" haalt hem weg.
func (s *Store) SetTestRound(repository string, round TestRound) error {
	return s.update(func(d *data) { setEntry(&d.TestRounds, repositoryKey(repository), round, round.Mode == "") })
}

// NightOnlyTests is of de merge-wachtrij van de repository met hoofdwerkmap repository alleen in het nachtvenster
// test. Standaard uit.
func (s *Store) NightOnlyTests(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.NightOnlyTests[repositoryKey(repository)] })
}

// SetNightOnlyTests bewaart die keuze; uit haalt hem weg.
func (s *Store) SetNightOnlyTests(repository string, only bool) error {
	return s.update(func(d *data) { setEntry(&d.NightOnlyTests, repositoryKey(repository), true, !only) })
}

// RoundTests is of de app na elke beurt van een agent in een worktree van de repository met hoofdwerkmap repository de
// tests draait. Standaard uit.
func (s *Store) RoundTests(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.RoundTests[repositoryKey(repository)] })
}

// SetRoundTests bewaart die keuze; uit haalt hem weg.
func (s *Store) SetRoundTests(repository string, on bool) error {
	return s.update(func(d *data) { setEntry(&d.RoundTests, repositoryKey(repository), true, !on) })
}

// RoundCommand is het eigen testcommando voor de rondes van agents (115) in een repository, en waar het draait. De nulwaarde
// is geen eigen commando.
type RoundCommand struct {
	Command string `json:"command"`
	// WSL laat het commando in WSL draaien, in de worktree zelf; standaard op deze computer, in de shell van de app. Nooit
	// vanzelf zoals de merge-wachtrij: een ronde deelt node_modules met de agent.
	WSL bool `json:"wsl"`
	// Distro is de WSL-distributie; leeg is de standaarddistributie.
	Distro string `json:"distro"`
}

// RoundCommand is het eigen testcommando voor de rondes in de repository met hoofdwerkmap repository; de nulwaarde als er
// geen is.
func (s *Store) RoundCommand(repository string) (RoundCommand, error) {
	return read(s, func(d data) RoundCommand { return d.RoundCommands[repositoryKey(repository)] })
}

// SetRoundCommand bewaart het eigen testcommando voor de rondes; een leeg commando haalt het weg, met zijn omgeving.
func (s *Store) SetRoundCommand(repository string, command RoundCommand) error {
	return s.update(func(d *data) { setEntry(&d.RoundCommands, repositoryKey(repository), command, command.Command == "") })
}

// SetSkipRetest bewaart die keuze; uit haalt hem weg.
func (s *Store) SetSkipRetest(repository string, skip bool) error {
	return s.update(func(d *data) { setEntry(&d.SkipRetest, repositoryKey(repository), true, !skip) })
}

// SpeculativeDepth is hoeveel items de merge-wachtrij van de repository met hoofdwerkmap repository tegelijk test; standaard 1.
func (s *Store) SpeculativeDepth(repository string) (int, error) {
	depth, err := read(s, func(d data) int { return d.SpeculativeDepth[repositoryKey(repository)] })

	return max(depth, 1), err
}

// SetSpeculativeDepth bewaart de diepte; 1 haalt de instelling weg. Het hoogste getal bepaalt de wachtrij (MaxSpeculativeDepth).
func (s *Store) SetSpeculativeDepth(repository string, depth int) error {
	return s.update(func(d *data) { setEntry(&d.SpeculativeDepth, repositoryKey(repository), depth, depth <= 1) })
}

// SecretSmell is of de merge-wachtrij van de repository met hoofdwerkmap repository de smell "possible
// secret" meldt (nice 73); standaard wel.
func (s *Store) SecretSmell(repository string) (bool, error) {
	off, err := read(s, func(d data) bool { return d.SecretSmellOff[repositoryKey(repository)] })

	return !off, err
}

// SetSecretSmell bewaart die keuze; aan haalt hem weg, want dat is de standaard.
func (s *Store) SetSecretSmell(repository string, on bool) error {
	return s.update(func(d *data) { setEntry(&d.SecretSmellOff, repositoryKey(repository), true, on) })
}

// QuickRound is of de merge-wachtrij van de repository met hoofdwerkmap repository eerst een snelle ronde draait (nice 76); standaard niet.
func (s *Store) QuickRound(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.QuickRound[repositoryKey(repository)] })
}

// SetQuickRound bewaart die keuze; uit haalt hem weg, want dat is de standaard.
func (s *Store) SetQuickRound(repository string, on bool) error {
	return s.update(func(d *data) { setEntry(&d.QuickRound, repositoryKey(repository), true, !on) })
}

// NotesToAgents is of een nieuwe agent in de repository met gemeenschappelijke git-map repository de onderwerpen van het
// gedeelde notitieblok in zijn eerste prompt krijgt (nice 82); standaard niet.
func (s *Store) NotesToAgents(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.NotesToAgents[repositoryKey(repository)] })
}

// SetNotesToAgents bewaart die keuze; uit haalt hem weg, want dat is de standaard.
func (s *Store) SetNotesToAgents(repository string, on bool) error {
	return s.update(func(d *data) { setEntry(&d.NotesToAgents, repositoryKey(repository), true, !on) })
}

// repositoryKey is de sleutel van een repository in de instellingen: het schone pad, op Windows
// in kleine letters, zodat C:\Repo en c:\repo hetzelfde zijn.
func repositoryKey(path string) string {
	key := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}

	return key
}

// Updates is het zoeken naar een nieuwe versie van de app (internal/update). Standaard zoekt
// de app vanzelf; met de hand zoeken kan altijd.
type Updates struct {
	// Manual zet het vanzelf zoeken uit.
	Manual bool `json:"manual"`
}

// Updates geeft de instellingen voor het zoeken naar updates.
func (s *Store) Updates() (Updates, error) {
	return read(s, func(d data) Updates { return d.Updates })
}

// SetUpdatesManual zet het vanzelf zoeken naar updates uit (true) of aan (false).
func (s *Store) SetUpdatesManual(manual bool) error {
	return s.update(func(d *data) { d.Updates.Manual = manual })
}

// De standaardwaarden en grenzen van de snapshots van ongecommit werk.
const (
	DefaultSnapshotMinutes = 10
	DefaultSnapshotDays    = 7
	MaxSnapshotMinutes     = 120
	MaxSnapshotDays        = 90
)

// ErrSnapshotRange betekent dat het interval of de bewaartijd van de snapshots buiten de grenzen valt.
var ErrSnapshotRange = errors.New("the snapshot interval must be 1 to 120 minutes and the retention 1 to 90 days")

// Snapshots is hoe vaak de app een snapshot van ongecommit werk maakt en hoe lang hij hem bewaart.
// Een waarde 0 (nog niet ingesteld) is de standaard.
type Snapshots struct {
	IntervalMinutes int `json:"intervalMinutes"`
	KeepDays        int `json:"keepDays"`
}

func (s Snapshots) withDefaults() Snapshots {
	if s.IntervalMinutes < 1 || s.IntervalMinutes > MaxSnapshotMinutes {
		s.IntervalMinutes = DefaultSnapshotMinutes
	}
	if s.KeepDays < 1 || s.KeepDays > MaxSnapshotDays {
		s.KeepDays = DefaultSnapshotDays
	}

	return s
}

// Snapshots geeft de instellingen van de snapshots, met de standaard voor wat ontbreekt.
func (s *Store) Snapshots() (Snapshots, error) {
	return read(s, func(d data) Snapshots { return d.Snapshots.withDefaults() })
}

// SetSnapshots bewaart het interval (1 tot 120 minuten) en de bewaartijd (1 tot 90 dagen); buiten
// die grenzen is de fout ErrSnapshotRange en verandert er niets.
func (s *Store) SetSnapshots(snapshots Snapshots) error {
	if snapshots.IntervalMinutes < 1 || snapshots.IntervalMinutes > MaxSnapshotMinutes ||
		snapshots.KeepDays < 1 || snapshots.KeepDays > MaxSnapshotDays {
		return ErrSnapshotRange
	}

	return s.update(func(d *data) { d.Snapshots = snapshots })
}

// Assistant is de AI-assistent: het model. De sleutel staat niet hier maar versleuteld in
// assistant-secrets.dat.
type Assistant struct {
	Model string `json:"model"`
	// SmallProvider is wie de kleine dingen doet (roadmap 74): "claude" of "local"; leeg is "claude".
	SmallProvider string `json:"smallProvider,omitempty"`
	// LocalEndpoint en LocalModel horen bij het lokale model (een OpenAI-compatibel eindpunt).
	LocalEndpoint string `json:"localEndpoint,omitempty"`
	LocalModel    string `json:"localModel,omitempty"`
	// LocalRemoteAck is het eindpunt waarvan de gebruiker bevestigde dat het niet op deze computer
	// staat. Het geldt alleen zolang LocalEndpoint er precies mee overeenkomt.
	LocalRemoteAck string `json:"localRemoteAck,omitempty"`
	// SmallFunctions is per kleine functie ("commit_message", "branch_title", "task_label") wie hem doet: "claude" of
	// "local". Een functie die er niet in staat, volgt SmallProvider. De sleutel van het lokale eindpunt staat hier
	// nooit: die zit versleuteld in assistant-secrets.dat.
	SmallFunctions map[string]string `json:"smallFunctions,omitempty"`
	// CloudModels is per aanbieder in de cloud ("mistral", "gemini", "openai") het gekozen model. De sleutels staan hier
	// nooit: die zitten versleuteld in assistant-secrets.dat.
	CloudModels map[string]string `json:"cloudModels,omitempty"`
	// HeavyProvider is wie het zware werk doet (het gesprek, review, conflicten, de geschiedenis, …): leeg of "claude" is
	// Claude met Model, anders een aanbieder in de cloud met HeavyModel. Los van de kleine dingen: zwaar werk vraagt
	// meestal een groter model.
	HeavyProvider string `json:"heavyProvider,omitempty"`
	HeavyModel    string `json:"heavyModel,omitempty"`
	// Actions zijn de groepen acties van de app die de assistent als stap van een plan mag voorstellen (dezelfde groepen als MCPActions,
	// maar los daarvan: die zijn voor externe clients). Nil is de standaard, DefaultAssistantActions.
	Actions *MCPActions `json:"actions,omitempty"`
}

// DefaultAssistantActions zijn de groepen die voor de assistent aan staan zolang de gebruiker niets koos: wat een plan met herstelpunt dekt, en
// fetch, pull en push (die vragen elke keer opnieuw). Forge, issues en bisect staan uit: ze gaan buiten de repository, of draaien code.
func DefaultAssistantActions() MCPActions {
	return MCPActions{
		Stage: true, Commit: true, Branches: true, Sync: true, Stash: true, History: true, Undo: true,
		Snapshots: true, Notes: true, Rebase: true, Merge: true, Agents: true,
	}
}

// AssistantActions geeft de groepen acties die de assistent mag voorstellen.
func (s *Store) AssistantActions() (MCPActions, error) {
	assistant, err := s.Assistant()
	if err != nil {
		return MCPActions{}, err
	}
	if assistant.Actions == nil {
		return DefaultAssistantActions(), nil
	}

	return *assistant.Actions, nil
}

// SetAssistantActions bewaart de groepen acties die de assistent mag voorstellen.
func (s *Store) SetAssistantActions(actions MCPActions) error {
	return s.update(func(d *data) { d.Assistant.Actions = &actions })
}

// Assistant geeft de instellingen van de assistent.
func (s *Store) Assistant() (Assistant, error) {
	return read(s, func(d data) Assistant { return d.Assistant })
}

// SetAssistantModel bewaart het model van de assistent.
func (s *Store) SetAssistantModel(model string) error {
	return s.update(func(d *data) { d.Assistant.Model = model })
}

// SetSmallThings bewaart de provider voor de kleine dingen en het lokale eindpunt (roadmap 74). De
// aanroeper heeft de waarden al gecontroleerd.
func (s *Store) SetSmallThings(provider, endpoint, model, remoteAck string) error {
	return s.update(func(d *data) {
		d.Assistant.SmallProvider = provider
		d.Assistant.LocalEndpoint = endpoint
		d.Assistant.LocalModel = model
		d.Assistant.LocalRemoteAck = remoteAck
	})
}

// SetSmallFunction bewaart wie één kleine functie doet; een lege provider laat de functie de standaard volgen. De
// aanroeper heeft de waarden al gecontroleerd.
func (s *Store) SetSmallFunction(function, provider string) error {
	return s.update(func(d *data) { setEntry(&d.Assistant.SmallFunctions, function, provider, provider == "") })
}

// SetCloudModel bewaart het model van een aanbieder in de cloud; leeg haalt de keuze weg. De aanroeper heeft de waarden al
// gecontroleerd.
func (s *Store) SetCloudModel(provider, model string) error {
	return s.update(func(d *data) { setEntry(&d.Assistant.CloudModels, provider, model, model == "") })
}

// SetHeavy bewaart wie het zware werk doet en, bij een aanbieder in de cloud, met welk model. De aanroeper heeft de waarden
// al gecontroleerd.
func (s *Store) SetHeavy(provider, model string) error {
	return s.update(func(d *data) {
		d.Assistant.HeavyProvider = provider
		d.Assistant.HeavyModel = model
	})
}

// DefaultMCPPort is de poort van het MCP-endpoint zolang de gebruiker geen andere kiest. Naast
// die van docker-client-mx (39217), zodat beide tegelijk aan kunnen.
const DefaultMCPPort = 39218

// MCP is het MCP-endpoint (internal/mcp): aan of uit (standaard uit), de poort op 127.0.0.1, en
// welke acties een client mag vragen. Het token staat niet hier maar versleuteld in
// mcp-secrets.dat.
type MCP struct {
	Enabled bool       `json:"enabled"`
	Port    int        `json:"port"`
	Actions MCPActions `json:"actions"`
	// RepositoriesOff: de gebruiker zette list_repositories uit, de leestool die alle repositories van de gebruiker bij een forge toont, ook
	// de privé. Standaard aan; anders dan de acties vraagt hij niets per aanroep.
	RepositoriesOff bool `json:"repositoriesOff"`
	// AskInClient zijn de namen van clients (zoals ze zichzelf noemen, na mcp.ClientName) die een actie zelf aan de gebruiker voorleggen
	// (elicitation), in plaats van de vraag in de app. Kan een client dat niet, dan vraagt de app het toch.
	AskInClient []string `json:"askInClient"`
	// TrustClient zijn de namen van clients waarvan de eigen toestemmingsvraag (allow of deny in de client) genoeg is: de app vraagt dan
	// niets meer, behalve bij een actie die niet zomaar terug te draaien is (ConfirmRequest.Danger, zoals push). Voor een client die zelf
	// geen vraag van de app kan tonen, zoals Claude Desktop met een lokale server. Een naam staat in AskInClient of hier, niet in allebei.
	TrustClient []string `json:"trustClient"`
}

// MCPActions zijn de groepen acties die een MCP-client mag vragen; standaard geen. Elke actie
// vraagt daarna nog bevestiging in de app.
type MCPActions struct {
	// Stage: hele bestanden stagen en unstagen.
	Stage bool `json:"stage"`
	// Commit: een commit maken van wat gestaged is.
	Commit bool `json:"commit"`
	// Branches: wisselen naar een branch, of er een maken.
	Branches bool `json:"branches"`
	// Sync: fetch, pull en push.
	Sync bool `json:"sync"`
	// Stash: wijzigingen opbergen, terugzetten en een stash weggooien.
	Stash bool `json:"stash"`
	// History: cherry-pick en revert van één commit.
	History bool `json:"history"`
	// Undo: een actie uit de lijst van Ongedaan maken terugdraaien.
	Undo bool `json:"undo"`
	// Snapshots: een snapshot van ongecommit werk terugzetten in de werkmap.
	Snapshots bool `json:"snapshots"`
	// Notes: een notitie schrijven in het notitieblok van de repository (remember).
	Notes bool `json:"notes"`
	// Issues: een issue aanmaken, sluiten of erop reageren op de forge achter de remote (create_issue, close_issue, comment_on_issue), met het token uit de kluis van de app.
	Issues bool `json:"issues"`
	// Rebase: wijzigingen in een eerdere commit opnemen (fixup, absorb) en een agent-branch opnieuw afspelen (chain_rebase). Dit herschrijft
	// commits; wat al op een remote branch staat, blijft voor agents buiten bereik.
	Rebase bool `json:"rebase"`
	// Merge: een branch, remote branch of tag in de huidige branch mergen (merge), na een proefmerge waarvan de uitkomst in de vraag staat.
	Merge bool `json:"merge"`
	// Operation: een lopende merge, rebase, cherry-pick of revert voortzetten, een commit overslaan of afbreken (continue_operation,
	// skip_commit, abort_operation). De bewerking kan ook van de gebruiker zijn.
	Operation bool `json:"operation"`
	// Refs: een tag maken en een lokale branch hernoemen of verwijderen (create_tag, rename_branch, delete_branch). Verwijderen forceert
	// nooit.
	Refs bool `json:"refs"`
	// Forge: een pull of merge request openen en erop reageren (create_pull_request, comment_on_pull_request), met het token uit de kluis van de app.
	// Mergen, goedkeuren, labels en reviewers blijven bij de gebruiker.
	Forge bool `json:"forge"`
	// Bisect: een bisect starten, een commit markeren, de automatische bisect laten lopen en stoppen (bisect_start, bisect_mark, bisect_run, bisect_stop). Een bisect
	// wisselt telkens van commit in de werkmap, en bisect_run draait het testcommando van de repository op de code van oude commits.
	Bisect bool `json:"bisect"`
	// Agents: agents starten en opruimen (start_agent, queue_branch, remove_worktree). Alleen voor de assistent in de app; een MCP-client krijgt ze nooit,
	// ook niet als dit aan staat: een agent die agents start is een vorkbom met een opdrachttekst.
	Agents bool `json:"agents"`
}

// MCP geeft de instellingen van het MCP-endpoint, met de standaardpoort als er nog geen is.
func (s *Store) MCP() (MCP, error) {
	return read(s, func(d data) MCP { return withDefaults(d.MCP) })
}

// UpdateMCP past de instellingen van het MCP-endpoint aan en bewaart ze.
func (s *Store) UpdateMCP(edit func(*MCP)) (MCP, error) {
	var edited MCP
	err := s.update(func(d *data) {
		d.MCP = withDefaults(d.MCP)
		edit(&d.MCP)
		edited = d.MCP
	})
	if err != nil {
		return MCP{}, err
	}

	return edited, nil
}

func withDefaults(m MCP) MCP {
	if m.Port == 0 {
		m.Port = DefaultMCPPort
	}
	if m.AskInClient == nil {
		m.AskInClient = []string{}
	}
	if m.TrustClient == nil {
		m.TrustClient = []string{}
	}

	return m
}

// Store leest en schrijft het instellingenbestand. Een Store is veilig voor gelijktijdig gebruik.
type Store struct {
	mu      sync.Mutex
	path    string
	warning string
	// announced is de laatst gemelde waarschuwing: lukt opzijzetten niet, dan vindt elke lezing hetzelfde kapotte bestand,
	// en dat hoort de gebruiker één keer.
	announced string
	// quarantined hoort dat er een waarschuwing klaarstaat voor Warning; nil voor niemand.
	quarantined func()
}

// NewStore maakt een Store voor het bestand op path. Het bestand hoeft nog niet te bestaan.
func NewStore(path string) *Store {
	return &Store{path: path}
}

// OnQuarantine laat fn horen dat het instellingenbestand kapot was en opzijgezet is: de waarschuwing staat dan klaar voor
// Warning. fn draait terwijl de Store op slot zit en mag de Store dus niet zelf gebruiken.
func (s *Store) OnQuarantine(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.quarantined = fn
}

// Path is het bestand met de instellingen.
func (s *Store) Path() string {
	return s.path
}

// PathEnv overschrijft de plek van het instellingenbestand, zodat tests en E2E-runs een eigen
// recente lijst hebben en die van de gebruiker niet aanraken.
const PathEnv = "GIT_CLIENT_MX_SETTINGS"

// DefaultPath is de plek van het instellingenbestand: PathEnv als die gezet is, en anders in de
// configuratiemap van de gebruiker.
func DefaultPath() (string, error) {
	if path := os.Getenv(PathEnv); path != "" {
		return path, nil
	}

	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "git-client-mx", "settings.json"), nil
}

// Recent geeft de recente repositories, de laatst geopende eerst.
func (s *Store) Recent() ([]Recent, error) {
	return read(s, func(d data) []Recent { return d.Recent })
}

// AddRecent zet path bovenaan de recente repositories.
func (s *Store) AddRecent(path, name string, openedAt time.Time) error {
	return s.update(func(d *data) {
		list := []Recent{{Path: path, Name: name, OpenedAt: openedAt.UTC()}}
		for _, r := range d.Recent {
			if !samePath(r.Path, path) {
				list = append(list, r)
			}
		}
		d.Recent = list[:min(len(list), MaxRecent)]
	})
}

// RemoveRecent haalt path uit de recente repositories.
func (s *Store) RemoveRecent(path string) error {
	return s.update(func(d *data) {
		d.Recent = slices.DeleteFunc(d.Recent, func(r Recent) bool { return samePath(r.Path, path) })
	})
}

// ConfigTrust geeft de vingerafdruk van de risicovolle config die de gebruiker voor de repository met hoofdwerkmap
// repository vertrouwt; leeg als hij niets vertrouwt.
func (s *Store) ConfigTrust(repository string) (string, error) {
	return read(s, func(d data) string { return d.ConfigTrust[repositoryKey(repository)] })
}

// SetConfigTrust bewaart de vertrouwde vingerafdruk voor de repository; leeg haalt het vertrouwen weg.
func (s *Store) SetConfigTrust(repository, fingerprint string) error {
	return s.update(func(d *data) { setEntry(&d.ConfigTrust, repositoryKey(repository), fingerprint, fingerprint == "") })
}

// Elke lezing haalt het bestand opnieuw van de schijf: wat een aanroeper krijgt, deelt hij met niemand, en wat hij
// bewaart, houdt de Store niet vast.

// read geeft wat pick uit de instellingen haalt; bij een fout de nulwaarde.
func read[T any](s *Store, pick func(data) T) (T, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		var zero T

		return zero, err
	}

	return pick(d), nil
}

// update laat edit de instellingen aanpassen en bewaart ze.
func (s *Store) update(edit func(*data)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return err
	}
	edit(&d)

	return s.save(d)
}

// setEntry zet value onder key; is de waarde leeg, dan gaat de sleutel weg, want dat is hetzelfde als niet ingesteld.
func setEntry[V any](entries *map[string]V, key string, value V, empty bool) {
	if empty {
		delete(*entries, key)

		return
	}
	if *entries == nil {
		*entries = map[string]V{}
	}
	(*entries)[key] = value
}

func (s *Store) load() (data, error) {
	content, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return data{}, nil
	}
	if err != nil {
		return data{}, err
	}

	var d data
	if err := json.Unmarshal(content, &d); err != nil {
		// Het bestand bevat kostbare instellingen (commando's, wachtrij, agentgroepen, notities).
		// De app start met lege instellingen, maar het kapotte bestand wordt eerst opzijgezet: anders
		// schrijft de volgende Set… er een lege staat overheen.
		s.quarantine(err)

		return data{}, nil
	}

	return d, nil
}

// quarantine hernoemt het kapotte instellingenbestand naar <bestand>.corrupt-<tijd>, onthoudt een waarschuwing voor
// Warning en meldt dat aan wie OnQuarantine gaf. De tekst is voor de gebruiker, en dus Engels zoals de rest van de app.
func (s *Store) quarantine(cause error) {
	aside := fmt.Sprintf("%s.corrupt-%s", s.path, time.Now().UTC().Format("20060102T150405.000"))
	warning := fmt.Sprintf("The settings file was damaged (%v). A copy is in %s; the app started with empty settings.", cause, aside)
	if err := os.Rename(s.path, aside); err != nil {
		warning = fmt.Sprintf("The settings file %s is damaged (%v) and could not be moved aside: %v", s.path, cause, err)
	}
	if warning == s.announced {
		return
	}
	s.warning, s.announced = warning, warning
	if s.quarantined != nil {
		s.quarantined()
	}
}

// Warning geeft de waarschuwing over een kapot instellingenbestand dat bij het laden opzijgezet is,
// en leegt die daarna. Is er niets aan de hand, dan is het resultaat leeg.
func (s *Store) Warning() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	w := s.warning
	s.warning = ""

	return w
}

// save schrijft eerst naar een tijdelijk bestand en hernoemt dat daarna, zodat een crash
// halverwege nooit een half bestand achterlaat.
func (s *Store) save(d data) error {
	content, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(s.path), "settings-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // Na een geslaagde rename bestaat hij niet meer.

	if _, err := tmp.Write(content); err != nil {
		tmp.Close() //nolint:errcheck,gosec // De schrijffout is de fout die telt.
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), s.path)
}

// samePath vergelijkt paden zoals het bestandssysteem dat doet: op Windows en macOS zonder
// verschil tussen hoofd- en kleine letters.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "linux" {
		return a == b
	}

	return strings.EqualFold(a, b)
}

// AgentGroup zijn de pogingen van één opdracht (Best-of-N): dezelfde opdracht tegelijk in meer
// agent-worktrees, om daarna de beste te kiezen.
type AgentGroup struct {
	// Name is de naam van de opdracht; de worktrees heten <name>-1 tot en met <name>-N.
	Name string `json:"name"`
	// Task is de opdracht waarmee Claude Code in elke poging begon; leeg als er geen was.
	Task    string    `json:"task"`
	Created time.Time `json:"created"`
	// Paths en Branches zijn de mappen en branches van de pogingen, op volgorde.
	Paths    []string `json:"paths"`
	Branches []string `json:"branches"`
}

// AgentGroups geeft de groepen pogingen van de repository met hoofdwerkmap repository.
func (s *Store) AgentGroups(repository string) ([]AgentGroup, error) {
	return read(s, func(d data) []AgentGroup { return d.AgentGroups[repositoryKey(repository)] })
}

// SetAgentGroups bewaart de groepen pogingen van de repository; een lege lijst haalt ze weg.
func (s *Store) SetAgentGroups(repository string, groups []AgentGroup) error {
	return s.update(func(d *data) { setEntry(&d.AgentGroups, repositoryKey(repository), groups, len(groups) == 0) })
}

// AgentParents geeft per agent-branch van de repository met hoofdwerkmap repository de branch waarop hij begon.
func (s *Store) AgentParents(repository string) (map[string]string, error) {
	return read(s, func(d data) map[string]string { return d.AgentParents[repositoryKey(repository)] })
}

// SetAgentParent onthoudt dat de agent-branch branch begon op parent.
func (s *Store) SetAgentParent(repository, branch, parent string) error {
	return s.update(func(d *data) {
		key := repositoryKey(repository)
		parents := d.AgentParents[key]
		if parents == nil {
			parents = map[string]string{}
		}
		parents[branch] = parent
		setEntry(&d.AgentParents, key, parents, false)
	})
}

// QueuedTask is een opdracht die klaarstaat voor een agent: een plan, nog geen proces.
type QueuedTask struct {
	ID string `json:"id"`
	// Title is de korte naam; de worktree van de agent wordt ervan afgeleid.
	Title string `json:"title"`
	// Task is de opdracht waarmee Claude Code begint.
	Task string `json:"task"`
	// Attempts is het aantal pogingen (Best-of-N), 1 tot en met 3.
	Attempts int       `json:"attempts"`
	Created  time.Time `json:"created"`
	// StartAt is wanneer de scheduler (111) de taak vanzelf start: leeg (alleen op verzoek), "at:YYYY-MM-DDTHH:MM" in
	// lokale tijd (eenmalig) of "window" (de eerstvolgende vrije plek in het nachtvenster).
	StartAt string `json:"startAt"`
	// Error is waarom de scheduler de taak niet kon starten; de taak blijft staan en start niet nog eens vanzelf tot hij
	// is aangepast.
	Error string `json:"error"`
}

// TaskQueue geeft de rij opdrachten van de repository met hoofdwerkmap repository, de eerstvolgende boven.
func (s *Store) TaskQueue(repository string) ([]QueuedTask, error) {
	return read(s, func(d data) []QueuedTask { return d.TaskQueue[repositoryKey(repository)] })
}

// SetTaskQueue bewaart de rij opdrachten van de repository; een lege lijst haalt ze weg.
func (s *Store) SetTaskQueue(repository string, tasks []QueuedTask) error {
	return s.update(func(d *data) { setEntry(&d.TaskQueue, repositoryKey(repository), tasks, len(tasks) == 0) })
}

// ForgeHosts geeft de hosts waarvoor een forge onthouden is, gesorteerd.
func (s *Store) ForgeHosts() ([]string, error) {
	return read(s, func(d data) []string { return slices.Sorted(maps.Keys(d.Forges)) })
}

// ShareAgentNotes zegt of de app de notes van agents (de vragen, `refs/notes/agents`) meepusht bij een
// release en in de release-notes zet, voor de repository met hoofdwerkmap repository. Standaard uit:
// een vraag kan gevoelig zijn. Het staat in de instellingen van de app en niet in de repository.
func (s *Store) ShareAgentNotes(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.ShareNotes[repositoryKey(repository)] })
}

// SetShareAgentNotes bewaart de keuze voor de repository; uit haalt hem weg.
func (s *Store) SetShareAgentNotes(repository string, share bool) error {
	return s.update(func(d *data) { setEntry(&d.ShareNotes, repositoryKey(repository), true, !share) })
}

// IncludeAgentRequest zegt of de herkomst van een commit (git note `refs/notes/agents-origin`) ook de opdracht
// aan de agent bewaart, voor de repository met hoofdwerkmap repository. Standaard uit: een opdracht kan
// gevoelig zijn, en dan bewaart de app alleen agent, model en tijd.
func (s *Store) IncludeAgentRequest(repository string) (bool, error) {
	return read(s, func(d data) bool { return d.OriginRequest[repositoryKey(repository)] })
}

// SetIncludeAgentRequest bewaart de keuze voor de repository; uit haalt hem weg.
func (s *Store) SetIncludeAgentRequest(repository string, include bool) error {
	return s.update(func(d *data) { setEntry(&d.OriginRequest, repositoryKey(repository), true, !include) })
}

// MutedNotices geeft de soorten melding (asking, done, blocked, queue) die de gebruiker uitzette.
func (s *Store) MutedNotices() ([]string, error) {
	return read(s, func(d data) []string { return d.MutedNotices })
}

// SetNoticeMuted zet een soort melding uit (muted) of aan.
func (s *Store) SetNoticeMuted(kind string, muted bool) error {
	return s.update(func(d *data) {
		d.MutedNotices = slices.DeleteFunc(d.MutedNotices, func(k string) bool { return k == kind })
		if muted {
			d.MutedNotices = append(d.MutedNotices, kind)
		}
	})
}

// Diagnostics beschrijft de instellingen voor het diagnosepakket: één regel per onderdeel, alleen schakelaars en
// aantallen. Er staan geen paden, namen van repositories, hosts, tokens of teksten in: wat de gebruiker erover vertelt,
// bepaalt hij zelf.
func (s *Store) Diagnostics() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	d, err := s.load()
	if err != nil {
		return nil, err
	}

	queued := 0
	for _, tasks := range d.TaskQueue {
		queued += len(tasks)
	}
	kinds := map[string]bool{}
	for _, kind := range d.Forges {
		kinds[kind] = true
	}
	forges := make([]string, 0, len(kinds))
	for kind := range kinds {
		forges = append(forges, kind)
	}
	slices.Sort(forges)

	snapshots := d.Snapshots.withDefaults()

	return []string{
		fmt.Sprintf("Recent repositories: %d", len(d.Recent)),
		fmt.Sprintf("Update check: %s", map[bool]string{true: "manual", false: "automatic"}[d.Updates.Manual]),
		fmt.Sprintf("Snapshots: every %d minutes, kept %d days", snapshots.IntervalMinutes, snapshots.KeepDays),
		fmt.Sprintf("MCP endpoint: %s, port %d", map[bool]string{true: "on", false: "off"}[d.MCP.Enabled], d.MCP.Port),
		fmt.Sprintf("Assistant model: %s", cmp.Or(d.Assistant.Model, "default")),
		fmt.Sprintf("Forge kinds seen: %s", cmp.Or(strings.Join(forges, ", "), "none")),
		fmt.Sprintf("Queued agent tasks: %d", queued),
		fmt.Sprintf("Repositories with agent boundaries: %d", len(d.AgentBoundaries)),
		fmt.Sprintf("Repositories with issue trackers: %d", len(d.IssueTrackers)),
		fmt.Sprintf("Muted notice kinds: %d", len(d.MutedNotices)),
	}, nil
}
