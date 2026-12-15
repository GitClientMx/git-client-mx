# Events: wie stuurt wat en wie luistert

Stand: 15 december 2026, met de hand opgesteld uit de code. De regelnummers zijn die van commit `35812244`, van vóór de
verhuizing van de namen naar `internal/events` (issue #104); ze verschuiven, dus de bestandsnaam en de naam van de constante of
functie zijn leidend.

Er zijn drie kanalen:

1. **Go naar de frontend**: een service roept `Notifier.Emit(naam, data)` aan (`internal/services/events.go`). In de app is de
   Notifier `eventNotifier` in `main.go`, die het event via Wails naar Angular stuurt. Angular luistert met `Events.On` in
   `frontend/src/app/core/wails/backend.ts`.
2. **Go naar Go**: een service houdt een lijst `listeners[F]` bij en roept die functies zelf aan. Andere services melden zich
   aan met een methode zoals `onFinished`, of rechtstreeks met `.add`.
3. **Go naar MCP-abonnees**: `eventNotifier.tap` (`main.go`) ziet de naam van elk event uit kanaal 1 en geeft er twee door aan
   het MCP-endpoint.

## 1. Go naar de frontend

Elke naam staat op drie plekken: de constante in `internal/events/events.go`, een regel `application.RegisterEvent[T]` in
`internal/events/wails/register.go` en een wrapper in `backend.ts`. De test in `internal/events/wails` faalt als de eerste twee
niet bij elkaar passen.

De registratie moet een rechtstreekse aanroep met een constante naam en een concreet type blijven: `wails3 generate bindings`
leest de broncode en ziet een lus of een eigen generieke functie niet. Ze staat in een eigen package omdat ze de types van de
services en de assistent nodig heeft, terwijl die packages `internal/events` gebruiken voor de namen.

De payloads die alleen als data van een event bestaan, staan in `internal/events/payloads.go` (`SyncProgress`, `ForgeChanged`,
`GroupFetchProgress`, `AskpassRequest`, `TerminalOutput`, `TerminalExit`, `FileChanged`, `ConfirmRequest`, `ShowRequest`,
`LastCall`); de services en het MCP-endpoint gebruiken ze onder hun oude naam via een alias. `assistant.Event`,
`BisectRunEvent`, `ScheduleRecord` en `TerminalPrompt` horen bij het domein van hun service en blijven daar.

| Event | Constante (`internal/events`) | Payload | Zender | Wrapper in `backend.ts` | Luisteraars in Angular |
|---|---|---|---|---|---|
| `repo:changed` | `NameRepositoryChanged` | `string` (root) | `main.go:214`, de callback van `repo.Watcher` | `onRepositoryChanged` | alleen `when-repository-changed.ts`; via `whenRepositoryChanged` luisteren `branch-store`, `changes-store`, `history-store`, `lost-found-store`, `merge-queue-store`, `remote-url-store`, `snapshot-store`, `stash-store`, `undo-store`, `worktree-store`, `remotes-model` |
| `sync:progress` | `NameSyncProgress` | `SyncProgress` | `events.go:37` (`progressEvents`) | `onSyncProgress` | `sync-store`, `clone-dialog` |
| `forge:changed` | `NameForgeChanged` | `ForgeChanged{Root}` | `forge_watch.go:132` | `onForgeChanged` (geeft alleen `root` door) | `repository-activity-store` |
| `group:fetch` | `NameGroupFetch` | `GroupFetchProgress` | `groups.go:243` | `onGroupFetch` | `group-store` |
| `askpass:request` | `NameAskpass` | `AskpassRequest` | `askpass.go:59` | `onAskpassRequest` | `askpass-dialog` |
| `mcp:confirm` | `NameMCPConfirm` | `mcp.ConfirmRequest` | `mcp/endpoint.go:149` | `onMcpConfirm` | `mcp-confirm` |
| `mcp:confirm-closed` | `NameMCPConfirmClosed` | `string` (id) | `mcp/endpoint.go:159`, `:163` | `onMcpConfirmClosed` | `mcp-confirm` |
| `mcp:show` | `NameMCPShow` | `mcp.ShowRequest` | `mcp/endpoint.go:120` | `onMcpShow` | `mcp-bridge` |
| `mcp:activity` | `NameMCPActivity` | `mcp.LastCall` | `mcp/endpoint.go:84` | `onMcpActivity` | `settings-page` |
| `assistant:event` | `NameAssistant` | `assistant.Event` met een eigen `Type` (zie hieronder) | `main.go:345` geeft door wat `assistant` meldt: `manager.go:359`, `:395`, `approval.go:77`, `:90`, `:94`, `small_functions.go:147` | `onAssistantEvent` | `assistant-store`, `approval-prompter` |
| `worktrees:status` | `NameWorktreeStatus` | `string` (pad van de worktree) | `agent_status.go:147` | `onWorktreeStatus` | `worktree-store`, `routine-store`, `schedule-store`, `repro-dialog`, `local-review`, `adversary` |
| `terminal:output` | `NameTerminalOutput` | `TerminalOutput{ID, Data}` (base64) | `terminals.go:504` | `onTerminalOutput` (decodeert base64) | `terminal-store` |
| `terminal:exited` | `NameTerminalExited` | `TerminalExit` | `terminals.go:530` | `onTerminalExited` | `terminal-store` |
| `terminal:prompt` | `NameTerminalPrompt` | `TerminalPrompt` | `terminals.go:300` | `onTerminalPrompt` | `terminal-store` |
| `mergequeue:changed` | `NameMergeQueue` | `string` (main) | `merge_queue.go:771` | `onMergeQueue` | `merge-queue-store`, `lesson-store` |
| `semantic:changed` | `NameSemanticConflicts` | `string` (main) | `semantic_conflicts.go:438` | `onSemanticConflicts` | `semantic-store` |
| `attention:open` | `NameAttentionOpen` | `string` (pad) | `main.go:714` | `onAttentionOpen` | `app.ts` |
| `tray:action` | `NameTrayAction` | `string` (id) | `main.go:700` | `onTrayAction` | `app.ts` |
| `schedule:started` | `NameScheduleStarted` | `ScheduleRecord` | `tray_actions.go:97` | `onScheduleStarted` | `schedule-store`, `routine-planner` |
| `launch:open` | `NameLaunchOpen` | `string` (leeg) | `launch.go:36` | `onLaunchOpen` | `app.ts` |
| `bisect:run` | `NameBisectRun` | `BisectRunEvent{Root, Run}` | `bisect.go:685` | `onBisectRun` | `bisect-store` |
| `bisect:repro` | `NameBisectRepro` | `string` (root) | `bisect_repro.go:122` | `onRepro` | `repro-store` |
| `mutation:changed` | `NameMutationCheck` | `string` (root) | `mutation_check.go:147` | `onMutationCheck` | `mutation-check` |
| `browse:file-changed` | `NameFileChanged` | `FileChanged{Root, Path}` | `browse_edit.go:46` | `onFileChanged` | `browse-page` |
| `notes:suggested` | `NameNotesSuggested` | `string` (root) | `agent_notes_suggestions.go:141` | `onNoteSuggested` | `note-suggestions` |

Waar geen map staat, is het bestand in Go `internal/services/` en in Angular `core/state/` of `features/…`.

### De soorten binnen `assistant:event`

Eén Wails-event draagt twaalf soorten in `Event.Type`. De frontend splitst ze zelf uit.

| `Type` | Constante | Zender | Verwerkt in |
|---|---|---|---|
| `text`, `progress`, `command`, `plan`, `confirm`, `restorePoint`, `done`, `stopped`, `error` | `manager.go:48-56` | `manager.go:359`, `:395` | `assistant-store.ts` (switch vanaf regel 416) |
| `smallText` | `small_functions.go:26` | `small_functions.go:147` | `assistant-store.ts:403` |
| `approval`, `approvalEnd` | `approval.go:21-22` | `approval.go:77`, `:90`, `:94` | `approval-prompter.ts:36-39` |

## 2. Go naar Go (`listeners[F]`)

| Lijst | Eigenaar | Signatuur | Wordt aangeroepen in | Aanmelden via | Luisteraars |
|---|---|---|---|---|---|
| `done` | `AgentStatuses` (`agent_status.go:81`) | `func(path string)` | `agent_status.go:130` | `onDone` | `MergeQueue.agentDone` (`merge_queue.go:367`) |
| `observers` | `AgentStatuses` (`agent_status.go:83`) | `func(path string, status AgentStatus)` | `agent_status.go:130` | `observe` | `AgentAttention.Status` (`agent_attention.go:237`), `ScheduleService.settle` (`schedule.go:543`), adversary-agents (`adversary.go:200`), repro-agents (`bisect_repro_agent.go:130`) |
| `finished` | `MergeQueue` (`merge_queue.go:287`) | `func(QueueItem)` | `merge_queue_speculative.go:250`, `:361` | `onFinished` | `AgentAttention.Queue` (`agent_attention.go:240`) |
| `landed` | `MergeQueue` (`merge_queue.go:289`) | `func(root, base string, item QueueItem)` | `merge_queue.go:655` | rechtstreeks `landed.add` | coordinator (`agent_coordination.go:90`), `ScheduleService.settle` (`schedule.go:546`) |
| `rejected` | `MergeQueue` (`merge_queue.go:291`) | `func(path string)` | `lessons.go:315` | rechtstreeks `rejected.add` | `ScheduleService.settle` (`schedule.go:547`) |
| `warned` | `SemanticService` (`semantic_conflicts.go:115`) | `func(SemanticWarning)` | `semantic_conflicts.go:424` | `onWarning` | `AgentAttention.Semantic` (`agent_attention.go:254`) |
| `promptObservers` | `TerminalService` (`terminals.go:134`) | `func(Terminal, PromptState)` | `terminals.go:296` | `onPrompt` | `AgentAttention.Prompt` (`agent_attention.go:234`), stuck-watcher (`agent_stuck.go:142`) |
| `submitObservers` | `TerminalService` (`terminals.go:136`) | `func(Terminal, prompt string)` | `terminals.go:199` | `onSubmit` | stuck-watcher (`agent_stuck.go:143`), prompt-snapshots (`prompt_snapshots.go:29`), provenance (`provenance.go:84`) |
| `toolObservers` | `TerminalService` (`terminals.go:138`) | `func(Terminal, toolCall)` | `terminals.go:224` | `onTool` | stuck-watcher (`agent_stuck.go:141`) |
| `sessionObservers` | `TerminalService` (`terminals.go:140`) | `func(Terminal, model string)` | `terminals.go:249` | `onSession` | provenance (`provenance.go:78`) |

De vier terminal-lijsten worden gevoed door de hooks van Claude Code (`agent_hooks.go:265-274`).

## 3. Go naar MCP-abonnees

| Event | Wat `tap` doet (`main.go:458`) | Gevolg |
|---|---|---|
| `repo:changed` | `endpoint.RepositoryChanged()` | melding op `gitmx://status` en `gitmx://worktrees` |
| `worktrees:status` | `endpoint.WorktreesChanged()` | melding op `gitmx://worktrees` |
| alle andere | niets | - |

## Wat geen event is, maar er wel op lijkt

- `onRepositoryChange` (`core/state/on-repository-change.ts`) reageert op het wisselen van de geopende repository, een signal in
  de frontend. `whenRepositoryChanged` reageert op het event `repo:changed` van de backend. De namen schelen één letter.
- `QueueEventKind` (`queue_events.go`, `EventKindMerged` enzovoort) is het antwoord van de MCP-tool `wait_for_queue_event`, geen
  event dat verstuurd wordt.

## Wat opvalt

1. Een nieuw event vraagt drie handmatige stappen in drie bestanden (constante, `RegisterEvent`, wrapper). Sinds #104 bewaakt
   een test de eerste twee; een vergeten wrapper in `backend.ts` merkt nog niemand.
2. De namen volgen geen vast patroon: `repo:changed`, `mergequeue:changed`, `worktrees:status`, `bisect:run`,
   `browse:file-changed`. De wrappers wijken daar weer van af (`onRepro` voor `bisect:repro`, `onMergeQueue` voor
   `mergequeue:changed`).
3. Elf events dragen alleen een `string`. Of dat een root, een main, een worktree-pad of een id is, staat alleen in commentaar.
4. De constanten stonden in 21 bestanden en vier pakketten (`main`, `services`, `mcp`, `assistant`). Opgelost in #104: ze staan
   nu in `internal/events`.
5. `assistant:event` is een event in een event, met twee luisteraars die elk een deel van de soorten oppakken.
6. Bij de interne lijsten bestaan twee manieren van aanmelden naast elkaar: een methode (`onFinished`) en rechtstreeks
   `landed.add`. `rejected` wordt afgevuurd vanuit `lessons.go`, niet vanuit het bestand van de eigenaar.
7. `tap` kijkt met een `switch` op naam; een derde MCP-melding vraagt een wijziging in `main.go`.
8. `worktrees:status` heeft zes luisteraars in de frontend en vier in de backend (via `observers`): het drukste event.
