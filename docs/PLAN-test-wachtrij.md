# Plan: een testwachtrij voor agents (en minder geheugen per worktree)

Status: onderzoek en plan, 15 dec. 2026. **Fase 1 (lokale lock) is gebouwd**, en na fase 0 **gewogen gemaakt** (Go-runs twee tegelijk, queue-run alleen), op 15 dec. (`scripts/local-lock.sh`, `scripts/local-lock-hold.sh`, `internal/queuetest/local_lock_test.go`); **Fase 2 is gebouwd** op 15 dec. (`scripts/agent-test.sh`, `scripts/agent-test-run.sh`, `QUEUE_ROLE=agent` in `scripts/queue-remote.sh`, `--emit` in `scripts/test-changed.sh`); **Fase 3 is gebouwd** op 15 dec. (regel in `CLAUDE.md`, `docs/ONTWIKKELEN.md`: `npm ci` is in een nieuwe worktree niet meer nodig voor tests). De hook en de symlink van `node_modules` (fase 4) zijn bewust niet gebouwd: eerst kijken of de regel volstaat.

Wat fase 1 nog niet doet: `nice` en een lagere `GOMAXPROCS` onder een lokale run, en de lock om een run die niet via deze scripts loopt (een kale `go test` of `ng test`; dat is fase 3).

## Het probleem in één alinea

De merge queue voorkomt al dat twee branches tegelijk landen, en haar eigen testrun is al beheerst: `scripts/queue-remote.sh` draait hem op de
thuisserver, met slots, een CPU- en geheugenbudget en een wachtrij. **De overbelasting komt van de testruns die agents zelf doen tijdens het werken**
(`task test:linux`, `ng test`, `npm ci`, `golangci-lint`) direct in hun eigen worktree. Daar zit geen enkele begrenzing op: elke agent start een eigen
Go-suite (tienduizenden git-processen) en eigen Vitest-workers (tot ongeveer 1,9 GB per jsdom-worker). WSL heeft 4 GB (`.wslconfig`), dus twee agents zitten
al aan de grens en een derde tilt de laptop over de rand.

Dit is dus geen tweede merge queue, maar het **uitbreiden van de bestaande slot-mechaniek naar de testruns van agents**.

## Wat er al is (en hergebruikt wordt)

| Onderdeel | Wat het doet | Bron |
|---|---|---|
| Testen op de thuisserver | Bron als tar naar een container, caches in volumes, uitvoer live terug | `scripts/queue-remote.sh` |
| Slots | `QUEUE_SLOTS` 1-3, `flock` op een bestand naast het log, budget gedeeld door de slots | idem |
| Grenzen op de server | 8 van 12 kernen, 10 GB zonder swap, hogere oom-score, tijdgrens, heartbeat zodat een afgebroken run stopt | idem |
| Terugval | Server onbereikbaar (uit om 21.00 uur), geen docker, verbinding weg: lokaal in WSL. `QUEUE_LOCAL_FALLBACK=0` weigert dat | idem |
| Frontend overslaan | Hash over de frontend; geen wijziging sinds de laatste groene run = overslaan | `scripts/queue-test.sh` |
| Alleen geraakte tests | Go-pakketten en frontend-specs die de wijziging raakt | `scripts/test-changed.sh` |
| Vitest begrensd | `maxWorkers: 2`, op de thuisserver 4 (`VITEST_MAX_WORKERS`) | `frontend/vitest-base.config.mts` |

Wat ontbreekt: een ingang voor agents die door **hetzelfde** slotsysteem loopt, een lokale lock voor de terugval, en een manier om te voorkomen dat een
agent het omzeilt.

## Het voorstel

### Onderdeel 1: `scripts/agent-test.sh`, de enige testingang voor agents

Eén script dat agents in plaats van `task test:linux`, `ng test` en `go test` gebruiken. Het:

1. kiest standaard **geraakte tests** (de logica van `test-changed.sh`), en alleen met `--all` de hele suite;
2. stuurt de run naar de thuisserver via `queue-remote.sh`, met een nieuwe variabele `QUEUE_CMD` zodat de container een ander commando draait dan de hele
   `queue-test.sh`;
3. gebruikt **dezelfde slots** als de merge queue. Zo concurreren agents en queue om één budget en kan de server niet worden overvraagd;
4. valt terug op lokaal als de server er niet is, maar dan achter een lock (onderdeel 2).

Slotverdeling (bij `QUEUE_SLOTS=3`): slot 0 is gereserveerd voor de merge queue, slot 1 en 2 zijn voor agents. Zonder reservering kan een rij
agents de queue uithongeren, en `flock` is niet eerlijk (wie net kijkt, wint).

### Onderdeel 2: lokale lock als terugval

- Eén `flock` op `~/.cache/git-client-mx/test-local.lock` (zelfde map als de bestaande logs en slotbestanden). Een tweede lokale zware run wacht.
- Daaronder `nice` en een lagere `GOMAXPROCS` / `go test -p 2`, zodat een lokale run de laptop niet vastzet.
- `queue-test.sh` neemt dezelfde lock als de queue lokaal terugvalt. Anders kan een queue-run bovenop een agent-run komen.
- Wachten heeft een grens, daarna een duidelijke melding (geen stille hang), en een afgebroken run laat de lock vanzelf los (flock op een open bestand, zoals nu).

### Onderdeel 3: afdwingen, niet alleen vragen

- Regel in `CLAUDE.md`: agents testen met `scripts/agent-test.sh`, nooit direct `go test`, `ng test` of `task test*` voor de volledige suite.
  (Past bij de bestaande regel dat tests in WSL draaien: die regel wordt "via agent-test.sh".)
- Optioneel: een PreToolUse-hook die een kale `ng test`, `npm ci` of `go test ./internal/...` weigert met een verwijzing naar het script. Dat is
  bewezen mogelijk (zie de notitie over hooks), maar het is het meest invasieve onderdeel en kan achteraf.

### Onderdeel 4: geheugen en schijf per worktree

Eerst meten, dan kiezen. Gemeten: de `node_modules` van de frontend is 400 MB op schijf, en elke worktree heeft er een eigen nodig (`npm ci`).
**Nog niet gemeten:** het echte werkgeheugen per agent (Claude Code zelf, taalservers, build-processen). Zonder die meting weet ik niet of de winst in RAM
of in schijf en installatietijd zit.

Opties, van veilig naar ingrijpend:

1. **Frontend niet in de worktree testen.** De server heeft `node_modules` en `.angular` al in een volume. Als agents frontendtests via
   `agent-test.sh` draaien, hoeft een worktree geen `npm ci` meer, tenzij de agent de frontend zelf bouwt of een editor nodig heeft. Dit is de
   beste verhouding tussen winst en risico.
2. **Gedeelde `node_modules` via een symlink** naar de hoofdmap. Spaart 400 MB per worktree, maar breekt bij een branch die `package-lock.json` wijzigt, en
   Vite/Angular kunnen struikelen over symlinks (`preserveSymlinks`). Alleen proberen als optie 1 niet genoeg is.
3. **Backend-agents zonder frontend** (sparse-checkout van `frontend/`). Past alleen voor taken die de frontend echt niet raken; bindings uit
   `frontend/bindings` blijven nodig voor Go-codegen, dus dit vergt zorg.
4. **Gedeelde Go-cache.** `GOCACHE` is al per gebruiker gedeeld; controleren dat WSL en Windows niet elk een eigen kopie opbouwen.

## Voor- en nadelen

| | Voordeel | Nadeel / risico |
|---|---|---|
| **Agents via de thuisserver** | Laptop blijft vrij; 12 kernen en 16 GB in plaats van 4 GB WSL; warme caches; hetzelfde budget als de queue | Server staat 's nachts uit en deelt zijn kernen met Forgejo, MongoDB en de CI-runner (drie jobs); een tar-upload per run; een agent wacht soms op een slot |
| **Slot voor de queue gereserveerd** | De queue kan niet worden uitgehongerd | Eén slot minder voor agents: met 3 slots maar twee agent-runs tegelijk |
| **Lokale lock** | Simpel, geen netwerk, werkt altijd als terugval | Eén zware run tegelijk: bij uitval van de server wachten agents op elkaar. Dat is bedoeld, maar langzamer |
| **Geraakte tests als standaard** | Meeste runs worden klein; de volledige suite is voor de queue en de CI | `test-changed.sh` kan iets missen (`--shallow` nog meer); de queue blijft het vangnet, dus een gemiste fout komt later aan het licht |
| **CLAUDE.md-regel** | Geen code, meteen actief | Een regel is geen slot: een agent kan hem negeren |
| **PreToolUse-hook** | Echt afdwingen | Meer onderhoud; een te strenge patroonlijst blokkeert legitieme commando's |
| **Frontend op de server testen** | Geen `npm ci` per worktree, geen Vitest-workers op de laptop | Een agent kan een bouwfout niet lokaal reproduceren zonder `npm ci`; de uitvoer moet duidelijk teruggekomen |
| **Gedeelde `node_modules`** | 400 MB per worktree minder | Breekt bij een gewijzigde `package-lock.json`; symlink-problemen met Vite |

## Wat ik niet voorstel

- **Een eigen planner of daemon.** `flock` en bestaande scripts volstaan en gaan vanzelf goed bij een gecrasht proces. Een daemon is een extra ding
  dat kan hangen.
- **Agents laten testen via Forgejo-CI per push.** De runner doet drie jobs tegelijk, doet de volledige frontend en is te traag voor de werklus.
- **Alleen `maxWorkers` of `GOMAXPROCS` verder verlagen.** Dat is al geprobeerd (1 december: `isolate:false` en `maxWorkers: 1` maakten het erger)
  en verplaatst het probleem alleen.
- **Meer WSL-geheugen.** De laptop heeft 15 GB en had op 28 nov. maar 1,1 GB beschikbaar; zie de notitie in `.wslconfig`.

## Fase 2 zoals gebouwd (afwijkingen van het voorstel)

- **Geen "gereserveerd queue-slot", maar een eigen pool voor agents.** Een slot van de queue reserveren zou de bestaande slotlogica (`QUEUE_SLOTS`, het budget dat over de slots wordt gedeeld, de merge-trein) verstrikken. In plaats daarvan heeft `QUEUE_ROLE=agent` eigen containers (`git-client-mx-queue-agent-<n>`), volumes en slotbestanden, en een eigen budget per slot (3 kernen, 6 GB; zie de volledige test hieronder: 4 GB was te weinig). De queue kan dus niet worden uitgehongerd, en een agent breekt nooit een queue-run af. Het kost dat de server in het ergste geval queue (8 kernen, 10 GB) plus twee agents (6 kernen, 12 GB) tegelijk draagt: meer dan de 12 kernen en 15,6 GB (22 GB aan plafonds). De cpu's zijn een plafond, het geheugen een harde grens met een hogere oom-score voor deze containers, en elke run wacht eerst tot de belasting laag is. Bij twee agents met zware frontendruns tegelijk kan dat knellen; verlaag dan `QUEUE_AGENT_SLOTS` of `QUEUE_AGENT_MEMORY`.
- **Het plan wordt aan de laptopkant gemaakt**, omdat de container geen `.git` heeft (`test-changed.sh --emit` schrijft het, base64 gaat mee in `AGENT_PLAN_B64`).
- **Lokale terugval zit in `agent-test.sh`, niet in `queue-remote.sh`.** Er is geen Go in WSL, dus `queue-remote.sh` kan een agentplan daar niet draaien; het eindigt met 76 en `agent-test.sh` gaat lokaal verder (Go via `test-linux.sh`, de frontend achter de zware lock). Bij `--all` draait die terugval ook ESLint, `ng build` en golangci-lint (met `GOOS=linux`), zodat een lokale `--all` hetzelfde dekt als `queue-test.sh`; zonder golangci-lint op het pad is de run rood.
- **Gemeten op de echte server (15 dec.):** een Go-pakket met `--shallow`: 18 s van commando tot uitslag; twaalf frontendspecs (met eerste `npm ci` in het slot): 42 s; frontend-run zelf 9 s. Servers overdag bijna leeg (belasting 0,3).
- **Niet automatisch getest:** `agent-test.sh` zelf en `test-changed.sh --emit` (ze hebben een echte repository, `go list`, `git` en op Windows `wsl.exe` nodig). Wel met de hand op de echte server en in de terugval geprobeerd; de rest (`queue-remote.sh` in de agentrol en `agent-test-run.sh`) heeft tests in `internal/queuetest`.

## Volledige test met meerdere agents (15 dec. 2026)

Twee `agent-test.sh --all` tegelijk op de server, plus een derde met `QUEUE_LOCAL_FALLBACK=0` (pool vol); server en laptop gemeten, met een noodrem bij minder dan 2 GB op de server.

| | 4 GB per slot | 6 GB per slot |
|---|---|---|
| Agent 1 | mislukt: exitcode 137 (OOM, 3,98 van 4 GiB) | geslaagd, 200 s |
| Agent 2 | mislukt: 287 van 288 specs, "Worker exited unexpectedly" | geslaagd, 200 s |
| Agent 3 | wachtte 15 s, exitcode 75, niets lokaal | idem |
| Laptop | WSL-belasting max 0,2; Windows minstens 2,8 GB vrij | belasting max 0,3; minstens 2,5 GB vrij |
| Server | belasting max 4 op 12; minstens 5,6 GB beschikbaar | belasting max 4,9; minstens 5,6 GB beschikbaar |

Conclusie: de hele frontendsuite haalt ~4 GB per container, dus **de standaard van `QUEUE_AGENT_MEMORY` is 6g**. Met 6 GB halen beide runs 288 van 288 specs (2229 tests) en geeft `golangci-lint` 0 issues; de laptop merkt niets van de agents. Niet geprobeerd: een queue-run (8 kernen, 10 GB) tegelijk met twee agents op de server (22 GB aan plafonds op 15,6 GB); dat kan de server in de problemen brengen.

## Fase 4 zoals gebouwd (15 dec. 2026)

- **PreToolUse-hook** `scripts/hooks/deny-bare-tests.mjs`, aangesloten in `.claude/settings.json` voor Bash en PowerShell. Weigert alleen brede, kale runs waar ze een opdracht zijn: `go test` met `...`, `ng test`, `npm test`, `npx vitest`, `task test*`, ook binnen `wsl ... bash -lc '...'`, achter een voorvoegsel (`timeout 120`, `env X=1`, `wsl -d … --`), in een subshell, met `.exe` erachter en naast een `git commit`. De opdracht wordt daarvoor in woorden geknipt zoals een shell dat doet: wat tussen aanhalingstekens of in een heredoc staat (een commitbericht) is tekst en nooit een opdracht. Een `go test` op één pakket, alle scripts en `npm ci` blijven toegestaan; `AGENT_TEST_BYPASS=1` is de nooduitgang. Kapotte invoer blokkeert nooit. De reden wijst naar `agent-test.sh`. Getest in `internal/queuetest/deny_bare_tests_test.go`.
- **Gedeelde `node_modules` (symlink) niet gebouwd.** Na fase 3 hoeft een worktree geen `npm ci` meer voor tests; de symlink zou alleen 400 MB schijf per worktree sparen en risico geven (`package-lock.json`, Vite). Pas doen als schijf een probleem blijkt.
- Een hook geldt pas na een nieuwe Claude Code-sessie; lopende sessies houden hun oude instellingen.

## Volgorde

| Fase | Wat | Omvang | Risico |
|---|---|---|---|
| 0 | **Meten:** piek-RAM en -CPU met 1, 2 en 3 agents die testen; hoe groot is de tar-upload; hoe lang wacht een slot | klein | geen |
| 1 | Lokale lock in `test-linux.sh`, `queue-test.sh` en `queue-remote.sh` (onderdeel 2). Op zichzelf al een flinke verbetering | klein | laag |
| 2 | `QUEUE_CMD` in `queue-remote.sh`, `scripts/agent-test.sh` met geraakte tests, gereserveerd queue-slot (onderdeel 1) | middel | middel: raakt het script waar de queue op draait; er is `internal/queuetest` voor tests |
| 3 | CLAUDE.md-regel, frontendtests van agents naar de server, `npm ci` niet meer verplicht in een nieuwe worktree (onderdeel 3 en 4, optie 1) | klein | laag |
| 4 | Alleen als fase 0-3 niet genoeg is: hook, symlink van `node_modules` | middel | hoger |

Fase 1 kan los en meteen: ze helpt ook zonder server. Fase 0 beslist of fase 4 ooit nodig is.

## Meetresultaten (fase 0, 15 dec. 2026)

Gemeten op de laptop (Ryzen 7 8840U, 16 threads, 15,6 GB; WSL 8 processors en 3,9 GB) terwijl er één agent en de app draaiden. Samplers elke seconde:
vrij geheugen en vmmemWSL in Windows, `MemAvailable`, swap en load in WSL. De ruwe reeksen zijn niet bewaard; de cijfers hieronder zijn de samenvatting.

| Meting | Uitkomst |
|---|---|
| Een lopende agent (`claude.exe` van deze worktree) | **~200 MB** werkgeheugen. De app met zijn hulpprocessen samen ~1,4 GB. Een agent kost zelf dus weinig. |
| Windows in rust | 3,2 GB van 15,6 GB vrij, pagefile 0,5 GB |
| WSL in rust | 3,3 GB van 3,9 GB beschikbaar, swap 0 |
| Bron voor de server (`tar`, zonder `.git`, `node_modules`, `dist`) | **20,3 MB**, 2,4 s om te maken. Op het LAN verwaarloosbaar. |
| Thuisserver overdag | 12 kernen, 15,6 GB, **14,0 GB beschikbaar**, belasting 0,2; acht containers (Forgejo, runner, postgres, ...). Bereikbaar in 1,1 s. |
| **Go-suite, één run** (bouw + run) | **60 s** (bouw ~20 s op Windows, run 40 s in WSL). WSL: laagste beschikbaar **3065 MB** (dus ~0,85 GB gebruikt), geen swap, load 4,8 op 8. Windows: vrij zakt van ~3,3 naar **2,2 GB** (de bouw, ~1 GB). |
| **Go-suite, twee runs tegelijk** (alleen de run-fase) | Elk **58 s** in plaats van 40 s, samen dus sneller dan achter elkaar (58 s tegen 80 s). WSL: laagste beschikbaar **2848 MB**, geen swap, maar **load 14,2 op 8 processors**. Windows: laagste vrij 2,5 GB. |

Niet gemeten, en waarom:

- **Drie runs tegelijk.** Dat is precies wat de laptop op tilt zet; ik heb hem niet bewust die kant op geduwd.
- **De frontendsuite.** Een volledige run duurt ~175 s en overschrijdt de grens van twee minuten, en de worktree heeft geen `node_modules`. De cijfers hieronder komen uit `.wslconfig` en `docs/ONTWIKKELEN.md` (28 nov.): één jsdom-worker tot ~1,9 GB; met 3 workers daalde het beschikbare WSL-geheugen tot 156 MB met 471 MB naar swap en willekeurige timeouts; met 2 workers 522 MB, geen swap, piek ~4,5 GB.
- **Wachttijd voor een slot** en **de duur van een run op de server.** `~/.cache/git-client-mx/queue-test.log` in WSL is leeg, dus er is geen geschiedenis om uit te lezen.

### Wat de metingen veranderen aan het plan

1. **De Go-suite is niet het geheugenprobleem.** Een run gebruikt ~0,85 GB in WSL, en twee tegelijk passen ruim in 3,9 GB. Wat ze samen kosten is **rekenkracht** (load 14 op 8 processors) en de bouwfase op Windows. De frontendsuite is de echte geheugenverbruiker: twee van die runs naast elkaar (2 workers x 1,9 GB elk) passen niet in 3,9 GB.
2. **De lock van fase 1 was daardoor te grof voor alleen Go-tests (inmiddels opgelost: gewogen lock).** Twee Go-runs tegelijk zijn samen sneller dan achter elkaar en veilig voor het geheugen; de lock zet ze toch achter elkaar. Voor de frontend is hij wel precies goed. **Voorstel voor een vervolgstap:** een gewogen lock: een Go-run neemt één van twee plekken, een frontendrun (of `--all`) neemt beide. Dat is een kleine uitbreiding van `local-lock.sh` (twee lockbestanden).
3. **Een agent zelf kost weinig (~200 MB).** "Elke agent heeft zijn eigen worktree nodig en gebruikt veel geheugen" klopt dus niet voor het werkgeheugen van de agent. Het wordt veroorzaakt door wat hij **start**: tests, `npm ci` (400 MB `node_modules` op schijf per worktree) en builds. Onderdeel 4 optie 1 (frontend op de server testen, geen `npm ci` per worktree) blijft daarom de beste winst; een gedeelde `node_modules` via een symlink levert vooral schijf op en weinig RAM.
4. **De server heeft veel ruimte** (14 GB beschikbaar, load 0,2 overdag), en 20 MB uploaden kost niets. Het budget van 8 kernen en 10 GB voor de queue is niet krap; de enige beperking is dat hij om 21.00 uur uitgaat.
5. **Prioriteit:** fase 2 en 3 (agents via de server, frontend daar) leveren meer dan verder sleutelen aan de lokale lock. De lokale lock blijft nodig als terugval, maar met de gewogen vorm.

## Open vragen

- Past het budget van de server (8 kernen, 10 GB) bij twee agent-slots plus een queue-slot terwijl de CI-runner (drie jobs) ook draait? Overdag lijkt het ruim; dit is met echte parallelle runs op de server nog niet geprobeerd.
- Wil je dat agents buiten kantooruren (server uit) wachten op de server, of direct lokaal verder (met lock)? Nu is het laatste het voorstel.
