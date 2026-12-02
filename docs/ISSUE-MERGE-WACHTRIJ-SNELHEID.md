# Merge-wachtrij: tests duren te lang (checkout, Windows-shell, herhaalde rondes)

## Probleem

Tests duren in de merge-wachtrij veel langer dan lokaal. Uit de code (`internal/services/merge_queue.go`, `wsl.go`), niet gemeten:

1. Het testcommando draait standaard in de Windows-shell; WSL is een opt-in per repository. Git-processen zijn op Windows veel duurder (zie de opmerking in `wsl.go`). `wails3 task test` kost via WSL ca. 73 s.
2. Elke ronde maakt een verse tijdelijke worktree (`trialPath`, onder `%TEMP%`) en checkt die helemaal uit. Het testcommando van deze repository bevat bovendien `npm ci`, `ng test`, `ng build` en `golangci-lint`, dus alle caches beginnen steeds opnieuw. Met WSL staat de map nog op `/mnt/c` (9P, traag).
3. Tests en Claude-review lopen parallel, maar `wg.Wait()` wacht op de langzaamste: een trage review houdt het item in `testing`.
4. De wachtrij werkt één item tegelijk per repository, en `Land` zet de rest terug (`other.restart()`). Bij N agents zijn dat tot N·(N+1)/2 volledige rondes achter elkaar, terwijl de agent dezelfde tests lokaal al draaide.

## Metingen (25 nov. 2026)

Het testcommando van deze repository, fase voor fase, in WSL (Ubuntu-24.04, 4 processors en 4 GB volgens
`.wslconfig`), op een verse proef-checkout zoals de wachtrij die maakt. Elke fase had een grens van 115 s.

| Fase | `/mnt/c` (zoals de wachtrij tot nu) | ext4 (`~/…`) |
|---|---|---|
| `go test -tags purego ./internal/...` | > 112 s, afgebroken | 38 s, alles groen |
| `npm ci` | 106 s | 10 s |
| `npm run lint` | > 112 s, afgebroken | 35 s (30 s met `--concurrency=auto`) |
| `ng test` | niet gemeten | 57 s |
| `ng build` | 84 s | 16 s |
| `golangci-lint` | niet gemeten | 5 s (cache) |
| checkout | 1 s (`git worktree add` op Windows) | + 2,7 s parallel kopiëren naar ext4 |

Samen op ext4 ongeveer 2¾ minuut, na elkaar; op `/mnt/c` ver boven de 8 minuten. Waarom: `/mnt/c` is 9P, en
elk bestand dat een test opent of `npm ci` schrijft, is een rondreis naar Windows. In een trace van `go test`
duurde het linken van `git.test` 58 s, en `git lfs version` hing in `p9_client_rpc`: git zoekt `git-lfs` ook in
de Windows-mappen van het PATH, over 9P.

Overige vondsten:

- **WSL heeft 4 van de 16 processors** (`processors=4` in `%UserProfile%\.wslconfig`, bewust gekozen voor
  docker). Go en Vitest gebruiken elke core; meer processors versnelt beide.
- **`TestSnapshotReflogListExpireAndDelete` faalde één keer** onder WSL op `/mnt/c` (`internal/git`, tijd-
  afhankelijk). Een flaky test kost in de wachtrij een hele ronde.
- **`git worktree remove --force` faalt op een proefmap met `node_modules`** ("Filename too long"); de app valt
  dan terug op `os.RemoveAll` (4 s). Met de kopie naar ext4 komt `node_modules` niet meer in de map op Windows.
- `git archive` naar ext4 is nog sneller (1 s), maar laat bestanden met `export-ignore` weg, in PHP-pakketten
  vaak `/tests`. Dan slaagt de proef zonder tests; daarom kopieert de wachtrij de echte checkout.

## Voorstellen (op volgorde van opbrengst)

- [x] **Meet per fase**: checkout-, test- en reviewduur in `QueueTest`/`QueueItem` en in het dossier, zodat te zien is waar de tijd zit (26 nov. 2026, #33). De kopie naar ext4 zit in het shellscript en telt dus mee in de testduur; "wachten op de langzaamste" bestaat niet meer sinds de review het item niet tegenhoudt.
- [ ] **WSL standaard aanbieden** bij het eerste testcommando op Windows als `wslReady` slaagt (nu een stille opt-in).
- [x] **Proef op ext4** in WSL: `wslTrialScript` kopieert de proef-checkout naar `~/.cache/git-client-mx/trials/` en draait het commando daar (25 nov. 2026). Bisect niet: die kan in de werkmap van de gebruiker testen.
- [x] **Eén blijvende proef-worktree per repository** en `git checkout --detach <merge>`, zodat npm-/Go-caches warm blijven (26 nov. 2026, #35; zie "Blijvende proef-worktree" hieronder).
- [x] **Niet opnieuw testen na `Land`** (26 nov. 2026, #36: instelling per repository, standaard uit; `merge_queue_skip.go`) als de nieuwe basis schoon onder de proef-merge past en de bestandssets niet overlappen (`predict_merge`/`compare_refs`); status "ready, niet opnieuw getest". Door de gebruiker te kiezen: snelheid tegen zekerheid.
- [x] **Speculatief testen**: item 2 testen op `base + item 1` (zoals GitHub's merge queue), zodat de rij pijplijnt (1 dec. 2026, keuze 1, per repository, standaard uit; zie "Gebouwd: de merge-trein" onderaan). Op 26 nov. bewust niet gebouwd (winst klein op 4 cores/4 GB); sinds de tests op de thuisserver draaien (12 kernen, 16 GB) is de afweging anders.
- [x] **Review niet blokkerend** (26 nov. 2026, #38): `ready` zodra de tests slagen, review loopt na met een eigen status.
- [x] **Vitest met twee workers** (28 nov. 2026, `frontend/vitest-base.config.mts`): drie workers lieten het geheugen van de VM opraken; zie "Metingen en maatregelen van 28 nov. 2026".
- [x] **Lint overslaan als de invoer gelijk is** (28 nov. 2026, `frontend/scripts/lint.mjs`): 66 tot 78 s naar 0,4 s bij een run zonder wijzigingen in de frontend.
- [x] **Ruimere grenzen voor de tien zwaarste specs** (28 nov. 2026, `allowHeavySpec` in `frontend/src/app/testing/heavy-spec.ts`).
- [~] **De frontendfasen overslaan als de frontend onveranderd is** (−175 s van ~324 s): proef van een week, 28 nov. tot 5 dec. 2026, `scripts/queue-test.sh`. Zie "Proef: frontendfasen overslaan" hieronder; de gebruiker zet het testcommando om.

## Voorstel voor volgorde

Eerst meten, dan WSL-standaard en ext4-checkout; de blijvende worktree en speculatief testen zijn een groter ontwerp.

## Blijvende proef-worktree (A3, 26 nov. 2026, #35)

Code: `merge_queue_persistent.go` (de map), `git.ResetDetachedWorktree` (het resetten) en `wslPersistentScript` in
`wsl.go` (de ene kopie op ext4).

### Hoe het werkt

- Per repository (sleutel: de hoofdwerkmap) één map `trials/persist-<hash>` en, voor WSL, één `…-wsl` (die
  wordt met LF uitgecheckt, dus een CRLF-tree komt nooit in een Linux-proef). De eerste ronde maakt hem met
  `git worktree add --detach`; elke volgende zet hem met `checkout --force --detach <merge>`, `reset --hard` en
  `clean -ffdx -e <caches>` op de proef-merge.
- In WSL werkt `wslSync` één kopie `~/.cache/git-client-mx/trials/persist-<hash>-wsl` bij met
  `rsync -a --delete` (zonder rsync: opnieuw kopiëren, zoals `wslCopy`). De kopie blijft na afloop staan.
- Een slotbestand `persist-<hash>.lock` naast de map (`O_EXCL`; een slot ouder dan `staleTrialAge` is van een
  gestopt proces en vervalt) laat één ronde tegelijk in de map. Is hij bezet, bijvoorbeeld door een backport
  op dezelfde repository, of door de app naast de servermodus, dan krijgt die ronde een wegwerpmap zoals
  voorheen (`trialPath`, en `wslTrialScript`). Ook als het resetten mislukt, wordt de map vervangen, en bij
  een fout daarbij valt de ronde terug op een wegwerpmap.
- Backports, bisect, de mutatiecheck en de semantische controle blijven wegwerpmappen met een willekeurige naam
  in dezelfde trials-map; ze raken `persist-*` niet. `removeStaleTrials` en de opruiming in `wslCopy` slaan
  `persist-*` over; een blijvende map die 14 dagen ongebruikt bleef (`persistentTrialAge`), gaat weg.
  `Worktrees.List` verbergt hem zoals elke proef (`isTrial`).

### Hoe voorkom je dat een test slaagt op een overblijfsel van een vorige ronde

Dat is het gevaar van hergebruik: een bestand dat de vorige ronde maakte (`dist/`, een gegenereerd bestand,
een door de test aangepast snapshot) laat een test groen worden die op een schone checkout rood is. Daarom:

1. **Gevolgde bestanden** gaan terug met `checkout --force` en `reset --hard` (Windows) of `rsync` (ext4: elk
   bestand met een andere grootte of wijzigingstijd wordt teruggezet).
2. **Niet-gevolgde en genegeerde bestanden** gaan weg met `clean -ffdx` (Windows) en `rsync --delete` (ext4),
   behalve de namen in `trialKeep`: `node_modules`, `.angular`, `.nx`, `.turbo`, `.parcel-cache`, `.gradle`.
   Dat zijn caches waarvan de inhoud bij de bron hoort; al het andere dat git negeert wordt niet gespaard.
3. **Controle achteraf**: na het resetten moet `HEAD` precies de proef-merge zijn en `git status --porcelain`
   leeg. Is dat niet zo (bijvoorbeeld een cache die niet in `.gitignore` staat), dan is het resetten een fout
   en wordt de map opnieuw gemaakt: trager, maar nooit onzeker.
4. **Een andere lockfile** (`package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `composer.lock`, op elke diepte)
   tussen de vorige commit en deze gooit ook de caches weg (`keptCaches=false`; in WSL gaat dat als `$4=0` mee
   naar het script). Een `node_modules` van andere afhankelijkheden blijft dus nooit staan. `npm ci` wist
   `node_modules` sowieso zelf.
5. **Restrisico**: een cache die in `trialKeep` blijft, kan een fout bewaren (een kapotte `node_modules` na
   een afgebroken `npm install`). Gevolg is een ronde die faalt, geen ronde die ten onrechte slaagt; een
   de map handmatig weghalen (of 14 dagen niets doen) geeft een schone start. rsync vertrouwt grootte en
   wijzigingstijd; een test die een gevolgd bestand wijzigt met dezelfde grootte én `touch -r`-tijd zou
   ongemerkt blijven, en dat doet geen gewone test.

Tests: `merge_queue_persistent_test.go` (hergebruik, overblijfsels weg, caches blijven, lockfile, bezette en
verdwenen map, opruiming) en `wsl_persistent_script_test.go` (het script op Linux).

### Metingen (26 nov. 2026)

Echte WSL (Ubuntu-24.04, 4 processors), de checkout van deze repository (1614 bestanden zonder `node_modules`),
Windows 11 met de app als proces; drie rondes na elkaar op verschillende commits (`main~6`, `main`, `main~3`)
via `MergeQueue.runTests`. "Voor" is de situatie van vóór #35 (elke ronde een nieuwe map en kopie, die daarna
weggaat); "na" is de blijvende map, met de kopie al van een eerdere ronde (de allereerste ronde kopieert
alles en kost evenveel als "voor"). De tijden zijn `CheckoutMs` en `DurationMs` uit `QueueTest`.

| Commando | Voor: checkout + commando | Na: checkout + commando |
|---|---|---|
| `true` (alleen de kopie) | 0,7–1,0 s + 3,7–3,9 s | 0,4–0,6 s + 2,3–2,6 s |
| `cd frontend && npm ci` | 0,7–0,8 s + 13,9–15,7 s | 0,4–0,6 s + 11,8–13,0 s |

Dat is 1,3–2 s per ronde winst, vooral doordat de kopie naar ext4 nu alleen bijwerkt (rsync: ruim een seconde
voor 1614 bestanden op 9P, tegen enkele seconden voor opnieuw kopiëren) en `git worktree add` wegvalt. `npm ci`
zelf wint niets: het wist `node_modules` en gebruikt de npm-cache in `~/.npm`, die ook voor deze wijziging al
warm bleef. De winst van de blijvende map zit dus vooral in de kopie, en in commando's die `node_modules` of
`.angular` hergebruiken (`ng build` na `ng test`). Een repository met grotere bronnen wint meer: de kopie
schaalt met het aantal bestanden, rsync met het aantal wijzigingen.

## Metingen en maatregelen van 28 nov. 2026

Aanleiding: de queue liet bijna elke run een andere frontendspec op een timeout falen. Gemeten in dezelfde VM als de queue (WSL
Ubuntu-24.04, nu 8 processors en 6 GB), een verse checkout op ext4 met koude caches, **zonder dat de queue of iets anders tegelijk draaide**.
(Een eerdere meting die dat wel deed, gaf waardeloze cijfers en een queue-run van 865 s met 28 falende tests: twee suites tegelijk is 4,9 GB aan
node-processen in een VM van 6 GB. Een commit op de agent-branch start de queue zelf; niet meten terwijl je commit.)

| Fase | Koud | Aandeel |
|---|---|---|
| `go test` (met compileren) | 36 s (de tests zelf ~27 s) | 11% |
| `npm ci` | 14 s | 4% |
| `npm run lint` | 66 tot 78 s (op 25 nov.: 35 s; de stap is gegroeid) | 20% |
| `ng test` | 163 s (Vitest 122 s, de rest is bouwen) | 50% |
| `ng build` | 32 s | 10% |
| `golangci-lint` | 13 s | 4% |
| **Samen** | **~324 s** | |

In de vaste proefmap zijn de Angular-caches warm; daar is `ng test` eerder 125 s.

### Wat de cijfers zeggen

- **Het aantal tests is niet het probleem.** Go: 1726 tests in 57 s aan pakkettijd (parallel), 15 duren 1 s of meer. Frontend: 1768 `it`-blokken in 228
  bestanden; 59 bestanden duren langer dan 1 s en 73 blijven onder 100 ms. De tijd zit in een kleine groep zware bestanden, en in het opzetten van de
  jsdom-omgeving per bestand (som 437 s tegen 214 s voor de tests zelf).
- **Geheugen, niet processor, was de oorzaak van de willekeurige timeouts.** Een Vitest-worker met jsdom piekt op Linux tot 0,95 à 1,9 GB. Drie workers:
  laagste beschikbaar geheugen 156 MB, 471 MB naar swap, 4,7 s volledig gestald, 2 timeouts. Twee workers: 522 tot 720 MB beschikbaar, 0 MB swap,
  alles groen, 13 s trager. Een meting op Windows (piek 2,1 GB) zei hier niets over Linux: meet in de VM zelf.
- **De timeouts zijn structureel, niet willekeurig.** Op een stille machine, zonder geheugendruk, faalde `shortcut-settings.spec.ts` alsnog (6 tests in 6,1 s).
  De eerste test van een zwaar bestand laadt lazy chunks (`@defer`) en rendert veel in jsdom, en de VM rekent ongeveer twee keer zo traag als een
  ontwikkelmachine (274 s tegen 143 s rekentijd voor dezelfde tests). In `changes-submodules.spec.ts` stond al een commentaar over dit symptoom.
- **Verworpen na meting:** happy-dom in plaats van jsdom (omgeving 2,7 keer goedkoper, maar de tests zelf trager en brozer: +41 s en 4 falende tests in
  plaats van 1); `createFakeBackend()` (3,6 ms per aanroep, 6 tot 12 s in totaal); minder tests schrappen (geen aanwijzing dat dat iets wint).

### Maatregelen

1. **`maxWorkers: 2`** in `frontend/vitest-base.config.mts`, met de metingen in het bestand. Een derde worker wint ongeveer 13 s per run, en kost ~1,5 à 2 GB
   extra in de VM. Dat is het niet waard op deze laptop (zie "Geheugen van de laptop" hieronder).
2. **`allowHeavySpec()`**: de tien zwaarste specs per test (niet per bestandstotaal) kregen een testgrens van 20 s en een hookgrens van 30 s (standaard 5 s en
   10 s). Op de lijst staan `changes-submodules`, `ask-dialog`, `request-status`, `history-store`, `shortcut-settings`, `stash-store`, `across-store`,
   `release-store`, `mcp` en `history-search`. Het maakt niets sneller, het maakt de poort tolerant voor een trage VM, en een echte hang faalt nog steeds (na
   20 s). Een spec die snel is gemaakt, haalt zijn aanroep weg. Een test bewijst dat de grens echt ruimer wordt (`task.timeout`); de hookgrens volgt
   hetzelfde mechanisme maar wordt niet apart bewezen.
3. **`npm run lint` slaat over als er niets veranderd is** (`frontend/scripts/lint.mjs`). Niet `eslint --cache`: de configuratie is typegestuurd
   (`recommendedTypeChecked`), dus een wijziging in een bestand kan de uitkomst voor een ander, onveranderd bestand veranderen, en de cache per bestand ziet
   dat niet. De sleutel is één hash over alle bestanden van de frontend (ook de bindings, die ESLint negeert maar die typen leveren), de versie van Node en
   `package-lock.json`. Is die gelijk aan die van een eerdere geslaagde run, dan is de uitkomst dezelfde. De marker staat in `.angular/eslint-pass`:
   niet in `node_modules` (`npm ci` wist dat) en niet in `.angular/cache` (`ng test` ruimt daar alles op wat niet van Angular is; gemeten: een bestand daar was
   na een `ng test` weg, een in `.angular` ernaast niet). `.angular` staat in `trialKeep`, en de marker staat in `.gitignore`, zodat de controle
   `git status --porcelain` na het resetten leeg blijft. Alleen een geslaagde volledige run schrijft een marker; `npm run lint -- <bestand>` en
   `npm run lint:force` slaan nooit over. Gemeten: een tweede run 0,4 s (hashen), na een wijziging weer volledig. Het helpt voor een branch die de frontend niet
   aanraakt en voor elke nieuwe poging van de queue; verandert er iets in de frontend, dan draait lint zoals voorheen.

### Proef: frontendfasen overslaan (28 nov. tot 5 dec. 2026)

Een Go-only branch, zoals de hele MCP-reeks, draait nu ook `npm ci`, ESLint, Vitest en `ng build` over een frontend die niet veranderde: ~175 s van ~324 s.
`scripts/queue-test.sh` slaat die fasen over als de frontend precies zo is als bij de laatste **groene** run in dezelfde proefmap. Het draait altijd de
Go-tests en `golangci-lint`.

**Aanzetten:** zet het testcommando van de merge-wachtrij van deze repository (in de app) op

    bash scripts/queue-test.sh

**Terug naar hoe het was:** zet het commando terug op de oorspronkelijke tekst (237 tekens), onveranderd:

    CGO_ENABLED=0 go test -tags purego ./internal/... && cd frontend && npm ci --no-audit --no-fund && npm run lint && npx ng test --watch=false && npx ng build && cd .. && CGO_ENABLED=0 golangci-lint run --build-tags purego . ./internal/...

Eén keer alles draaien zonder terug te gaan: `QUEUE_FULL=1 bash scripts/queue-test.sh` als commando.

**Hoe het besluit valt.** Een hash over alle bestanden van de frontend (`frontend/scripts/inputs-hash.mjs`: de bindings erbij, want via die komt een wijziging aan de
Go-kant in de frontend; de versie van Node; `package-lock.json`; niet `node_modules`, `dist` en `.angular`). Een marker met die hash staat in
`frontend/.angular/queue-pass` en wordt alleen geschreven nadat **alle** frontendfasen slaagden. Dus: een wijziging in `frontend/`, hoe klein ook, geeft een
andere hash en een volledige run; een rode frontend krijgt geen marker en de volgende poging draait weer alles; een nieuwe of leeggemaakte proefmap
heeft geen marker en draait alles (de veilige uitkomst). `.angular` blijft staan tussen rondes (`trialKeep`), en een andere `package-lock.json` gooit het weg.
De root van de repository embedt `frontend/dist` en `golangci-lint` laadt dat pakket mee, dus bij overslaan komt er een lege `index.html` te staan.

**Wat het niet dekt, en het vangnet.** De CI (`.forgejo/workflows/ci.yml`) draait bij elke push de volledige frontend, dus wat de wachtrij hier overslaat, vangt
die nog. Het risico is dus een rode frontend die in `main` komt voordat de CI het zegt, niet een die blijft. Alleen de Go-kant kan de frontend raken via de
bindings, en die staan in de hash. De end-to-end-tests draaien niet in de wachtrij en veranderen niet. Het script is voor WSL/Linux; in de Windows-shell
werkt het niet.

**Bewezen.** `internal/queuetest` draait het echte script met nepversies van `go`, `npm`, `npx` en `golangci-lint`: de eerste run is volledig en de tweede
slaat over; Go-bestanden, documentatie, `node_modules`, de cache van Angular en een bestaande build raken de frontend niet; elk frontendbestand, de bindings en
`package-lock.json` geven wel een volledige run; een rode stap laat geen marker achter; `QUEUE_FULL=1` forceert alles; een log dat niet te schrijven is, laat
een run niet falen. De tests zijn gemuteerd bevestigd (marker te vroeg, bindings uit de hash, vaste markernaam, geen plaatshouder voor `dist`, `QUEUE_FULL` genegeerd,
verkeerde map gehasht): elke mutatie laat een test falen.

**Evaluatie op 5 dec. 2026.** Elke run schrijft een regel in `~/.cache/git-client-mx/queue-test.log` in de VM
(`2026-11-28T12:00:00+01:00 mode=skip key=81c8ad63b30c seconds=75 exit=0`). Telling:

    wsl -d Ubuntu-24.04 -- awk '{split($2,m,"="); split($4,s,"="); split($5,e,"="); n[m[2]]++; t[m[2]]+=s[2]; if (e[2]!=0) f[m[2]]++} END {for (k in n) printf "%-5s %2d runs, gemiddeld %3d s, %d mislukt\n", k, n[k], t[k]/n[k], f[k]}' ~/.cache/git-client-mx/queue-test.log

Wat je wilt weten: (1) hoeveel runs sloegen over en hoeveel tijd dat opleverde (verwacht ~75 s tegen ~320 s); (2) of er in de week een frontendfout in `main`
kwam die de CI later pas ving, op een commit die de wachtrij met `mode=skip` liet door (de enige echte schade; zo ja, dan is de aanname dat alleen
`frontend/` de frontend raakt, niet waar); (3) of de eerste run na een frontendwijziging steeds volledig was. Dan: houden, bijstellen of terugdraaien.

### De tests op de thuisserver draaien (28 nov. 2026, gebouwd)

De thuisserver is een echte Ubuntu 26.04-machine met 12 kernen en 16 GB, die ook Forgejo, MongoDB, een andere dienst en de CI-runner `knorretje` (drie jobs
tegelijk) draait. De CI draait er al dezelfde tests. Gemeten uit de database van Forgejo (laatste runs, per stap, met drie jobs tegelijk en zonder cache, want
de CI heeft geen `actions/cache`):

| Stap | Thuisserver (CI) | WSL op de laptop (koud, alleen) |
|---|---|---|
| ESLint | 65 tot 71 s | 66 tot 78 s |
| Vitest | 69 tot 73 s (standaard aantal workers; run 168 met `maxWorkers: 2`: 128 s) | 122 s (2 workers) |
| `ng build` | 24 tot 33 s | 32 s |
| `go test` | 74 tot 77 s (koud, zonder buildcache) | 36 s (met een warme buildcache) |

Het bruikbare uit die vergelijking: de server is niet sneller voor ESLint en build, ongeveer 40% sneller voor Vitest (die profiteert van meer kernen en geheugen), en
voor Go niet te vergelijken, omdat de CI daar zonder cache begint en de queue een blijvende map met warme caches heeft. De echte winst is dus **niet de snelheid maar
de rust**: de laptop heeft 15,3 GB en zat al krap, de VM deelt zijn kernen met Windows, en de willekeurige timeouts kwamen door die krapte. Op een eigen machine
met 16 GB die niet ook je werkomgeving is, valt dat weg. Bijvangst: `maxWorkers: 2` is afgestemd op de laptop-VM en kost de CI op de server ongeveer 55 s.

Gebouwd (28 nov. 2026): `scripts/queue-remote.sh` met `scripts/queue-remote/Dockerfile`. Zonder wijziging in de app: zet het testcommando van de repository in de
instellingen op `bash scripts/queue-remote.sh` (terugzetten: `bash scripts/queue-test.sh`, of de oorspronkelijke opdracht uit dit document).

- **Hoe:** de proefmap gaat als tar via stdin naar een container op de server, bereikt met `docker.exe --context thuisserver` (de bestaande SSH-sleutel; geen
  nieuwe rechten). De image (`node:24-trixie` + Go 1.27 + golangci-lint v2.15.0, zoals de CI) wordt eenmalig gebouwd en getagd met een hash van het Dockerfile.
  In de container draait `scripts/queue-test.sh`, met node_modules, `.angular` en de Go-caches in twee eigen volumes (`git-client-mx-queue-work` en `-cache`),
  zodat een volgende run warm begint en de overslaan-marker van de frontend ook daar werkt. De uitvoer komt live terug, de exitcode is die van de tests.
- **De server beschermen** (Forgejo, MongoDB en `knorretje` draaien er ook): 8 van 12 kernen (`QUEUE_CPUS`), 10 GB zonder swap (`QUEUE_MEMORY`), `--oom-score-adj 500`
  zodat bij geheugennood deze container sterft en niet de database, pids-limiet, alleen die twee volumes (geen bindmounts, niet privileged, niet de Docker-socket),
  één run tegelijk (vaste containernaam, een achtergebleven container wordt eerst verwijderd), een tijdgrens van 1500 s, en eerst wachten tot de belasting onder 6 is
  (hooguit 300 s; daarna gaat hij toch door, de queue mag niet blijven hangen).
- **Terugval op lokaal** (met de reden in de uitvoer en in het log, `where=local:<reden>`): `QUEUE_LOCAL=1`, geen `docker.exe`, de server niet bereikbaar (hij gaat
  om 21.00 uur uit), de image niet te bouwen, of de verbinding viel weg zonder eindregel. Een test die op de server **faalt**, valt nooit terug: dat is een echte
  fout, en lokaal herhalen zou een rode run groen kunnen maken.
- **Log:** dezelfde regel als bij een lokale run, met `where=thuisserver`, zodat de telling bij de go-only-proef ook dit meetelt.
- **Getest** in `internal/queuetest/remote_test.go` met een nepversie van docker: elke terugvalroute, doorgifte van de exitcode, geen lokale herhaling, wat er naar
  de server gaat (zonder `.git`, node_modules, `.angular`, dist), de resourcegrenzen en de afwezigheid van extra toegang, het wachten op een rustige server. Zes
  mutaties van het script worden door deze tests gevangen.
- **Let op:** `maxWorkers: 2` in `frontend/vitest-base.config.mts` geldt ook op de server en kost daar ruimte die er is; verruimen kan pas met akkoord.

### Geheugen van de laptop (28 nov. 2026)

De laptop heeft 15,3 GB. Gemeten terwijl WSL maar 0,4 GB gebruikte: 1,1 GB beschikbaar, en 3,4 GB van de pagefile in gebruik. Windows zit dus al krap, ook
zonder testrun. `memory=` in `.wslconfig` is een plafond en geen reservering (`autoMemoryReclaim=gradual` geeft ongebruikt geheugen terug), maar tijdens een
testrun gebruikt de VM wat hij mag: een plafond van 8 GB laat Windows op zo'n moment swappen en de laptop merkbaar trager worden. Daarom staat `memory=6GB` en
`maxWorkers: 2`: één suite past erin (piek ~4,5 GB). **Niet verhogen**, tenzij de laptop meer geheugen krijgt; en nooit twee suites tegelijk (zie de eerste alinea).

### Twee runs op de thuisserver (1 dec. 2026)

`scripts/queue-remote.sh` ondersteunt nu meer runs tegelijk, maar alleen als je dat zegt. Zet het testcommando van de repository op

    QUEUE_SLOTS=2 QUEUE_MEMORY=12g bash scripts/queue-remote.sh

en de diepte van *Test ahead* in de app op 2 (`QUEUE_SLOTS` gelijk aan de diepte; 3 kan ook). Zonder `QUEUE_SLOTS`, of met 1, is er niets veranderd: één
run tegelijk, de vaste containernaam, en een tweede script ruimt de container van het eerste op.

`QUEUE_MEMORY=12g` is nodig: de standaard van 10 GB geeft 5 GB per run, en daarmee viel een volledige run om (zie "Proef 1" onder de checklist).

**Nooit op de laptop: `QUEUE_LOCAL_FALLBACK=0`.** Zonder die instelling valt het script terug op WSL als de server uit staat, bezet blijft of wegvalt. Met
`QUEUE_LOCAL_FALLBACK=0` eindigt de run dan met "GEEN TESTS GEDRAAID", de reden en exitcode 75, en komt er een regel `mode=refused` in het log. De wachtrij
telt dat als rood: zet de branch opnieuw in de wachtrij als de server weer kan. `QUEUE_LOCAL=1` draait wel lokaal, want dat is een keuze en geen terugval.
De instelling werkt pas als dit script in `main` staat (of in de branch die getest wordt); een ouder script negeert haar stil.

- **Een slot per run.** Het eerste vrije slot (een `flock` op `~/.cache/git-client-mx/queue-remote-slot-<n>.lock`; een dood script laat het vanzelf los).
  Slot 0 houdt de naam `git-client-mx-queue` en het volume `git-client-mx-queue-work`, dus de caches die al warm zijn blijven dat; slot 1 en 2 krijgen
  `git-client-mx-queue-s1` en `git-client-mx-queue-work-s1`. Het cache-volume (Go-build, npm) is gedeeld: die caches zijn bedoeld voor tegelijk gebruik.
- **Het budget is van alle slots samen.** `QUEUE_CPUS` (8) en `QUEUE_MEMORY` (10g) worden gedeeld door het aantal slots: bij 2 slots krijgt elke run 4 kernen en
  5 GB (`5120m`), samen niet meer dan wat één run al had. Een `QUEUE_MEMORY` zonder `g` of `m` is niet te delen en valt terug op lokaal, met die reden.
- **Wachten, niet afbreken.** Zijn alle slots bezet, dan wacht een run (`QUEUE_SLOT_WAIT`, 1800 s) en valt daarna terug op lokaal met de reden; een lopende run
  wordt nooit afgebroken. Dit geldt ook voor twee repositories die dezelfde server delen.
- **De belasting.** Draait er naast deze run een andere (`docker inspect`), dan wacht hij niet tot de server rustig is: die belasting is van ons, en het budget is al
  verdeeld. Voor de eerste run blijft het wachten zoals het was.
- **Zonder `flock`** (in WSL en op Linux standaard aanwezig) valt het terug op één slot.
- Bewezen in `internal/queuetest/remote_slots_test.go` met de nepversie van docker: twee echte scripts tegelijk krijgen elk een andere naam en een ander work-volume
  en samen niet meer dan het budget; een derde wacht en valt daarna terug zonder een lopende te storen; zonder slots is alles zoals voorheen; een budget zonder
  eenheid; geen wachten op de eigen buurman. Gemuteerd bevestigd: de naam, het work-volume en het delen van het budget laten elk de test falen.
- **Niet geprobeerd tegen de echte server.**

#### Checklist: twee runs voor het eerst op de echte server

Doel: weten dat twee runs naast elkaar de server niet in de knel brengen, en dat het samen sneller is dan na elkaar. Dit is een proef met twee kleine
branches, geen echte merge. `docker` is hier `docker.exe --context thuisserver` vanuit WSL (zoals het script zelf).

Voorbereiding

- [ ] **Uitgangspunt:** het testcommando staat op `bash scripts/queue-remote.sh` en één run slaagt. Noteer de duur (`seconds=` in `~/.cache/git-client-mx/queue-test.log`).
- [ ] **De server is rustig:** `docker run --rm alpine:3.22 cat /proc/loadavg` geeft als eerste getal minder dan 6, en er loopt geen CI-run van `knorretje`.
- [ ] **De image bestaat:** `docker image ls git-client-mx-queue`. Anders bouwt de eerste run hem en meet je dat mee.
- [ ] **Twee kleine agent-branches**, elk met een eigen bestand (geen overlap), zodat de proef-merge schoon is. Maak ze zo dat een van beide met een bewuste fout kan falen, voor de stap "Falen".

Aanzetten

- [ ] Het testcommando wordt `QUEUE_SLOTS=2 QUEUE_MEMORY=12g QUEUE_LOCAL_FALLBACK=0 bash scripts/queue-remote.sh` (het laatste als niets op de laptop mag draaien).
- [ ] *Test ahead* aan in het menu van de wachtrij; de bevestiging is gelezen.
- [ ] Beide branches vlak na elkaar in de wachtrij (Enqueue, of `report_status` done).

Tijdens de runs (in een tweede venster)

- [ ] **Twee containers:** `docker ps --filter name=git-client-mx-queue --format '{{.Names}} {{.Status}}'` toont `git-client-mx-queue` en `git-client-mx-queue-s1`.
- [ ] **De grenzen kloppen:** `docker inspect -f '{{.Name}} {{.HostConfig.NanoCpus}} {{.HostConfig.Memory}}' git-client-mx-queue git-client-mx-queue-s1` geeft voor beide `4000000000` en `6442450944`.
- [ ] **Het budget klopt:** `docker stats --no-stream` toont samen minder dan 8 kernen en 12 GB; op de server geeft `free -h` ruim beschikbaar geheugen.
- [ ] **De rest van de server leeft:** Forgejo, postgres en `knorretje` staan nog in `docker ps` en zijn niet herstart (`Up` met dezelfde tijd als daarvoor).
- [ ] **De uitvoer noemt het slot:** "slot 1 van 2" in de ene run, "slot 2 van 2" in de andere.
- [ ] **De kaart in de wachtrij:** de tweede branch staat op *Ready after agent/…* terwijl de eerste nog test, en *Land* is voor hem uitgeschakeld.

Na afloop

- [ ] **Landen zonder nieuwe ronde:** land de eerste; de tweede is meteen *Ready to merge*, en `Rounds` blijft 1.
- [ ] **Niets blijft staan:** `docker ps -a --filter name=git-client-mx-queue` is leeg (de run gebruikt `--rm`).
- [ ] **Het log:** `grep where=thuisserver ~/.cache/git-client-mx/queue-test.log | tail -4` toont twee regels met `exit=0`.
- [ ] **Is het sneller?** Elke run mag langer duren dan in het uitgangspunt (4 kernen in plaats van 8), maar de tijd van beide samen moet duidelijk korter zijn dan twee keer het uitgangspunt. Zo niet, dan levert het op deze server niets op: zet het uit.

Falen en wachten

- [ ] **Een gevallen voorganger:** laat de eerste branch falen. De tweede begint opnieuw op de echte basis (`Rounds` 2, geen *Ready after*), en de agent van de tweede kreeg geen melding over de fout van de eerste.
- [ ] **Drie branches, diepte 2:** de derde blijft *Waiting* in de wachtrij tot de eerste geland is, en staat dus niet op de server.
- [ ] **Alle slots bezet (optioneel):** een run van een tweede repository terwijl beide slots draaien, wacht met "alle 2 slots zijn bezet; wachten" en breekt geen lopende run af.

Terugdraaien

- [ ] *Test ahead* uit, het testcommando terug op `bash scripts/queue-remote.sh`. Het volume van slot 1 mag blijven staan, of weg met `docker volume rm git-client-mx-queue-work-s1`.

Uitkomst (invullen): datum, duur van één run en van twee samen, hoogste belasting op de server, en of het blijft aan, wordt bijgesteld of teruggedraaid.

**Proef 1, 2 dec. 2026 (alleen het script, twee tijdelijke worktrees van `main`, `QUEUE_SLOTS=2`, niet via de app): niet aanzetten met 5 GB per run.**

- Goed: twee containers met eigen namen, elk `4000000000` NanoCPUs, `5368709120` geheugen zonder swap en oom-score 500; slot 1 en 2 in de uitvoer; geen
  run brak de andere af; Forgejo, postgres en de runner bleven doorlopen; load hooguit ongeveer 3 op 12 kernen.
- Fout: de run met de volledige frontend (slot 2) eindigde rood door geheugen. Docker meldde een `oom` voor `git-client-mx-queue-s1`, het gebruik liep
  tot 4,77 van 5 GiB, en een Vitest-worker stopte onverwacht (236 van 237 bestanden, alle 1898 uitgevoerde tests geslaagd). In de wachtrij zou dat
  als een falende test tellen.
- Duur: slot 1 69 s (frontend overgeslagen, dus geen vergelijking), slot 2 195 s tot het rood. Een volledige run met 8 kernen en 10 GB duurde de avond
  ervoor 189 s (andere commit). Kernen lijken niet de beperking (piek ongeveer 2,6 van 4), geheugen wel.
- Nog niet gemeten: twee volledige runs tegelijk (slot 1 sloeg de frontend over), en alles in de app.

**Proef 2, 2 dec. 2026 (zelfde opzet, `QUEUE_SLOTS=2 QUEUE_MEMORY=12g`, beide runs volledig): geslaagd.**

- Beide groen (237 testbestanden, 1900 tests, golangci-lint 0 meldingen), geen `oom`, de andere containers niet herstart.
- Duur: `seconds=` 179 en 173; van de eerste start tot beide klaar 216 s, met uploaden. Eén volledige run met 8 kernen en 10 GB duurde de avond ervoor
  189 s (andere commit): twee tegelijk kosten dus weinig meer dan één.
- Piek per run 4,7 en 4,3 GiB van 6 GiB (elke ongeveer 16 s gemeten, de echte piek kan hoger zijn). Op de server bleef minstens 4,2 GB vrij; load hooguit 3,8.
- Het budget voor de tests is hiermee 12 GB in plaats van 10, op verzoek van de gebruiker, en alleen met `QUEUE_MEMORY=12g` in het testcommando: de
  standaard in het script is niet veranderd.
- Nog niet geprobeerd: alles in de app (*Ready after*, landen zonder nieuwe ronde, een gevallen voorganger), en twee runs terwijl de runner zelf bouwt.

**Proef 3, 2 dec. 2026, in de app (*Test ahead*, twee kleine branches die elk alleen een eigen spec toevoegen): geslaagd, met één gebrek in de kaart.**

- Beide testten tegelijk (179 en 183 s in het log; op de kaart 3 min 2 s en 3 min 7 s), beide groen in ronde 1. Piek 4,91 en 5,17 GiB van 6 GiB, minstens
  4,2 GB vrij, geen `oom`. De marge is ruim 0,8 GiB: groeit de testsuite, dan is dit de eerste plek die omvalt.
- De tweede stond op *Ready after agent/proef-a*. Na het landen van de eerste was hij meteen *Ready to merge*, zonder nieuwe ronde, en wat daarna in
  `main` kwam (`6e4dde9e`) was de commit die in de proefmap van slot 2 getest was.
- Gebrek: *Merge into main* stond open op de kaart van de tweede (de backend weigerde het wel), en de kop zei "one branch at a time". Gerepareerd.
- Nog niet geprobeerd: een gevallen voorganger, een derde branch die moet wachten, en twee runs terwijl de runner zelf bouwt.

**Proef 4, 2 dec. 2026, in de app: een gevallen voorganger. Geslaagd.**

- De eerste branch faalde met opzet (na 3 min 36 s). De tweede begon opnieuw op de echte basis: ronde 2, geen *Ready after*, groen in 3 min 2 s, en de
  fout van de eerste stond niet bij hem. Zijn eerste run is door de app afgebroken (geen regel in het log).
- **Gevonden: een afgebroken run stopt niet op de server.** De app doodt de procesgroep in WSL (SIGKILL); `docker.exe` verdwijnt, de container loopt door.
  Nagemaakt met een wegwerpcontainer: 8 s na het afbreken stond hij nog op `Up`. De test draait dan door tot hij klaar is, hooguit `QUEUE_TIMEOUT`
  (1500 s). Het geldt ook zonder *Test ahead* (verwijderen uit de wachtrij, app afsluiten). Meer dan één container per slot kan het niet worden (een
  nieuwe run in dat slot ruimt hem eerst op), dus het budget blijft heel; het kost rekentijd. Een `trap` helpt niet tegen SIGKILL.
- **Opgelost (2 dec. 2026):** na de bron stuurt `queue-remote.sh` elke seconde een teken van leven over stdin (`QUEUE_HEARTBEAT`), en de container stopt de
  tests als stdin dichtgaat of 60 s stil blijft (`QUEUE_HEARTBEAT_GRACE`). Met het echte script nagemeten: 4 s na het afbreken was de container weg (met
  het meten erbij), en in WSL bleef niets achter. De 60 s stilte (verbinding weg zonder dat stdin dichtgaat) is niet nagemaakt.
- Nog niet geprobeerd: een derde branch die moet wachten, en twee runs terwijl de runner zelf bouwt.


### Nog open

- **De frontendfasen overslaan**: loopt als proef tot 5 dec. 2026 (zie hieronder); daarna beslissen.
- **De zware specs goedkoper maken** (hoe `@defer` en grote lijsten in tests renderen): de enige echte oplossing voor de traagheid zelf.

## Speculatief testen (A5, 27 nov. 2026, #37) — ontwerp, gebouwd op 1 dec. 2026 (keuze 1)

Nog niets gebouwd. Dit is het voorstel; de gebruiker kiest hieronder.

### Wat de code nu doet (relevant voor het ontwerp)

- `work` (merge_queue.go) pakt één `QueueWaiting`-item per keer; `prepare` maakt de proef-merge op de
  *huidige HEAD van de basis* (`item.Base`) en draait de tests.
- `Land` doet een fast-forward naar precies `item.Merge` en eist `before.Commit == item.Base`. Dat past
  vanzelf bij speculatie: de proef-merge van item 2 heeft `item1.Merge` als eerste ouder, dus zodra item 1
  landt (basis wordt `item1.Merge`) is `item2.Base == item1.Merge == nieuwe basis` en is de fast-forward
  van item 2 geldig. Er hoeft aan `Land` zelf bijna niets te veranderen.
- De blijvende proefmap (A3) is **één map + één slot per repository**. Twee tegelijk betekent een tweede map.

### Ontwerp

**1. Hoeveel items vooruit: diepte 2 (één speculatief item), instelbaar 1–3, standaard 1 (uit).**
Item *k* wordt getest op `basis + item 1 … item k-1` (een keten: `Merge` van de vorige is `Base` van de
volgende). Diepte 1 is het gedrag van nu. Standaard uit, als `SkipRetest` (#36): per repository te kiezen.
Waarom niet dieper: de kans dat álle voorgangers slagen daalt snel, en elke mislukte voorganger gooit alle
lopende speculatieve proeven weg. GitHub zelf adviseert ook kleine groepen.

**2. Nieuwe toestand per item:** `QueueTesting` krijgt een veld `Behind []string` (branches waar de proef op
steunt). Een item dat klaar is maar waarvan een voorganger nog niet geland is, is `ready` met
`Behind != nil`: de kaart toont "getest op basis + <branch>"; **Land is dan uitgeschakeld** tot de
voorganger geland is (Land weigert met `CodeQueueNotReady`). Zo kan er nooit iets landen buiten de volgorde.

**3. De drie uitkomsten (hier komen de tests voor):**

| Wat er met item 1 gebeurt | Wat er met item 2 gebeurt |
|---|---|
| **Landt** met dezelfde `Merge` als waarop item 2 steunde | Wordt een gewoon `ready` item (`Behind` leeg), geen hertest. Loopt de proef nog, dan loopt hij door en wordt hij daarna ready. |
| **Faalt** (test rood, conflict, fout) of wordt verwijderd | Speculatieve proef stopt (`cancel`), `restart()`, begint opnieuw op de echte basis. Ook een al groene of rode uitslag vervalt: rood kon aan item 1 liggen. |
| **Verschuift** (nieuw bericht, nieuwe commit van de agent, andere basis door een handmatige merge) | Zelfde als faalt: `Merge` van item 1 is niet meer wat item 2 gebruikte, dus opnieuw. (Met #36 aan mag de bestaande `keepable`-regel het nog redden als er geen overlap is.) |

Extra: faalt item 2 terwijl item 1 nog loopt, dan blijft die uitslag *voorlopig*; zodra item 1 landt is hij
definitief (precies de landing-basis getest), faalt item 1 dan wordt item 2 sowieso opnieuw getest.

**4. Herstelronde.** Een agent die via `get_queue_feedback`/auto-feedback een fix pusht, krijgt een nieuw item
dat achteraan de keten aansluit (zelfde regels als "verschuift"). Faalt item 1 en pusht de agent een fix, dan
staat item 2 al opnieuw op de basis en wordt item 1 (fix) daarachter weer speculatief. De auto-feedback voor
item 2 wordt pas verstuurd als zijn uitslag niet meer voorlopig is; anders krijgt een agent een melding over
een fout die aan item 1 lag.

**5. Techniek.**
- `work` wordt een planner: per repository maximaal *diepte* lopende `prepare`-rondes, in volgorde van de rij.
  `queueEntry` krijgt `parent *queueEntry` en `speculativeOn string` (de `Merge` van de voorganger).
- `prepare` krijgt de `base` mee als parameter in plaats van `Head()` van de basis te lezen.
- Elke parallelle ronde heeft een eigen proefmap: `persist-<hash>` voor slot 0, `persist-<hash>-s1`, `-s2`
  voor de volgende (zelfde slotbestand-mechanisme als nu; een bezet slot valt terug op een wegwerpmap).
  De WSL-kopie net zo (`…-wsl-s1`).
- `Land` wordt alleen aangeroepen voor een item zonder `Behind`; na een landing roept `settleAfterLand` de
  planner aan, die de keten herbouwt (kinderen van het geland item worden `Behind`-vrij).

### Wat het kost op deze laptop (cijfers uit de metingen van 25–26 nov.)

- **CPU:** één volledige testronde (`go test` + `ng test` + `ng build` + lint) verzadigt de 4 WSL-processors
  (`processors=4`). Twee rondes tegelijk delen die 4 cores, dus elke ronde duurt ongeveer 1,6–2× langer
  (2¾ min → ruim 4 min), en de totale doorlooptijd van twee items verbetert dus **nauwelijks (±10–20 %)**
  zolang WSL op 4 cores staat. De winst komt uit wachttijd die géén CPU is: `npm ci`/netwerk, 9P-kopie,
  de review, en het tijdverlies van "item 1 landt, item 2 begint pas dan". Wil je echte winst, dan hoger
  `processors` in `.wslconfig` (de machine heeft er 16; docker houdt er dan minder over).
  Op native Windows zonder WSL is er meer ruimte.
- **Geheugen:** WSL heeft 4 GB. `ng build`/`ng test` pieken elk rond 1–1,5 GB, `go test` met linken van
  `git.test` rond 1 GB. Twee rondes tegelijk zitten daar tegen aan; diepte 3 geeft een kans op OOM-kills
  (een ronde die om een geheugenreden rood wordt, kost net zoveel als wat we willen besparen). Voorstel:
  diepte 2 vereist dat `.wslconfig` ≥ 6 GB heeft, anders blijft de instelling op 1 en zegt de app waarom.
- **Schijf:** per extra slot een `node_modules` (~0,5–1 GB) plus de kopie op ext4 (~100 MB). Slots ouder dan 14
  dagen gaan weg zoals nu.
- **Verspilde rondes:** bij een mislukte voorganger zijn ≤ *diepte − 1* rondes weggegooid. Bij een
  slagingspercentage van 80 % per item is dat gemiddeld ~0,2 ronde extra per item; bij 50 % (veel
  agent-fouten) wint speculatie niets en kost het alleen CPU. Daarom de standaard "uit".

### Eerlijk oordeel

Op dit systeem (4 cores, 4 GB in WSL) is de winst klein; de eerder gebouwde stappen (blijvende map #35,
niet opnieuw testen na Land #36, review niet blokkerend #38) leveren meer per euro. Speculatie loont pas na
meer cores/geheugen voor WSL, of bij veel agents tegelijk met langzame, niet-CPU-gebonden tests.

### Keuze

1. **Bouwen zoals hierboven**: diepte 2 als instelling per repository (standaard uit), geheugenvoorwaarde.
2. **Bouwen, maar eerst `.wslconfig` verruimen** (aanbevolen als je dit echt wilt): zelfde ontwerp, en de
   handleiding raadt `processors=8`, `memory=8GB` aan.
3. **Niet bouwen** (nu): laat dit staan tot WSL meer middelen heeft; sluit #37 met dit ontwerp als resultaat.

## Gebouwd: de merge-trein (1 dec. 2026, keuze 1)

Code: `merge_queue_speculative.go` (planner, ketenbewaking, instelling), `prepare` en `land` in `merge_queue.go`,
`settleAfterLand` in `merge_queue_skip.go`, het slot per ronde in `merge_queue_persistent.go`; de instelling
`SpeculativeDepth` in `internal/settings`. In de UI: *Test ahead* in het menu van de wachtrij.

### Wat er gebouwd is, naast het ontwerp

- **Instelling per repository, standaard 1 (uit), 1 tot 3.** Aanzetten in de app zet 2 en vraagt een bevestiging; de tekst noemt wat het kost.
- **`QueueItem.Behind`**: de branches waarop de proef-merge steunt. Niet leeg betekent: `Land` weigert met `CodeQueueNotReady`
  ("waiting for agent/one"), de kaart zegt *Ready after agent/one*, en een rood heet *Failed, maybe not its own*.
- **Planner in plaats van één werker** (`schedule`, `nextRun`, `runEntry`): hoogstens *diepte* rondes tegelijk. Het eerste wachtende item
  steunt op de laatste voorganger die test of klaarstaat, maar pas als die zijn proef-merge heeft (`prepare` meldt hem vóór de tests via
  `specStart.published`). Een keten is hoogstens *diepte* lang: bij diepte 2 wacht een derde tot de eerste geland is.
- **Ketenbewaking** (`reconcileChains`, bij elke `List`): een item dat op een voorganger steunt begint opnieuw op de echte basis zodra die
  voorganger weg is, faalt, opnieuw begint of een andere proef-merge heeft. Ook een uitslag die al klaar was: groen op iets dat nooit landt
  telt niet, en rood kon aan de voorganger liggen.
- **Landen van de voorganger** (`adoptChildren`, binnen dezelfde lock als de landing): wat op precies die proef-merge steunde, blijft staan en
  verliest de voorganger uit `Behind`, ook als het nog test. Er is dus geen nieuwe ronde: dat is de winst.
- **Een rood achter een voorganger is voorlopig**: geen melding (`onFinished`) en geen opdracht aan de agent, zodat die geen fout krijgt die aan
  de voorganger lag. Landt de voorganger, dan is het rood definitief en komt beide alsnog (`releaseProvisional`, `announceReleased`).
- **Een eigen proefmap per ronde**: slot 1 en 2 heten `persist-<hash>-s1`, `-s2` (en `-wsl-s1`), met eigen slotbestand en eigen kopie in WSL. Het slot
  reist via de context (`withTrialSlot`) omdat het testcommando er een heel stuk onder zit.

### Bewust anders dan het ontwerp

- **Geen geheugenvoorwaarde op `.wslconfig`.** Het ontwerp liet diepte 2 alleen toe bij ≥ 6 GB in WSL. De tests draaien nu op de thuisserver
  (`scripts/queue-remote.sh`); daar is het budget (8 kernen, 10 GB) wat telt, en het script verdeelt het over de slots (zie "Twee runs op de
  thuisserver").
- **Het bericht van de proef-merge** (`DossierService.forQueue`) leest nog `Base..Head` van het item; bij een keten is `Base` de proef-merge
  van de voorganger. Het gaat alleen om het voorstel voor het bericht, niet om wat er landt.

### Bewezen

`merge_queue_speculative_test.go` (zeven tests, 25 keer herhaald zonder uitval): steunen op de proef-merge van de voorganger met die als eerste ouder;
Land weigert vóór de voorganger en slaagt erna zonder nieuwe ronde (één ronde per branch); diepte 1 doet niets nieuws; een gevallen voorganger
laat het kind opnieuw beginnen op de echte basis; een rood achter een voorganger meldt niets tot de voorganger landt; een keten is niet langer dan
de diepte en loopt door na elke landing (drie branches); het slot in de mapnaam; de instelling wordt gevalideerd en onthouden. Gemuteerd
bevestigd: Land zonder `Behind`-controle, de ketenbewaking uit en kinderen niet adopteren laten elk een test falen. Frontend: de tekst van de
kaart (`queue-card.spec.ts`) en de store.

### Nog open

- **Niet geprobeerd in de draaiende app**, alleen met tests en een nagebootste testopdracht. Hetzelfde voor twee runs op de echte server.
- **Diepte 3** is getest met drie branches op diepte 2, niet met een keten van drie op diepte 3.
