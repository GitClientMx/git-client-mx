# Ontwikkelen en beheren

Voor wie aan git-client-mx werkt of hem zelf bouwt en uitrolt. Wat de app doet, staat in de
[README](../README.md); het plan en de mijlpalen in [PLAN.md](PLAN.md) en [ROADMAP.md](ROADMAP.md).
De interface is Engels, ook wat Claude in de app zegt; het commentaar in de code en deze
documentatie zijn Nederlands.

Hoe de interface eruitziet en waarom: [ONTWERPTAAL.md](ONTWERPTAAL.md) (filosofie, layout, look and
feel) en [ONTWERP-DOSSIERS.md](ONTWERP-DOSSIERS.md) (de dossiers in detail).

## Nodig

- Go 1.26 of nieuwer, Node.js 24 met npm, git 2.40 of nieuwer
- `wails3` v3.1.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- `golangci-lint` v2, voor `wails3 task lint`

## Commando's

| Commando | Wat het doet |
|---|---|
| `wails3 dev` | App met live reload: Go wordt herbouwd bij wijzigingen, de frontend draait op `ng serve` (poort 9245) |
| `wails3 build` | Productiebuild naar `bin/git-client-mx.exe` |
| `wails3 task test` | Go-tests in WSL (ruim een halve minuut), de Windows-specifieke pakketten `credstore` en `trash` op Windows, en Vitest. Samen ongeveer een minuut; vereist WSL |
| `wails3 task test:windows` | Alle Go-tests (`internal/...`) native op Windows; traag (14 minuten of meer), voor als je iets Windows-specifieks raakte |
| `wails3 task test:changed` | Alleen de tests die door je wijzigingen geraakt kunnen zijn |
| `wails3 task lint` | `golangci-lint` en ESLint |
| `npm run lint` (in `frontend`) | ESLint, maar overgeslagen als niets in de frontend veranderd is sinds de laatste geslaagde run (de sleutel is een hash over alle bestanden; zie [de metingen van de wachtrij](ISSUE-MERGE-WACHTRIJ-SNELHEID.md)). `npm run lint:force` draait altijd, `npm run lint -- <bestand>` draait ESLint op dat bestand |
| `npm run screenshots` (in `frontend`) | Maakt de screenshots in `docs/screenshots` opnieuw, van een verzonnen demo-repository (na `npm run e2e:build`) |
| `npm run screenshots:guide` (in `frontend`) | Maakt de screenshots voor de handleiding in `site/src/assets/screenshots`: dezelfde demo, plus een repository midden in een bisect en een met verloren commits. Raakt de README-screenshots niet aan |
| `wails3 task run:server` | De app als gewone webserver op http://localhost:8080, met werkende bindings; bedoeld voor E2E-tests |

`wails3 task build:frontend` genereert eerst de bindings in `frontend/bindings` en bouwt dan de
frontend naar `frontend/dist`, die Go embedt.

De tests van `internal/services`, `internal/git` en `internal/mcp` starten samen duizenden
git-processen. Op Windows kost elk proces tientallen milliseconden; na elkaar duurde alleen
`internal/services` daar al ruim zeven minuten, op Linux veertien seconden. Daarom lopen ze
parallel (`t.Parallel()`), en zet `TestMain` in elk van die pakketten één git-omgeving voor het hele
testproces: een eigen globale config, geen systeemconfig. `t.Setenv` kan niet samen met
`t.Parallel()`. Een test die de globale config verandert, roept `ownGlobalConfig` aan en loopt
daardoor niet parallel; schrijft een parallelle test er toch in, dan faalt het pakket na afloop.

**Fuzz-tests.** `internal/git/fuzz_test.go` heeft voor elke parser van git-uitvoer (status, diff, blame, log, reflog,
worktrees, numstat, en zo verder) een fuzz-doel, met echte voorbeelden en vreemde bestandsnamen als zaad. `go test` draait
alleen die zaden, zodat CI ze als gewone tests meeneemt. Zelf fuzzen, een doel tegelijk:

```
go test ./internal/git -run '^$' -fuzz '^FuzzParseStatus$' -fuzztime 60s
```

Vindt Go een invoer die paniekt of een regel uit het doel breekt, dan komt die als bestand in
`internal/git/testdata/fuzz/<doel>/` en faalt `go test` er voortaan op. Repareer de parser, schrijf een gewone test met
die invoer (zoals `TestParseStatusRefuses…`), en verwijder de map weer, want de gewone test dekt hem dan. De eerste
ronde (12 s per doel) vond vier fouten: `ParseStatus` paniekte op een `?`-record zonder pad en op een lege XY-code,
`parseBlame` op een regel vóór de eerste kop, en `parseNumstat` op een afgekapte hernoeming.

Het icon staat als vector in `build/appicon.svg`. `npm run icon` (in `frontend`) rendert daaruit
`build/appicon.png` en `frontend/public/favicon.ico`. De volgende `wails3 build` maakt van de PNG
het Windows- en het macOS-icon, of meteen met `wails3 task common:generate:icons`. Het ontwerp en de
concepten staan in [docs/icon](icon/ONTWERP.md).

## CI

Forgejo Actions op de eigen Forgejo: [.forgejo/workflows/ci.yml](../.forgejo/workflows/ci.yml). Bij
elke push en pull request, behalve als alleen documentatie verandert, en met de hand via Run workflow:

- **Go**: de tests op Linux zonder cgo (`-tags purego`: de Linux-backend van Wails laadt GTK pas
  bij het starten), `golangci-lint` voor Linux en voor Windows, en een Windows-build.
- **Frontend**: `npm ci`, ESLint, Vitest en de productiebuild met de budgetten.
- **End-to-end**: de Playwright-tests hieronder, in de headless shell van Chromium.
- **Prestaties** (`bench`): alleen op `main` of met de hand, zie [Prestatiemeting](#prestatiemeting).

`origin` is de eigen Forgejo (`ssh://git@forgejo.thuisserver.local:2222/Martijn/git-client-mx.git`).
Die zet elke push met een push mirror door naar Codeberg (remote `codeberg`). Push dus altijd naar
`origin` en nooit rechtstreeks naar Codeberg: de mirror pusht geforceerd en haalt weg wat op Forgejo
ontbreekt.

De app staat ook op GitHub (`github.com/GitClientMx/git-client-mx`, remote `github`). Daar gaat het zoals bij
Codeberg: niet bij elke push, maar na een release. `task sync` (of `bash scripts/sync-remotes.sh`) pusht `main` en
de tags naar `codeberg` en `github`, `task sync -- github` alleen naar GitHub. Het forceert nooit en pusht geen
agent-branches. De remote komt op een nieuwe computer met
`git remote add github https://github.com/GitClientMx/git-client-mx.git`; bij de eerste push vraagt de Git Credential
Manager om aan te melden bij GitHub.

De jobs draaien op de runner `knorretje` op de thuisserver, elk in `node:24-trixie`, met een
gedeeld volume voor de downloads van npm en zonder actions/cache. Niet in het standaardimage van de
runner (`node:24-bookworm`): daar zit git 2.39 in, en de app vraagt minstens 2.40. De runner staat in
docker-desktop-mx (`ci/forgejo-runner/compose.yaml`), is aangemeld voor de hele server en draait drie
jobs tegelijk. Op Codeberg slaan
de jobs zich over (`if: github.server_url != 'https://codeberg.org'`). Tot 23-11-2026 draaide alles
op Codeberg (`codeberg-medium`), maar daar wachtte een push te lang. De thuisserver gaat om 21.00
uur uit; dan wacht een push tot de volgende dag.

Secrets op de eigen Forgejo (per repository, of één keer per gebruiker voor alle repositories):

- `ACCESS_TOKEN`: een token van Codeberg met `read:user` en `write:repository`, voor de release en
  de handleiding.
- `GH_ACCESS_TOKEN`: een token van GitHub voor de release op GitHub. Een fine-grained token met alleen
  `GitClientMx/git-client-mx` en "Contents: Read and write" volstaat. De naam begint niet met `GITHUB_`,
  want Forgejo weigert zulke secrets. Zonder dit secret slaat de release GitHub over, met een waarschuwing.
- `SIGN_PFX_BASE64` en `SIGN_PFX_PASSWORD`: alleen om te ondertekenen, zie hieronder.

## Prestatiemeting

Go-benchmarks voor `Log`, `Status` en de graph staan in `internal/git/bench_test.go`. Ze draaien op een
testrepository van 100.000 commits (elke 50e is een merge van een zijtak, 1000 bestanden in de werkmap) die
`git fast-import` in een paar seconden genereert, eenmaal, in `~/.cache/git-client-mx/bench/` en dus niet in de
repo. `GITMX_BENCH_COMMITS` kiest een ander aantal (alleen om te proberen).

```
scripts/bench.sh              # meten in WSL en vergelijken met de basislijn
scripts/bench.sh --no-check   # alleen meten; de cijfers staan in bin/bench.txt
node scripts/bench-check.mjs bin/bench.txt --update   # basislijn vervangen door deze run
```

`scripts/bench-baseline.json` is de basislijn. De CI-job `bench` (alleen op `main` en met Run workflow) draait
hetzelfde en faalt als een benchmark meer dan 3x zo traag is als de basislijn: ruim, omdat de runner en deze
machine niet gelijk zijn. Het gaat om een duidelijke verslechtering, niet om procenten. Werk de basislijn bij
na een bewuste verandering, of als de eerste run op de runner structureel anders uitkomt.

Cijfers uit een run in WSL (Ubuntu 24.04, git 2.43, AMD Ryzen 7 8840U, 100.000 commits, gemiddelde van 3 runs):

| Benchmark | Tijd | Opmerking |
| --- | --- | --- |
| `Log/pagina-eerste` (500 commits) | 350 ms | `--date-order` laat git de hele geschiedenis doorlopen |
| `Log/pagina-diep` (500 commits, na 50.000) | 365 ms | vrijwel gelijk aan de eerste pagina |
| `Log/alles` (100.000 commits) | 701 ms | 228 MB aan toewijzingen |
| `Status/schoon` | 9,9 ms | |
| `Status/wijzigingen` (50 gewijzigd, 50 nieuw) | 9,7 ms | |
| `Graph` (100.000 rijen) | 14,7 ms | 414.000 toewijzingen |

Wat dit zegt: de graph is geen knelpunt, en de eerste pagina van de log kost op een grote repository
350 ms, bijna helemaal door `--date-order`. Wil iemand dat sneller maken, dan is dat de plek.

## De handleiding

De gebruikershandleiding (Engels) staat in `site/`, gebouwd met Astro Starlight; het plan erachter
is [PLAN-HANDLEIDING-WEBSITE.md](PLAN-HANDLEIDING-WEBSITE.md). Lokaal: `npm install` en `npm run dev`
in `site`, en daarna http://localhost:4321/git-client-mx/. `npm run build` controleert ook elke
interne link.

Publiceren doet [.forgejo/workflows/site.yml](../.forgejo/workflows/site.yml) op
https://martijnschimmel.codeberg.page/git-client-mx/. Een push naar `main` die `site/` raakt bouwt op
de eigen runner (zie CI hierboven) en publiceert met `git-pages-cli` (vaste versie, gecontroleerd op
SHA-256); een pull request bouwt alleen. Er is geen `pages`-branch en geen webhook nodig. Omdat de
workflow niet op Codeberg draait, gebruikt hij het secret `ACCESS_TOKEN` in plaats van de token van
de workflow. De git-pages-action zelf werkt op deze runner niet: als Docker-action botst hij met de
`--add-host` uit de runnerconfig.
Dat is de huidige methode (git-pages); de oude Pages Server v2 krijgen nieuwe gebruikers niet meer.
De site draait onder het subpad `/git-client-mx/`, dus de pagina's linken relatief.

Met de hand publiceren: **Run workflow** op `main` in Forgejo, of push een wijziging in `site/`.

Een eigen domein kan later: dan krijgt de workflow een `site:` met dat domein en moet de eerste keer
`server: codeberg.page` meegegeven worden (zie de
[Codeberg-documentatie](https://docs.codeberg.org/codeberg-pages/forgejo-actions/)). Dan vervalt ook
het subpad, en daarmee de `base` in `site/astro.config.mjs`.

## End-to-end-tests

Playwright tegen de app in de servermodus, in `frontend/e2e`. Elke test maakt een eigen
repository in een tijdelijke map en opent die zoals de app na een herstart de tabs terugzet. De
server krijgt een eigen git-config en eigen instellingen, met één voorbeeldrepository in de
recente lijst voor de test van het startscherm.

```bash
cd frontend && npm run e2e:build && npm run e2e
```

`e2e:build` bouwt de frontend en `bin/git-client-mx-server(.exe)` (`go build -tags server`); daarna
is `npm run e2e` genoeg zolang er alleen aan de tests iets verandert. Op Windows draaien ze in de
geïnstalleerde Edge, elders in Chromium (`npx playwright install chromium`). De repositories en
instellingen van de laatste run blijven in `git-client-mx-e2e` in de tijdelijke map staan om na
te kijken. Instelbaar met `GCMX_E2E_PORT` (standaard 9877), `GCMX_E2E_CHANNEL` (een andere
browser, bijvoorbeeld `chrome`) en `GCMX_E2E_ROOT` (een andere werkmap).

## Releases en updates

Een tag `v*` (bijvoorbeeld `v0.2.0`) maakt via [.forgejo/workflows/release.yml](../.forgejo/workflows/release.yml)
een release op Codeberg en GitHub met de Windows-installer en `SHA256SUMS`:

```bash
git tag v0.2.0 && git push origin v0.2.0
```

De installer bouwt één keer, op de eigen runner. Dan komt de release op de eigen Forgejo (met de
token van de job), daarna dezelfde bestanden en notes op Codeberg (met `ACCESS_TOKEN`; een fout
token valt al voor de build op) en als laatste op GitHub (met `GH_ACCESS_TOKEN`, via
[build/release/publish-github.sh](../build/release/publish-github.sh)). Alle drie met
[build/release/publish.sh](../build/release/publish.sh), dat GitHub herkent aan `https://github.com`:
eerst als concept, dan de bestanden, dan zichtbaar, zodat de app nooit een release zonder installer
ziet. Een release die al bestaat, vult het script alleen aan (ontbrekende bestanden, lege notes), dus
een run kan altijd opnieuw, ook een die halverwege stukliep: een concept dat achterbleef, wordt dan alsnog
zichtbaar. Voor Codeberg en GitHub wacht de job tot de tag daar staat (hoogstens tien minuten): via de push
mirror, of zolang die er niet is met `task sync`, dat `main` en de tags naar beide pusht. Draai dat dus
direct na het pushen van de tag. CI draait niet op een tag; tag dus een commit die op `main` groen is.

GitHub is een extra plek om te downloaden: de app zoekt nog steeds alleen op Codeberg naar updates. Is er geen
secret `GH_ACCESS_TOKEN`, dan slaat de job GitHub over met een waarschuwing en blijft de release op Forgejo en
Codeberg gewoon slagen. Op GitHub staat een tagregel (Settings > Rules > Rulesets, "Beschermde release-tags (v*)"):
alleen de eigenaar (repositoryrol Admin) mag `v*`-tags maken, verschuiven of verwijderen, net als de beschermde tags
op de andere servers. Wie een tag kan pushen, kan de secrets van de workflow laten uitlezen. De eigenaar pusht
gewoon door, GitHub meldt dan "Bypassed rule violations". Dat is geen fout.

**Run workflow** op Release:

- zonder tag: een proefbuild (versie 0.0.0), 7 dagen als artifact, zonder release;
- met een tag: een release die al op Codeberg staat ook op de eigen Forgejo en op GitHub zetten, met
  dezelfde bestanden (gecontroleerd met `SHA256SUMS`), en lege notes aan alle kanten invullen. Zo kwam
  v0.21.0 op de eigen Forgejo; die werd nog met de vorige workflow alleen op Codeberg uitgebracht, met
  lege notes. Zo komen ook de oudere releases op GitHub: eerst `task sync`, dan Run workflow met de tag.

- **Installer**: NSIS (`build/windows/nsis/project.nsi`), per gebruiker in
  `%LOCALAPPDATA%\Programs\Git Client MX`, zonder UAC. Met snelkoppelingen, een uninstaller en
  op de laatste pagina de app starten. De versie komt uit de tag.
- **Updates**: alleen een build uit zo'n release zoekt naar updates (de workflow geeft de bron mee
  met `-X main.updateSource`); een eigen build niet. De app vraagt de nieuwste release op bij
  Codeberg, een halve minuut na het starten en daarna elke dag. Is er een nieuwere, dan staat dat
  in de statusbalk. **Update** haalt de installer op, controleert `SHA256SUMS` met de ed25519-handtekening
  (`SHA256SUMS.sig`, publieke sleutel via `-X main.updateKey`) en de installer daarmee, start hem
  en sluit de app. Redirects blijven op dezelfde host over https. De sleutels maak je met
  `go run ./build/release/sumsign -generate`: `UPDATE_SIGN_KEY` is een secret, `UPDATE_PUBLIC_KEY` een variabele.
  Zonder die sleutel zoekt een build niet naar updates. Vanzelf zoeken kan uit bij **Settings**; met de hand zoeken (**Check now**) kan daar ook.
- **Ondertekenen**: alleen als de repository de secrets `SIGN_PFX_BASE64` (een
  code-signing-certificaat als .pfx, in base64) en `SIGN_PFX_PASSWORD` heeft. Dan ondertekent
  `build/windows/sign.sh` (osslsigncode) de exe, de installer en de uninstaller. Zonder
  certificaat is de release niet ondertekend en waarschuwt Windows SmartScreen bij het installeren.
- **Updatebron**: vast `codeberg.org/MartijnSchimmel/git-client-mx`, niet de server waar de workflow
  draait. De eigen Forgejo is van buitenaf niet te bereiken.
- **Release-notes** (`internal/releasenotes`, aangeroepen als `go run ./cmd/release-notes -previous
  v0.10.0 -ref main`, dus ook lokaal te proberen; met `-agent-notes` staat onder elk item `Why: <vraag>` uit
  `refs/notes/agents`, alleen de vraag, hoogstens 3 per item en 200 tekens; `build/release/notes.sh` geeft de vlag mee als
  `git fetch origin refs/notes/agents` slaagt, dus alleen als de maker bij Release… koos om ze te delen): wat er veranderd is sinds de vorige tag, langs de
  eerste-ouder-lijn. Een gewone commit geeft zijn onderwerp. Een merge met een reden in het
  onderwerp (`Merge branch 'agent/x': <reden>`, zoals het dossier van de cockpit die maakt) geeft die
  reden, met de eerste vrije alinea van het bericht als die een verhaal is en niet het sjabloon
  (`Why:`, `Agent reported`, `Commits (`) en niet langer dan 300 tekens. Een merge zonder reden
  (`Merge branch 'claude/x-940b3e'`) zegt niets, dus geeft hij de commits die hij binnenbracht
  (`M^1..M`, zonder merges). Ook `Merge main in …` is zo'n merge en valt niet weg: heeft iemand
  intussen rechtstreeks op main gecommit, dan brengt die merge precies die commits mee, en na een
  fast-forward zijn ze alleen via die tweede ouder te bereiken. Wat al via de eerste ouder bereikbaar
  is, telt niet mee, dus geen commit staat er twee keer in. Zonder merges met een reden is het
  dezelfde lijst als `git log --no-merges`, alleen per merge gegroepeerd. Faalt het commando, dan
  gaat de release door met een verwijzing in plaats van de notes.

## Omgevingsvariabelen

| Variabele | Waarvoor |
|---|---|
| `GIT_CLIENT_MX_SETTINGS` | Ander instellingenbestand dan `%APPDATA%\git-client-mx\settings.json`, bijvoorbeeld voor E2E met een eigen recente lijst |
| `GIT_CLIENT_MX_TRASH_TEST=1` | Draait ook de test die echt een bestand in de prullenbak zet |
| `GIT_CLIENT_MX_CREDENTIAL_TEST=1` | Draait ook de test die echt een referentie in Windows Referentiebeheer zet (met een eigen voorvoegsel) en weer verwijdert |
| `GIT_CLIENT_MX_ASKPASS_EXE` | Pad naar `bin/git-client-mx.exe`: test askpass met de echte app-binary in plaats van de test-binary |
| `GIT_CLIENT_MX_MCP_TOKEN` | Alleen in de servermodus: een vast token voor het MCP-endpoint, want daar is geen klembord om de configuratie op te zetten |

`GIT_CLIENT_MX_ASKPASS_ADDR` en `GIT_CLIENT_MX_ASKPASS_TOKEN` zet de app zelf, alleen voor de
git-processen die hij start. Staan ze in de omgeving, dan gedraagt de binary zich als
askpass-helper in plaats van de app te openen. Net zo zet de app bij een interactieve rebase
`GIT_CLIENT_MX_REBASE_PLAN` en `GIT_CLIENT_MX_REBASE_DIR`; start git de binary dan met
`--git-client-mx-sequence-editor` of `--git-client-mx-editor`, dan schrijft hij de todo-lijst of
een bericht en stopt (zie Interactieve rebase).

## Clone en nieuwe repository

Op het startscherm, in het repositorymenu in de top bar en in de command palette staan naast
**Open repository…** ook **Clone repository…** en **New repository…** (`CloneService`). Allebei
vragen een **Location** (een bestaande map, met de mapkiezer of getypt) en de naam van de nieuwe
map daarin. De locatie onthoudt de app voor de volgende keer; de eerste keer staat de map van de
laatst geopende repository er.

- **Clone**: een adres van elke forge (`https://…`, `ssh://…`, `git@host:pad`) of een lokaal pad.
  De mapnaam volgt het adres zoals git hem afleidt (`…/repo.git` wordt `repo`) tot je hem zelf
  verandert. De app start `git clone --progress -- <url> <map>`: het adres is een los argument na
  `--`, nooit een optie en nooit via een shell. De voortgang komt als `sync:progress` met operatie
  `clone`, zoals bij Fetch, en **Cancel clone** stopt git. Aanmelden gaat zoals bij fetch: de
  credential helper (de GCM met zijn eigen venster), anders de askpass-dialoog. Weigert een
  HTTPS-host de login, dan vergeet **Sign in again** die login en kloont opnieuw. **Include
  submodules** (standaard aan) voegt `--recurse-submodules` toe, met `-c protocol.ext.allow=never`
  ervoor; zie *Submodules en LFS*.
- **New repository**: `git init` met een eerste branch naar keuze; vooraf ingevuld is
  `init.defaultBranch` uit de config, of `main`. Een bestaande map mag, met de bestanden die erin
  staan (er wordt niets gecommit); een map die al een repository is niet (`already_repository`).

Een clone komt alleen in een map die nog niet bestaat of leeg is; anders weigert de app met
`destination_exists`, zonder iets aan te raken. Mislukt of breekt een clone af, dan haalt de app
alleen weg wat hij zelf maakte: de nieuwe map, of (stond er al een lege) wat erin kwam. Een
afgebroken git kan op Windows nog even een bestand openhouden; de app probeert het daarom tot tien
seconden opnieuw. Lukt het dan nog niet, dan zegt de fout welke map er nog staat. Daarna opent de
app de nieuwe repository als tab, en staat hij in de recente lijst.

Meldingen die git bij elke remote kan geven, krijgen een eigen code, ook bij fetch, pull en push:
`host_unknown` (de host is niet te vinden), `remote_not_found` (geen repository op het adres, of
geen toegang; zo melden forges ook een privérepository) en `remote_unreachable` (de host is bekend,
maar de server antwoordt niet: hij staat uit, of er is geen netwerk; `remote` in de fout is de host).

Vanzelf ophalen (`SyncService.FetchInBackground`) haalt elke remote apart op, met de remotes die
`fetch --all` ook zou nemen (zonder `skipFetchAll`). Een remote met `remote_unreachable` of
`host_unknown` is geen fout maar komt in `BackgroundFetch.Offline`; de statusbalk zegt dan
"origin offline", en de andere remotes worden gewoon opgehaald. Zo geeft een thuisserver die 's
nachts uit staat geen foutmelding, en ook geen `Binding call failed` in het log.

## Repository health

In het repositorymenu en in de command palette: **Repository health…** (`HealthService`, de
Windows-dokter van roadmap 31). De dialoog (`features/health/health-view.ts`) laadt pas bij het
openen: `checkHealth` in `health-dialog.ts` doet een dynamische `import()`, want het menu en de
palette zitten in de eerste bundel. Eén controle van de paden in de index, met per bevinding uitleg in
gewone taal en, waar het kan, een oplossing. De controles gaan over de inhoud van de repository en
lopen op elk platform: een Linux-gebruiker met `aux.txt` breekt het voor zijn Windows-collega's.
Alleen de padlengte hangt af van waar de werkmap staat.

- **Hoe:** één `git ls-files -z --stage --eol`, en één `git cat-file --batch-check` met alle
  blob-hashes op stdin voor de groottes; nooit een git-proces per bestand. `ls-files --format` met
  `%(objectsize)` kan pas sinds git 2.42, en `--format` had tot 2.41 een fout in `%(path)`; de app
  ondersteunt 2.40. Met `GIT_NO_LAZY_FETCH=1` haalt git in een partial clone geen ontbrekende
  blobs op (git 2.44 en later; ouder negeert het). `--eol` leest wel elke blob en elk bestand in de
  werkmap helemaal: met veel grote bestanden duurt de controle langer.
- **Te lange paden:** een bestand boven 259 tekens (MAX_PATH min de NUL) of een map boven 247
  (Windows houdt bij het maken van een map ruimte voor een 8.3-naam), in UTF-16 geteld zoals
  Windows, met de werkmap ervoor. Op een ander platform meet de app vanaf `C:\<naam>`, de kortste
  plek waar een Windows-collega hem kan klonen. Van een te lange map noemt hij alleen de bovenste.
  **Turn on long paths** zet `core.longpaths=true` in de config van de repository (`--local`),
  nooit globaal, en alleen op Windows; staat hij al aan, dan is het een opmerking (Verkenner en
  andere programma's kunnen nog struikelen).
  Ongedaan maken: zowel dit als **Write .gitattributes** legt een `undoRecord` vast
  (`UndoLongPaths`, `UndoGitattributes`). Dat bewaart de waarde of inhoud van ervoor (`Before`,
  `Text`, `Existed`) en wat de app schreef (`After`; bij `.gitattributes` de sha256 van de inhoud).
  `UndoService.blocked` weigert als dat intussen anders is (`config_changed`, `file_changed`);
  `core.longpaths` krijgt geen record als hij al aan stond.
- **Hoofdletters:** namen van bestanden en mappen die in hoofdletters gelijk zijn, zoals NTFS
  vergelijkt. Een map eindigt op `/`; botsende mappen binnen een botsende map volgen uit de
  bovenste en staan er niet apart in, botsende bestanden wel. Alleen melden: welke naam de goede is,
  weet de app niet.
- **Namen die Windows niet toestaat:** zoals `is_valid_win32_path` van Git for Windows: `con`,
  `prn`, `aux`, `nul`, `com1`–`com9` en `lpt1`–`lpt9` (ook met ¹, ² of ³, en `conin$` en
  `conout$`), in elke combinatie van hoofdletters en ook met een extensie (`aux.txt`); namen die op
  een punt of spatie eindigen; en `<>:"\|?*` of stuurtekens. Per pad de eerste foute naam, en een
  foute map één keer. Alleen melden.
- **Regeleinden:** een tekstbestand zonder regel in `.gitattributes` (leeg `attr/` bij `--eol`)
  hangt af van `core.autocrlf` van wie commit; de dialoog toont die waarde met de scope. Bestanden
  die met CRLF of gemengd in de index staan (`i/crlf`, `i/mixed`, behalve met `-text`) staan in
  een lijst. Het voorstel zet `* text=auto` vooraan en de bestaande regels erna (bij twee regels
  wint de laatste), met `*.sh text eol=lf` en `*.bat`/`*.cmd text eol=crlf` alleen als die
  extensies voorkomen, in het regeleinde dat het bestand al had. **Write .gitattributes** kan pas
  na **Review .gitattributes…**, en weigert als het bestand intussen veranderde (`health_stale`;
  de dialoog controleert dan opnieuw) of geen gewoon bestand is (een link volgt de app niet).
  Committen doet de gebruiker. Voor wat al met CRLF in de repository staat is er **Renormalize
  files…** (als elk tekstbestand een regel heeft en er CRLF in de index staat): na een
  bevestiging met uitleg `HealthService.Renormalize` → `Runner.Renormalize`, dat `git add
  --renormalize .` draait met `GIT_LITERAL_PATHSPECS=0` (anders is `.` een bestand met die naam;
  zie `LFSPull`) onder `acquire`, en het aantal paden telt waarvan de blob in de index veranderde
  (`ls-files --stage` ervoor en erna). `--renormalize` impliceert `-u`: alleen gevolgde bestanden,
  maar wijzigingen in de werkmap gaan mee naar de index. Met een conflict in de index weigert het
  (`conflict`, `ErrUnmergedIndex`), want `add` zou de markeringen als opgelost aanmerken. Geen
  Ongedaan maken-record: er verandert alleen de index, er wordt niets gecommit.
- **Unicode-normalisatie:** namen die alleen in NFC/NFD verschillen (`NormalizationCheck`, per
  groep met de vorm van elk pad: `composed`, `decomposed`, `mixed`). `golang.org/x/text` staat niet
  in go.mod; `health_unicode.go` ontleedt zelf met de tabel in `health_unicode_data.go` (gegenereerd
  met x/text/unicode/norm voor Latijn, Grieks en Cyrillisch en U+1E00 tot U+1FFF; zonder de twee
  tekens waarvan de ontleding een backtick is) plus een formule voor Hangul. Alleen paden met een
  teken buiten ASCII doen mee. Het kijkt naar de index (gelijk aan de boom van HEAD zolang er niets
  gestaged is). De groepsregels delen `collidingGroups` met de hoofdletters.
- **Automatisch bij openen:** `HealthService.AutoCheck` (afbreekbaar, 60 s, geen `acquire`) slaat
  een repository over met meer dan `AutoCheckMaxFiles` (50 000) paden; het aantal komt uit de kop
  van `.git/index`, zonder git te starten. De frontend (`HealthStore`, in `App` geïnjecteerd) start
  de controle 4 s na het openen, hooguit één keer per repository per sessie, breekt af bij
  wisselen of sluiten, en meldt alleen waarschuwingen (`HealthNotice` onder de top bar, met
  Review… en Dismiss). Een mislukte controle blijft stil.
- **Grote bestanden:** blobs boven 10 MB in de index, de grootste eerst, met of git ze binair
  vindt. Een bestand in Git LFS staat als klein pointer-bestand in de index en valt erbuiten.
  Alleen melden; de uitleg verwijst naar Git LFS: met git-lfs naar `git lfs track` en
  `git lfs migrate import`, zonder eerst naar installeren.
- **Git LFS:** of een `.gitattributes` `filter=lfs` zet en of `git lfs version` werkt (zie
  *Submodules en LFS*). LFS zonder git-lfs is iets om op te lossen.
- Elke lijst noemt hoogstens 200 paden (`MaxHealthPaths`), met het totaal erbij.

In de tests komen lastige namen met `git update-index --add --cacheinfo` (na
`git hash-object -w --stdin`) en `-c core.protectNTFS=false` in de index, zonder bestand op
schijf; zo werkt het op Windows én Linux. Een pad dat met een letter en `:` begint, weigert Git for
Windows altijd (een stationsletter); gebruik `x/a:b`.

## Submodules en LFS

Roadmap 39. Alles zonder dat git-lfs geïnstalleerd hoeft te zijn, en zonder geneste submodules:
die zie je als je een submodule als eigen tab opent.

- **De lijst** (`SubmoduleService.List`, `git.Runner.Submodules`): de submodules uit `.gitmodules`
  in de werkmap. Zonder `.gitmodules` draait er geen git. Anders `git config -f .gitmodules
  --get-regexp` en `git config --get-regexp` (de URL na `submodule init` gaat voor), één
  `git ls-files --stage` op de paden (de vastgelegde commit, modus 160000, en stages 1-3 voor een
  conflict) en één `git status --porcelain=v2 --ignore-submodules=none` op de paden: de vlaggen
  `S<c><m><u>` zeggen of hij op een andere commit staat, gewijzigde of nieuwe bestanden heeft. Alleen
  bij `c` vraagt de app de HEAD van de submodule op (`rev-parse`). Uitgecheckt is: er staat een
  `.git` in de map. Toestanden: `uninitialized`, `clean`, `different` (andere commit), `modified`
  (eigen wijzigingen), `conflict`, `missing` (in `.gitmodules`, niet in de index). `nested` als de
  submodule zelf een `.gitmodules` heeft; `SubmoduleService.List` loopt daar dan in door (`tree`, tot
  `MaxSubmoduleDepth` = 4 niveaus en `MaxSubmodules` = 200), met `Parent` en `Depth`, en het pad vanaf de geopende
  root. Update, Sync en Range zoeken het pad in die boom en werken de submodule bij vanuit de repository waar hij in
  staat; Update zonder paden gaat niveau voor niveau. Een pad met `..`, `\` of `.git` erin telt niet mee (git
  weigert het ook).
- **Waar:** in Changes, als groep **Submodules** onder de gewijzigde bestanden, alleen als er
  submodules zijn (de lijst laadt lazy, met `@defer`). Daar zie je ze naast de wijziging die een
  submodule in de lijst geeft, en daar komt de vraag "bijwerken of committen?" op. Per submodule de
  toestand, de commits, **Initialize** of **Update**, en **Open** (als tab, via
  `RepositoryStore.open`); een rechtsklik ook pad en adres kopiëren. **Update all** werkt alle
  submodules bij. `SubmoduleStore` ververst de lijst na elke status (bij `repo:changed` en focus).
- **Initialize en Update** (`SubmoduleService.Update`): `git -c protocol.ext.allow=never submodule
  update --init --progress -- <paden>`, als synchronisatie: de voortgang en **Cancel** in de
  sync-balk (operatie `submodules`), een fout in de foutbalk, met **Sign in again** na een
  geweigerde login (askpass zoals bij fetch). Niet recursief. Vooraf controleert de app elk adres
  (`git.CheckSubmoduleURL`): toegestaan zijn HTTPS, HTTP, SSH, `git://`, `file://`, scp-stijl en
  paden (ook relatief); `ext::` en elke andere transport-helper (`<naam>::`), een onbekend schema
  (git zou `git-remote-<schema>` starten) en een host of adres dat met `-` begint, weigert hij met
  `unsafe_url` zonder git te starten. De lijst toont zo'n adres met de reden, en de knoppen staan
  uit. `-c protocol.ext.allow=never` geldt via `GIT_CONFIG_PARAMETERS` ook voor de git-processen
  die de submodule klonen, en ook bij **Include submodules** in de clone-dialoog: zelfs met
  `protocol.allow=always` in de config van de gebruiker voert git nooit een `ext::`-commando uit.
  Lokale paden weigert git zelf sinds 2.38.1 (`transport 'file' not allowed`); de app zet
  `protocol.file.allow` nergens aan.
- **In de status en de diff:** `FileStatus` heeft naast `submodule` de vlaggen `submoduleCommit`,
  `submoduleModified` en `submoduleUntracked`; de lijst toont het label **submodule**, zonder
  History en Blame. `ParseDiff` herkent een submodule aan modus 160000 in de kop, of aan een kop
  zonder `index`-regel met alleen `Subproject commit <hash>[-dirty]` (een submodule met alleen
  eigen wijzigingen); `FileDiff.submodule` heeft dan de commit ervoor en erna en `dirty`, en de
  hunks zijn leeg. Een submodule met alleen nieuwe bestanden heeft geen diff (git vergelijkt
  commits); Changes zegt dat dan. Boven de diff: **Update** en **Open as tab**.
- **De commits tussen oud en nieuw:** `SubmoduleService.Range(root, path, oldCommit, newCommit)`
  draait `RangeLog` in de werkmap van de submodule, in beide richtingen (`Added`: in nieuw en niet
  in oud, `Removed` andersom), hoogstens `SubmoduleRangeLimit` (50) per kant met `AddedMore` en
  `RemovedMore`. Alleen lezen, niets ophalen. Het pad moet een submodule van `root` zijn
  (`not_found`), de hashes geldig; is de submodule niet uitgecheckt (`git.Populated`) of kent hij
  een commit niet, dan is `Missing` gezet. `DiffSummary` laadt dit met een `resource`, en haalt
  `root` uit `RepositoryStore` (het diff-paneel staat op zeven plekken).
- **LFS in de diff:** `git.ParseLFSPointer` leest een pointer volgens de specificatie (`version`
  vooraan, de andere sleutels op alfabet, `oid sha256:<64 hex>`, `size`, hoogstens 1024 bytes; ook
  de oude `hawser`-versie, CRLF en zonder laatste regeleinde). Is elke kant van een diff met één
  hunk vanaf regel 1 een pointer, dan heeft `FileDiff.lfs` de oid en grootte ervoor en erna. Het
  diff-paneel toont dan **LFS object** met de groottes (lazy, `DiffSummary`), met **Show pointer
  text** voor de tekst; regels kiezen kan dan niet. Dat werkt overal waar een `FileDiff` komt:
  Changes, Historie, stashes en worktrees.
- **Of git-lfs er is** (`LFSService.Status`): `UsesLFS` leest de `.gitattributes` in de werkmap
  (`filter=lfs` buiten commentaar) en zoekt met `git grep --cached` in de geneste
  (`:(glob)**/.gitattributes`, het enige patroon als pathspec: `GIT_LITERAL_PATHSPECS=0` alleen
  voor die aanroep). `git lfs version` zegt of git-lfs er is. Wordt LFS gebruikt zonder git-lfs, dan
  staat in Changes een melding met uitleg en **Check again**; het gezondheidsrapport heeft een
  controle **Git LFS**.
- **LFS-locks** (`LFSService.Locks`, `Lock` en `Unlock`, `internal/git/lfs_locks.go`): in Changes een
  groep **LFS locks** onder Submodules, alleen als de repository LFS gebruikt en git-lfs er is. Per
  slot het pad, wie het heeft ("You" of de naam van de eigenaar) en sinds wanneer, met **Unlock**
  (**Force unlock** bij een slot van een ander, na een bevestiging); **Lock file…** vraagt een pad en
  **Refresh** vraagt de server opnieuw. De app praat niet zelf met de LFS-server maar laat `git lfs`
  het doen, met de logins van git (askpass). `LfsLockStore` laadt pas als de pagina hem activeert
  met de repository, en daarna na een actie of een Refresh: elke aanroep kost op Windows een paar
  seconden, en een server die een login wil, toont een dialoog. Wat `git lfs` anders doet dan je
  zou verwachten, en waar de code op let:
  - `locks --json` geeft exitcode 0 en `[]` ook bij een server die weg is, een 404 of een login die
    ontbreekt; zonder `--json` komt de fout wel naar buiten. Een lege lijst controleert
    `LFSLocks` daarom met een tweede aanroep, en een fout is een melding bij de lijst
    (`lfs_locks_failed`, met de melding van git-lfs) en geen lege lijst.
  - Welke sloten van de gebruiker zijn, weet alleen de server (`locks --verify`; de naam in het slot
    is die van het account daar, niet `user.name`). Een server zonder verify-API geeft stil een
    lege uitkomst: dan is `ownershipKnown` onwaar en beslist de server bij het ontgrendelen.
  - `unlock` op een pad weigert een bestand met ongecommitte wijzigingen (`lfs_unlock_uncommitted`;
    de lijst vraagt dan **Unlock anyway**). Een slot van een ander gaat op `--id --force`, want
    `unlock --force` op een pad leest het bestand in de werkmap en faalt als het daar niet staat,
    ook al is het slot dan al weg op de server: na een mislukte unlock kijkt de service daarom of
    het slot er nog is.
  - Een pad voor `lock` moet een gewoon bestand binnen de repository zijn (`\` wordt `/`); `--json`
    staat vóór `--`, want daarna is alles een pad. Een id van een slot gaat alleen door als hij
    uit letters, cijfers en `_:.-` bestaat, en niet met `-` begint.
  - De tests (`lfs_locks_test.go` in `internal/git` en `internal/services`) draaien het echte
    `git lfs` tegen een nepserver met alleen de lock-API (`internal/lfsfake`), en slaan over als
    git-lfs niet is geïnstalleerd (zoals in de WSL-distro).

In de tests klonen submodules uit een lokale bare repository; dat mag alleen met
`protocol.file.allow=always`, en dat staat alleen in de testaanroepen (`-c` bij git zelf, of
`GIT_CONFIG_COUNT`/`GIT_CONFIG_KEY_0`/`GIT_CONFIG_VALUE_0` in de Runner onder test, wat git
doorgeeft aan de processen die de submodule klonen). Let op: de Runner zet
`GIT_LITERAL_PATHSPECS=1`, dus een pad is al letterlijk; `:(literal)` ervoor zou deel van de naam
worden.

## Credentials en identiteit

Onder **Settings**:

- **Identity**: je naam en e-mailadres voor commits, voor alle repositories en eventueel anders in
  de repository die open is. Strandt een commit omdat git ze niet kent, dan kan het ook vanuit de
  melding (**Set name and email**).
- **HTTPS logins**: wat de Git Credential Manager in Windows Referentiebeheer bewaart, per host en
  gebruiker. **Add login…** bewaart een token, of laat je zonder wachtwoord aanmelden via het
  venster van de GCM (vaak in de browser). De app bewaart zelf niets en leest de geheimen nooit.
- **SSH keys**: de sleutels in `~/.ssh` met vingerafdruk en voor welke hosts `~/.ssh/config` ze
  gebruikt; de publieke sleutel kopiëren, een nieuwe Ed25519-sleutel maken (met passphrase als je
  wilt) of een sleutel naar de prullenbak.

Weigert een remote je login bij fetch, pull of push, dan staat bij de fout **Sign in again**: de
app vergeet de opgeslagen login voor die host en probeert het opnieuw, zodat git weer vraagt
(bijvoorbeeld met een ander account). Bij SSH brengt **SSH keys** je naar de sleutels.

## Ondertekende commits

**Settings › Credentials › Commit signing** zet ondertekenen met een SSH-sleutel uit `~/.ssh` aan
(`SigningService`, `internal/services/signing.go`). De gebruiker kiest de sleutel en **Only in
<repository>** of **All repositories**; met een repository open staat de keuze eerst op die
repository, zonder repository kan alleen globaal. Eerst toont de app wat er verandert (per sleutel
oud en nieuw, `PlanSigning`); pas **Apply** schrijft het (`ApplySigning`, precies dat plan).

- Aanzetten: `gpg.format=ssh`, `user.signingkey` (het pad naar de `.pub`: dan ondertekent
  `ssh-keygen` via ssh-agent als die de sleutel heeft, en anders met de privésleutel ernaast) en
  `commit.gpgsign=true`. Wie al met GPG of X.509 ondertekent (een ander formaat dan ssh, met een
  sleutel of `commit.gpgsign` aan), houdt dat: de backend weigert met `signing_gpg` tot de
  gebruiker **Replace GPG signing with this SSH key** aanvinkt.
- Uitzetten: globaal gaat `commit.gpgsign` weg; in een repository ook, of hij wordt daar `false`
  als hij anders uit een andere scope (globaal, systeem, een include) nog zou gelden.
  `gpg.format` en `user.signingkey` blijven.
- De app leest de hele config in één `git config --list --show-scope -z` (`git.ConfigList`) en
  leidt zelf af wat per scope staat en wat geldt; tien losse aanroepen kostten op Windows seconden.
- Git ondertekent zelf, dus ook bij revert, cherry-pick, merge, rebase en de proef-merge van de
  wachtrij (`commit-tree` volgt `commit.gpgsign`); de snapshots van het vangnet niet
  (`--no-gpg-sign`). `toError` herkent een mislukte ondertekening aan de melding van git en
  `ssh-keygen` (`git.FindSigningProblem`): `signing_passphrase`, `signing_program` (geen
  `ssh-keygen`, of ouder dan OpenSSH 8.2), `signing_key_missing` en `signing_failed`. Mislukt het
  bij een revert of cherry-pick, dan blijven de wijzigingen gestaged staan. Bij een revert zonder
  bewerking (git laat geen REVERT_HEAD achter); een cherry-pick blijft een lopende bewerking
  (`CHERRY_PICK_HEAD`), met Continue en Abort in de balk. Alleen voor de revert onthoudt
  `OperationService` de mislukte actie (`failed_pick.go`) en bieden **Try again** en **Discard
  changes** aan (`FailedPick`, `RetryFailedPick`, `DiscardFailedPick`), maar alleen als de werkmap
  er vooraf schoon was en HEAD, de bewerking en de werkmap nog zo staan: anders weet de app niet
  wat van wie is, en een harde reset zou eigen werk meenemen. Weggooien neemt eerst een snapshot.
- Een sleutel met passphrase: de app zet `SSH_ASKPASS_REQUIRE=force`, dus `ssh-keygen` vraagt de
  passphrase via de dialoog van de app, en annuleren geeft meteen `signing_passphrase`. Git blijft
  nooit hangen op een vraag die niemand ziet (getest met een askpass die niet bestaat). Met de
  sleutel in ssh-agent vraagt niemand iets.

**Verifiëren in Historie.** Een klein schild bij elke ondertekende commit in beeld: groen
(geverifieerd), grijs (ondertekend, niet geverifieerd) of rood (klopt niet, verlopen of
ingetrokken); de details zeggen door wie, met welke sleutel ("your key id_ed25519") en waarom niet
geverifieerd. `%G?` laat git per commit `ssh-keygen` of `gpg` starten, dus niet in het log-formaat:
`SigningService.Signatures` leest eerst de handtekening uit de commit-objecten (één
`git cat-file --batch`, zonder iets te starten) en laat git alleen de ondertekende commits
controleren (`git log --no-walk=unsorted` met `%G?`, `%GS`, `%GK`, `%GF`, `%GT`). Een
SSH-handtekening zonder `gpg.ssh.allowedSignersFile` controleert git niet; dan is hij "signed, not
verified" met de vingerafdruk die de app zelf uit de handtekening leest (`sshkeys.SignatureKey`).
De backend bewaart een uitslag tien minuten, per allowed-signers-bestand (pad, grootte en tijd);
**Apply** wist de cache. De frontend vraagt (`SignatureStore`) alleen voor de commits in beeld en
voor de commit in de details.

**Allowed signers.** Bij aanzetten, of later met **Set up verification…**, kan de app een
allowed-signers-bestand maken met de eigen publieke sleutel en `user.email`
(`<e-mail> namespaces="git" ssh-ed25519 …`). Dat staat in de map van de app
(`%APPDATA%\git-client-mx\allowed_signers`, naast `settings.json`), nooit ongevraagd in de home,
en `gpg.ssh.allowedSignersFile` wijst ernaar in de gekozen scope. Gebruikt git al een ander
bestand dat bestaat, dan verandert de app dat niet.

**Ondertekende tags.** In Historie vraagt *Create tag…* naar een naam, een bericht en (als er een
sleutel is) een vinkje om te ondertekenen (`BranchService.CreateTag` met een `TagRequest`; zonder
bericht blijft het een lichte tag, met een bericht een geannoteerde, met `sign` een ondertekende:
`git tag --sign`). De app zet `tag.gpgsign` bewust niet aan: dat laat elke `git tag` in de terminal
om een bericht vragen. Het vinkje staat aan als de gebruiker commits al ondertekent, en kan ook
zonder `commit.gpgsign` (een sleutel en, bij SSH, een leesbare `.pub` zijn genoeg).
`git.createSignedTag` controleert na afloop of de tag echt een handtekening heeft: **git 2.43 meldt een
mislukte ondertekening alleen op stderr, maakt toch een tag zonder handtekening en eindigt met
exitcode 0** (nieuwere git stopt wel). Die tag halen we weer weg en de fout is dezelfde
`signing_*`-code als bij een commit. Branches toont een schild bij elke ondertekende tag: de lijst
(`TagInfo.signed`) komt uit één `for-each-ref` met `%(contents:signature)`, zonder `ssh-keygen` te
starten; `SigningService.TagSignatures` laat daarna `git verify-tag` alleen de ondertekende tags
controleren (`%G?` bestaat niet voor tags), met dezelfde uitslagen, redenen en cache als
`Signatures` (de sleutel van de cache is het tag-object, dus een opnieuw gemaakte tag krijgt een
nieuwe uitslag). `git.parseTagVerification` leest de uitvoer van verify-tag; de meldingen van
`ssh-keygen` zijn nooit vertaald, een andere taal van git valt terug op "niet te controleren".

## CI-status in Historie

Historie zet bij elke commit (en dus bij een tag) in beeld een klein teken voor CI: een vinkje
(geslaagd), een kruis (gefaald) of een knipperende stip (bezig). Zonder status staat er niets.
De app heeft geen voorkeur voor een forge (`internal/forge`):

- Hij leidt de forge af uit de remote die `git.RemoteURL` kiest, in elke vorm (`https://…`,
  `ssh://…`, `git@host:…`, ook GitLab-subgroepen). `github.com`, `gitlab.com`, `codeberg.org`,
  `bitbucket.org` en `dev.azure.com` herkent hij meteen.
- Een eigen server vraagt hij één keer: Forgejo en Gitea `/api/v1/version`, GitLab
  `/api/v4/version`, GitHub Enterprise `/api/v3/meta`. Het antwoord (ook "none") staat per host
  onder `forges` in `settings.json`; weghalen laat de app het opnieuw vragen. Antwoordt de server
  niet, dan probeert hij het pas na tien minuten weer en onthoudt hij niets.
- GitHub (checks en commit statuses), GitLab (de nieuwste pipeline per ref) en Forgejo/Gitea
  (combined status) en Bitbucket Cloud (commit statuses; alleen met een token uit de kluis, niet de git-login) zijn er;
  Azure DevOps nog niet. Bij Bitbucket kunnen pull requests gemaakt, gelezen, besproken, beoordeeld en gemerged worden, en repositories getoond,
  gekloond en aangemaakt, en pipelines met de log van een falende stap gelezen; issues heeft Bitbucket niet meer ([bitbucket/](bitbucket/README.md)).
- Alleen commits die al op een remote branch of tag staan, en alleen wat in beeld is. De backend
  bewaart een uitslag tien minuten, een lopende CI vijftien seconden en "geen status" twee minuten;
  zolang er CI loopt in beeld, vraagt Historie elke twintig seconden opnieuw.
- Aanmelden: een publieke repository werkt zonder token. Bij een HTTPS-remote neemt de app het
  token dat git al heeft (`git credential fill`, met `GCM_INTERACTIVE=never` en
  `GIT_TERMINAL_PROMPT=0`, dus nooit een venster), alleen over https, en nooit een `approve` of
  `reject`. Weigert de forge het token, dan gaat het zonder verder. Bij een SSH-remote is er geen
  token; eigen tokens in Instellingen komen later.
- Fouten blijven stil: geen verbinding, geen toegang (dan tien minuten niets), of een rate limit
  (tot die voorbij is). Let op: GitHub geeft zonder token 60 verzoeken per uur, en een commit kost
  er twee (checks en statuses).

## Blame en de geschiedenis van regels

Blame toont per regel de commit die hem het laatst veranderde. Regels kiezen gaat met een klik op
hun nummer (Shift voor een reeks), of door hun tekst te selecteren en daarop te rechtsklikken; in
de diff van Historie en Wijzigingen ook door tekst te selecteren (zonder selectie telt de regel
onder de muis).

- **History of these lines** opent naast Blame een paneel met elke commit die precies die regels
  veranderde, de nieuwste eerst, met alleen dat stuk van de diff; een klik opent de commit in
  Historie. Dat is `git log -L<start>,<eind>:<pad> --end-of-options <rev>`
  (`HistoryService.LineHistory`, `internal/git/linelog.go`): het pad zit in het argument van `-L`,
  de revisie is een hash of een veilige refnaam (`git.ValidRevision`), hoogstens 100 commits
  (`MaxLineCommits`). Git volgt de regels zelf over hernoemingen heen. Het kan duren (git leest de
  diff van elke commit van het bestand); het paneel heeft **Cancel**, en sluiten of een nieuwe
  vraag breekt de vorige af (de Wails-aanroep annuleren stopt git).
- **History of this function** is `-L :<functie>:<pad>`. De tekst is letterlijk: de backend zet
  een backslash voor `. [ \ * ^ $ :` (git leest de functie als BRE, en `\:` als een gewone `:`),
  niet voor `+ ? ( |`, want daar maakt een backslash bij GNU juist een operator van. Blame zoekt
  de kopregel boven de gekozen regel zoals git dat standaard doet (een regel die met een letter,
  `_` of `$` begint) en geeft die hele regel mee; de diff neemt de functie achter de hunk-kop.
  Is er geen, dan is er **History of a function…** met een invoerveld. Een diff-driver uit
  `.gitattributes` kan andere kopregels kiezen; vindt git de functie niet, dan staat zijn melding
  in het paneel.
- **Welke versie:** in Historie de nieuwe kant van de commit, of bij alleen verwijderde regels de
  oude kant in de eerste ouder. In Wijzigingen, gestaged: de oude kant in HEAD; ongestaged: de
  werkmap, en alleen verwijderde regels in HEAD als er van dat bestand niets gestaged is (anders
  is de oude kant de index). `git log -L` begint bij een commit, dus regels uit de werkmap (ook in Blame zonder
  commit) rekent de backend om naar HEAD met `git diff --unified=0 HEAD -- <pad>`; regels die
  alleen in de werkmap staan, hebben nog geen geschiedenis. Het paneel zegt het erbij als de
  regels in HEAD op een andere plek staan.
- **Blame before this change** gaat naar dezelfde regel in de versie vóór de commit die hem het
  laatst raakte. Dat komt uit `git blame --porcelain`: per regel het regelnummer in die commit,
  per commit `previous <ouder> <pad>` (het pad in de ouder, ook na een hernoeming) en
  `filename`. Het regelnummer in de ouder is bij benadering hetzelfde (de regel veranderde juist
  in die commit). Terug gaat weer naar waar je was; alles staat in de URL (`line`, `lines`, `fn`,
  `before`).
- **Ignore listed commits** (in de toolbar, standaard aan, alleen als de repository
  `.git-blame-ignore-revs` heeft): Blame met `--ignore-revs-file`, zodat de regels van zo'n
  commit (zoals alleen opmaak) naar de commit ervoor gaan. Alleen het gewone bestand in de werkmap
  telt (geen link: die kan naar buiten de repository wijzen). Uit geeft `--ignore-revs-file=`,
  dat ook `blame.ignoreRevsFile` uit de config leegt. Gemeten op git 2.40, 2.43 en 2.54: een
  volledige hash die de repository niet kent, slaat git stil over; een verkorte hash of andere
  tekst laat hem stoppen (`invalid object name`). De app controleert het bestand vooraf en toont
  dan zonder overslaan, met de regel die niet klopt; weigert git het toch, dan ook. De assistent
  mag `--ignore-revs-file` niet (`internal/assistant/policy.go`): daar zou het een bestand van
  buiten lezen.
- **Moved lines** (toolbar): niet volgen, binnen het bestand (`-M`) of ook uit andere bestanden
  die in dezelfde commit veranderden (`-C`). Beide keuzes onthoudt de app (`BlamePreferences`).
- MCP (`get_blame`) kent `ignoreRevs` en `moves` en gebruikt dan `HistoryService.BlameWith`; zonder keuzes `HistoryService.Blame`, zoals git standaard doet. Het bestand met over te slaan commits is nooit een invoer van de agent.

## Zoeken in de wijzigingen

Historie heeft naast bericht, auteur en pad een vierde zoekveld, **Search changes**, dat in de
wijzigingen zelf zoekt (`HistoryQuery.Content` en `ContentRegex`; in git `internal/git/pickaxe.go`).

- **Text** is `git log -S<tekst>`: commits waarin het aantal keer dat de tekst voorkomt verandert,
  dus waar hij erbij kwam of verdween. Een regel die alleen anders werd, telt niet.
- **Regex** is `git log -G<regex>`: elke commit die een regel toevoegde of weghaalde die op de
  reguliere expressie past (POSIX, uitgebreid, zoals `grep -E`). Een ongeldige expressie geeft de
  foutcode `invalid_regex` met de uitleg van git ("Unmatched ( or \("), niet de ruwe fout.
- De waarde zit vast aan de optie, in één argument: `-S--output=x` is een zoekterm, geen optie. Geen
  shell. Zoals de andere velden hoogstens 500 tekens en geen NUL, en zonder onderscheid in
  hoofdletters. Dat laatste kan niet anders: `--regexp-ignore-case` voor bericht en auteur geldt in
  git ook voor `-S` en `-G`, en anders zou het afhangen van of die velden gevuld zijn.
- Combineerbaar met bericht, auteur, pad en All branches; zoals elk filter zonder graph.
- MCP: `get_log` heeft `content` en `contentRegex`, naar dezelfde `HistoryQuery`-velden (zelfde controle en limiet).
  Merge-commits vindt het niet: `git log` maakt zonder `-m` geen diff van een merge, en de wijziging
  staat al in de commit op de branch zelf.
- Bewust niet: `--pickaxe-regex` (maakt van `-S` een telling van een regex; `-G` is de duidelijkere
  vraag), `--text` (dan zoekt `-G` ook in binaire bestanden: traag, met treffers in willekeurige
  bytes; `-S` doet dat al wel) en een maximum aantal commits. Het zoeken is af te breken, en een
  pad maakt het veel sneller: git vergelijkt dan alleen dat deel van de boom.
- Traag op een grote repository, dus toont de toolbar **Searching changes…** met hoe lang al, en
  **Cancel**. Afbreken gaat via de context: de frontend annuleert de promise
  (`CancellablePromise.cancelOn` met een `AbortSignal`), Wails annuleert de `ctx` van
  `HistoryService.Log`, en `exec.CommandContext` stopt git. Zo breekt een nieuwe zoekopdracht ook
  de vorige af. Na Cancel blijft staan wat er al gevonden was, zonder volgende pagina.
- Een zoekopdracht in de wijzigingen ververst niet vanzelf bij `repo:changed`: die komt ook bij
  stagen en bij het automatisch ophalen, en dan zou git telkens opnieuw door de hele historie
  zoeken, of een afgebroken zoekopdracht weer starten. Een nieuwe commit verschijnt pas als je de
  zoekopdracht verandert.
- Een gefilterde historie heeft geen graph en dus geen sessie: `Log` neemt dan de mutex van de graph
  niet, zodat een trage zoekopdracht Historie van een andere repository niet ophoudt.
- Pagina's zoals altijd (`loadMore`, 300 per keer), maar in stappen (`internal/services/searchscan.go`,
  `internal/git/pickaxescan.go`). `git log -S` is niet te hervatten: `--skip` telt treffers, dus elke
  pagina liet git opnieuw alle diffs van de vorige pagina's maken. Nu geeft `git rev-list --date-order`
  goedkoop (zonder diffs) alle commits in logvolgorde, en zoekt `git log --no-walk=unsorted --stdin -S…`
  steeds in een stuk van 500 daarvan (via stdin: duizenden hashes passen niet op de opdrachtregel van
  Windows). De sessie per repository (`searchSession`) onthoudt de lijst, hoe ver die doorzocht is en de
  treffers die niet meer in de pagina pasten, dus een volgende pagina gaat verder bij de eerstvolgende
  commit. Dat geeft dezelfde treffers als `--skip` (Go-tests vergelijken ze). Past de offset niet bij de
  sessie (een andere zoekopdracht, of na een herstart), dan begint er een nieuwe die de eerste treffers
  overslaat. Bij afbreken blijft de sessie zoals ze was.
- Uitzondering: de historie van één bestand over hernoemingen heen (`--follow`, een pad dat in HEAD een
  bestand is) werkt niet met `--no-walk`; die zoekt nog met `--skip`, vanaf het begin, en heeft geen voortgang.
  De MCP-tool `get_log` gebruikt ook nog `--skip` (`HistoryService.Commits`, zonder sessie).
- Voortgang: git geeft er zelf geen bij `log`. Doordat de backend in stappen zoekt, weet hij wel echt hoeveel
  commits klaar zijn: `HistoryService.SearchProgress(root)` geeft `checked` en `total`, en de store vraagt dat
  elke halve seconde zolang er gezocht wordt (`HistoryStore.progress`). De toolbar toont dan "1,500 of 20,000
  commits checked" naast de klok. Zonder totaal (nog bezig met de lijst, of de `--follow`-uitzondering) staat er
  alleen de klok. Treffers zeldzaam: dan is de eerste pagina vaak al de hele historie.
- In de details van een gevonden commit staan de bestanden met een treffer bovenaan, met het label
  **match**, en is de eerste ervan gekozen. Dat geeft `HistoryService.ContentMatches`:
  `git diff-tree -S`/`-G` op die ene commit, waarna git alleen de bestanden met een treffer toont.

## Twee refs vergelijken

De weergave **Compare** (`features/compare/compare-page`, een eigen route die lazy laadt) toont
wat er verschilt tussen twee revisies: **Base** (A) en **Compare** (B), elk een branch, remote
branch, tag of (verkorte) hash. Alles staat in de URL: `/compare?a=main&b=feature`, met
`&diff=direct` voor de directe diff.

- **Ingangen.** In Historie Ctrl+klik (Cmd op een Mac) op een tweede commit: beide zijn dan gekozen,
  en het menu heeft bovenaan **Compare … with …**, met de oudste (lager in de lijst) als A. Zonder
  tweede commit is het **Compare with &lt;branch&gt;**: deze commit tegenover de huidige branch. Een
  gewone klik of de pijltjes laten de tweede los; een rechtsklik op een van de twee houdt het paar.
  In Branches heeft het menu van een branch, remote branch en tag **Compare with…**, met die ref
  als B. A is daar wat het meest voor de hand ligt: de huidige branch; bij de huidige branch zijn
  upstream; bij een tag de tag ervoor (op datum, dus "wat zit er in v0.9.0 dat niet in v0.8.1
  zit?"). In de command palette **Compare branches, tags or commits…** met de huidige branch als A.
  Allemaal via `openCompare` (`features/compare/compare-link.ts`), zodat de weergave zelf niet in
  de eerste bundel komt.
- **Backend:** `HistoryService.Compare` (`internal/services/compare.go`). Hij valideert beide
  namen met `git.ValidRevision` en lost ze één keer op tot een commit (`ResolveCommit`, met
  `^{commit}`, dus een annotated tag wordt zijn commit). Een naam die niet bestaat, of iets anders
  dan een hash of gewone refnaam (`main~3`, `HEAD@{1}`, een optie), geeft `unknown_revision` met die
  naam in `Detail`; de weergave zegt welke. Daarna werkt alles op hashes: de merge-base, het aantal
  aan beide kanten (`git rev-list --left-right --count A...B`, via `Divergence`), de eerste pagina
  van `A..B` en van `B..A` (200 per richting, `RangeLog`: met merges en refs, in date-order zoals
  Historie) en de bestanden met hun totaal aan regels. De volgende pagina's (`CompareCommits`) en de
  diffs (`CompareDiff`, `CompareImages`) krijgen die hashes, zodat ze over dezelfde commits gaan,
  ook als een branch intussen verschuift. **Refresh** lost de namen opnieuw op.
- **Vanzelf verversen.** Verschuift een branch of tag die A of B is (een fetch, een commit), dan
  vergelijkt de weergave opnieuw, met hetzelfde verzoek en het gekozen bestand behouden
  (`CompareStore.refreshIfMoved`). Dat gaat niet op `repo:changed`: dat komt ook bij een `git add`
  en zou elke keer een zware vergelijking starten. De pagina kijkt naar de lijst van `BranchStore`
  (die zelf ververst bij `repo:changed`) en vergelijkt de tip van A en B daarin met de hash waarmee
  de vergelijking gemaakt is; alleen een verschil geeft een verversing. Een hash, een naam die niet
  in de lijst staat en een naam die als branch en als tag met een andere commit voorkomt, volgt
  de weergave niet. Een lopende of afgebroken vergelijking blijft met rust, en dezelfde tips geven
  maar één verversing: de lijst kan even achterlopen op de vergelijking (na **Refresh**).
- **Welke diff.** Standaard die sinds de merge-base (`git diff A...B`): wat B binnenbrengt als je
  hem in A merget, zoals een pull request op een forge. Wat er intussen in A gebeurde, staat er dan
  niet tussen, en dat is meestal de vraag. **Direct** (`git diff A B`, in de kop `A..B`) vergelijkt
  de bestanden van B met die van A, met de wijzigingen van A sinds de splitsing andersom erin. De
  lijsten met commits zijn bij beide gelijk. `Comparison.From` is de oude kant van de diff (de
  merge-base, of A); de nieuwe kant is altijd B.
- **Bijzondere gevallen.** A en B dezelfde commit (ook via verschillende namen): geen commits en
  geen bestanden, met een melding. Geen gemeenschappelijke geschiedenis: er is geen merge-base, de
  diff is altijd de directe (`Mode` wordt `direct`, ook als om de andere gevraagd werd) en de
  melding zegt waarom. Is de merge-base A of B zelf, dan zegt de regel onder de toolbar dat een
  merge zou fast-forwarden, of dat B al in A zit.
- **Begrensd en afbreekbaar.** Hoogstens 1000 bestanden (`MaxCompareFiles`; `MoreFiles` telt de
  rest, de totalen aan regels tellen alles), commits in pagina's, en elke diff met de grens van
  `diffOne`. Een nieuwe vergelijking breekt de vorige af en **Cancel** doet dat met de hand, via
  `cancelOn` met een `AbortSignal`, zoals bij het zoeken in de wijzigingen.
- Een klik op een commit opent hem in Historie (`FileNavigation.showCommit`); de pijltjes kiezen
  alleen, Enter opent. Het menu op een commit heeft **Open in History** en **Copy hash**. Bij de diff
  zijn **History** en **Blame** (zoals het bestand in B is) en **History of these lines** er ook.
- Compare ververst niet vanzelf bij `repo:changed`: dat zou bij elke opgeslagen wijziging vijf
  git-aanroepen kosten, terwijl alleen verschoven refs ertoe doen.

## Lost & found

De weergave **Lost & found** toont de reflog van HEAD en van elke lokale branch: waar ze stonden,
wanneer en waarom (`commit`, `reset: moving to …`, `checkout: moving from … to …`). Ongedaan maken
dekt wat je in de app deed; dit ook wat je in de terminal deed.

- Lezen is één `git log --walk-reflogs --date=unix --since=<30 dagen> --stdin`, met HEAD en elke
  `refs/heads/*` op stdin: geen grens aan het aantal branches op de commandoregel. Met
  `--date=unix` zet `%gD` de tijd van de stap in de selector (`HEAD@{1700000000}`); een eigen
  placeholder daarvoor heeft git niet. `--since` kijkt bij `-g` naar die tijd en slaat oudere
  regels over (nagemeten in git 2.43 en 2.54). Van wat overblijft de nieuwste 500, over alle refs
  samen (`ReflogDays` en `MaxReflogEntries` in `internal/services/reflog.go`).
- **Lost** betekent: de commit staat op geen enkele branch (lokaal of remote) en geen tag meer.
  Dat is één `git rev-list --stdin --not --branches --remotes --tags` met de hashes op stdin
  (`--stdin` staat vóór `--not`, dus de hashes tellen als positief). Een commit die alleen nog op
  een losse HEAD of in een stash staat, is dus ook verloren. Git ruimt zulke reflog-regels
  standaard na 30 dagen op (`gc.reflogExpireUnreachable`), en daarna de commit.
- **Restore as branch** is `BranchService.Create` op de hash, standaard zonder te wisselen;
  **Reset to here** is de reset uit Historie (`BranchService.Reset`), met dezelfde uitleg en
  Ongedaan maken. Beide laten de hash eerst door `ValidHash`, en de reset gebruikt `resetArgs`.
- Ook de HEAD van de andere gekoppelde worktrees staat erin (`worktrees/<naam>/HEAD`, gelezen uit
  de mappen onder `<gedeelde git-map>/worktrees`, ook van een worktree waarvan de map op schijf weg
  is en die git nog niet opruimde). In de lijst heten ze `worktree <naam>`, met een spatie die geen
  branchnaam kan hebben. De eigen HEAD blijft `HEAD`. Zo staan de commits van een agent die op een
  losse HEAD werkte er ook in.
- Niet in de lijst: de reflog van een verwijderde branch (die gooit git mee weg; commits die je
  op die branch maakte, staan wel in die van HEAD), en `refs/stash`.
- Een eigen tab en geen paneel bij Historie: de lijst gaat over stappen, niet over commits (een
  commit staat er vaak meer dan eens in), en verloren commits staan juist niet in de log van
  Historie. De details en diff van een commit zijn wel die van Historie (`CommitDetailsView`).

## Vangnet: snapshots van ongecommit werk

Lost & found heeft een tweede tab, **Snapshots**: het werk dat nog niet gecommit was, ook de
niet-gevolgde bestanden. Zo is ook een `reset --hard`, `checkout -- .` of `clean` in de terminal
terug te draaien. De reflog ernaast vindt verloren commits; de snapshots wat nog niet gecommit was.
Daarom bij Lost & found en niet bij Stashes: een snapshot maak je niet om later verder te werken.

- Een snapshot is een gewone commit: de werkmap als tree, HEAD als ouder (zonder commits geen
  ouder), de vaste auteur "Git Client MX" (lukt ook zonder `user.name`) en geen handtekening (een
  snapshot op de achtergrond mag niet om een passphrase vragen). Het bericht noemt de worktree,
  de branch, de reden en te grote bestanden (`Worktree:`, `Branch:`, `Reason:`, `Skipped:`).
- Maken raakt de index en de werkmap van de gebruiker niet (`internal/git/snapshot.go`): een
  kopie van de index (met dezelfde wijzigingstijd, voor git's vergelijking op tijden) als
  `GIT_INDEX_FILE`, daarin `add --update`, de niet-gevolgde bestanden uit `ls-files --others
  --exclude-standard` (dus zonder de genegeerde) en `write-tree`. Met `--ignore-errors` gaat een
  bestand dat niet te lezen is (op Windows open in een ander programma) niet mee en de rest wel;
  git eindigt dan met exitcode 1, maar schrijft de index (nagemeten in 2.40.1 en 2.43). Niet mee:
  niet-gevolgde bestanden groter dan 50 MB (`MaxSnapshotFileBytes`; een download of build-uitvoer
  zou elke tien minuten opnieuw gelezen worden en de `.git`-map vullen) en geneste repositories.
  `core.safecrlf=false` en `core.splitIndex=false` gelden alleen voor de tijdelijke index.
- Waar: in de reflog van `refs/git-client-mx/snapshots/<worktree>`, zoals `git stash` zijn stashes
  in de reflog van `refs/stash` houdt (`update-ref --create-reflog`: buiten `refs/heads` houdt git
  anders geen reflog bij). `<worktree>` is `main`, of `worktrees/<naam>` met de naam van de map
  onder `.git/worktrees`: refs zijn gedeeld tussen worktrees. Dezelfde naamruimte als de
  herstelpunten van de assistent (`refs/git-client-mx/restore`). Niet één ref per snapshot: dan
  toont `git log --all` in de terminal ze allemaal, nu hoogstens één per worktree, net als de stash.
- Geen dubbele: niet als de tree die van HEAD is (geen ongecommit werk) of die van de vorige
  snapshot van dezelfde worktree.
- Wanneer (`SnapshotReason`): vóór een harde reset, wijzigingen weggooien, wisselen naar een
  branch of commit, een interactieve rebase (dan zijn de gevolgde bestanden al schoon; hij bewaart
  de niet-gevolgde) en het weghalen van een worktree met ongecommit werk: die snapshot is van de
  worktree die verdwijnt, en blijft vanuit de andere terug te zetten. Lukt een snapshot niet, dan
  gaat de actie toch door, net als bij Ongedaan maken (`safetySnapshot` logt het). Daarnaast kijkt
  `KeepSnapshots` (gestart in `main.go`, een functie zodat het geen binding wordt) elke minuut naar
  de open repositories en hun andere worktrees (`git worktree list`; niet `prunable`, niet bare,
  map moet bestaan, de hoofdwerkmap niet dubbel): kort na het zien (reden `open` voor de open
  repository, `interval` voor de rest), daarna elk interval (standaard tien minuten), alleen als er
  iets veranderde. Interval (1 tot 120 min) en bewaartijd (1 tot 90 dagen) staan in
  `settings.Snapshots` (`SnapshotService.Settings`/`SetSettings`, Instellingen > Algemeen >
  Snapshots) en worden elke ronde opnieuw gelezen. `reset --keep` en `clean` heeft de app niet;
  in de terminal vangt de vaste tijd ze op.
- Opruimen, bij het openen en op de vaste tijd: alles ouder dan de bewaartijd (standaard 7 dagen, `SnapshotDays`). Dat is
  `reflog expire --expire=@<tijd> --expire-unreachable=@<tijd>` (dezelfde grens, dus git hoeft de
  historie niet door te lopen), en een ref waarvan ook de nieuwste te oud is gaat helemaal weg
  (`update-ref -d <ref> <oud>`, niet als er intussen een snapshot bij kwam).
- De lijst (`SnapshotService.List`) is één `git log --walk-reflogs --name-status --no-renames -z
  --stdin` over alle snapshot-refs, de nieuwste 500: wanneer, waarom, van welke worktree (en of
  het de geopende is), de branch, de eerste 20 bestanden en hun aantal. Rechts de bestanden en
  diff zoals in Historie, tegenover HEAD van toen. **Take snapshot** maakt er met de hand een.
- **Delete** (`SnapshotService.Delete`) haalt één snapshot uit de reflog van zijn ref
  (`Runner.DeleteSnapshot`: `git reflog delete --rewrite --updateref <ref>@{n}`, na een controle dat
  `ref@{n}` nog de goede commit is; is het de enige, dan gaat de ref weg). Niet ongedaan te maken en
  niet via MCP.
- **Restore** (`SnapshotService.Restore`) zet de bestanden die de snapshot veranderde terug zoals
  ze toen waren, ook niet-gevolgde en verwijderde, via een tijdelijke index met `read-tree` en
  `checkout-index` (met de filters van git: regeleinden, LFS). De index blijft zoals hij is; wat
  gestaged was, komt ongestaged terug. Per bestand: staat het er al zo, dan niets; is het nu
  gelijk aan HEAD van toen of aan HEAD nu, dan terugzetten; anders is het eigen werk, en weigert
  Restore met `snapshot_conflict` en die paden, zonder iets te veranderen (ook bij een genegeerd
  of te groot bestand op die plek). Gaat het door, dan eerst een snapshot van de huidige stand
  (reden `restore`), en daarna kan het terug met Ongedaan maken (`UndoRestoreSnapshot`, zoals
  weggooien). Een snapshot van een andere worktree of commit kan ook: de bestanden komen terug
  zoals ze toen waren. Submodules zet Restore niet terug; tijdens een merge of rebase weigert hij.
- Nergens als branch: Historie gebruikt `--branches --remotes --tags` (niet `--all`), de
  branchlijst `refs/heads` en `refs/remotes`, Lost & found de reflog van HEAD en `refs/heads`
  (`TestSnapshotsStayOutOfHistoryBranchesAndReflog`, `TestSnapshotsPerWorktreeAndHiddenAsBranches`).
  In de terminal toont `git log --all` de nieuwste snapshot per worktree, zoals ook `refs/stash`;
  een `push --mirror` neemt ze mee.

## Interactieve rebase

In Historie op een commit van de huidige branch: rechtsklik, **Interactive rebase from here…**.
De editor toont de commits van die commit tot HEAD, de oudste boven (zoals de todo-lijst van git).
Per commit **Pick**, **Reword** (met een nieuw bericht), **Edit (stop here)**, **Squash into
above** (met een bericht voor het geheel, voorgesteld uit de berichten), **Fixup into above** of
**Drop**; slepen verandert de volgorde, of met het toetsenbord de pijltjes, Home en End op de
greep. Onderaan staat wat er gaat gebeuren; **Start rebase** kan pas als er iets verandert en
alles klopt (bijvoorbeeld geen squash bovenaan, geen leeg bericht).

- **Hoe:** `git rebase -i --no-rebase-merges --no-update-refs --no-autosquash --no-autostash
  <basis>` (`--root` vanaf de eerste commit). De app is zelf `GIT_SEQUENCE_EDITOR` en
  `GIT_EDITOR` (`internal/rebaseedit`), zoals bij askpass: git start de binary met een vast eerste
  argument. De todo-lijst en de berichten gaan via bestanden, nooit via een shell of de
  opdrachtregel. De sequence editor controleert eerst dat git dezelfde commits voorstelt als in
  de editor stonden; zo niet, dan breekt git af en verandert er niets.
- **Berichten:** de editor kijkt in `rebase-merge/done` welke stap git uitvoert en schrijft het
  bericht van die commit: bij een reword, en bij de laatste regel van een groep met een squash.
  De berichten staan in `rebase-merge/git-client-mx-messages.json`, dat git zelf opruimt na
  afronden of afbreken. De app kiest een `core.commentChar` waarmee geen regel van de berichten
  begint, zodat een regel als `#12 opgelost` blijft staan.
- **Merges:** de app bouwt geen merges opnieuw op (geen `--rebase-merges`). Zit er een
  merge-commit tussen de gekozen commit en HEAD, dan weigert hij met uitleg.
- **Gepushte commits:** staan gemarkeerd. Zolang de regels bovenaan ongewijzigd blijven, laat git
  ze staan. Herschrijft de lijst er een, dan waarschuwt de editor dat de branch daarna geforceerd
  gepusht moet worden, en start hij pas na een vinkje; de backend weigert het anders ook
  (`pushed_commits`).
- **Stoppen:** bij een conflict of een edit neemt de operatiebalk het over (**Continue**,
  **Skip**, **Abort**; bij een edit geen Skip). Bij een edit: wijzigingen stagen en **Continue**
  voegt ze toe aan die commit, met hetzelfde bericht (het commitpaneel is tijdens een rebase
  dicht). Ook bij voortzetten krijgt git de app als editor, zodat een reword of squash daarna zijn
  bericht krijgt. Wie de rebase in de terminal voortzet, krijgt zijn eigen editor.
- **Terug:** na afloop staat de rebase in Ongedaan maken (het herstelpunt van voor de rebase, net
  als bij een gewone rebase). Een afgebroken rebase komt er niet in.
- Lokale wijzigingen in gevolgde bestanden staan in de weg; de app biedt dan **Opbergen en
  opnieuw proberen**. Hoogstens 500 commits.

## Bisect

Bij een bisect met `--no-checkout` (uit de terminal) test de lus elke commit in een tijdelijke kopie:
`Runner.ExportCommit` zet de bestanden van `BISECT_HEAD` met een eigen tijdelijke index (`GIT_INDEX_FILE`, `read-tree`
en `checkout-index --prefix`) in `os.MkdirTemp`, zonder `.git`, en zonder de index, HEAD of werkmap te raken (dus ook
geen worktree-registratie in `.git`). Filters (LFS, regeleinden) en uitvoerbare bestanden gaan mee, submodules zijn lege
mappen. De kopie gaat na elke stap weg. In dat geval vraagt `Run` geen schone werkmap en controleert de lus die ook niet.

Zoekt de eerste commit met een probleem (`BisectService`, `internal/git/bisect.go`). In Historie
op een commit: rechtsklik, **Mark as bad (start bisect)…** of **Mark as good (start bisect)…**. De
dialoog vraagt de andere kant als hash, branch of tag (bij goed vooraf de huidige branch); leeg
laten mag, dan markeer je die later in de lijst. Tijdens een bisect heeft het menu op elke commit
**Mark as bad**, **Mark as good** en **Skip in bisect**, en markeert de lijst de commit die getest
wordt (**testing**), de goede, de foute en de overgeslagen; aan het eind **first bad**.

- **Operatiebalk:** een bisect is een bewerking zoals een merge: `ReadOperation` herkent hem aan
  `BISECT_START` in de git-map van de worktree, dus ook als hij in de terminal begon. De balk
  (`features/bisect/bisect-bar`, lazy geladen) toont de commit die getest wordt, ongeveer hoeveel
  stappen er nog zijn (`git rev-list --bisect-vars`, met de paden en `--first-parent` van de
  bisect) en de knoppen **Good**, **Bad**, **Skip**, **Run test command** en **Stop bisect**. Aan
  het eind de eerste foute commit met **Show commit**; blijven alleen overgeslagen commits over,
  dan de kandidaten. Eigen termen uit de terminal (`--term-new`/`--term-old`) gebruikt de app
  ook op de knoppen en labels. Tijdens een bisect start de app geen merge, rebase, cherry-pick of
  commit; de log toont `refs/bisect/*` mee, zodat de foute commit boven HEAD zichtbaar blijft.
- **Automatisch:** **Run test command** draait het testcommando van de merge-wachtrij (per
  repository, ingesteld in Worktrees) in de werkmap, per stap. De lus zit in de app, niet in
  `git bisect run`: geen shell-quoting via git, uitvoer per stap (event `bisect:run`, elke seconde
  bijgewerkt) en **Cancel run** stopt ook wat het commando startte (Job object). De regels zijn die
  van `git bisect run`: exitcode 0 is good, 125 skip, 1 tot en met 127 bad. Vanaf 128 (zoals 9009
  van cmd.exe voor een onbekend commando), na 20 minuten, of als het commando gevolgde bestanden
  veranderde, stopt de lus zonder te markeren, met de reden. Zonder testcommando vraagt de knop
  er eerst om (en bewaart het voor de wachtrij).
- **Veilig:** starten en markeren weigeren met ongecommitte wijzigingen in gevolgde bestanden
  (`local_changes`): die zouden naar elke geteste commit meeverhuizen. Niet-gevolgde bestanden
  beschermt git zelf. Commits en refs gaan alleen als hash (`ValidHash`) of als gewone naam van
  een branch of tag naar git (`ResolveCommit`, met `--end-of-options`); een onbekende naam geeft
  `unknown_revision`.
- **Stop bisect:** breekt eerst een lopende lus af en doet dan `git bisect reset`, terug naar de
  branch of commit waar de bisect begon. Bestaat die branch niet meer, dan blijft HEAD staan
  (`git bisect reset HEAD`); alleen wijzigingen die de terugweg zou overschrijven houden Stop
  tegen.

## Claude Code koppelen (MCP)

De app heeft een MCP-endpoint waarmee Claude Code de repository leest die in de app open is, en
de app een bestand of commit laat tonen. Het staat standaard uit.

1. Open **Settings** in de app, zet **Enable endpoint** aan en kies **Save** (poort 39218,
   alleen op 127.0.0.1).
2. Kies **Copy command for Claude Code** en plak het in een terminal. Het commando bevat het
   token; de app haalt het na een minuut weer van het klembord.
3. Wil je dat Claude Code ook mag stagen, committen, van branch wisselen, synchroniseren, stashen,
   cherry-picken of reverten, of een actie ongedaan maken, zet die groepen dan aan onder **Actions**. Elke actie vraagt daarna nog bevestiging in de app en komt
   in het auditlog.

Claude Code leest ook de worktrees van de cockpit (`list_worktrees`, met wat andere agents
meldden), wie de bestanden die hij wil aanpassen al verandert en of ze binnen een grens voor
agents vallen (`who_edits`), wat de merge-wachtrij over zijn branch vond (`get_queue_feedback`), het merge-dossier van zijn eigen branch (`get_merge_dossier`),
de stashes (`list_stashes`, `get_stash`), twee refs vergeleken (`compare_refs`), de snapshots van
ongecommit werk (`list_snapshots`, `get_snapshot`; terugzetten is de actie `restore_snapshot`, in de groep **Restore snapshots**) en wie een regel het laatst veranderde
(`get_blame`), en `get_diff` zonder pad geeft een diffstat van alle bestanden. Dat verandert niets en vraagt geen bevestiging.

Een issue aanmaken of sluiten kan een agent met `create_issue` en `close_issue` (`internal/mcp/tools_issues.go`), acties in de groep **Create and close issues**
(`settings.MCPActions.Issues`, uit tot de gebruiker hem aanzet, met bevestiging en auditlog). De tools roepen
`ForgeService.CreateIssue` en `ForgeService.CloseIssue` aan, dezelfde als de knop in de tab Repository, dus het token komt uit de kluis van de app
(`forge-tokens.dat`) en de agent ziet het nooit. `main.go` maakt `ForgeService` daarom vóór `mcp.NewEndpoint`.

De app biedt ook prompts aan die je zelf start: `review_staged`, `suggest_commit_message`,
`explain_commit`, `summarize_agents` en `resolve_conflict`. In Claude Code zijn dat slash-commando's
van de vorm `/mcp__git-client-mx__review_staged` (controleer de schrijfwijze in je versie). Een prompt
bevat alleen instructies: Claude haalt de gegevens zelf op met de tools hierboven, en voor een
actie, zoals committen, vraagt de app daarna nog steeds toestemming.

Resources (`resources/list`, `resources/templates/list`, `resources/read`; `internal/mcp/resources.go`) zijn gegevens die je zelf met `@`
aan een gesprek hangt. Elke resource is één leestool met vaste argumenten (`gitmx://status` is `get_status`, `gitmx://diff/staged` is
`get_diff` met `staged`, `gitmx://notes` is `list_notes`, en de templates `gitmx://commit/{hash}`, `gitmx://log{?limit,all}` en
`gitmx://notes/{topic}`), zodat er geen tweede leesroute naast de tools komt: dezelfde validatie, dezelfde foutcodes, dezelfde
`maxResult`, en de controles van het endpoint (host, origin, token) staan ervoor. `resolveResource` ontleedt de URI streng: alleen het
schema `gitmx://`, een vaste lijst paden en templates, geen ongeplande queryvelden, geen fragment, en een hash gaat eerst door
`git.ValidHash`. Een onbekende of ongeldige URI is `-32002`; een tool die faalt (geen open repository) is `-32603` met zijn tekst. Een
resource staat alleen in de lijst als de tool erachter er is (zonder `Services.Notes` dus geen notitieresources). `initialize` meldt
`resources: {subscribe: false, listChanged: false}`: het endpoint beantwoordt een GET met 405, dus er zijn geen meldingen. Elke
lezing komt in de activiteit als `resources/read <uri>` en telt mee voor `maxInFlight`.

Het token staat met DPAPI versleuteld in `mcp-secrets.dat`, het auditlog in `mcp-audit.json`,
beide naast `settings.json`.

## Agent-cockpit (Worktrees)

Laat je Claude Code parallel werken in eigen worktrees, dan zie je ze onder **Worktrees** (Ctrl+5)
naast elkaar, vergeleken met de branch van de tab (meestal `main`). Per worktree staat er:

- **wat er gebeurt**: *Running* zolang de worktree locked is (dat doet Claude Code bij een agent,
  en de app bij een Claude Code die hij zelf startte), *Idle* als er niets draait, of wat de agent
  zelf meldt (*Working*, *Waiting for you*, *Done*, *Blocked*, met een regel uitleg);
- **hoe ver hij is**: hoeveel commits hij voor en achter loopt, en hoeveel bestanden nog niet
  gecommit zijn;
- **waar het botst**: welke bestanden zouden conflicteren als je hem merget, en met welke andere
  agent hij dezelfde bestanden anders veranderde. De app rekent dat uit met `git merge-tree`, zonder
  een werkmap aan te raken.
- **waar het gaat botsen**: in oranje, welke andere werkmap nu dezelfde bestanden verandert
  (*Same file as two right now*), terwijl aan minstens één kant nog niet alles gecommit is.
  `merge-tree` ziet dat pas na een commit; dit al zodra er iets in de werkmap verandert. Ook je
  eigen hoofdwerkmap telt mee: werk jij in een bestand waar een agent ook in zit, dan zie je dat.
- **waar hij een grens overschrijdt**: in rood (*Inside a boundary: …*), als de worktree een
  bestand verandert binnen een van de grenzen voor agents (zie hieronder), ongecommit of in eigen
  commits. Het detailpaneel noemt per bestand de grens en de reden.

Rechts staan de bestanden en de diff van de gekozen worktree sinds hij afsplitste. Vanuit de
weergave kan het volgende:

- **Open as tab**: de worktree openen als eigen tab.
- **Start Claude Code**: een terminal met `claude` in de worktree, in de standaardterminal van
  Windows (op Windows 11 is dat Windows Terminal). Zolang die Claude Code loopt, locked de app de
  worktree. Je kunt hem dan niet weghalen, en er geen tweede Claude Code in starten. Sluit je de
  terminal, dan gaat de lock eraf. Stopt Claude Code terwijl de app dicht is, dan ruimt de app de
  lock op bij de volgende start: hij herkent zijn eigen lock aan het pid en de starttijd van het
  proces. Een lock van Claude Code zelf, of een die je zelf zette, laat de app staan.
- **Start in app**: dezelfde Claude Code, met dezelfde lock, maar in het terminalpaneel onderin
  het venster, met een tab per Claude Code. De app draait hem in een pseudoconsole (ConPTY) en
  toont hem met xterm.js. Ctrl+C kopieert als er iets geselecteerd is, Ctrl+V plakt. Anders dan
  in Windows Terminal stopt Claude Code als de app sluit, met alles wat hij startte; een tab
  sluiten terwijl hij loopt, vraagt eerst of dat mag.
- **Open in Claude Desktop**: een nieuwe Claude Code-sessie in de Code-tab van Claude Desktop,
  met de worktree als werkmap, via de link `claude://code/new?folder=…`. Claude Desktop vraagt
  eerst of je de map vertrouwt, ook als je dat eerder deed. Die sessie is geen proces van de app:
  de worktree krijgt geen lock, de cockpit ziet niet of ze loopt, en Remove houdt haar niet tegen.
  Kent Windows geen app voor `claude://`, dan zegt de app dat Claude Desktop ontbreekt; Claude
  Desktop registreert die links pas als hij een keer gestart is.
- **Add to merge queue**: zie de merge-wachtrij hieronder.
- **Merge into main…**: altijd met een merge-commit, zodat History laat zien wat van welke agent
  kwam. Eerst toont de app het merge-dossier (zie hieronder), met het bericht om aan te passen. Bij
  een conflict ga je naar Changes, zoals bij elke merge. Verandert de branch bestanden binnen een
  grens, dan noemt het dossier die met de redenen, en kun je pas mergen na een extra vinkje.
- **Remove…**: de worktree weghalen, en desgewenst zijn branch (terug te halen met Undo). Werk dat
  nog niet gecommit is, gaat naar de prullenbak. Een worktree waar een agent in draait, blijft staan.
- **New agent…**: een worktree `.claude/worktrees/<naam>` op een nieuwe branch `agent/<naam>`,
  vanaf de branch van de tab. Met een **Task** start Claude Code meteen met die opdracht als eerste
  prompt; kies waar: in een terminalvenster, in de app (het terminalpaneel), of niet. Met 2 of 3
  **Attempts** zie Best-of-N hieronder.

De app zet `/.claude/worktrees/` in `.git/info/exclude` zodra er agent-worktrees zijn. Dat bestand
is lokaal. Zo staan de mappen van de agents niet als niet-gevolgd in Changes.

### Best-of-N: één opdracht, meer pogingen

Kies je bij **New agent…** 2 of 3 pogingen, dan maakt de app de worktrees `<naam>-1` tot en met
`<naam>-N` op `agent/<naam>-1` enzovoort, allemaal vanaf de branch van de tab, en start in elk
Claude Code met dezelfde opdracht. Bestaat een van die namen al, dan maakt hij er geen.

De opdracht gaat als los argument naar Claude Code, nooit via een shell: wat erin staat (`&`, `|`,
`%`, `^`, aanhalingstekens, regeleinden) komt letterlijk aan. Met de installer van Anthropic is
`claude` een programma (`claude.exe`) en kan dat zo. Is hij met npm geïnstalleerd (`claude.cmd`),
dan start de app `node` met het script van Claude Code zelf, omdat `cmd.exe` die tekens als
commando zou lezen; herkent hij de shim niet, dan zegt hij dat en start hij niets. Een opdracht van
één woord weigert de app: Claude Code leest bijvoorbeeld `update` als eigen commando.

In de lijst staan de pogingen onder hun opdracht. Kies je de opdracht, dan staan ze rechts naast
elkaar: commits en diffstat, hoe lang elke poging liep (van het begin tot de laatste wijziging, of
tot nu als er een agent draait), de staat in de merge-wachtrij met de tests, het aantal testrondes,
de review, en de agent-smells die de wachtrij in de proef-merge vond (de plekken staan in de
tooltip). **Test all in the merge queue** zet ze allemaal in de rij: die test en reviewt ze één
voor één, zonder te mergen.

**Pick this one** (ook in de details van een poging en in het rechtsklikmenu) vraagt eerst, zet de
poging dan in de merge-wachtrij en haalt de andere pogingen weg zoals **Remove…** met hun branch:
ongecommit werk gaat naar de prullenbak, en Undo haalt elke branch terug. Draait er in een andere
poging nog een agent, of is die als tab open, dan kan het nog niet. De gekozen poging is daarna een
gewone agent-worktree.

Welke worktrees bij elkaar horen, staat in de instellingen van de app (`agentGroups` in
`settings.json`, per repository), met de opdracht en de begintijd. Niet in de repository: een agent
zou zijn groep anders zelf kunnen aanpassen. Zijn alle pogingen weg, dan vergeet de app de groep.

### Merge-wachtrij

Werken er meer agents tegelijk, dan zet de merge-wachtrij hun branches één voor één klaar, zodat
elke branch getest is tegen main zoals het is ná de vorige merge. Een branch komt in de rij met
**Add to merge queue**, of vanzelf als de agent `done` meldt met `report_status`.

Per branch maakt de app een **proef-merge**: de merge-commit die *Merge into main…* zou maken, maar
zonder main, de branch of de werkmap van de agent aan te raken. Daarop:

- draait het **testcommando** (knop in de toolbar, bijvoorbeeld `task test`), in een tijdelijke,
  verse checkout van de proef-merge, zoals CI. Installeer dus eerst wat nodig is, bijvoorbeeld
  `npm ci && npm test`. Het draait met `CI=true` (dan stoppen tools als vitest na één keer), zonder
  venster, en hoogstens 20 minuten; afbreken stopt ook alles wat het startte. Het commando staat
  per repository in de instellingen van de app, niet in de repository: een repository die je kloont,
  kan zo niet bepalen wat er op je machine draait. Zonder testcommando telt alleen of de merge
  schoon is. Is er nog geen, dan stelt de dialoog er een voor uit `composer.json`, `package.json`
  en `go.mod` in de hoofdwerkmap (bijvoorbeeld `composer install && composer test` of
  `npm ci && npm test`); dat voorstel kijk je na en sla je zelf op. De checkouts staan in
  `git-client-mx-trials` in de tijdelijke map en gaan na de test weg. Stopte de app tijdens een
  test, dan ruimt hij bij de volgende start op wat ouder is dan een half uur (de test mag 20
  minuten, plus marge): zo raakt hij nooit een test die een ander proces nog draait.

  Op Windows kan het testcommando per repository **in WSL** draaien (*Run in WSL* in de dialoog,
  met de standaarddistributie of een gekozen distributie): git-processen zijn daar veel goedkoper,
  en een suite die er duizenden start, duurt dan seconden in plaats van minuten. De proef-merge
  wordt dan uitgecheckt zoals git op Linux dat doet (LF, wat `core.autocrlf` ook zegt), in dezelfde
  tijdelijke map; de app start `wsl.exe --exec sh -c <script>` met `/mnt/c/...` als map (via
  `wslpath` als de schijven elders hangen). Het commando draait in een login-shell (`sh -l`, dus
  met het PATH uit `~/.profile`) met `GIT_CONFIG_GLOBAL=/dev/null` en `GIT_CONFIG_NOSYSTEM=1`: de
  globale config in WSL kan naar de Credential Manager van Windows wijzen. Git in WSL kan de
  repository vanuit de checkout niet bereiken (het `.git`-bestand wijst naar een Windows-pad), en
  dat is zo bedoeld: Linux-git zou de worktrees met Windows-paden als verdwenen zien.
  Afbreken sluit de stdin van `wsl.exe`; een waakhond in het script stopt dan de hele procesgroep
  in WSL (alleen `wsl.exe` stoppen laat de Linux-processen doorlopen). Ontbreekt WSL of de
  distributie, dan staat dat als fout op de kaart en gaat er niets naar de agent; de app valt nooit
  stil terug op `cmd.exe`. Bisect gebruikt hetzelfde testcommando, maar draait het nog in de shell
  van de app. Met echte WSL testen: `GIT_CLIENT_MX_WSL_TEST=Ubuntu-24.04 go test -run InRealWSL
  ./internal/services` op Windows; de gewone tests hebben geen WSL nodig.
- kijkt **Claude** na wat de branch binnenbrengt, als er een API-sleutel is (zie Claude in de app).
  De diff gaat daarvoor naar Anthropic. De bevindingen staan op de kaart; ze houden de merge niet
  tegen.
- zoekt de app naar **tekenen dat de agent de lat lager legde** (*Lowered the bar?* op de kaart),
  in wat de proef-merge binnenbrengt: een overgeslagen test (`it.skip`, `xit`, `t.Skip`,
  `markTestSkipped`, Pest `->skip()`, `pytest.mark.skip`) of een verwijderd testbestand; een
  onderdrukte melding (`@phpstan-ignore`, `eslint-disable`, `//nolint`, `@ts-ignore`,
  `@ts-expect-error`, `# type: ignore`, `# noqa`); een nieuwe fout of hogere `count` in een
  PHPStan-baseline; een lager `level`, nieuwe `ignoreErrors` of `excludePaths` in
  `phpstan.neon(.dist)`, of `<exclude>` in `phpunit.xml(.dist)`; elke wijziging in
  `eslint.config.*`, `.eslintrc*` of `.golangci.*`; een bijgewerkte snapshot (`*.snap`,
  `__snapshots__/`); en een lege `catch`, `except: pass` of losse `recover()`. Het zijn vaste
  patronen, zonder Claude en dus zonder dat er iets de deur uit gaat, en geen oordeel: een
  `//nolint` met een goede reden telt ook. Ze houden de merge niet tegen, maar het merge-dossier
  bij **Merge into main** noemt ze bovenaan. `vendor/`, `node_modules/` en `*.min.js` tellen niet mee.

Een kaart zegt *Waiting*, *Testing…*, *Ready to merge*, *Conflicts* of *Failed*, met de uitvoer van
de tests op verzoek. **Merge into main** op een kaart die klaar is, toont eerst het merge-dossier, en
zet dan precies de geteste commit in main (een fast-forward naar de proef-merge), met Undo. Mergen
doet de app nooit zelf. Verschuift main of de branch van de agent, dan begint een kaart opnieuw; na
een merge geldt dat voor de hele rij. **Retry** na een gerepareerde test, **Remove** haalt een branch
uit de rij en stopt zijn test.

### Merge-dossier

Vóór elke merge van een agent-branch, bij *Merge into main…* en bij *Merge into main* op een kaart,
toont de app het verhaal van de branch in één paneel:

- **Why**: de vragen en de aanpak uit `refs/notes/agents` (`record_intent`) bij de commits sinds
  main, elke vraag één keer, met de aanpak van alle commits eronder;
- **Agent reported**: de laatste melding van `report_status`;
- **Merge queue**: de testuitslag, de agent-smells (de eerste tien met hun plek) en de review van
  Claude, als de branch in de rij staat;
- **Commits** sinds main (zonder merges), en hoeveel bestanden en regels de merge binnenbrengt.

Daaronder staat het **merge-commitbericht**, dat zegt waarom, niet alleen welke branch. Zonder
API-sleutel is het een sjabloon uit het dossier: `Merge branch 'agent/x': <de eerste vraag>`, met de
vragen, de melding en de commits eronder. Met een API-sleutel schrijft Claude het (Haiku, één
aanroep); de vragen, de melding, de onderwerpen en de bestandsnamen gaan daarvoor naar Anthropic, de
diff niet. Je past het bericht aan voor je merget.

In de wachtrij werkt dat anders, omdat de hash moet blijven wat getest is. Het bericht zit al in de
proef-merge: de wachtrij maakt het vóór de tests, met Claude als de merge schoon is en er een
API-sleutel is, anders met het sjabloon. Een ander bericht is een andere commit. Pas je het aan, dan
wordt de knop **Retest with this message**: de wachtrij maakt een nieuwe proef-merge met jouw bericht
en test opnieuw, en daarna merge je die. **Use the suggested message** gaat terug naar het voorstel.

**Send to agent** staat op een kaart waar de agent iets moet herstellen: een gefaalde test, een
conflict, tekenen dat hij de lat lager legde, of fouten en waarschuwingen van de review. De app
stelt een korte opdracht samen: het testcommando met de exitcode en het eind van de uitvoer
(hoogstens 100 regels en 8 KB), de bestanden met een conflict, de smells met soort, plek en regel,
en de bevindingen als `bestand:regel`. Erachter de vraag het te herstellen zonder tests over te
slaan of meldingen te onderdrukken, te committen en `report_status done` te melden; dan test de rij
de branch opnieuw. Ook een kaart die klaar is maar smells of bevindingen heeft, krijgt de knop: of
de agent ermee aan de slag moet, kies jij. Een test die niet kon starten of een git-fout geeft geen
opdracht: dat ligt niet aan de branch.

- Draait de agent in de app (**Start in app**), dan zet de app de opdracht in zijn terminal en
  verstuurt hem, en toont het paneel die terminal. Werkt Claude Code nog, dan komt de opdracht na
  zijn beurt aan de beurt.
- Vraagt Claude Code op dat moment iets, zoals toestemming voor een tool, dan neemt hij de opdracht
  niet aan. De app ziet dat (zie hieronder), drukt dan geen Enter, en zet de opdracht op het
  klembord.
- Draait de agent elders (een eigen terminal, Claude Desktop), dan gaat de opdracht naar het
  klembord. De agent kan hem ook zelf lezen met `get_queue_feedback`.

Hoe de app tekst indient bij Claude Code, uitgezocht met Claude Code 2.1.327 in de pseudoconsole
van de app:

- Claude Code zet bracketed paste aan (`ESC[?2004h`), en ConPTY geeft dat door. De app plakt de
  opdracht als één geheel (`ESC[200~` … `ESC[201~`), met `\r` als regeleinde, zoals xterm.js
  plakt, en stuurt daarna `\r` (Enter). Zonder bracketed paste stuurt de app niets: elk
  regeleinde zou dan een losse opdracht versturen.
- Een plak met Enter erachter, ook 120 regels lang en in één keer geschreven, verstuurt Claude
  Code als één bericht. Terwijl hij werkt, zet hij het in zijn rij.
- Vraagt Claude Code toestemming (*Do you want to create …? 1. Yes*), dan negeert hij de plak,
  maar kiest Enter de gemarkeerde optie, en voert hij de tool dus uit. Daarom wacht de app tot de
  eerste regel van de plak, met een eigen kenmerk (`request 3f9a2c`), in de uitvoer verschijnt
  (zonder escapecodes en witruimte vergeleken), hoogstens drie seconden. Pas dan gaat de Enter.
- Stuurtekens en escapecodes in de opdracht haalt de app eruit: testuitvoer zou anders de plak
  kunnen beëindigen en de rest als toetsen laten tellen.
- `TestClaudeCodeShowsAPaste` in `internal/desktop` controleert het eerste deel met een echte
  Claude Code, zonder iets naar Anthropic te sturen:
  `GCMX_REAL_CLAUDE=1 GCMX_REAL_CLAUDE_DIR=<map> go test ./internal/desktop -run TestClaudeCodeShowsAPaste -v`.
  Draai hem na een nieuwe versie van Claude Code, in een map die Claude Code al vertrouwt.

Hooks (19 nov. 2026), uitgezocht met Claude Code 2.1.328: de app start Claude Code met
`--settings <bestand>` (opties staan vóór `--`, de opdracht erna). Het bestand
(`<instellingenmap>/hooks/<geheim>.json`, een geheim per terminal, weg na het stoppen) heeft vier
hooks van `type: "http"` die naar een listener van de app gaan (`AgentHooks`, 127.0.0.1 op een poort
die het systeem kiest, want een vaste kan gereserveerd zijn):
`UserPromptSubmit` en `PostToolUse` betekenen *werkt*, `Stop` *klaar voor een opdracht*, en een
`Notification` van soort `permission_prompt`, `elicitation_dialog`, `elicitation_url_dialog` of
`agent_needs_input` betekent *wacht op de gebruiker*; `idle_prompt` is weer *klaar*.

- `--settings` voegt toe aan wat de gebruiker zelf heeft; zijn eigen hooks blijven werken. Dat
  `hooks` via `--settings` werkt, staat niet in de documentatie, maar is met 2.1.328 gecontroleerd.
- `Stop` komt niet bij een onderbreking met Esc: de stand blijft dan op *werkt* staan tot de
  volgende hook. `PostToolUse` zet een *wacht op toestemming* terug zodra de tool klaar is.
- In een map die Claude Code nog niet vertrouwt, vraagt hij eerst om vertrouwen en komen er
  geen hooks; dan is de stand onbekend en blijft de echo het vangnet. Is de stand *wacht op de
  gebruiker*, dan dient de app niets in (geen plak, geen Enter) en gaat de opdracht naar het
  klembord.
- `TestClaudeCodeReportsItsHooks` in `internal/desktop` start een echte Claude Code met een
  instellingenbestand in een map met een spatie en wacht op `UserPromptSubmit` en `Stop`. Het kost
  één kort antwoord van het model: `GCMX_REAL_CLAUDE=1 GCMX_REAL_CLAUDE_DIR=<vertrouwde map> go test ./internal/desktop -run TestClaudeCodeReportsItsHooks -v`.

Wil je dat agents hun status melden, zet dan het MCP-endpoint aan (zie hierboven) en zet in de
`CLAUDE.md` van het project bijvoorbeeld:

```
Report your progress with the git-client-mx tool report_status: when you start, at milestones,
when you wait for me, and when you are done or blocked. Use your working directory as worktree.
Before you change files, call who_edits with them; if another worktree already changes one,
avoid it or ask me first, and if one is inside a boundary, ask me first. After each commit, call
record_intent with my request and your approach. After you report done, call get_queue_feedback
later; if the merge queue found something, fix it.
```

`report_status` verandert niets aan git en vraagt dus geen bevestiging. Hij werkt alleen voor een
worktree van een repository die in de app open is. Meldingen staan alleen in het geheugen van de
app. Bij `waiting` mag de agent tot vier korte antwoorden meegeven (`options`, elk hoogstens 80
tekens, één regel); het question-dossier toont ze als keuzes naast een eigen antwoord.
`WorktreeService.Answer` geeft het antwoord terug: als prompt in de terminal van de app waarin de
agent draait (en meldt dan voor hem `working`), anders alleen de tekst, voor het klembord.

`who_edits` zegt per bestand welke andere worktrees het al veranderen: ongecommit in hun werkmap,
of in commits die nog niet in de basis zitten, met wat die agent meldde. Ook dat verandert niets.
De instructies van het MCP-endpoint vragen agents al om het te gebruiken; de regel in `CLAUDE.md`
maakt het steviger.

`record_intent` bewaart na een commit op welke vraag de agent hem schreef, met zijn aanpak, als git
note onder `refs/notes/agents`. Historie toont dat onder het commitbericht (*Why this commit*), en
Blame zet een icoon bij de commit, met de vraag in de tooltip en *Why: …* in het rechtsklikmenu. Een
note verandert de commit niet (de hash blijft), en git pusht notes alleen als je erom vraagt: de
vragen blijven op je eigen machine. Wil je ze toch delen, dan kan dat met de hand:
`git push origin refs/notes/agents`.

### Grenzen voor agents

Paden waar agents niet zonder jouw akkoord aan komen, met de reden: bijvoorbeeld
`database/migrations/**` (*Migrations run on production*), `.github/**` of `composer.lock`. Een
soort CODEOWNERS voor agents. Je zet ze per repository met de knop **Boundaries** in de toolbar van
de cockpit; ze gelden voor de hoofdwerkmap en al zijn worktrees.

Een pad werkt zoals in `.gitignore`: `*` binnen een map, `**` over mappen heen, een naam zonder `/`
op elk niveau (`composer.lock` ook in een submap), en een map dekt alles erin. Anders dan in
`.gitignore` kent het geen `!` om uit te zonderen, mag `\` als scheidingsteken, en tellen
hoofdletters niet mee.

De app kan een agent niet tegenhouden als hij schrijft. Hij meldt het, en bewaakt de merge:

- `who_edits` noemt de grens en de reden voordat de agent begint, en vraagt hem eerst met jou te
  overleggen; de instructies van het MCP-endpoint zeggen hetzelfde;
- de cockpit markeert een worktree die er toch aan zit;
- **Merge into main…** en **Merge into main** in de wachtrij: het merge-dossier noemt bovenaan de
  bestanden en de redenen (*Inside a boundary*), en **Merge** kan pas na het vinkje dat je ze
  bekeek. Alleen wat in eigen commits zit telt, want alleen dat komt mee.

De grenzen staan in de instellingen van de app (`settings.json`), niet in de repository: een agent
werkt in een eigen branch, en zou een bestand met grenzen daar zelf kunnen versoepelen.

## Claude in de app

Loop je vast, bijvoorbeeld met een merge die niet wil, dan zoekt Claude uit wat er aan de hand is
in de repository die open is. Hij kijkt rond met git-commando's die alleen lezen, stelt een plan
voor en voert dat uit zodra jij het goedkeurt. Vlak daarvoor legt de app een herstelpunt vast;
**Restore** in het gesprek zet alles terug. Pushen, niet-gevolgde bestanden weggooien, een
branch met eigen commits verwijderen en een stash weggooien vragen daarna nog een keer.

1. Maak een API-sleutel op console.anthropic.com.
2. Open **Settings**, plak de sleutel bij **Claude** en kies **Save**. De app controleert hem
   bij Anthropic en bewaart hem met DPAPI versleuteld in `assistant-secrets.dat`, naast
   `settings.json`. Kies daar ook het model (standaard Claude Opus 5.5).
3. Open het paneel met de knop met de sterretjes in de top bar, of kies **Let Claude fix
   this** bij een foutmelding.

Gesprekken kosten tokens op je eigen Anthropic-account; onder het invoerveld staat hoeveel.

Wat Claude van git ziet, gaat naar Anthropic. Wachtwoorden en tokens in remote-URL's en in
`http.extraHeader` haalt de app er eerst uit; een geheim dat in een bestand of commit staat niet.

## Sneltoetsen

| Toets | Doet |
|---|---|
| Ctrl+K | Command palette: elk commando, elke branch en elke recente repository |
| Ctrl+1 … Ctrl+6 | Changes, History, Branches, Stashes, Worktrees, Lost & found |
| Ctrl+, | Settings |
| Ctrl+Shift+F / L / P | Fetch, pull, push |
| Ctrl+Shift+A | Paneel van Claude |
| Ctrl+Shift+Z | De laatste actie ongedaan maken |
| Ctrl+Enter | Committen (in het commitbericht) |

In een tekstveld of de merge-editor werkt alleen Ctrl+K; de rest is daar van het veld zelf.

## Opbouw

```
main.go              bootstrap: services registreren, venster openen
internal/git         git aanroepen en uitvoer parsen; weet niets van Wails
internal/services    de API voor de frontend en de MCP-server; weet niets van Wails
internal/mcp         het MCP-endpoint voor Claude Code: JSON-RPC over HTTP, tools, bevestiging, auditlog
internal/assistant   Claude in de app: de agentlus, de lijst met toegestane git-commando's, herstelpunten
internal/desktop     wat wel Wails of Windows nodig heeft: native dialogen, het klembord, een terminal met Claude Code, een pseudoconsole
internal/repo        watcher op de git-metadata (meldt repo:changed)
internal/settings    recente repositories, instellingen van MCP en Claude, de kluis met tokens en sleutel
internal/trash       prullenbak van het besturingssysteem
internal/askpass     git en ssh vragen via een dialoog in de app om wachtwoord of passphrase
internal/rebaseedit  de app als editor van git bij een interactieve rebase: todo-lijst en berichten
internal/credstore   de logins van git in Windows Referentiebeheer: lijst en verwijderen
internal/sshkeys     SSH-sleutels in ~/.ssh: lezen, maken, waarvoor ~/.ssh/config ze gebruikt
internal/forge       de forge achter de remote herkennen, en de CI-status van een commit (GitHub, GitLab, Forgejo/Gitea)
frontend/            Angular-workspace
  bindings/          gegenereerd door wails3, niet met de hand wijzigen
  src/app/core       Backend (enige toegang tot de bindings), stores, thema
  src/app/features   de weergaven
  src/app/shared     gedeelde UI en hulpfuncties
```
