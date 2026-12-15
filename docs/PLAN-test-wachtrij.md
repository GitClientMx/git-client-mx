# Plan: een testwachtrij voor agents (en minder geheugen per worktree)

Status: onderzoek en plan, 15 dec. 2026. **Fase 1 (lokale lock) is gebouwd** op 15 dec. (`scripts/local-lock.sh`, `scripts/local-lock-hold.sh`, `internal/queuetest/local_lock_test.go`); de rest nog niet.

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
| Vitest begrensd | `maxWorkers: 2` | `frontend/vitest-base.config.mts` |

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

## Volgorde

| Fase | Wat | Omvang | Risico |
|---|---|---|---|
| 0 | **Meten:** piek-RAM en -CPU met 1, 2 en 3 agents die testen; hoe groot is de tar-upload; hoe lang wacht een slot | klein | geen |
| 1 | Lokale lock in `test-linux.sh`, `queue-test.sh` en `queue-remote.sh` (onderdeel 2). Op zichzelf al een flinke verbetering | klein | laag |
| 2 | `QUEUE_CMD` in `queue-remote.sh`, `scripts/agent-test.sh` met geraakte tests, gereserveerd queue-slot (onderdeel 1) | middel | middel: raakt het script waar de queue op draait; er is `internal/queuetest` voor tests |
| 3 | CLAUDE.md-regel, frontendtests van agents naar de server, `npm ci` niet meer verplicht in een nieuwe worktree (onderdeel 3 en 4, optie 1) | klein | laag |
| 4 | Alleen als fase 0-3 niet genoeg is: hook, symlink van `node_modules` | middel | hoger |

Fase 1 kan los en meteen: ze helpt ook zonder server. Fase 0 beslist of fase 4 ooit nodig is.

## Open vragen voor fase 0

- Hoeveel RAM gebruikt een lopende agent zelf, los van tests? (Dat bepaalt of drie agents zonder tests al krap zijn.)
- Is de server genoeg om twee agent-slots plus een queue-slot én de CI-runner aan te kunnen? De budgetten (8 kernen, 10 GB) zijn nu voor één queue-run bedacht.
- Wil je dat agents buiten kantooruren (server uit) wachten op de server, of direct lokaal verder (met lock)? Nu is het laatste het voorstel.
