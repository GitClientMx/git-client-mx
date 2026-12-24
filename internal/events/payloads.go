package events

import "time"

// De data van de events die alleen als data van een event bestaat. De services en het MCP-endpoint gebruiken deze types onder
// hun eigen naam (een alias), zodat hun code leest zoals voorheen.

// SyncOperation is wat er gesynchroniseerd wordt.
type SyncOperation string

// De synchronisaties.
const (
	SyncFetch SyncOperation = "fetch"
	SyncPull  SyncOperation = "pull"
	SyncPush  SyncOperation = "push"
	// SyncClone is een clone van CloneService; Root is dan de nieuwe map.
	SyncClone SyncOperation = "clone"
	// SyncSubmodules is het ophalen en bijwerken van submodules (SubmoduleService.Update).
	SyncSubmodules SyncOperation = "submodules"
	// SyncSubtree is een `git subtree` die iets ophaalt of verstuurt (SyncService.Subtree). Alle waarden staan in dit blok:
	// over twee bestanden verdeeld wisselt hun volgorde in de bindings per build.
	SyncSubtree SyncOperation = "subtree"
)

// SyncProgress is één voortgangsmelding van fetch, pull, push of clone: de data van NameSyncProgress.
type SyncProgress struct {
	Root      string        `json:"root"`
	Operation SyncOperation `json:"operation"`
	// Phase is wat git doet, zoals "Receiving objects"; leeg als de regel geen fase had.
	Phase string `json:"phase"`
	// Percent is 0 tot en met 100, of -1 zonder percentage.
	Percent int    `json:"percent"`
	Text    string `json:"text"`
}

// ForgeChanged zegt van welke repository de activiteit (runs, issues of pull requests) veranderde: de data van
// NameForgeChanged.
type ForgeChanged struct {
	Root string `json:"root"`
}

// GroupFetchProgress is één voortgangsmelding van het ophalen van een groep: de data van NameGroupFetchProgress.
type GroupFetchProgress struct {
	Group string `json:"group"`
	Path  string `json:"path"`
	Name  string `json:"name"`
	State string `json:"state"`
	// Detail zegt bij "failed" en "skipped" waarom.
	Detail string `json:"detail"`
	// Done en Total zijn hoeveel repositories klaar zijn en hoeveel er zijn.
	Done  int `json:"done"`
	Total int `json:"total"`
}

// AskpassRequest is een vraag van git of ssh aan de gebruiker: de data van NameAskpassRequest.
type AskpassRequest struct {
	// ID hoort terug te komen in AskpassService.Answer.
	ID     string `json:"id"`
	Prompt string `json:"prompt"`
	// Secret betekent: verberg wat de gebruiker typt.
	Secret bool `json:"secret"`
}

// TerminalOutput is wat het programma in een terminal schreef: de data van NameTerminalOutput.
type TerminalOutput struct {
	ID string `json:"id"`
	// Data is tekst met VT-escapecodes, voor xterm.js. In JSON is het base64: een stuk kan midden
	// in een UTF-8-teken ophouden.
	Data []byte `json:"data"`
}

// TerminalExit meldt dat het programma in een terminal stopte: de data van NameTerminalExited.
type TerminalExit struct {
	ID       string `json:"id"`
	ExitCode int    `json:"exitCode"`
}

// FileChanged zegt welk bestand veranderde: de data van NameBrowseFileChanged.
type FileChanged struct {
	Root string `json:"root"`
	Path string `json:"path"`
}

// ShowRequest laat de app iets tonen: een bestand bij Wijzigingen, of een commit bij Historie. De data van NameMCPShow.
type ShowRequest struct {
	Root string `json:"root"`
	// Kind is "file" of "commit".
	Kind string `json:"kind"`
	Path string `json:"path"`
	// Area is bij een bestand de lijst: staged, unstaged of conflicted.
	Area string `json:"area"`
	Hash string `json:"hash"`
}

// ConfirmRequest vraagt de gebruiker een actie van een MCP-client goed te keuren: de data van NameMCPConfirm. De teksten
// zijn voor de gebruiker, en Engels zoals de rest van de app.
type ConfirmRequest struct {
	ID string `json:"id"`
	// Client is de naam die de client opgaf, of leeg.
	Client     string `json:"client"`
	Tool       string `json:"tool"`
	Repository string `json:"repository"`
	// Title is wat er gebeurt, zoals "Commit to main".
	Title string `json:"title"`
	// Details zijn de regels eronder: paden, het commitbericht.
	Details []string `json:"details"`
	// Quote is tekst die de client zelf schreef (een reactie, een beschrijving), en QuoteLabel wat het is ("Comment"). Hij staat apart
	// van Details, en wordt omkaderd of ingesprongen getoond, zodat hij geen regel van de app kan nabootsen.
	QuoteLabel string `json:"quoteLabel"`
	Quote      string `json:"quote"`
	// Danger: na de actie is het niet zomaar terug te draaien (een push).
	Danger bool `json:"danger"`
	// Outward: de actie zet iets op de forge, waar anderen het zien. De app vraagt het dan altijd zelf, ook bij een client die de
	// gebruiker vertrouwt (mcp.ApprovalTrust).
	Outward bool `json:"outward"`
}

// LastCall is de laatste aanroep van een MCP-tool, voor Instellingen: de data van NameMCPActivity.
type LastCall struct {
	At     time.Time `json:"at"`
	Tool   string    `json:"tool"`
	Client string    `json:"client"`
	Failed bool      `json:"failed"`
}

// ScaffoldState is wat er met een stap van de wizard New project gebeurt.
type ScaffoldState string

// De toestanden van een stap. Alle waarden staan in dit blok, zodat hun volgorde in de bindings vast ligt.
const (
	ScaffoldRunning ScaffoldState = "running"
	// ScaffoldOutput: de stap schreef uitvoer; die staat in Output.
	ScaffoldOutput  ScaffoldState = "output"
	ScaffoldDone    ScaffoldState = "done"
	ScaffoldFailed  ScaffoldState = "failed"
	ScaffoldSkipped ScaffoldState = "skipped"
)

// ScaffoldProgress is één melding van de wizard New project: de data van NameScaffoldProgress.
type ScaffoldProgress struct {
	// Dest is de map van het nieuwe project; zo weet de weergave bij welk project de melding hoort.
	Dest string `json:"dest"`
	// Step is de index van de stap in ProjectPlan.Steps.
	Step  int           `json:"step"`
	State ScaffoldState `json:"state"`
	// Output is een stuk van wat het commando schreef (bij ScaffoldOutput); Detail zegt kort hoe een stap afliep.
	Output string `json:"output"`
	Detail string `json:"detail"`
}
