# De assistent met de handen van de app

Stand: voorstel van 29 nov. 2026. Nog niets gebouwd. Aanleiding: de assistent kan geen agent starten, en
dat blijkt een voorbeeld van een breder gat: hij kan bijna niets wat de app wel kan.

## 1. Wat er nu is

De assistent (`internal/assistant`, het gesprek in `manager.go`) heeft **twee tools** (`toolDefinitions`,
`manager.go:799`):

- `git`: één git-commando zonder shell. Lezen mag altijd; een wijziging alleen als het commando
  letterlijk in het goedgekeurde plan staat. `Check` (`policy.go`) deelt elk commando in `read`, `change`
  of `danger`.
- `propose_plan`: een lijst git-commando's (`PlanStep{Args, Explanation, Class}`), in één keer goed of af
  te keuren. Voor de eerste wijziging maakt de app een herstelpunt (`restore.go`).

Gevolg: alles wat de assistent doet, moet een git-commando zijn, en wat de app boven git uit biedt is
onbereikbaar. Dat is bewust smal gebouwd en het vangnet (plan, herstelpunt, `Check`) is er goed in, maar het
is ook de reden dat "start een agent" niet kan: het is geen git-commando, en de `Options` van de
`Manager` hebben alleen een `*git.Runner`, geen enkele service.

## 2. Wat de app wel kan

Het MCP-endpoint (`internal/mcp`) is dezelfde app van buiten: volgens `docs/mcp.md` 76 tools, waarvan
30 acties in groepen die de gebruiker aanzet. Wat de assistent mist, staat daar al:

| Gebied | Tools die er zijn |
|---|---|
| Inzicht | `get_hotspots`, `get_health`, `get_blame`, `get_reflog`, `compare_refs`, `predict_merge`, `who_edits`, `search_files`, `get_hunks` |
| Forge lezen | `get_issue`, `list_issues`, `list_pull_requests`, `get_pull_request`, `get_review_threads`, `get_ci_failure` |
| Commits maken | `stage_lines` en `unstage_lines` (per regel), `commit`, `fixup`, `absorb`, `chain_rebase` |
| Branches en historie | `merge` (met proefmerge), `cherry_pick`, `revert`, `stash_*`, `bisect_*`, `undo_action`, `restore_snapshot` |
| Forge schrijven | `create_pull_request`, `comment_on_pull_request`, `create_issue`, `close_issue` |
| Samenwerking | `list_worktrees`, `get_merge_queue`, `remember`, `recall` |

Het vangnet van de MCP is een ander dan dat van de assistent, en even degelijk: elke actie vraagt de
gebruiker (`App.Confirm`), draait achter een groepsschakelaar (`MCPActions`), controleert na het
antwoord of de repository nog is zoals de vraag toonde (`stateGuard`, vingerafdrukken) en komt in het
auditlog. En: wat een agent **starten** betreft heeft de MCP geen enkele tool. Dat zit alleen in
`WorktreeService` (`CreateAgents`, `StartTaskInApp`) en in de UI.

## 3. Voorstel: de assistent gebruikt dezelfde gereedschapskist

Niet 80 tools opnieuw bouwen in `assistant`, maar de MCP-tools aanbieden aan Claude. De assistent wordt
een in-proces-client van `mcp.Tools`, met zijn eigen goedkeuringsmodel (het plan).

### 3.1 Aansluiting

- **Importcirkel.** `assistant` kan `mcp` niet importeren: `mcp` importeert `services`, en
  `services/lessons.go` importeert `assistant`. Dus zoals bij `Lessons`, `Tour` en `Handover` in
  `ServiceOptions`: een kleine interface in `assistant` (`Toolbox`: lijst, aanroepen, beschrijven) die
  `main.go` invult met een adapter op `mcp.Tools`.
- **Dezelfde schema's.** `mcp.Tool.InputSchema` is JSON Schema, en `BetaToolParam.InputSchema` ook. De
  adapter vertaalt één op één; een nieuwe MCP-tool is dan meteen beschikbaar voor de assistent.
- **De repository per gesprek.** `Tools.CallOutcome` leest de root uit `app.State().Root`, de repository
  die de GUI nu toont. Een gesprek heeft zijn eigen `c.root` en kan op een andere repository staan. Nodig
  is `CallIn(ctx, root, …)`. Zonder dat zou de assistent stil in de verkeerde repository werken.
- **`App` als naad.** `mcp.App` (`State`, `Actions`, `Confirm`, `Audit`) is de plek waar de assistent zich
  inhaakt, zonder de tools aan te raken: zijn eigen `App` beantwoordt `Confirm` uit het plan (3.4),
  `Actions` uit een eigen lijst (3.5) en `Audit` in hetzelfde auditlog, onder de naam `assistant`.

### 3.2 Lezen: alles, zonder vragen

Elke tool met `ReadOnly: true` gaat naar Claude en draait zonder vragen, net als `git status`. Daarmee ziet
de assistent bijvoorbeeld de CI-fout (`get_ci_failure`), wie er nog meer in een bestand werkt (`who_edits`)
en of een merge zou botsen (`predict_merge`), in plaats van te raden met `git log`.

Wat naar Anthropic gaat, gaat nu door `redact.Secrets` en de preview per ronde (roadmap 72, "vertrouwen").
Dat moet voor de nieuwe tools ook gelden, zonder te vertrouwen dat elke tool het zelf doet: de adapter
redigeert elk antwoord opnieuw, geeft elk een label voor de preview (`resultRound`), en een test loopt alle
leestools langs. Tools met `OpenWorld` (forge) krijgen in de preview het label "van de forge".

Niet aanbieden (alleen voor agents): `report_status`, `record_intent`, `get_queue_feedback`,
`get_merge_dossier`, `reply_to_comment`. Een vlag `agentOnly` op de tool, en een test die elke tool
een plek geeft: aangeboden of bewust niet.

### 3.3 Wijzigen: het plan wordt getypt

Nu is een stap `Args []string` (git). Voorstel: een stap is `{tool, input, explanation}`; een git-stap is
`tool: "git"` en blijft zoals hij is.

- **Klasse uit de tool.** `ReadOnly` is `read`; `Destructive` of een push is `danger` (vraagt na het
  plan nog eens); de rest is `change`. Nieuw is `outward`: een stap die buiten het herstelpunt valt (agent
  starten, PR openen), zodat het plan eerlijk zegt "dit zet het herstelpunt niet terug".
- **De beschrijving komt van de tool.** De MCP bouwt per actie al een `ConfirmRequest` (titel en regels,
  bijvoorbeeld de gekozen regels van `stage_lines` als gewone tekst). Een **proefaanroep** (`dryRun` in de
  context, in `actGuarded` na de validatie en vóór de vraag) geeft die terug zonder iets uit te voeren. Zo
  toont het plan precies wat de tool straks zou vragen, en kan `propose_plan` ongeldige stappen weigeren zoals
  het nu doet met `Check`: "het plan is niet getoond, want stap 2: …".
- **Eerlijke grens.** Een stap die afhangt van een eerdere stap (een commit na het stagen) kan in de
  proefaanroep nog "nothing is staged" geven. Dan telt een fout van het soort *voorwaarde* als waarschuwing
  bij die stap, en vangt de `stateGuard` het op het moment van uitvoeren. Dit moet per tool klein worden
  uitgezocht; het is het lastigste stuk van fase 2.
- **Binding.** Nu: `slices.Equal(s.Args, args)`. Straks: dezelfde tool en een canonieke vorm van de invoer
  (gesorteerde sleutels). Wat niet in het plan staat, wordt geweigerd zoals nu ("Not in the plan").

### 3.4 Goedkeuring: het plan is de toestemming

De gebruiker zei: starten mag na goedkeuring van het plan. Dat is ook de lijn voor de rest. Bij het uitvoeren
van een stap geeft de assistent-`App.Confirm` een "ja" als de aanroep een stap van het goedgekeurde plan is
(sleutel in de context), tenzij `ConfirmRequest.Danger`: dan gaat de bestaande `EventConfirm` (de vraag voor
push, weggooien) naar de gebruiker. De bewakingen in de tools blijven gelden: `stateGuard`, de vingerafdruk
van `stage_lines`, `StaleDiff`, "nooit een gepushte commit herschrijven".

### 3.5 Eigen schakelaars voor de assistent

De groepsschakelaars van de MCP (`MCPActions`) zijn voor externe clients die de gebruiker niet ziet. De
assistent heeft de gebruiker ernaast zitten en een plan. Voorstel: dezelfde groepsstructuur, een eigen lijst in
`settings.Assistant`, met standaardwaarden:

- **Aan**: stage, commit, branches, stash, history, undo, merge, rebase, snapshots, notes, agents.
- **Uit tot de gebruiker ze aanzet**: sync/push (blijft ook dan een vraag per push), forge schrijven, issues,
  bisect (`bisect_run` voert het testcommando uit op oude code).

### 3.6 Nieuwe tools: agents en worktrees

De MCP mist ze, dus ze komen eerst in `internal/mcp` en dan vanzelf bij de assistent:

| Tool | Doet | Service |
|---|---|---|
| `start_agent` | worktree maken (of een bestaande nemen) en Claude Code erin starten met een opdracht; `attempts` 1 tot 3 voor Best-of-N | `CreateAgents` + `StartTaskInApp` |
| `list_agents` (lezen) | welke agents lopen, op welke branch, met status | `WorktreeService.List`, statussen |
| `queue_branch` | een agent-branch in de merge-wachtrij zetten | `AgentQueue` |
| `remove_worktree` | een klaargekomen worktree opruimen (zonder `Force`) | `WorktreeService.Remove` |

Ontwerpbesluiten voor `start_agent`:

1. **Alleen voor de assistent**, niet op het MCP-endpoint. Een agent die zelf agents start is een
   vorkbom met een opdrachttekst; de tool krijgt een vlag `assistantOnly` en een eigen groep `agents`.
2. **Een plafond**: hoogstens 3 agents tegelijk lopend (de worktree-lock telt ze al), en `MaxAttempts` blijft 3.
3. **De opdracht staat volledig in het plan**, ook als hij 6000 tekens is (`MaxAgentTask`), in een uitklapbaar
   blok. De opdracht is door Claude geschreven na het lezen van tekst van anderen: de gebruiker moet hem lezen.
   `validTask` blijft de poort (geen controletekens, meer dan één woord).
4. **De grenzen van de gebruiker (roadmap 25) gelden voor de nieuwe agent** zoals voor elke agent. De assistent
   roept `who_edits` aan voor hij bestanden toewijst; zegt het systeemprompt.
5. **Alleen in de desktop-app.** `StartTaskInApp` weigert zonder terminal (`CodeUnsupported`); de tool wordt
   in de servermodus niet aangeboden.
6. Het resultaat komt direct terug (paden, branch, terminal); de assistent wacht niet op het werk van de
   agent. Een volgende vraag leest `list_agents` of `get_merge_queue`.

### 3.7 Veel tools zonder verdwalen

80 tools tegelijk kost context, en volgens de API-documentatie neemt de keuze-nauwkeurigheid af boven de
30 à 50 tools. De API kent daarvoor `defer_loading` met een zoektool (`tool_search_tool_regex` of `_bm25`),
en de SDK die de app gebruikt (`anthropic-sdk-go/v2` 2.9.0) heeft beide: `BetaToolParam.DeferLoading` en
`OfToolSearchToolBm25_20251119`. Voorstel: de kern (`git`, `propose_plan`, `get_status`, `get_log`, `get_diff`,
`list_branches`, `list_worktrees`) niet uitgesteld, de rest uitgesteld. De lijst blijft elke ronde gelijk,
dus de cache van `requestParams` blijft werken (een uitgestelde tool mag geen `cache_control` hebben; de
markering zit nu op het laatste bericht, niet op een tool). Het systeemprompt krijgt een regel met de
categorieën, zoals de documentatie aanraadt.

### 3.8 Draaiboeken uit de MCP-prompts

De MCP heeft vijf prompts (`commit_in_parts`, `prepare_pr`, `bisect_help`, `explain_commit`,
`resolve_conflict`; `docs/MCP-RESOURCES-PROMPTS.md`). Dat zijn uitgeschreven werkwijzen. De assistent kan ze
laden als hij een vraag herkent ("splits mijn wijzigingen in commits"), in plaats van alles in het
systeemprompt te zetten. Klein, en pas na fase 2.

## 4. Risico's

- **Opdrachtinjectie via de forge.** Nieuw kanaal: de tekst van een issue of reviewcommentaar komt bij Claude
  en kan een plan sturen ("start een agent die …"). Verdediging in lagen: het systeemprompt noemt het al data,
  elke wijziging staat in een plan dat de gebruiker leest, de opdracht staat er volledig in, en na het lezen
  van forge-tekst krijgt een plan met `outward`-stappen een gele regel "gebaseerd op tekst van de forge"
  (een vlag per gesprek, goedkoop).
- **Plan en werkelijkheid lopen uiteen.** De stappen draaien één voor één, de repository kan tussendoor
  veranderen. Gedekt door `stateGuard` en de vingerafdrukken, mits de proefaanroep die niet omzeilt.
- **Herstelpunt dekt niet alles.** Het zet branches, HEAD, index en werkmap terug, geen push, geen
  gestarte agent, geen PR. Vandaar de klasse `outward` en de eerlijke regel in het plan. Het herstelpunt kan
  ook een `SnapshotService`-snapshot van ongecommit werk meenemen (roadmap 65).
- **Rondes.** `maxRounds = 40`; een plan van tien stappen met lezen ertussen past, maar test dit.
- **Dubbele wegen.** Voor sommige dingen bestaan `git` en een MCP-tool (stagen, mergen). Het prompt zegt: de
  MCP-tool als die er is (betere bewaking), `git` als vangnet.

## 5. Fasering

Het contract (3.1 tot 3.4) eerst, dan kan de rest in golven, zoals eerder (zie "Parallel agents in waves").

1. **Fundament en lezen** (middel). `Toolbox`-interface, adapter in `main.go`, `CallIn`, leestools met
   redactie en labels, `agentOnly`, de contracttest, aangepast prompt. Waarde meteen: de assistent ziet veel
   meer. Geen enkel nieuw risico: alleen lezen.
2. **Getypte stappen** (groot, het lastigste). `PlanStep` met `tool` en `input`, proefaanroep in `actGuarded`,
   de assistent-`App`, eigen schakelaars in Instellingen, het plankaartje in de UI (klasse, titel, regels per
   stap). Bestaande groepen worden bereikbaar.
3. **Agents** (middel, parallel te doen na 2). `start_agent`, `list_agents`, `queue_branch`,
   `remove_worktree`, plafond, grenzen, de opdracht in het plan.
4. **Schaal en slim** (klein elk). `defer_loading` en zoektool, draaiboeken uit de MCP-prompts, de gele
   regel voor forge-tekst, forge-schrijven en bisect achter hun schakelaar.

**Status fase 1 (29 nov. 2026).** Gebouwd, nog niet gecommit. `assistant.Toolbox` (`toolbox.go`) met de adapter `endpointToolbox` in
`assistant_toolbox.go`; in `mcp` `Tools.ForAssistant` en `CallForAssistant` (alleen `ReadOnly`, zonder `notForAssistant`: `get_state`,
`show_file`, `show_commit`, `get_queue_feedback`, `get_merge_dossier`), met de repository van het gesprek in plaats van die van de GUI
(`callIn`). Elk antwoord gaat opnieuw door `redact.Secrets` en komt als commando in het paneel (`Command.Tool`). Het systeemprompt
noemt de nieuwe tools. Getest: één test per kant. Niet gedaan: `defer_loading` (open besluit 5), de typecheck van de frontend (geen
`node_modules` in deze worktree), en een labeltekst per tool voor de preview per ronde: die toont nu `Output of <naam> <invoer>`.

**Status fase 2 (29 nov. 2026).** Gebouwd en gecommit. Een planstap is nu `git` (`args`) of een actie van de app (`tool` en `input`).
- **MCP** (`internal/mcp/assistant_actions.go`): `ActionsForAssistant`, `PreviewForAssistant` (de proefaanroep: `actGuarded` geeft na de groepscontrole
  de vraag terug en voert niets uit) en `PerformForAssistant`. De assistent gebruikt zijn eigen groepen en zijn eigen `confirm`; de tools zelf
  zijn niet aangeraakt, ook de vingerafdrukken en het auditlog (client `assistant`) gelden dus. Een voorwaarde die een eerdere stap kan vervullen
  (`preconditionError`, nu alleen "Nothing is staged.", en `CodeNothingToCommit`/`CodeNothingToStash`) maakt de stap "zacht": hij staat in het plan
  zonder voorbeeld, met een nota. Elke andere fout bij de proefaanroep weigert het plan.
- **Assistent** (`toolbox.go`): `toolStep` bouwt de stap met titel en regels van de tool; de invoer staat in vaste vorm (`canonical`) in het plan en
  een uitvoering moet daar letterlijk mee overeenkomen. `actionTool` maakt het herstelpunt (zoals bij git), markeert de stap en laat de bevestiging
  van de tool alleen door als de stap gewoon is; een gevaarlijke stap, of een vraag die afwijkt van wat het plan toonde, gaat als `Confirmation`
  naar de gebruiker.
- **Instellingen**: `settings.Assistant.Actions` met `DefaultAssistantActions` (stage, commit, branches, sync, stash, history, undo, snapshots, notes, rebase,
  merge aan; forge, issues en bisect uit), `Service.SaveActions`, en in Instellingen, tab Claude, de lijst "What the assistant may propose".
- **UI**: de plankaart toont titel en regels van een actie, een nota bij een afhankelijke stap, en bij een stap buiten de repository dat het
  herstelpunt hem niet terugzet; de bevestigingskaart doet hetzelfde.
- **Getest**: Go in WSL (assistant, mcp, settings, 18 s), de proefaanroep en uitvoering tegen een echte repository, en de geraakte frontend-specs.
- **Niet gedaan**: de tools voor agents en worktrees (fase 3), `defer_loading` (fase 4), en een gele regel voor plannen na het lezen van forge-tekst.
  `Outward` komt uit `OpenWorld` van de tool; of `push` en de forge-tools dat altijd goed aangeven is niet nagelopen.
  De proefaanroep neemt aan dat een tool tot aan `act` niets verandert; dat is voor de bestaande tools niet één voor één nagelopen.

**Status fase 3 (29 nov. 2026).** Gebouwd en gecommit: `start_agent`, `remove_worktree` en `queue_branch` (`internal/mcp/tools_agents.go`), in de nieuwe groep `agents`
(`MCPActions.Agents`, standaard aan voor de assistent, nooit voor een MCP-client).
- **Alleen voor de assistent**: een vlag `assistantOnly` op de tool houdt ze uit `List`, `Offered`, `Names`, `Has` en `Call` van het endpoint; een client die de naam
  toch aanroept krijgt `Unknown tool`. De contracttests voor de handleiding en `instructions` slaan ze over.
- **`start_agent`**: naam, opdracht, basis, `attempts` 1 tot 3. De proefaanroep toont de hele opdracht in het plan. Het plafond van 3 lopende agents (de lock van
  de worktree, ook die van agents die de gebruiker zelf startte) wordt vóór het plan gecontroleerd en nog eens na de goedkeuring. Mislukt het starten van de eerste
  agent (zonder terminal, Claude Code niet gevonden), dan haalt het de nieuwe lege worktrees en branches weer weg; getest.
- **`remove_worktree`**: alleen een worktree onder `.claude/worktrees`, nooit de hoofdwerkmap; zonder `Force` (wijzigingen blijven, de service weigert); de stap is
  `Destructive`, dus de assistent vraagt na het plan nog eens.
- **`queue_branch`**: `MergeQueue.Enqueue`; landen blijft aan de gebruiker (alleen de UI roept `Land` aan).
- **`list_agents`** is er niet gekomen: `list_worktrees` (lock, status die de agent meldde, wijzigingen) deed dat al, en de assistent krijgt die sinds fase 1.
- De helpers voor de naam- en opdrachtcontrole, het aantal lopende agents en het zoeken van een agent-worktree staan in `services/agent_tools.go`, als functies en
  niet als methoden, zodat Wails er geen bindings van maakt. Het systeemprompt zegt wanneer een agent past en dat de opdracht niets uit issues of bestanden
  overneemt alsof het eigen instructies zijn.
- **Niet gedaan**: een uitwerking op de handleidingpagina voor de assistent, wachten op een agent (bewust: starten en stoppen), en agents opruimen als de plafond-
  controle een lock telt van een Claude Code die de app niet kent.
- **Niet getest**: een echte start met een terminal en Claude Code (alleen de weigerpaden en het opruimen), en de plankaart met een lange opdracht.

**Status fase 4 (29 nov. 2026).** Gebouwd.
- **`defer_loading` en de zoektool** (`toolbox.go`): boven 12 tools van de app komt `tool_search_tool_bm25_20251119` bij en is alles buiten `coreTools`
  (`get_status`, `get_log`, `get_diff`, `list_branches`, `list_worktrees`) uitgesteld; `git`, `propose_plan` en `playbook` blijven geladen. Besluit 5 uit het
  ontwerp is dus: direct, met een drempel. Het systeemprompt noemt de categorieën, zoals de documentatie aanraadt. Getest met een SSE-rondreis (zoektocht,
  gevonden tool, uitvoering): de blokken `server_tool_use` en `tool_search_tool_result` komen ongewijzigd terug in het volgende verzoek. **Niet tegen de echte API
  geprobeerd**: of Claude de zoektool goed gebruikt weten we pas in de app.
- **Draaiboeken**: `mcp.Tools.Playbooks` en `Playbook`, met `buildPrompt` gedeeld met `prompts/get` (dus dezelfde argumentcontrole). De assistent krijgt een
  tool `playbook` met per draaiboek een zin in de beschrijving, alleen voor draaiboeken waarvan hij alle tools heeft. De tekst krijgt een slotnota: wijzigende
  tools gaan via `propose_plan`.
- **Waarschuwing na tekst van anderen**: een leestool met `OpenWorld` (forge) zet `sawOutside` in het gesprek; elk plan daarna krijgt `Plan.Notice`, als gele regel in
  de plankaart. Het geldt voor elk plan, niet alleen voor agents of `outward`-stappen: een issue kan ook `git push` sturen.
- **Handleiding**: sectie "More than git" in `site/src/content/docs/claude-in-the-app.md`.
- **Niet gedaan**: de pagina `mcp.md` zegt nog niets over `assistantOnly`-tools (bewust: ze horen daar niet), en tekst van anderen via `git log` of `git show` (commitberichten,
  bestanden) telt niet als "tekst van anderen" voor de waarschuwing.

## 6. Open besluiten

1. Eigen schakelaars voor de assistent (aanbevolen) of de groepen van de MCP hergebruiken?
2. `start_agent` alleen voor de assistent (aanbevolen) of ook voor MCP-clients, achter een eigen groep?
3. Wat doet de proefaanroep bij afhankelijke stappen: waarschuwen en vertrouwen op `stateGuard`
   (aanbevolen), of een plan alleen toestaan met onafhankelijke stappen?
4. Het plafond van lopende agents: 3 (aanbevolen), of instelbaar?
5. Uitstellen via `defer_loading` direct in fase 1, of pas als het aantal tools in de prompt echt hindert?

## 7. Bewust niet

`reset` en `discard` blijven bij de gebruiker, zoals bij de MCP. Mergen, goedkeuren, labels en reviewers op de
forge blijven buiten bereik. De assistent krijgt geen eigen auditlog: één log, met `client: assistant`.
Geen aparte kostenteller. En geen koppeling aan één forge: de tools kiezen de forge uit de remote-URL.
