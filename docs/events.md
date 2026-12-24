# Events: wie stuurt wat en wie luistert

De tabellen in dit document komen uit de code. Een test maakt ze en faalt als het document afwijkt, dus ze kunnen niet ongemerkt
verouderen (issue #109). Bijwerken is één opdracht:

```
wails3 task docs:events
```

De tekst eromheen is met de hand geschreven.

Er zijn drie kanalen:

1. **Go naar de frontend**: een service roept `Emit` aan op de definitie van het event, zoals
   `events.SyncProgressEvent.Emit(notifier, data)`. In de app is de Notifier `eventNotifier` in `main.go`, die het event via
   Wails naar Angular stuurt. Angular luistert met `Backend.on(BackendEvent.…, handler)`
   (`frontend/src/app/core/wails/backend.ts`).
2. **Go naar Go**: een service houdt een lijst `listeners[F]` bij en roept die functies zelf aan. Andere services melden zich
   aan met een methode van de eigenaar, zoals `onFinished`.
3. **Go naar MCP-abonnees**: `eventNotifier.tap` (`main.go`) geeft de naam van elk event uit kanaal 1 door aan het MCP-endpoint
   (`Endpoint.EventEmitted`), dat zelf weet welke events een melding voor zijn abonnees zijn.

## De namen

Een event heeft één naam, die in Go, op de draad en in TypeScript herkenbaar is:

| Waar | Vorm | Voorbeeld |
|---|---|---|
| Op de draad | `domein:gebeurtenis`, kleine letters, een streepje tussen woorden | `merge-queue:changed` |
| Constante in `internal/events` | `Name` en de woorden van de naam | `events.NameMergeQueueChanged` |
| Definitie in `internal/events` | de woorden van de naam en `Event` | `events.MergeQueueChangedEvent` |
| In de frontend | de woorden van de naam, door Wails gemaakt | `BackendEvent.MergeQueueChanged` |

- Het **domein** is een zelfstandig naamwoord in het enkelvoud: `worktree`, `note`, `merge-queue`, `repository`.
- De **gebeurtenis** zegt wat er gebeurde (`changed`, `exited`, `started`, `suggested`), wat er meekomt (`progress`, `output`,
  `status`) of wat de frontend moet doen (`request`, `confirm`, `show`, `open`).
- `changed` zonder meer betekent: de stand veranderde, haal hem opnieuw op. De data is dan alleen het pad dat zegt van welke
  repository of worktree.

`TestNamesFollowTheConvention` in `internal/events/wails` bewaakt de vorm en dat de constante en de definitie bij de naam passen.
Een definitie die bij een service of de assistent staat, mag daar een eigen naam hebben (`assistant.FrontendEvent`).

`assistant:event` past er het slechtst in: het is een event met twaalf soorten erin (zie hieronder). Uitsplitsen is een eigen
ontwerpvraag.

## 1. Go naar de frontend

Elke naam staat in Go op drie plekken: de constante in `internal/events/events.go`, een definitie met het type van de data
(`events.Define[T]`, in `internal/events/definitions.go`) en een regel `application.RegisterEvent[T]` in
`internal/events/wails/register.go`. De test in `internal/events/wails` faalt als die drie niet bij elkaar passen: elke naam één
definitie en één registratie, met hetzelfde type.

De frontend vraagt geen handwerk meer (issue #106). `wails3 generate bindings` maakt uit de registratie de namen
(`frontend/bindings/events`) en het type van de data per naam. `backend.ts` geeft de namen door als `BackendEvent` en heeft één
ingang om te luisteren: `backend.on(BackendEvent.WorktreeStatus, (path) => …)`. Een onbekende naam of een handler voor andere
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

De tabel komt uit de code (`TestEventsTable` in `internal/events/wails`): de namen uit `events.go`, het type uit `register.go`, de
zenders uit de aanroepen van `Emit`, de naam in de frontend uit `frontend/bindings/events` en de luisteraars uit de broncode onder
`frontend/src/app` (zonder de specs). `TestEveryEventHasASenderAndAListener` faalt als een event geen zender of geen luisteraar
heeft; een event waar de frontend bewust niet naar luistert, staat met de reden in `withoutListener` in die test.

Twee functies in de frontend luisteren zelf en geven het event door: `onTerminalOutput` (decodeert base64) en
`whenRepositoryChanged` (laat alleen de eigen repository door). Wie zo'n functie aanroept, staat in de tabel met "via".

<!-- events:begin (gegenereerd door TestEventsTable in internal/events/wails; niet met de hand wijzigen) -->
| Event | Constante | Definitie | Data | Verstuurd in | In de frontend | Luisteraars in Angular |
|---|---|---|---|---|---|---|
| `agent-round:changed` | `events.NameAgentRoundChanged` | `events.AgentRoundChangedEvent` | `events.WorktreePath` | `RoundService.emit` (`internal/services/agent_rounds.go`) | `BackendEvent.AgentRoundChanged` | `core/state/agent-round-store.ts` |
| `app-error:changed` | `events.NameAppErrorChanged` | `events.AppErrorChangedEvent` | `events.WorktreePath` | `TerminalService.announceAppErrors` (`internal/services/app_errors_browser.go`) | `BackendEvent.AppErrorChanged` | `features/worktrees/running-errors.ts` |
| `askpass:request` | `events.NameAskpassRequest` | `events.AskpassRequestEvent` | `events.AskpassRequest` | `AskpassBroker.Prompt` (`internal/services/askpass.go`) | `BackendEvent.AskpassRequest` | `features/sync/askpass-dialog.ts` |
| `assistant:event` | `events.NameAssistantEvent` | `assistant.FrontendEvent` | `assistant.Event` | `main` (`main.go`) | `BackendEvent.AssistantEvent` | `core/state/assistant-store.ts`<br>`features/assistant/approval-prompter.ts` |
| `attention:open` | `events.NameAttentionOpen` | `events.AttentionOpenEvent` | `events.WorktreePath` | `main` (`main.go`) | `BackendEvent.AttentionOpen` | `app.ts` |
| `bisect:repro-changed` | `events.NameBisectReproChanged` | `events.BisectReproChangedEvent` | `events.Root` | `BisectReproService.changed` (`internal/services/bisect_repro.go`) | `BackendEvent.BisectReproChanged` | `core/state/repro-store.ts` |
| `bisect:run-changed` | `events.NameBisectRunChanged` | `services.BisectRunChangedEvent` | `services.BisectRunEvent` | `BisectService.emit` (`internal/services/bisect.go`) | `BackendEvent.BisectRunChanged` | `core/state/bisect-store.ts` |
| `browse:file-changed` | `events.NameBrowseFileChanged` | `events.BrowseFileChangedEvent` | `events.FileChanged` | `BrowseService.WatchFile` (`internal/services/browse_edit.go`) | `BackendEvent.BrowseFileChanged` | `features/browse/browse-page.ts` |
| `forge:changed` | `events.NameForgeChanged` | `events.ForgeChangedEvent` | `events.ForgeChanged` | `ForgeService.watchLoop` (`internal/services/forge_watch.go`) | `BackendEvent.ForgeChanged` | `core/state/repository-activity-store.ts` |
| `group:fetch-progress` | `events.NameGroupFetchProgress` | `events.GroupFetchProgressEvent` | `events.GroupFetchProgress` | `GroupService.Fetch` (`internal/services/groups.go`) | `BackendEvent.GroupFetchProgress` | `core/state/group-store.ts` |
| `launch:open` | `events.NameLaunchOpen` | `events.LaunchOpenEvent` | geen | `LaunchQueue.Offer` (`internal/services/launch.go`) | `BackendEvent.LaunchOpen` | `app.ts` |
| `mcp:activity` | `events.NameMCPActivity` | `events.MCPActivityEvent` | `events.LastCall` | `NewEndpoint` (`internal/mcp/endpoint.go`) | `BackendEvent.McpActivity` | `features/settings/mcp-endpoint.ts` |
| `mcp:confirm` | `events.NameMCPConfirm` | `events.MCPConfirmEvent` | `events.ConfirmRequest` | `Endpoint.confirmInApp` (`internal/mcp/endpoint.go`) | `BackendEvent.McpConfirm` | `features/mcp/mcp-confirm.ts` |
| `mcp:confirm-closed` | `events.NameMCPConfirmClosed` | `events.MCPConfirmClosedEvent` | `events.ConfirmID` | `Endpoint.confirmInApp` (`internal/mcp/endpoint.go`) | `BackendEvent.McpConfirmClosed` | `features/mcp/mcp-confirm.ts` |
| `mcp:show` | `events.NameMCPShow` | `events.MCPShowEvent` | `events.ShowRequest` | `Endpoint.Show` (`internal/mcp/endpoint.go`) | `BackendEvent.McpShow` | `features/mcp/mcp-bridge.ts` |
| `merge-queue:changed` | `events.NameMergeQueueChanged` | `events.MergeQueueChangedEvent` | `events.MainPath` | `MergeQueue.announce` (`internal/services/merge_queue.go`) | `BackendEvent.MergeQueueChanged` | `core/state/lesson-store.ts`<br>`core/state/merge-queue-store.ts` |
| `mutation-check:changed` | `events.NameMutationCheckChanged` | `events.MutationCheckChangedEvent` | `events.Root` | `MutationService.changed` (`internal/services/mutation_check.go`) | `BackendEvent.MutationCheckChanged` | `features/worktrees/mutation-check.ts` |
| `note:suggested` | `events.NameNoteSuggested` | `events.NoteSuggestedEvent` | `events.Root` | `AgentNotes.Suggest` (`internal/services/agent_notes_suggestions.go`) | `BackendEvent.NoteSuggested` | `features/settings/note-suggestions.ts` |
| `pointed-element:changed` | `events.NamePointedElementChanged` | `events.PointedElementChangedEvent` | `events.WorktreePath` | `WorktreeService.announcePointed` (`internal/services/point_at.go`) | `BackendEvent.PointedElementChanged` | `features/worktrees/point-at.ts` |
| `question:show` | `events.NameQuestionShow` | `events.QuestionShowEvent` | `events.WorktreePath` | `main` (`main.go`) | `BackendEvent.QuestionShow` | `app.ts` |
| `repository:changed` | `events.NameRepositoryChanged` | `events.RepositoryChangedEvent` | `events.Root` | `main` (`main.go`) | `BackendEvent.RepositoryChanged` | `core/state/branch-store.ts` (via `whenRepositoryChanged`)<br>`core/state/changes-store.ts` (via `whenRepositoryChanged`)<br>`core/state/history-store.ts` (via `whenRepositoryChanged`)<br>`core/state/lost-found-store.ts` (via `whenRepositoryChanged`)<br>`core/state/repository-resource.ts` (via `whenRepositoryChanged`)<br>`core/state/snapshot-store.ts` (via `whenRepositoryChanged`)<br>`core/state/stash-store.ts` (via `whenRepositoryChanged`)<br>`core/state/undo-store.ts` (via `whenRepositoryChanged`)<br>`core/state/worktree-store.ts` (via `whenRepositoryChanged`)<br>`features/remotes/remotes-model.ts` (via `whenRepositoryChanged`) |
| `scaffold:progress` | `events.NameScaffoldProgress` | `events.ScaffoldProgressEvent` | `events.ScaffoldProgress` | `ScaffoldService.runStep` (`internal/services/scaffold.go`) | `BackendEvent.ScaffoldProgress` | `features/start/new-project-wizard.ts` |
| `schedule:started` | `events.NameScheduleStarted` | `services.ScheduleStartedEvent` | `services.ScheduleRecord` | `newScheduler` (`tray_actions.go`) | `BackendEvent.ScheduleStarted` | `core/state/schedule-store.ts`<br>`features/worktrees/routine-planner.ts` |
| `semantic-conflicts:changed` | `events.NameSemanticConflictsChanged` | `events.SemanticConflictsChangedEvent` | `events.MainPath` | `SemanticService.announce` (`internal/services/semantic_conflicts.go`) | `BackendEvent.SemanticConflictsChanged` | `core/state/semantic-store.ts` |
| `settings:quarantined` | `events.NameSettingsQuarantined` | `events.SettingsQuarantinedEvent` | geen | `main` (`main.go`) | `BackendEvent.SettingsQuarantined` | `app.ts` |
| `sync:progress` | `events.NameSyncProgress` | `events.SyncProgressEvent` | `events.SyncProgress` | `progressEvents` (`internal/services/events.go`) | `BackendEvent.SyncProgress` | `core/state/sync-store.ts`<br>`features/start/clone-dialog.ts` |
| `terminal:exited` | `events.NameTerminalExited` | `events.TerminalExitedEvent` | `events.TerminalExit` | `TerminalService.wait` (`internal/services/terminals.go`) | `BackendEvent.TerminalExited` | `core/state/terminal-store.ts` |
| `terminal:output` | `events.NameTerminalOutput` | `events.TerminalOutputEvent` | `events.TerminalOutput` | `TerminalService.pump` (`internal/services/terminals.go`) | `BackendEvent.TerminalOutput` | `core/state/terminal-store.ts` (via `onTerminalOutput`)<br>`features/worktrees/running-errors.ts` (via `onTerminalOutput`) |
| `terminal:prompt` | `events.NameTerminalPrompt` | `services.TerminalPromptEvent` | `services.TerminalPrompt` | `TerminalService.setPrompt` (`internal/services/terminals.go`) | `BackendEvent.TerminalPrompt` | `core/state/terminal-store.ts` |
| `tray:action` | `events.NameTrayAction` | `events.TrayActionEvent` | `events.TrayActionID` | `main` (`main.go`) | `BackendEvent.TrayAction` | `app.ts` |
| `worktree:status` | `events.NameWorktreeStatus` | `events.WorktreeStatusEvent` | `events.WorktreePath` | `AgentStatuses.changed` (`internal/services/agent_status.go`) | `BackendEvent.WorktreeStatus` | `core/state/routine-store.ts`<br>`core/state/schedule-store.ts`<br>`core/state/worktree-store.ts`<br>`features/bisect/repro-dialog.ts`<br>`features/review/local-review.ts`<br>`features/worktrees/adversary.ts` |
<!-- events:end -->

### De soorten binnen `assistant:event`

Eén Wails-event draagt twaalf soorten in `Event.Type`. De frontend splitst ze zelf uit.

| `Type` | Constante in | Zender | Verwerkt in |
|---|---|---|---|
| `text`, `progress`, `command`, `plan`, `confirm`, `restorePoint`, `done`, `stopped`, `error` | `assistant/manager.go` | `assistant/manager.go` | `assistant-store.ts` |
| `smallText` | `assistant/small_functions.go` | `assistant/small_functions.go` | `assistant-store.ts` |
| `approval`, `approvalEnd` | `assistant/approval.go` | `assistant/approval.go` | `approval-prompter.ts` |

Deze tabel is met de hand gemaakt en wordt niet bewaakt.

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
| `TerminalService` | `promptObservers` | `func(terminal Terminal, state PromptState)` | `onPrompt` | `w.prompt` in `WatchStuckAgents` (`agent_stuck.go`)<br>een functie ter plekke in `AgentAttention.Watch` (`agent_attention.go`)<br>een functie ter plekke in `TestAfterTurns` (`agent_rounds.go`) | `TerminalService.setPrompt` (`terminals.go`) |
| `TerminalService` | `sessionObservers` | `func(terminal Terminal, model string)` | `onSession` | een functie ter plekke in `EnableOrigins` (`provenance.go`) | `TerminalService.sessionStarted` (`terminals.go`) |
| `TerminalService` | `submitObservers` | `func(terminal Terminal, prompt string)` | `onSubmit` | een functie ter plekke in `EnableOrigins` (`provenance.go`)<br>een functie ter plekke in `NewRoutineService` (`routines.go`)<br>een functie ter plekke in `RecordPrompts` (`prompt_snapshots.go`)<br>een functie ter plekke in `TestAfterTurns` (`agent_rounds.go`)<br>een functie ter plekke in `WatchStuckAgents` (`agent_stuck.go`) | `TerminalService.promptSubmitted` (`terminals.go`) |
| `TerminalService` | `toolObservers` | `func(terminal Terminal, call toolCall)` | `onTool` | `w.tool` in `WatchStuckAgents` (`agent_stuck.go`) | `TerminalService.toolUsed` (`terminals.go`) |
<!-- listeners:end -->

De vier terminal-lijsten worden gevoed door de hooks van Claude Code (`AgentHooks` in `agent_hooks.go`).

## 3. Go naar MCP-abonnees

Welk event welke resource meldt, staat in `eventResources` in `internal/mcp/endpoint.go` (issue #108). Een melding erbij is een
regel daar; `main.go` hoeft niet mee. Een test controleert dat elke gemelde resource er een is waar een client op kan abonneren.

<!-- mcp:begin (gegenereerd door TestEventResourcesTable in internal/mcp; niet met de hand wijzigen) -->
| Event | Melding voor abonnees op |
|---|---|
| `repository:changed` | `gitmx://status`, `gitmx://worktrees` |
| `worktree:status` | `gitmx://worktrees` |
| alle andere | niets |
<!-- mcp:end -->

`merge-queue:changed` meldt bewust niets: `list_worktrees` toont de wachtrij niet, en een branch die landt verandert de repository,
wat de watcher al als `repository:changed` meldt.

## Wat geen event is, maar er wel op lijkt

- `onRepositorySwitch` (`core/state/on-repository-switch.ts`) reageert op het wisselen van de geopende repository, een signal in
  de frontend. Er komt geen event van de backend aan te pas. Tot #109 heette hij `onRepositoryChange`, één letter verschil met
  `whenRepositoryChanged`, dat wel op een event reageert (`repository:changed`).
- `QueueEventKind` (`queue_events.go`, `EventKindMerged` enzovoort) is het antwoord van de MCP-tool `wait_for_queue_event`, geen
  event dat verstuurd wordt.

## Wat opvalt

1. Een nieuw event vroeg drie handmatige stappen in drie bestanden (constante, `RegisterEvent`, wrapper), zonder controle.
   Opgelost in #104 tot en met #106: de stappen in Go bewaakt een test, en de wrapper in `backend.ts` is vervallen.
2. De namen volgden geen vast patroon: `repo:changed`, `mergequeue:changed`, `worktrees:status`, `bisect:run`. Opgelost in #109:
   zie "De namen". Negen events kregen een andere naam op de draad; de frontend volgde vanzelf, omdat Wails de namen daar uit
   die van de draad maakt.
3. Elf events droegen alleen een `string`, en wat die betekende stond alleen in commentaar. Opgelost in #105: tien hebben een
   benoemd type en `launch:open` heeft geen data meer. In de frontend zijn het nog gewone strings.
4. De constanten stonden in 21 bestanden en vier pakketten (`main`, `services`, `mcp`, `assistant`). Opgelost in #104: ze staan
   nu in `internal/events`.
5. `assistant:event` is een event in een event, met twee luisteraars die elk een deel van de soorten oppakken.
6. Bij de interne lijsten bestonden twee manieren van aanmelden naast elkaar: een methode (`onFinished`) en rechtstreeks
   `landed.add`. Opgelost in #107: aanmelden gaat altijd via een methode van de eigenaar, en een test bewaakt dat.
7. `tap` keek met een `switch` op naam; een derde MCP-melding vroeg een wijziging in `main.go`. Opgelost in #108: de lijst staat
   bij het MCP-endpoint.
8. `worktree:status` heeft zes luisteraars in de frontend en vier in de backend (via `observers`): het drukste event.
