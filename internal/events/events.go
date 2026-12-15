// Package events is de plek waar elk event van de backend naar de frontend staat: zijn naam en, als de data alleen voor dat
// event bestaat, het type van de data. Wie een event stuurt, gebruikt de naam van hier.
//
// Dit package importeert Wails en de services niet, zodat elk package het kan gebruiken. De registratie bij Wails, die het
// type van de data nodig heeft, staat daarom in het package events/wails. Data die bij het domein van een service hoort
// (assistant.Event, services.BisectRunEvent, services.ScheduleRecord, services.TerminalPrompt) blijft bij die service.
//
// Een event toevoegen: een naam hier, een definitie met het type van de data (definitions.go) en een regel in events/wails.
// De test in events/wails faalt als een van de drie ontbreekt of als de types verschillen. Het overzicht van wie stuurt en wie luistert staat in docs/events.md.
package events

// De namen van de events. Bij elke naam staat wat de data is.
const (
	// NameRepositoryChanged meldt dat de git-metadata van een geopende repository veranderd is. De data is de root van die
	// repository.
	NameRepositoryChanged = "repo:changed"

	// NameSyncProgress meldt voortgang van fetch, pull of push; de data is een SyncProgress.
	NameSyncProgress = "sync:progress"

	// NameForgeChanged meldt dat de activiteit van de forge achter een repository veranderde; de data is een ForgeChanged.
	NameForgeChanged = "forge:changed"

	// NameGroupFetch meldt de voortgang van het ophalen van een groep repositories; de data is een GroupFetchProgress.
	NameGroupFetch = "group:fetch"

	// NameAskpass vraagt de frontend om een antwoord voor git; de data is een AskpassRequest.
	NameAskpass = "askpass:request"

	// NameMCPConfirm vraagt de gebruiker om een actie van een MCP-client goed te keuren; de data is een ConfirmRequest.
	NameMCPConfirm = "mcp:confirm"

	// NameMCPConfirmClosed sluit een vraag die geen antwoord meer nodig heeft (te laat, of de client ging weg); de data is
	// het id.
	NameMCPConfirmClosed = "mcp:confirm-closed"

	// NameMCPShow laat de app een bestand of commit tonen; de data is een ShowRequest.
	NameMCPShow = "mcp:show"

	// NameMCPActivity meldt een aanroep van een MCP-tool, voor Instellingen; de data is een LastCall.
	NameMCPActivity = "mcp:activity"

	// NameAssistant brengt een assistant.Event naar de frontend. Het soort staat in het veld Type van die data.
	NameAssistant = "assistant:event"

	// NameWorktreeStatus meldt dat een agent zijn status doorgaf; de data is het pad van de worktree.
	NameWorktreeStatus = "worktrees:status"

	// NameTerminalOutput meldt nieuwe uitvoer van een terminal in de app; de data is een TerminalOutput.
	NameTerminalOutput = "terminal:output"

	// NameTerminalExited meldt dat het programma in een terminal in de app stopte; de data is een TerminalExit. Het komt na
	// de laatste uitvoer.
	NameTerminalExited = "terminal:exited"

	// NameTerminalPrompt meldt dat een hook van Claude Code de stand van een terminal veranderde; de data is een
	// services.TerminalPrompt.
	NameTerminalPrompt = "terminal:prompt"

	// NameMergeQueue meldt dat de merge-wachtrij van een repository veranderde. De data is het pad van de hoofdwerkmap van
	// die repository.
	NameMergeQueue = "mergequeue:changed"

	// NameSemanticConflicts meldt dat de uitslagen van de semantische controle van een repository veranderden. De data is het
	// pad van de hoofdwerkmap.
	NameSemanticConflicts = "semantic:changed"

	// NameAttentionOpen meldt dat de gebruiker op een melding klikte; de data is het pad van de worktree (leeg bij een
	// melding over de wachtrij). De frontend opent dan de cockpit.
	NameAttentionOpen = "attention:open"

	// NameTrayAction meldt dat de gebruiker in het menu van het tray-icoon iets koos wat het venster uitvoert; de data is
	// het ID van de actie (zie desktop.TrayMenu), bij een recente repository "open:<pad>".
	NameTrayAction = "tray:action"

	// NameScheduleStarted meldt een uitkomst van de scheduler (een services.ScheduleRecord) aan het venster, voor een toast.
	NameScheduleStarted = "schedule:started"

	// NameLaunchOpen meldt dat er een map aan de app gegeven is terwijl hij draait; de weergave haalt hem dan op met
	// LaunchService.Take. De data is leeg: het pad zelf gaat nooit door het event, zodat er maar één weg is om het op te
	// halen.
	NameLaunchOpen = "launch:open"

	// NameBisectRun meldt voortgang van de automatische bisect: een stap begon, schreef uitvoer of eindigde, of de lus
	// stopte. De data is een services.BisectRunEvent.
	NameBisectRun = "bisect:run"

	// NameBisectRepro meldt dat de stand van de zoektocht met een script veranderde; de data is de root van de repository.
	NameBisectRepro = "bisect:repro"

	// NameMutationCheck meldt dat de stand van de mutatiecheck veranderde; de data is de root van de repository.
	NameMutationCheck = "mutation:changed"

	// NameFileChanged meldt dat het bestand dat Browse files volgt, op schijf veranderde. De data is een FileChanged.
	NameFileChanged = "browse:file-changed"

	// NameNotesSuggested meldt dat er een voorstel voor een notitie bij kwam; de data is de root van de repository.
	NameNotesSuggested = "notes:suggested"
)
