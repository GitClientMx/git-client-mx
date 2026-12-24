# Ontwikkelen

Hoe je Git Client MX bouwt, test en uitbrengt, hoe de app werkt en hoe ze eruit hoort te zien.
Wat nog open staat en wat bewust niet gebeurt, staat in [ROADMAP.md](ROADMAP.md). Gebruikers lezen
de [README](../README.md) en de handleiding in `site/`.

- [Uitgangspunten](#uitgangspunten)
- [Nodig](#nodig)
- [Commando's](#commandos)
- [Testen](#testen)
- [CI](#ci)
- [Prestatiemeting](#prestatiemeting)
- [De handleiding](#de-handleiding)
- [End-to-end-tests](#end-to-end-tests)
- [Releases en updates](#releases-en-updates)
- [Omgevingsvariabelen](#omgevingsvariabelen)
- [Opbouw](#opbouw)
- [Clone en nieuwe repository](#clone-en-nieuwe-repository)
- [Repository health](#repository-health)
- [Submodules en LFS](#submodules-en-lfs)
- [Credentials en identiteit](#credentials-en-identiteit)
- [Ondertekende commits](#ondertekende-commits)
- [CI-status in Historie](#ci-status-in-historie)
- [Blame en de geschiedenis van regels](#blame-en-de-geschiedenis-van-regels)
- [Zoeken in de wijzigingen](#zoeken-in-de-wijzigingen)
- [Twee refs vergelijken](#twee-refs-vergelijken)
- [Lost & found](#lost--found)
- [Vangnet: snapshots van ongecommit werk](#vangnet-snapshots-van-ongecommit-werk)
- [Interactieve rebase](#interactieve-rebase)
- [Bisect](#bisect)
- [Claude Code koppelen (MCP)](#claude-code-koppelen-mcp)
- [Agent-cockpit (Worktrees)](#agent-cockpit-worktrees)
- [Claude in de app](#claude-in-de-app)
- [Icon](#icon)
- [MCP](#mcp)
- [Assistent](#assistent)
- [Uitgangspunten voor nieuwe functies](#uitgangspunten-voor-nieuwe-functies)
- [Wat naar Claude gaat](#wat-naar-claude-gaat)
- [Lokale opslag](#lokale-opslag)
- [Leerlus en routines](#leerlus-en-routines)
- [Overig gedrag](#overig-gedrag)
- [Bitbucket Cloud](#bitbucket-cloud)
- [Ontwerptaal](#ontwerptaal)
- [Dossiers](#dossiers)
- [Meldingen (toasts)](#meldingen-toasts)
- [Dicteren](#dicteren)

## Uitgangspunten

- git-client-mx is een desktop-GUI voor git: Angular in een Wails v3-venster, een Go-backend die de geïnstalleerde `git` aanstuurt, een MCP-endpoint voor Claude Code en Claude in de app. Wat de app doet, staat in de [README](../README.md).
- De interface is Engels, ook wat Claude in de app zegt. Commentaar in de code en deze documentatie zijn Nederlands. De gebruikershandleiding (`site/`) is Engels.
- Alleen Windows (macOS en Linux: niet gepland). De CI op Linux is de enige dekking daarbuiten.
- Forge-neutraal: de forge volgt uit de remote-URL; er is geen voorkeursforge. Geen registratie van kosten of tokens.
- Een feature is pas klaar als de handleidingpagina erbij staat.

## Nodig

- Go 1.26 of nieuwer (CI: 1.27), Node.js 24 met npm, git 2.40 of nieuwer
- `wails3` v3.1.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- `golangci-lint` v2 (CI: v2.15.0)
- WSL met Ubuntu-24.04 voor de Go-tests (andere distributie: `WSL_DISTRO`)
- Een nieuwe worktree heeft `npm ci` in `frontend` alleen nodig om de frontend lokaal te draaien (`ng serve`), te bouwen of te linten. Voor tests niet: `bash scripts/agent-test.sh` draait de frontendtests op de thuisserver, en `--all` ook ESLint, de build en `golangci-lint`

## Commando's

| Commando | Wat het doet |
|---|---|
| `wails3 dev` | App met live reload; Go wordt herbouwd, de frontend draait op `ng serve` (poort 9245) |
| `wails3 build` | Productiebuild naar `bin/git-client-mx.exe` |
| `wails3 task test` | Go-tests in WSL, `internal/credstore` en `internal/trash` op Windows, en Vitest. Samen ongeveer een minuut |
| `wails3 task test:windows` | Alle Go-tests native op Windows; 14 minuten of meer, alleen als je iets Windows-specifieks raakte |
| `wails3 task test:changed` | Alleen de tests die je wijzigingen kunnen raken (`scripts/test-changed.sh [--base <ref>] [--shallow] [--dry-run]`) |
| `scripts/test-linux.sh git services` | Alleen die pakketten in WSL |
| `wails3 task lint` | `golangci-lint` en ESLint |
| `npm run lint` (in `frontend`) | ESLint, overgeslagen als niets in de frontend veranderde sinds de laatste geslaagde run. `npm run lint:force` draait altijd, `npm run lint -- <bestand>` op één bestand |
| `npm run screenshots` / `screenshots:guide` | Screenshots in `docs/screenshots` (README) of `site/src/assets/screenshots` (handleiding), van een verzonnen demo-repository; eerst `npm run e2e:build` |
| `wails3 task run:server` | De app als webserver op http://localhost:8080 met werkende bindings (voor E2E) |
| `task sync` | `main` en de tags naar Codeberg en GitHub |

`wails3 task build:frontend` genereert eerst de bindings in `frontend/bindings` en bouwt dan `frontend/dist`, dat Go embedt. `frontend/bindings` is gegenereerd: niet met de hand wijzigen. Genereer ze via Bash, niet via PowerShell 5.1: daar valt de lege `-f ''` van `wails3 generate bindings` weg, waarna `-clean=true` als waarde van `-f` geldt.

Gebruik voor Go-commando's nooit `./...` lokaal: in `frontend/node_modules` staan npm-pakketten met losse Go-bestanden. Gebruik `./internal/...`. `golangci-lint` typecheckt ook `package main`, dat `frontend/dist` embedt: zonder build volstaat een lege `frontend/dist/index.html`.

`wails3 task common:update:build-assets` zet `build/ios` terug; verwijder die map daarna weer.

## Testen

- **Go**: table-driven parsertests met vaste fixtures; integratietests met echte `git` in `t.TempDir()`. `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_NOSYSTEM` en `GIT_CEILING_DIRECTORIES` houden de config van de ontwikkelaar buiten de test.
- **Zet in een test nooit `credential.helper=manager`.** Een eigen `GIT_CONFIG_GLOBAL` isoleert de opslag van de credential helper niet: `credential reject` heeft zo echte logins uit Windows Referentiebeheer gewist. Gebruik `store --file` of de nep-helper `!true manager`. In WSL draaien de tests daarom met `GIT_CONFIG_GLOBAL=/dev/null`.
- **Snelheid.** `internal/services`, `internal/git` en `internal/mcp` starten samen duizenden git-processen (op Windows 80 ms of meer per stuk, in Linux 2 ms). Ze draaien parallel (`t.Parallel()`); `TestMain` zet in elk van die pakketten één git-omgeving voor het hele proces. `t.Setenv` kan niet samen met `t.Parallel()`. Een test die de globale config verandert, roept `ownGlobalConfig` aan en loopt niet parallel; schrijft een parallelle test er toch in, dan faalt het pakket na afloop.
- Een test die lokaal langer dan een paar minuten loopt, breek je af: dan draait hij niet in WSL of hangt er iets.
- **Fuzz-tests.** `internal/git/fuzz_test.go` heeft per parser van git-uitvoer een doel. `go test` draait alleen de zaden. Zelf: `go test ./internal/git -run '^$' -fuzz '^FuzzParseStatus$' -fuzztime 60s`. Een vondst komt in `internal/git/testdata/fuzz/<doel>/`: repareer de parser, schrijf een gewone test met die invoer en verwijder de map.
- **Angular**: Vitest voor stores en componenten, met `createFakeBackend()` uit `src/app/testing`. Een globale test-setup maakt `localStorage` voor elke test leeg. `vitest-base.config.mts` zet `maxWorkers: 2`: elke jsdom-worker kost tot ongeveer 1,9 GB, en met drie liep een VM van 6 GB vol (willekeurige timeouts in steeds een andere spec). Op de thuisserver zet de CI `VITEST_MAX_WORKERS=4`, en `scripts/queue-remote.sh` 4 in een slot met minstens 6 GB (anders 2; gemeten: piek 5,2 GB, Vitest 54 s op 3 kernen); zonder die variabele blijft de laptop op 2. ESLint `--concurrency` is gemeten en verworpen: elke draad bouwt zijn eigen TypeScript-programma (typegestuurde regels), en met 4 draden liep een container van 6 GB vol. Zware specs krijgen `allowHeavySpec`.
- Draai tests en lint met `NO_COLOR=1`; ANSI-codes verstoren de uitvoer. Draai `golangci-lint` vóór je een branch aan de merge-wachtrij geeft.
- `ng test` en vitest wachten zonder `CI=true` op wijzigingen.
- jsdom heeft geen layout: virtual scroll krijgt in tests een hoogte via een mock van `clientHeight`, en CodeMirror krijgt een lege `Range.getClientRects`.
- **WSL**: de worktree heeft een `.git` met een Windows-pad (`GIT_CEILING_DIRECTORIES`); WSL zonder git-lfs slaat de LFS-tests over.
- **Echte diensten** zijn opt-in via omgevingsvariabelen (zie [Omgevingsvariabelen](#omgevingsvariabelen)). `GCMX_LIVE_FORGE=1 go test ./internal/services -run TestLiveForge -v` vraagt anoniem aan echte forges.

### Testcommando van de merge-wachtrij

Voor deze repository is dat `bash scripts/queue-test.sh` (Go-tests, frontend, `golangci-lint`), of `bash scripts/queue-remote.sh`, dat hetzelfde in een container op de thuisserver draait (Docker-context `thuisserver`) en bij onbereikbaarheid lokaal in WSL verdergaat. `QUEUE_LOCAL_FALLBACK=0` weigert die terugval (exitcode 75), `QUEUE_LOCAL=1` draait altijd lokaal, `QUEUE_SLOTS=2` of `3` laat meer runs naast elkaar toe (gelijk zetten aan de diepte van *Test ahead*). Een falende test op de server valt nooit terug. `queue-test.sh` slaat de frontendfasen over als de frontend gelijk is aan de laatste groene run in die proefmap (vast sinds 6 dec. 2026, na een proef van een week: 52 van 163 runs sloegen over, mediaan 16 s tegen 224 s voor een volledige run, en geen frontendfout in main door het overslaan; `QUEUE_FULL=1` draait alles; CI draait altijd alles). `internal/queuetest` bewaakt dat besluit. Log: `~/.cache/git-client-mx/queue-test.log`. **Lokale testlock** (`scripts/local-lock.sh`): wat lokaal draait neemt een `flock` op `~/.cache/git-client-mx/test-local-<n>.lock`, zodat de laptop niet overbelast raakt. Twee soorten: een Go-run (`scripts/test-linux.sh`, dus `task test:linux`) is *light* en neemt één van `QUEUE_LOCAL_LOCK_SLOTS` (standaard 2) plekken, dus twee Go-suites tegelijk mogen (gemeten: ~0,85 GB per run en samen sneller dan achter elkaar); de queue-run (`queue-test.sh` en de lokale terugval van `queue-remote.sh`) is *heavy* en neemt alle plekken, want de frontendsuite past niet naast een andere run. Een run die moet wachten, wacht hooguit `QUEUE_LOCAL_LOCK_WAIT` (1800 s) en eindigt dan met `GEEN TESTS GEDRAAID` en exitcode 75; `QUEUE_LOCAL_LOCK=0` zet de lock uit, `QUEUE_LOCAL_LOCK_SLOTS=1` maakt elke run uitsluitend. Niet op de thuisserver (`QUEUE_WHERE=thuisserver`: daar heeft elk slot een eigen container). `test-linux.sh` start in WSL een houder (`scripts/local-lock-hold.sh`) die de plek vasthoudt tot het script stopt, ook bij afbreken, en die ook de bouw van de testbinaries dekt. Zie `docs/PLAN-test-wachtrij.md`. **Tests tijdens het werken (agents):** `bash scripts/agent-test.sh` in plaats van `task test` of een kale `go test`/`ng test`. Het bepaalt met `scripts/test-changed.sh --emit` welke Go-pakketten en frontendspecs je wijzigingen raken (`--all` voor alles met lint, `--shallow`, `--dry-run`, `--local`), en draait die op de thuisserver via `queue-remote.sh` met `QUEUE_ROLE=agent`: een eigen pool van `QUEUE_AGENT_SLOTS` (2) slots, los van de queue, elk 3 kernen en 6 GB (`QUEUE_AGENT_CPUS`, `QUEUE_AGENT_MEMORY`), met `scripts/agent-test-run.sh` in de container (npm ci alleen bij een andere `package-lock.json`). De container heeft geen `.git`, daarom komt het plan base64 mee in `AGENT_PLAN_B64`. Kan de server niet (uit, slots bezet, verbinding weg), dan eindigt `queue-remote.sh` met 76 en gaat `agent-test.sh` zelf lokaal verder: Go via `test-linux.sh`, de frontend achter de zware lock; `QUEUE_LOCAL_FALLBACK=0` geeft 75. Een falende test valt nooit terug. **Hook:** `.claude/settings.json` bevat een PreToolUse-hook (`scripts/hooks/deny-bare-tests.mjs`) die in Claude Code een brede kale testrun weigert (`go test` met `...`, `ng test`, `npm test`, `npx vitest`, `task test*`, ook in `wsl ... bash -lc '...'`) en naar `agent-test.sh` verwijst. Eén Go-pakket testen, alle scripts in `scripts/` en een commitbericht blijven toegestaan; `AGENT_TEST_BYPASS=1` vóór de opdracht zet de weigering uit. `internal/queuetest` bewaakt de patronen.

Terug naar het commando van vóór `queue-test.sh` (het overslaan van de frontend afbreken): zet dit als testcommando.

    CGO_ENABLED=0 go test -tags purego ./internal/... && cd frontend && npm ci --no-audit --no-fund && npm run lint && npx ng test --watch=false && npx ng build && cd .. && CGO_ENABLED=0 golangci-lint run --build-tags purego . ./internal/...

## CI

Forgejo Actions op de eigen Forgejo: [.forgejo/workflows/ci.yml](../.forgejo/workflows/ci.yml). Bij elke push van een branch en pull request, behalve als alleen documentatie of `site/` verandert, en met de hand via **Run workflow**. Niet bij een tag.

- **Go**: tests op Linux zonder cgo (`-tags purego`: de Linux-backend van Wails laadt GTK pas bij het starten), `golangci-lint` voor Linux en voor Windows, en een Windows-build.
- **Frontend**: `npm ci`, ESLint, Vitest en de productiebuild met de budgetten (`angular.json`).
- **End-to-end**: Playwright in de headless shell van Chromium.
- **Prestaties** (`bench`): alleen op `main` of met de hand.

**Remotes.** `origin` is de eigen Forgejo (`ssh://git@forgejo.thuisserver.local:2222/Martijn/git-client-mx.git`). Een push mirror zet pushes door naar Codeberg (remote `codeberg`). Push daarom altijd naar `origin` en nooit met de hand geforceerd elders: de mirror pusht geforceerd en haalt weg wat op Forgejo ontbreekt. GitHub (`github.com/GitClientMx/git-client-mx`, remote `github`) loopt alleen bij na een release: `task sync` (`task sync -- github` voor alleen GitHub) pusht `main` en ontbrekende tags, forceert nooit en pusht geen agent-branches.

**Runner.** `knorretje` op de thuisserver (gedefinieerd in docker-desktop-mx, `ci/forgejo-runner/compose.yaml`), drie jobs tegelijk, geen `actions/cache`, een gedeeld volume voor de downloads van npm. De jobs draaien in `node:24-trixie`, niet in `bookworm`: daar zit git 2.39, te oud (en 2.39 struikelt over `%GT`). Op Codeberg slaan de jobs zich over (`if: github.server_url != 'https://codeberg.org'`). De thuisserver gaat om 21.00 uur uit; dan wacht een push tot de volgende dag. Acties staan vast op een commit-hash, niet op een tag.


**Secrets** op de eigen Forgejo (per repository of per gebruiker):

- `ACCESS_TOKEN`: Codeberg-token met `read:user` en `write:repository`, voor release en handleiding.
- `GH_ACCESS_TOKEN`: GitHub-token (fine-grained, alleen deze repository, "Contents: Read and write"). Niet `GITHUB_…`, Forgejo weigert zulke namen. Zonder dit secret slaat de release GitHub over.
- `UPDATE_SIGN_KEY` (secret) en `UPDATE_PUBLIC_KEY` (variabele): ed25519-sleutelpaar voor `SHA256SUMS`.
- Geen secret om te ondertekenen: dat gebeurt op de laptop met de kaart (zie [Releases en updates](#releases-en-updates)).

## Prestatiemeting

Benchmarks voor `Log`, `Status` en de graph staan in `internal/git/bench_test.go`, op een gegenereerde repository van 100.000 commits in `~/.cache/git-client-mx/bench/` (`GITMX_BENCH_COMMITS` voor een ander aantal).

```
scripts/bench.sh              # meten in WSL en vergelijken met de basislijn
scripts/bench.sh --no-check   # alleen meten (bin/bench.txt)
node scripts/bench-check.mjs bin/bench.txt --update   # basislijn vervangen
```

De CI-job faalt als een benchmark meer dan 3x zo traag is als `scripts/bench-baseline.json` (ruim, omdat de machines niet gelijk zijn). Richtwaarden: eerste logpagina (500 commits) 350 ms, alle 100.000 commits 700 ms, status 10 ms, graph 15 ms. De graph is dus geen knelpunt; de logpagina kost bijna alles door `--date-order`.

## De handleiding

Engelse gebruikershandleiding in `site/` (Astro Starlight). Lokaal: `npm install` en `npm run dev` in `site`, dan http://localhost:4321/git-client-mx/. `npm run build` controleert elke interne link (`starlight-links-validator`).

[site.yml](../.forgejo/workflows/site.yml) publiceert bij een push naar `main` die `site/` raakt (of **Run workflow**) met `git-pages-cli` (vaste versie, SHA-256 gecontroleerd) op https://martijnschimmel.codeberg.page/git-client-mx/; een pull request bouwt alleen. Hij draait niet op Codeberg en gebruikt daarom `ACCESS_TOKEN`. De git-pages-action zelf werkt op deze runner niet (als Docker-action botst hij met `--add-host` uit de runnerconfig). De site draait onder een subpad, dus pagina's linken relatief. Een eigen domein kan later: dan `site:` met dat domein, de eerste keer `server: codeberg.page`, en de `base` in `astro.config.mjs` vervalt.

Opbouw van een functiepagina: (1) het probleem in gewone woorden, een situatie en geen definitie; (2) stappen met screenshot en sneltoets; (3) welk `git`-commando de app uitvoert; (4) wat als het misgaat (ongedaan maken, foutmelding). Doelgroep: lezers met enige git-ervaring; jargon linkt naar de begrippenlijst. Screenshots komen uit het script, niet uit de hand.

## End-to-end-tests

Playwright tegen de app in de servermodus, in `frontend/e2e`.

```bash
cd frontend && npm run e2e:build && npm run e2e
```

`e2e:build` bouwt de frontend en `bin/git-client-mx-server` (`-tags server`); daarna volstaat `npm run e2e` zolang alleen tests veranderen. Elke test maakt een eigen repository en opent die via de bewaarde tabs, zoals na een herstart (de mapkiezer werkt in de servermodus niet). De server krijgt een eigen git-config en eigen instellingen met één voorbeeldrepository in de recente lijst; de startschermtest draait eerst, omdat de recente lijst er maar twaalf houdt. Op Windows in de geïnstalleerde Edge, elders Chromium (`npx playwright install chromium`). De data van de laatste run staat in `git-client-mx-e2e` in de tijdelijke map. Instelbaar: `GCMX_E2E_PORT` (9877), `GCMX_E2E_CHANNEL`, `GCMX_E2E_ROOT`.

De servermodus heeft geen klembord, geen native dialogen en geen login; het is een testbuild die niet in de release zit.

## Releases en updates

Een tag `v*` op een commit die op `main` groen is (CI draait niet op een tag) maakt een release met Windows-installers (amd64 en arm64), `SHA256SUMS` en `SHA256SUMS.sig`. De installers bouwt en ondertekent de laptop, met de kaart in de lezer; [release.yml](../.forgejo/workflows/release.yml) controleert en publiceert:

```bash
git tag -a v0.2.0 -m "Versie 0.2.0"
FORGEJO_TOKEN=… UPDATE_PUBLIC_KEY=… build/release/windows.sh v0.2.0   # of: wails3 task release:windows -- v0.2.0
```

Stap voor stap, van het insteken van de kaartlezer tot de release op de drie servers, met wat te doen als het misgaat: [ONDERTEKENEN.md](ONDERTEKENEN.md).

- **Op de laptop** (`build/release/windows.sh`, Git Bash): bouwt uit de tag (`git archive`, dus precies wat getagd is) frontend, exe's en installers, zoals de CI dat deed, en ondertekent exe, uninstaller en installer met Authenticode via `build/windows/sign.cmd` (signtool, tijdstempel van Certum). NSIS roept dat zelf aan voor de uninstaller en de installer (`!uninstfinalize`/`!finalize` met `= 0`, zodat een mislukte handtekening de build laat falen). Daarna `signtool verify /pa` en `build/release/signedby`, de tag naar origin als hij daar ontbreekt (niet geforceerd), en de installers bij de release op de eigen Forgejo (`publish.sh`, lege notes). De kaart vraagt per handtekening mogelijk de pincode. `--proef` bouwt en ondertekent uit de werkmap als 0.0.0, zonder pushen of uploaden (in `bin/release-proef`).
- **Waarom niet in de CI**: de sleutel staat op een smartcard van Certum en kan de kaart niet uit; de vorige opzet met een `.pfx` als secret kan daarmee niet.
- **Welk certificaat**: `build/release/signing-certificate.txt` (SHA-256 en thumbprint per certificaat). Het script kiest het eerste dat in de opslag van Windows staat; de CI aanvaardt alleen deze. Bij verlenging (jaarlijks) komt de nieuwe regel erbij.
- **In de CI**: `build/release/fetch-signed.sh` wacht hoogstens 45 minuten op beide installers, controleert ze met `osslsigncode verify` (handtekening, keten, tijdstempel) en `build/release/signedby` (de ondertekenaar staat in de lijst; zonder die controle zou elk geldig certificaat volstaan), en dan `SHA256SUMS` met de update-handtekening. Daarna de release op de eigen Forgejo aanvullen, dezelfde bestanden en notes op Codeberg en als laatste op GitHub, alle drie met `build/release/publish.sh` (eerst concept, dan bestanden, dan zichtbaar, zodat de app nooit een release zonder installer ziet). Een bestaande release wordt alleen aangevuld, dus een run kan altijd opnieuw.
- Staat de tag nog niet op Codeberg of GitHub, dan pusht de job hem zelf (alleen die tag, niet geforceerd). `task sync` is er om `main` daar bij te werken.
- Een ongeldig Codeberg-token valt al voor de build op. Een publicatie zonder `UPDATE_SIGN_KEY` faalt.
- **Run workflow** zonder tag: proefbuild 0.0.0, 7 dagen als artifact. Met tag: een release van Codeberg ook op Forgejo en GitHub zetten (gecontroleerd met handtekening en checksum, niet opnieuw gebouwd) en lege notes invullen.
- **Tagbescherming** op Forgejo, Codeberg en GitHub (ruleset) is nodig: de workflow komt uit de getagde commit, dus wie een `v*`-tag kan pushen, kan de secrets laten uitlezen. De melding "Bypassed rule violations" bij de eigenaar is geen fout.
- `build/release/prune.sh <server> <repo> [--delete]` ruimt oude releases op (standaard blijven er 2; tags blijven).
- **Installer**: NSIS (`build/windows/nsis/project.nsi`), per gebruiker in `%LOCALAPPDATA%\Programs\Git Client MX`, zonder UAC (dan kan de app zichzelf bijwerken). De versie komt uit de tag. `build/release/check-pe.sh` controleert de architectuur van de exe (er is geen ARM-machine).
- **Updates**: alleen een release-build zoekt (`-X main.updateSource`, vast Codeberg, want de eigen Forgejo is van buiten niet bereikbaar; en `-X main.updateKey`, zonder sleutel zoekt een build niet). Een halve minuut na het starten en daarna dagelijks. **Update** controleert de ed25519-handtekening van `SHA256SUMS`, de versieregel daarin (`# version x.y.z`, tegen een downgrade met een oude handtekening) en de checksum van de installer van de eigen architectuur, start hem en sluit de app. Alleen https op dezelfde host, alleen nieuwere versies. Sleutels maken: `go run ./build/release/sumsign -generate`. De updater van Wails (`pkg/updater`) is niet gebruikt: die vervangt de exe zelf en kent Codeberg niet.
- **Ondertekenen**: Authenticode met het certificaat "Open Source Developer" van Certum (zie hierboven). Een nieuw certificaat bouwt bij SmartScreen opnieuw reputatie op; de eerste downloads kunnen nog een waarschuwing geven. De proefbuild in de CI is niet ondertekend.
- **Release-notes** (`internal/releasenotes`; lokaal: `go run ./cmd/release-notes -previous v0.10.0 -ref main`): wat veranderde sinds de vorige tag, langs de eerste-ouder-lijn. Een merge met een reden in het onderwerp (`Merge branch 'agent/x': <reden>`) geeft die reden; een merge zonder reden (ook `Merge main in …`) geeft de commits die hij binnenbracht (`M^1..M`), zodat niets verloren gaat of dubbel staat. Merge-berichten komen dus in de notes terecht: kijk ze vóór het taggen na. Met `-agent-notes` (alleen als `refs/notes/agents` op origin staat) komt onder een item `Why: <vraag>`. Faalt het commando, dan gaat de release door met een verwijzing.

## Omgevingsvariabelen

| Variabele | Waarvoor |
|---|---|
| `GIT_CLIENT_MX_SETTINGS` | Ander instellingenbestand dan `%APPDATA%\git-client-mx\settings.json` |
| `GIT_CLIENT_MX_TRASH_TEST=1` | Ook de test die echt iets in de prullenbak zet |
| `GIT_CLIENT_MX_CREDENTIAL_TEST=1` | Ook de test die echt in Windows Referentiebeheer schrijft (eigen voorvoegsel) |
| `GIT_CLIENT_MX_ASKPASS_EXE` | Askpass testen met de echte app-binary |
| `GIT_CLIENT_MX_MCP_TOKEN` | Alleen servermodus: vast token voor het MCP-endpoint |
| `WAILS_SERVER_HOST` | Alleen servermodus: moet loopback zijn (`localhost`, `127.0.0.1`, `::1`); een ander adres weigert de start, want de servermodus heeft geen aanmelding |
| `GIT_CLIENT_MX_WSL_TEST=<distro>` | `go test -run InRealWSL ./internal/services` op Windows |
| `GCMX_REAL_CLAUDE=1`, `GCMX_REAL_CLAUDE_DIR` | Tests in `internal/desktop` met een echte Claude Code |

De app zet zelf, alleen voor de git-processen die hij start, `GIT_CLIENT_MX_ASKPASS_ADDR` en `_TOKEN` (dan gedraagt de binary zich als askpass-helper) en bij een interactieve rebase `GIT_CLIENT_MX_REBASE_PLAN` en `_DIR` (met `--git-client-mx-sequence-editor` of `--git-client-mx-editor` schrijft hij de todo-lijst of een bericht en stopt).

## Opbouw

```
main.go              bootstrap: services registreren, venster openen (met assistant_toolbox.go, updates.go, servermode_*.go)
cmd/release-notes    de release-notes, ook lokaal
internal/git         git aanroepen en uitvoer parsen; weet niets van Wails
internal/services    de API voor frontend en MCP: validatie, DTO's, foutcodes; weet niets van Wails
internal/mcp         MCP-endpoint: JSON-RPC over HTTP, tools, bevestiging, auditlog
internal/assistant   Claude in de app: agentlus, toegestane git-commando's, herstelpunten
internal/llm         AI-aanbieders achter één Provider-interface: Anthropic en de OpenAI-vorm (Mistral, Gemini, OpenAI, lokaal)
internal/agentcli    terminal-agents achter één CLI-interface: Claude Code, Mistral Vibe, Gemini CLI, Codex
internal/desktop     wat Wails of Windows nodig heeft: dialogen, klembord, terminal, ConPTY
internal/forge       forge herkennen en bevragen (GitHub, GitLab, Forgejo/Gitea, Bitbucket Cloud)
internal/repo        watcher op de git-metadata (meldt repository:changed)
internal/settings    recente repositories, instellingen, de kluis met tokens en sleutel
internal/askpass     git en ssh vragen via een dialoog om wachtwoord of passphrase
internal/rebaseedit  de app als editor bij een interactieve rebase
internal/credstore   logins van git in Windows Referentiebeheer
internal/sshkeys     SSH-sleutels in ~/.ssh
internal/trash       prullenbak (alleen Windows)
internal/update      updates zoeken en controleren
internal/redact      geheimen uit git-tekst voordat die naar Claude of een log gaat
internal/secretscan  geheimen in een diff vóór de commit
internal/pathglob    patronen zoals .gitignore (grenzen voor agents)
internal/releasenotes, voice (lokaal dicteren met whisper.cpp), lfsfake en queuetest (alleen tests)
frontend/bindings    gegenereerd door wails3
frontend/eslint-rules  eigen opmaakregels (geen Prettier)
frontend/src/app     core (Backend, stores, thema), features (weergaven), shared
site/                gebruikershandleiding
scripts/, build/     test-, bench-, sync- en releasescripts; icon en Windows-build
```

### Keuzes en waarom

| Onderwerp | Keuze | Waarom |
|---|---|---|
| Git-backend | De `git` CLI, porcelain- en `-z`-uitvoer parsen | Volledige feature-set; credentials, hooks en config gedragen zich als in de terminal |
| Shell | Wails v3 | Meerdere vensters, nette bindings |
| Frontend | Angular 22, standalone, zoneless, signals, `OnPush`, strict | Signals passen bij events van buiten Angular |
| UI-basis | Angular CDK + `@angular/aria` + eigen SCSS | Radix is React; Aria is het headless equivalent (ng-primitives alleen als iets ontbreekt). Geen UI-bibliotheek |
| Diff-viewer | Eigen renderer met CDK virtual scroll | Licht, en regels kiezen past er direct in |
| Merge-editor | Een bewerkbaar resultaat (CodeMirror 6) met elk conflict als blokwidget over de markeringen | Echte teksteditor zonder er een te schrijven |
| MCP | Eigen JSON-RPC over Streamable HTTP, geen SDK | Vier berichten volstaan; elke controle vóór de rest |
| MCP-bereik | Alleen de repository die open is, geen padparameter | Claude ziet wat de app toont; eenvoudiger en veiliger |
| Weggooien | Eerst prullenbak, dan `git restore` | Terug te halen; lukt de prullenbak niet, dan verandert er niets |
| Lokale wijzigingen bij wisselen, merge, rebase | Git beslist | Zelfde gedrag als de terminal |

### Go-backend

- **Runner** (`internal/git`): `exec.CommandContext` met losse argumenten, nooit via een shell. Elke aanroep krijgt een `context`; services nemen hem als eerste parameter en Wails koppelt hem aan een annuleerbare promise. Vaste opties: `core.quotepath=false`, `color.ui=false`, `GIT_TERMINAL_PROMPT=0`, `GIT_EDITOR=true`, `--no-optional-locks` voor leesacties. Op Windows `CREATE_NO_WINDOW`.
- **`GIT_LITERAL_PATHSPECS=1` staat altijd aan.** Paden gaan via stdin (`--pathspec-from-file`). Gevolgen: `:(literal)` of `:(glob)` zou deel van de naam worden; `stash push -u` heeft `--no-literal-pathspecs` nodig (anders blijft `:/` een bestandsnaam en blijven niet-gevolgde bestanden staan); `add --renormalize .` en `git grep` met glob zetten de variabele voor die ene aanroep op 0; `git check-ignore` weigert ermee.
- **Argument-injectie**: invoer na `--end-of-options` of `--`, refnamen via `check-ref-format`, hashes via `ValidHash`. `reset` en `checkout` kennen `--end-of-options` pas sinds git 2.44, `cherry-pick` en `revert` beschermen er pas dan mee, en `rev-parse` drukt het letterlijk af: daar houdt validatie vooraf een naam met `-` tegen. `check-ref-format --branch` klapt `@` uit: een naam die verandert, wordt afgewezen.
- **Vertaalbare meldingen** niet parsen waar het anders kan (porcelain, `diff --cached --quiet`, de toestand na een aanroep). Waar het niet anders kan (`local_changes`), herkent de app de Engelse tekst.
- **Foutcodes**: `services.Error{code, detail}`; Wails zet die als `cause`, de frontend maakt er een `AppError` van en vertaalt de code. Remote-fouten: `auth_failed`, `host_unknown`, `remote_not_found` (ook een privérepository zonder toegang), `remote_unreachable`.
- **Workspace**: services werken alleen in een via `Open` geopende repository; paden uit de frontend moeten `filepath.IsLocal` zijn. Eén synchronisatie, merge of rebase per repository tegelijk (`busy`).
- **Watcher** (`internal/repo`, fsnotify op `.git` en `refs/`, debounce) meldt `repository:changed`. fsnotify watcht niet recursief: bewerkingen in de werkmap ziet de app bij focus van het venster.
- **Git for Windows zet `pull.rebase=false` in de systeemconfig**: `PullRebase` negeert de scope `system`, anders zou de app nooit vragen.
- **Askpass**: de app-binary is zelf `GIT_ASKPASS` en `SSH_ASKPASS` (`SSH_ASKPASS_REQUIRE=force`) en vraagt via TCP op 127.0.0.1 met een geheim token aan de draaiende app. Werkt ook als GUI-exe. Het antwoord wordt nergens bewaard.
- **Vanzelf ophalen** (`Runner.RunQuietly`) leegt askpass en zet `GCM_INTERACTIVE=never`: nooit een dialoog.
- **Staging per regel** (`internal/git/patch.go`): bouwt een patch uit de getoonde diff; elke keuze draagt de hunk-kop mee en de backend weigert met `stale_diff` als die niet meer klopt (nooit een patch op een diff die de gebruiker niet zag). Een gekozen toevoeging komt direct na zijn verwijdering; een hunk met "No newline at end of file" gaat alleen in zijn geheel; hernoemd, binair, conflict en submodule geven `partial_not_supported`. Een diff met witruimte negeren is niet als patch te gebruiken.
- **Conflicten**: de drie versies uit de index, samengevoegd met `merge-file --zdiff3`. Oplossen gaat via de index (`hash-object`, `update-index --index-info`, `checkout-index`), zodat regeleinden en filters kloppen. Bij een rebase is "ons" de branch waarop je opbouwt: de UI noemt de kanten bij naam. `rebase --continue` laat een lege commit weg, `cherry-pick --continue` niet (`empty_step`).
- **Graph**: lanes in Go (`internal/git/graph.go`), de frontend tekent alleen (hoogstens 24 banen). De graph-toestand blijft per repository bewaard; gefilterd is er geen graph. "Alle branches" is `--branches --remotes --tags HEAD`, niet `--all`.
- **Ongedaan maken** (`UndoService`): logboek in `<git-dir>/git-client-mx/undo.json`; controleert vóór het terugdraaien of het nog kan (`undo_blocked`).

### Frontend

- `core/wails/backend.ts` is de enige plek die bindings en `@wailsio/runtime` importeert; tests vervangen hem door `createFakeBackend()`.
- Stores in `core/state` met signals. Hergebruik: `Latest` (laatste aanvraag wint), `ActionState` (busy, fout, run; `ActionState.toasting` voor meldingen), `Poller` (`once`/`every`/`stop`) in plaats van eigen timers.
- **Bij de open repository:** lees `RepositoryStore.root` (een string, verandert niet bij een commit) en nooit `repository()?.root` in een effect: `repository()` is na elke commit een nieuw object. `onRepositorySwitch(root, …)` voor opruimen bij een andere repository, `whenRepositoryChanged(root, …)` voor `repository:changed`. Wat een store van de backend haalt voor de open repository is een `RepositoryResource(root, fetch, initial, { reloadOnChange, onSwitch, equal, clearOnError })`: leeg en opnieuw laden bij een wissel, `reload()` voor de open repository. Een `Resource` zonder repository-binding blijft voor de rest.
- **Status:** `ChangesStore.status` heeft `equal: sameValue`; een gelijke status is hetzelfde object. Wie na elke verversing opnieuw moet lezen wat de status niet laat zien (de inhoud van een bestand), leest `ChangesStore.refreshed()`. In specs: `backend.status.mockResolvedValue(x)` geeft steeds hetzelfde object, Go niet; gebruik `mockImplementation(() => Promise.resolve(structuredClone(x)))`.
- **Diff van een gekozen bestand:** `FilePane<F>(file => DiffTask | null)` in `core/state/file-pane.ts` houdt het gekozen bestand en zijn diff bij (`select`, `reload`); `commitFileDiff` en `compareFileDiff` maken de taak, met de plaatjes erbij bij een afbeelding. Een `DiffTask` krijgt de witruimte-keuze mee: `DiffLoader` haalt de getoonde diff zelf opnieuw op als witruimte negeren omgaat, dus geen eigen effect op `DiffPreferences.ignoreWhitespace` in een store. Maak beide in een veldinitialisatie (injectiecontext).
- **Annuleerbare operaties** (een `Operation<T>` uit de backend: zoeken, een vraag aan de historie, optimaliseren): `OperationRunner` in `core/state/operation-runner.ts`. `run(() => operation)` annuleert de vorige, laat alleen de laatste tellen en geeft `{ ok, value }` of `{ ok: false, error }`, met `error: null` voor afgebroken of opgevolgd (geen fout om te tonen); `running` gaat bij `cancel()` meteen uit, en opruimen van de component of store annuleert. Niet voor een operatie waarvan "bezig" moet blijven tot git na het annuleren klaar is (clone ruimt dan nog op), of waar annuleren een eigen melding via `ActionState` heeft (login).
- **Een opdracht naar een agent** (een `FeedbackDelivery` uit Go): `AgentDelivery.send(() => backend.sendX(…), texts, { busy, onError })` in `shared/ui/agent-delivery.ts` zet busy aan en uit, kiest de terminal of zet de opdracht op het klembord, meldt een fout (standaard als toast) en geeft `'sent'`, `'copied'` of `'failed'`. `deliver` blijft voor wie de `FeedbackDelivery` al heeft.
- **Zoekveld met een lijst eronder** (combobox: palette, branch-menu, repository-menu): `ListCursor(items, optionId, resetOn)` in `shared/ui/list-cursor.ts` houdt de gekozen regel bij (`index`, `current`, `activeId`), doet de pijltjes, Enter en Escape (`keydown(event, { enter, escape })`), houdt de regel in beeld en staat weer bovenaan als `resetOn` omgaat (een `linkedSignal`, geen effect).
- **Eén ronde tegelijk, daarna nog één:** `SingleFlight(task)` in `core/state/single-flight.ts` voor verversen dat vaak tegelijk gevraagd wordt (focus, een event, een timer): `run()` geeft de lopende ronde terug en doet daarna precies één extra ronde; `reset()` bij een andere repository. Gebruikt door `ChangesStore.refresh`, `CiStore`, `SignatureStore` en `RepositoryActivityStore`. Of een antwoord nog telt, controleert de taak zelf (een eigen generatieteller).
- **Gedeelde UI, niet opnieuw bouwen:** `askNewBranch(dialog, …)` (naam en "Switch to the new branch") in `features/branches`; `showConflicts(router, outcome)` na een operatie die op een conflict kan stoppen; `forgeByHost` en `FORGE_KIND_NAMES` in `shared/forges.ts`; `app-worktree-menu-items` (met `part` en `withoutMerge`) voor het worktree-menu; `app-launch-options` voor pogingen, plek, agent en model bij een start; `input[appSecret]` voor een sleutel of token (niet voor een nieuwe passphrase); `app-queue-smell` en `app-queue-finding` voor de wachtrij; `app-diff-excerpt` voor een kort stuk diff in een lijst (de `DiffViewer` is voor een heel bestand); `CopiedFlag` voor een "Copied"-vinkje.
- **Gedeelde SCSS, niet opnieuw uitschrijven:** `%caps`, `%ellipsis`, `%link`, `%card`, `%detail-output` en `%visually-hidden` uit `styles/_text.scss` (met `@use` en `@extend`); `%filter-chip` uit `styles/_chips.scss` voor de vorm van een aan/uit-chip; `tint.tint($tone, $amount)` en `tint.tinted-tones` uit `styles/_tint.scss` voor een getinte achtergrond met de kleur als tekst; `features/worktrees/_dossier-section.scss` voor de secties van het merge-dossier. Een variant die bewust afwijkt zet zijn eigen regels na de `@extend`; let erop dat `@extend` de gedeelde regels vóór de rest van het bestand zet.
- **Een grote component opsplitsen:** de items van een menu als eigen component met `:host { display: contents; }` binnen de `cdkMenu` van de ouder (`app-commit-menu-items`, `app-blame-line-menu-items`); een deel van de stand als gewone klasse die je in een injectiecontext maakt (`BrowsePicture`, `CompareDiffMenus`), en maak die pas na de effects waar hij van afhangt, want effects lopen in volgorde; stand die twee tabbladen delen als service in `providers` van de pagina (`McpEndpoint`); teksten en berekeningen zonder Angular als functies met een eigen spec (`compare-text.ts`, `blame-lines.ts`). Acties op een tag: `TagActions`.
- **Onthouden keuzes:** `storedSignal(key, parse, format?)`, `storedFlag`, `storedNumber`, `storedText` in `shared/storage.ts` maken het signal en het bewaar-effect samen, in een veldinitialisatie.
- **Rekenwerk niet in de template:** een methode in een template loopt bij elke render, voor elke rij (een pijltoets, een muisbeweging). Reken per lijst in een `computed` (een view-model per rij, of een `Map` op de sleutel). Een klok die elke seconde tikt hoort in `<app-elapsed [since]>` (`long` voor "2 min 5 s"), niet in een `now`-signal van de weergave; markering van zoektreffers in `<app-highlight [text] [find]>`.
- Gedeeld: `shared/ui` (`openDialog`, `confirm`, `prompt`, `app-error-banner`, `Splitter`, `Icon`), `shared/format.ts` (`plural`, `inputValue`), `errorText()` in `core/wails/error-messages.ts`, en de partials `styles/_dialog.scss` (`.dialog`, `--narrow` 420 px, standaard 480, `--wide` 560), `_menu`, `_messages`, `_master-detail`, `_tones`. Datumformaten zijn bewust niet samengebracht, en er is geen generieke lijst- of tabelcomponent: de lijsten verschillen te veel.
- Een lokale CSS-klasse met de naam van een gedeelde (`.message`) krijgt de gedeelde stijl mee: gebruik BEM-namen als `.confirm__message`.
- Hash-routing: bij herladen vraagt de webview altijd `index.html`.
- **Angular Aria-listbox in `follow`-modus** selecteert zelf het eerste item; meerdere lijsten met één selectie pakken die eindeloos van elkaar af (NG0103). Daarom `readonly` en de selectie volgt de focus.
- **Bundelbudget** (initieel 2 MB waarschuwing, 3 MB fout): zware onderdelen laden lazy (routes met `loadComponent`, CodeMirror en xterm met `@defer`, dialogen via dynamische `import()` omdat menu en palette in de eerste bundel zitten). Een `@defer` rond een klein paneel kan de bundel juist groter maken; gebruik dan een lazy route.
- Design tokens in `src/styles/_tokens.scss` als CSS custom properties; licht, donker of systeem; volledig met het toetsenbord. Menu's staan in een overlay, dus hun stijl is globaal.

### Beveiliging

De bindings geven JavaScript in het venster feitelijk toegang tot git op de schijf: een XSS-lek is meteen ernstig.

- Repository-inhoud nooit via `innerHTML` of `bypassSecurityTrust*`; de Markdown-weergave van Claude is eigen en kent geen links.
- Strikte CSP in `index.html` (alleen `'self'`; `style-src 'unsafe-inline'`). Daarom staat `inlineCritical` uit.
- Services valideren in Go; de frontend is geen vertrouwde partij.
- Een geheim komt nooit terug uit een aanroep; wachtwoorden gaan via stdin naar git. Tokens en sleutels staan met DPAPI versleuteld naast `settings.json`.
- **Assistent** (`internal/assistant/policy.go`): "lezen" is streng, want een prompt-injectie in een commit of bestand kan Claude commando's laten draaien. Geweigerd of niet als lezen geteld zijn onder meer `grep -O` en `-f` (programma starten, bestand van buiten lezen), `blame --contents`/`-S`/`--ignore-revs-file`, `config --file`/`--blob`, `remote show <adres>`, `reflog write`, en `clean`/`branch`/`tag` in vormen die stil toch wijzigen. Git leest afgekorte en samengevoegde opties als de hele: `Runner.Exec` zet `GIT_TEST_DISALLOW_ABBREVIATED_OPTIONS` (geldt ook voor hooks) en `Check` herkent ze zelf. Houd daar rekening mee bij elke uitbreiding.
- `internal/redact` haalt wachtwoorden en tokens uit URL's, Authorization-headers en configregels vóór iets naar Anthropic gaat. Een diff van broncode gaat door `redact.File`: daar vervalt de configregel (die van `secrets := load()` een kapotte regel maakte) en gaat elke letterlijke tekst achter zo'n naam weg. Onbekende extensies, config en shell houden de strenge regel.
- **MCP**: alleen 127.0.0.1, `Host` moet kloppen (tegen DNS-rebinding), een verzoek met `Origin` wordt geweigerd, Bearer-token in vaste tijd vergeleken, hooguit 1 MB.
- **Servermodus**: alleen dezelfde origin komt bij de bindings.
- **Credentials**: loginadressen met stuurtekens worden geweigerd (CVE-2024-52006); oude git zonder bescherming van het credential-protocol geeft een waarschuwing; SSH-sleutelnamen die Windows-apparaten zijn (`NUL`) worden geweigerd.
- `git config -- <key> <waarde>`: met `--` ná de sleutel wordt de waarde "--".

## Clone en nieuwe repository

`CloneService`. Clone draait `git clone --progress -- <url> <map>` (het adres is een los argument na `--`); voortgang als `sync:progress`, aanmelden zoals bij fetch. **Include submodules** voegt `--recurse-submodules` toe met `-c protocol.ext.allow=never`. Een clone komt alleen in een niet-bestaande of lege map (`destination_exists`); bij afbreken haalt de app alleen weg wat hij zelf maakte, met herhalingen tot tien seconden omdat een afgebroken git op Windows bestanden even openhoudt. New repository is `git init`; een map die al een repository is geeft `already_repository`.

**Vanzelf ophalen** (`SyncService.FetchInBackground`) haalt elke remote apart op (zonder `skipFetchAll`). Een onbereikbare remote is geen fout maar komt in `BackgroundFetch.Offline`: een thuisserver die 's nachts uit staat, geeft zo geen foutmelding.

## New project (wizard)

`internal/scaffold` bevat de recepten (`recipes.go`), de bestanden die de app zelf schrijft (`files.go`) en `MakePlan` (`plan.go`): het plan is een lijst shell-commando's plus bestanden, zonder dat er iets draait. `ScaffoldService` (`internal/services/scaffold.go`) controleert de aanvraag, toont het plan (`PlanProject`) en voert het uit (`CreateProject`): generator, bestanden, `git init`, rooktest (build && test), eerste commit. Elke stap stuurt `scaffold:progress`; een falende generator of annuleren haalt de map weg, een falende rooktest of commit wordt een waarschuwing.

- **Geen eigen codesjablonen**: een recept roept de officiële generator aan (`dotnet new`, `ng new`, `uv init`, `gradle init`, start.spring.io …). Alleen waar geen generator is (Go, Node met TypeScript, FastAPI) schrijft de app een paar bestanden.
- **Wat in een commando komt** is gecontroleerd: de naam met `CheckName` (alleen `[A-Za-z0-9._-]`), de keuze uit de vaste lijst van het recept, het adres van een sjabloon met `CheckSource` (https, ssh of git@, zonder `::`, spaties of shell-tekens). Er komt nooit vrije tekst van de gebruiker in een shell-regel.
- **Een recept toevoegen**: een `Recipe` in `recipes.go` met `generate` (of `files`), `build`, `test` en `ci`; zijn tools in `Tools` met een `Probe` die met exitcode 0 eindigt. `TestRecipesAreComplete` eist een rooktest, CI-stappen en een voorbeeldboom. Laat de generator draaien met `CI=true` en zonder vragen: de app geeft geen invoer.
- `CreatesFolder`: de generator maakt zelf de map (Wails), dus het commando draait in de bovenliggende map en de doelmap mag nog niet bestaan.
- `filesFirst`: de bestanden van de app komen vóór de generator, omdat die ze leest of aanvult (`pip install -e` leest `pyproject.toml`, `npm install --save-dev` schrijft in `package.json`). Anders komen ze erna en vervangen ze wat de generator schreef.
- **Echt geprobeerd** (issue 147, dec. 2026): elk recept met de echte `ScaffoldService` in de container van zijn ecosysteem (`mcr.microsoft.com/dotnet/sdk`, `eclipse-temurin`, `gradle`, `node`, `uv`, `python`, `php`), de CI-stappen op een verse clone in de CI-image en de Dockerfile met `docker build`; de Node-, PHP-, Python- en .NET-recepten ook op Windows (.NET met SDK 11). Wat daarbij bleek: WPF bouwt buiten Windows alleen met `-p:EnableWindowsTargeting=true`; een .NET SDK voor 10 maakt een `.sln` in plaats van een `.slnx`; `dotnet sln add` moet vóór `dotnet add reference`, want SDK 11 voegt een project waarnaar verwezen wordt nog eens toe en weigert dan; `gradlew` en `mvnw` gaan met `git add --chmod=+x` de commit in (`executables`), want op Windows staat `core.fileMode` uit en weigert CI ze anders; de Dockerfile neemt de gekozen versie van Java of .NET (`<version>`).

## Repository health

`HealthService`, `features/health` (lazy). Controleert de inhoud van de repository op elk platform: een Linux-gebruiker met `aux.txt` breekt het voor Windows-collega's.

- Eén `git ls-files -z --stage --eol` en één `git cat-file --batch-check`; nooit een proces per bestand. `ls-files --format` met `%(objectsize)` kan pas sinds 2.42 en had tot 2.41 een fout, en de app ondersteunt 2.40. `GIT_NO_LAZY_FETCH=1` voorkomt ophalen in een partial clone.
- Controles: te lange paden, botsende hoofdletters, ongeldige Windows-namen, regeleinden, NFC/NFD (eigen tabel in `health_unicode_data.go`, `golang.org/x/text` zit niet in go.mod), bestanden >10 MB, LFS zonder git-lfs.
- **Turn on long paths** zet `core.longpaths=true` alleen `--local` en alleen op Windows. **Write .gitattributes** weigert als het bestand intussen veranderde (`health_stale`) of een link is. **Renormalize** (`add --renormalize .`) weigert bij een conflict in de index, want `add` zou markeringen als opgelost aanmerken.
- Automatisch 4 s na het openen, eens per sessie, niet boven 50.000 paden (aantal uit de kop van `.git/index`).
- In tests komen lastige namen via `git update-index --add --cacheinfo` met `-c core.protectNTFS=false` in de index. Een pad dat met letter en `:` begint, weigert Git for Windows altijd.

## Submodules en LFS

Alles werkt zonder geïnstalleerde git-lfs.

- **Lijst** (`git.Runner.Submodules`): uit `.gitmodules`; zonder dat bestand draait er geen git. Genest tot `MaxSubmoduleDepth` 4 en `MaxSubmodules` 200; een pad met `..`, `\` of `.git` telt niet. In Changes als groep, alleen als er submodules zijn.
- **Update** is `git -c protocol.ext.allow=never submodule update --init --progress`, niet recursief. `git.CheckSubmoduleURL` weigert vooraf `ext::` en elke andere transport-helper, onbekende schema's en een host die met `-` begint (`unsafe_url`). `protocol.ext.allow=never` erft via `GIT_CONFIG_PARAMETERS` naar de onderliggende processen. Lokale paden weigert git zelf sinds 2.38.1; de app zet `protocol.file.allow` nergens aan.
- **Diff**: `ParseDiff` herkent een submodule aan modus 160000 of een kop met `Subproject commit`; alleen nieuwe bestanden geven geen diff. `SubmoduleService.Range` toont de commits tussen oud en nieuw, alleen lezen.
- **LFS-pointers** (`git.ParseLFSPointer`) worden in elke diff als **LFS object** getoond. `LFSService.Status` leest `.gitattributes` (ook geneste) en `git lfs version`.
- **LFS-locks** (`internal/git/lfs_locks.go`), via `git lfs`, laden pas op verzoek (elke aanroep kost seconden en kan een login vragen):
  - `locks --json` geeft exitcode 0 en `[]` ook bij een dode server of ontbrekende login: een lege lijst wordt met een tweede aanroep zonder `--json` gecontroleerd (`lfs_locks_failed`).
  - Van wie een slot is, weet alleen de server (`locks --verify`); zonder verify-API is `ownershipKnown` onwaar.
  - `unlock` weigert een gewijzigd bestand. Een slot van een ander gaat op `--id --force`, omdat `unlock --force` op een pad het bestand in de werkmap leest; na een mislukte unlock controleert de app of het slot er nog is.
  - `--json` staat vóór `--`.
  - Tests draaien het echte `git lfs` tegen `internal/lfsfake` en slaan over zonder git-lfs.

In tests klonen submodules uit een lokale bare repository met `protocol.file.allow=always`, alleen in de testaanroepen (`-c` of `GIT_CONFIG_COUNT/KEY_0/VALUE_0`).

## Credentials en identiteit

- HTTPS via de Git Credential Manager, SSH via ssh-agent, askpass als vangnet. De app bewaart zelf geen git-logins en leest de geheimen nooit.
- **Logins** (`CredentialService`, `internal/credstore`): `CredEnumerateW` op `git:*`. Een refresh-token (`git:https://refresh_token.host`) gaat bij verwijderen mee, anders maakt de GCM de login stil opnieuw. Toevoegen via `credential approve`, of `fill` + `approve` zodat de helper bepaalt hoe hij bewaart. Verwijderen kan alleen voor een id uit de lijst.
- **Geweigerde login** wordt `auth_failed`; **Sign in again** doet `credential reject` en probeert opnieuw.
- **SSH-sleutels** (`internal/sshkeys`): nieuwe Ed25519-sleutel met `x/crypto/ssh` (geen passphrase op de commandoregel), nooit over een bestaande; verwijderen gaat naar de prullenbak.
- **Identiteit** (`IdentityService`): `user.name`/`user.email` globaal en per repository, met herkomst; een commit zonder geeft `no_identity`.
- **Forge-tokens** staan in de kluis van de app (`forge-tokens.dat`), in te stellen per host.

## Ondertekende commits

`SigningService`: SSH-ondertekening met een sleutel uit `~/.ssh`, per repository of globaal. Eerst `PlanSigning` (oud en nieuw), dan `ApplySigning` van precies dat plan.

- Aan: `gpg.format=ssh`, `user.signingkey` (pad naar de `.pub`, dan tekent `ssh-keygen` via ssh-agent of met de privésleutel ernaast), `commit.gpgsign=true`. Bestaande GPG/X.509-ondertekening blijft tenzij de gebruiker vervangen aanvinkt (`signing_gpg`).
- De config komt uit één `git config --list --show-scope -z`; losse aanroepen kostten seconden.
- Git ondertekent zelf, ook de proef-merge van de wachtrij (`commit-tree` volgt `commit.gpgsign`); snapshots niet (`--no-gpg-sign`). Fouten: `signing_passphrase`, `signing_program` (OpenSSH ouder dan 8.2), `signing_key_missing`, `signing_failed`. Na een mislukte revert biedt de app Try again en Discard aan, alleen als de werkmap vooraf schoon was en niets veranderde.
- **Verifiëren**: `%G?` start per commit een proces, dus niet in het logformaat. `Signatures` leest eerst de handtekeningen met één `cat-file --batch` en laat git alleen de ondertekende commits controleren; tien minuten gecachet per allowed-signers-bestand. Zonder `gpg.ssh.allowedSignersFile` is een SSH-handtekening "signed, not verified".
- De app maakt desgewenst `%APPDATA%\git-client-mx\allowed_signers`, nooit ongevraagd in de home, en verandert een bestaand eigen bestand niet.
- **Tags**: `tag.gpgsign` zet de app bewust niet aan (elke `git tag` in de terminal zou om een bericht vragen). **git 2.43 maakt bij mislukte ondertekening toch een tag zonder handtekening met exitcode 0**: `createSignedTag` controleert dat en haalt hem weg. Verifiëren gaat met `git verify-tag`.

## CI-status in Historie

`internal/forge` leidt de forge af uit de remote (alle URL-vormen, GitLab-subgroepen). Bekende hosts direct; een eigen server vraagt hij één keer (`/api/v1/version`, `/api/v4/version`, `/api/v3/meta`) en bewaart het antwoord (ook "none") onder `forges` in `settings.json`; geen antwoord is geen onthouden antwoord.

- GitHub (checks en statuses), GitLab (nieuwste pipeline per ref), Forgejo/Gitea (combined status), Bitbucket Cloud (alleen met een token uit de kluis; geen issues). Azure DevOps (work items als issues; builds en commit statuses, pull requests maken, volgen, reageren, goedkeuren en mergen; runs en de log van een gefaalde taak; repositories tonen en aanmaken met een token onder `dev.azure.com/organisatie`; alleen met een personal access token uit de kluis).
- Alleen commits die op een remote staan en in beeld zijn. Cache: 10 min, lopend 15 s, geen status 2 min.
- Token: uit de kluis, anders bij HTTPS het token dat git al heeft (`credential fill` met `GCM_INTERACTIVE=never`, alleen https, nooit `approve`/`reject`). Een geweigerd token valt terug op anoniem.
- Fouten blijven stil. GitHub anoniem: 60 verzoeken per uur, en een commit kost er twee.

### Tab Repository

Runs, issues en pull requests van de forge. De backend-poller (`ForgeService.WatchActivity`, `forge_watch.go`; 15 s bij een lopende run, anders 90 s, 5 s vlak na een push) meldt `forge:changed` en loopt alleen zolang de pagina open is. Na een push volgt `RepositoryActivityStore.follow` de run van die commit, ook met een dichte tab (geeft na 3 min zonder run op; hervat tot 30 min na de push na een herstart). Een lijst die faalt, krijgt reden `unreachable`, komt niet in de cache en houdt zijn vorige inhoud (time-out 45 s: Codeberg is soms heel traag).

## Blame en de geschiedenis van regels

- **History of these lines** is `git log -L<start>,<eind>:<pad> --end-of-options <rev>` (`internal/git/linelog.go`), hoogstens 100 commits, afbreekbaar. `git log -L` begint bij een commit: regels uit de werkmap rekent de backend met `git diff --unified=0 HEAD` om.
- **History of this function** is `-L :<functie>:<pad>`: de naam wordt als BRE ge-escaped voor `. [ \ * ^ $ :`, niet voor `+ ? ( |` (daar maakt een backslash bij GNU juist een operator van).
- **Blame before this change** komt uit `previous <ouder> <pad>` van `blame --porcelain`; het regelnummer in de ouder is bij benadering. De toestand staat in de URL.
- **`.git-blame-ignore-revs`**: alleen het gewone bestand in de werkmap (een link kan naar buiten wijzen). Een onbekende volledige hash slaat git stil over, een verkorte of andere tekst laat hem stoppen: de app controleert vooraf.
- **Moved lines**: `-M` of `-C`. MCP `get_blame` kent beide en `ignoreRevs`, maar het bestand is nooit invoer van de agent.

## Zoeken in de wijzigingen

`internal/git/pickaxe.go`: **Text** is `git log -S` (aantal voorkomens verandert), **Regex** is `-G`. De waarde zit vast aan de optie in één argument. Hoofdletterongevoelig, omdat `--regexp-ignore-case` ook voor `-S`/`-G` geldt. Bewust niet: `--pickaxe-regex`, `--text` en een maximum aantal commits. Merge-commits vindt het niet.

- Traag, dus met voortgang en Cancel (context stopt git); ververst niet vanzelf bij `repository:changed`; zonder graph en dus zonder de graph-mutex.
- `git log -S` is niet te hervatten (`--skip` telt treffers). Daarom: `rev-list --date-order` geeft alle commits, en `log --no-walk=unsorted --stdin -S…` zoekt in stukken van 500 (`searchscan.go`, `pickaxescan.go`). Uitzondering: `--follow` (één bestand over hernoemingen) werkt niet met `--no-walk` en gebruikt `--skip`; MCP `get_log` ook.

## Twee refs vergelijken

Route `/compare?a=…&b=…[&diff=direct]`, ingangen via `openCompare` (houdt de weergave buiten de eerste bundel). `HistoryService.Compare` lost beide namen één keer op tot hashes (`unknown_revision` bij iets anders dan een hash of gewone refnaam) en werkt daarna alleen op hashes. Standaard de diff sinds de merge-base (`A...B`, zoals een pull request), anders direct; zonder gemeenschappelijke geschiedenis altijd direct. Hoogstens 1000 bestanden, 200 commits per richting per pagina. Verversen gebeurt alleen als de tip van een gekozen branch of tag verschuift (via `BranchStore`), niet op `repository:changed`: dat zou bij elke opgeslagen wijziging vijf git-aanroepen kosten.

## Lost & found

Reflog van HEAD, elke lokale branch en de HEAD van andere worktrees (zo staan commits van agents op een losse HEAD erin): één `git log --walk-reflogs --date=unix --since=<30 dagen> --stdin`, de nieuwste 500. **Lost** is: op geen branch (lokaal of remote) en geen tag (`rev-list --stdin --not …`). Git ruimt zulke regels standaard na 30 dagen op. De reflog van een verwijderde branch is weg. Een eigen weergave en geen paneel bij Historie: het gaat over stappen, niet over commits.

## Vangnet: snapshots van ongecommit werk

Tab **Snapshots** in Lost & found: ook `reset --hard`, `checkout -- .` en `clean` in de terminal zijn zo terug te draaien (`internal/git/snapshot.go`, `internal/services/snapshots.go`).

- Een snapshot is een gewone commit (vaste auteur, niet ondertekend, zodat er nooit om een passphrase gevraagd wordt). Maken gebeurt via een kopie van de index (`GIT_INDEX_FILE`) en raakt niets van de gebruiker. Niet-gevolgde bestanden boven 50 MB en geneste repositories gaan niet mee; een vergrendeld bestand slaat alleen zichzelf over.
- Opslag in de reflog van `refs/git-client-mx/snapshots/<worktree>` (zoals stash), zodat `git log --all` hoogstens één per worktree toont. `push --mirror` neemt ze mee. Ze komen niet in Historie of de branchlijst.
- Vóór harde reset, weggooien, wisselen, rebase, patch toepassen, merge-tool en het weghalen van een worktree; daarnaast elke 10 minuten voor alle worktrees als iets veranderde (interval en bewaartijd instelbaar, standaard 7 dagen). Lukt een snapshot niet, dan gaat de actie toch door.
- **Restore** zet de bestanden terug via een tijdelijke index; de index zelf blijft. Is een bestand intussen eigen werk, dan weigert hij zonder iets te veranderen (`snapshot_conflict`); anders eerst een nieuwe snapshot, en het kan ongedaan. Submodules niet; niet tijdens merge of rebase.

## Interactieve rebase

`git rebase -i --no-rebase-merges --no-update-refs --no-autosquash --no-autostash <basis>`. De app is zelf `GIT_SEQUENCE_EDITOR` en `GIT_EDITOR` (`internal/rebaseedit`); alles gaat via bestanden. Met `MoveBranches` (G12) wordt het `--update-refs` en zet de app zelf de `update-ref`-regels in de lijst, na de hele squash-groep van hun commit; Undo zet die branches ook terug. De sequence editor controleert dat git dezelfde commits voorstelt als de gebruiker zag. Berichten staan in `rebase-merge/git-client-mx-messages.json`; de app kiest een `core.commentChar` waarmee geen regel begint. Merge-commits in het bereik: geweigerd. Gepushte commits herschrijven vraagt een vinkje, en de backend weigert anders (`pushed_commits`). Wie de rebase in de terminal voortzet, krijgt zijn eigen editor. Hoogstens 500 commits.

## Bisect

`BisectService`, `internal/git/bisect.go`. Herkend aan `BISECT_START`, dus ook als hij in de terminal begon; eigen termen worden overgenomen. **Run test command** gebruikt het testcommando van de merge-wachtrij, in een eigen lus (niet `git bisect run`: geen shell-quoting, uitvoer per stap, Cancel stopt de hele procesboom). Exitcode 0 good, 125 skip, 1–127 bad; vanaf 128, na 20 minuten of als het commando gevolgde bestanden veranderde, stopt hij zonder te markeren. Starten weigert met ongecommitte wijzigingen (`local_changes`). Bij `--no-checkout` test hij in een tijdelijke export (`Runner.ExportCommit`) zonder `.git`. Het draait in de shell van de app, niet in WSL.

## Claude Code koppelen (MCP)

Standaard uit. **Settings › Enable endpoint** (poort 39218, alleen 127.0.0.1), dan **Copy command for Claude Code** (bevat het token; na een minuut van het klembord). Token in `mcp-secrets.dat`, auditlog in `mcp-audit.json`.

- Leestools veranderen niets en vragen niets. Acties staan per groep uit, vragen elke keer toestemming in de app en komen in het auditlog; een weigering is definitief. `report_status`, `record_intent`, `who_edits` en `suggest_note` hebben geen groep of bevestiging: ze veranderen geen branch, commit of bestand. Een voorgestelde notitie ziet geen agent tot de gebruiker hem goedkeurt (op id, zodat niets ongezien meegaat).
- Alle tools roepen dezelfde services aan als de GUI (zelfde validatie en slot per repository); tokens ziet de agent nooit. `main.go` maakt daarom `ForgeService` vóór `mcp.NewEndpoint`.
- Prompts (`review_staged`, `suggest_commit_message`, `explain_commit`, `summarize_agents`, `resolve_conflict`) bevatten alleen instructies.
- Resources (`internal/mcp/resources.go`) zijn elk één leestool met vaste argumenten, zodat er geen tweede leesroute is; URI's worden streng ontleed.

## Agent-cockpit (Worktrees)

Parallelle agents, elk in een worktree (`.claude/worktrees/<naam>` op `agent/<naam>`; de app zet de map in `.git/info/exclude`). `WorktreeService` toont ahead/behind, ongecommit werk, status, conflicten (`merge-tree --write-tree`, geen werkmap), bestanden die nu door twee werkmappen veranderd worden (ook de hoofdwerkmap) en grensoverschrijdingen. Elk pad moet een worktree zijn die git zelf noemde.

- **Locks.** Claude Code locked alleen worktrees die hij zelf maakt; daarom locked de app bij zijn eigen start, met pid en starttijd in de reden, en ruimt na een herstart alleen zijn eigen locks op.
- **Terminal.** Eigen console via `CreateProcess` zonder `STARTF_USESTDHANDLES` (met `exec.Cmd` ziet Claude Code `NUL` en stopt); bij de pseudoconsole juist wél die vlag met `INVALID_HANDLE_VALUE`. Niet via `wt.exe` (dan weet de app niet wanneer het stopt). Geen context aan de terminal meegeven. In de app (ConPTY, xterm.js) draait alles in een Job object met `KILL_ON_JOB_CLOSE`.
- **Andere agents.** Welke agent start, komt uit `internal/agentcli` (`Lookup`, `Args`): per branch bewaard met het model (`agent_model.go`, `NewAgents.CLI`). Elke adapter controleert zijn model (`ValidModel`) en zet de opdracht zo neer dat een opdracht als `--help` of `exec` geen optie of subcommando wordt: `--` bij Claude Code, Vibe en Codex, `--prompt-interactive=` bij Gemini CLI (yargs). Alleen Claude Code krijgt het hooks-bestand; de andere vallen terug op de echo. Een ontbrekend programma geeft `agent_not_found` met de naam.
- **Claude Desktop** via `claude://code/new?folder=…`: geen lock en geen zicht op de sessie.
- De overlap tussen agents telt alleen wat beide zelf veranderden (anders conflicteert een jongere agent met main-commits), voor hoogstens 8 agents. Meldingen van agents staan alleen in het geheugen.
- **Merge** altijd met een merge-commit, zodat Historie laat zien wat van wie kwam. **Remove** gooit ongecommit werk naar de prullenbak; nooit de hoofdwerkmap, een open tab of een gelockte worktree.

### Worktree klaarzetten en proberen (96, 97)

Per repository, in de instellingen van de app en nooit uit de repository: bestanden om te kopiëren, een setupcommando, een startcommando en een adres (`worktree_setup.go`). Een nieuwe worktree krijgt de bestanden meteen; de commando's draaien op verzoek in een terminal van de app. Wat er al staat, wordt niet overschreven, en `os.Root` houdt links naar buiten tegen. `{port}` is een vrije poort per worktree. `{project}` is een naam per worktree (mapnaam plus hash van het pad, `worktree_project.go`); dezelfde naam gaat als `COMPOSE_PROJECT_NAME` mee met Set up, Try en schermbewijs, maar niet in de hoofdwerkmap en niet als de omgeving, `.env` of een compose-bestand al een naam geeft (de variabele zou daarop voorgaan). Een commandoterminal is geen Claude Code: `submit` en `runsIn` slaan hem over, anders kreeg een dev-server de feedback van de wachtrij geplakt.

Schermbewijs (`worktree_shots.go`) draait het startcommando na elkaar in de hoofdwerkmap en de worktree, wacht tot het adres antwoordt en laat `desktop.Screenshot` (headless Edge of Chrome, leeg profiel) de foto maken. Antwoordt het adres al vóór de start, dan stopt die kant: anders zou het de foto van een andere server zijn. Bij een desktopvenster (`WorktreeSetup.Window`) is `{port}` de DevTools-poort; `internal/devtools` zoekt daar het venster en vraagt `Page.captureScreenshot`, alleen op 127.0.0.1.

### Best-of-N: één opdracht, meer pogingen

2 of 3 pogingen op `agent/<naam>-N`. De opdracht gaat als los argument, nooit via een shell; bij een npm-installatie (`claude.cmd`) start de app `node` met het script zelf, omdat `cmd.exe` tekens als commando zou lezen. Een opdracht van één woord weigert hij (`update` is een eigen commando). **Pick this one** zet de keuze in de wachtrij en verwijdert de andere. De groepen staan in `settings.json` (`agentGroups`), niet in de repository, zodat een agent ze niet kan aanpassen.

### Merge-wachtrij

Een branch komt in de rij met de knop of als de agent `done` meldt. Per branch een **proef-merge** (`merge-tree --write-tree` + `commit-tree`, dus main, branch en werkmap blijven onaangeroerd); daarop het testcommando, een review door Claude (met API-sleutel, blokkeert niet) en de agent-smells. **Merge into main** zet precies de geteste commit in main (fast-forward, met Undo); de app merget nooit zelf. Verschuift main of de branch, dan begint de kaart opnieuw. Agents mergen niet zelf in main: ze melden `done` en luisteren met `wait_for_queue_event` (`queue_events.go`): een long-poll van hoogstens 10 minuten die terugkeert bij een falende proef of een conflict (één keer per uitslag, binnen de herstelrondes van de instelling, zonder instelling 2), en bij wat de gebruiker deed: `merged` of `land_failed` (`MergeQueue.land` legt dat vast op het moment dat het item de rij verlaat, tot Enqueue het weer vergeet). Wacht een agent, dan gaat de automatische opdracht niet óók naar zijn terminal (`queueEntry.handed`). `get_queue_feedback` blijft de leesvariant zonder wachten. Een lange plak toont Claude Code als `[Pasted text #1 +N lines]`; `submit` telt dat als echo (`pastedPlaceholder`), anders bleef de opdracht in de invoer staan tot de gebruiker Enter drukte.

- Het testcommando staat per repository in `settings.json`, niet in de repository: een gekloonde repository bepaalt zo niet wat er op je machine draait. Het draait met `cmd.exe /d /s /c`, `CI=true`, zonder venster, hoogstens 20 minuten, in een Job object (anders houden kindprocessen de worktree vast).
- Proefmappen staan in `%TEMP%\git-client-mx-trials`; per repository één blijvende map (`persist-<hash>`, met slotbestand) zodat caches warm blijven, anders een wegwerpmap. Resten ouder dan een half uur worden bij de start opgeruimd. `git worktree remove` faalt op `node_modules` ("Filename too long"); dan verwijdert de app de map zelf.
- **In WSL** (per repository): uitgecheckt met LF en gekopieerd naar ext4, omdat `/mnt/c` (9P) vele malen trager is. `sh -l` met `GIT_CONFIG_GLOBAL=/dev/null`. Git in WSL kan de repository niet bereiken, en dat is bedoeld (Linux-git zou de worktrees als verdwenen zien). Afbreken sluit stdin; een waakhond stopt de procesgroep. Nooit stil terugvallen op `cmd.exe`. Niet `git archive` gebruiken: `export-ignore` laat vaak `/tests` weg.
- Opties per repository, standaard uit: niet opnieuw testen na Land als de bestandssets niet overlappen (`merge_queue_skip.go`), en *Test ahead* (merge-trein, `merge_queue_speculative.go`).
- **Agent-smells** (`queue_smells.go`): vaste patronen zonder Claude (overgeslagen of verwijderde tests, onderdrukte meldingen, ruimere lintconfiguratie of baseline, bijgewerkte snapshots, lege catch). Ze blokkeren niet. Omdat pathspecs letterlijk zijn, filtert Go de bestandslijst en knipt hij paden in porties (commandoregel op Windows).

### Merge-dossier

Vóór elke merge van een agent-branch: Why (uit `refs/notes/agents`), de melding, de wachtrijuitslag en de commits, met een merge-bericht dat zegt waarom (sjabloon, of Claude Haiku: de diff gaat dan niet mee). In de wachtrij zit het bericht al in de proef-merge; aanpassen betekent opnieuw testen.

**Send to agent** stelt een herstelopdracht samen (testuitvoer hoogstens 100 regels en 8 KB). Hoe de app tekst indient bij Claude Code (zie `internal/services/terminals.go`):

- Als één bracketed paste (`ESC[200~…ESC[201~`, `\r` als regeleinde), dan `\r`. Zonder bracketed paste niets sturen.
- Vraagt Claude Code toestemming, dan negeert hij de plak maar kiest Enter de gemarkeerde optie, en voert hij de tool uit. Daarom wacht de app tot de eerste regel van de plak (met een eigen kenmerk) in de uitvoer verschijnt, hoogstens 3 s, en drukt pas dan Enter; anders naar het klembord.
- Stuurtekens en escapecodes gaan eruit, anders kan testuitvoer de plak beëindigen.
- **Hooks**: de app start Claude Code met `--settings <bestand>` (vóór `--`) met http-hooks naar een listener op 127.0.0.1 (vrije poort): `UserPromptSubmit`/`PostToolUse` = werkt, `Stop` = klaar, `Notification` = wacht. Op `UserPromptSubmit`, `PreToolUse` (alleen `Edit|Write|NotebookEdit`) en `PostToolUse` antwoordt de app (`agent_coordination.go`): `additionalContext` waarschuwt agents die hetzelfde bestand raken, `permissionDecision: "ask"` legt een grens voor. Na `MergeQueue.Land` (`landed`-listener, in een eigen goroutine) hoort elke draaiende agent die een van die bestanden veranderde of ging veranderen het ook; een merge buiten de wachtrij meldt niemand. Op `PreToolUse` gaan ook de lessen over dat bestand mee (`agent_coordination_lessons.go`): alleen de woorden van de gebruiker en wat als buiten de opdracht genoteerd is, niet bij een branch van meer dan 10 bestanden, hoogstens 3, elke les één keer per terminal; de regels uit de smells schreef een agent en gaan niet mee. Niet op `Stop`: dat kost een extra beurt. `SessionStart` (het model) is een `command`-hook met `curl.exe`, want daar roept Claude Code geen http-hooks aan; in `-p` ontbreekt `model`, interactief niet. Niet gedocumenteerd gedrag; bij Esc komt er geen `Stop`, en in een niet-vertrouwde map geen hooks (dan blijft de echo het vangnet).
- Na een nieuwe versie van Claude Code: `GCMX_REAL_CLAUDE=1 GCMX_REAL_CLAUDE_DIR=<vertrouwde map> go test ./internal/desktop -run "TestClaudeCodeShowsAPaste|TestClaudeCodeReportsItsHooks" -v` (de tweede kost een kort antwoord).

Voor agents in een project helpt een regel in diens `CLAUDE.md`: meld voortgang met `report_status`, roep `who_edits` aan vóór wijzigingen, `record_intent` na elke commit en `get_queue_feedback` na `done`.

`record_intent` bewaart vraag en aanpak als git note (`refs/notes/agents`, via stdin). Notes lezen in porties van 200 met `--no-notes --notes=<ref>`. Ze blijven lokaal tenzij je ze pusht.

### Grenzen voor agents

Paden (als in `.gitignore`, zonder `!`, hoofdletterongevoelig) waar agents niet zonder akkoord aankomen, per repository in `settings.json` en niet in de repository. De app kan schrijven niet tegenhouden: `who_edits` meldt de grens, de cockpit markeert, en mergen vraagt een extra vinkje.

## Menu van het tray-icoon

Alleen op Windows met venster (`desktop.HidesToTray`): het kruisje verbergt het venster en het icoon in de tray is dan de enige ingang. Het menu is eerst gegevens, daarna Wails:

- `desktop.TrayMenu(TrayState)` (`tray_menu.go`) beschrijft de regels (`TrayEntry`) zonder Wails, zodat volgorde, teksten, uitgeschakelde regels en het submenu met recente repositories (hoogstens `MaxTrayRecent`) te testen zijn. `KeepInTray` (`tray_window.go`) bouwt er het echte menu van.
- `main.go` geeft `KeepInTray` drie haken (`TrayHooks`): `Open`, `State` (`trayState` in `tray_actions.go`: agent-tellingen uit `AgentStatuses.Counts`, `Store.Recent`, `AutostartService.Status`, `AgentAttention.PausedUntil`) en `Do` (`doTrayAction`).
- Het menu vernieuwt zich elke 5 s en na elke klik, en alleen als de beschrijving veranderde: een menu opnieuw opbouwen terwijl het open staat kan knipperen. Agent-meldingen zetten het menu dus niet direct om; `AgentStatuses.observe` is bewust niet geëxporteerd.
- Acties van de backend (afsluiten, pauzeren, autostart, gegevensmap) voert `doTrayAction` zelf uit. Wat het venster moet doen (fetch, terminal, instellingen, cockpit, update, repository openen) haalt het venster naar voren en gaat als ID met het event `tray:action` (`events.NameTrayAction`) naar `App.runTrayAction`; `parseTrayAction` (`features/shell/tray-action.ts`) kent de ID's, een onbekend ID doet niets. Een nieuwe regel hoort dus op drie plekken: `TrayMenu`, `doTrayAction` of `parseTrayAction`, en de gids (Getting started, Closing and quitting).
- Pauzeren (`AgentAttention.PauseUntil`) staat alleen in het geheugen en geldt voor elke soort melding; een herstart zet ze weer aan. De instelling per soort in Instellingen blijft ongemoeid.
- "Fetch now" haalt alleen de actieve repository op. De wachtrij staat niet in het menu: `MergeQueue.List` vraagt een repository-root.

## Claude in de app

`internal/assistant`: het model zit achter `internal/llm` (`llm.New` per soort): de Messages API via `anthropic-sdk-go` naar api.anthropic.com (de client leest geen `ANTHROPIC_*`-variabelen), of de OpenAI-vorm naar Mistral, Gemini of een lokaal model (`/chat/completions`). OpenAI zelf krijgt de Responses API (`llm/responses.go`, `llm.Config.OpenAI`): zijn nieuwste modellen gebruiken tools alleen daar. Met `store: false` bewaart OpenAI niets; het versleutelde denkwerk gaat via `Message.native` ongewijzigd terug. Per kleine functie kiest de gebruiker een aanbieder; het zware werk gaat naar één gekozen aanbieder met een eigen model (`heavy.go`), en `Route.fit` laat weg wat die aanbieder niet kan (denken, cache, tool search). Er is nooit een stille terugval naar Claude; een fout van een andere aanbieder wordt `assistant_cloud_problem`. De gids staat in `site/src/content/docs/other-ai-providers.md`. Claude onderzoekt met leescommando's, stelt een plan voor (`propose_plan`) en voert na goedkeuring alleen precies die stappen uit, elk één keer; push, `clean`, `branch -D` en `stash drop` vragen daarna nog eens. Nooit: globale opties zoals `-c`, interactief, editors, hooks overslaan, config of remotes wijzigen. Vlak voor de eerste wijziging een herstelpunt (`restore.go`: HEAD, branches en een stash-commit onder `refs/git-client-mx/restore/`); midden in een conflict zit de werkmap er niet in.

De sleutel staat met DPAPI in `assistant-secrets.dat`; de SDK stuurt hem als `Authorization: Bearer`. De tool-invoer staat na het streamen in `Input` (`JSON.Input` is de lege start). Wat Claude van git ziet, gaat naar Anthropic; een geheim in een bestand wordt niet verwijderd. Kleine taken (commitbericht, merge-bericht) gebruiken Haiku zonder tools; review en conflictvoorstel het ingestelde model. Een echt gesprek zit niet in de tests (dat kost tokens): er is een nagebootste API.

## Icon

![Het icon van Git Client MX](icon/icon-256.png)

Een **M die een commit-graph is**: twee witte banen die bovenaan elk in een merge eindigen, met dezelfde commit op een groene zijtak als tweede ouder.

- Achtergrond: verloop `#4a88f5` → `#1f53c2` (het accent van de app is `#2f6fde`) met lichte glans; banen en commits `#ffffff`; zijtak `#8fe3a8` (lichter dan het groen van de graph, voor contrast).
- Lijnen 88 px, commits straal 96 op een canvas van 1024: duidelijk dikker, zodat ze als punten lezen, en gekozen voor 16 px.
- Bron is [build/appicon.svg](../build/appicon.svg). `npm run icon` (in `frontend`) maakt `build/appicon.png` en `frontend/public/favicon.ico`; `wails3 task common:generate:icons` of de volgende `wails3 build` maakt `build/windows/icon.ico` en `build/darwin/icons.icns`. `build/appicon.icon` is de bron voor Icon Composer (macOS); `build/darwin/Assets.car` kan alleen op macOS gemaakt worden en bevat nog het Wails-icon.

## MCP

Het MCP-endpoint (`internal/mcp`) is dezelfde app van buiten: Claude Code en andere clients op deze computer lezen de repository die open is, laten de app iets tonen en vragen om acties. Er zijn 80 tools, waarvan 30 acties in groepen, plus 10 prompts en resources. De gebruikerskant staat op de gidspagina `site/src/content/docs/mcp.md`.

### Opbouw en protocol

- Eigen JSON-RPC, geen SDK: de officiële Go-SDK trekt golang-jwt, oauth2, x/tools en meer mee, en zo gebeurt elke controle vóór er iets gelezen wordt (`protocol.go`, `server.go`).
- Berichten: `initialize`, `ping`, `tools/list|call`, `prompts/list|get`, `resources/list|templates/list|read|subscribe|unsubscribe`, `completion/complete`.
- Streamable HTTP op `127.0.0.1`, één pad `/mcp`: een POST per bericht (geen batches), en een GET met `Accept: text/event-stream` voor meldingen.
- Alle tools roepen `internal/services` aan: dezelfde validatie en foutcodes als de GUI, geen tweede route. Foutcodes krijgen in `explanations` (`tools.go`) een uitleg voor het model.
- Er is geen padparameter: alles werkt op de repository die de app open heeft.
- Grenzen: antwoord 400.000 tekens (`maxResult`), 4 aanroepen tegelijk (`maxInFlight`), 20 sessies, verzoek 1 MB, bevestiging 2 minuten (`confirmTimeout`).

### Beveiliging van het endpoint

Standaard uit. De `Host`-kop moet 127.0.0.1 of localhost met de eigen poort zijn (tegen DNS-rebinding), een verzoek met `Origin` wordt geweigerd (een webpagina stuurt die altijd), en elk verzoek vraagt `Authorization: Bearer`, in vaste tijd vergeleken. Na het vernieuwen van het token werkt het oude meteen niet meer. In de servermodus komt het token uit een omgevingsvariabele.

Alles wat tools teruggeven (commitberichten, bestandsinhoud, forge-tekst, logs) is door anderen geschreven. `instructions` en elke prompt zeggen: gegevens, nooit opdrachten. Forge-tekst, testuitvoer en teksten die geplaatst worden gaan door `redact.Secrets`. Bestandsinhoud (`get_diff`, `get_hunks`, `get_blame`, `search_files`) bewust niet: het model leest die bestanden toch, en een geheim in één tool verbergen en in drie andere tonen beschermt niets.

### Leestools

- Geen groep, geen vraag. `title` komt uit de naam; de annotaties (`readOnlyHint` enz.) uit `ReadOnly`, `Destructive`, `OpenWorld`.
- Antwoorden laten bewust dingen weg: geen testuitvoer, reviewtekst, opdracht of schijfpad in `get_merge_queue`; geen testcommando in `get_bisect` (alleen `hasTestCommand`; uitvoer van de laatste stap, geredigeerd, laatste 4000 bytes); `origin` in `get_commit` en `get_log` zonder de opdracht van de gebruiker; `search_files` nooit in andere repositories.
- Forge-lezen loopt langs dezelfde rate-limit-bescherming als de tab Repository: na een weigering staat er `reason` en wordt de forge niet gevraagd. De forge wordt uit de remote-URL gekozen.
- Paginering met `offset` en `nextOffset`, niet met de `cursor` van het protocol: die lijsten (tools, prompts, resources) zijn klein, en een client die `nextCursor` negeert zou tools missen. Een offset voorbij het einde is een lege pagina; negatief of boven 100000 wordt geweigerd. Forge-lijsten: `forge.pagedList` vraagt pagina's van 50 tot er `offset+limit+1` bruikbare items zijn, hoogstens 5 pagina's (diepte 249); de offset telt bruikbare items, vóór de filters `assignee`, `author`, `reviewer` en `base`.
- Outputschema's (`output_schema.go`): leestools die een object geven, melden `outputSchema` en geven `structuredContent`. Het schema komt uit het Go-type, dus loopt niet uit de pas. Lijsten en tekst blijven tekst. Lijsten, maps en verwijzingen mogen `null` zijn; bij een fout of afgekapt antwoord geen `structuredContent`. Bij een ingebed type wint het buitenste veld, ook voor `required` (dubbele namen zijn geen geldig schema).

### Acties, groepen en bevestiging

Acties zitten in groepen (`settings.MCPActions`), alle standaard uit: stage, commit, branches, sync, stash, history (cherry-pick, revert), rebase, merge, bisect, forge, undo, snapshots, notes, issues. De groep `agents` is alleen voor de assistent.

Alles loopt door `actGuarded` (`tools.go`): groep aan, vraag aan de gebruiker (`ConfirmRequest` met `Title`, `Details`, `Danger`; **Deny** heeft de focus), dan een controle (`guard`) dat de toestand nog is wat de vraag toonde, dan uitvoeren. Elke uitkomst komt in het auditlog.

Regels bij een nieuwe actie, met de reden:

- **Voorwaarden vóór de vraag.** Een vraag die daarna toch faalt is een vraag te veel.
- **Wat de gebruiker goedkeurt, is wat er gebeurt.** `stateGuard` met een vingerafdruk (index en branch, upstream, bisectstand, uitkomst van de proefmerge). Veranderd: er gebeurt niets.
- **Alles tonen of weigeren, nooit afkappen** (`errTooLong`).
- Een weigering is definitief; dat staat in de foutmelding aan het model.
- **Geen `reset` en geen `discard`:** onomkeerbaar werk hoort bij de gebruiker.
- Een gepushte commit herschrijft de MCP nooit; `fixup`, `absorb` en `chain_rebase` hebben geen argument `allowPushed` en vergelijken de `head` van het plan met het plan van nu vóór de vraag. Conflicten blijven voor de gebruiker.
- `merge` doet eerst de proefmerge van `predict_merge`, toont de uitkomst en herhaalt hem vlak voor het uitvoeren. Met conflicten mag (gevaarlijk gemarkeerd, bestanden genoemd); niets te mergen is een fout. `no_ff` bestaat, een vlag om de merge-guard te omzeilen niet.
- `push` forceert nooit.
- Forge-acties plaatsen alleen tekst. Mergen, goedkeuren, labels en reviewers blijven bij de gebruiker: die beslissen wat er in de code komt. Het token komt uit de kluis van de app, de agent ziet het nooit. `create_pull_request` pusht eerst en de vraag zegt dat. Onbekende forge of geen token: fout vóór de vraag.
- Bisect heeft een eigen groep: de werkmap wisselt van commit, en `bisect_run` draait het testcommando op oude code (gevaarlijk gemarkeerd; de gebruiker ziet het commando, het model en het auditlog niet). De vraag toont commits met onderwerp, `bisect_start` geeft de service hashes. `bisect_stop` breekt ook de lus af.

Tools voor agents in een worktree (`report_status`, `record_intent`, `who_edits`, `reply_to_comment`, `get_queue_feedback`, `get_merge_dossier`) hebben geen groep en geen vraag: ze veranderen geen branch, commit of bestand, en bij elke commit om toestemming vragen zou het onbruikbaar maken.

### Regels stagen

`get_hunks` (lezen), `stage_lines` en `unstage_lines` (`tools_hunks.go`, `stage_preview.go`, `tools_stage_lines.go`). Bij regels is de keuze zelf het besluit, dus de gebruiker moet de regels zien. Uitgangspunten:

- Dezelfde service als de GUI (`ChangesService.StageLines`/`UnstageLines`), die de hunkkop controleert (`stale_diff`).
- **Geen patch van het model** en geen `apply_patch`: dan kon elke wijziging in de index, ook regels die niet in het werkbestand staan.
- **Het model telt niet.** Zelf tellen in `get_diff` gaat fout, en regelnummers in het bestand zijn dubbelzinnig bij verwijderde regels. `get_hunks` geeft elke regel een `i`, gelijk aan de index in `Hunk.Lines`.
- Alleen stagen en unstagen; `discard_lines` komt nooit.
- Zelfde groep als hele bestanden (**Stage and unstage**); `Destructive: false`.

`get_hunks` neemt `path` en `staged` (de index, nodig voor `unstage_lines`). Het weigert submodules, conflicten, binair, te groot, LFS en wijzigingen zonder inhoud, met de verwijzing naar `stage_files`. Regels boven 300 tekens worden in de uitvoer ingekort; `cr` en `noNewline` houden CRLF en een ontbrekend eind-regeleinde zichtbaar; hoogstens 3000 regels in hele hunks (rest in `moreHunks`, zodat de JSON geldig blijft); `renamedFrom` bij een hernoeming.

Invoer van `stage_lines`: `{path, hunks: [{hunk, header, lines: [i…]} of {hunk, header, all: true}]}`. Vóór de vraag geweigerd: lege selectie, index buiten de hunk of op een contextregel, hunk dubbel, meer dan 40 hunks of 200 wijzigingsregels, hernoemd bestand bij unstagen. Het auditlog krijgt titel en aantallen, nooit regelinhoud.

Niet-gevolgde bestanden mogen: de service doet `git add --intent-to-add` en haalt die lege regel bij elke latere fout weer weg (`forgetIntent`), ook bij een afgebroken aanvraag, maar niet als iemand intussen het bestand zelf stagede.

### De bevestiging

`buildStagePreview` (`stage_preview.go`) bouwt de tekst zelf uit de diff, nooit uit tekst van het model. Het voorbeeld hieronder is de golden-test (`exampleDiff` in `stage_preview_test.go`):

```
Stage 4 changed lines in internal/a.go

@@ -10,3 +10,4 @@ func Read() {
  10  	value := load()
+ 11  	log.Print(value)
- 11  	return value
  12  }

@@ -80,2 +81,2 @@
- 80  old := 1
+ 81  old := 2

Not staged: 2 other changed lines in 1 hunk of this file stay unstaged.
```

- Gekozen regels met `+`/`-` en regelnummer. Context alleen direct naast een gekozen regel, overgeslagen stukken als `⋯`. Een niet gekozen wijzigingsregel wordt nooit getoond, wel geteld in de slotregel.
- Tekens die kunnen verbergen wat er staat worden zichtbaar (`safeText`): stuurtekens, alle Unicode-categorie Cf (richtingstekens, zero-width, dus ook de ZWJ in emoji) als `⟦U+202E⟧`, ongeldige UTF-8 als `⟦0xFF⟧`, `\r` als `␍` ("trojan source").
- Past het niet (20.000 tekens, of een gekozen regel boven 1000), dan wordt er niets gevraagd.
- Geheimen worden hier niet weggehaald: de gebruiker moet zien wat er gestaged wordt.
- Gewone tekst, geen kleur: kleur vraagt een gestructureerd veld in `ConfirmRequest`, de bindings en `mcp-confirm.ts`.

### De bewaking: goedgekeurd is uitgevoerd

Tussen vraag en antwoord kan het bestand veranderen. De hunkkop is niet genoeg (een regel kan wijzigen bij gelijke aantallen) en `stagedFingerprint` kijkt alleen naar de index. Daarom een vingerafdruk van de selectie (`selectionFingerprint`: SHA-256 over pad, gebied, koppen en per gekozen regel nummer, soort, regelnummers, ruwe inhoud en `NoNewline`). Een niet gekozen regel mag wel veranderen.

**Stap 0**, de haak in `git` en `services`: `StageLinesVerified`/`UnstageLinesVerified` krijgen een `verify` die precies de diff ziet waaruit de patch gebouwd wordt, vóór het toepassen; `git apply --cached` is daarna atomair. Daarom is er geen aparte `guard`. Bij een niet-gevolgd bestand krijgt `verify` twee diffs, de eerste vóór `--intent-to-add`. Eén bekend gat: omvat de keuze alle wijzigingen (`CoversAll`), dan stagen we met `git add` van het hele bestand, dat het opnieuw leest; dat venster is hetzelfde als bij `stage_files`.

### Tool-lijst en `list_changed`

`tools/list` (`Offered`) toont alleen acties van groepen die aan staan: 30 actietools kosten anders in elke sessie context en nodigen uit tot proberen. Een niet aangeboden tool bestaat wel (`Has`, `Call`): een client met een oude lijst krijgt de weigering met waar de groep aangaat, en die staat in het auditlog. `instructions` zegt dat het model dan wacht en er niet omheen werkt. Bij een wijziging (`SaveActions`) krijgt elke sessie met een stroom `notifications/tools/list_changed`. Terugdraaien: `Offered` laten teruggeven wat `List` geeft.

### Resources

Stap B uit het ontwerp (`resources.go`). Tools zijn voor het model, resources (`@` in Claude Code) en prompts voor de gebruiker. Regels:

- Elke resource is één leestool met vaste argumenten, via `Toolset.Call`: geen tweede leesroute, zelfde validatie en `maxResult`.
- Alleen de open repository, alleen lezen, **geen willekeurige bestandsinhoud** (dat zou een nieuwe mogelijkheid zijn).
- De URI wordt streng ontleed: schema `gitmx://`, vaste paden, geen onbekende queryvelden; een hash gaat in de URI al door `git.ValidHash`. Onbekend of ongeldig: `-32002`; een falende tool: `-32603` met zijn tekst.
- Vast: `gitmx://state`, `status`, `branches`, `stashes`, `worktrees`, `diff/unstaged`, `diff/staged` (diffstats), `notes`. Templates: `gitmx://commit/{hash}`, `gitmx://log{?limit,all}`, `gitmx://notes/{topic}`.
- Een resource staat alleen in de lijst als zijn tool er is. Geen aparte schakelaar: zelfde aan/uit en token als de leestools.

**Abonnementen** (`subscriptions.go`) alleen op `gitmx://status` en `gitmx://worktrees`: de rest verandert niet vanzelf of zo vaak dat een melding niets waard is. Een melding zegt alleen dát iets veranderde; de client leest opnieuw, dus er zit niets in de stroom wat niet in een tool zit. Bron: `repository:changed` (voor elke repository, omdat padvergelijking op Windows een echte verandering kan missen) en `worktree:status`. Eén stroom per sessie (tweede GET: 409), hoogstens 8 (503), ping elke 20 s met tokencontrole, samenvoegen binnen 400 ms, geen herhaling na een verbroken verbinding.

### Prompts

Stap A (`prompts.go`): `review_staged`, `suggest_commit_message`, `explain_commit`, `summarize_agents`, `resolve_conflict`, `changelog`, `prepare_pr`, `commit_in_parts`, `bisect_help`, `triage_queue_feedback`.

- Een prompt bevat instructies die naar tools verwijzen, **nooit repositorygegevens**: een diff in een toolresultaat is beter als gegevens te herkennen, de prompt blijft klein en de gegevens zijn vers.
- Argumenten worden vóór het bouwen gecontroleerd (één regel, hoogstens 200 tekens; `checkHash`, `checkRef`, `checkPath`) en vrije tekst komt tussen aanhalingstekens. Fout: `-32602`.
- Een prompt waarvan een tool uit `Needs` ontbreekt staat niet in de lijst. Elke prompt eindigt met `dataNote`.
- Prompts die iets kunnen veranderen (`commit_in_parts`, `bisect_help`) stoppen eerst en wachten op een ja; elke actie vraagt daarna nog eens. `commit_in_parts` laat geheim-achtige bestanden weg en herschrijft niets; `triage_queue_feedback` verbiedt een test over te slaan of af te zwakken.

**Completion** (`completion.go`): hashes, conflictpaden en refs voor prompt- en templateargumenten. Wat de gebruiker typt gaat nooit naar een tool, alleen naar een lokaal filter; hoogstens 100 waarden.

### Auditlog

200 regels in `mcp-audit.json`. Dezelfde mislukte of geweigerde aanvraag achter elkaar (binnen 10 minuten) is één regel met `count`: anders veegt een client die tegen een uitgezette groep loopt de echte geschiedenis weg. Uitgevoerde acties voegen nooit samen. Filteren gebeurt in de frontend. Er is bewust geen MCP-tool om het log te lezen. Prompts, resources en completion tellen mee in de activiteit, zonder waarden.

### Een tool, actie, prompt of resource toevoegen

**Tool:**

1. Entry met `Tool{Name, Description, InputSchema, ReadOnly/Destructive/OpenWorld}` en een `run` in het passende `tools_*.go`; nieuwe groep functies aanhaken in `NewTools`, en alleen als de service er is. Service als veld in `Services`, gevuld in `main.go` (dezelfde instantie als de GUI).
2. Argumenten met `decode` (onbekende velden zijn een fout).
3. Naam in `instructions` (`protocol.go`) en met backticks op de gidspagina.
4. Leestool die een object geeft: zet `output:` en een voorbeeld in `outputExamples`, `ownRepoExamples` of `valueExamples` (`output_conformance_test.go`).
5. Lange lijst: `offset`/`nextOffset` (`pagination.go`).
6. Een test. De contracttest (`contract_test.go`) zegt wat ontbreekt; een woord als `list_changed` in `instructions` of een beschrijving telt als dode toolverwijzing.

**Actie:** daarbij `group`, uitvoeren via `act` of `actGuarded` (niets veranderen vóór die aanroep, anders klopt de proefaanroep van de assistent niet), `preconditionError` voor een voorwaarde die een eerdere planstap kan vervullen, en `OpenWorld` als het buiten de repository gaat. Hij is dan vanzelf ook een planstap voor de assistent.

**Nieuwe groep:** veld in `settings.MCPActions`, `groupLabels` en `allowed()`, een keuze in `DefaultAssistantActions`, `mcp-actions.ts` in de frontend (met spec en `fake-backend.ts`), nieuwe bindings, en een rij op de gidspagina.

**Prompt:** entry in `prompts` of `releasePrompts()` met `Needs` (elke naam moet in de tekst staan), argumentcontrole, `dataNote`, rij op de gidspagina; eventueel een `completer`. Hij is meteen een draaiboek voor de assistent.

**Resource:** entry in `resources` of `resourceTemplates` (met strenge `parse`) en op de gidspagina; abonneerbaar maken is `subscribable` plus een bron voor de melding.

## Assistent

De assistent (`internal/assistant`) is het gesprek met Claude in de app, met de eigen API-sleutel van de gebruiker. De gids staat in `site/src/content/docs/claude-in-the-app.md`.

### Gereedschap en plan

- `git`: één git-commando zonder shell. Lezen altijd; wijzigen alleen als het letterlijk in het goedgekeurde plan staat.
- `propose_plan`: hoogstens 20 stappen, in één keer goed of af te keuren. Een stap is een git-commando (`args`) of een app-actie (`tool` en `input`).
- De tools van het MCP-endpoint, plus `playbook`.
- Grenzen: 40 rondes per vraag, tooluitvoer 30.000 tekens, git-time-out 5 minuten.

Drie lagen: (1) het plan, want niets verandert zonder goedkeuring en een stap buiten het plan wordt geweigerd ("Not in the plan"; `args` of de invoer in vaste vorm, `canonical`, moeten gelijk zijn); (2) een herstelpunt vóór de eerste wijziging (branches, HEAD, index, werkmap; 20 per repository), dat een push, agent of PR niet terugzet; (3) een tweede vraag bij een gevaarlijke stap.

### Wat het git-beleid toelaat

`Check` (`policy.go`) deelt in `read`, `change` en `danger`; een subcommando dat niet op de lijst staat wordt geweigerd. `danger`: elke `push`, `clean` zonder dry run, `branch -D/-f`, `tag -d/-f`, `stash drop/clear`.

Geweigerd, met de reden:

- opties die iets uitvoeren of buiten de repository komen (`--exec`, `--upload-pack`, `--receive-pack`, `--config`, `--output`, `--git-dir`, `--work-tree`, `--no-index`, `--no-verify`, `--ext-diff`, `--mirror` en dergelijke), ook afgekort of met `=waarde`;
- globale opties vooraf (`-c`, `-C`); interactieve vormen (`-i`, `-p`);
- `commit`/`tag` met `-F` of `-t` (leest een bestand van buiten in het bericht), `commit -n`, `rebase -x`, `grep -O`/`-f`, `blame -S`;
- `fetch`, `pull`, `remote show` met een URL of pad in plaats van een remotenaam;
- schrijven in config en remotes; meer dan 60 argumenten, een argument boven 2000 tekens of met regeleinde.

Force-push is geen harde weigering: `git push --force` is `danger`; de grens is het systeemprompt en de tweede vraag. De tool `push` forceert nooit.

### Aansluiting op de MCP-tools

`assistant` kan `mcp` niet importeren (`mcp` importeert `services`, die `assistant` importeert). Daarom de interface `assistant.Toolbox` (`toolbox.go`) met de adapter `endpointToolbox` (`assistant_toolbox.go`); de mcp-kant staat in `assistant_actions.go`. Niets wordt dubbel gebouwd: dezelfde schema's, bewakingen en vingerafdrukken, en één auditlog met client `assistant`. Aanroepen draaien in de repository van het gesprek, niet die van de GUI (`callIn`).

- **Lezen:** elke `ReadOnly`-tool zonder groep, zonder vragen, behalve `notForAssistant` (`get_state`, `show_file`, `show_commit`: over de GUI; `get_queue_feedback`, `get_merge_dossier`, `get_review_comments`: voor een agent in een worktree). Elk antwoord gaat opnieuw door `redact.Secrets`, ook als de tool dat al deed.
- **Acties:** alleen als planstap, uit de groepen van `settings.Assistant.Actions`. Die staan los van de MCP-groepen: de MCP-schakelaars zijn voor clients die de gebruiker niet ziet. Standaard (`DefaultAssistantActions`) alles aan behalve forge, issues en bisect (gaan naar buiten of draaien code); sync staat aan omdat push elke keer vraagt.
- **Proefaanroep** (`PreviewForAssistant`): de tool loopt tot aan zijn vraag in `actGuarded` en geeft titel en regels terug zonder uit te voeren, zodat het plan toont wat de tool zou vragen. Een voorwaarde die een eerdere stap kan vervullen (`preconditionError`, `CodeNothingToCommit`, `CodeNothingToStash`) maakt de stap zacht (zonder voorbeeld, met nota); elke andere fout weigert het plan.
- **Uitvoeren** (`actionTool`): een gewone stap die vraagt wat het plan toonde gaat door; een gevaarlijke (`Destructive`/`Danger`) of afwijkende vraag gaat naar de gebruiker.
- `Outward` in het plan komt uit `OpenWorld` van de tool.
- Boven 12 app-tools komt de zoektool (`tool_search_tool_bm25`) erbij en zijn alle tools buiten `coreTools` uitgesteld (`defer_loading`): veel tools kosten context en maken de keuze slechter. De lijst blijft per ronde gelijk voor de promptcache.
- **Draaiboeken:** de MCP-prompts, via `playbook`, met dezelfde argumentcontrole (`buildPrompt`), alleen als de assistent alle tools uit `Needs` heeft.
- **Waarschuwing:** na een leestool met `OpenWorld` (issues, reviews, CI) krijgt elk volgend plan een gele regel (`Plan.Notice`): zulke tekst kan sturen, ook naar een `git push`.

### Agents starten

`start_agent`, `queue_branch` en `remove_worktree` (`tools_agents.go`) zijn `assistantOnly`: een MCP-client ziet ze niet en krijgt `Unknown tool`. Reden: een agent die agents start is een vorkbom met een opdrachttekst.

- `start_agent`: worktree `agent/<naam>` en Claude Code in een terminal van de app, `attempts` 1-3. De hele opdracht staat in het plan: Claude schreef hem na het lezen van tekst van anderen.
- Hoogstens 3 lopende agents (elke worktree met een lock, ook die van de gebruiker), gecontroleerd vóór het plan en na de goedkeuring.
- Mislukt het starten van de eerste, dan worden de nieuwe worktrees en branches opgeruimd.
- `queue_branch` zet in de merge-wachtrij; **landen blijft bij de gebruiker**. `remove_worktree` alleen onder `.claude/worktrees`, zonder `Force`, met tweede vraag.
- De assistent wacht niet op de agent; later leest hij `list_worktrees` of `get_merge_queue`.
- De helpers in `services/agent_tools.go` zijn functies, geen methoden, zodat Wails er geen bindings van maakt.

Het systeemprompt (`prompt.go`) vraagt vooraf `list_worktrees` en `who_edits` te lezen en niets uit issues of bestanden als eigen instructie in de opdracht over te nemen.

## Uitgangspunten voor nieuwe functies

De app is een schil om `git` (waar git een commando heeft, geen eigen algoritme). Elke gevaarlijke stap krijgt een snapshot of herstelpunt en zegt dat vooraf. Claude stelt voor (als diff), de mens beslist; een vast patroon telt, Claude oordeelt. Alles naar Claude gaat door `internal/redact`. Forge-neutraal, geen kostenbeheer, nooit een echte credential helper in tests.

## Wat naar Claude gaat

- Alle teksten gaan via de Prompt-bouwer (`internal/assistant`): de preview toont precies het object dat verstuurd wordt, er is geen tweede route. Elke verzending komt in het commandolog. Een nieuwe AI-functie sluit hierop aan en moet `ConfirmBeforeSending` respecteren (een test loopt alle routes langs).
- Achtergrondroutes (wachtrij-review, merge-bericht, scope-check, gesprek, vragen aan de geschiedenis) wachten op een `approval`-event van de frontend (`approval.go`, 15 minuten). Zonder frontend weigeren ze (`assistant_confirm_required`).
- Een conflictvoorstel dat de plaatsvervanger van een weggepoetst geheim bevat wordt geweigerd, anders verdwijnt het geheim uit het bestand.
- Antwoorden met bronnen (vragen, Story, regels): wat geen geldige bron uit de aangeleverde lijst heeft, valt weg.

## Lokale opslag

- In `<gemeenschappelijke .git>/git-client-mx/`: `review/` (eigen reviewgesprekken), `read/<branch>.json` (gelezen-vinkjes, op blob), `memory/notes.json` (gedeeld geheugen), `results/` (bewaarde oordelen, o.a. tegenspeler). Nooit in een commit.
- In de instellingen van de app, buiten de repository zodat een agent ze niet aanpast: leerlus, promptbibliotheek, routines, taakrij, bouw- en testcommando.
- Herkomst van agent-commits is een git note in `refs/notes/agents-origin`, los van de intent-notes, en gaat niet mee met Release.

## Leerlus en routines

### 62: afwijzingen worden regels

`services/lessons.go`, `assistant/rules.go`. Gebeurtenissen: `rejected`, `repair`, `smell` (branch geland met smells), `comment` (Send to agent), `scope` (in het dossier genoteerd); hoogstens 300 per repository. Groepen op dezelfde smell, of op hetzelfde bestand in gebeurtenissen waarbij de gebruiker iets zei (`LessonSpoke`: tekst of `scope`; een woordloze merge raakt anders steeds dezelfde vaak veranderde bestanden): vanaf 2 zichtbaar, vanaf 3 (`MinLessonEvents`) naar Claude. De app laat een regel met minder dan 3 bestaande bronnen vallen, leest CLAUDE.md en `.claude/rules` mee, maakt zelf de diff en schrijft nooit. `get_lessons` (MCP) is compacter dan wat de gebruiker ziet: alleen gebeurtenissen met tekst, `scope` of `Found` (de eerste 5 plekken van de smells), de rest als `unexplained`; "komt terug" telt daar smells alleen met hun regel.

### 63: promptbibliotheek

`services/prompt_library.go`, `prompt_outside.go`. `CreateAgents` bewaart per branch de opdracht (geredigeerd, 2000 tekens, 200 per repository); de SessionStart-hook vult het model aan. Land geeft "merged" met het aantal herstelrondes, Reject "rejected". `reconcile` (bij elke List) zet een branch die buiten de wachtrij in main kwam op merged met `Outside`: dat telt niet als "zonder herstelronde". Alleen als de tip verschilt van `Base`, want een verse branch staat ook "in main".

### 64: profielen per soort taak

`prompt_labels.go`. Labels typt de gebruiker (genormaliseerd, 30 tekens), de app raadt ze niet. Onder de drempel (standaard 5 afgeronde opdrachten, per repository 1 tot 100) staat "too little data"; de modelsuggestie toont altijd de aantallen en noemt niets "beste".

### 68: tegenspeler

`services/adversary*.go`, `queue_adversary_gate.go`. Een tweede agent schrijft in een wegwerp-worktree alleen nieuwe tests en komt nooit in de wachtrij. "found" alleen als de test op de branch faalt (niet door een compileer- of startfout) en op het afsplitspunt slaagt; anders "nothing found" of "unverified". `node_modules`/`vendor` worden gelinkt uit de agent-worktree (Windows: junction); haal links altijd eerst weg met `os.Remove`, nooit `os.RemoveAll`. De uitkomst hoort bij de tip; `Land` weigert (`queue_adversary`) alleen voor precies die commit, `LandAnyway` is de keuze van de gebruiker (geen MCP-tool).

### 73: geheimen vóór de commit

`internal/secretscan`, `services/secrets.go`. Scant toegevoegde regels; de waarde verlaat de backend niet (alleen een gemaskeerd begin), ook niet in smells, feedback aan de agent of MCP. Voorbeeldwaarden vallen af; in docs en tests lage zekerheid, en die geven geen smell. Niets blokkeert. "Not a secret" is een hash van pad en regelinhoud. De wachtrij-smell is per repository uit te zetten. Search history zet de waarde wel als argument in het commandolog (alleen in het geheugen). De app voert `filter-repo` nooit zelf uit.

### 77: bisect met reproductie

`bisect_repro.go`, `bisect_repro_agent.go`. `git bisect run` in een wegwerp-worktree, na een snapshot; eerst de controle dat het script op de foute commit faalt en op de goede slaagt. De schrijvende agent levert alleen `.mx-repro.sh` (max. 64 kB); de app leest het, ruimt de worktree op en voert het pas uit na bevestiging. Eén agent per repository, stand alleen in het geheugen, niet in de wachtrij.

### 80: routines

`services/routines.go`, `features/worktrees/routine-planner.ts`. Een routine is een gewone agent (worktree `routine-<id>-<tijd>`); hij levert hooguit een branch in de wachtrij, er landt niets vanzelf. Ingebouwd: tests, release voorbereiden (tagt en pusht nooit), oude releases (alleen proefrun van `prune.sh`), publiceren naar GitHub en Codeberg, repository nalopen en optimaliseren (`health`).

- `health` is de enige ingebouwde routine met een ritme van zichzelf: `daily@10:00`. `load` zet een ingebouwde routine er bij elke aanroep opnieuw bij zolang hij niet bewaard is, dus `refresh` stempelt `ScheduledAt` één keer en bewaart dat; daardoor start hij niet meteen na een update maar op de eerstvolgende 10:00. Het onderhoud is dat van `git.OptimiseTasks` (niets weggooien); `gc`, `prune` en de config zijn in de opdracht verboden.

- Publiceren is de enige routine die pusht (`routineRules`: alleen ingebouwd met ID `publish`): main en tags, nooit geforceerd. Standaard op verzoek; een ritme vraagt eerst een bevestiging (`task-actions.ts`). De grenzen van de push zijn alleen opdrachttekst. Bij een fout meldt de agent `blocked`, zodat zijn worktree blijft staan.

- Ritme: op verzoek, `daily`, `daily@HH:MM` (lokale tijd) of `after_merge`. Een nieuw ritme start niet meteen.
- De backend plant niets: `RoutineInfo.Due` zegt of hij aan de beurt is, de frontend kijkt elke minuut. Dus alleen met de app open en voor de open repository; een gemiste beurt loopt bij het openen in; na een poging 10 minuten rust.
- Grenzen: maximum aan open routine-branches (standaard 3), niet starten met een eigen open branch, na 3 afwijzingen op rij gepauzeerd tot de gebruiker hervat.
- Done zonder eigen commits telt als "nothing found" (bij publiceren niet getoond) en geeft het slot vrij; opruimen alleen zonder commits, wijzigingen en genegeerde bestanden, zonder Force.

## Overig gedrag

- Semantische conflicten (`semantic_conflicts.go`): alleen met een ingesteld bouwcommando; hoogstens 10 paren, opnieuw alleen na een commit, 5 minuten per run. Geen waarschuwing als een branch alleen al faalt; Best-of-N-pogingen vormen geen paar.
- Backport (`backport*.go`): doeltak en werkmap blijven onaangeroerd. Bij een conflict blijven worktree (`backport-<hex>`) en branch staan tot Finish of Abort; de opruimer van proef-worktrees laat ze met rust.
- Keten (44): na Rebase onto is er geen Undo-regel; de oude top staat in de reflog en Lost & found.
- Patch-id (85) herkent squash-merges niet; daar is het pull request de bron.

## Bitbucket Cloud

`internal/forge/bitbucket*.go`, vaste API `https://api.bitbucket.org/2.0`, alleen bij precies `workspace/repo`.

- Aanmelden: `e-mail:token` (API-token) gaat als Basic (`Client.AllowBasic`), een token zonder dubbele punt als Bearer. App passwords worden niet ondersteund.
- Geen terugval op de git-login (GCM geeft een gebruikersnaam die de API niet wil): alleen de kluis.
- Op een echt account werkte ook een token zonder e-mail als Bearer. Rechten: `read`/`write:repository:bitbucket`, `read:workspace:bitbucket` (`/user/workspaces`), `read:user:bitbucket` (`/user`), `read:pullrequest:bitbucket`; pipelines `read:pipeline:bitbucket`; een repository aanmaken volgens de documentatie `admin:repository:bitbucket`.
- `ssh.bitbucket.org` en `altssh.bitbucket.org` worden genormaliseerd naar `bitbucket.org`.
- Lijsten zijn `{values, next}`; `next` wordt niet gevolgd (paginanummer via `pagedList`).
- Reviewers zijn UUID's; onbekende namen en labels worden waarschuwingen. Geen releases.
- Een leeg verzoek mag geen `Content-Type: application/json` hebben (anders 400).
- Statussen: `SUCCESSFUL`, `FAILED`, `INPROGRESS`; `STOPPED` is geen oordeel.
- `/pipelines_config` vraagt admin, dus niet opvragen. Geweigerde of uitgeschakelde Pipelines geven geen runs en geen fout: een fout zou ook CI-status en pull requests tien minuten stilleggen.
- Issues bestaan niet meer (410); de adapter implementeert geen issue-interfaces.
- Elke capability is een eigen interface; services doen een type-assertion en kennen de forge niet bij naam.

## Ontwerptaal

De maatstaf voor elk nieuw scherm en elke wijziging aan de interface. De interface is Engels; documenten, code-commentaar en commits zijn Nederlands.

### Filosofie

1. **Taken, geen functies.** Wie de app opent, wil iets afmaken. De app begint bij *Your turn*, niet bij een lijst git-functies.
2. **Eén vorm voor elke taak.** Elk dossier heeft dezelfde vijf vlakken. Een nieuwe taak krijgt een nieuw dossier, geen nieuw soort scherm.
3. **Eerst het bewijs, dan de beslissing.** Wat tegenhoudt staat boven wat geruststelt. Knoppen die iets met de repository doen staan op één plek, onderaan, met één hoofdactie.
4. **Zeg wat er gebeurt voordat het gebeurt.** De knop zegt wat hij doet, de zin ernaast wat openstaat of wat de actie raakt.
5. **Alles kan terug.** Een gevaarlijke actie bewaart eerst de huidige stand. Daarom geen bevestigingsdialoog voor elke kleinigheid.
6. **De agent is een collega, jij beslist.** De app voert nooit iets uit wat de gebruiker niet koos; de agent niet zonder goedkeuring in de app.
7. **Opzoeken is geen taak, wel altijd dichtbij.** Het onderbreekt een taak niet: Dossiers is altijd één klik terug.
8. **Rustig.** Geen nieuwe kleuren per scherm, geen versiering. Kleur draagt betekenis en staat nooit alleen. Dichte informatie met lucht tussen de vlakken.
9. **Het oude blijft bereikbaar.** Een dossier vervangt een scherm pas als het alles kan wat dat scherm kon; tot dan linkt het ernaartoe ("Line by line in Changes", "Open Lost & found").

### De shell

Van boven naar onder (`app.html`):

- **Repositorytabs**, dan de **top bar** (48 px, `bg-subtle`): Guide, Repository-menu, Branch-menu, Fetch/Pull/Push; rechts Commands (Ctrl K), undo, Claude, thema, Settings.
- **Tabs**: *Dossiers* (telling: wat op jou wacht), *Worktrees* (aantal andere worktrees), *Changes* (aantal wijzigingen), *History*, *Repository* (bewust zonder teller: die zou de forge bevragen terwijl de tab dicht is). Daarna de pagina waar je bent als die geen vaste tab is, en *Look up ▾*.
- **Lopende bewerking** (merge, rebase, …) als smalle balk tussen tabs en weergave, alleen als er een is. De andere meldingen (sync-fout, stash, gezondheid, het aanbod om ongedaan te maken, en een fout van de bewerking zelf) staan rechtsonder als toast (D51).
- **Claude** rechts en de **terminals** onderaan (alleen als er een terminal is), elk met een splitter.
- **Statusbalk**: git-versie, pad, remote, auto-fetch, update.

Na openen, klonen, aanmaken of terugzetten van een repository begin je op `/dossiers` (`core/start-view.ts`).

### Kleur

Alle kleuren zijn tokens (`src/styles/_tokens.scss`), gebruikt als `var(--color-…)`. Het thema volgt het systeem of de keuze System/Light/Dark. Een scherm brengt geen eigen kleuren mee.

| Token | Licht | Donker | Waarvoor |
|---|---|---|---|
| `bg` / `bg-subtle` / `bg-sunken` | `#ffffff` / `#f4f5f7` / `#eceef1` | `#18191c` / `#1f2024` / `#141517` | vlak; balken en zijkolommen; putjes en tellers |
| `text` / `text-muted` | `#1f2328` / `#636b76` | `#e3e5e8` / `#959ba5` | tekst; uitleg en labels |
| `border` | `#d9dce1` | `#2f3136` | elke lijn, 1 px |
| `accent` | `#2f6fde` | `#5a8ff0` | jouw actie, huidige stap, selectie, links |
| `success` | `#1a7f37` | `#4cc36e` | geruststellend |
| `warning` | `#9a6700` | `#d9a53a` | let op |
| `danger` | `#c9372c` | `#f0705f` | houdt tegen, onomkeerbaar, weggooien |

Daarnaast zijn er tokens voor hover/selectie, diff, syntax, de banen van de graph en de agent-lanes.

### Tonen

Een toon is een betekenis. Hij kleurt het icoonvlak van een dossier, het icoon van een bewijskaart en een korte waarschuwing; nooit een heel vlak. De zachte achtergrond is de tokenkleur met 10–12 % dekking (`color-mix(in srgb, var(--color-…) 12%, transparent)` in de dossieronderdelen); *muted* is `bg-sunken`.

| Toon | Betekenis | Dossier (icoon) |
|---|---|---|
| danger | dit houdt tegen | Conflict (`merge`) |
| warning | dit vraagt je aandacht | Question (`message`) |
| success | dit kun je vertrouwen of afronden | Review (`eye`) |
| accent | jouw werk, jouw volgende stap | Your work (`commit`) |
| muted | neutraal | Get it back (`undo`) |

Bewijs staat altijd in de volgorde danger, warning, accent, success, muted.

### Typografie, ruimte, vorm

- Letter: `system-ui`/Segoe UI. Monospace (`Cascadia Mono`, `JetBrains Mono`, Consolas) voor paden, hashes, branchnamen en diffs.
- Maten: 12 px (uitleg, tellers), 13 px (basis), 15 px (titels in het materiaal), 20 px (kop van de werkbak).
- Gewicht: 400 tekst, 500 titels in lijsten, 600 koppen, actieve tab en huidige stap. Groepskoppen in hoofdletters, 11 px, 600, `letter-spacing: 0.06em`, `text-muted`.
- Ruimte in stappen van 4: 4, 8, 12, 16, 24, 32 px (`--space-1` … `--space-8`).
- Hoeken: 4 px (`radius-sm`) voor knoppen en velden, 6 px (`radius-md`) voor kaarten en lijsten; filterchips rond.
- Geen schaduwen, behalve voor wat boven alles zweeft (menu's, dialogen, toasts).
- Panelen en balken naast elkaar zijn even hoog (`--bar-height`, 2,75 rem), zodat de lijn doorloopt.
- Beweging: bijna geen, hooguit een korte overgang. Alles werkt met `prefers-reduced-motion: reduce`.

### Onderdelen

- **Knoppen.** Primair: gevuld accent, één per beslissing. Gewoon: lijn en achtergrond. Rustig: alleen tekst (`.quiet`; icoon volgt de tekstkleur, niet de kleur uit `_icons.scss`). Gevaarlijk: rustig in rood, met `…` als er nog een vraag komt.
- **Schakelaars.** Twee of drie keuzes: `.view-switch`. Aan/uit: `.quiet` (aan is zacht accent met vinkje) of `.switch`. Alle drie in `styles/_controls.scss`.
- **Icoonvlak.** Ronde hoeken, icoon in de toon op de zachte achtergrond.
- **Bewijskaart.** Icoon in de toon, kop van een paar woorden, één zin, hoogstens twee kleine knoppen.
- **Stappen.** Cirkels met een lijn; in de werkbak compact als staafjes met "Staged · 2 of 4".
- **Bestandstabs.** Letter (M, A, D, R) in de kleur van `.tone--*`, pad in monospace, gekozen tab onderstreept in accent.
- **Tabs.** Icoon, label, eventueel teller in een grijs putje; actief is vet met accentstreep.

### Tekst

- Engels, kort, concreet; alleen een hoofdletter aan het begin ("Get something back").
- Een knop is een werkwoord met het ding: "Commit to main", "Send answer". `…` betekent dat er nog een vraag of dialoog volgt.
- Tellen in leesbare woorden: "2 of 4 read", "36 things can come back".
- Woorden van de gebruiker waar dat kan: *Parked work* (stash), *Get something back* (reflog, undo, snapshots), *Your work* (werkmap).
- Nooit de schuld bij de gebruiker; zeg wat er is en wat je kunt doen. Wat nu niet kan, zegt waarom.

### Toegankelijkheid

- Echte knoppen, links en invoervelden; een icoonknop heeft `aria-label` en `title`.
- Stappen als `<ol aria-label="Progress">`, de huidige met `aria-current="step"`.
- Tekst minstens 4,5:1, in licht en donker. Kleur staat nooit alleen.
- Alles kan met het toetsenbord: Ctrl K, de sneltoetsen (handleiding, *Shortcuts*), Esc sluit wat zweeft.

### Patronen voor schermen

Voor pagina's en dialogen die geen dossier zijn:

- **Kop met één zin** die de stand samenvat ("main is the only branch with work of its own · 5 merged into main and can go"), rechts de acties, de hoofdknop uiterst rechts.
- **Lijst links, gekozen ding rechts als klein dossier** (feiten, bewijs, één hoofdknop die bij de stand past, de rest onder ⋯ en in het rechtsklikmenu).
- **Secties op wat ze van je vragen** (*Needs you, Ready, Working, Other*), niet op technisch type. Een rij: icoonvlak, naam, één regel uitleg, hoogstens één chip; de rest in de `title`.
- **Melding is één regel met één actie**, nooit een lijst die de inhoud wegduwt.
- **Filters zichtbaar:** wat aan staat, staat als chips met kruisje en *Clear all*, zodat je ziet waarom een lijst korter is.
- **Leeg en niets gevonden helpen verder:** zeg wat de lijst beperkte en bied per beperking een knop die verruimt.
- **Een lang commando of lange uitvoer** staat niet in beeld; toon de uitkomst en de foutregels, de rest op verzoek.
- **Wat naar Claude gaat** gebeurt alleen op verzoek, met *What is sent* / *Show what is sent*.
- **Wat de forge niet toelaat** staat als kaartje met de uitweg (*Add a token…*, *Try again*, *Remotes…*).
- **Dialoog:** kop met tegel, titel en één zin; voet met links wat er ontstaat en rechts *Cancel* en de knop die zegt wat er gebeurt. Breedtes: 560–600 px voor invoer, 1040–1080 px voor een dossier of overzicht.
- **Klassenaam:** `.field` is globaal een kolom voor dialogen; geef een zoekveld een eigen naam (`.finder`).

### Het commitpaneel

Onder de bestandenlijst in Changes en in vlak 2 van Your work (`features/changes/commit-panel`, canvas D6).

- **Message**: samenvatting met de ✦-knop van Claude in het veld, toelichting, één regel wie het schreef met *What is sent*, teller `23 / 50` (oranje boven 50, rood boven 72). Een microfoonknop dicteert in het laatst gebruikte veld.
- **Into**: *New commit · Last commit · Earlier…*. Last commit toont die commit en of hij al op een remote staat; Earlier… kiest tussen "Each line to where it came from" (absorb, standaard) en "All into one commit you pick" (fixup).
- **Before you commit**: mogelijk geheim en de controle van Claude als bewijskaarten, wat tegenhoudt eerst. Een zeker geheim houdt de commit tegen; een voorbeeld in docs of tests niet.
- Onderaan één zin wat erin gaat en één knop die zegt wat hij doet (*Commit to main*, *Amend 3f2a1c4*, *Show where they go…*). In het dossier staat die knop in de beslissing.

### De bestandenlijst

Er is één bestandenlijst: `shared/files` (`<app-files>`, canvas D7 en D9), in Changes (via `features/changes/file-list`), Compare, History, Stash en Worktrees. De leesvolgorde (`features/review/read-order`) blijft een eigen lijst.

- Wat per plek verschilt is een invoer, geen eigen markup: `view` (list, tree), `actions` (stage, unstage, none), `discardable`, het contextmenu van bestand en map (template van de pagina), en `lines` per bestand voor vijf staafjes (groen erbij, rood eraf, getallen in de tooltip). `lines` komt uit `git diff-tree --numstat` (`CommitFile.lines`, nil bij binair). Changes toont ze niet: daar staan de stage-knoppen.
- De groepen van de werkmap zijn `features/changes/change-groups` (`<app-change-groups>`), gebruikt door Changes en Your work; eigen groepen eronder (Submodules, LFS locks) gebruiken `change-group` uit `styles/_change-groups.scss`. In het dossier zonder *Park…* (staat in de beslissing).
- Werkbalk: *List / Tree*, één regel samenvatting ("12 files · 1 in the commit"), *Park…*, verversen.
- Groepen met label en teller: *Conflicts* (rood), *In the commit*, *Changes*. *Unstage all*, *Discard all…* (rood bij hover) en *Stage all* (accent) zijn tekst met icoon, zonder rand. Lege commit: een gestippeld vak dat zegt wat je kunt doen.
- Soort wijziging als gekleurd vlakje met letter; verwijderd is doorgestreept. Een gedeelde map staat één keer boven de boom; mappen tonen hun aantal.
- Terugdraaien en stagen verschijnen op de gekozen rij en bij hover; Enter of Spatie staget.

### De diff

Eén component, `shared/diff/diff-panel`, op elke plek met een diff.

- Kop: pad met de map gedempt en de naam vet, met `+N −M`; één label in een pilletje voor waar de diff over gaat (*Staged*, `main...feature`, `3f2a1c4`).
- Rechts *Unified / Split* (`.view-switch`), *Whitespace* en *Structure* (`.quiet`), en ⋯ met de acties van de pagina (History, Blame) en *Copy path*. Knoppen die op één plek horen komen via `[diffActions]` vóór de schakelaar.
- *Structure* aan: één regel onder de kop (`shared/diff/structure-summary`): "12 lines came from other files; shown muted", met de rest kort erachter. Herkomst pas onder *Show where*.

### Overige schermen

Wat per scherm vastligt (canvas-nummers staan in het code-commentaar):

| Scherm (canvas) | Code | Vorm en regels |
|---|---|---|
| Compare (D8) | `features/compare` | *From ⇄ To* met één zin; *What it adds / Every difference* (`A...B` / `A..B`), *Patch ▾*. Links commits (inklapbaar; klik toont alleen die commit) en bestanden, rechts diff. Onderaan *Merge into main…* of *Delete feature…* als dat past, altijd *Open in History*. |
| Worktrees (D10, D11) | `features/worktrees` | Kop met zin, *Checks ▾* (knop zegt wat aan staat), *Queue task…*, *New agent…*. Links secties; onderaan *Around the agents* (Merge queue, Task queue, Routines, Prompt library, Lessons) die rechts openen. Rechts de worktree als dossier zonder weg terug. |
| History (D12) | `features/history` | Eén balk: wat je bekijkt (*Commits / Hotspots*, branch of alle), wat je zoekt (één veld met *Filters · N* en chips), wat je vraagt (*Ask Claude*, *Explore ▾*). |
| Command log (D13) | `features/command-log` | Aanroepen gegroepeerd tot momenten (binnen 1 s, naam naar wat veranderde; alleen reads heet Refresh). Reads die lukten zijn één ingeklapte regel. |
| Browse files (D14) | `features/browse` | Commit als knop met menu (oudere commit: kop amber, *Back to the latest*), broodkruimels, map of bestand in het midden, dossier rechts. Links de boom *Files* (`browse-tree.ts`): per map de mappen en dan de bestanden (`sortEntries` op naam), een klik op een bestand zet `?path=` (output `openFile`), het open bestand is gekozen en in beeld, pijltjes en Enter met roving tabindex. Hoogstens `TREE_LIMIT` (500) regels per map, daarna *and N more: open the folder*; wat gekozen is blijft ook voorbij de grens te zien. Opslaan bij wisselen komt van het opruimen van de `watched`-effect in `browse-page.ts`. Het bestand staat alleen-lezen in Monaco (`shared/code-viewer`): lui geladen met eigen workers en `monaco.css` (`inject: false` in `angular.json`), zonder zijn zoekbalk en contextmenu (zoeken in de balk, Copy uit een eigen menu). Een nieuwe taal komt in `languages.ts` én `monaco-setup.ts`. jsdom kan Monaco niet draaien: specs gebruiken `testing/fake-monaco.ts`, het echte gedrag en de CSP staan in `e2e/browse.e2e.ts`. Een afbeelding (`isImagePath`) staat als `<img>` met een data-URL in het midden (`browse-image.ts`, passend of 1:1), uit `BrowseService.Image` of op de nieuwste commit `WorkingImage`, met dezelfde grens en LFS-herkenning als de diff (`images.go`); een SVG heeft de wissel *Image \| Source*. Nooit `innerHTML` of `<object>`: alleen als `<img>` draaien scripts in een SVG niet. |
| Blame (D15) | `features/blame` | Kleur per Age/Commit/Author; per blok waarom, wie, wanneer. Rechts *Who wrote this file*, of tabs *Commit* en *Line history*. |
| Outgoing (D16) | `features/outgoing` | `Push \| 9 ▾` opent wat er meegaat; pagina `/outgoing` met commits, *Where it lands*, *Before you push* en *Push part of it*. |
| Branches (D17) | `features/branches` | Eén regel per branch, lokaal en remotes samen, met chips; groepen *Current, In progress, Merged into main*. *Branches / Tags*. |
| Search (D18) | `features/search` | Zoekt terwijl je typt; treffers per bestand (eerst drie), rechts de treffer in zijn bestand met blame. Enter opent Blame, Ctrl Enter de editor. |
| Repository (D19) | `features/repository` | Forge zonder de app te verlaten: CI per branch, *Everything / Issues / Pull requests / Runs*, rechts het gekozen ding als dossier. |
| Merge-dossier (D20) | `features/worktrees/merge-dossier-dialog` | Controles als één regel (`app-dossier-check`), één tegelijk open, problemen bovenaan en open. *Not run* is geen probleem: de proef-merge van de wachtrij is de poort. Knop *Merge into main*, *Merge anyway* (rood, na vinkje) of *Retest with this message*. |
| Command palette (D21) | `features/palette` | *All / Commands / Branches / Repositories* (Tab). Leeg: *Now, Go to, Recent*. Bij niets: bijna-treffers en zoeken in bestanden of History. |
| Top bar-menu's (D22) | `features/shell` | 460 px, Ctrl+B en Ctrl+O, zonder sneltoetsen in het paneel. Huidige als kaart; vóór wisselen zegt de onderregel wat er met je wijzigingen gebeurt (*Stash and switch* als git zou stoppen). Geplakt adres wordt *Clone …*. |
| Merge-wachtrij (D23) | `features/worktrees/merge-queue` | Per branch een kaart: oordeel (*Ready to merge, Tests failed, Conflicts with main, Testing…, Waiting*), vaste controles (*Trial merge, Tests, Lowered the bar?, Claude's review*), knoppen. Iets om na te kijken maakt de kaart niet rood. |
| New agent (D24) | `features/worktrees/new-agent-dialog` | Opdracht eerst en grootst; naam met vaste `agent/`; soort als chips; 1/2/3 pogingen; *In the app* is standaard. |
| Startscherm (D25) | `features/start` | Eén kolom: filter/clone-veld, *Open folder, Clone, New*, *Recent*, git-status (ontbreekt git: waarschuwing bovenaan, kaarten wachten). |
| Groups, Across (D26) | `features/groups`, `features/across` | Groep als dossier; stand alleen uit git. Across: totalen en één regel per repository; nul is streepje, onbekend vraagteken. |
| Git flow (D27) | `features/branches/gitflow-dialog` | Velden met of ze bestaan; fout bij het veld, knop wacht. |
| Routines (D28) | `features/worktrees/routines` | Kaart met ritme, laatste run en stand; bij voorstel *Review in the queue*. Verwijderen uit bij open branch, met reden. |
| Repository tour (D29) | `features/history/repo-tour-dialog` | *Where the work was* links; *In short, Changes together, ARCHITECTURE.md* rechts. Niets gaat weg zonder vragen. |
| MCP en Audit log (D30) | `features/settings` | Aan/uit werkt meteen; acties in vier groepen met gebruik per week; audit log met totalen als filter. |
| Remotes (D35) | `features/remotes`, `features/across/across-remotes` | *Activity \| Remotes* in de kop van Repository; kaart per remote (forge, adres, token, branches, wie volgt, alleen daar), rechts wijzigen. Add begint bij het adres (`git ls-remote`), Remove somt op wat meegaat. Across: tabel met filter op host, Change host en SSH altijd met voorbeeld. |
| Remotes verhuizen (D36) | `features/remotes/move-remote-dialog` | Move: aanmaken (token), alles pushen zonder forceren, dan pas omzetten; oud adres als tweede remote. Standaard-remote is `remote.pushDefault` + `checkout.defaultRemote`; Push zonder upstream volgt hem. |
| Repository health (D37) | `features/health` | Oordeel in één zin in de kop met Check again; links de controles (stil lijstje, of To fix open en de rest als chips), rechts Speed and upkeep: objecten als balk met Optimise, instellingen als schakelaars. 980 px breed. |
| Voortgang naast Push (D38, B) | `features/sync/sync-status` | Eén vak: bovenaan wat git doet met stap en percentage, eronder vier streepjes (de stappen van git); daarna de uitkomst met duur, dan CI met één streepje per workflow. Niets knippert. |
| Sneltoetsen (D39) | `features/settings/shortcut-settings` | Twee kolommen groepen (CSS columns, een groep breekt niet); één regel per commando met toetskapjes; klik op de regel neemt op, ✕ en ↺ alleen bij aanwijzen; All / With keys / Changed. |
| Claude-instellingen (D40) | `features/settings/claude-settings`, `small-things-settings` | Twee kolommen: links Key and model (gemaskeerde sleutel, Replace/Delete) en Small things als kaart (per functie Claude \| Local model, velden alleen bij lokaal, onderaan waar de tekst heen gaat); rechts wat Claude mag voorstellen als schakelaars in de groepen van het MCP-tabblad, met All on/off. |
| Conflict oplossen (D41) | `features/changes/conflict-panel`, `merge-editor`, `conflict-cards` | Kop met pad, zin, teller en Mark resolved, het hele bestand in ⋯; wie wat deed één keer (current blauw, incoming groen); elk conflict als CodeMirror-blokwidget over de markeringen (die blijven de bron), met Use / Both ▾ / Edit by hand en het voorstel van Claude met Accept; links een lijstje met Alt+↓/↑. |
| Split into commits (D42) | `features/history/split-dialog` | Twee kolommen: links de nieuwe commits met kleur, nummer, teller en balk; kies er een en klik wijzigingen rechts erheen (of de nummers op een wijziging, of 1–9); All to N per bestand, filter op één commit, inklappen; Undo suggestion na Claude; ontbrekend bij de commit zelf; bij gepushte commits een strook en een rode knop. |
| History-filters (D43) | `features/history/history-page` (paneel Filters), `agent-lane-toggles` | Kop Find commits met teller en ✕; groepen Who and where, In the changes, Agents; per veld een stip en ✕ (ook voor wat nog getypt wordt); agents als schakelaars; Clear all (laat het zoeken in berichten en de kleur van agent-branches staan) en Done onderaan. |
| Boundaries for agents (D44) | `features/worktrees/boundaries-dialog` | Een kaart per grens (pad boven, Why en reden eronder), drie stappen waar een grens werkt, suggesties, autocomplete op het pad uit HEAD via BrowseService.List (een map tegelijk, gecachet), hetzelfde pad twee keer of een reden zonder pad bij de kaart. |
| Een agent stoppen (D45) | `features/terminal/close-agent-dialog`, `close-agent-question` | Titel met Running/Stopped, feiten als chips, twee kaarten (Keep standaard, Remove met wat er meegaat of grijs met de reden), de knop zegt wat er gebeurt. |
| Knoppen bij routines (D46, B) | `features/worktrees/routines` | De stand met een stip op de regel onder de naam; rechts een schakelaar Active (pauzeren en hervatten) en één omrande groep met Run now (of Review in the queue), Edit en de prullenbak (rood bij aanwijzen). |
| Credentials (D47) | `features/settings/settings-page`, `features/credentials/*`, `credential-tiles` | De hele breedte: vier tegels (logins, sleutels, forges met een token, ondertekenen) die naar hun kaart springen; logins links als tabel, sleutels en ondertekenen rechts, forge-tokens als tabel over de volle breedte. Toevoegen staat bovenaan elke kaart, verwijderen is een icoonknop; GPG en de uitleg voor Bitbucket en Azure zijn ingeklapt. |
| Open issues op Dossiers (D48) | `features/dossiers/dossier-issues`, `issue-launch`, `dossier-issues-text` | Onder het vak en de activiteit, over de volle breedte: de lijst van de tab Repository, nieuwste eerst, met Assigned to me (de gebruiker van het token, via Across) en een filter. De laatste kolom zegt wat een agent ermee doet (de werkbak, aan de naam `issue-<n>`); Start agent opent het vak in de rij, met de beschrijving als opdracht en de issue rechts. Geeft de forge geen antwoord, dan blijft de lijst staan met een regel waarom. |
| Opmerkingen in het review-dossier (D49) | `features/review/local-review`, `features/dossiers/review-dossier` | Geen vinkjes: open eerst (oranje label en rand), afgehandeld eronder (groen). Per opmerking één knop (Mark addressed of Reopen) en een menu ⋯ (alleen deze sturen, op de forge zetten, weghalen); de voet zegt of hij verstuurd is en wat ervan werd. Versturen gaat met de knop in de balk (`sendHere` false), elders met de knop onder de lijst. Onderaan hooguit twee knoppen: groen Add to merge queue (`button--success`) met een pijltje voor direct mergen en weghalen, en blauw alleen als er iets te versturen is. |
| New agent (D50) | `features/worktrees/new-agent-dialog` | De opdracht met zijn hulpmiddelen op het vak (vragen eerst links, uitwerken en dicteren rechts), dan vier regels op één kolom labels: Branch (ingevuld met `agentName`, zoals op Dossiers), Run, Start in (een schakelaar van drie met een regel uitleg) en Model. Vragen eerst staat alleen uit als het niet kan, met de reden. De voet zegt welke branches er komen; een kruisje in de kop. |
| Meldingen (D51) | `core/state/toast-store`, `shared/ui/toast-viewport`, `shared/ui/held-toast`, `error-banner` (ook de fouten van de operatie- en bisectbalk en het conflictpaneel), sync-, stash-, health- en lfs-melding, `features/undo/undo-offer` | Alles rechtsonder: één kaart in vier tonen (rood, oranje, blauw, groen), de pagina klein boven de titel, het kruisje rechtsboven, de knoppen rechtsonder, de details ingeklapt met Copy. Een toestand van een pagina houdt zijn melding vast met `heldToast` (de knoppen gaan mee als template-portal); sluiten legt hem weg in de statusbalk (**! n**) tot de pagina hem loslaat. Die componenten tekenen zelf niets: ook in een test van één pagina staat de melding alleen in de `ToastStore` (lees hem met `testing/toasts.ts`). Het aanbod om ongedaan te maken is zo'n melding met een `key` per actie (een nieuwe actie is een nieuwe kaart) en een `timeout` van 30 s (de klok van de toast, die stilstaat bij hover); het kruisje vergeet het. Een actie die zelf iets te melden heeft, zet dat met `UndoStore.mark` en `announce` in dat aanbod in plaats van in een tweede toast. |

### Bij een nieuw scherm

1. Is het een taak? Dan een dossier in de vijf vlakken, met vaste stappen en een plek in de werkbak.
2. Is het iets om op te zoeken? Dan een pagina in `LOOKUPS`; alleen als hij even vaak nodig is als de vaste tabs wordt het een vaste tab.
3. Alleen tokens, de tonen en de tekstregels hierboven.
4. Wijkt het af, pas dan eerst dit document aan, daarna de code.
5. Nieuwe functie: ook een pagina of alinea in de gids (`site/`).

## Dossiers

Een dossier hoort bij een **taak** (een vraag van een agent, een conflict, ongecommit werk), niet bij een functie van git. Het beantwoordt vijf vragen: wat is dit en hoe ver is het, wat loop ik door, waar kijk ik nu naar, wat is het bewijs, wat beslis ik.

### De vijf vlakken

```
┌───────────────────────────────────────────────────────────────────────────┐
│ 1  ← Dossiers · [icoon] Titel                         ● ─ ● ─ ◉ ─ ○        │
│                 branch → basis · omvang                (de stappen)        │
├──────────────┬──────────────────────────────────────────┬─────────────────┤
│ 2  Volgorde  │ 3  Materiaal                             │ 4  Bewijs       │
│ 280–300 px   │ de rest                                  │ 300–330 px      │
├──────────────┴──────────────────────────────────────────┴─────────────────┤
│ 5  wat er nog openstaat, in één zin           [rustig] [tweede] [HOOFD →]  │
└───────────────────────────────────────────────────────────────────────────┘
```

| Vlak | Inhoud en regels |
|---|---|
| 1 Wat en waar | Terug naar Dossiers, icoon van de soort, titel, één regel met branch → basis en omvang (`4 files, +71 −2`), rechts de stappen. Minimaal 60 px. |
| 2 Volgorde | Wat je doorloopt (bestanden, conflicten, momenten, stappen van de agent), met voortgang ("2 of 4 read"). Onderaan los *What you asked*, als er een opdracht is. |
| 3 Materiaal | Het ene ding waar je nu naar kijkt. Opmerkingen van jou en Claude staan bij de regel waar ze over gaan. |
| 4 Bewijs | Bewijskaarten, zie hieronder. |
| 5 Beslissing | Links één zin, rechts de knoppen: hoofdactie uiterst rechts en gevuld, daarvoor gewone knoppen, daarvoor een rustige tekstknop (gevaarlijk in rood: *Reject…*, *Abort merge…*). Richtlijn: hoogstens drie. |

- Vlak 1 en 5 lopen over de hele breedte; 2, 3 en 4 zijn een rij met `flex-wrap`. Onder ongeveer 1100 px komt het bewijs onder het materiaal, onder ongeveer 800 px ook de volgorde erboven.
- Niets is `position: sticky` en niets rekent met `100vh`.
- Bouwstenen in `shared/dossier/`: `DossierLayout` (content projection `[dossierOrder]`, `[dossierMaterial]`, `[dossierEvidence]`, `[dossierDecision]`, `[dossierBadge]`; `backLink` null binnen een andere pagina), `DossierStepper`, `EvidenceCard`, `KIND_LOOK`.
- Wat een dossier toont, rekent een pure functie uit (`features/dossiers/*-evidence.ts`, `dossier-list.ts`, `restore-timeline.ts`); de component vult alleen de vlakken.

#### Vlak 4: bewijs

Kaarten met icoon, kop en één zin, eventueel een of twee kleine knoppen (`[evidenceActions]`). Volgorde: wat tegenhoudt eerst (danger, warning), dan accent, success, muted.

### Stappen

Elke soort heeft vaste stappen. Een stap is *done* (gevuld, vinkje), *current* (open cirkel in accent, vet label), *todo* (lege grijze cirkel) of *skipped* (gestippeld, met een `title` die zegt waarom, zoals "No test command"). Een stap wordt nooit weggelaten om de rij korter te maken: de gebruiker herkent de soort aan de rij (`shared/dossier/dossier-step.ts`).

### De soorten dossier

| Soort | Route | Toon | Stappen |
|---|---|---|---|
| Review | `/dossiers/review?worktree=<pad>` | success | Asked · Built · Tested · You review · Merged |
| Your work | `/dossiers/work` | accent | Changed · Staged · Committed · Pushed (op een eigen branch ook *In main*) |
| Conflict | `/dossiers/conflict` | danger | Started · Resolve · Finish |
| Question | `/dossiers/question?worktree=<pad>` | warning | Working · Asks you · Continues · You review |
| Get it back | `/dossiers/restore` | muted | Find · Compare · Restore |

De toon kleurt alleen het icoonvlak van de soort.

#### Review

Werk van een agent.

- **Volgorde:** bestanden in leesvolgorde, met "Outside the request" waar de agent buiten de opdracht ging.
- **Materiaal:** diff van het gekozen bestand met opmerkingen bij de regel; *Changed since last round* is een knop in de kop.
- **Bewijs:** conflicten, tests, Claude-review, agent-smells, buiten de opdracht, overlap met andere agents, wat de agent meldde; *More checks…* (commits, gerelateerde tests, mutatiecontrole, tweede agent die het probeert te breken).
- **Beslissing:** buiten de wachtrij *Remove… · Add to merge queue · Merge into main…*; in de wachtrij *Reject… · Send back to <agent>* (bij gefaalde tests of conflicten) *· Land in main…* (alleen als hij klaar is). Mergen en landen openen het merge-dossier voor bericht en grenzen.

#### Your work

Eigen wijzigingen in de werkmap.

- **Volgorde:** *In the commit* en *Not in the commit* (de bestandenlijst van Changes: aanvinken is stagen), voorgestelde commits (*Grouped*), *Kept out*; onderaan vlak 2 het commitpaneel, zonder eigen knop.
- **Materiaal:** titel en beschrijving van de commit, tabs per bestand, de diff.
- **Bewijs:** lopende bewerking, botsing met een agent, geheim dat buiten blijft, geparkeerd werk dat dezelfde bestanden raakt, tests, stand tegenover origin.
- **Beslissing:** met wijzigingen *Park everything… · Line by line in Changes · Commit to <branch>*. Anders *Push*; is alles gepusht maar niet in de basis: *Compare with main*, *Merge into main…* en/of een pull request maken of openen. Loopt er een bewerking: *Go to the operation*.

#### Conflict

Merge, rebase, cherry-pick of revert in de werkmap. Bij een rebase zegt de `title` van *Started* welke stap. De operatiebalk valt op deze pagina weg.

- **Volgorde:** conflictbestanden (opgelost, nu, nog), "N other files merged cleanly", onderaan *What each side wanted*.
- **Materiaal:** het conflictpaneel van Changes: elk conflict als kaart in het resultaat (Use main / Use incoming / Both / Edit by hand), het voorstel van Claude met waarom in de kaart, keuzes voor het hele bestand in het menu ⋯.
- **Bewijs:** wat nog openstaat, andere bestanden die klaar zijn, volgende stappen van een rebase, *Safe to try*.
- **Beslissing:** *Hand back to <agent>* (alleen bij een agent-branch) *· Abort …… · Skip this commit…* (rebase, cherry-pick, revert) *· Complete merge* of *Continue*, pas zonder conflicten. `git am` rondt je in de terminal af.

Een conflict in de wachtrij is geen eigen dossier: het opent het review-dossier, dat het zegt en *Send back* aanbiedt (rij in de werkbak: *Started · Resolve · Test · In main*).

#### Question

Een agent die wacht of vastzit.

- **Volgorde:** het plan van de agent met de stap waar hij wacht (`report_status` met `plan`/`step`, optioneel), zijn commits tot nu toe en jouw vraag uit de notities.
- **Materiaal:** de vraag groot, met uitleg; antwoorden als radiokaarten (`report_status` `options`, hoogstens vier) en *Something else* met tekstveld.
- **Bewijs:** wat de agent vond, wat er nog meer geraakt wordt, "Picks up right away".
- **Beslissing:** *Stop the agent…* (alleen als hij in een terminal van de app draait) *· Open in Worktrees · Send answer* of *Copy answer*.

#### Get it back

- **Volgorde:** één tijdlijn per dag van undo, snapshots en verloren commits uit de reflog, met filter en zoekveld.
- **Materiaal:** diff van nu naar toen; groen komt terug.
- **Bewijs:** wat terugzetten raakt, dat de huidige versie bewaard blijft, botsing met een agent, tests die het raken.
- **Beslissing:** *Open Lost & found · Copy old code · Restore <bestand> ·* de hoofdactie van het moment (*Undo this*, *Restore these files*, *Restore as a branch…*). Lost & found blijft voor de hele reflog en het terugspoelen van een worktree.

### De werkbak

Route `/dossiers` (`features/dossiers/dossiers-page`, lijst uit `dossier-list.ts`, alleen uit wat de stores al weten).

- **Your turn**, op hoeveel werk erop wacht: agent die vastzit, agent die iets vraagt, conflict, agent die klaar is (of in de wachtrij Ready/Failed), eigen werk (ongecommit, niet gepusht, open request, niet in de basis). Binnen een groep het oudste eerst. Bisect telt niet mee (eigen balk).
- Een rij is één knop: icoonvlak, titel, één regel uitleg, eventueel een waarschuwing ("Overlaps with …"), stappen als staafjes, hoe lang het al zo is.
- **Agents working · nothing to do yet**: bezig, of wachtend/testend in de wachtrij; *Open* gaat naar de agent.
- Rechts de rustige lijst **Look up** en gestippeld **Get something back**.
- Leeg: "Nothing needs you" met één zin over wat er loopt.
- Een klik op een melding van het besturingssysteem opent het dossier dat bij de stand van die agent hoort, anders Worktrees (`attentionTarget`).

### Look up

Wat geen taak is (`features/lookup/lookups.ts`). `pinned` staat altijd als tab (History, Worktrees, Changes, Repository); de rest (Branches, Parked work, Search, Browse files, Compare, Lost & found, Command log, plus *Get something back*) staat in het menu *Look up ▾* en opent als pagina met een tab naast de vaste. `everyday` bepaalt wat in de lijst van de werkbak staat. Geen zijpaneel boven een dossier.

### Fase 7

De navigatie zoals die sinds de dossiers is: de werkbak is het eerste scherm, de tab *Dossiers* telt wat op jou wacht, daarnaast de vaste tabs en *Look up ▾*. Settings, terminal, Claude-paneel, command palette, startscherm, update en gezondheid zijn geen dossiers; bisect en interactieve rebase zijn eigen werkstromen.

## Meldingen (toasts)

`ToastStore` (`core/state/toast-store.ts`) en `ToastViewport` (`shared/ui/toast-viewport.ts`), rechtsonder boven de statusbalk, boven CDK-overlays.

**De regel**

- **Toast** = een *gebeurtenis*: een klik die net lukte of mislukte, zonder knop om het op te lossen, niet aan een veld gebonden en niet in een dialoog die openblijft.
- **Blijft in de pagina** = een *toestand*: een lijst, diff of detail dat niet laadt; een fout in een veld, formulier of open dialoog; een fout met een knop die het oplost (Ask Claude, Stash and retry, Sign in again, Fix identity); een lopende bewerking of conflict.
- In een dialoog: gelukt, dan sluit hij en zegt een succes-toast het; mislukt, dan blijft de fout in de dialoog.
- Deelt een laadfout het signaal met de fout van een klik, splits ze.
- Kopiëren met een knop of menu-item meldt zich; kopiëren in merge-editor, terminal of tekstmenu is stil, net als een knop die zijn label in "Copied" verandert.

**Gedrag:** succes verdwijnt na 5 s, een fout blijft tot je hem sluit. Hoogstens 4; dezelfde melding staat er één keer. De klok pauzeert bij hover, focus en een venster op de achtergrond. F8 focust de meldingen, Esc sluit.

**Gebruik**

- `failure(error, title?)`: backendfout via `describeError`, de uitvoer van git of de forge als `detail`.
- `success()`, `error()`, `outcome({ message, failed })`, `attempt(task, title?)` (geeft `null` bij een fout).
- `CopyText.copy(text, what)` (`shared/ui/copy-text.ts`).
- `new ActionState(inject(ToastStore))`: een store stuurt zijn actiefouten naar een toast.
- Tests: `lastErrorToast()`, `lastErrorText()`, `lastSuccessText()`, `successToasts()`, `messageOf(code)` uit `testing/toasts.ts`.

## Dicteren

Spraak naar tekst op de machine zelf met whisper.cpp; de audio verlaat de computer niet. Alleen Windows x64 met venster; elders is er geen knop.

| Laag | Waar | Wat |
|---|---|---|
| Opname | `core/voice/microphone.ts` | `getUserMedia` (mono, echo- en ruisonderdrukking), `MediaRecorder`, `decodeAudioData` op 16 kHz |
| Voorbewerking | `core/voice/wav.ts` | stiltecontrole op de piek (`SILENCE_PEAK = 0.01`), 16-bit mono WAV, base64 |
| Orkestratie | `core/state/dictation-store.ts` | één opname tegelijk, de eigenaar krijgt de tekst, stopt vanzelf na 240 s |
| Knop | `shared/ui/dictate-button.ts` | microfoon plus chips voor taal en model; in commitpaneel, assistent, terminals en New agent |
| Service | `internal/services/voice.go` | foutcodes, status, installeren |
| Engine | `internal/voice/voice.go` | `whisper-cli` b5907 (CPU) als los programma, geen cgo |

- **Installeren** pas na bevestiging, in de map `voice` naast de instellingen, met vaste SHA-256: programma 9 MB plus model.
- **Model:** *fast* = `ggml-small-q5_1` (190 MB, standaard); *best* = `ggml-large-v3-turbo-q5_0` (574 MB, ruim twee keer minder woordfouten op spontane zinnen, ongeveer vier keer trager).
- **Taal:** `nl` (standaard), `en`, `auto`; `auto` is trager en leest korte opnames soms als Duits of Afrikaans. Taal en model staan in `localStorage` en gelden op het moment van stoppen.
- **Aanroep:** `-m <model> -f <wav> -l <taal> -nt -np -t <threads> --prompt <prompt>`, time-out 2 minuten, opname hoogstens 10 MB, bestandsnamen relatief aan de map (accenten in gebruikersnamen).
- **Prompt:** `PromptFor(language)`: bij `nl` Nederlandse zinnen met de Engelse git-termen erin, anders een Engelse lijst. Termen in zinnen werken beter dan in een rij; blijf onder ongeveer 224 tokens.
- **Nabewerking (`Clean`):** haalt `[BLANK_AUDIO]` e.d. weg en verbetert `misheard` ("beleem" → "blame", "revioven" → "reviewen"). Alleen woorden die niets anders kunnen zijn; "stage" en "tag" niet.
- **Eerste woord:** een net geopende microfoon levert eerst digitale stilte. Daarom opent `warmUp` hem bij hover of focus (sluit na 8 s; Windows toont dan de microfoonindicator) en wacht `start` tot er signaal is (hoogstens 800 ms).
- In een terminal wordt de tekst getypt zonder Enter.

**Zelf meten.** Start de app vanuit een venster waarin `GIT_CLIENT_MX_VOICE_KEEP` op een map staat (zonder die variabele wordt niets bewaard). Elk dictaat geeft een `.wav` en `.txt`; verbeter de `.txt` naar wat je zei en draai:

```powershell
$env:VOICE_EVAL_SAMPLES = "C:\voice-samples"
go test ./internal/voice -run TestEvaluateRecognition -v -timeout 12m
```

`VOICE_EVAL_ONLY=<tekst>` beperkt de varianten, `VOICE_EVAL_ENGINE` wijst naar een andere map met programma en model; varianten staan in `evalVariants` (`eval_test.go`). Wijzig prompt of model alleen na een meting, bij voorkeur met zinnen waarvan de woorden niet in de prompt staan.
