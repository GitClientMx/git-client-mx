# git-client-mx — roadmap na de MVP

Suggesties van 14 nov. 2026, op volgorde van wat het meest oplevert. De eerste drie gaan over
vastlopen en veilig werken: daar liep het in de praktijk het eerst op vast. Wat af is, staat
ook in [PLAN.md](PLAN.md) onder de mijlpalen.

| # | Onderdeel | Status |
|---|---|---|
| 1 | Stash in de app | Klaar (14 nov. 2026) |
| 2 | Ongedaan maken voor elke actie | Klaar (14 nov. 2026) |
| 3 | Acties op commits in Historie | Klaar (14 nov. 2026) |
| 4 | Commitbericht laten voorstellen door Claude | Klaar (14 nov. 2026) |
| 5 | Claude in de merge-editor | Klaar (14 nov. 2026) |
| 6 | Review van gestagede wijzigingen door Claude | Klaar (14 nov. 2026) |
| 7 | Bestandshistorie en blame | Klaar (14 nov. 2026) |
| 8 | Diff op woordniveau, witruimte negeren, afbeeldingen | Klaar (14 nov. 2026) |
| 9 | Vanzelf ophalen | Klaar (14 nov. 2026) |
| 10 | Command palette en sneltoetsen | Klaar (14 nov. 2026) |
| 11 | Meerdere repositories in tabs | Klaar (14 nov. 2026) |
| 12 | CI op Codeberg | Klaar (14 nov. 2026); sinds 23 nov. 2026 op de eigen runner in plaats van `codeberg-medium` |
| 13 | End-to-end-tests met Playwright | Klaar (14 nov. 2026) |
| 14 | Installer, auto-update en code signing | Klaar (14 nov. 2026), releases sinds v0.2.0 (14 nov.); een certificaat is aan jou |
| 15 | Credentials en identiteit | Klaar (17 nov. 2026) |
| 16 | Agent-cockpit: worktrees en parallelle agents | Klaar (18 nov. 2026) |
| 17 | MCP uitbreiden: meer lezen, daarna nieuwe actiegroepen | Fase 1, 2 en 3A klaar (18 nov. 2026); resources open |
| 18 | Blame met de vraag: waarom een agent een regel schreef | Klaar (18 nov. 2026); meepushen alleen bij Release… als de gebruiker het kiest (20 nov.) |
| 19 | Botsingen tussen agents voorkomen, op ongecommit werk | Klaar (18 nov. 2026) |
| 20 | Lokale merge-wachtrij voor agents | Klaar (18 nov. 2026) |
| 21 | Agent-smells in de merge-wachtrij | Klaar (18 nov. 2026); agents lezen ze via 22; oordeel van Claude per smell (26 nov. 2026) |
| 22 | De wachtrij laat de agent zijn fout herstellen | Klaar (18 nov. 2026); een agent buiten de app krijgt niets vanzelf |
| 23 | Best-of-N: één taak, meerdere agents | Klaar (18 nov. 2026) |
| 24 | Merge-dossier per agent-branch | Klaar (18 nov. 2026), met de agent-smells van 21; release-notes ook (19 nov. 2026), en de vragen van agents erin als de gebruiker het kiest (20 nov.); agents lezen het dossier van hun eigen branch via `get_merge_dossier` (20 nov.) |
| 25 | Grenzen voor agents per repository | Klaar (18 nov. 2026), met een vinkje in het merge-dossier van 24 |
| 26 | De forge in de app: CI-status, pull/merge requests en releases, herkend aan de remote | Klaar (fase 1 tot 3, 18 en 19 nov. 2026); tokens per host, klik op CI, bestaande request, concept/labels/reviewers, de release-pagina en de lijst van je repositories (20 nov.); Azure en een release zonder tag-workflow: *Won't do* (20 nov. 2026); Bitbucket Cloud weer wel gepland (1 dec. 2026), zie [bitbucket/](bitbucket/README.md) |
| 27 | Clone en init vanuit de app | Klaar (19 nov. 2026), ook de lijst van je repositories bij een forge (20 nov.) |
| 28 | Twee refs vergelijken | Klaar (19 nov. 2026); MCP-tool `compare_refs` en vanzelf verversen ook |
| 29 | Reflog als Lost & found | Klaar (19 nov. 2026), ook de HEAD van andere worktrees (20 nov.) |
| 30 | Vangnet: snapshots van ongecommit werk | Klaar (19 nov. 2026), ook de andere worktrees van open repositories en één snapshot weggooien; Restore zet de index niet terug (bewust) |
| 31 | Windows-dokter | Klaar (19 nov. 2026); NFC/NFD, renormaliseren en automatisch bij openen (20 nov.), en Ongedaan maken voor long paths en `.gitattributes` |
| 32 | Geschiedenis van regels (`git log -L`) | Klaar (19 nov. 2026); teller van gevonden commits tijdens het zoeken (26 nov. 2026) |
| 33 | Zoeken in de inhoud van wijzigingen (`-S`/`-G`) | Klaar (19 nov. 2026), ook via de MCP-server (`get_log`); één bestand wordt over hernoemingen heen gevolgd (nagekeken en getest, 20 nov.) |
| 34 | Slimmere Blame | Klaar (19 nov. 2026), de keuzes ook in MCP (`get_blame`) |
| 35 | Interactieve rebase als editor | Klaar (19 nov. 2026) |
| 36 | Bisect met knoppen | Klaar (19 nov. 2026), ook het logboek bewaren (20 nov.) en testen bij --no-checkout |
| 37 | Ondertekende commits | Klaar (19 nov. 2026), ook ondertekende tags en GPG/X.509 instellen (20 nov.); de signing key bij de forge zetten komt met 26; na een mislukte ondertekening bij een revert opnieuw proberen of weggooien (20 nov.) |
| 38 | macOS en Linux als volwaardige platforms | *Won't do* (20 nov. 2026): de komende maanden niet; een eigen project |
| 39 | Submodules en LFS | Klaar (19 nov. 2026), ook LFS-locks, pull en push; de commits tussen oud en nieuw in de diff; geneste submodules (20 nov.) |

## Sluit aan op waar je vastloopt

### 1. Stash in de app

Een weergave **Stashes** met de lijst (bericht, branch, wanneer), de bestanden en de diff van een
stash, en **Toepassen**, **Toepassen en weggooien** en **Weggooien**. Bij Wijzigingen een knop
**Opbergen**, met een bericht en de keuze om niet-gevolgde bestanden mee te nemen.

Het belangrijkste: bij de fout "je lokale wijzigingen zouden overschreven worden" (wisselen van
branch, merge, rebase, pull) een knop **Opbergen en opnieuw proberen**. De app bergt de
wijzigingen op, doet de actie opnieuw en zet ze terug. Stopt de actie voor conflicten, dan blijft
de stash staan en meldt de app dat hij klaarstaat om terug te zetten. Zo lost het meest
voorkomende vastloopprobleem zich op zonder Claude en zonder tokens.

### 2. Ongedaan maken voor elke actie

Het herstelpunt van de assistent (`internal/assistant/restore.go`) breder inzetten: na een
commit, amend, weggooien, reset, het verwijderen van een branch of een merge een melding met
**Ongedaan maken**, en een menu met de herstelpunten van de laatste tijd.

### 3. Acties op commits in Historie

Historie is nu alleen om te lezen. Een rechtermuismenu op een commit: branch of tag hier maken,
cherry-pick, revert, checkout, en reset (soft, mixed of hard, met uitleg wat er verloren gaat).

## Claude verder benutten

### 4. Commitbericht laten voorstellen

Een knop bij het commitbericht: Claude leest de gestagede diff en stelt een bericht voor in de
stijl van de repository. Eén aanroep, goedkoop met Haiku.

### 5. Claude in de merge-editor

Per conflictblok een voorstel met uitleg, dat de gebruiker overneemt of aanpast.

### 6. Review van gestagede wijzigingen

Vlak voor het committen: Claude kijkt de gestagede diff na op fouten, vergeten debugcode en
geheimen.

## Dagelijks gemak

### 7. Bestandshistorie en blame

Vanuit Wijzigingen en Historie: alle commits van één bestand, en per regel wie hem het laatst
veranderde.

### 8. Betere diff

Verschillen op woordniveau binnen een regel, witruimte negeren, en afbeeldingen naast elkaar.

### 9. Vanzelf ophalen

Elke paar minuten een fetch op de achtergrond, zodat ↓n in de top bar klopt zonder op Ophalen te
drukken.

### 10. Command palette en sneltoetsen

Ctrl+K voor alle acties en repositories, en sneltoetsen voor de weergaven en de sync-knoppen.

### 11. Meerdere repositories in tabs

Meer dan één repository tegelijk open, elk in een eigen tab.

## Fundament

### 12. CI op Codeberg

Forgejo Actions of Woodpecker: bij elke push de Go-tests, golangci-lint, Vitest en de build.

Gekozen: Forgejo Actions ([.forgejo/workflows/ci.yml](../.forgejo/workflows/ci.yml)); Woodpecker
op Codeberg vraagt eerst toegang aan. Zie CI in [ONTWIKKELEN.md](ONTWIKKELEN.md).

### 13. End-to-end-tests met Playwright

Tegen de servermodus, met een testrepository in de recente lijst (zie Testen in PLAN.md).

### 14. Installer, auto-update en code signing

Als de app ook naar anderen gaat: een installer, updates vanuit de app, en een ondertekende exe
zodat Windows niet waarschuwt.

Gedaan: een release-workflow bij een tag (NSIS-installer per gebruiker, SHA256SUMS, ondertekenen
als er een certificaat in de secrets staat) en een update-check in de app tegen de releases op
Codeberg. Zie Releases en updates in [ONTWIKKELEN.md](ONTWIKKELEN.md).

### 15. Credentials en identiteit

Opgeslagen HTTPS-logins bekijken, toevoegen (aanmelden of een token) en verwijderen; bij een
geweigerde login opnieuw aanmelden vanuit de fout; SSH-sleutels bekijken en maken; naam en
e-mailadres globaal en per repository. Zie Credentials en identiteit in
[ONTWIKKELEN.md](ONTWIKKELEN.md).

## Wat geen andere git-client heeft

### 16. Agent-cockpit

Claude Code laat agents parallel werken, elk in een eigen worktree. De weergave **Worktrees**
toont ze naast elkaar:
- wat de agent doet (locked betekent dat hij draait, of wat hij via MCP meldt);
- hoe ver hij voor of achter loopt;
- wat hij nog niet committe;
- waar hij met main of met een andere agent zou botsen (met `git merge-tree`).

Vanuit de weergave merge je met een merge-commit, ruim je op (ongecommit werk gaat naar de
prullenbak), en maak je een nieuwe agent-worktree met Claude Code erin. Zie Agent-cockpit in
[ONTWIKKELEN.md](ONTWIKKELEN.md).

Ideeën voor daarna, van dezelfde lijst (18 nov. 2026):
- **Commit-splitser**: Claude verdeelt een rommelige werkmap in logische commits, per hunk of per
  regel, met een herstelpunt ervoor.
- **Vangnet**: stille snapshots van ongecommit werk, ook niet-gevolgde bestanden, als verborgen
  refs, zodat een `reset --hard` of een verkeerde `clean` terug te draaien is. Nu punt 30.
- **Windows-dokter**: te lange paden, namen die alleen in hoofdletters verschillen, apparaatnamen,
  regeleinden zonder `.gitattributes`, grote binaire bestanden zonder LFS. Nu punt 31.

### 17. MCP uitbreiden

De MCP-server (`internal/mcp`, 18 tools, na fase 1 22) ontsluit nog niet alles wat de services kunnen. Plan van
18 nov. 2026, in fasen; een tool erbij is een entry, een `run`-methode en een test, een nieuwe
actiegroep ook een veld in `settings.MCPActions`, `groupLabels`, `allowed()` en de pagina Instellingen.

**Fase 1: lezen** (geen bevestiging, laag risico)
- `list_worktrees`: de cockpit voor een agent, met de status die andere agents meldden en de overlap.
- `list_stashes` en `get_stash` (bestanden, of de diff van één bestand).
- `get_blame`, eventueel voor een regelbereik.
- `get_diff` zonder `path`: een diffstat van alle bestanden (werkmap, `staged` of een `commit`).

Fase 1 is klaar (18 nov. 2026): `list_worktrees`, `list_stashes`, `get_stash`, `get_blame` en de
diffstat van `get_diff` (tests in `TestInspectTools`). De eerste drie bestaan alleen als `Services.Worktrees` en `Services.Stashes`
zijn meegegeven; `main.go` deelt dezelfde instanties met de GUI.

**Fase 2: nieuwe actiegroepen** (standaard uit, met bevestiging en auditlog)
- Groep `stash`: `stash_push`, `stash_apply` (met `pop`) en `stash_drop`. Weggooien kan terug met Undo.
- Groep `history`: `cherry_pick` en `revert`; `reset` blijft weg. Een merge-commit weigeren ze, en bij een
  conflict lost de gebruiker het op in de app, zoals bij `pull`.
- Groep `undo`: `list_undo` (lezen) en `undo_action` met het id uit die lijst; de service weigert als
  het niet meer veilig kan.
- `stage_lines` is niet gedaan: de bevestiging moet dan de regels laten zien. Eerst een ontwerp.

Fase 2 is klaar (18 nov. 2026), met tests in `stash_history_test.go` en de drie groepen op de pagina
Instellingen. 29 tools in totaal.

**Fase 3: prompts en resources** (ontwerp: [MCP-RESOURCES-PROMPTS.md](MCP-RESOURCES-PROMPTS.md), 18 nov. 2026)
- Stap A is klaar (18 nov. 2026): de tekst `instructions` noemt nu alle groepen en leestools, en
  `prompts/list` en `prompts/get` bieden `review_staged`, `suggest_commit_message`, `explain_commit`,
  `summarize_agents` en `resolve_conflict` aan (tests in `prompts_test.go`).
- Stap B, resources, is klaar (27 nov. 2026, voor de notitieresource van F82): `resources/list`, `resources/templates/list` en
  `resources/read` (`internal/mcp/resources.go`, tests in `resources_test.go`). Het ontwerp bleef de uitgangspunten: elke resource is
  één leestool met vaste argumenten, geen schakelaar, geen abonnementen, geen bestandsinhoud.
- Een andere repository dan de open repository lezen: laten liggen, het botst met de keuze in M6
  dat tools geen padparameter hebben.

### 18. Blame met de vraag

Bij een regel van een agent zegt blame nu alleen "Claude, 14:32". Wat je wilt weten, is op welke
vraag hij die regel schreef.

Klaar (18 nov. 2026):
- De MCP-tool `record_intent`: de agent geeft **na** een commit de vraag en in een paar zinnen zijn
  aanpak; de app zet dat als git note (`refs/notes/agents`) bij die commit, standaard de HEAD van
  zijn worktree. Na en niet vóór: vóór de commit is er nog geen hash om de note aan te hangen.
- Historie toont de vraag onder het commitbericht ("Why this commit"); Blame met een icoon bij de
  commit, de vraag in de tooltip en "Why: …" in het rechtsklikmenu. `get_commit` en `get_blame`
  geven hem ook aan agents.
- Via MCP en niet door de transcripts van Claude Code te lezen: dat formaat is intern en kan per
  versie veranderen.
- Notes in plaats van een trailer in het commitbericht: een note kan er later bij, zonder dat de
  hash verandert. Een tweede vraag bij dezelfde commit komt eronder.
- Notes blijven lokaal: git pusht ze alleen op verzoek. De app pusht ze alleen bij **Release…**, als de gebruiker
  het kiest (24); standaard uit, want een vraag kan gevoelig zijn.

### 19. Botsingen tussen agents voorkomen

De cockpit ziet een botsing pas als beide agents committen: `merge-tree` werkt op commits (zie
"Bewust nog niet" bij de cockpit in PLAN.md). Twee agents kunnen zo lang aan hetzelfde bestand
werken voordat iemand het merkt.

Klaar (18 nov. 2026):
- `List` vergelijkt per bestand wat elke worktree raakt: ongecommit in de werkmap, en in eigen
  commits sinds de basis. Botst het en is het aan minstens één kant nog niet gecommit, dan staat
  het in `editing`; met beide kanten gecommit blijft het aan `merge-tree` (Overlaps).
- De cockpit toont het in oranje, in de lijst ("Same file as two right now") en met de bestanden in
  het detailpaneel. Hij kijkt elke 5 seconden opnieuw zolang de weergave open is; een aparte
  watcher op de werkmappen was niet nodig.
- De MCP-leestool `who_edits`: een agent geeft zijn worktree en de bestanden die hij wil aanpassen,
  en hoort wie ze al verandert, met wat die agent meldde. De `instructions` vragen hem dat vooraf.
- Ook de hoofdwerkmap doet mee: werkt de gebruiker zelf in het bestand, dan ziet de agent dat.

### 20. Lokale merge-wachtrij

Meldt een agent `done` (`report_status`), dan zet de app zijn branch klaar om te mergen. Zoals een
merge queue op een forge, maar lokaal.

Klaar (18 nov. 2026), met één afwijking van het idee:
- Geen rebase in de worktree van de agent, maar een proef-merge apart: `merge-tree` en
  `commit-tree` maken de merge-commit die `git merge --no-ff` zou maken, zonder werkmap. Zo blijven
  de branch en de werkmap van de agent onaangeroerd, ook als hij daarna verder werkt.
- Het testcommando draait op die proef-merge, in een tijdelijke worktree, met `CI=true`. Het staat
  per repository in de instellingen van de app, niet in de repository. De review van Claude loopt
  ernaast, als er een API-sleutel is.
- Een kaart per branch in de cockpit: wachten, testen, klaar, conflict of gefaald, met de uitvoer
  van de tests en de bevindingen van Claude.
- Mergen is altijd een klik (met een vraag), één voor één: een fast-forward naar precies de
  geteste merge-commit, met Undo. De rest van de rij begint daarna opnieuw tegen de nieuwe basis.
- In de rij met een knop, of vanzelf als een agent `done` meldt.

## Agents vertrouwen en bijsturen

Suggesties van 18 nov. 2026, na de merge-wachtrij. Ze bouwen op wat er al is en wat andere
clients niet hebben: de MCP-server (de agent praat met de app), de proef-merge in een losse
worktree (de app probeert veilig uit) en git notes (de app legt iets bij een commit vast zonder
de hash te veranderen). Aanrader: eerst 21 en 22, die maken de wachtrij zelf sterker.

### 21. Agent-smells in de merge-wachtrij

Groene tests zeggen weinig als de agent ze groen kreeg door de lat lager te leggen. De wachtrij
zoekt in de diff van de proef-merge (`base..trial`) naar wat daarop wijst, en zet het als
bevindingen op de kaart, naast de testuitslag en de review:
- een overgeslagen of weggehaalde test: `it.skip`, `xit`, `t.Skip`, `markTestSkipped`,
  `->skip()` van Pest, een verwijderd testbestand of een kleiner aantal testfuncties;
- onderdrukte meldingen: `@phpstan-ignore`, nieuwe regels in een PHPStan-baseline,
  `eslint-disable`, `//nolint`, `@ts-ignore`, `# type: ignore`;
- een versoepelde configuratie: een lager PHPStan-level, regels uit `eslint.config.js` of
  `.golangci.yml`, uitsluitingen in `phpunit.xml`;
- bijgewerkte snapshots, en een lege `catch` of `recover`.

Vaste patronen op de toegevoegde regels, dus zonder Claude en zonder tokens; de review van Claude
kan er een oordeel bij geven. Het houdt de merge niet tegen, maar de vraag bij **Merge** noemt
ze. Ook voor agents: een nieuwe leestool voor de wachtrij (MCP heeft er nog geen) geeft ze, en
de `instructions` vragen agents dit niet te doen. Eerste stap: een tabel met patronen per taal in
`internal/services`, met een test per patroon.

Klaar (18 nov. 2026), zonder de leestool voor agents:
- De patronen staan in `internal/services/queue_smells.go`, per taal aan de extensie, met een
  tabeltest per patroon, ook voor wat níét mag tellen (`t.Skipped()`, `pytest.mark.skipif`, een
  `catch` met inhoud). Ze kijken naar `base..trial`, dus alleen naar wat de agent binnenbrengt:
  wat main intussen zelf deed, telt niet. `vendor/`, `node_modules/` en `*.min.js` slaat de app
  over.
- Erbij gekomen: `xdescribe`, `xtest`, `markTestIncomplete`, `pytest.mark.skip`,
  `unittest.skip`, `skipTest`, `@ts-nocheck`, `# noqa`, `except: pass` en een catch die de agent
  leegmaakte (alleen de body weg). Een testbestand dat zo hernoemd is dat het geen test meer is
  (`a_test.go` naar `a_test.go.bak`), telt als verwijderd. In een baseline telt elke nieuwe fout,
  en een `count` die omhooggaat.
- Een lager PHPStan-level is `level: 8` weg en `level: 5` erbij in `phpstan.neon(.dist)`; nieuwe
  `ignoreErrors`-regels en de sleutel `excludePaths` tellen ook, losse paden onder een bestaande
  `excludePaths` niet (daarvoor moet je de neon lezen). In `phpunit.xml(.dist)` telt `<exclude>`.
  Bij `eslint.config.*`, `.eslintrc*` en `.golangci.*` telt elke wijziging, één keer per bestand.
  Een snapshot telt als er regels af gingen; alleen regels erbij is een nieuwe test.
- Een eigen veld `Smells []QueueSmell` op `QueueItem`, niet de bevindingen van de review: die zijn
  een oordeel van Claude met een zwaarte, dit zijn vaste treffers met een soort (`kind`). De
  frontend maakt van de soort de tekst, de vraag bij **Merge** telt ze per soort, en 22 en de
  leestool kunnen op de soort werken.
- Via 22 (18 nov. 2026): de MCP-leestool `get_queue_feedback` geeft agents de smells van hun
  branch, en de `instructions` vragen ze geen tests over te slaan of meldingen te onderdrukken.
- Nog niet: een kleiner aantal testfuncties (verschuivende en hernoemde tests maken dat
  onbetrouwbaar zonder de code te parsen).
- Oordeel van Claude (26 nov. 2026, issue 55): `BuildBranchReviewPrompt` krijgt de smells als genummerd,
  door te strepen stuk "Signs that the bar was lowered" (hoogstens 50, via `newPart` dus met `internal/redact`)
  en vraagt dan om `"smells":[{"smell":1,"warranted":true,"reason":"…"}]`. `cleanVerdicts` laat dubbele,
  lege en nummerloze oordelen weg; `Service.ReviewBranch` laat nummers buiten de lijst weg. Het oordeel staat in
  `QueueReview.Smells`, bij het teken op de kaart, in het merge-dossier en in `get_merge_dossier`. Het blokkeert
  niets en weigert met `assistant_confirm_required` zolang `ConfirmBeforeSending` aan staat, zoals de review.

### 22. De wachtrij laat de agent zijn fout herstellen

Nu leest de gebruiker de uitvoer van een gefaalde test en geeft hij die door. Bij een gefaalde
test, een conflict of een bevinding (ook van 21) komt op de kaart **Send to agent**:
- Draait de agent in de app (*Start in app*), dan schrijft de app een korte opdracht in zijn
  terminal: wat er faalde en het eind van de uitvoer. Daarna zet de agent zich met
  `report_status done` vanzelf weer in de rij.
- Draait hij elders (eigen terminal, Claude Desktop), dan kopieert de knop de opdracht, en geeft
  een leestool als `get_queue_feedback` hem hetzelfde.

Klaar (18 nov. 2026):
- De opdracht (`queue_feedback.go`): het testcommando met de exitcode en het eind van de
  uitvoer (hoogstens 100 regels en 8 KB, zonder kleurcodes en voortgangsbalken), de bestanden met
  een conflict, de agent-smells van 21 (soort, plek, patroon en regel) en de fouten en
  waarschuwingen van de review (`bestand:regel`). Erachter de vraag het te herstellen zonder tests
  over te slaan of meldingen te onderdrukken, te committen en `report_status done` te melden. Elke
  soort bevinding is een functie in `feedbackParts`. Elk item in de rij heeft de opdracht als
  `feedback`, ook een dat klaar is maar smells of bevindingen heeft; een test die niet eens kon
  starten of een git-fout geeft er geen, want dat ligt niet aan de branch.
- In de app (`TerminalService.submit`): bracketed paste met `\r` als regeleinde, zoals xterm.js
  plakt, en daarna Enter. Uitgezocht met een echte Claude Code 2.1.327 in de pseudoconsole van de
  app (zie ONTWIKKELEN.md): dat werkt, ook met 120 regels, en terwijl Claude Code nog werkt komt
  de opdracht in zijn rij. Maar vraagt Claude Code de gebruiker iets, zoals toestemming voor een
  tool, dan negeert hij de plak en kiest de Enter de gemarkeerde optie: *Yes*. Daarom stuurt de
  app de Enter pas als de eerste regel van de plak, met een eigen kenmerk, in de uitvoer
  verschijnt. Zo niet, dan blijft het bij de plak, gaat de opdracht naar het klembord en toont het
  paneel die terminal.
- Elders: de knop kopieert de opdracht, en de MCP-leestool `get_queue_feedback` geeft hem aan de
  agent voor zijn eigen worktree, of zegt dat zijn branch wacht, getest wordt of geslaagd is. De
  `instructions` vragen agents er na `report_status done` later naar te kijken.

Vanzelf sturen (19 nov. 2026): een instelling per repository, **Auto-send** in de werkbalk van
Worktrees (`settings.AutoFeedbackAttempts`, 0 is uit, het veld stelt 2 voor, hoogstens 10). Faalt de
proef-merge op een test of een conflict, dan doet `MergeQueue.work` wat Send to agent doet
(`queue_autofeedback.go`, in een eigen goroutine, want de terminal kan seconden duren). Per item
staat er een teller (`QueueItem.autoSent`) en een vlag `fresh`: er gaat alleen een opdracht als de
agent sinds de vorige keer weer done meldde of de gebruiker hem opnieuw in de rij zette
(`Enqueue`); een herstart door een verschoven basis telt niet. Een poging die niet aankwam
(geen terminal, of Claude Code vroeg iets) telt niet. **Retry** zet de teller op 0. De opdracht
bevat alleen de test en het conflict, nooit de smells of de review (`autoFeedbackPrompt`).

Hooks (19 nov. 2026): *Start in app* geeft Claude Code `--settings <bestand>` mee met hooks van
`type: "http"` (`UserPromptSubmit`, `PostToolUse`, `Stop`, `Notification`) naar een listener van de app
(`internal/services/agent_hooks.go`). `Terminal.prompt` is dan `working`, `idle` of `asking`, het
tabblad toont *waiting for you* of *idle*, en `submit` dient niets in als Claude Code op de gebruiker
wacht. De echo blijft het vangnet: zonder hooks (een map die Claude Code niet vertrouwt, een bestand
dat niet te schrijven was) werkt alles als voorheen. Zie ONTWIKKELEN.md voor wat is uitgezocht.

Esc (20 nov. 2026): een onderbreking met Esc geeft Claude Code geen hook, dus de stand bleef op *werkt*
staan. `TerminalService.Write` ziet nu één Esc in een terminal die *werkt* (`watchInterrupt`): komt er
binnen 1,5 s geen hook (elke melding telt, ook `PostToolUse`), dan zet de app de stand op *idle*. Een
Esc die niets onderbrak, vergist zich hooguit tot de volgende hook. Go-test `TestEscapeInterruptsTheWorkingState`.

Nog open: een agent die buiten de app draait (een eigen terminal, Claude Desktop), krijgt niets
vanzelf (alleen `get_queue_feedback`): de app start hem niet en kan hem dus geen hooks meegeven.

### 23. Best-of-N: één taak, meerdere agents

Dezelfde opdracht in twee of drie worktrees tegelijk, en dan de beste kiezen. **New agent…**
krijgt een veld voor de opdracht (Claude Code start ermee) en een aantal pogingen
(`agent/<naam>-1` tot `-3`). De cockpit zet de pogingen als groep naast elkaar: diffstat,
testuitslag en review (via de proef-merge van de wachtrij, zonder te mergen), agent-smells (21),
en hoe lang elke poging duurde en hoeveel testrondes hij nodig had. Kies je er een, dan gaat die door de wachtrij en gaan de andere naar de
prullenbak, met Undo.

Klaar (18 nov. 2026):
- **New agent…** is een eigen dialoog: naam, opdracht (meerdere regels, optioneel), 1 tot 3
  pogingen, en waar Claude Code start (terminalvenster, in de app, of niet). `CreateAgents` maakt
  `agent/<naam>-1` tot en met `-N` alles-of-niets: bestaat er een naam al, dan komt er geen.
- De opdracht gaat als los argument naar Claude Code (`claude -- <opdracht>`), via
  `CreateProcess` en zonder shell; `--` houdt een opdracht die met `-` begint uit de opties. Een
  npm-shim (`claude.cmd`) herleidt de app naar `node` met het script van Claude Code, want
  `cmd.exe` leest `&`, `|`, `%`, `^` en regeleinden in een argument als commando. Lukt dat niet,
  dan weigert hij (`claude_script`). Eén woord weigert de app ook: Claude Code leest `update` of
  `doctor` als eigen commando, ook na `--`. Getest met echte processen (`TestTaskReachesClaudeUnchanged`).
- De groep staat in de instellingen van de app (`agentGroups`, per repository): naam, opdracht,
  begintijd en de mappen en branches van de pogingen. Niet alleen aan de naam, want dan lijkt elke
  `iets-1` een poging en zijn de opdracht en de begintijd weg; niet in de repository, want dan kan
  een agent zijn groep aanpassen. Een groep zonder worktrees vergeet de app vanzelf.
- De cockpit zet de pogingen onder hun opdracht; de opdracht kiezen toont ze naast elkaar:
  commits, diffstat, looptijd (begin van de groep tot de laatste wijziging, of tot nu als er een
  agent draait), staat in de wachtrij, tests, testrondes (`QueueItem.Rounds`), review en de
  agent-smells van 21 (per soort, met de plekken in de tooltip). **Test all in the merge queue**
  zet ze allemaal in de rij, zonder te mergen.
- **Pick this one**: na een bevestiging in de wachtrij, en de andere pogingen weg zoals Remove met
  hun branch (Undo per branch; ongecommit werk naar de prullenbak). Draait er in een andere poging
  nog een agent, of is die als tab open, dan verandert er niets.
- De testrondes staan, net als de wachtrij, alleen in het geheugen: na een herstart begint de
  telling opnieuw.

### 24. Merge-dossier per agent-branch

Bij het mergen het hele verhaal van de branch in één paneel: de vragen en aanpak uit
`refs/notes/agents` (18) voor de commits sinds de basis, wat de agent via `report_status` meldde,
de testruns, de review en de agent-smells. Daaruit:
- een merge-commitbericht dat zegt waarom, niet alleen welke branch (met Claude, of als sjabloon
  zonder);
- betere release-notes: `release.yml` neemt nu de onderwerpen van de commits. Dat kan pas met de
  notes erbij als die meegepusht worden, het open punt van 18 (standaard uit, want een vraag kan
  gevoelig zijn).

Klaar (18 nov. 2026):
- `DossierService.Dossier` (`internal/services/merge_dossier.go`) verzamelt voor de commits
  `base..head` (zonder merges, de oudste eerst) de notes uit `refs/notes/agents`, gegroepeerd per
  vraag met de aanpak van alle commits eronder; de laatste melding van `report_status`; de diffstat;
  en uit de wachtrij het item met de testuitslag en de review. Staat de branch in de rij met een
  proef-merge, dan loopt het dossier over wat getest is (`item.Base..item.Head`).
- Een eigen dialoog in de cockpit (`merge-dossier-dialog.ts`) toont het vóór de bevestiging, bij
  **Merge into …** en bij **Merge into …** op een wachtrijkaart. `worktree-actions.ts` en de kaart
  veranderden daarvoor maar een paar regels, omdat 22 en 25 er ook aan werken.
- Het merge-commitbericht: zonder API-sleutel een sjabloon (`Merge branch 'agent/x': <eerste vraag>`,
  daaronder de vragen met aanpak, de melding en de commits); met een sleutel schrijft Claude het uit
  het dossier (`internal/assistant/merge_message.go`, Haiku, één aanroep, zonder de diff). Bij
  *Merge into …* staat het in de dialoog om aan te passen; de merge gebruikt het met
  `OperationService.MergeWithMessage`.
- **Waar het bericht van de wachtrij gemaakt wordt: bij de proef-merge.** `Land` doet een
  fast-forward naar precies de geteste commit, en het bericht hoort bij die commit: een ander
  bericht is een andere hash. Dus maakt `prepare` het bericht vóór de tests (`trialMerge`), en zit
  het in wat getest wordt. Claude komt pas aan de beurt als de merge schoon is: bij een conflict
  valt er niets te landen. Past de gebruiker het bericht aan, dan maakt de wachtrij een nieuwe
  proef-merge met dat bericht (`MergeQueue.SetMessage`) en test hij opnieuw; de dialoog zegt dat
  (**Retest with this message**). Bewust niet: dezelfde tree met een nieuw bericht laten landen
  zonder opnieuw te testen. De inhoud zou gelijk zijn, maar wat landt is dan niet meer de commit die
  getest is, en de belofte van de wachtrij is juist die hash.
- Tests: `merge_dossier_test.go` (het dossier verzamelen, het sjabloon, de notes lezen, de gelande
  hash gelijk aan de geteste ook na een ander bericht, geen Claude bij een conflict, terugval op het
  sjabloon), `range_test.go` en `merge_message_test.go`; Vitest in `merge-dossier-dialog.spec.ts` en
  `worktrees-page.spec.ts`.
- **Agent-smells (21)**, na de merge van 21 (18 nov. 2026): het dossier neemt het hele `QueueItem`
  over, dus de smells zitten er vanzelf in. De dialoog toont onder *Merge queue* de samenvatting en
  de eerste tien met hun plek; de waarschuwing van 21 bij **Merge** staat bovenaan het dossier. Het
  merge-bericht noemt ze niet, en dat is geen vergeten stap: `findSmells` draait op de proef-merge,
  dus ná het bericht, net als de tests en de review.

Release-notes (19 nov. 2026): `release.yml` maakt ze met `go run ./cmd/release-notes`
(`internal/releasenotes`), per item op de eerste-ouder-lijn sinds de vorige tag: een gewone commit
geeft zijn onderwerp, een merge met een reden (`Merge branch 'x': <reden>`, zoals de app die maakt) geeft
die reden met eventueel de eerste vrije alinea, en een merge zonder reden geeft de commits die hij
binnenbracht. **Het voorstel hierboven (alleen de merge-onderwerpen) is dus niet gebouwd zoals het
daar stond**: in deze repository heten de meeste merges `Merge branch 'claude/x-940b3e'`, zonder reden,
dus alleen de merge-onderwerpen nemen zou slechtere notes geven dan `git log --no-merges`; en `Merge
main in …` is geen ruis maar brengt de commits mee die intussen rechtstreeks op main kwamen. Zonder
merges met een reden is de lijst dezelfde als voorheen. Zie *Releases en updates* in
[ONTWIKKELEN.md](ONTWIKKELEN.md).

Vragen in de release-notes (20 nov. 2026): **Release…** biedt **Add the questions agents worked on to the release notes**
aan als er vragen zijn (of de keuze al staat). Uit is de standaard, per repository bewaard in de instellingen van de app
(`settings.ShareNotes`, `ReleaseService.sharing`), niet in de repository. Aan: het voorbeeld toont onder elk item
`Why: <vraag>` (`releasenotes.BuildWith` met `Options.AgentNotes`; alleen de vraag via `git.IntentRequests`, niet de
aanpak; hoogstens 3 per item en 200 tekens), met een waarschuwing dat de vragen op de remote en de release-pagina komen.
`Create` pusht eerst `refs/notes/agents` zonder te forceren (`Runner.PushNotes`) en dan pas de tag, zodat de workflow ze
al vindt; weigert de remote ze (er zijn notes die hier niet zijn), dan gaat de release door met een waarschuwing
(`ReleaseResult.Warnings`, in de balk). `release.yml` haalt `refs/notes/agents` op en geeft `-agent-notes` mee als dat
lukt; zonder gepushte notes verandert er niets. Go-tests voor het lezen van vragen, het pushen (ook een weigering),
de notes met en zonder vragen, de keuze die blijft staan en weggaat, en een remote die ze weigert; Vitest voor de dialoog.

Leestool voor agents (20 nov. 2026): `get_merge_dossier` geeft een agent het dossier van zijn eigen branch, zoals
de gebruiker het voor het mergen ziet (`AgentDossier.Dossier`, `internal/mcp/tools_dossier.go`). Net als `report_status` en
`get_queue_feedback` krijgt hij het pad van zijn worktree mee en hoort hij bij de repository die in de app open is, ook
zonder gekozen repository in de app. Gewone tekst: de commits (oudste eerst, hoogstens 20, met "(no record_intent)" bij
een commit zonder vraag), de vragen en aanpakken uit `record_intent`, de laatste `report_status`, de omvang, wat de
wachtrij vond (toestand, tests met het eind van de uitvoer, de review van Claude, de agent-smells) en het
merge-commitbericht. Alleen lezen, dus geen groep en geen bevestiging. De `instructions` noemen hem. Go-test
`TestGetMergeDossier`.

### 25. Grenzen voor agents per repository

Paden waar agents niet zonder akkoord aan komen, met een reden: `database/migrations/**`,
`.forgejo/**`, `composer.lock`, security-code. Een soort CODEOWNERS voor agents, in de
instellingen van de app en niet in de repository (een agent zou het bestand anders zelf kunnen
aanpassen, zoals bij het testcommando). De app kan schrijven niet tegenhouden, wel melden en de
merge bewaken:
- `who_edits` noemt de grens vooraf, en de `instructions` vragen de agent dan eerst te overleggen;
- de cockpit markeert een worktree die er toch aan zit;
- de wachtrij merget pas na een extra bevestiging die de bestanden noemt.

Klaar (18 nov. 2026):
- Per repository een lijst padregels met een reden, in `settings.json` onder de hoofdwerkmap, net
  als het testcommando. Bewerken met de knop **Boundaries** in de toolbar van de cockpit, naast het
  testcommando: per repository, en daar waar je de markering ook ziet. De pagina Instellingen is
  voor de app als geheel.
- Patronen zoals in `.gitignore` (package `internal/pathglob`): `*`, `?`, klassen, `**` als heel
  deel van het pad, een naam zonder `/` op elk niveau, een map dekt alles erin. Anders dan in
  `.gitignore`: geen `!` (een grens moet niet stil op te heffen zijn), `\` is een scheidingsteken
  voor Windows-paden, en hoofdletters tellen nooit mee: liever een keer te veel gemeld.
- `who_edits` noemt per bestand de grens en de reden, en vraagt de agent eerst de gebruiker te
  vragen; de `instructions` zeggen hetzelfde. `list_worktrees` geeft de markering per worktree mee.
- `List` zet bij elke worktree behalve de hoofdwerkmap de bestanden binnen een grens
  (`boundaries`), uit wat hij al per worktree bijhield voor `editing`: ongecommit en in eigen
  commits. De cockpit toont het in rood in de lijst (*Inside a boundary: …*) en per bestand met de
  reden in het detailpaneel.
- **Merge into …** en mergen vanuit de wachtrij: het merge-dossier (24) heeft dan bovenaan een
  sectie *Inside a boundary* met de bestanden en de redenen, en **Merge** (rood) kan pas na het
  vinkje dat je ze bekeek. Eén vraag, geen tweede dialoog erachter. Alleen wat in eigen commits
  zit telt, want alleen dat komt mee; opnieuw testen met een ander bericht vraagt het vinkje niet.

## De forge in de app

### 26. De forge in de app: CI-status, pull/merge requests en releases

**Geen voorkeur voor een forge.** De app kijkt naar de remote van de repository en kiest daarbij
een adapter: GitHub, GitLab, Forgejo/Gitea (Codeberg), Bitbucket, Azure DevOps. Herkent hij de
forge niet, dan werkt alles zoals nu; de forge-functies verschijnen alleen waar ze kunnen.

Herkennen:
- Uit de URL die `git.RemoteURL` al kiest (de upstream van de branch, anders `origin`, anders de
  enige remote), in elke vorm: `https://host/…`, `ssh://git@host/…` en `git@host:…`.
- Bekende hosts meteen: `github.com`, `gitlab.com`, `codeberg.org`, `bitbucket.org`,
  `dev.azure.com`.
- Een eigen server (`git.bedrijf.nl`) zie je niet aan de naam. Dan vraagt de app het één keer aan
  de API (GitLab `/api/v4/version`, Forgejo en Gitea `/api/v1/version`, GitHub Enterprise
  `/api/v3/meta`) en onthoudt het per host; in Instellingen kan de gebruiker het ook zelf kiezen.

Elke adapter levert dezelfde drie dingen; wat een forge niet kan, laat de app weg:
- **CI-status** bij elke commit en tag in Historie: GitHub-checks, GitLab-pipelines,
  Forgejo/Gitea Actions, Bitbucket Pipelines, Azure Pipelines. Een voorbeeld waarom: bij `v0.8.0`
  van deze app slaagde de release terwijl CI op die tag faalde; dat had rood naast de tag gestaan.
- **Pull of merge request vanuit de cockpit**: een agent-branch pushen en er een PR (bij GitLab
  een MR, de knop volgt de naam van de forge) van maken, met het merge-dossier (24) als
  beschrijving. Voor teams die niet lokaal mergen, maar via review op de forge.
- **Release…**: kiest de volgende versie (patch of minor), toont de release-notes vooraf,
  waarschuwt als CI op die commit niet groen is, maakt de geannoteerde tag, pusht hem, en volgt CI
  tot de release er staat.

Aanmelden per host: eerst het token dat de Git Credential Manager al voor die host heeft (via
`git credential fill`; de GCM kent GitHub, GitLab, Bitbucket en Azure DevOps), zodat de gebruiker
niets extra hoeft te doen. Bij een SSH-remote is dat er niet; dan een eigen token per host,
versleuteld met DPAPI zoals de andere sleutels. Uitzoeken: welke rechten die tokens per forge
hebben, en welke adapter het eerst komt. Het ontwerp gaat van geen enkele forge uit.

Fase 1 is klaar (18 nov. 2026): herkennen en de CI-status in Historie.
- `internal/forge` parset de remote in elke vorm (ook GitLab-subgroepen), herkent de bekende hosts
  meteen en vraagt een eigen server één keer; het antwoord staat per host onder `forges` in
  `settings.json`. Een server die niet antwoordt, vraagt hij pas na tien minuten opnieuw.
- Een adapter-interface met alleen `CIStatus`, voor GitHub (checks en combined status), GitLab
  (de nieuwste pipeline per ref, zodat een gefaalde tag-pipeline ook rood is als de branch
  slaagde) en Forgejo/Gitea (combined status). Bitbucket en Azure DevOps geven `ErrUnsupported`.
- Het token komt stil uit `git credential fill` (zie `StoredCredential`), alleen bij een
  HTTPS-remote en alleen over https; weigert de forge het, dan gaat het zonder verder.
- Historie toont geslaagd, gefaald of bezig bij de commits in beeld, alleen voor commits die al op
  een remote staan, met een cache in de backend. Fouten, geen toegang en rate limits blijven stil.

Fase 2 is klaar (19 nov. 2026): een pull of merge request vanuit de cockpit.
- `forge.PullRequester` (`internal/forge/request.go`): `CreatePullRequest` voor GitHub (`/pulls`),
  GitLab (`/merge_requests`) en Forgejo/Gitea (`/pulls`), met `Client.postJSON` (alleen met token en
  over https: anders `ErrNoAccess`). "Bestaat al" (422 of 409 met die melding) is `ErrRequestExists`,
  een andere weigering een `RejectedError` met de melding van de forge. `RequestName` is "merge
  request" bij GitLab en anders "pull request". Bitbucket en Azure DevOps leveren geen PullRequester.
- `ForgeService.PullRequestSupport` en `CreatePullRequest` (`internal/services/forge_request.go`):
  controleert vooraf forge en token (geen push zonder), pusht de branch met `Runner.PushBranch`
  (`--set-upstream`, nooit geforceerd, ook voor een branch van een andere worktree) naar de remote
  van de tab en maakt dan de request. Foutcodes `forge_unsupported`, `forge_no_token`,
  `forge_no_access`, `forge_request_exists` en `forge_rejected` (met de melding als detail).
- Frontend: `ForgeStore`, de dialoog `pull-request-dialog.ts` (titel, basis en beschrijving uit het
  merge-dossier via `requestText`) en **Create pull request…** in het menu en het detailpaneel van
  een worktree met eigen commits, alleen als de forge het kan. Daarna opent de pagina op de forge.
- Tests: `forge/request_test.go` (drie adapters, fouten, geen token), `forge_request_test.go` (een
  https-nepforge, een kale repository via `pushInsteadOf`, weigeringen) en Vitest voor store,
  tekst en pagina.

Fase 3 is klaar (19 nov. 2026): **Release…** in de werkbalk van Branches.
- `ReleaseService` (`internal/services/release.go`): `Plan` zoekt de hoogste versietag (`vX.Y.Z` of
  `X.Y.Z`) die vanaf HEAD te bereiken is (`Runner.TagsMerged`), telt de commits sindsdien
  (`CountSince`) en biedt patch, minor en major aan, met dezelfde "v" als de vorige. De notes komen
  uit `internal/releasenotes` (dezelfde als de release-workflow), en de waarschuwingen uit
  `Unpublished` (de commit staat nog niet op een remote), `hasTrackedChanges` en `CIStatuses`
  (de CI-status van de commit bij de forge).
- `Create` controleert naam en bericht, weigert een bestaande tag en een detached HEAD, maakt de
  geannoteerde of ondertekende tag op HEAD (`Runner.CreateTag`) en pusht hem zonder te forceren
  (`Runner.PushTag`; een bestaande tag op de remote geeft `push_rejected`). Mislukt het pushen, dan
  haalt de app de tag weer weg. Er is geen ongedaanmaken: een gepushte tag is van anderen.
- Frontend: `ReleaseStore` (plan, maken, en daarna de CI-status van de commit volgen, elke 20 s tot
  hij klaar is of na een half uur), de dialoog `release-dialog.ts` (versiekeuze, notes, waarschuwingen,
  ondertekenen) en een balk bovenaan Branches met wat CI zegt.
- Tests: `release_test.go` (versies, plan, tag maken en pushen naar een kale repository, weigeringen,
  geen tag na een mislukte push) en Vitest voor store, dialoog en pagina.

De release-pagina volgen (20 nov. 2026): naast CI volgt de balk na **Release…** wat de workflow bij de forge maakt
(`ForgeService.ReleasePage`, `forge.ReleaseFinder`: GitHub en Forgejo `/releases/tags/{tag}`, GitLab `/releases/{tag}`).
De balk meldt "The release is on the forge with N files" en **Open release page** opent hem. Het aantal bestanden
verandert nog even (de workflow uploadt ze), dus de store vraagt door tot twee antwoorden gelijk zijn. Zonder release na
afloop van CI vraagt hij zeldzamer (elke minuut), tot het half uur om is. Een rate limit of weigering geeft geen fout
maar "nog niet gevonden", en blokkeert de forge even, zoals bij CI. Go-tests voor de drie adapters en de service; Vitest
voor de store en de balk.

Labels, reviewers en concept (20 nov. 2026): het dialoogje heeft **Create as a draft**, **Labels** en **Reviewers**
(`PullRequestRequest.Draft/Labels/Reviewers`; maximaal 20 elk, een label zonder komma, een gebruikersnaam zonder pad).
GitHub: `draft: true`, daarna `POST /issues/{n}/labels` en `/pulls/{n}/requested_reviewers`. GitLab: de titel krijgt
"Draft: ", `labels` gaat mee in de aanvraag en de reviewers worden eerst als gebruiker opgezocht (`reviewer_ids`).
Forgejo en Gitea: titel met "WIP: ", labelnamen worden via `/labels` naar ID's omgezet en de reviewers volgen na de
aanvraag. Wat niet lukt (onbekend label, geen recht, onbekende gebruiker) komt als `PullRequestResult.Warnings` terug en
staat in de melding; de request zelf blijft bestaan. Go-tests voor de drie adapters en de service; Vitest voor de dialoog.

Een bestaande request (20 nov. 2026): bestaat er voor de branch en basis al een open request, dan
zoekt de app die op (`PullRequester.FindPullRequest`: GitHub filtert op `head` en `base`, GitLab op
`source_branch` en `target_branch`, Forgejo leest de open requests en kiest) en opent hij die in plaats van
een fout te geven; de melding zegt "Opened the existing pull request #4". `PullRequestResult.Existing`.
Zonder gevonden request blijft het `forge_request_exists`.

Een klik op de CI-status (20 nov. 2026): het teken in Historie opent de pagina met de CI van die commit in
de browser (`ForgeService.CommitURL`, `forge.CommitURL`): de checks bij GitHub, de pipelines bij GitLab, de
commit bij Forgejo. Voor Bitbucket en Azure DevOps is er (nog) geen pagina, dus dan gebeurt er niets.

Tokens en forge per host (20 nov. 2026): onder *Credentials* in Instellingen staat **Forge tokens**. Per host (met
poort als die niet de standaard is) zet je een eigen token en, als de app de server niet herkent, welke forge het
is (GitHub, GitLab of Forgejo/Gitea; leeg is weer automatisch). Het token staat versleuteld met DPAPI in
`forge-tokens.dat` naast `settings.json` (`settings.Vault`), gaat voor op wat git al heeft (`ForgeService.resolve`),
werkt ook bij een SSH-remote (de API zit op de webserver van dezelfde host) en komt nooit terug naar de
frontend: `ForgeAccount.hasToken` is alles wat die ziet. `SetForgeToken` weigert spaties, stuurtekens en meer dan
1024 tekens; `ChooseForge` weigert een host die de app zelf kent (github.com). De keuze gaat in dezelfde
onthouden-lijst als wat de app zelf herkent (`settings.Forges`). Buiten Windows geen kluis, dus geen tokens.
Go-tests voor kluis en SSH-host, de invoer en de keuze; Vitest voor het blok.

Eerste echte proef (20 nov. 2026): de pull request vanuit de cockpit werkte tegen Codeberg, met een token onder *Forge tokens* voor
de SSH-remote. Wat ontbrak, was uitleg: de handleiding zegt nu hoe je zo'n token maakt en welke rechten elke forge nodig heeft.
Een aanmeldscherm per forge (OAuth) is er niet en staat niet gepland: elke forge vraagt een eigen app-registratie, en een
desktop-app kan geen client-geheim veilig meeleveren.

Won't do (20 nov. 2026), de komende maanden niet:
- Een release maken op de forge zonder tag-workflow kan de app niet.
- Azure Pipelines (CI-status en pull requests): Azure blijft herkend maar niet ondersteund. Bitbucket Cloud is op 1 dec. 2026 weer opgepakt; het plan staat in [bitbucket/](bitbucket/README.md).

## Zonder AI: wat een git-client verder sterk maakt

Suggesties van 18 nov. 2026, los van Claude en de agents. Bij elk punt is nagekeken dat de app het
nog niet heeft. Aanrader: eerst 27 (een gat in de basis), 29 (maakt het vangnet compleet) en 35
(waarvoor mensen een GUI kiezen). 38 heeft de meeste impact, maar is een eigen project.

## Basis

### 27. Clone en init vanuit de app

Het startscherm opent alleen bestaande mappen. **Clone…** met een URL van elke forge (HTTPS of
SSH) en een doelmap, met de voortgang die Fetch en Pull al tonen (`SyncProgress`) en aanmelden via
de bestaande askpass (`internal/askpass`). Daarna staat de repository in de recente lijst en
opent hij als tab. **New repository…** doet `git init` met een eerste branch naar keuze. Later: een
lijst van je repositories bij een forge (26), als je daar aangemeld bent.

Klaar (19 nov. 2026):
- `CloneService` (`internal/services/clone.go`) met `Clone`, `Init` en `DefaultBranch`; in
  `internal/git/clone.go` de aanroepen van git. De URL gaat als los argument na `--` naar
  `git clone --progress`, nooit via een shell. De nieuwe map komt altijd direct in een bestaande
  map (één geldige mapnaam), dus opruimen kan nooit verder reiken.
- Een clone weigert een map die bestaat en niet leeg is (`destination_exists`). Mislukt of breekt
  hij af, dan haalt de app alleen weg wat hij zelf maakte: de map, of wat er in een lege map kwam.
- Voortgang als `SyncProgress` met operatie `clone`, afbreekbaar, in de dialoog zelf; aanmelden via
  de credential helper en askpass, met **Sign in again** na een geweigerde HTTPS-login.
- **New repository…**: een bestaande of nieuwe map, eerste branch vooraf `init.defaultBranch` of
  `main`; een map die al een repository is, weigert de app (`already_repository`).
- Nieuwe foutcodes, ook voor fetch, pull en push: `host_unknown` en `remote_not_found`; verder
  `invalid_folder_name`.
- Op het startscherm, in het repositorymenu en in de command palette. Go-tests met een lokale bare
  repository als bron (voortgang, afbreken ruimt op, init met branch, weigeren van een niet-lege
  map) en Vitest-specs voor beide dialogen.

Submodules meeklonen kan sinds 39 (**Include submodules**).

De lijst van je repositories bij een forge (20 nov. 2026): **Pick from a forge…** in de Clone-dialoog vraagt de forge
van een host om je repositories (`ForgeService.Repositories`, `forge.RepositoryLister`: GitHub `/user/repos`,
GitLab `/projects?membership=true`, Forgejo en Gitea `/user/repos`), de laatst gebruikte eerst en gearchiveerde
achteraan, hoogstens 300 in pagina's van 50. De host start met de eerste waarvoor een token is; de lijst heeft een
filter op naam en omschrijving en toont er 50. Een klik vult het https-adres in, **SSH** het ssh-adres. Zonder
token (Forge tokens of git) is de fout `forge_no_token`. Go-tests voor de drie adapters, pagina's en maximum en de
service; Vitest voor de dialoog.

### 28. Twee refs vergelijken

De commits en de diff tussen twee branches, tags of commits: "wat zit er in `v0.9.0` dat niet in
`v0.8.1` zit?". Vanuit Historie (twee commits kiezen), het branch-menu ("Compare with …") en het
tag-menu. `RangeCommits` in `internal/git/range.go` (van 24) geeft de commits van een bereik al; de diff en de
lijst van History zijn te hergebruiken. Ook de andere kant op: wat zit in B en niet in A.

Klaar (19 nov. 2026):
- `HistoryService.Compare`, `CompareCommits`, `CompareDiff` en `CompareImages`
  (`internal/services/compare.go`; in git `internal/git/compare.go` met `RangeLog`, `TreeFiles`,
  `TreeStat` en `TreeFileDiff`). Voor A en B (branch, remote branch, tag of hash, gevalideerd met
  `ValidRevision` en één keer opgelost tot een commit): de commits van `A..B` en `B..A` in pagina's,
  het aantal aan beide kanten, de merge-base, de bestanden (hoogstens 1000) met het totaal aan
  regels, en per bestand de diff. Afbreekbaar via de context.
- **De diff is standaard die sinds de merge-base** (`A...B`), zoals een pull request op een forge:
  wat B binnenbrengt, zonder wat er intussen in A gebeurde. **Direct** (`A..B`) is de keuze ernaast.
  Zonder gemeenschappelijke geschiedenis is er alleen de directe diff.
- De weergave **Compare** (eigen lazy route, A en B in de URL): Base en Compare te kiezen uit de
  branches en tags of te typen, een knop om ze om te wisselen, de commits per richting (de lijst
  van Historie, zonder graph; een klik opent de commit in Historie) en de bestanden met het
  diff-paneel van Historie. Meldingen voor A en B gelijk, geen gemeenschappelijke voorouder en een
  naam die niet (meer) bestaat.
- Ingangen: Ctrl+klik op een tweede commit in Historie en dan **Compare** in het menu (de oudste
  is A), **Compare with…** bij een branch, remote branch en tag (bij een tag met de tag ervoor als
  A), en de command palette.
- Tests: `compare_test.go` in `internal/services` en `internal/git` (beide richtingen, merge-base,
  beide diffs, geen gemeenschappelijke voorouder, gelijke revisies, tags en remote branches,
  hernoemingen en afbeeldingen, ongeldige revisies, pagina's, afbreken), ook op git 2.43; Vitest in
  `compare-page.spec.ts` en voor de ingangen in Historie, Branches en de palette.

- MCP (19 nov. 2026): de leestool `compare_refs` (`a`, `b`, `mode` `merge_base` of `direct`, `limit`) geeft de
  aantallen en de nieuwste commits aan beide kanten, de merge-base en de bestanden met de totalen aan
  regels. Commits (hoogstens 100 per kant) en bestanden (200) worden afgekapt, met `hasMoreA`,
  `hasMoreB` en `moreFiles`. De service valideert de namen (geen opties of `main~3`). Test:
  `compare_snapshots_test.go`.

Vanzelf verversen (19 nov. 2026): verschuift een branch of tag die A of B is (een fetch, een commit),
dan vergelijkt Compare opnieuw, met het gekozen bestand behouden. Dat volgt de lijst van Branches en
niet elke verandering in de repository, want een `git add` zou anders telkens een zware vergelijking
starten; zie *Vanzelf verversen* in [ONTWIKKELEN.md](ONTWIKKELEN.md). Vitest in `compare-store.spec.ts`
en `compare-page.spec.ts`.

De bestanden staan ook als boom van mappen (19 nov. 2026): **List** en **Tree** boven de bestanden,
het gekozen beeld onthouden (`compare-files-view`), met `buildTree` en de boom van Aria zoals in
Changes. Een map met één submap staat samengevoegd.

## Veiligheid, in de lijn van Ongedaan maken

### 29. Reflog als Lost & found

Ongedaan maken dekt wat je in de app deed; de reflog ook wat je in de terminal deed. Een weergave
met waar HEAD en elke branch de laatste tijd stonden, met de commit en wanneer. Per regel:
**Restore as branch** (een nieuwe branch daar) of **Reset to here** (met de uitleg van 3 en
Undo van 2).

Klaar (19 nov. 2026). Een eigen tab **Lost & found** (Ctrl+6) met de reflog van HEAD en elke
lokale branch van de laatste 30 dagen (hoogstens 500 regels): per stap de commit, de ref, wanneer
en waarom (`reset: moving to …`). Commits die op geen branch of tag meer staan, heten **Lost**;
filteren kan op ref en op alleen de verloren commits. Rechts de commit met bestanden en diff zoals
in Historie, met **Restore as branch…** (naam naar keuze, standaard zonder te wisselen) en
**Reset … to here…** (de reset-dialoog van 3, met Undo van 2); ook via een rechtsklik. Backend:
`HistoryService.Reflog` (`internal/services/reflog.go`, `internal/git/reflog.go`); zie *Lost &
found* in `ONTWIKKELEN.md`.

De HEAD van andere worktrees (20 nov. 2026): de reflog neemt ook `worktrees/<naam>/HEAD` van de andere gekoppelde
worktrees mee (`Runner.otherWorktreeHeads`, uit de mappen onder de gedeelde git-map, dus ook van een worktree waarvan de
map weg is maar die git nog niet opruimde). In de lijst heten ze `worktree <naam>`, met een spatie die een branchnaam niet
kan hebben, en het filter naast de lijst kiest ze. Een commit die alleen daar staat, telt als verloren. Een branch die
al weg is, heeft geen reflog meer; wat een agent daarop committe, staat alleen hier als zijn worktree er nog is. Go-tests
`TestReflogIncludesTheHeadOfOtherWorktrees` en `TestReflogRefName`; Vitest voor het filter.

### 30. Vangnet: snapshots van ongecommit werk

Was een idee onder 16. Voor een gevaarlijke actie (reset, weggooien, checkout over wijzigingen,
`clean`) en op een vaste tijd: `git stash create` (zie `StashCreate`), ook voor niet-gevolgde
bestanden, als verborgen ref (bijvoorbeeld `refs/gcmx/snapshots/<tijd>`). Een lijst om terug te
zetten, en opruimen na een week. Zo is ook een `reset --hard` in de terminal terug te draaien.

**Klaar (19 nov. 2026).** Lost & found heeft een tweede tab, **Snapshots**: per snapshot wanneer,
waarom (vóór een harde reset, automatisch, …), van welke worktree en branch, en welke bestanden;
rechts de bestanden en diff zoals in Historie, met **Restore**, en **Take snapshot** om er met de
hand een te maken.
- Niet `git stash create` (die neemt geen niet-gevolgde bestanden mee), maar een kopie van de index
  als `GIT_INDEX_FILE` met `add`, `write-tree` en `commit-tree`, met HEAD als ouder: de index en
  de werkmap van de gebruiker blijven onaangeroerd. Mét niet-gevolgde bestanden, zonder genegeerde
  en zonder niet-gevolgde boven 50 MB. Geen snapshot als er niets ongecommit is of de tree gelijk
  is aan de vorige.
- Gekozen: één ref per worktree met de snapshots in zijn reflog, `refs/git-client-mx/snapshots/main`
  of `…/worktrees/<naam>`, zoals `refs/stash`; zo toont `git log --all` in de terminal er hoogstens
  één per worktree. De naamruimte is die van de herstelpunten van de assistent.
- Wanneer: vóór een harde reset, weggooien, wisselen naar een branch of commit, een interactieve
  rebase en het weghalen van een worktree met ongecommit werk; en voor elke open repository kort na
  het openen en daarna elke tien minuten, als er iets veranderde. Opruimen na 7 dagen, op dezelfde
  momenten.
- **Restore** zet de bestanden van de snapshot terug zoals ze toen waren (de index blijft staan) en
  verliest niets: eigen werk in een bestand sinds de snapshot geeft een weigering met de paden;
  anders eerst een snapshot van de huidige stand, en daarna Ongedaan maken.
- Nergens als branch: Historie gebruikte al geen `--all`; getest voor Historie, de branchlijst en
  Lost & found. Getest op git 2.40.1 (Docker), 2.43 (WSL) en 2.54 (Windows). Zie *Vangnet* in
  [ONTWIKKELEN.md](ONTWIKKELEN.md).

- MCP (19 nov. 2026): de leestools `list_snapshots` (hoogstens 100, met de eerste bestanden) en
  `get_snapshot` (alle bestanden van één snapshot, alleen een hash uit de lijst). Terugzetten kan met
  `restore_snapshot`, een actie in de eigen groep **Restore snapshots** (`settings.MCPActions.Snapshots`,
  standaard uit; Instellingen > MCP): na bevestiging in de app, alleen een snapshot van de geopende
  worktree, en met dezelfde bescherming als Restore in de app (een bestand dat sinds de snapshot
  veranderde wordt niet overschreven, en de huidige stand wordt eerst als snapshot bewaard). Tests:
  `compare_snapshots_test.go`.

- Agent-worktrees (19 nov. 2026): `KeepSnapshots` neemt ook de andere worktrees van elke open
  repository mee, ook als ze niet als tab open zijn (niet `prunable`, niet bare, map moet bestaan,
  de hoofdwerkmap niet dubbel). Het interval (1 tot 120 minuten, standaard 10) en de bewaartijd
  (1 tot 90 dagen, standaard 7) zijn instelbaar bij Instellingen > Algemeen > Snapshots
  (`settings.Snapshots`) en gelden meteen voor de lopende lus.

Eén snapshot weggooien (19 nov. 2026): **Delete** naast **Restore** in Snapshots, na een bevestiging
(`SnapshotService.Delete`, `Runner.DeleteSnapshot`: `git reflog delete --rewrite --updateref
<ref>@{n}`, en de ref zelf als het de enige was). De andere snapshots blijven en de werkmap wordt niet
aangeraakt. Het kan niet ongedaan gemaakt worden; de commit blijft in de objectdatabase tot git
opruimt (gc). Voor het zeker te weten eerst controleren dat `ref@{n}` nog de goede commit is, want
er kan tussendoor een snapshot bij gekomen zijn. Bewust geen MCP-tool: weggooien is niet terug te
draaien. Tests: `TestDeleteSnapshotTakesOutOneEntry` en `TestDeleteOneSnapshot`, en twee
Vitest-specs.

Nog open: Restore zet niet terug wat gestaged was (een snapshot legt de index niet apart vast). Wat
de assistent in de app doet, dekt zijn eigen herstelpunt, geen snapshot.

### 31. Windows-dokter

Was een idee onder 16. Eén controle per repository met uitleg en, waar het kan, een oplossing: te
lange paden (`core.longpaths`), namen die alleen in hoofdletters verschillen, apparaatnamen (`con`,
`aux`), regeleinden zonder `.gitattributes`, grote binaire bestanden zonder LFS (39).

Klaar (19 nov. 2026). **Repository health…** in het repositorymenu en de command palette, met per
controle een uitkomst (OK, Note of Fix), uitleg in gewone taal en de paden (hoogstens 200 per
lijst, met het totaal). De controles gaan over de inhoud en lopen op elk platform; alleen de
padlengte meet de app op Windows in de echte werkmap, en elders vanaf `C:\<naam>`.
- `HealthService` (`internal/services/health.go`) met `Check`, `EnableLongPaths` en
  `WriteGitattributes`; in `internal/git/health.go` één `git ls-files -z --stage --eol` en één
  `git cat-file --batch-check` voor de groottes (`ls-files --format` met `%(objectsize)` kan pas
  sinds git 2.42).
- **Te lange paden**: bestanden boven 259 en mappen boven 247 tekens (UTF-16, zoals Windows
  telt). **Turn on long paths** zet `core.longpaths` in de config van de repository, nooit
  globaal, en alleen op Windows.
- **Hoofdletters**: bestanden en mappen, ook `Docs/a` naast `docs/a`, en een bestand naast een
  map; alleen melden.
- **Gereserveerde namen**: apparaatnamen (ook `aux.txt`, `COM¹`, `conin$`), namen op een punt of
  spatie, en `<>:"\|?*` en stuurtekens, zoals Git for Windows ze weigert; alleen melden.
- **Regeleinden**: tekstbestanden zonder regel, bestanden met CRLF of gemengd in de index, en
  `core.autocrlf` met de scope. Een voorstel voor `.gitattributes` (`* text=auto` vooraan, de
  bestaande regels erna, `*.sh`/`*.bat`/`*.cmd` alleen als ze voorkomen) dat de gebruiker eerst
  ziet; de app schrijft het, commit niet, en weigert als het bestand intussen veranderde
  (`health_stale`).
- **Grote bestanden** boven 10 MB in de index, met grootte en of ze binair zijn; alleen melden.
- Go-tests per controle (lastige namen via `update-index --add --cacheinfo`, ook op git 2.43 in
  Linux) en Vitest-specs voor het rapport en de oplossingen. Zie *Repository health* in
  `ONTWIKKELEN.md`.

Daarna klaar (19 nov. 2026):
- **Renormalize files…** in de controle Line endings (als elk tekstbestand een regel heeft en er
  CRLF in de index staat): bevestiging met uitleg, dan `git add --renormalize .` (`HealthService.
  Renormalize`, met `GIT_LITERAL_PATHSPECS=0`), onder `acquire`, geweigerd bij een conflict. Niets
  wordt gecommit; wijzigingen in de werkmap van gevolgde bestanden gaan mee naar de index. Geen
  Ongedaan maken-record (alleen de index verandert). Go-tests en Vitest.
- **Unicode-controle**: namen die alleen in NFC/NFD verschillen, met de paden en de vorm van elk,
  als waarschuwing. Eigen ontleding (`health_unicode.go`) omdat `golang.org/x/text` niet in go.mod
  staat; Latijn, Grieks, Cyrillisch en Hangul.
- **Automatisch bij openen** (`HealthService.AutoCheck`, `HealthStore`, `HealthNotice`): na 4 s op de
  achtergrond, hooguit één keer per repository per sessie, afbreekbaar, overgeslagen boven 50 000
  paden; alleen een melding bij een waarschuwing, met Review… en Dismiss.

Ongedaan maken (19 nov. 2026): **Turn on long paths** en **Write .gitattributes** staan nu in de lijst
van Ongedaan maken (`UndoLongPaths`, `UndoGitattributes`). Bij `core.longpaths` bewaart het record de
waarde van ervoor in de config van de repository (leeg is: de sleutel stond er niet, en gaat weer weg);
stond hij al aan, dan komt er geen record. Bij `.gitattributes` bewaart het de oude inhoud en of het
bestand er was (`undoRecord.Text`, `Existed`; de inhoud die de app schreef is `After`, als sha256).
Ongedaan maken weigert als de instelling (`config_changed`) of het bestand (`file_changed`) intussen
anders is, zodat een latere keuze van de gebruiker blijft staan; `restoreGitattributes` controleert dat
vlak voor het schrijven nog eens (`health_stale`). Go-tests (`TestUndoEnableLongPaths`,
`TestUndoWriteGitattributes`); de dialoog ververst de lijst na elke oplossing. **Renormalize files…**
heeft geen record: alleen de index verandert.

Sinds 39 verwijzen grote bestanden naar `git lfs track` (of eerst installeren), en is er een controle
Git LFS. Van 31 is niets meer open.

## Geschiedenis die vragen beantwoordt

### 32. Geschiedenis van regels (`git log -L`)

Regels selecteren in Blame of in de diff, en dan **History of these lines**: elke commit die
precies die regels veranderde, met alleen dat stuk van de diff. Ook voor een functie
(`-L :<naam>:<bestand>`). Nuttiger dan de historie van het hele bestand, en weinig clients hebben
het.

Klaar (19 nov. 2026):
- Regels kiezen in Blame met een klik op hun nummer (Shift voor een reeks) of door hun tekst te
  selecteren; in de diff van Historie en Wijzigingen door tekst te selecteren, of de regel onder de
  muis. Dan in het rechtsklikmenu **History of these lines**, **History of this function** (als er
  een kopregel boven staat: in Blame in het bestand, in de diff eerst in de hunk en anders achter de
  hunk-kop) of **History of a function…** met een invoerveld.
- Een paneel naast Blame, geen dialoog of eigen tab: de regels blijven zichtbaar naast hun
  geschiedenis, alles staat in de URL (`lines`, `fn`), dus Terug na een klik op een commit (die
  opent in Historie) komt er weer uit. Per commit alleen het stuk diff; hernoemingen erbij.
- Backend: `HistoryService.LineHistory` met `git log -L` (`internal/git/linelog.go`): het pad in het
  argument van `-L`, de revisie na `--end-of-options` en vooraf langs `ValidRevision` (hash of
  veilige refnaam), de functienaam letterlijk (BRE-escape), hoogstens 100 commits, afbreekbaar.
  Regels uit de werkmap rekent de backend om naar HEAD (`git diff --unified=0 HEAD`); nieuwe regels
  hebben nog geen geschiedenis. Gemeten op git 2.40, 2.43 en 2.54 (2.40 en 2.43 zetten geen
  `index`-regel in de uitvoer). Go-tests voor het parsen met meerdere commits en een hernoeming, de
  functie-modus (ook `Foo::bar`), de weigeringen en het omrekenen.

Voortgang (19 nov. 2026): het paneel toont hoe lang het zoeken duurt, naast Cancel, en zegt dat git geen
voortgang kan geven. Echte voortgang kan niet: `git log -L` loopt in één proces door de historie, zonder
uitvoer of voortgangsregel tot het klaar is (of de 100 commits vol zijn), en het aantal te doorlopen
commits is vooraf niet bekend, want het hangt af van waar de regels verdwijnen. Een percentage of balk
zou verzonnen zijn, dus er is er geen.

Teller (26 nov. 2026, issue 54): wel te geven is hoeveel commits git al vond. `git log -L` schrijft elke commit
weg zodra hij klaar is, dus `Runner.ReadTee` geeft de uitvoer ook aan een teller die de RS-tekens van het
formaat telt (`LineLogCounting`); `HistoryService.LineHistoryProgress(root)` geeft dat getal, en het paneel
vraagt het elke seconde samen met de klok: "Found 12 commits so far." Een totaal blijft onbekend; Cancel
blijft. Go-tests: een geschiedenis van 30 commits (teller groeit, eindigt op 30) en de service (teller 7,
daarna 0 bij een nieuwe, mislukte vraag); Vitest in `line-history-panel.spec.ts`.

Verwijderde regels naast gestagede wijzigingen (20 nov. 2026): in de ongestagede diff van Wijzigingen heeft een
verwijderde regel alleen een oude kant, en die is de index. Was er niets van het bestand gestaged, dan is de index
gelijk aan HEAD en volgt de app haar zonder meer. Is er wel iets gestaged, dan rekent de backend de regelnummers eerst
van de index om naar HEAD (`HistoryService.IndexLinesAtHead`, `Runner.IndexLinesAtHead` met `git diff --cached
--unified=0 HEAD`, dezelfde omrekening als bij de werkmap) en opent Blame op HEAD met die nummers. Een regel die zelf
gestaged is, staat niet in HEAD en heeft geen geschiedenis: de foutbalk meldt dat (`not_found`) en Blame opent niet.
Een gestagede hernoeming is niet uitgeprobeerd: de omrekening kijkt naar één pad, dus daar kan het ontbreken. `LineSource.resolve` in `line-history.ts` en `ChangesStore.indexLinesAtHead`
in de frontend. Go-tests `TestIndexLinesAtHead` en `TestIndexLinesAtHeadService` (met de geschiedenis van de
omgerekende regel); Vitest voor de store en de menu-actie.

### 33. Zoeken in de inhoud van wijzigingen (`-S`/`-G`)

Historie zoekt nu op bericht, auteur en pad (`HistoryQuery`). Een vierde veld zoekt in de
wijzigingen zelf: wanneer kwam een tekst erbij of verdween hij (`-S`), of met een reguliere
expressie (`-G`). Dat is traag op een grote repository: afbreekbaar, met voortgang, en eventueel
beperkt tot een pad.

Klaar (19 nov. 2026). In de toolbar van Historie een vierde veld, **Search changes**, met een keuze
**Text** (`git log -S`: waar de tekst erbij kwam of verdween) of **Regex** (`git log -G`: commits
die regels toevoegden of weghaalden die erop passen), met dezelfde vertraging bij typen als de
andere velden.
- Backend: `HistoryQuery.Content` en `ContentRegex`, naar `LogOptions` in `internal/git/log.go`;
  de rest in `internal/git/pickaxe.go`. De waarde gaat als één argument vast aan de optie, nooit via
  een shell. Een ongeldige regex geeft `invalid_regex` met de uitleg van git. Combineerbaar met
  bericht, auteur, pad en All branches, zonder graph; zonder onderscheid in hoofdletters, net als
  de andere velden (in git geldt `-i` voor alles tegelijk).
- Afbreekbaar: een nieuwe zoekopdracht of **Cancel** annuleert de vorige via de context, en dat
  stopt git. Intussen staat in de toolbar hoe lang het zoeken al duurt. Een gefilterde historie
  wacht niet meer op de mutex van de graph. Resultaten in pagina's zoals altijd (`loadMore`).
- Gekozen: geen `--pickaxe-regex`, geen `--text` en geen maximum; zie *Zoeken in de wijzigingen*
  in `ONTWIKKELEN.md` voor waarom.
- In de details van een gevonden commit staan de bestanden met een treffer bovenaan, met het label
  **match**, en het eerste is gekozen (`HistoryService.ContentMatches`).
- Go-tests voor `-S` (erbij en weg), `-G`, de combinatie met pad en bericht, een zoekterm die op een
  optie lijkt, een ongeldige regex, afbreken en de treffers per bestand; Vitest-specs voor het veld,
  de keuze, Cancel, de fout en de details.

MCP: `get_log` kent `content` (`-S`) en `contentRegex` (`-G`), met dezelfde controle en limiet
(500 tekens) als `search`, `author` en `path`; `contentRegex` zonder `content` is een fout.

Voortgang en volgende pagina (19 nov. 2026): `git log` geeft geen voortgang en `--skip` telt treffers, dus een
volgende pagina begon steeds opnieuw. Nu zoekt de backend in stappen: `git rev-list --date-order` geeft goedkoop
alle commits in logvolgorde, en `git log --no-walk=unsorted --stdin -S/-G` doorzoekt er steeds 500
(`internal/services/searchscan.go`, `internal/git/pickaxescan.go`). Een sessie per repository onthoudt hoe ver
het is, dus een volgende pagina gaat verder bij de eerstvolgende commit (niet via `<hash>^`: dat mist commits
van zijbranches bij merges en bij All branches). De treffers zijn gelijk aan die van `--skip` (Go-test). Echte
voortgang: `HistoryService.SearchProgress` geeft `checked` en `total`; de toolbar toont "1,500 of 20,000 commits
checked" naast de klok. Go-tests voor de pagina's, een offset zonder sessie, afbreken en de filters; Vitest voor
het opvragen van de voortgang (en stoppen bij Cancel) en de toolbar.

Hernoemingen (20 nov. 2026, nagekeken): zoeken in de wijzigingen van één bestand volgt het over hernoemingen heen.
Dat deed de code al (`FollowsRenames` houdt zo'n zoekopdracht buiten de stappen, en `Log` geeft dan `--follow`), maar
er was geen test en de roadmap noemde het nog open. Met echte git nagemeten: `git log --follow -S<tekst> -- nieuw.txt`
vindt de commit waarin de tekst onder de oude naam erbij kwam, en zonder `--follow` verschijnt de hernoem-commit in
plaats daarvan. Go-test `TestContentSearchFollowsARenamedFile`, die faalt als `--follow` weggaat.

Bewust zo gelaten: dat zoeken gaat niet in stappen, dus zonder voortgang (alleen de klok) en met `--skip` vanaf het
begin voor een volgende pagina; zo werkt ook de MCP-tool `get_log`. `--follow` werkt niet met `--no-walk`. Een eigen
route (eerst de commits van het bestand met hun namen opvragen, dan stap voor stap doorzoeken met alle namen als
pad) zou voortgang geven, maar kan commits meenemen die een ander bestand met een van die namen raakten. Voor één
bestand is zoeken snel genoeg: git doorloopt alleen de commits die het raken. Dat is geen open punt meer.

### 34. Slimmere Blame

- Opmaakcommits overslaan met `.git-blame-ignore-revs` als de repository dat bestand heeft (alleen
  het bestand ín de repository; de assistent mag `--ignore-revs-file` niet, om een andere reden).
- Verplaatste en gekopieerde regels volgen (`-M`, `-C`), als keuze in de toolbar.
- **Blame before this change**: dezelfde regel bekijken in de versie vóór de commit die hem het
  laatst raakte.

Klaar (19 nov. 2026):
- **Ignore listed commits** in de toolbar, standaard aan en onthouden, alleen als de repository
  `.git-blame-ignore-revs` heeft: Blame met `--ignore-revs-file` (`HistoryService.BlameWith`). Alleen
  het gewone bestand in de werkmap (geen link). Git slaat een onbekende volledige hash stil over en
  stopt bij een verkorte (2.40, 2.43, 2.54); de app controleert het bestand vooraf en toont dan de
  blame zonder, met de regel die niet klopt. Uit leegt ook `blame.ignoreRevsFile` uit de config. De
  regels van de assistent bleven zoals ze waren.
- **Moved lines** in de toolbar: niet volgen, binnen het bestand (`-M`) of ook uit andere bestanden
  (`-C`), onthouden per gebruiker. Een andere keuze laat de regels staan tot de nieuwe er zijn.
- **Blame before this change** in het rechtsklikmenu: de ouder en het pad daar uit `previous` in
  `git blame --porcelain`, en de regel uit het regelnummer in de commit; Terug gaat terug. De kop
  zegt "before <commit>".
- Go-tests voor de ignore-revs-file (aan, uit via de config, ongeldig, door git geweigerd, een
  link), -M/-C en de blame van de ouder over een hernoeming; Vitest-specs voor selectie, menu,
  toolbar en paneel. Zie *Blame en de geschiedenis van regels* in `ONTWIKKELEN.md`.

MCP: `get_blame` kent `ignoreRevs` en `moves` (`off`, `file`, `files`). De agent geeft nooit een
pad: de service kiest alleen het gewone `.git-blame-ignore-revs` in de repository, zodat
`--ignore-revs-file` (voor de assistent verboden) geen bestand van buiten kan lezen. Zonder
keuzes blijft git zijn eigen standaard (ook `blame.ignoreRevsFile`); met alleen `moves` is
`ignoreRevs` uit.

Nog open: het regelnummer in de ouder is bij benadering (de regel veranderde juist daar).

## Krachtige git-functies, maar veilig

### 35. Interactieve rebase als editor

Commits van een branch in een lijst: slepen om de volgorde te veranderen, en per commit pick,
reword, squash, fixup of drop. De app maakt de todo-lijst zelf en geeft hem aan git via
`GIT_SEQUENCE_EDITOR` (zoals askpass de app als helper gebruikt); berichten via `GIT_EDITOR`.
Stopt de rebase voor een conflict, dan neemt de operatiebalk het over (`features/operation`);
daarna kan alles terug met Undo (`ORIG_HEAD`). Standaard alleen voor commits die nog niet gepusht
zijn, met een waarschuwing daarbuiten.

**Klaar (19 nov. 2026).** In Historie: rechtsklik op een commit van de huidige branch,
**Interactive rebase from here…**. De editor toont de commits tot HEAD, de oudste boven; per commit
pick, reword, edit, squash (met een voorgesteld bericht voor het geheel), fixup of drop, en slepen
of de pijltjes op de greep voor de volgorde. Eronder wat er gaat gebeuren.
- De app is zelf `GIT_SEQUENCE_EDITOR` en `GIT_EDITOR` (`internal/rebaseedit`, herkend in `main.go`
  vóór askpass), met een vast argument en de todo-lijst en berichten in bestanden; geen shell met
  invoer van de gebruiker. De sequence editor weigert als git andere commits voorstelt dan in de
  editor stonden. Een eigen `core.commentChar` houdt regels als `#12` in een bericht.
- Gekozen: **geen `--rebase-merges`**. Een merge-commit in het bereik geeft een weigering met uitleg
  (`rebase_merge`); de app herschrijft alleen een rechte lijn.
- Gepushte commits zijn gemarkeerd. Wat bovenaan ongewijzigd blijft, laat git staan; herschrijft de
  lijst een gepushte commit, dan waarschuwt de editor dat er geforceerd gepusht moet worden en start
  hij pas na een vinkje (de backend controleert dat ook).
- Een conflict of edit neemt de operatiebalk over (bij een edit zonder Skip); voortzetten krijgt de
  app weer als editor, zodat een latere reword of squash zijn bericht krijgt. Na afloop terug met
  Undo, via het herstelpunt dat Undo al gebruikt.
- Getest op git 2.40.1 (Docker), 2.43 (WSL) en 2.54 (Windows): Go-tests voor de todo-lijst, reword,
  squash, fixup, drop, volgorde, conflict en verder, overslaan, afbreken, edit, Undo, gepushte
  commits en de weigeringen; Vitest voor de editor, de waarschuwing en de operatiebalk.

### 36. Bisect met knoppen

Een goede en een foute commit kiezen, en dan per stap **Good**, **Bad** of **Skip**, met hoeveel
stappen er nog zijn. Of automatisch met het testcommando dat de merge-wachtrij al per repository
kent (`git bisect run`). Een lopende bisect toont de operatiebalk, net als een merge, met
**Stop bisect**.

**Klaar (19 nov. 2026).** In Historie: rechtsklik, **Mark as bad (start bisect)…** of **Mark as
good (start bisect)…**, met de andere kant (hash, branch of tag) in de dialoog of later in de
lijst. Daarna de operatiebalk met de commit die getest wordt, ongeveer hoeveel stappen er nog zijn,
**Good**, **Bad**, **Skip**, **Run test command** en **Stop bisect**; in de lijst de labels
testing, good, bad, skipped en aan het eind first bad, met **Show commit**. Zie *Bisect* in
`ONTWIKKELEN.md`.
- Gekozen: de automatische lus draait in de app, niet via `git bisect run`: het testcommando van
  de wachtrij per stap zoals de wachtrij het draait (Job object), met de uitvoer per stap en
  **Cancel run**. De exitcodes volgen `git bisect run` (0 good, 125 skip, 1–127 bad; vanaf 128
  stopt hij). Zonder testcommando vraagt de knop erom.
- Een bisect uit de terminal herkent de app als bewerking (`BISECT_START`), met zijn eigen termen,
  paden en `--first-parent`. Tijdens een bisect toont Historie `refs/bisect/*` mee.
- Veilig: weigert met ongecommitte wijzigingen in gevolgde bestanden; **Stop bisect** breekt eerst
  de lus af en kan altijd terug, of blijft staan als de begin-branch weg is.
- Getest op git 2.43 (WSL) en 2.54 (Windows): Go-tests voor handmatige stappen met skip, de lus
  met een echt testcommando (exit 0, 1 en 125), exitcode 9009, afbreken en stoppen tijdens de lus,
  alleen overgeslagen commits, eigen termen en paden, een bisect uit de terminal en de weigeringen;
  Vitest voor de menu-items, de labels en de balk.

Logboek (20 nov. 2026): **Stop bisect** bewaart het logboek (`git bisect log`) in de git-map van de worktree
(`git-client-mx-bisect.log`, `Runner.SaveBisectLog`); **Replay last bisect** in het menu van een commit in
Historie speelt het opnieuw af (`BisectService.Replay`, `git bisect replay` op dat eigen bestand, nooit een
pad van de aanroeper), met dezelfde weigeringen als Start. **Copy log** in de balk zet het logboek van de
lopende bisect op het klembord (`BisectService.Log`). `BisectState.SavedLog` zegt of er iets te hervatten is.
Go-test `TestBisectKeepsItsLogAfterStopAndReplaysIt`; Vitest voor de knop en het menu. `git bisect visualize`
opent gitk en blijft weg: Historie toont de bisect al met `refs/bisect/*` en labels.

Bisect met `--no-checkout` (20 nov. 2026): een bisect uit de terminal die de werkmap met rust laat, test de app nu ook
automatisch. `Run test command` zet elke commit in een tijdelijke kopie (`Runner.ExportCommit`: een eigen tijdelijke index met
`read-tree` en `checkout-index --prefix`, zonder `.git`, zonder worktree-registratie en zonder iets aan de repository te
veranderen), draait het testcommando daar en haalt de kopie weg; de uitvoer van de stap zegt het. De werkmap en
ongecommitte wijzigingen doen niet mee, dus `Run` vraagt er geen schone werkmap voor. Verschil met een gewone run: een
verse kopie heeft geen geïnstalleerde afhankelijkheden of gegenereerde bestanden, en een commando dat de repository nodig
heeft (`git describe`) werkt er niet. Go-tests voor de export (de werkmap blijft ongemoeid, weigeringen) en voor een
bisect met eigen wijziging in de werkmap; Vitest voor de knop.

### 37. Ondertekende commits

De app beheert al SSH-sleutels (`internal/sshkeys`). Daarmee commits ondertekenen
(`gpg.format=ssh`, `user.signingkey`, `commit.gpgsign`), aan te zetten in Instellingen bij de
SSH-sleutels. Historie toont of een commit ondertekend en geverifieerd is (`%G?`, met een
`allowedSignersFile`). Later met 26: de publieke sleutel als signing key bij de forge zetten.

**Klaar (19 nov. 2026).** **Settings › Credentials › Commit signing**: een sleutel uit `~/.ssh`
kiezen, **Only in <repository>** of **All repositories**, eerst zien wat er in de git-config
verandert, dan **Apply**; uitzetten op dezelfde manier. Zie *Ondertekende commits* in
[ONTWIKKELEN.md](ONTWIKKELEN.md).
- `SigningService` (`internal/services/signing.go`) met `Signing`, `PlanSigning`, `ApplySigning`,
  `Signatures` en `TagSignatures`. Globaal alleen als de gebruiker het kiest; wie met GPG of X.509 ondertekent,
  houdt dat tot hij **Replace GPG signing with this SSH key** aanvinkt (anders `signing_gpg`).
- Ondertekenen doet git zelf, ook bij revert, cherry-pick, merge, de interactieve rebase en de
  proef-merge van de wachtrij. Een mislukte ondertekening krijgt overal een eigen foutcode met
  uitleg: `signing_passphrase`, `signing_program`, `signing_key_missing`, `signing_failed`. Een
  sleutel met passphrase vraagt via de askpass-dialoog van de app; annuleren of geen askpass geeft
  meteen een fout, git blijft nooit hangen.
- Historie: een schild bij de ondertekende commits in beeld (geverifieerd, niet geverifieerd, fout,
  verlopen, ingetrokken) en in de details door wie, welke sleutel (ook "your key …") en waarom
  niet geverifieerd. Eerst één `git cat-file --batch` voor wie ondertekend is; alleen die laat de
  app door git controleren (`%G?`, `%GS`, `%GK`), met een cache per allowed-signers-bestand.
  Zonder allowed-signers-bestand: "signed, not verified", met de vingerafdruk uit de handtekening.
- Ondertekende tags: **Create tag…** in Historie vraagt naam, bericht en (met een sleutel) een vinkje
  om te ondertekenen; de tag is dan `git tag --sign`. Na afloop controleert de app of de tag echt een
  handtekening heeft, want git 2.43 maakt bij een mislukte ondertekening toch een niet-ondertekende
  tag en eindigt met exitcode 0; die tag gaat dan weer weg, met dezelfde foutcodes als bij een
  commit. Branches toont een schild per ondertekende tag, gecontroleerd met `git verify-tag`
  (`TagSignatures`, zelfde cache en redenen als bij commits).
- **Set up verification…** (of een vinkje bij aanzetten) maakt een allowed-signers-bestand met de
  eigen sleutel en e-mail in de map van de app (naast `settings.json`), niet in de home; een ander
  bestand dat git al gebruikt, laat de app staan.
- Getest op git 2.43 (WSL) en 2.54 (Windows): Go-tests met een tijdelijke ed25519-sleutel voor
  instellen per repository en globaal (`ownGlobalConfig`), GPG laten staan, een ondertekende en
  een niet-ondertekende commit, verificatie met en zonder allowed signers, uitzetten, een sleutel
  die weg is (ook bij revert) en een passphrase zonder antwoord; Vitest voor de instellingen, de
  store en de weergave in Historie.

Nog open:
- De publieke sleutel als signing key bij de forge zetten kan sinds 20 nov. 2026 (met 26): onder *Commit signing*
  staat **Add <sleutel> to <host>** als de forge GitHub, GitLab, Forgejo of Gitea is en er een token voor is
  (`ForgeService.SigningKeySupport`, `AddSigningKey`, `forge.SigningKeyUploader`). GitHub krijgt `POST /user/ssh_signing_keys`,
  GitLab `/user/keys` met `usage_type: signing`, Forgejo en Gitea `/user/keys` alleen-lezen. Alleen de publieke sleutel
  gaat mee, met de titel "Git Client MX (<naam>)"; kent de forge hem al, dan is dat geen fout. De sleutel wordt gelezen
  uit de eigen SSH-map op naam, nooit uit een pad van de frontend. Go-tests voor de drie adapters, de meldingen "al
  aanwezig" en de service; Vitest voor het blok.
- `tag.gpgsign` zet de app bewust niet aan (zie ONTWIKKELEN.md).
- GPG of X.509 instellen via de app kan sinds 20 nov. 2026: onder de SSH-sleutels in Instellingen kies je het
  type, **Find my keys** vraagt `gpg --list-secret-keys --with-colons` (of `gpgsm`) en een sleutel kiezen geeft
  een overzicht van `gpg.format`, `user.signingkey` (de vingerafdruk) en `commit.gpgsign` (`SigningEnableGPG`,
  `SigningService.GPGKeys`, `git.ListGPGKeys`). De app start het programma alleen op een klik en neemt het
  uit de *globale* config (`gpg.program`, `gpg.x509.program`), nooit uit die van een repository, want die kan een
  ander programma kiezen. Alleen hexadecimale sleutels (geen e-mailadres, geen optie). Nog niet: een sleutel
  maken of intrekken, en de passphrase vraagt gpg zelf (pinentry). Go-tests voor het parsen en plannen, Vitest
  voor het blok in Instellingen.- Een tag heeft een detailweergave (19 nov. 2026): **Details…** in het menu van een tag in Branches toont
  commit, volledig bericht, tagger met tijd en bij een ondertekende tag formaat, uitslag met reden,
  ondertekenaar, sleutelvingerafdruk en of het een eigen sleutel is. `BranchService.TagDetails`
  (`Runner.TagDetails`, één `for-each-ref`); de handtekening komt van `TagSignatures`. *Create tag…*
  staat ook in Branches: **New tag** in de werkbalk (op HEAD) en **Create tag here…** in het menu van
  een lokale branch (op de tip), met dezelfde dialoog en `BranchStore.createTag`.
- Een bestaande tag achteraf ondertekenen kan sinds 19 nov. 2026 (**Sign tag…** in het menu van een
  ongetekende tag in Branches; `BranchService.SignTag`, `Runner.SignTag`). De ondertekende tag komt
  eerst onder een tijdelijke naam (`git-client-mx-signing-…`) en gaat pas na controle met
  `update-ref` naar de echte naam: `git tag -f -s` zou bij een mislukte ondertekening (git 2.43)
  een niet-ondertekende tag onder de oude naam achterlaten. Het bericht is verplicht (de weergave
  stelt het oude voor), ongedaan maken zet het oude object terug (`UndoSignTag`). De app pusht
  geen tags: een al gepushte tag blijft op de remote zoals hij was.
- Na een mislukte ondertekening bij een revert (20 nov. 2026) staan de wijzigingen gestaged en loopt er geen bewerking.
  De foutbalk in Historie biedt dan **Try again** (de revert opnieuw, als de ondertekening intussen werkt) en **Discard
  changes** (een harde reset naar HEAD, na een snapshot). Alleen als de werkmap er vooraf schoon was en HEAD, bewerking
  en werkmap sindsdien niet veranderden (`OperationService.FailedPick`, `failed_pick.go`): anders weet de app niet wat
  van de revert is en zou een harde reset eigen werk meenemen. Een cherry-pick heeft dit niet nodig: git laat
  `CHERRY_PICK_HEAD` staan, dus de balk met **Continue** en **Abort** dekt het al. Go-tests `TestFailedRevertCanBeDiscarded`
  en vier andere; Vitest in `failed-pick-actions.spec.ts`.
- Een commit die door de proef-merge van de wachtrij ondertekend wordt, vraagt bij een sleutel met
  passphrase zonder ssh-agent midden in de wachtrij om de passphrase. Dat blijft zo, bewust: `Land` zet precies de geteste
  commit in de basis, dus de proef-merge moet ondertekend zijn, en een vraag is dan beter dan een ongetekende merge.

## Bereik

### 38. macOS en Linux als volwaardige platforms

De app leunt nu op Windows: DPAPI voor de sleutels (`internal/credstore`), Windows
Referentiebeheer bij Credentials, een Job object voor het testcommando
(`internal/desktop/shell_windows.go`), ConPTY voor de terminal, en een NSIS-installer met updates
daarvoor (`internal/update`). Wails draait op beide, en `build/darwin` en `build/linux` staan er
al; CI test op Linux. Te doen: Keychain en libsecret, procesgroepen, een pty, een `.dmg` (met
ondertekenen en notariseren) en een AppImage of pakket, en updates per platform. Eerst een plan per
onderdeel; het is een eigen project.

**Won't do (20 nov. 2026):** de komende maanden niet. Wat hierboven staat, blijft als beschrijving van wat er zou moeten
gebeuren als het ooit wel komt; de CI op Linux blijft de enige dekking buiten Windows.

### 39. Submodules en LFS

De status kent nu alleen een vlag `Submodule` (`internal/git/status.go`). Submodules tonen met hun
commit en of ze achterlopen, bijwerken en initialiseren, en openen als eigen tab. LFS: een
pointer-bestand in de diff tonen als "LFS-object" met de grootte, in plaats van de tekst van de
pointer; controleren of `git lfs` er is. Locks later.

Klaar (19 nov. 2026):
- **Submodules in Changes:** een groep **Submodules** onder de gewijzigde bestanden, alleen als de
  repository submodules heeft: per submodule de toestand (niet geïnitialiseerd, up to date, andere
  commit, met eigen wijzigingen, conflict, niet in de index), de commit die er staat tegenover de
  vastgelegde, en **Initialize**, **Update** en **Open** (als eigen tab); **Update all** voor alles.
  Gekozen voor Changes in plaats van een eigen tab: daar verschijnt een gewijzigde submodule al, en
  daar beslis je bijwerken of committen. Alleen het eerste niveau, met een aanwijzing bij geneste
  submodules. Backend: `SubmoduleService` (`internal/services/submodules.go`) en
  `internal/git/submodule.go`, met hoogstens vier git-processen plus één per submodule op een
  andere commit, en geen enkel zonder `.gitmodules`.
- **Initialize en Update** = `git submodule update --init -- <paden>`, als synchronisatie met
  voortgang, afbreken en aanmelden via askpass (operatie `submodules`). Elk adres gaat eerst door
  `CheckSubmoduleURL`: `ext::` en andere transport-helpers, onbekende schema's en een host of adres
  met `-` ervoor weigert de app (`unsafe_url`), en `-c protocol.ext.allow=never` blokkeert `ext`
  ook in de git-processen die de submodule klonen, zelfs met `protocol.allow=always`.
- **Een gewijzigde submodule** staat in de lijst met het label **submodule**; de diff toont de
  commit ervoor en erna (en of hij eigen wijzigingen heeft) in plaats van `Subproject commit …`,
  met **Update** en **Open as tab** erboven.
- **Clone:** **Include submodules** (standaard aan) kloont met `--recurse-submodules`.
- **LFS:** een pointer in een diff heet **LFS object**, met de grootte (en oud en nieuw), ook
  zonder git-lfs en overal waar de app een diff toont; **Show pointer text** toont de tekst. Gebruikt
  de repository LFS (`filter=lfs` in een `.gitattributes`) maar ontbreekt git-lfs (`git lfs
  version`), dan staat in Changes een melding met uitleg en **Check again**. Repository health heeft
  een controle Git LFS, en verwijst bij grote bestanden naar `git lfs track` of eerst installeren.
- De dialoog van Repository health laadt nu pas bij het openen: de eerste bundel ging van ~994 naar
  989 kB, met submodules en LFS erbij.
- Go-tests met een lokale bare repository als bron van de submodule (alle toestanden, Initialize,
  Update, een gewijzigde submodule in status en diff, clone met submodules, een gevaarlijke URL,
  `ext::` met `protocol.allow=always`, en het herkennen van een LFS-pointer), ook op git 2.43 in
  Linux, en Vitest-specs voor de lijst, de store, de acties, de LFS-weergave en de clone-keuze. Zie
  *Submodules en LFS* in [ONTWIKKELEN.md](ONTWIKKELEN.md).

LFS-locks (19 nov. 2026): in Changes een groep **LFS locks** onder Submodules, alleen als de
repository LFS gebruikt en git-lfs er is: wie welk bestand heeft vastgelegd en sinds wanneer, met
**Unlock** (**Force unlock** met een bevestiging bij een slot van een ander, **Unlock anyway** bij
een bestand met ongecommitte wijzigingen), **Lock file…** en **Refresh**. De app laat `git lfs` het
werk doen, met de logins van git. Let op: `git lfs locks --json` meldt een server die weg is, een
404 of een ontbrekende login niet (exitcode 0 en `[]`); de app controleert een lege lijst daarom
zonder `--json`, zodat een fout een melding is en geen lege lijst. Zie *Submodules en LFS* in
[ONTWIKKELEN.md](ONTWIKKELEN.md).

Pull en afbeeldingen (19 nov. 2026): **Pull LFS files** in de groep LFS locks van Changes
(`LFSService.Pull`, `git lfs pull`, met `GIT_LITERAL_PATHSPECS=0`: de runner zet 1, en git-lfs laat de
pointers dan stil staan, zonder fout). Een afbeelding in LFS toont de diff als afbeelding: de
afbeeldingen (`imageLoader`) vervangen een pointer door het object uit `lfs/objects`
(`Runner.LFSObject`, de gedeelde git-map), en zonder object staat er `ImagePair.lfsMissing` en een
verwijzing naar Pull. Alle vijf de plekken met afbeeldingen (Changes, Historie, Compare, Lost & found,
snapshots) doen het.

Restpunten (19 nov. 2026):
- **`submodule sync`:** de lijst meldt een submodule waarvan het adres in `.gitmodules` afwijkt van
  dat in `.git/config` (`Submodule.GitmodulesURL`; een relatief adres als `../lib.git` telt niet, want
  git zet dat bij het initialiseren om), met de knop **Sync address** (`SubmoduleService.Sync`,
  `git -c protocol.ext.allow=never submodule sync -- <paden>`). Het nieuwe adres gaat eerst door
  `CheckSubmoduleURL`, want sync neemt het ongezien over. Zonder netwerk.
- **Palette:** commando's **Update submodules**, **Sync submodule addresses from .gitmodules** (alleen bij
  een afwijkend adres), **Pull LFS files**, **Push LFS files** en **Lock LFS file…**; ze staan er alleen
  als de repository submodules heeft, of LFS gebruikt en git-lfs er is. Ze gaan eerst naar Changes,
  waar de foutmelding van de actie staat.
- **Lockable bestanden:** de groep LFS locks toont de bestanden met `lockable` in `.gitattributes`
  die alleen-lezen staan en geen slot hebben, met **Lock** (`LFSService.Lockable`:
  `git lfs ls-files --name-only`, één `git check-attr -z --stdin lockable` en een stat per bestand;
  hoogstens 2000 LFS-bestanden, daarboven staat er "the list is not complete"; geen netwerk). De
  post-commit-hook van git-lfs zet ze alleen-lezen, en `lfs lock` weer schrijfbaar. Welke al een slot
  hebben, filtert de weergave uit de sloten.
- **Force unlock zonder verify-API:** weigert de server een Unlock en zegt hij niet van wie sloten zijn
  (en lijst de server wel, en staat het slot er nog), dan is de fout `lfs_unlock_refused`; de lijst
  vraagt dan met de naam van het slot en de waarschuwing dat het van een ander kan zijn, en doet daarna
  `git lfs unlock --id=<id> --force`. Zonder force blijft het veilige pad (`unlock <pad>`) gelden.
- **Push LFS files:** knop in de groep LFS locks (`LFSService.Push`, `git lfs push <remote>
  refs/heads/<branch>` met `GIT_LITERAL_PATHSPECS=0`, remote van de upstream anders origin, tijdslimiet
  30 minuten, fouten `lfs_push_failed`, `detached`, `no_remote`, `lfs_missing`). `internal/lfsfake` kent
  daarvoor nu ook de batch-API en uploads.

Commits tussen oud en nieuw (19 nov. 2026): de samenvatting van een gewijzigde submodule in de diff toont
eronder wat erbij kwam (**New in the submodule**) en wat eraf ging (**No longer included**), per commit
met hash, onderwerp en auteur, hoogstens 50 per kant (daarboven staat "50+"). `SubmoduleService.Range`
(`old..new` en `new..old` in de werkmap van de submodule, alleen lezen, niets ophalen) en
`DiffSummary` (een `resource` die laadt zodra beide commits er zijn en verschillen). Is de submodule
niet uitgecheckt, of kent hij een van de commits niet (nog niet opgehaald), dan staat er een uitleg in
plaats van een lijst (`SubmoduleRange.Missing`).

Geneste submodules (20 nov. 2026): de lijst in Changes toont submodules in submodules, ingesprongen onder hun bovenliggende,
zodra die uitgecheckt is (`SubmoduleService.tree`, `Submodule.Parent` en `Depth`; hoogstens 4 niveaus en 200
submodules). Het pad is dat vanaf de geopende root ("libs/mid/deps/inner"). Initialize, Update, Sync address, Open en het
menu werken er ook op: de app draait git vanuit de repository waar de submodule in staat (`byOwner`). **Update all**
gaat niveau voor niveau, want wat in een submodule staat weet git pas na zijn Initialize. Elk adres in de boom
loopt langs `CheckSubmoduleURL`. Go-tests met een bare repository met een submodule met een submodule (lijst, Initialize
van boven naar beneden, Update all, Range en Sync); Vitest voor de ingesprongen lijst.
