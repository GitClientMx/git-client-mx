# Werkvoorraad voor agents, 26 nov. 2026

Dit zijn alle punten die op 25 nov. 2026 in `docs/` nog open stonden en die in de code zijn
nagelopen. Wat al gedaan of besloten was, staat sinds `1b0a937` niet meer als open in de docs.

Elk punt is één opdracht voor één agent in een eigen worktree. Lees eerst de **bron**: daar staat
het hele voorstel. Dit document zegt wat er nog moet gebeuren. **Raakt** noemt de bestanden die
waarschijnlijk veranderen. Punten die dezelfde bestanden raken, gaan na elkaar (zie *Volgorde*).
De grootte komt uit de bron waar die er een gaf: **S** is een dag of minder, **M** een paar dagen,
**L** een week of meer.

Bij **eerst vragen** noemde het voorstel dit onderdeel bewust "niet" of "later". Schrijf dan eerst
een kort ontwerp in het brondocument en meld met `report_status` `waiting` (met `options`) dat de
gebruiker moet kiezen. Bouw pas na een ja.

## Werkwijze voor elke agent

- **Branch.** Werk in je eigen worktree op een eigen branch. Merge `main` in je branch voordat je
  done meldt. Push niet en merge niet zelf in `main`.
- **MCP.** Roep `who_edits` aan voordat je bestanden wijzigt, en `record_intent` na elke commit.
  Meld `report_status` `done` als je klaar bent. Kijk daarna met `get_queue_feedback` wat de
  wachtrij vond, en los dat op zonder tests over te slaan of meldingen te onderdrukken.
- **Taal.** Commentaar, docs en commitberichten zijn Nederlands: een onderwerpregel plus toelichting,
  afgebroken op ±72 tekens, zonder attributieregels. De interface is Engels en kort.
- **Skills.** Laad `typescript-code-style` en `scss-conventions` voordat je TypeScript of SCSS
  schrijft.
- **Tests.** Draai nooit langer dan 2 minuten per run: zet een harde `timeout 120`. Draai alleen wat
  je raakt, met `wails3 task test:changed` (Go in WSL, zie [ONTWIKKELEN.md](ONTWIKKELEN.md)). Draai
  geen `go test ./...` en geen Go-tests native op Windows.
- **Credentials.** Zet nooit een echte credential helper in een test: `credential.helper=manager`
  wiste ooit echte logins.
- **Forges.** De app is forge-neutraal: GitHub, GitLab en Forgejo/Codeberg zijn gelijkwaardig,
  herkend aan de remote. Registreer geen kosten of tokens.
- **Bindings.** Na een wijziging in de Go-API: `wails3 generate bindings -f '' -clean=true
  -time-type=Date -ts`. De diff mag alleen toevoegen wat jij toevoegde. Werk ook
  `frontend/src/app/core/wails/backend.ts` en `frontend/src/app/testing/fake-backend.ts` bij.
- **Controles vóór done.** De Go-tests van je pakketten, `ng build` (nodig voor golangci-lint),
  golangci-lint, ESLint, en Vitest van je specs.
- **Verse worktree.**
  - Er is nog geen `node_modules`: draai eerst `npm ci --no-audit --no-fund` in `frontend/`.
  - Bouw `go build .` alleen met `-o` naar een tijdelijke map.
  - Kijk vóór elke commit naar `git diff --cached --stat`: er mag geen `.exe` en geen
    `frontend/dist` in staan.
- **Preview.** Gebruik een eigen poort vanaf 9881; 9878 is van de hoofdsessie.
- **Handleiding.** Een functie die de gebruiker ziet, is pas klaar met een bijgewerkte pagina in
  `site/src/content/docs`.
  - Neem knopnamen letterlijk uit de template.
  - Maak screenshots met `npm run e2e:build` en daarna `npm run screenshots:guide` in `frontend`.
  - Bekijk elk plaatje: dat het script slaagt, zegt niets over "Loading…" of een leeg paneel.
- **Bron bijwerken.** Zet in het brondocument wat er nu is en wat nog niet, en vink het punt hier af.

## Volgorde

Werk met hooguit twee agents tegelijk: de laptop gaat vanaf drie agents swappen. Dit zijn de
knooppunten waar agents elkaar raken:

- `internal/services/merge_queue.go`: A1–A6, F66 en F76.
- `frontend/src/app/features/dossiers/`: B1–B6.
- Het merge-dossier (`internal/services/merge_dossier.go`,
  `frontend/src/app/features/worktrees/merge-dossier-dialog.*`): veel F-punten.
- Altijd: de bindings, `backend.ts` en `fake-backend.ts`.

Voorstel, per regel twee punten die elkaar niet raken:

1. A1 + B6
2. A2 + C1
3. A6 + E1
4. A3 + B1
5. A4 + D1
6. B2 + D2
7. B3 + E2
8. B4 + D3
9. B5 + C3
10. Daarna A5 (na A3), C2, D4, D5, D6 en de F-punten. Bij F eerst die met waarde "Hoog" in
    [nice/README.md](nice/README.md): 62, 65, 66, 67, 72, 73, 84 en 88.

---

## A. De merge-wachtrij sneller maken

Bron: [ISSUE-MERGE-WACHTRIJ-SNELHEID.md](ISSUE-MERGE-WACHTRIJ-SNELHEID.md), met de metingen per
fase. Code: `internal/services/merge_queue.go` en `internal/services/wsl.go`.

### A1. Duur per fase meten en tonen (S)

- **Nu:** `QueueTest.DurationMs` (`merge_queue.go:88`) is de duur van het hele testcommando.
  Checkout, de kopie naar ext4 (WSL), het commando zelf en de Claude-review worden niet apart
  gemeten. Tests en review lopen parallel, en `wg.Wait()` (`merge_queue.go:735`) wacht op de
  langzaamste.
- **Opdracht:** leg per ronde vast hoe lang elke fase duurde: checkout met kopie, testcommando,
  review, en hoe lang er op de langzaamste gewacht werd. Zet de duren in `QueueItem`/`QueueTest` en
  toon ze op de kaart in de wachtrij en in het merge-dossier, bijvoorbeeld "tests 44 s · review
  1 min 12 s · checkout 3 s".
- **Klaar als:** een ronde laat de duren zien. Er is een Go-test met een nep-runner en Vitest voor de
  weergave.
- **Raakt:** `merge_queue.go`, `wsl.go`, `merge_dossier.go`,
  `features/worktrees/merge-queue.*` en `queue-card.ts` (de kaart), de bindings.

### A2. WSL aanbieden bij het eerste testcommando (S)

- **Nu:** het testcommando in WSL draaien is een stille keuze per repository
  (`settings.TestEnvironment`, `UseWSL` en `wslReady` in `wsl.go`). In WSL op ext4 duurt de suite
  ongeveer 2¾ minuut, in de Windows-shell veel langer.
- **Opdracht:** stelt de gebruiker op Windows een testcommando in, of test de wachtrij voor het eerst,
  en slaagt `wslReady`? Toon dan één keer het aanbod "Run tests in WSL (faster)", met uitleg. Ja zet
  de keuze voor die repository, Nee wordt onthouden. Stap nooit over zonder klik.
- **Klaar als:** het aanbod komt precies één keer, alleen als WSL bruikbaar is, en er zijn tests voor
  de keuze en het onthouden.
- **Raakt:** `wsl.go`, de instellingen, de plek in de frontend waar het testcommando wordt ingesteld.
- **Gedaan (26 nov. 2026, #34):** `settings.TestEnvironment.Declined` onthoudt een Nee (een Nee start niets
  opnieuw). `WorktreeActions.offerWsl` (`worktree-actions.ts`) toont het aanbod na het opslaan van een
  testcommando en bij de eerste `queueMerge`, alleen met `wslSupported`, een testcommando, een bruikbare
  distributie en zonder eerder besluit. Go-tests in `wsl_test.go` en `testenvironment_test.go`, Vitest in
  `worktrees-page.spec.ts`, handleiding `merge-queue.mdx`.

### A3. Eén blijvende proef-worktree per repository (M)

- **Nu:** elke ronde maakt een nieuwe map (`trialPath`, `merge_queue.go:829`) en checkt alles uit.
  In WSL kopieert `wslTrialScript` naar `~/.cache/git-client-mx/trials/`. De caches van npm en Go
  beginnen dus elke ronde koud.
- **Opdracht:** houd per repository één proef-worktree, en in WSL één kopie op ext4. Zet hem per
  ronde op de proef-merge met `git checkout --detach <merge>` en ruim op zonder de genegeerde caches
  weg te gooien. Beschrijf in het issue-document hoe je voorkomt dat een test slaagt op een
  overblijfsel van een vorige ronde. Backports, bisect, de mutatiecheck en de semantische controle
  gebruiken dezelfde trials-map: die mogen niet breken.
- **Klaar als:** de tweede ronde op dezelfde repository hergebruikt de map, en het issue-document
  toont metingen van vóór en na.
- **Raakt:** `merge_queue.go`, `wsl.go`.

### A4. Niet opnieuw testen na Land, als de gebruiker dat kiest (M)

- **Nu:** `Land` (`merge_queue.go:417`) zet de andere items terug (`restart`, `merge_queue.go:943`).
  Elk ervan doet daarna een volledige ronde opnieuw. Met N agents zijn dat tot N·(N+1)/2 rondes.
- **Opdracht:** een instelling per repository, standaard uit. Staat hij aan, dan hoeft een item na
  een Land niet opnieuw getest te worden als twee dingen gelden: zijn proef-merge past schoon op de
  nieuwe basis, en zijn bestanden overlappen niet met die van het gelande item (zelfde logica als
  `predict_merge` en `compare_refs`). Het item krijgt dan de status "ready, not retested", met de
  reden op de kaart en in het dossier.
- **Let op:** dit breekt de belofte "wat landt is precies wat getest is". Zeg in de UI dat een
  semantische botsing mogelijk blijft (A hernoemt iets, B roept het aan).
- **Klaar als:** er zijn Go-tests voor overlap, geen overlap en een conflict, en Vitest voor de
  status.
- **Raakt:** `merge_queue.go`, de instellingen, `merge-queue.*`, `queue-card.ts`.

### A5. Speculatief testen (L, eerst vragen)

- **Nu:** de wachtrij test één item tegelijk per repository.
- **Opdracht:** test item 2 al op `basis + item 1` terwijl item 1 nog loopt, zoals de merge queue van
  GitHub. Landt item 1, dan is item 2 al getest. Faalt item 1, dan begint item 2 opnieuw op de basis.
  Schrijf eerst een ontwerp in het issue-document: hoeveel items vooruit, wat er gebeurt bij een
  herstelronde, en wat dit aan CPU en geheugen op de laptop kost.
- **Hangt af van:** A3.
- **Klaar als:** de gebruiker het ontwerp heeft goedgekeurd, en daarna zijn er tests voor de drie
  uitkomsten.

### A6. De review houdt "ready" niet tegen (S)

- **Nu:** `wg.Wait()` wacht ook op de Claude-review, dus een trage review houdt het item in `testing`.
- **Opdracht:** zet het item op `ready` zodra de tests slagen. De review krijgt een eigen status
  (running, done, failed) op de kaart en in het dossier. Land vraagt een bevestiging zolang de review
  nog loopt of als hij bevindingen heeft.
- **Klaar als:** er zijn tests voor "ready terwijl de review loopt" en voor "een review met bevinding
  komt na ready".
- **Raakt:** `merge_queue.go`, `merge-queue.*`, `queue-card.ts`, `merge_dossier.go`.

---

## B. De dossiers afmaken

Bron: [ONTWERP-DOSSIERS.md](ONTWERP-DOSSIERS.md). De tabel "De soorten dossier" beschrijft elk vlak.
Lees ook [ONTWERPTAAL.md](ONTWERPTAAL.md). Code: `frontend/src/app/features/dossiers/`, de
bouwstenen in `frontend/src/app/shared/dossier/`.

### B1. Review-dossier: opmerkingen bij de regel, en "Changed since round 1" (M)

- **Gedaan (26 nov. 2026, #39):** opmerkingen van de gebruiker en bevindingen van Claude staan als rij onder hun regel (`shared/diff/diff-notes.ts`, `dossiers/review-notes.ts`); de knop heet **Changed since last round** (de app kent geen rondenummer) en opent `RoundDiff` met `auto`. Niet gedaan: commentaar schrijven in het dossier zelf, een opmerking over een regel buiten de hunks (die staat alleen in de lijst eronder), en opmerkingen van een forge-review in de diff.

- **Nu:** opmerkingen staan onder de diff. De vergelijking met de vorige ronde bestaat in het
  merge-dossier (`features/review/round-diff.ts`), maar niet als knop in de kop van het materiaal.
- **Opdracht:**
  - Toon de opmerkingen bij hun regel in de diff: die van de gebruiker (`local_review.go`) en die
    van Claude.
  - Zet de knop **Changed since round 1** in de kop van het materiaal; hij toont de range-diff
    tegenover de vorige ronde.
- **Raakt:** `review-dossier.*`, `review-evidence.ts`, `features/review/*`.

### B2. Your work-dossier: voorgestelde commits, Kept out en geparkeerd werk (M)

- **Gedaan (26 nov. 2026, #40):** **Grouped** (`dossiers/work-groups.ts`, op pakketbestanden, documentatie en map; **Stage only these**), **Kept out** (`internal/services/kept_out.go`, in de .git-map) en een kaart voor een van de vijf nieuwste stashes die dezelfde bestanden raakt. Bewust anders: `split.go` herschrijft bestaande commits en past dus niet op ongecommit werk, dus de groepen komen uit een pure functie (geen AI, geen kosten). Niet gedaan: een groep in één klik committen met eigen bericht, en groeperen op inhoud van de diff.

- **Nu:** het dossier toont "In the commit" en "Not in the commit", met daaronder het commitbericht.
- **Opdracht:**
  - **Grouped:** de wijzigingen als voorgestelde commits. Hergebruik de commit-splitser van 40
    (`internal/services/split.go`, `features/history/split-dialog.ts`).
  - **Kept out:** bestanden die de gebruiker bewust buiten de commit houdt, onthouden per
    repository.
  - **Bewijs:** een geparkeerde stash die dezelfde bestanden raakt.
- **Raakt:** `work-dossier.*`, `work-evidence.ts`, en `stash.go` (alleen lezen).

### B3. Conflict-dossier: twee kanten naast elkaar, en "Hand back to <agent>" (M)

- **Gedaan (26 nov. 2026, #41):** **Take this** bij elke kant van de merge-editor (ook in Changes), één zin van Claude onder het resultaat, en **Hand back to <agent>** (`internal/services/conflict_handback.go`) wanneer de worktree van de tab een agent is. Niet gedaan: Hand back voor een conflict in een andere worktree dan die van de tab, en de uitleg per conflict zodra de volgorde van de conflicten veranderd is.

- **Nu:** het materiaal is de merge-editor zoals in Changes.
- **Opdracht:**
  - Zet de twee kanten naast elkaar, elk met **Take this**. Daaronder staat het resultaat, met het
    voorstel van Claude en één zin waarom.
  - Zit het conflict in een agent-worktree, dan komt bij de beslissing **Hand back to <agent>**. Die
    stuurt het conflict als opdracht naar de agent, zoals Send back in de wachtrij
    (`queue_feedback.go`).
- **Raakt:** `conflict-dossier.*`, `conflict-evidence.ts`, de componenten van de merge-editor.

### B4. Question-dossier: het plan als stappen, en "Stop the agent…" (M)

- **Gedaan (26 nov. 2026, #42):** `report_status` kreeg optioneel `plan` en `step` (`AgentReporter.ReportPlan`, bewaard in `AgentStatus`, achterwaarts compatibel), het dossier toont **Its plan** (`dossiers/question-plan.ts`) en **Stop the agent…** sluit de terminal na een bevestiging. Niet gedaan: een plan dat de agent via de hooks meldt, en stoppen van een agent buiten de app.

- **Nu:** links staan de commits tot nu toe. Het plan van de agent kan pas getoond worden als hij het
  meldt.
- **Opdracht:**
  - Laat `report_status` (`internal/mcp/tools.go:462`) optioneel een plan meesturen: een lijst stappen
    en welke stap nu loopt. Bewaar het bij de agentstatus (`agent_status.go`) en toon het als
    volgorde.
  - **Stop the agent…** stopt na een bevestiging de terminal van de agent in de app
    (`terminals.go`). De bevestiging zegt dat ongecommit werk blijft staan.
- **Let op:** houd `report_status` achterwaarts compatibel. Werk de `instructions` en de pagina
  `mcp.md` in de handleiding bij.
- **Raakt:** `internal/mcp/tools.go`, `agent_status.go`, `terminals.go`, `question-dossier.*`.

### B5. Get it back-dossier: zoeken, Copy old code, één bestand terug, en bewijs (M)

- **Gedaan (26 nov. 2026, #43):** zoekveld (`searchMoments`), **Copy old code**, **Restore <bestand>** (op `browseFile` en `restoreFile`) en bewijskaarten voor een agent die het bestand bewerkt en de tests naast het bestand (`DossierService.TestsForFile`, alleen op naam). Niet gedaan: zoeken in alle bestanden van een snapshot (alleen de eerste paden die hij bewaarde), tests via co-change, en één bestand terug uit een snapshot van een andere worktree.

- **Nu:** er is een tijdlijn per dag met filter, plus Undo this, Restore these files en Restore as a
  branch.
- **Opdracht:**
  - Een zoekveld over de tijdlijn, op bestandsnaam en bericht.
  - **Copy old code**: de oude inhoud naar het klembord.
  - **Restore <bestand>** voor één bestand.
  - In het bewijs: een agent die dat bestand bewerkt, en de tests die het raken.
- **Raakt:** `restore-dossier.*`, `restore-timeline.ts`, `snapshots.go`.

### B6. Een melding opent het dossier van de agent (S)

- **Nu:** een klik op een melding van het besturingssysteem komt binnen in
  `frontend/src/app/app.ts:163` (`onAttentionOpen`). Die gaat naar `/worktrees` en selecteert de
  agent.
- **Opdracht:** open het dossier dat bij de stand van de agent hoort:
  - Waiting of Blocked: `/dossiers/question?worktree=<pad>`.
  - Done of in de wachtrij: `/dossiers/review?worktree=<pad>`.
  - Anders: de cockpit, zoals nu.

  Hergebruik de indeling uit `features/dossiers/dossier-list.ts`. Pas ook de tekst in
  `features/notices/notice-settings.ts` aan ("Clicking it opens the Worktrees…").
- **Klaar als:** er is Vitest voor de drie gevallen.
- **Raakt:** `app.ts`, `notice-settings.ts`, `dossier-list.ts`.
- **Gedaan (26 nov. 2026, #44):** `attentionTarget` in `dossier-list.ts` kiest de route uit dezelfde `buildDossiers`
  als de werkbak; `app.ts` navigeert ernaartoe met `?worktree=`. Vitest in `dossier-list.spec.ts`, tekst in
  `notice-settings.ts` en handleiding `agent-cockpit.mdx`.

---

## C. De frontend opruimen

Bron: [PLAN-ANGULAR-HERGEBRUIK.md](PLAN-ANGULAR-HERGEBRUIK.md).

### C1. De instellingen op ActionState (S)

- **Nu:** `core/state/action-state.ts` (busy en de laatste fout) zit in de stores. Deze componenten
  hebben nog hun eigen `busy` met `try … finally`:
  - `features/autostart/autostart-settings.ts`
  - `features/credentials/`: `auth-retry.ts`, `forge-settings.ts`, `identity-settings.ts`,
    `login-dialog.ts`, `login-settings.ts`, `signing-settings.ts`, `ssh-key-settings.ts`
  - `features/settings/`: `agent-notes.ts`, `settings-page.ts`, `small-things-settings.ts`,
    `snapshot-settings.ts`
- **Opdracht:** zet ze om naar `ActionState`, zonder dat het gedrag verandert. Het plan sloeg
  `login-dialog` bewust over, omdat annuleren daar een eigen afhandeling heeft. Zet die alleen om als
  dat gedrag gelijk blijft.
- **Klaar als:** de specs zijn ongewijzigd groen, ESLint is schoon, en de gebruiker ziet niets anders.
- **Gedaan (26 nov. 2026, #45):** alle twaalf componenten gebruiken `ActionState`, ook `login-dialog`
  (annuleren via `report`). Waar `load()` buiten een actie dezelfde fout vult, is er een apart `loadError`.
  Specs ongewijzigd groen.

### C2. FileDiffSelection, punt 5.3 (M, eerst vragen)

- **Nu:** stash, worktree en history hebben elk een eigen substate voor "gekozen bestand plus diff".
- **Opdracht:** vergelijk de drie stores. Schrijf in het plan wat gelijk is en wat niet, en of één
  gedeelde vorm de moeite waard is of beter achterwege blijft. Bouw pas na een ja.

### C3. Elke dialoog één keer bekijken (S)

- **Nu:** de dialogen kregen gedeelde stijlen (`styles/_dialog.scss`, breedtes 420, 480 en 560 px).
  Of iemand ze daarna allemaal heeft bekeken, staat nergens.
- **Opdracht:** open elke dialoog in een preview op je eigen poort, maak een screenshot, en noteer
  afwijkingen: afgekapte tekst, een verkeerde breedte, knoppen die onder elkaar vallen. Repareer
  kleine dingen en meld de rest.
- **Klaar als:** het plan heeft een lijst van de dialogen, met de uitslag per dialoog.

---

## D. Uit toekomst/

Bron: [toekomst/README.md](toekomst/README.md), met de voorstellen in
[toekomst/dagelijks.md](toekomst/dagelijks.md) en [toekomst/fundament.md](toekomst/fundament.md).

### D1. Een patch toepassen (49, S)

- **Gedaan (26 nov. 2026):** `internal/services/patch_apply.go` (Preview en Apply, ook als commit met `git am`), `features/patches/apply-patch-dialog.ts`, handleiding `apply-a-patch`. Niet gedaan: Ongedaan maken van een patch met conflicten (alleen de snapshot).

- **Nu:** Copy as patch en Save as patch bestaan (`internal/services/patches.go`,
  `features/patches/patch-actions.ts`). Een patch toepassen kan nog niet.
- **Opdracht:** **Apply patch…** in de palette en in Changes, uit een bestand of van het klembord.
  - Eerst `git apply --check`, met een voorbeeld van wat er verandert. `--3way` is een keuze.
  - Een patch in mailboxvorm (met een `From …`-kop) kan ook met `git am`.
  - Maak vooraf een snapshot en zet een regel in Ongedaan maken.
  - Test dat een pad buiten de repository geweigerd wordt.
- **Klaar als:** er zijn Go-tests met een schone, een botsende en een kapotte patch, Vitest voor de
  dialoog, en een handleidingpagina.

### D2. Config met herkomst (48, S tot M)

- **Gedaan (26 nov. 2026):** alleen lezen: `internal/services/config_list.go`, `internal/git/configlist.go` (met fuzz-doel), `features/settings/config-dialog.ts`, handleiding `git-config`. Bewerken (de tweede stap) is nog niet gebouwd.

- **Nu:** `.gitignore`, hooks en remotes zijn er (`gitignore.go`, `remotes.go`), config niet.
- **Opdracht:** een lijst uit `git config --list --show-origin --show-scope -z`, met per regel
  sleutel, waarde, scope en bestand, plus een filter.
  - Begin met alleen lezen.
  - Bewerken is een tweede stap, voor een vaste lijst veilige sleutels. Nooit sleutels die een
    programma starten: `core.editor`, `core.sshCommand`, `credential.helper`, `*.program`,
    `alias.*`.
- **Let op:** in config kunnen geheimen staan (een wachtwoord in een URL, `http.extraHeader`). Haal
  waarden door `internal/redact` voordat je ze toont of logt.
- **Klaar als:** er is een parser-test op `-z`-uitvoer, de parser zit ook in
  `internal/git/fuzz_test.go`, en de weergave staat in Instellingen of in Repository health.

### D3. Zoeken over alle repositories (52, M)

- **Gedaan (26 nov. 2026):** de modus "All repositories" zat al in Search in files (`file_search.go`, toekomst 52, met Go-test op twee repositories en Vitest). Nieuw: handleiding `search-in-files`. `log -S` over alle repositories ("desgewenst") is er niet.

- **Nu:** Search in files werkt voor één repository (`file_search.go`, route `/search`), en
  zoeken met `-S` in History ook (`searchscan.go`).
- **Opdracht:** een modus "All repositories" in Search. Dezelfde zoekopdracht (`git grep` in de
  werkmap, en desgewenst `log -S`) loopt over de recente en geopende repositories. Per treffer staan
  repository, bestand en regel; een klik opent de repository op die plek. Alleen lezen, afbreekbaar,
  en met een limiet per repository.
- **Klaar als:** er is een Go-test met twee repositories, Vitest, en een bijgewerkte handleiding.

### D4. Sparse checkout en onderhoud (51, L)

- **Nu:** partial en shallow clone zitten in Clone… (`clone.go`). Sparse checkout en
  `git maintenance` zijn er niet.
- **Opdracht:** twee delen.
  1. **Sparse checkout:** een boom van mappen met vinkjes (`git sparse-checkout set --cone`), en
     uitzetten met `disable`.
  2. **Onderhoud** in Repository health (`health.go`):
     - `count-objects -vH` tonen.
     - `core.fsmonitor` en `core.untrackedCache` aan- en uitzetten.
     - `git maintenance start` en `stop`; zeg erbij dat dit op Windows een geplande taak maakt.
     - Een knop **Optimise** die uitlegt wat hij doet.

  Bied Ongedaan maken waar dat kan.
- **Let op:** een partial clone haalt bij Blame of een diff nog objecten op. Toon dat als wachten,
  niet als fout.

### D5. Prestatiemeting in CI (60, M)

- **Nu:** er zijn geen benchmarks. De fuzz-tests voor de parsers zijn er wel.
- **Opdracht:**
  - Een generator voor een testrepository met veel commits (bijvoorbeeld 100.000), in een cachemap
    en niet in de repo.
  - Go-benchmarks voor `Log`, `Status` en de graph.
  - Een drempel in `.forgejo/workflows/ci.yml` die faalt bij een duidelijke verslechtering.
- **Let op:** de runner `knorretje` is de thuisserver. Laat de benchmark-job alleen op `main` of met
  de hand lopen, niet bij elke push.
- **Klaar als:** de cijfers uit een run in WSL staan in [ONTWIKKELEN.md](ONTWIKKELEN.md), en de
  CI-job bestaat.

### D6. 54–56 tegen GitHub en GitLab, met een token (S, vraagt de gebruiker)

- **Nu:** `TestLiveForge` (`GCMX_LIVE_FORGE=1 go test ./internal/services -run TestLiveForge -v`)
  test anoniem de lijsten van de tab Repository. De functies van 54, 55 en 56 zijn op GitHub en
  GitLab alleen met nagebootste antwoorden getest:
  - 54: de CI-fout naar de agent (`ci_feedback.go`).
  - 55: status en opmerkingen van een pull request (`forge_request_status.go`).
  - 56: issues (`issues.go`).
- **Opdracht:** breid de livetest uit met deze drie, tegen een repository die de gebruiker aanwijst.
  Het token komt uit een omgevingsvariabele: nooit in de repo, nooit in een log. Draai zelf wat
  anoniem kan; de run met een token doet de gebruiker.
- **Klaar als:** de test slaat over zonder de variabelen, de gebruiker heeft hem gedraaid, en de
  uitkomst staat in `toekomst/README.md`.

---

## E. Restjes uit ROADMAP.md

Bron: [ROADMAP.md](ROADMAP.md).

### E1. Voortgang tijdens `log -L` (32, S) — klaar (26 nov. 2026, issue 54)

- **Nu:** `LineHistory` (`internal/services/linelog.go`) geeft pas iets terug als hij klaar is.
  Zoeken met `-S` toont wel voortgang (`SearchProgress` in `searchscan.go`).
- **Opdracht:** kijk hoe `searchscan.go` het totaal bepaalt en of dat bij `-L` ook kan. Kan het niet,
  toon dan een teller van de gevonden commits en een knop Cancel.
- **Klaar als:** er is een Go-test op een lange geschiedenis, Vitest, en de status van 32 in de
  roadmap is bijgewerkt.

### E2. Een oordeel van Claude over de agent-smells (21, S) — klaar (26 nov. 2026, issue 55)

- **Nu:** de smells (`queue_smells.go`) staan los van de Claude-review van een branch
  (`BuildBranchReviewPrompt` in `internal/assistant/review.go`).
- **Opdracht:** geef de smells mee in de review-prompt en laat Claude per smell zeggen of hij terecht
  is, met de reden. Toon dat bij de smell in het dossier. Het blokkeert niets.
- **Let op:** de route loopt via de Prompt-bouwer en `internal/redact`, en weigert met
  `assistant_confirm_required` zolang `ConfirmBeforeSending` aan staat.

---

## F. Vervolgstappen van nice/ (62–88)

Bron: [nice/README.md](nice/README.md) (kolom Status) en het themadocument dat erbij staat. Elk
item heeft een eerste stap; hieronder staan de delen die nog open zijn.

### F62. Afwijzingen worden regels ([leerlus](nice/leerlus.md))

- **Nu:** Reject en Note in de wachtrij, de kandidaat-regels, en Suggest rules (`lessons.go`,
  `internal/assistant/rules.go`, `features/worktrees/lessons.ts`).
- **Open:**
  - Een smell die de gebruiker niet wegklikte telt als gebeurtenis, en een opmerking bij Send to
    agent (55, 65) ook.
  - Regels voor `.claude/` naast CLAUDE.md.
  - Regels automatisch voorstellen na een merge, in plaats van op verzoek (eerst vragen).

### F63. Promptbibliotheek ([leerlus](nice/leerlus.md))

- **Nu:** `prompt_library.go`, `features/worktrees/prompt-library.*`.
- **Open:**
  - Claude maakt een opdracht scherper, via de Prompt-bouwer van 72 (met preview).
  - Een branch die buiten de wachtrij in `main` belandde, krijgt de uitkomst "merged" in plaats van
    "open".

### F64. Agent-profielen per soort taak ([leerlus](nice/leerlus.md))

- **Nu:** `prompt_labels.go`. De drempel `MinPromptSample` (5) staat in `prompt_library.go:38`.
- **Open:**
  - Een label voor een branch die buiten de app gemaakt is.
  - De drempel instelbaar maken.
  - Claude die een label voorstelt (eerst vragen: het voorstel koos bewust voor niet raden).

### F65. Inline review die naar de agent teruggaat ([review](nice/review.md))

- **Nu:** `local_review.go`, `local_review_state.go`, `features/review/review-comments.ts`.
- **Open:**
  - Antwoorden van de agent per gesprek, bijvoorbeeld via een MCP-tool (eerst een ontwerp).
  - Commentaar schrijven in het dossier zelf; dat sluit aan op B1.
  - Een regel volgen over samengevoegde of verplaatste code. `structure.go` kent de verplaatste
    blokken al.

### F66. Range-diff tussen pogingen ([review](nice/review.md))

- **Nu:** Compare with previous round (`features/review/round-diff.ts`), met een lijst **Against** voor een eerdere ronde van de
  wachtrij (`QueueItem.RoundTips`, `LocalReviewService.RoundDiffAgainst`), en **Compare … with …** voor twee pogingen van best-of-N
  (`attempt-group.ts`, `LocalReviewService.CompareTips`).
- **Gebouwd 27 nov. 2026, #60:** beide open punten. De wachtrij bewaart per item de tip per testronde (hoogstens 20, een Retry zonder
  nieuwe commit telt niet); `RoundOutput` toont de uitkomst voor alle drie de bronnen.
- **Open:** niets meer uit het issue. Niet gedaan: tips van de wachtrij bewaren over een herstart van de app (de wachtrij zelf is ook in het geheugen).

### F67. Intentie tegenover diff ([review](nice/review.md))

- **Nu:** `dossier_scope.go`, `internal/assistant/scope_check.go`.
- **Gebouwd 27 nov. 2026, na de vraag:** het oordeel van Claude wordt bewaard (`results_store.go`, in `.git/git-client-mx/results/`,
  met de commit erbij zodat het dossier zegt of het nog klopt: `DossierService.SavedScopeCheck`), en bestanden buiten de
  opdracht kunnen vanuit het dossier als afwijzing van 62 genoteerd worden (`LessonService.NoteScopeRejection`, soort `scope`).

### F68. Een tegenspeler-reviewer ([review](nice/review.md))

- **Nu:** `adversary.go`, `adversary_saved.go`, `queue_adversary_gate.go`, `adversary_langs.go`, `features/worktrees/adversary.*`. Go, JS/TS en PHP.
- **Gebouwd 27 nov. 2026, na de vraag:** de uitkomst bewaren over een herstart, de gevonden test als commit op een voorstel-branch
  (`adversary/<naam>`) en een extra poort in de wachtrij (`Land` weigert, `LandAnyway` is de keuze van de gebruiker).
- **Gebouwd 27 nov. 2026:** andere talen dan Go. JS/TS (het `test`-script van het package.json: `ng test`, Vitest, Jest) en PHP
  (PHPUnit, composer.json in de root). De wegwerp-worktrees lenen `node_modules` of `vendor` van de worktree van de agent
  (symlink, op Windows een junction); ontbreken die, dan is de uitkomst "unverified". Python niet.
- **Open:** niets meer uit het issue.

### F69. Mutatiecheck op nieuwe tests ([review](nice/review.md))

- **Nu:** `mutation_check.go`, `mutation_sites.go`. Eén soort mutatie (vergelijkingen), alleen Go.
- **Open:**
  - Meer soorten mutaties: `return x` wordt de nulwaarde, `&&` wordt `||`, een grens ±1.
  - Andere talen.
  - Mutaties kiezen op hun kans om te overleven, in plaats van de eerste N.

### F70. Een leesvolgorde voor grote diffs ([review](nice/review.md))

- **Nu:** `read_order.go`, `features/review/read-order.*`.
- **Open:**
  - Vanuit de leesvolgorde in het dossier doorklikken naar het bestand in de diff.
  - Een knop "alles gelezen" (eerst vragen).

### F71. Herkomst van elke commit ([vertrouwen](nice/vertrouwen.md))

- **Nu:** `provenance.go`, `provenance_share.go`, `features/history/origin-mark.ts`, de note
  `refs/notes/agents-origin`.
- **Gedaan (26 nov.):** de herkomst per regel in Blame (`BlameCommit.Origin`, icoon per blok, samenvatting en blok Origin rechts).
- **Open:** een aparte markering voor een mens die een agent-regel aanpaste; andere agents dan Claude Code.

### F72. Preview van wat naar Claude gaat ([vertrouwen](nice/vertrouwen.md))

- **Nu (26 nov., #66):** alle routes tonen Show what is sent. De review van de wachtrij, het
  merge-bericht en de scope-check wachten in de backend op het venster (`approval.go`, event
  `approval`, `ResolveApproval`; frontend `features/assistant/approval-prompter.ts`). Het gesprek en de
  vragen aan de geschiedenis vragen het per ronde, met wat in die ronde nieuw is (`rounds.go`). Losse
  regels doorstrepen (`stuk#regel`, `features/assistant/struck.ts`).
- **Open:**
  - Een preview voor het gesprek toont niet wat uit eerdere rondes al meeging; dat staat alleen in het
    commandolog van die ronde.
  - De instelling "eerst bevestigen" is in het venster van een achtergrondroute niet te wijzigen
    (de backend kent daar de repository niet).
  - Een screenshot van het venster in de handleiding.

### F73. Geheimen vóór de commit ([vertrouwen](nice/vertrouwen.md))

- **Nu:** `internal/secretscan`, `secrets.go`, de smell "possible secret" en de checklist met
  filter-repo.
- **Open:**
  - ~~Een smell "possible secret" in de wachtrij kunnen afzetten.~~ Gedaan (26 nov.): *Flag possible secrets* in het menu Checks.
  - Eerst vragen: een scan in de pre-commit-controle (er is geen eigen commandoregel-scanner).
  - Eerst vragen: een wizard die de geschiedenis herschrijft (nu voert de app bewust niets uit).

### F74. Een lokaal model voor de kleine dingen ([vertrouwen](nice/vertrouwen.md))

- **Nu (26 nov., #68):** `internal/assistant/local.go` en `small_functions.go`: het commitbericht, de
  titel van een branch (New branch…, Suggest a name from my changes) en het label van een taak (Queue
  a task, Suggest a title from the task), elk met een eigen instelling (Claude of lokaal), streaming
  (event `smallText`) en een optionele sleutel per eindpunt in de kluis (`assistant-secrets.dat`). Alle
  drie gaan door de Prompt, preview en redactie van F72.
- **Open:**
  - De sleutel staat in de kluis van de assistent (`settings.Vault`, DPAPI), niet in
    `internal/credstore`: dat pakket leest en verwijdert alleen logins van git-helpers.
  - Streaming toont de ruwe tekst; het commitbericht wordt pas na afloop in summary en description gesplitst.
  - Het label van een taak en de titel van een branch zijn alleen als knop in een dialoog te vragen,
    niet in het palet.
  - Een screenshot van de instellingen in de handleiding.

### F75. Hotspots en risicokaart ([geschiedenis](nice/geschiedenis.md))

- **Nu:** `hotspots.go`, de tab Hotspots en het label in Changes.
- **Open:**
  - Gebouwd 26 nov. 2026: het label in het merge-dossier (`DossierService.collectHotspots`, check Hotspots).
  - Gebouwd 26 nov. 2026 (#69): hernoemingen volgen (`HotspotOptions.FollowRenames`, een alias-kaart langs `git log`), de drempels instelbaar (`HotspotThresholds`, in de tab onder Thresholds, bewaard in localStorage) en een telling over alle branches (`AllBranches`, `--branches`). Alle drie staan standaard uit.

### F76. Welke tests raakt deze diff? ([geschiedenis](nice/geschiedenis.md))

- **Nu:** `dossier_related_tests.go`, `features/worktrees/related-tests.ts`. "Run these" draait Go (ook een module
  in een submap), JS/TS via het `test`-script van het package.json erboven (`ng test`, Vitest, Jest) en PHP met PHPUnit
  (composer.json in de root). Python niet. Co-change per regel (27 nov. 2026): `git log -L` over de oude regels die de
  branch veranderde (`git.Runner.ChangedRanges`, `LineLogHashes`) geeft de reden `line-change`, die boven co-change van het
  hele bestand staat.
- **Gebouwd 27 nov. 2026:** de snelle ronde als eerste stap in de wachtrij (`queue_quick_round.go`): per repository, standaard uit,
  alleen de Go-tests uit de lijst (een verse uitcheck heeft geen `node_modules` of `vendor`), en alleen met een volledig testcommando.
  Faalt hij, dan faalt het item meteen en start de volledige ronde niet; slaagt hij, dan blijft de volledige ronde de laatste poort.
- **Open:** niets meer uit het issue.

### F77. Bisect met een reproductie ([geschiedenis](nice/geschiedenis.md))

- **Nu:** `bisect_repro.go`. De gebruiker plakt het script.
- **Open:** een agent schrijft de reproductie. Start hem via `CreateAgents`, zoals bij 68; hij levert
  alleen een script. De app controleert, zoals nu, dat het faalt op de foute en slaagt op de goede
  commit.

### F78. Verhalen bij een bestand of branch ([geschiedenis](nice/geschiedenis.md))

- **Nu:** `internal/assistant/story.go` en `service_story.go` kunnen al `base..head`. De knop zit
  alleen bij een bestand in Browse (`features/history/story-dialog.ts`).
- **Open:** niets. Gebouwd 26 nov. 2026: een knop Story onder What lands in het merge-dossier (`base..head` van de branch).

### F79. Onboarding-rondleiding ([geschiedenis](nice/geschiedenis.md))

- **Nu:** `tour.go`, `features/history/repo-tour-dialog.ts`.
- **Open:** niets uit de lijst; gebouwd op 26 nov. 2026 (zie [geschiedenis](nice/geschiedenis.md#79-onboarding-rondleiding)):
  een voorstel als diff op ARCHITECTURE.md, een samenvatting van Claude via de Prompt-bouwer, een melding dat de kaart
  verouderd is, co-change per bestand en een History-knop voor de bestanden in de root. Nog niet: een voorstel voor CLAUDE.md
  voor agents, en de samenvatting in het voorstel.

### F80. Achtergrond-agents die alleen voorstellen ([agents slimmer](nice/agents-slimmer.md))

- **Nu:** `routines.go`, `features/worktrees/routines.ts`. Eén ingebouwde routine met Run now.
- **Open:** niets uit de lijst. Gebouwd 26 nov. 2026 (zie [agents slimmer](nice/agents-slimmer.md#80-achtergrond-agents-die-alleen-voorstellen)):
  eigen routines toevoegen en schrappen, en een planner met ritme (op verzoek, dagelijks, na elke merge) die alleen
  werkt terwijl de app open is (`RoutinePlanner`; `RoutineInfo.Due`). Het maximum aan open routine-branches blijft gelden.
  Ook af: een vast tijdstip voor dagelijks (`daily@HH:MM`) en een melding als de planner een routine startte.

### F81. Semantische conflicten vooraf ([agents slimmer](nice/agents-slimmer.md))

- **Nu:** `semantic_conflicts.go`. De waarschuwing toont de uitvoer van het controlecommando.
- **Open:**
  - Gebouwd 26 nov. 2026: de zin "A hernoemt Foo, B roept Foo aan" (`semantic_reason.go`, `SemanticWarning.Reason`).
  - Gebouwd 26 nov. 2026: tests in de controle, als keuze per repository (`SetBuildWithTests`; het testcommando van de wachtrij komt achter het controlecommando).
  - Gebouwd 26 nov. 2026: het controlecommando voorstellen uit de projectbestanden (`SuggestBuildCommand`).

### F82. Een gedeeld geheugen voor agents ([agents slimmer](nice/agents-slimmer.md))

- **Nu:** `agent_notes.go`, `internal/mcp/tools_notes.go`, `features/settings/agent-notes.ts`. De
  gebruiker kan notities lezen, toevoegen, bewerken, wissen en het CLAUDE.md inlezen (alleen die richting).
- **Open:**
  - Gebouwd 27 nov. 2026: notities automatisch meegeven aan nieuwe agents, na de vraag: alleen de onderwerpen (hoogstens 25,
    nooit de tekst), per repository, standaard uit (`NotesService.ShareWithAgents`, `WorktreeService.withNotes`, schakelaar bij
    Agent notes).
  - Gebouwd 27 nov. 2026: de resource `gitmx://notes` en het template `gitmx://notes/{topic}`, met de rest van MCP-resources stap B
    (`internal/mcp/resources.go`).

### F83. Een overdracht tussen agents ([agents slimmer](nice/agents-slimmer.md))

- **Nu:** `handover.go`, `features/worktrees/handover-dialog.ts`, `assistant/handover_summary.go`. Klaar op 26 nov. 2026:
  de samenvatting door Claude (via de Prompt-bouwer met preview) en de verse snapshot bij het overdragen.
- **Open:** niets.

### F84. Structurele diff ([git dieper](nice/git-dieper.md))

- **Nu:** `structure.go`, `structure_go.go`. Klaar op 26 nov. 2026: hernoemde en verplaatste Go-functies
  (`go/parser`, geen nieuwe afhankelijkheid; zelfde signatuur en body, ongeacht commentaar en opmaak) in
  de samenvatting boven de diff, per bestand en als telling voor de rest (`Structure.Functions`).
- **Open:**
  - Een samenvatting per commit in de lijst.
  - Andere talen dan Go (tree-sitter is een grote afhankelijkheid), en functies die hernoemd én licht
    gewijzigd zijn.

### F85. Is dit al binnen? ([git dieper](nice/git-dieper.md))

- **Nu:** `branch_cleanup.go`, `twins.go`, het label bij Clean up branches en bij gewone branches in Branches (`BranchInfo.SameChange`), "same change in" per commit in de backport-dialoog.
- **Open:** niets (26 nov. 2026).

### F86. Backports naar release-takken ([git dieper](nice/git-dieper.md))

- **Nu:** `backport.go`, `backport_pending.go`, `features/history/backport-dialog.ts`. Meerdere doeltakken tegelijk (`RunMany`) en een testronde op elke schone backport.
- **Open:**
  - Een backport via de wachtrij (de wachtrij voegt een agent-worktree samen in de huidige tak van het tabblad; een backport-branch heeft geen worktree meer).

### F87. Een graph met agent-lanes ([git dieper](nice/git-dieper.md))

- **Nu:** `features/history/agent-lanes.ts`, `agent-lane-store.ts`.
- **Klaar op 26 nov. 2026:** een filter op één keten (`agentChains`, keuzelijst "Only one chain" onder
  Filters, chip "Chain", onthouden) en een markering "↳ agent-c branches off here" op de commit waar een
  keten-kind van zijn ouder afsplitste (`AgentLanes.forks`).
- **Open:** niets.

### F88. Merge-conflicten met intentie ([git dieper](nice/git-dieper.md))

- **Nu:** `conflict_intents.go`. Klaar op 26 nov. 2026: de opdracht van een losse agent uit de
  promptbibliotheek, de notes van de originele commits bij een rebase, en de vlag `intentsExclude`
  in het antwoord van Claude, getoond als waarschuwing.
- **Open:** niets.

---

## G. Wacht op de gebruiker (geen opdracht voor een agent)

- **Code-signing-certificaat en MSIX** ([PLAN.md](PLAN.md), "Nog open"). Dat kost geld.
- **`stage_lines` via MCP** (ROADMAP 17). Dat vraagt eerst een ontwerp van de bevestiging.
- **`gcmx://`-links** (59). Alleen bouwen als een agent of CI-bericht echt naar de app moet
  verwijzen.
- **Een GPG-sleutel maken of intrekken** (ROADMAP 37). Lage waarde.
- **`processors=4` in `.wslconfig`.** Meer processors maakt Go en Vitest sneller, maar 4 is bewust
  gekozen voor docker. Alleen voorstellen.
- **Pushen.** Op 25 nov. stond `main` 11 commits voor op origin.

**Bewust niet (niet oppakken):** een Nederlandse interface (58), macOS en Linux (38), vervolgvragen
bij 61, een voorstel van Claude voor de commit-splitsing (40), vanzelf starten in de taakrij (43),
en minder testfuncties tellen bij de smells (21).
