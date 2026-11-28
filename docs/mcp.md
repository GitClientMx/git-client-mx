# MCP compleet maken: voorstellen en voortgang

Stand: voorstel van 27 nov. 2026. Basis: `internal/mcp` (circa 49 tools, 5 prompts, resources) naast
`internal/services`. Eerder werk staat in ROADMAP 17 en in [MCP-RESOURCES-PROMPTS.md](MCP-RESOURCES-PROMPTS.md).

De gaten zitten op drie plekken: services zonder MCP-tool, protocolmogelijkheden die uit staan
(`listChanged`, `subscribe`, voortgang) en bedieningsgemak voor de gebruiker.

## Aanbevolen volgorde

1. `title` op tools (klein; de annotaties zelf bestonden al, en `list_changed` is niet nodig).
2. Leestools voor forge, reflog en zoeken.
3. Daarna pas `stage_lines` en subscriptions: die vragen eerst een ontwerp.

## 1. Ontbrekende leestools (laag risico)

Per tool: een entry, een `run`-methode en een test. De services bestaan al.

- [x] `get_reflog` (27 nov. 2026, `tools_inspect.go`, test in `reflog_test.go`): `HistoryService.Reflog` met de
  filters `limit`, `lostOnly` en `ref`. Herstellen gaat met `create_branch` en de hash als `start_point`.
- [x] Forge lezen, de helft (27 nov. 2026, `tools_forge.go`, tests in `forge_test.go`): `get_pull_request`
  (`ForgeService.PullRequestStatus`), `get_review_threads` (`ReviewFeedbackService.Threads`) en
  `get_ci_failure` (`CIFeedbackService.Failure`; de opdracht van de app heet hier `details`, want het zijn
  gegevens). Branch of worktree mag ontbreken: dan de open repository. In `main.go` aan dezelfde `forges`
  gehangen als `create_issue`.
- [x] Forge lezen, de rest (28 nov. 2026): `get_issue`, `list_issues` en `list_pull_requests`
  (`tools_open_work.go`, tests in `open_work_test.go`). **Correctie op de eerdere aanname:** er hoefden geen
  forge-adapters bij. `forge.IssueReader.ReadIssue` en `IssueLister.ListIssues` / `RequestLister.ListPullRequests`
  bestonden al voor GitHub, GitLab en Forgejo/Gitea/Codeberg (`forge/issue.go`, `forge/listings.go`), en
  `IssueService.Details` leest één issue. Wat ontbrak was een lijst met een eigen aantal in de service:
  `ForgeService.OpenIssues` en `OpenRequests` (`forge_open.go`, tests in `forge_open_test.go`), standaard
  30 en hoogstens 50 per lijst (één pagina, geen bladeren). Ze gaan langs dezelfde `target`,
  rate-limit-bescherming (`blocked`, `activityReason`) en tijdgrens als de tab Repository, zodat een agent die in een
  lus vraagt de forge niet overspoelt: na een weigering of rate limit staat er `reason` en wordt de forge niet
  gevraagd. De filters (`assignee`, `author`, `reviewer`, `base`) werken op wat de forge gaf; `fetched`
  zegt hoeveel dat er waren. Titels en teksten gaan door `redact.Secrets`.
  Niet gedaan: issues van een tracker buiten de forge (Jira, Linear, `IssueService.TrackerDetails`): dat is
  een ander token en een andere dienst; en CI-runs als lijst (`get_ci_failure` en `get_pull_request` dekken wat een agent nodig heeft).
- [x] `search_files` (27 nov. 2026, `tools_search.go`, tests in `search_test.go`): `SearchService.Files` met
  `query`, `regex`, `caseSensitive`, `wholeWord`, `paths` (ook met `!` om uit te sluiten) en `limit`. Bewust
  anders dan de zoekpagina: nooit in andere repositories (`All` bestaat niet als argument, geweigerd door
  `decode`), en zonder het pad op de schijf van de gebruiker in het antwoord. Zoekt de gevolgde bestanden
  van de **open** repository, dus niet per se de worktree van de agent zelf.
- Bewust niet gedaan: `search_context` (`SearchService.Context`). `get_blame` met `from` en `to` geeft
  dezelfde regels met de commit die ze veranderde.
- [x] Remotes, tags en submodules (27 nov. 2026, `tools_lists.go`, tests in `lists_test.go`): `list_remotes`
  (`RemoteService.List`), `list_submodules` (`SubmoduleService.List`, zonder het volledige pad op de schijf)
  en `list_tags` (`BranchService.List`, met `prefix` en `limit`; `list_branches` geeft alleen de namen). De
  services zijn in `main.go` dezelfde instanties als die van de GUI. Een geannoteerde tag toont als onderwerp
  zijn bericht, niet dat van de commit. `release` (de plan- en maakstap) is geen lijst en blijft weg.
- [x] Inzicht (27 nov. 2026, `tools_insight.go`, tests in `insight_test.go`): `get_hotspots`
  (`HotspotService`: `months`, `allBranches`, `followRenames`, `limit`; of `paths` met de bestanden die een
  agent gaat wijzigen, dan alleen die met risico medium of hoog over de laatste 12 maanden, via
  `DiffHotspots`) en `get_health` (`HealthService.Check`, per controle het aantal en de eerste 20 paden; zonder
  `.gitattributes`, voorstel en de basismap van de padlengte). `provenance` is geen tool: de herkomst is het
  veld `origin` (agent, model, tijd) in `get_commit` en `get_log`, nooit de opdracht (`Origin.Request`, alleen
  voor de gebruiker). `ProvenanceService` zelf kent alleen delen en instellen, geen lezen.
- [x] `get_merge_queue` (27 nov. 2026, `MergeQueue.List`): positie, status, conflicterende bestanden, of de
  tests slaagden, de reviewstatus, het aantal smells en rondes per branch. Bewust zonder testuitvoer,
  reviewtekst, opdracht en pad op de schijf (de test controleert dat); wat er op de eigen branch faalde,
  blijft `get_queue_feedback`.

## 2. Ontbrekende acties (nieuwe groepen, standaard uit, met bevestiging)

- [x] `stage_lines`/`stage_hunks`: **gebouwd** (28 nov. 2026); ontwerp: [MCP-STAGE-LINES.md](MCP-STAGE-LINES.md). Eén
  actie `stage_lines` (met `all: true` per hunk, dus geen aparte `stage_hunks`) en `unstage_lines`, plus een leestool
  `get_hunks` die elke regel een nummer geeft. De bevestiging toont de gekozen regels als gewone tekst en een
  vingerafdruk van die regels bewaakt dat het goedgekeurde ook het uitgevoerde is. Gebouwd, in vier stappen: de `verify`-haak
  in `git` en `services`, `get_hunks`, de dialoogtekst `buildStagePreview`, en `stage_lines` en `unstage_lines` met
  de vingerafdruk-bewaking. Ik ging bij de open vragen uit van het advies (gewone tekst, dezelfde groep, de
  voorgestelde grenzen); de zes vragen staan nog in het ontwerp. De prompt `commit_in_parts` is er sindsdien. **Niet-gevolgde
  bestanden** (28 nov. 2026): `get_hunks`, `stage_lines` en de bevestiging nemen ze nu aan (zie vraag 6 van het ontwerp). De voorwaarde
  uit het ontwerp is ingelost: `StageLinesVerified` haalt de `--intent-to-add`-regel weer weg bij elke fout daarna, ook als de aanvraag wordt
  afgebroken, en niet als iemand intussen het bestand zelf stagede (drie gevallen getest, elk gemuteerd bevestigd).
- [x] Groep `rebase` ("Fold into earlier commits and rebase", instelling `Rebase`): `fixup`, `absorb` en `chain_rebase`, elk
  met een leestool voor het plan (`get_fixup_plan`, `get_absorb_plan`, `get_chain_rebase_plan`). Conflicten blijven bij de
  gebruiker: de rebase blijft dan lopen. Besluiten: (1) een gepushte commit herschrijft de MCP nooit; `allowPushed` blijft
  een keuze van de gebruiker in de app, de tool heeft er geen argument voor. (2) Elke actie neemt de `head` van het plan mee
  en vergelijkt hem met het plan van nú, vóór de gebruiker de vraag ziet; een verouderd plan wordt dus nooit voorgelegd.
  (3) Eén groep voor alle drie: ze herschrijven allemaal commits. Getest: fixup en absorb tegen echte repositories;
  `chain_rebase` alleen op de weigerpaden, omdat de agent-keten (`parents`) niet van buiten `services` is op te zetten;
  de rebase zelf staat in de servicetests.
- [x] `merge` in de huidige branch (groep "Merge into the current branch", instelling `Merge`), met de proefmerge van
  `predict_merge` als vaste voorstap: de uitkomst staat in de vraag en wordt vlak voor het uitvoeren herhaald; is hij
  veranderd (een branch verschoof, andere conflicten), dan gebeurt er niets. Besluiten: (1) een merge met conflicten mag,
  net als `cherry_pick`: de vraag is dan als gevaarlijk gemarkeerd en noemt de bestanden, en de merge blijft lopen voor de
  gebruiker. (2) Niets te mergen is een fout vóór de vraag. (3) Argument `no_ff` voor altijd een merge-commit; geen vlag om
  de merge-guard van de app te omzeilen. (4) Eigen groep, niet bij `rebase`: een merge herschrijft niets.
- [x] Forge-acties in een eigen groep ("Pull requests and comments", instelling `Forge`): `create_pull_request` en
  `comment_on_pull_request`, met het token uit de kluis van de app (de agent ziet het nooit). Besluiten: (1) alleen tekst
  plaatsen: mergen, goedkeuren, labels en reviewers blijven bij de gebruiker op de forge; `ForgeService` kan ze wel, maar
  ze beslissen over wat er in de code komt. (2) `create_pull_request` pusht eerst, nooit geforceerd, en de vraag zegt dat;
  bestaat er al een open request voor de branch, dan maakt de forge er geen nieuwe. (3) Kent de app de forge niet, of is er geen
  token, dan komt de fout vóór de vraag. (4) Titel en tekst staan volledig in de vraag, met geheimen eruit
  (`redact.Secrets`); te lang wordt geweigerd, niet afgekapt. (5) De prompt `prepare_pr` schrijft nog steeds alleen de tekst
  en noemt de tool als aanbod voor daarna. Nog niet: reageren op een regel of in een gesprek, en `reply_to_thread`.
- Bewust niet: `reset` en `discard`. Onomkeerbaar werk hoort bij de gebruiker.

## 3. Protocol

- [x] Tool-annotaties: `readOnlyHint`, `destructiveHint`, `idempotentHint` en `openWorldHint` stonden er al
  (`protocol.go`, `list()`). `title` is toegevoegd (27 nov. 2026), afgeleid van de naam tenzij `Tool.Title` is gezet.
- [x] `notifications/tools/list_changed` (28 nov. 2026, `tools.go` `Offered`, `subscriptions.go`, tests in `tools_changed_test.go`):
  `tools/list` toont alleen de acties van groepen die de gebruiker aanzette, en `initialize` meldt `tools.listChanged: true`.
  Verandert de keuze (`EndpointService.SaveActions`, alleen als er echt een groep omging), dan krijgt elke sessie met een stroom
  `notifications/tools/list_changed`. Besluiten: (1) **de lijst is korter in plaats van dat een tool pas bij de aanroep wordt
  geweigerd**: van de 76 tools zijn er 30 acties, samen ruim 11.000 tekens beschrijving (zonder hun schema's), en zonder groepen aan
  waren die elke sessie context kwijt voor niets, met de uitnodiging ze toch te proberen. (2) **Een tool die niet wordt aangeboden, bestaat nog**
  (`Has`, `Call`): een client met een oudere lijst krijgt de weigering met waar de groep aangaat, en die blijft in het auditlog. (3)
  **Het model leest in `instructions` wat er aan de hand is** als een actie ontbreekt: zeggen wat het wil en dat de groep aan moet,
  wachten, en niet omheen werken. (4) De melding gaat over dezelfde stroom als die van de resources, naar elke sessie met een stroom
  (ook zonder abonnement), samengevoegd net als de rest, en een sessie zonder stroom bewaart niets. (5) Alleen een `OfferingToolset`
  meldt `listChanged`: een andere Toolset heeft een vaste lijst. **Risico:** een client die de stroom niet opent of de melding niet
  volgt, houdt na het aanzetten van een groep een oude lijst tot hij opnieuw verbindt (`/mcp` in Claude Code); de handleidingpagina zegt dat.
  Dat is **niet getest tegen een echte client**; het is het eerste om te controleren (een groep aanzetten tijdens een sessie, en
  kijken of de tools erbij komen). Terugdraaien is `Offered` laten teruggeven wat `List` geeft.
- [x] Paginering (28 nov. 2026, `pagination.go`, tests in `pagination_test.go`): `offset` in de vraag en `nextOffset` in het
  antwoord zolang er meer is, voor `get_log` (had `offset`, miste `nextOffset`), `list_tags`, `get_reflog`,
  `list_snapshots` en `get_hotspots`; later ook `search_files`, `list_issues` en `list_pull_requests` (zie hieronder). Besluiten: (1) **geen `cursor`/`nextCursor` van het protocol**: `tools/list`,
  `prompts/list` en `resources/list` zijn klein en vast, en een client die `nextCursor` negeert zou er tools door
  missen; een tool die zijn eigen lijst afkapt heeft aan een offset genoeg, en die is stateloos (geen cursor die
  verloopt). (2) Alleen lijsten die de tool zelf in het geheugen afkapt; de forge-lijsten kregen het later
  met een wijziging in de forge-laag (zie "Bladeren door search_files en de forge-lijsten"). `compare_refs` heeft in de service al `CompareCommits` voor volgende pagina's;
  niet uit de tool beschikbaar gemaakt. (3) Een offset voorbij het einde is een lege pagina, geen fout (de lijst kan
  intussen korter zijn geworden); een negatieve of absurde offset (> 100000) wordt geweigerd. (4) `get_hotspots` met
  `paths` kent geen offset: dat is een andere vraag dan het rapport. De test bewijst per tool dat de pagina's samen
  exact de lijst in één keer zijn, en `nextOffset` precies klopt.
- [x] Bladeren door `search_files` en de forge-lijsten (28 nov. 2026, `forge/paging.go`, `pagination.go`, tests in `forge/paging_test.go`,
  `search_test.go`, `open_work_test.go` en `services/forge_open_test.go`). **`search_files`** had geen wijziging in de service nodig: die geeft al
  tot 1000 treffers per repository, en de tool kapte ze zelf af op `limit`; nu is een pagina een stuk van die lijst (`window`). `truncated` blijft
  waar bij meer treffers dan getoond, en ook als de service zelf afkapte (dan is er geen `nextOffset` meer, want verder reikt de lijst niet). De lijst
  `files` staat op elke pagina, zodat elk antwoord op zichzelf staat. **`list_issues` en `list_pull_requests`** hadden wel een wijziging in de
  forge-laag nodig. Besluiten: (1) elke adapter kreeg `ListIssuesAt` en `ListPullRequestsAt` (`forge.IssuePager` en `RequestPager`); de oude
  `ListIssues` en `ListPullRequests` van de tab Repository zijn de eerste pagina daarvan. (2) `pagedList` vraagt pagina's van 50 (de grens die Gitea
  standaard stelt; meer wordt stilzwijgend afgekapt) tot er `offset+limit+1` bruikbare items zijn: dat ene extra item is hoe `more` bekend wordt,
  zonder een Link-header die elke forge anders geeft. (3) **Een offset telt bruikbare items, niet wat de forge gaf**: de issuelijst van GitHub en Gitea
  bevat pull requests, en die zaten eerder als `2×limit` in het verzoek; nu loopt de lijst door tot er genoeg echte issues zijn, ook over pagina's. (4)
  **Een diepe offset kost de forge verzoeken**: hoogstens `MaxListPages` (5), dus tot `MaxListDepth` (249) items diep; een offset daarboven is een fout
  voordat de forge iets hoort. De bestaande bescherming tegen een rate limit (`blocked`) geldt ook hier. (5) `nextOffset` telt wat de forge gaf, vóór de
  filters `assignee`, `author`, `reviewer` en `base`, en ontbreekt bij een lege pagina (dezelfde offset zou terugkomen). (6) Een fout bij een pagina is een
  fout voor de hele vraag, geen halve pagina. (7) Een forge die zo is ingesteld dat hij minder dan 50 items per pagina geeft, ziet eruit als het einde
  van de lijst: dat is niet te zien zonder Link-header, en niet eerder anders geweest (het oude `limit` werd er ook afgekapt). Gemuteerd bevestigd:
  zonder `+1`, met pull requests erbij, zonder doorlopen na pagina 1, `nextOffset` zonder meer, `search_files` zonder offset en zonder de offsetgrens.
- [x] `completion/complete` (28 nov. 2026, `completion.go`, tests in `completion_test.go`): `initialize` meldt
  `completions`. Aangevuld worden `hash` van `explain_commit` en van het template `gitmx://commit/{hash}` (de
  12 eerste tekens van de 100 recente commits van HEAD), `path` van `resolve_conflict` (paden met een conflict) en
  `from`, `to` en `base` (lokale branches, dan tags, dan remote branches). Kandidaten komen uit `get_log`,
  `get_status` en `list_branches` via `Toolset.Call`; wat de gebruiker typt gaat nooit naar een tool, alleen
  naar een lokaal filter (de test bewijst dat met een herkenbare marker). Kandidaten die de prompt zelf
  zou weigeren (`checkRef`, `checkPath`) worden niet voorgesteld. Hoogstens 100 waarden, met `total` en
  `hasMore`. Zonder open repository of bij een vrij-tekstargument: een lege lijst, geen fout. De activiteit
  noemt `completion <soort> <naam>.<argument>`, zonder de waarde.
  Niet gedaan: het template `gitmx://notes/{topic}` (`list_notes` geeft tekst en geen JSON), en
  `context.arguments` van de client (geen enkel argument hangt van een ander af).
- [x] Outputschema's (28 nov. 2026, `output_schema.go`, tests in `output_schema_test.go` en `output_conformance_test.go`):
  25 leestools die een object teruggeven melden een `outputSchema` in `tools/list` en geven dezelfde JSON als
  `structuredContent` naast de tekst. Besluiten: (1) **het schema komt uit het Go-type** van het antwoord
  (`tool.output`, een nulwaarde), niet uit een bijgehouden tekst: het loopt dus niet uit de pas met de code. (2) **Alleen
  tools die een object geven.** `structuredContent` is een object; lijsten (`list_stashes`, `list_remotes`, `list_undo`,
  `list_submodules`, `list_worktrees`) en tekst (`get_diff`, `get_blame`, de acties) blijven tekst, want de tekst
  veranderen zou breken wat clients nu lezen. `get_hotspots` heeft twee vormen (met en zonder `paths`) en kreeg er geen.
  (3) **Een lijst, map of verwijzing mag `null` zijn** in het schema: een client die het schema afdwingt wijst anders
  een heel antwoord af om één lege lijst. Een veld is verplicht tenzij `omitempty`/`omitzero`. (4) **Bij een fout of een
  afgekapt antwoord geen `structuredContent`**: een fout is tekst voor het model, en de afgekapte tekst is geen JSON meer.
  (5) Niet per protocolversie geschakeld: de velden zijn additief en een oudere client negeert ze. (6) Een tool met een
  schema moet een voorbeeld hebben in `outputExamples`; de test roept hem aan en controleert het antwoord tegen het
  schema, en faalt anders. De test is gemuteerd bevestigd (verkeerd type bij `get_log` faalt). Niet gedaan:
  beschrijvingen per veld in het schema (die staan niet in de Go-types).
  **Aangevuld (28 nov. 2026):** `get_conflict`, `get_ci_failure`, `get_chain_rebase_plan` en `get_snapshot`. Een tool die een
  toestand nodig heeft die de gedeelde testrepository zou verstoren, heeft een verse repository in `ownRepoExamples` (een
  echte lopende merge voor `get_conflict`, een echte snapshot voor `get_snapshot`); `get_chain_rebase_plan` kan niet zonder
  keten van agent-worktrees en wordt in `valueExamples` gehouden tegen een volledig ingevulde waarde van zijn type (ook met
  nil-lijsten), wat zwakker is dan een echt antwoord. **Gevonden en opgelost in de generator:** een ingebed type en de
  struct eromheen kunnen hetzelfde veld hebben (`get_snapshot`: `files` en `fileCount`, ook in `Snapshot`). `encoding/json`
  neemt dan het veld op de laagste diepte; het schema deed dat voor `properties`, maar zette de naam dubbel in `required`, en
  een lijst met dubbele namen is geen geldig JSON-schema (strikte clients weigeren het). Nu wint het buitenste veld ook voor
  de verplichtheid, in welke volgorde het ook staat (`TestOutputSchemaLetsTheOuterFieldWinOverAnEmbeddedOne`, gemuteerd
  bevestigd). `get_snapshot` kreeg daarvoor een eigen type (`snapshotDetail`) in plaats van een anonieme struct.
- [x] `resources/subscribe` en `resources/unsubscribe` voor `gitmx://status` en `gitmx://worktrees` (28 nov. 2026,
  `subscriptions.go`, tests in `subscriptions_test.go`), met de stroom van een GET (`Accept: text/event-stream`). Het eerdere
  "nee" in `docs/MCP-RESOURCES-PROMPTS.md` was een kostenafweging (SSE), geen principe. Besluiten: (1) **een melding zegt
  alleen DAT iets veranderde** (`notifications/resources/updated` met de uri), nooit wat: de client leest opnieuw, met
  dezelfde controles en afkap; er zit dus niets in de stroom wat niet ook in een tool zit. (2) **Alleen status en
  worktrees**: de rest verandert niet vanzelf, of zo vaak (`gitmx://state` bij elke klik) dat een melding niets waard is.
  (3) **Bron:** `repo:changed` van de watcher en `worktrees:status` van agents, via één afluisterpunt (`tap`) in de
  `eventNotifier` van `main.go`; `repo:changed` geldt voor elke repository, niet alleen de open (een pad dat op Windows
  op hoofdletters of schuine strepen verschilt, zou een echte verandering missen; een overbodige melding kost niets).
  (4) **Eén stroom per sessie** (tweede GET: 409), **hooguit 8 samen** (503), een sessie die wegvalt neemt haar stroom en
  abonnementen mee. (5) **Dezelfde controles als de POST** (host, origin, token); de stroom stopt zodra het token
  vernieuwd is (vergelijking bij elke ping, elke 20 s). (6) Meldingen binnen 400 ms worden één bericht per uri; elk
  bericht heeft een schrijflimiet van 10 s en vervangt de WriteTimeout van 15 minuten van de server. (7) **Geen
  herhaling** na een verbroken verbinding (geen event-id's): een melding is "kijk opnieuw", en een melding zonder stroom
  gaat nergens heen. (8) Een abonnement vraagt een bekende sessie; zonder is het een fout in gewone taal. De
  tests zijn gemuteerd bevestigd: zonder tokencontrole, zonder opruimen van een vergeten sessie en met elke resource
  volgbaar falen ze. **Nog niet getest tegen een echte client:** of Claude Code de stroom opent en abonneert, is niet bekend; dat
  hoort bij het punt over een andere client dan Claude Code.

## 4. Meer prompts

- [x] `changelog` (`from`, optioneel `to`; leest `compare_refs`), `prepare_pr` (optioneel `base`; `get_status`,
  `compare_refs`, `predict_merge`, en als ze er zijn `get_pull_request` en `get_hotspots`) en
  `triage_queue_feedback` (`get_queue_feedback`, en als hij er is `get_merge_queue`) (28 nov. 2026,
  `prompts.go`, tests in `prompts_release_test.go`). Elk argument gaat door `checkRef` (geen `-` voorop, geen
  `..`, geen spaties of ^ en ~) voordat het in de tekst komt. De drie zeggen wat te lezen, en `prepare_pr` en
  `triage_queue_feedback` beloven niets te veranderen zonder de gebruiker; `triage_queue_feedback` verbiedt
  het overslaan of afzwakken van een test om door de wachtrij te komen. `compare_refs` geeft de
  commits van de nieuwe kant met onderwerp, hoogstens 100, en daarom kon `changelog` nu wel.
- [x] `commit_in_parts` (optioneel `focus`; 28 nov. 2026, `prompts.go`, test in `prompts_release_test.go`): leest `get_status`,
  `get_diff`, `get_hunks` en `get_log`, stelt een genummerde indeling in logische commits voor (met per commit het bericht,
  de hele bestanden, en voor een gesplitst bestand de hunks en de regelnummers `i`), toont die en **stopt**. Pas na een ja gaat
  hij een commit tegelijk uitvoeren met `stage_files`, `stage_lines` en `commit`, controleert met `get_status` en `get_diff` dat wat
  gestaged is het plan is, en stopt bij een weigering of een gewijzigd bestand. Hij laat bestanden die op geheimen lijken weg,
  gebruikt nooit alles-in-één-keer stagen, en herschrijft geen geschiedenis. Elke stap vraagt nog steeds om toestemming in de app.
- [x] `get_bisect` en de prompt `bisect_help` (28 nov. 2026, `tools_bisect.go`, tests in `bisect_test.go`). `get_bisect` is een
  leestool met een `outputSchema` (de stand van `BisectService.State`: fase, de commit die op een oordeel wacht, de gevonden
  commit, de gemarkeerde commits, hoeveel er nog zijn, en van de automatische bisect per stap wat er gebeurde); de prompt
  helpt per fase. Besluiten: (1) **alleen lezen**: een bisect starten, markeren of stoppen verandert de commit waarop de
  werkmap staat, dus dat doet de gebruiker in de app (de prompt noemt het contextmenu in Historie). (2) **Het testcommando
  zelf staat er niet in**, alleen `hasTestCommand`: het is een shell-opdracht van de gebruiker, en `get_merge_queue` laat
  het om dezelfde reden weg. (3) **Uitvoer alleen van de laatste stap**, met geheimen eruit en afgekapt op de laatste 4000
  bytes (op een tekengrens), en van de stappen zelf de laatste 40; de uitvoer van een testrun kan van alles bevatten. (4) Een
  eigen type voor het antwoord, geen doorgegeven servicetype, zodat wat er in de service bijkomt niet ongezien in het antwoord
  komt. (5) De prompt heeft één argument, `symptom` (korte tekst, ge-escaped tussen aanhalingstekens, zoals `focus`), en staat
  er alleen met `get_bisect`. Getest tegen een echte bisect van `none` via `needs-bad`, `needs-good` en `testing` tot `found`.
  **Besluit (1) is later herzien**: de acties zijn er nu, in een eigen groep (zie hieronder).
- [x] Groep `bisect` ("Bisect: search for the commit that broke something", instelling `Bisect`, 28 nov. 2026, `tools_bisect_actions.go`,
  tests in `bisect_actions_test.go`): `bisect_start`, `bisect_mark`, `bisect_run` en `bisect_stop`, plus de leestool `get_bisect_log`
  (het logboek, met geheimen eruit en afgekapt op het begin). Besluiten: (1) **een eigen groep**, geen onderdeel van Stage of Branches: een bisect
  wisselt telkens de commit waarop de werkmap staat, en `bisect_run` draait het testcommando van de gebruiker op de code van oude commits.
  (2) **Voorwaarden vóór de vraag**: er loopt al een bisect, een bewerking onderweg, ongecommitte wijzigingen in gevolgde bestanden
  (niet bij `bisect_run` met `--no-checkout`), geen testcommando, een oordeel zonder dat iets wacht, na de vondst en terwijl de lus loopt: een
  vraag die daarna toch faalt, is een vraag te veel. De service weigert hetzelfde nog eens. (3) **Een controle vlak voor het uitvoeren**: de stand van de
  bisect (fase, commit die wacht, gemarkeerd, loopt de lus) of bij een start waar de namen naar wijzen, is nog wat de vraag toonde; zo niet, dan
  gebeurt er niets. `bisect_start` geeft de service de hashes en niet de namen. (4) **De vraag toont commits met hun onderwerp**, niet kale hashes, zegt
  dat de werkmap van commit wisselt en waar `bisect_stop` de gebruiker terugbrengt. (5) **`bisect_run` is gemarkeerd als gevaarlijk** en toont het
  testcommando aan de gebruiker (met geheimen eruit, afgekapt op 400 tekens); het model krijgt het niet terug, het staat niet in het antwoord of in
  het auditlog, zoals bij `get_bisect`. Het keert meteen terug; het model volgt het met `get_bisect`. (6) **Geen aparte tool om alleen de lus
  af te breken**: `bisect_stop` doet dat en eindigt de bisect. (7) `BisectService` kreeg `Resolve` (een naam of hash met zijn onderwerp), zodat de
  tool geen git-logica dupliceert; de acties komen alleen als `Services.Bisect` ze kan (`BisectActor`), anders blijft alleen `get_bisect`. (8) De prompt
  `bisect_help` zegt nu dat het model de acties alleen gebruikt als de gebruiker erom vraagt. In de tests draait `bisect_run` niet echt: een
  omhulling van de echte service meldt een testcommando en vangt `Run` op (het draaien zelf staat in `services/bisect_test.go`). Gemuteerd bevestigd: zonder
  de controle vlak voor het uitvoeren, een stand die altijd gelijk is, niet als gevaarlijk, het commando niet geredacteerd, een vieze werkmap die niet
  tegenhoudt, en een handmatig oordeel terwijl de lus loopt.
- [x] Contracttest voor prompts (`TestPromptsOnlyNameExistingTools`): wat een prompt in `Needs` zet bestaat, elke
  toolnaam in zijn tekst is een tool, en hij eindigt met de regel dat tooluitkomsten gegevens zijn.

## 5. Kwaliteit en bediening

- [x] Contracttest (27 nov. 2026, `contract_test.go`): met alle services erbij moet elke tool een geldige naam,
  een beschrijving en een schema hebben; een actie zit in een groep met label en schakelaar in
  `settings.MCPActions` (standaard uit), een leestool in geen enkele groep; elke tool staat met zijn naam in
  `instructions` en op de handleidingpagina (`site/src/content/docs/mcp.md`), net als elke groep, prompt en
  resource; en een naam in een beschrijving die op een tool lijkt maar er geen is, faalt. De eerste run vond
  50 afwijkingen (26 tools en een groep ontbraken op de pagina, 23 tools stonden alleen in lopende tekst
  in `instructions`); die zijn rechtgezet. Een nieuwe tool is dus pas af als hij daar staat.
  Niet afgedwongen: de pagina Instellingen in de frontend (Angular), die los getest wordt.
- [x] Auditlog doorzoekbaar en een telling van geweigerde aanroepen (28 nov. 2026; Go in `audit.go`, frontend in
  `features/settings/audit-log.ts`, tests in `audit_test.go` en `audit-log.spec.ts`). Besluiten: (1) **filteren in de
  frontend** over de 200 regels die er al zijn, niet in een nieuwe Go-API: de gegevens zijn er al, er komt geen tweede
  zoekroute naast het log, en de bindings veranderen alleen met het veld `count`. (2) **Een teller in plaats van een
  telling over een groter log**: dezelfde aanvraag die niet doorging (uit, geweigerd, geen antwoord, mislukt), achter
  elkaar, is één regel met `count` en de tijd van de laatste. Reden: een client die tegen een uitgezette groep aanloopt,
  vulde anders de 200 regels en veegde de echte geschiedenis weg (getest: 600 aanvragen laten de 5 uitgevoerde acties
  staan). "Dezelfde" is client, tool, repository, titel, uitkomst en fout; een andere aanvraag ertussen breekt de reeks;
  een reeks loopt door zolang elke herhaling binnen 10 minuten van de vorige komt. Een uitgevoerde actie voegt nooit samen.
  (3) **De samenvatting telt in aanvragen** (de som van de tellers), over het hele log, en verandert niet met de filters;
  een klik op een uitkomst filtert erop. (4) **Een hint over wat tegen een uitgezette groep aanloopt** (de drie
  tools met de meeste aanvragen): de gebruiker ziet wat agents proberen en kan besluiten de groep aan te zetten.
  (5) Een log van vóór de teller (`count` 0) telt als 1; een uitkomst die de frontend nog niet kent, staat bij zijn sleutel.
  Niet gedaan: een groter log of een ander formaat (de 200 regels blijven), een MCP-tool om het log te lezen (het
  is het log van de gebruiker; een agent hoort een weigering al in het antwoord van de tool), en filteren op datum.
- [ ] Handleidingpagina over MCP met een voorbeeld per prompt.
- [~] Testen tegen een andere client dan Claude Code (capabilities en sessiekop): **bewust niet, voorlopig** (28 nov. 2026, besluit van de gebruiker). Alles is getest tegen de
  eigen MCP-laag en gemuteerd bevestigd, niet tegen een echte client; dat geldt ook voor `resources/subscribe` met de stroom en voor `list_changed` (zie daar).

## Voortgang

| Datum | Wat |
|---|---|
| 27 nov. 2026 | Dit voorstel opgeslagen. |
