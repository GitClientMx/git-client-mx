# Events: wie stuurt wat en wie luistert

Stand: 15 december 2026, met de hand opgesteld uit de code. De regelnummers zijn die van commit `35812244`, van vóór de
verhuizing van de namen naar `internal/events` (issue #104); ze verschuiven, dus de bestandsnaam en de naam van de constante of
functie zijn leidend.

Er zijn drie kanalen:

1. **Go naar de frontend**: een service roept `Emit` aan op de definitie van het event, zoals
   `events.SyncProgressEvent.Emit(notifier, data)`. In de app is de Notifier `eventNotifier` in `main.go`, die het event via
   Wails naar Angular stuurt. Angular luistert met `Backend.on(BackendEvent.…, handler)`
   (`frontend/src/app/core/wails/backend.ts`).
2. **Go naar Go**: een service houdt een lijst `listeners[F]` bij en roept die functies zelf aan. Andere services melden zich
   aan met een methode zoals `onFinished`, of rechtstreeks met `.add`.
3. **Go naar MCP-abonnees**: `eventNotifier.tap` (`main.go`) geeft de naam van elk event uit kanaal 1 door aan het MCP-endpoint
   (`Endpoint.EventEmitted`), dat zelf weet welke events een melding voor zijn abonnees zijn.

## 1. Go naar de frontend

Elke naam staat in Go op drie plekken: de constante in `internal/events/events.go`, een definitie met het type van de data
(`events.Define[T]`, in `internal/events/definitions.go`) en een regel `application.RegisterEvent[T]` in
`internal/events/wails/register.go`. De test in `internal/events/wails` faalt als die drie niet bij elkaar passen: elke naam één
definitie en één registratie, met hetzelfde type.

De frontend vraagt geen handwerk meer (issue #106). `wails3 generate bindings` maakt uit de registratie de namen
(`frontend/bindings/events`) en het type van de data per naam. `backend.ts` geeft de namen door als `BackendEvent` en heeft één
ingang om te luisteren: `backend.on(BackendEvent.WorktreesStatus, (path) => …)`. Een onbekende naam of een handler voor andere
data is een typefout. Alleen `onTerminalOutput` bestaat nog als eigen methode, omdat die de uitvoer uit base64 decodeert. In de
specs stuurt `createFakeBackend()` een event met de `emit…`-functies.

Versturen gaat alleen via de definitie (issue #105): `events.SyncProgressEvent.Emit(notifier, data)` neemt alleen een
`SyncProgress` aan. Wails weigert bij het versturen data van een ander type dan het geregistreerde, dus de test op het type
voorkomt een fout die anders pas in de draaiende app zou blijken. De events die alleen een tekst meegeven, hebben een benoemd
type dat zegt wat die tekst is (`Root`, `MainPath`, `WorktreePath`, `ConfirmID`, `TrayActionID`); naar de frontend gaat het als
een gewone string. `launch:open` heeft geen data (`events.DefineSignal`, bij Wails `application.Void`).

De definities van de vier events met een domeinpayload staan bij hun service: `services.TerminalPromptEvent`,
`services.ScheduleStartedEvent`, `services.BisectRunChangedEvent` en `assistant.FrontendEvent`.

De registratie moet een rechtstreekse aanroep met een constante naam en een concreet type blijven: `wails3 generate bindings`
leest de broncode en ziet een lus of een eigen generieke functie niet. Ze staat in een eigen package omdat ze de types van de
services en de assistent nodig heeft, terwijl die packages `internal/events` gebruiken voor de namen.

De payloads die alleen als data van een event bestaan, staan in `internal/events/payloads.go` (`SyncProgress`, `ForgeChanged`,
`GroupFetchProgress`, `AskpassRequest`, `TerminalOutput`, `TerminalExit`, `FileChanged`, `ConfirmRequest`, `ShowRequest`,
`LastCall`); de services en het MCP-endpoint gebruiken ze onder hun oude naam via een alias. `assistant.Event`,
`BisectRunEvent`, `ScheduleRecord` en `TerminalPrompt` horen bij het domein van hun service en blijven daar.

| Event | Constante (`internal/events`) | Payload | Zender | Naam in de frontend | Luisteraars in Angular |
|---|---|---|---|---|---|
| `repo:changed` | `NameRepositoryChanged` | `Root` | `main.go:214`, de callback van `repo.Watcher` | `BackendEvent.RepoChanged` | alleen `when-repository-changed.ts`; via `whenRepositoryChanged` luisteren `branch-store`, `changes-store`, `history-store`, `lost-found-store`, `merge-queue-store`, `remote-url-store`, `snapshot-store`, `stash-store`, `undo-store`, `worktree-store`, `remotes-model` |
| `sync:progress` | `NameSyncProgress` | `SyncProgress` | `events.go:37` (`progressEvents`) | `BackendEvent.SyncProgress` | `sync-store`, `clone-dialog` |
| `forge:changed` | `NameForgeChanged` | `ForgeChanged{Root}` | `forge_watch.go:132` | `BackendEvent.ForgeChanged` | `repository-activity-store` |
| `group:fetch` | `NameGroupFetch` | `GroupFetchProgress` | `groups.go:243` | `BackendEvent.GroupFetch` | `group-store` |
| `askpass:request` | `NameAskpass` | `AskpassRequest` | `askpass.go:59` | `BackendEvent.AskpassRequest` | `askpass-dialog` |
| `mcp:confirm` | `NameMCPConfirm` | `mcp.ConfirmRequest` | `mcp/endpoint.go:149` | `BackendEvent.McpConfirm` | `mcp-confirm` |
| `mcp:confirm-closed` | `NameMCPConfirmClosed` | `ConfirmID` | `mcp/endpoint.go:159`, `:163` | `BackendEvent.McpConfirmClosed` | `mcp-confirm` |
| `mcp:show` | `NameMCPShow` | `mcp.ShowRequest` | `mcp/endpoint.go:120` | `BackendEvent.McpShow` | `mcp-bridge` |
| `mcp:activity` | `NameMCPActivity` | `mcp.LastCall` | `mcp/endpoint.go:84` | `BackendEvent.McpActivity` | `settings-page` |
| `assistant:event` | `NameAssistant` | `assistant.Event` met een eigen `Type` (zie hieronder) | `main.go:345` geeft door wat `assistant` meldt: `manager.go:359`, `:395`, `approval.go:77`, `:90`, `:94`, `small_functions.go:147` | `BackendEvent.AssistantEvent` | `assistant-store`, `approval-prompter` |
| `worktrees:status` | `NameWorktreeStatus` | `WorktreePath` | `agent_status.go:147` | `BackendEvent.WorktreesStatus` | `worktree-store`, `routine-store`, `schedule-store`, `repro-dialog`, `local-review`, `adversary` |
| `terminal:output` | `NameTerminalOutput` | `TerminalOutput{ID, Data}` (base64) | `terminals.go:504` | `BackendEvent.TerminalOutput`; luisteren via `onTerminalOutput`, dat base64 decodeert | `terminal-store` |
| `terminal:exited` | `NameTerminalExited` | `TerminalExit` | `terminals.go:530` | `BackendEvent.TerminalExited` | `terminal-store` |
| `terminal:prompt` | `NameTerminalPrompt` | `TerminalPrompt` | `terminals.go:300` | `BackendEvent.TerminalPrompt` | `terminal-store` |
| `mergequeue:changed` | `NameMergeQueue` | `MainPath` | `merge_queue.go:771` | `BackendEvent.MergequeueChanged` | `merge-queue-store`, `lesson-store` |
| `semantic:changed` | `NameSemanticConflicts` | `MainPath` | `semantic_conflicts.go:438` | `BackendEvent.SemanticChanged` | `semantic-store` |
| `attention:open` | `NameAttentionOpen` | `WorktreePath` (mag leeg zijn) | `main.go:714` | `BackendEvent.AttentionOpen` | `app.ts` |
| `tray:action` | `NameTrayAction` | `TrayActionID` | `main.go:700` | `BackendEvent.TrayAction` | `app.ts` |
| `schedule:started` | `NameScheduleStarted` | `ScheduleRecord` | `tray_actions.go:97` | `BackendEvent.ScheduleStarted` | `schedule-store`, `routine-planner` |
| `launch:open` | `NameLaunchOpen` | geen (`Void`) | `launch.go:36` | `BackendEvent.LaunchOpen` | `app.ts` |
| `bisect:run` | `NameBisectRun` | `BisectRunEvent{Root, Run}` | `bisect.go:685` | `BackendEvent.BisectRun` | `bisect-store` |
| `bisect:repro` | `NameBisectRepro` | `Root` | `bisect_repro.go:122` | `BackendEvent.BisectRepro` | `repro-store` |
| `mutation:changed` | `NameMutationCheck` | `Root` | `mutation_check.go:147` | `BackendEvent.MutationChanged` | `mutation-check` |
| `browse:file-changed` | `NameFileChanged` | `FileChanged{Root, Path}` | `browse_edit.go:46` | `BackendEvent.BrowseFileChanged` | `browse-page` |
| `notes:suggested` | `NameNotesSuggested` | `Root` | `agent_notes_suggestions.go:141` | `BackendEvent.NotesSuggested` | `note-suggestions` |

Waar geen map staat, is het bestand in Go `internal/services/` en in Angular `core/state/` of `features/…`.

### De soorten binnen `assistant:event`

Eén Wails-event draagt twaalf soorten in `Event.Type`. De frontend splitst ze zelf uit.

| `Type` | Constante | Zender | Verwerkt in |
|---|---|---|---|
| `text`, `progress`, `command`, `plan`, `confirm`, `restorePoint`, `done`, `stopped`, `error` | `manager.go:48-56` | `manager.go:359`, `:395` | `assistant-store.ts` (switch vanaf regel 416) |
| `smallText` | `small_functions.go:26` | `small_functions.go:147` | `assistant-store.ts:403` |
| `approval`, `approvalEnd` | `approval.go:21-22` | `approval.go:77`, `:90`, `:94` | `approval-prompter.ts:36-39` |

## 2. Go naar Go (`listeners[F]`)

Een service houdt een lijst `listeners[F]` bij (`internal/services/events.go`) en roept die functies zelf aan. De lijsten zijn
getypeerde functies, geen events op naam. Er is geen centrale plek waar de aanmeldingen staan: elke service meldt zich aan waar
hij gemaakt of gestart wordt. Deze tabel maakt dat zichtbaar en komt uit de code.

Twee regels, bewaakt door `internal/services/listeners_test.go` (issue #107):

- Aanmelden gaat via een methode van de eigenaar (`onLanded`, `observe`, …), nooit rechtstreeks op het veld.
- Alleen de eigenaar roept de luisteraars aan.

De tabel bijwerken: `UPDATE_DOCS=1 go test -run TestListenersTable ./internal/services/`. De test faalt als de tabel niet meer
klopt.

<!-- listeners:begin (gegenereerd door TestListenersTable in internal/services; niet met de hand wijzigen) -->
| Eigenaar | Lijst | Signatuur | Aanmelden via | Luisteraars | Wordt aangeroepen in |
|---|---|---|---|---|---|
| `AgentStatuses` | `done` | `func(path string)` | `onDone` | `q.agentDone` in `NewMergeQueue` (`merge_queue.go`) | `AgentStatuses.setWithPlan` (`agent_status.go`) |
| `AgentStatuses` | `observers` | `func(path string, status AgentStatus)` | `observe` | `a.Status` in `AgentAttention.Watch` (`agent_attention.go`)<br>`s.agents.observe` in `NewAdversaryService` (`adversary.go`)<br>`s.agents.observe` in `NewReproWriterService` (`bisect_repro_agent.go`)<br>een functie ter plekke in `ScheduleService.Watch` (`schedule.go`) | `AgentStatuses.setWithPlan` (`agent_status.go`) |
| `MergeQueue` | `finished` | `func(QueueItem)` | `onFinished` | `a.Queue` in `AgentAttention.Watch` (`agent_attention.go`) | `MergeQueue.announceReleased` (`merge_queue_speculative.go`)<br>`MergeQueue.runEntry` (`merge_queue_speculative.go`) |
| `MergeQueue` | `landed` | `func(root, base string, item QueueItem)` | `onLanded` | `c.landed` in `CoordinateAgents` (`agent_coordination.go`)<br>een functie ter plekke in `ScheduleService.Watch` (`schedule.go`) | `MergeQueue.landItem` (`merge_queue.go`) |
| `MergeQueue` | `rejected` | `func(path string)` | `onRejected` | een functie ter plekke in `ScheduleService.Watch` (`schedule.go`) | `MergeQueue.announceRejected` (`merge_queue.go`) |
| `SemanticService` | `warned` | `func(SemanticWarning)` | `onWarning` | `a.Semantic` in `AgentAttention.WatchSemantic` (`agent_attention.go`) | `SemanticService.work` (`semantic_conflicts.go`) |
| `TerminalService` | `promptObservers` | `func(terminal Terminal, state PromptState)` | `onPrompt` | `w.prompt` in `WatchStuckAgents` (`agent_stuck.go`)<br>een functie ter plekke in `AgentAttention.Watch` (`agent_attention.go`) | `TerminalService.setPrompt` (`terminals.go`) |
| `TerminalService` | `sessionObservers` | `func(terminal Terminal, model string)` | `onSession` | een functie ter plekke in `EnableOrigins` (`provenance.go`) | `TerminalService.sessionStarted` (`terminals.go`) |
| `TerminalService` | `submitObservers` | `func(terminal Terminal, prompt string)` | `onSubmit` | een functie ter plekke in `EnableOrigins` (`provenance.go`)<br>een functie ter plekke in `RecordPrompts` (`prompt_snapshots.go`)<br>een functie ter plekke in `WatchStuckAgents` (`agent_stuck.go`) | `TerminalService.promptSubmitted` (`terminals.go`) |
| `TerminalService` | `toolObservers` | `func(terminal Terminal, call toolCall)` | `onTool` | `w.tool` in `WatchStuckAgents` (`agent_stuck.go`) | `TerminalService.toolUsed` (`terminals.go`) |
<!-- listeners:end -->

De vier terminal-lijsten worden gevoed door de hooks van Claude Code (`AgentHooks` in `agent_hooks.go`).

## 3. Go naar MCP-abonnees

Welk event welke resource meldt, staat in `eventResources` in `internal/mcp/endpoint.go` (issue #108). Een melding erbij is een
regel daar; `main.go` hoeft niet mee. Een test controleert dat elke gemelde resource er een is waar een client op kan abonneren.

| Event | Melding voor abonnees op |
|---|---|
| `repo:changed` | `gitmx://status` en `gitmx://worktrees` |
| `worktrees:status` | `gitmx://worktrees` |
| alle andere | niets |

`mergequeue:changed` meldt bewust niets: `list_worktrees` toont de wachtrij niet, en een branch die landt verandert de repository,
wat de watcher al als `repo:changed` meldt.

## Wat geen event is, maar er wel op lijkt

- `onRepositoryChange` (`core/state/on-repository-change.ts`) reageert op het wisselen van de geopende repository, een signal in
  de frontend. `whenRepositoryChanged` reageert op het event `repo:changed` van de backend. De namen schelen één letter.
- `QueueEventKind` (`queue_events.go`, `EventKindMerged` enzovoort) is het antwoord van de MCP-tool `wait_for_queue_event`, geen
  event dat verstuurd wordt.

## Wat opvalt

1. Een nieuw event vroeg drie handmatige stappen in drie bestanden (constante, `RegisterEvent`, wrapper), zonder controle.
   Opgelost in #104 tot en met #106: de stappen in Go bewaakt een test, en de wrapper in `backend.ts` is vervallen.
2. De namen volgen geen vast patroon: `repo:changed`, `mergequeue:changed`, `worktrees:status`, `bisect:run`,
   `browse:file-changed`. De namen in de frontend volgen die van de draad (`BackendEvent.MergequeueChanged`), dus een betere
   naam op de draad (#109) werkt daar vanzelf door.
3. Elf events droegen alleen een `string`, en wat die betekende stond alleen in commentaar. Opgelost in #105: tien hebben een
   benoemd type en `launch:open` heeft geen data meer. In de frontend zijn het nog gewone strings.
4. De constanten stonden in 21 bestanden en vier pakketten (`main`, `services`, `mcp`, `assistant`). Opgelost in #104: ze staan
   nu in `internal/events`.
5. `assistant:event` is een event in een event, met twee luisteraars die elk een deel van de soorten oppakken.
6. Bij de interne lijsten bestonden twee manieren van aanmelden naast elkaar: een methode (`onFinished`) en rechtstreeks
   `landed.add`. Opgelost in #107: aanmelden gaat altijd via een methode van de eigenaar, en een test bewaakt dat.
7. `tap` keek met een `switch` op naam; een derde MCP-melding vroeg een wijziging in `main.go`. Opgelost in #108: de lijst staat
   bij het MCP-endpoint.
8. `worktrees:status` heeft zes luisteraars in de frontend en vier in de backend (via `observers`): het drukste event.
