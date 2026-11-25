# git-client-mx — plan

Een desktop-GUI om git-repositories te beheren: een Angular-frontend die draait in een
Wails v3-venster, met een Go-backend die de geïnstalleerde `git` aanstuurt. Een ingebouwde
MCP-server geeft Claude Code toegang tot dezelfde functies, en Claude helpt in de app zelf als je
vastloopt.

## Stand van zaken

| Mijlpaal | Status |
|---|---|
| M0 — Fundament | Klaar (13 nov. 2026) |
| M1 — Wijzigingen en commit | Klaar (13 nov. 2026) |
| M2 — Historie | Klaar (13 nov. 2026) |
| M3 — Branches en sync | Klaar (13 nov. 2026) |
| M4 — Hunk- en regel-staging | Klaar (13 nov. 2026) |
| M5 — Merge en conflicten | Klaar (13 nov. 2026) |
| M6 — Ingebouwde MCP-server | Klaar (13 nov. 2026) |
| Claude in de app | Klaar (14 nov. 2026) |
| Stash in de app | Klaar (14 nov. 2026) |
| Ongedaan maken | Klaar (14 nov. 2026) |
| Acties op commits | Klaar (14 nov. 2026) |
| Commitbericht van Claude | Klaar (14 nov. 2026) |
| Claude in de merge-editor | Klaar (14 nov. 2026) |
| Review door Claude | Klaar (14 nov. 2026) |
| Bestandshistorie en blame | Klaar (14 nov. 2026) |
| Betere diff | Klaar (14 nov. 2026) |
| Vanzelf ophalen | Klaar (14 nov. 2026) |
| Command palette en sneltoetsen | Klaar (14 nov. 2026) |
| Meerdere repositories in tabs | Klaar (14 nov. 2026) |
| Na de MVP | Nog te kiezen |

## Genomen beslissingen

| Onderwerp | Keuze | Waarom |
|---|---|---|
| Git-backend | `git` CLI vanuit Go, output in porcelain/`-z`-formaten parsen | Volledige feature-set (rebase, worktrees, LFS); credentials, hooks en config gedragen zich precies als in de terminal. |
| Desktop-shell | Wails v3 (`github.com/wailsapp/wails/v3` v3.1.0, 1 nov. 2026) | Meerdere vensters (bijv. aparte diff- of merge-vensters), nettere gegenereerde bindings, systray. |
| Frontend | Angular 22: standalone, zoneless, signals, `OnPush`, strict TypeScript | Huidige Angular-standaard; signals passen goed bij events die van buiten Angular komen. |
| UI-basis | Angular CDK + Angular Aria (`@angular/aria`) + eigen SCSS-design | Zie toelichting hieronder. |
| MVP-scope | Status, stagen, diff, commit, historie met graph, branches + sync, hunk/regel-staging, merge-conflicten | — |
| Claude Code | Ingebouwde MCP-server (M6) op dezelfde servicelaag als de GUI | Claude Code ziet wat de GUI ziet, en acties lopen via dezelfde validatie en bevestiging. |
| Minimale git | 2.40 | Ingebouwd in M0 (`git.MinimumVersion`); oudere versies krijgen een melding. |
| Diff-viewer | Eigen renderer met CDK virtual scroll | Licht, en regel-selectie voor hunk-staging (M4) past er direct in. Syntax highlighting komt later met een losse highlighter. |
| Bestandenlijst | Lijst, met schakelaar naar boom | Beide met Angular Aria (listbox en tree); de keuze wordt onthouden. |
| Weggooien | Eerst naar de prullenbak, dan `git restore` | Een vergissing is terug te halen, zoals in GitHub Desktop. Lukt de prullenbak niet, dan verandert er niets. |
| Merge-editor | Drie versies (ons, basis, hun) boven een bewerkbaar resultaat in CodeMirror 6 | Gekozen in M5. Een echte teksteditor (ongedaan maken, zoeken, regelnummers) zonder er zelf een te schrijven. |
| Lokale wijzigingen bij merge/rebase | Git laat beslissen | Zoals bij wisselen (M3): een merge gaat door als hij je werk niet raakt, een rebase weigert met de melding van git. |
| Fast-forward bij een merge | Per merge kiezen (`--no-ff`-vinkje) | Zonder vinkje volgt het je git-config (`merge.ff`). |
| MCP-techniek | Eigen JSON-RPC over Streamable HTTP, zonder SDK | Gekozen in M6, zoals docker-swarm-mx: vier berichten volstaan, geen jwt/oauth2/x/tools erbij, en elke controle (host, origin, token) vóór de rest. |
| MCP-bereik | Alleen de repository die open is in de app | Claude ziet wat de app toont; een andere repo lees je door hem eerst te openen. Geen padparameter in de tools. |
| Navigatie | Top bar met repository- en branch-menu en de sync-knoppen, daaronder tabs | Na M6, in plaats van de zijbalk: die was grotendeels leeg, en de diff en de merge-editor krijgen zo de volle breedte. Zoals GitHub Desktop. |
| MCP-acties | Stagen/unstagen, committen, branch wisselen/maken, fetch/pull/push | Per groep aan te zetten (standaard uit), elke actie apart bevestigen in de app, alles in een auditlog. |

### Over Radix

Radix Primitives is een React-bibliotheek en is niet bruikbaar in Angular zonder React mee
te bundelen. Hetzelfde idee (headless, toegankelijke primitives, eigen styling) bestaat in
Angular als:

- **Angular Aria** (`@angular/aria`, 22.2.7): officieel, van het Angular-team. Headless
  patronen zoals listbox, tree, menu, tabs, toolbar en grid. Dit is de standaardkeuze; de
  eerste echte inzet is de bestandenlijst in M1.
- **Angular CDK**: virtual scroll, overlay, dialog, drag-drop, clipboard, a11y-utilities.
- **ng-primitives** (0.131.x): community-bibliotheek die expliciet op Radix lijkt. Alleen
  inzetten als Aria/CDK iets mist.

## Architectuur

```
┌──────────────────────── Wails v3-venster ────────────────────────┐
│  Angular 22                                                      │
│   features/ (changes, diff, history, branches, sync, conflicts)  │
│   core/state   — stores met signals                              │
│   core/wails   — Backend: wrapper om bindings + events           │
└──────────────┬──────────────────────────────▲────────────────────┘
               │ bindings (aanroepen)         │ events (repo:changed,
               ▼                              │ progress, askpass)
┌──────────────────────── Go-backend ──────────┴───────────────────┐
│  internal/desktop   — wat Wails nodig heeft (dialogen, vensters) │
│  internal/mcp       — MCP-endpoint voor Claude Code              │
│  internal/services  — de API: validatie, DTO's, foutcodes        │
│  internal/repo      — repo-sessie, cache, file-watcher (M1)      │
│  internal/git       — runner, parsers, patch-builder, graph      │
└──────────────┬───────────────────────────────────────────────────┘
               ▼
           git.exe (gebruikers-installatie, ≥ 2.40)
```

`internal/services` en alles daaronder weten niets van Wails. Daardoor kunnen de Wails-bindings
en de MCP-server dezelfde services aanroepen, en is alles met een gewone `go test` te testen.

### Projectstructuur

```
git-client-mx/
├─ main.go              # bootstrap: services registreren, venster openen
├─ Taskfile.yml, build/ # wails3 build- en dev-configuratie
├─ internal/
│  ├─ git/              # weet niets van Wails; puur en goed testbaar
│  ├─ services/         # API voor frontend en MCP
│  ├─ desktop/          # Wails-specifiek: dialogen
│  ├─ repo/             # watcher op de git-metadata
│  ├─ settings/         # recente repo's (os.UserConfigDir, of GIT_CLIENT_MX_SETTINGS)
│  ├─ trash/            # prullenbak van het besturingssysteem (nu alleen Windows)
│  └─ mcp/              # MCP-endpoint: JSON-RPC, tools, bevestiging, auditlog
├─ frontend/            # Angular 22-workspace
│  ├─ bindings/         # gegenereerd door wails3, niet met de hand wijzigen
│  ├─ eslint-rules/     # de eigen opmaakregels (uit booking-mx)
│  └─ src/app/{core,shared,features,testing}
└─ docs/
```

### Go-backend

- **Runner** (`internal/git`): `exec.CommandContext` met losse argumenten, nooit via een
  shell. Elke aanroep krijgt een `context` zodat lange acties (fetch, push, grote log) te
  annuleren zijn; de services nemen die context als eerste parameter, en Wails koppelt hem
  aan een annuleerbare promise in de frontend.
  - Vaste opties: `-c core.quotepath=false`, `-c color.ui=false`, `GIT_TERMINAL_PROMPT=0`
    (anders hangt git op een prompt die niemand ziet), `GIT_EDITOR=true`, en
    `--no-optional-locks` voor leesacties (`Runner.Read`) zodat we de terminal van de
    gebruiker niet blokkeren.
  - Windows: git starten met `CREATE_NO_WINDOW`, anders flitst er bij elke aanroep een
    consolevenster.
- **Foutcodes**: services geven een `services.Error{code, detail}`; Wails zet die als `cause`
  in de afgewezen promise, de frontend maakt er een `AppError` van en vertaalt de code naar
  een Nederlandse melding.
- **Parsers**: `status --porcelain=v2 -z`, `log` met een eigen format en `%x00`/`%x1e` als
  scheidingstekens, `for-each-ref --format`, unified diff naar hunks en regels,
  `ls-files -u` voor conflicten.
- **Graph**: lanes worden in Go berekend uit `log --topo-order` met parents. De frontend
  krijgt per rij kant-en-klare lane-informatie en tekent alleen. Resultaat per repo-staat
  cachen en in pagina's uitserveren.
- **Patch-builder** (voor hunk/regel-staging): bouwt uit een selectie van regels een
  geldige patch met herberekende hunk-headers en past die toe met `git apply --cached`
  (unstagen met `-R`, discarden zonder `--cached`).
- **Watcher**: `fsnotify` op `.git` (`HEAD`, `index`, `refs/`, `MERGE_HEAD`,
  `rebase-merge/`) en de werkmap, met debounce; daarna een `repo:changed`-event. Extra
  refresh bij focus van het venster als vangnet.
- **Credentials**: HTTPS gaat via Git Credential Manager (zit in Git for Windows), SSH via
  ssh-agent. Als vangnet `internal/askpass`: de app-binary zelf staat in `GIT_ASKPASS` en
  `SSH_ASKPASS` (met `SSH_ASKPASS_REQUIRE=force`). Start git hem, dan herkent `main` dat aan de
  omgeving, vraagt het antwoord via een TCP-verbinding op 127.0.0.1 (met een geheim token) aan
  de draaiende app, en stopt. De app toont de vraag als dialoog; het antwoord wordt nergens
  bewaard. Beheren (logins, SSH-sleutels, identiteit) staat onder "Na M6: credentials en
  identiteit".

### Frontend

- `core/wails/backend.ts`: de enige plek die gegenereerde bindings en `@wailsio/runtime`
  importeert. Stores en components praten met `Backend`, nooit direct met bindings; tests
  vervangen hem door `createFakeBackend()` uit `src/app/testing`.
- `core/state`: stores met signals: `SystemStore`, `RepositoryStore` (open repo, recente
  lijst), `ChangesStore` (status, selectie, diff, acties; ververst op `repo:changed` en bij
  focus, en voegt gelijktijdige verversingen samen), `CommitStore` en `HistoryStore`
  (log in pagina's, filters, gekozen commit met bestanden en diff).
- Gedeelde UI in `shared/`: `DiffPanel` (kop, meldingen, onder elkaar of naast elkaar) op
  beide pagina's, `fileBadge` met de globale `tone--*`-kleuren, en de `Splitter` staand of
  liggend.
- Hash-routing (`#/changes`): bij herladen vraagt de webview altijd `index.html` op.
- Lijsten (status, historie, diff-regels) altijd via CDK virtual scroll.
- Design tokens als Sass-maps in `src/styles/_tokens.scss`, uitgegeven als CSS custom
  properties; licht, donker of systeem, compacte IDE-achtige dichtheid, volledig bedienbaar
  met toetsenbord.

### Beveiliging

De bindings geven JavaScript in het venster feitelijk toegang tot git op de schijf van de
gebruiker. Een XSS-lek is daarmee meteen ernstig.

- Repo-inhoud (commit-messages, bestandsnamen, diffs) nooit via `innerHTML` of
  `bypassSecurityTrust*`; alleen via Angular-templates.
- Strikte CSP in `index.html` (alleen `'self'`; `style-src 'unsafe-inline'` voor Angular).
  Daarom staat `inlineCritical` uit in de productiebuild: die zet een `onload`-handler op de
  stylesheet-link.
- Argument-injectie voorkomen: gebruikersinvoer (branch-, remote-, padnamen) altijd na
  `--end-of-options` of `--`, en refnamen valideren met `git check-ref-format`. Let op: `reset`
  en `checkout` kennen `--end-of-options` pas sinds git 2.44 (daarvoor: "option
  '--end-of-options' must come before non-option arguments"), en bij `cherry-pick` en `revert`
  beschermt het pas vanaf 2.44. Daar staat de revisie vóór een `--` en houdt validatie vooraf
  (`ValidHash`, geen naam die met `-` begint) een optie tegen.
- Services valideren hun invoer in Go; de frontend is geen vertrouwde partij (zie
  `RepositoryService.Open`: alleen absolute paden).

## Mijlpalen

Elke mijlpaal levert een werkende, bruikbare app op.

### M0 — Fundament ✅

Opgeleverd:
- Wails v3.1.0-project met Angular 22-workspace in `frontend/`; Taskfiles draaien op
  `ng serve` (dev, poort 9245) en `ng build` (embed vanuit `frontend/dist`). iOS, Android en
  de Docker-server-image uit de template zijn verwijderd.
- `internal/git`: runner (zie hierboven), versie-detectie, werkmap en HEAD bepalen
  (branch, detached, nog geen commits).
- Services: `SystemService.GitInfo`, `RepositoryService.Open`, `DialogService.ChooseDirectory`.
- App-shell: zijbalk met repository en weergaven, versleepbare splitter (ook met toetsenbord),
  statusbalk, thema licht/donker/systeem, startscherm. Weergaven zijn nog placeholders.
- Tooling: ESLint met `angular-eslint` en de huisregels (geen Prettier), `golangci-lint` v2,
  Vitest. `wails3 task test` en `wails3 task lint`.
- Tests: 21 Go-tests (met echte git in tijdelijke repo's, geïsoleerd van de config van de
  ontwikkelaar) en 22 Vitest-tests.

Bevindingen:
- `wails3 dev` met `ng serve` werkt, inclusief live reload door de proxy van Wails heen.
- **Server-modus** (`wails3 task run:server`) serveert de app op http://localhost:8080 met
  werkende bindings in een gewone browser. Dat is de route voor E2E-tests met Playwright.
  Native dialogen werken daar niet ("file dialogs not available in server mode"), dus voor E2E
  is een manier nodig om een repo op pad te openen (recente repo's in M1).
- Gebruik geen `./...` voor Go-commando's: `frontend/node_modules` bevat npm-pakketten met
  losse Go-bestanden. De Taskfile gebruikt `./internal/...`.
- `wails3 task common:update:build-assets` zet `build/ios` terug; daarna weer verwijderen.
- `npm audit`: 10 meldingen (moderate), allemaal `minimatch` in de ESLint-toolchain. Alleen
  voor ontwikkeling, niet in de gebouwde app.

### M1 — Wijzigingen en commit ✅

Opgeleverd:
- Recente repo's in `internal/settings` (`%APPDATA%\git-client-mx\settings.json`, max. 12),
  op het startscherm te openen en te vergeten. `GIT_CLIENT_MX_SETTINGS` wijst een ander
  bestand aan, voor tests en E2E.
- `Workspace`: services werken alleen in een repository die via `Open` geopend is; paden uit
  de frontend moeten lokaal zijn (`filepath.IsLocal`).
- Status (`status --porcelain=v2 -z`), stagen, unstagen (ook op een branch zonder commits, en
  bij een hernoeming gaat het oude pad automatisch mee), weggooien via de prullenbak, en
  diffs voor werkmap, index en niet-gevolgde bestanden.
- Paden gaan via stdin (`--pathspec-from-file`) en zijn altijd letterlijk
  (`GIT_LITERAL_PATHSPECS=1`): geen grens aan de opdrachtregel, en een bestand dat `[ab].txt`
  heet is geen patroon.
- Commit en amend; "niets te committen" wordt vooraf bepaald met `git diff --cached --quiet`
  in plaats van de (vertaalbare) melding van git te lezen.
- Watcher (`internal/repo`) op `.git`, de gedeelde map en `refs/` met submappen; meldt
  `repo:changed` na 250 ms rust. De frontend ververst daarop, en bij focus van het venster.
- Frontend: wijzigingenpagina met conflicten, gestaged en wijzigingen (lijst of boom),
  knoppen per regel en per groep, Enter staget/unstaget, Delete gooit weg na bevestiging (CDK
  Dialog), diff onder elkaar of naast elkaar, commitpaneel met tekenteller en Ctrl+Enter.
- Tests: 59 Go-tests (waarvan één alleen met `GIT_CLIENT_MX_TRASH_TEST=1`, omdat die de echte
  prullenbak gebruikt) en 52 Vitest-tests. Handmatig doorgeklikt in server-modus met een
  demo-repository: openen uit de recente lijst, selecteren, naast elkaar, stagen, boom,
  hernoeming, weggooien-dialoog, commit, amend, en verversen na `git add` in de terminal.

Bevindingen:
- **Angular Aria-listbox in `follow`-modus** selecteert zelf het eerste item zolang er niets
  gekozen is. Met meerdere lijsten en één gedeelde selectie pakken die elkaar de selectie
  eindeloos af (NG0103). Oplossing: de listbox `readonly`, zodat Aria alleen navigeert, en de
  selectie volgt de focus (`focusin`). `changes-page.spec.ts` vangt dit; de tree heeft het
  probleem niet.
- **fsnotify** kan (nog) niet recursief watchen via de publieke API. Bewerkingen in de werkmap
  ziet de app daarom pas bij focus van het venster. Een eigen recursieve watcher met
  `ReadDirectoryChangesW` kan later, als dat nodig blijkt.
- **Prullenbak** werkt alleen op Windows (`SHFileOperationW` met `FOF_ALLOWUNDO`); past een
  bestand er niet in, dan vraagt Windows eerst. Op andere platforms mislukt weggooien netjes
  (`unsupported`). Volgt uit de platformkeuze.
- **Server-modus** ondersteunt ook de events (via een WebSocket), dus de hele flow is in een
  gewone browser te testen.
- Het bundelbudget staat op 1 MB (waarschuwing) en 2 MB (fout): de app laadt van de eigen
  schijf, niet over een netwerk.

Bewust nog niet:
- Een lijst tekent hoogstens 2000 bestanden (Aria heeft alle opties nodig voor de navigatie;
  virtual scroll in de lijst kan later).
- Geen syntax highlighting en geen diff van een conflict (gecombineerde diff, M5).
- Uitzetten van amend laat het ingevulde bericht staan.

### M2 — Historie ✅

Opgeleverd:
- `git log --date-order --decorate=full` met NUL- en RS-scheiding; refs als branch, remote,
  tag of losgekoppelde HEAD (`origin/HEAD`, stash en notes vallen weg). "Alle branches" is
  `--branches --remotes --tags HEAD`, niet `--all`.
- Graph (`internal/git/graph.go`): banen met de verwachte volgende hash, vrije banen worden
  hergebruikt, elke nieuwe tip en merge-ouder krijgt een kleur. Per rij lijnen in drie soorten
  (rechtdoor, naar de commit, van de commit), die de frontend als SVG tekent.
- `HistoryService.Log` in pagina's van 300 commits. De graph-toestand blijft per repository
  bewaard, zodat de volgende pagina naadloos aansluit; begint de frontend elders, dan rekent de
  service de graph tot daar opnieuw uit. Een test bewaakt dat pagina's precies dezelfde graph
  geven als alles in één keer.
- Filters: tekst in het bericht en auteur (letterlijk, zonder hoofdlettergevoeligheid, en samen
  als AND) en een pad. Gefilterd is er geen graph, want de lijnen zouden niet kloppen.
- Commit-details met volledig bericht, auteur en committer, ouders (klikbaar), en de bestanden
  ten opzichte van de eerste ouder (`diff-tree`, ook voor de eerste commit en voor merges),
  met diff per bestand.
- Revisies uit de frontend moeten een hash zijn (`ValidHash`) en staan na `--end-of-options`.
- Frontend: commitlijst met virtual scroll, laadt bij het naderen van het einde de volgende
  pagina; toetsenbord met pijltjes, Page Up/Down, Home en End (`aria-activedescendant`).
  Daaronder de details en de diff, met verschuifbare splitters.
- Tests: 79 Go-tests en 67 Vitest-tests. Doorgeklikt in server-modus met een demo-repository
  van 717 commits met branches, merges en een tag: drie pagina's laden, graph over de
  paginagrenzen, merge-details, tekstfilter, alleen de huidige branch, verversen na een commit
  in de terminal, en toetsenbordnavigatie.

Bevindingen:
- **Store pas aangemaakt bij het eerste bezoek**: het effect op de repository-root draaide
  ná `activate()` en brak het eerste laden af. Het effect reset nu alleen als de root echt
  verandert; een test vangt dit.
- **Virtual scroll in jsdom** tekent zonder layout geen rijen; tests geven de viewport via
  een mock van `clientHeight` een hoogte.
- **Regeleinden**: met `core.autocrlf=true` checkt Git Go-bestanden met CRLF uit, en dan klaagt
  `gofmt`. `.gitattributes` houdt `*.go`, `*.sh`, `go.mod` en `go.sum` op LF.

Bewust nog niet:
- Zoeken op hash, en een relatieve datum ("3 uur geleden").
- De graph kapt af boven 24 banen; banen schuiven niet in, dus een vrije baan midden in de
  graph blijft leeg tot hij hergebruikt wordt.
- Na een wijziging in de repository wordt alleen de eerste pagina vergeleken; een nieuwe ref
  diep in de historie verschijnt pas na opnieuw laden.

### M3 — Branches en sync ✅

Keuzes: een divergente pull vraagt elke keer merge of rebase (met "onthouden" als
`pull.rebase` in de repo-config); bij wisselen met ongecommitte wijzigingen beslist git
(meenemen als het kan, anders een melding); de askpass-helper zit erin.

Opgeleverd:
- `for-each-ref` voor branches (met upstream en ahead/behind uit `upstream:track`) en tags (ook
  geannoteerde, naar hun commit).
- Branchacties: wisselen, een remote branch uitchecken als lokale die hem volgt, aanmaken (vanaf
  HEAD, een branch of een tag), hernoemen en verwijderen. Verwijderen controleert zelf of de
  commits in HEAD of de upstream staan; zo niet, dan `not_merged` en vraagt de app nog een keer.
  Namen gaan langs `check-ref-format --branch`, en bestaande namen moeten in de lijst van git
  staan voordat ze terug naar git gaan.
- Sync: `RunProgress` leest stderr regel voor regel (ook `\r`) en stuurt `sync:progress`-events.
  Fetch haalt alle remotes op met `--prune`. Pull = fetch van de upstream-remote, dan niets,
  fast-forward, of merge/rebase. Push zonder upstream gaat naar origin (of de enige remote) met
  `--set-upstream`; een weigering komt uit `--porcelain`, niet uit de vertaalbare melding.
  Annuleren stopt git via de context. Eén synchronisatie per repository tegelijk (`busy`).
- Askpass (zie Credentials hierboven), getest met echte `git credential fill` via de
  test-binary én via de gebouwde GUI-exe.
- Frontend: sync-balk in de zijbalk (Ophalen, Pull ↓n, Push ↑n of Publiceren, voortgang met
  Annuleren, korte uitkomst of fout), branchespagina (lokaal, per remote, tags, filter, acties
  per regel), dialogen voor pull-strategie, invoer en askpass.
- Tests: 108 Go-tests (twee alleen met een omgevingsvariabele, zie ONTWIKKELEN.md) en 87 Vitest-tests.
  Doorgeklikt in server-modus met een bare remote, een tweede kloon en een HTTP-servertje dat
  om Basic-authenticatie vraagt: askpass van begin tot eind (de server kreeg precies wat in de
  dialoog stond), pull met keuzedialoog, rebase met conflict, geweigerde push, uitchecken,
  verwijderen in twee stappen, ongeldige en geldige nieuwe branch.

Bevindingen:
- **Git for Windows zet `pull.rebase=false` in de systeemconfig** (de standaard van de
  installer). Daardoor zou de app nooit vragen. `PullRebase` leest de scope mee
  (`--show-scope`) en negeert `system`; alleen een keuze in de repo of de globale config telt.
- **`rev-parse` kent `--end-of-options` niet** en drukt het letterlijk af. De upstream komt
  daarom uit `for-each-ref refs/heads/<naam>`.
- **`check-ref-format --branch` klapt afkortingen uit** ("@" wordt de huidige branch). Een naam
  die git bij de controle verandert, of "@", wordt afgewezen.
- **Wails meldt een geannuleerde mapkiezer als fout** ("cancelled by user", uit een intern
  package). `DialogService` herkent die tekst en geeft een leeg pad.
- **De GUI-exe als askpass**: werkt, ook met `-H windowsgui`; git krijgt het antwoord via de
  geërfde stdout-pipe.

Bewust nog niet:
- Een remote branch verwijderen (`push --delete`), force push, en remotes beheren.
- Merge of rebase afbreken of voortzetten vanuit de app (M5).
- Bij een fetch met meerdere remotes blijft de fout van één remote staan, ook als de andere
  gelukt zijn.

### M4 — Hunk- en regel-staging ✅

Opgeleverd:
- Patch-builder (`internal/git/patch.go`): bouwt uit de getoonde diff en de gekozen regels
  een patch voor `git apply` (via stdin, `--whitespace=nowarn`), vooruit (stagen) of achteruit
  (unstagen, weggooien). Niet-gekozen regels worden context of vallen weg, zodat de patch
  precies de keuze bevat; de kopregels krijgen nieuwe aantallen en een doorlopende verschuiving.
- Elke keuze draagt de hunk-kop mee. De backend haalt de diff opnieuw op en weigert met
  `stale_diff` als de kop of de regelsoort niet meer klopt; de app ververst dan de diff en
  vraagt opnieuw te kiezen. Er wordt nooit een patch toegepast op een diff die de gebruiker
  niet gezien heeft.
- `StageLines`, `UnstageLines`, `DiscardLines`: alles gekozen valt terug op de gewone
  stage/unstage/discard. Een nieuw, ongevolgd bestand gaat eerst met `add --intent-to-add` de
  index in. Weggooien legt eerst een kopie van het hele bestand in de prullenbak.
- Frontend: in de diff (onder elkaar en naast elkaar) zijn gewijzigde regels aan te klikken
  op de regelnummers, Shift-klik kiest een reeks (ook over hunks heen). Een werkbalk boven de
  diff telt de keuze en heeft Stagen/Weggooien of Unstagen; elke hunk heeft eigen knoppen.
  Weggooien vraagt altijd eerst. De keuze blijft staan als een verversing dezelfde diff
  oplevert, en verdwijnt bij een andere.
- Tests: 131 Go-tests en 103 Vitest-tests. Doorgeklikt in server-modus: twee van de vier
  regels uit een hunk stagen, een hunk unstagen, twee regels weggooien (met kopie in de
  prullenbak), en een bestand dat buiten de app veranderde (`stale_diff`, index onaangeroerd).

Bevindingen:
- **Verwijderde en toegevoegde regels per rij koppelen.** Wie in "-twee +TWEE" alleen het
  paar kiest, verwacht TWEE op de plek van twee. De builder zet daarom de gekozen toevoeging
  direct na de verwijdering die erbij hoort, niet achteraan het blok.
- **"\ No newline at end of file" maakt een hunk ondeelbaar** als een gewijzigde regel die
  markering heeft: half toepassen geeft een bestand dat git zelf niet meer herkent. Zo'n hunk
  gaat alleen in zijn geheel.
- **Hernoemde bestanden in de index** kunnen niet per regel worden ge-unstaged (de patch zou
  het verkeerde pad raken); dat geeft `partial_not_supported`, net als binair, conflict en
  submodule. Een verwijderd bestand weggooien gaat alleen in zijn geheel.
- **CRLF**: met `core.autocrlf=true` toont git de diff al in LF, en `git apply` zet de werkmap
  bij het lezen om en schrijft weer CRLF terug, net als een checkout. Staat een bestand mét CRLF
  in de index, dan blijft de `\r` in de regels staan en gaat hij byte voor byte mee in de patch.
  Beide gevallen zijn getest.

Bewust nog niet:
- Regels kiezen met het toetsenbord (alleen de hunk-knoppen zijn bereikbaar met Tab).
- Een hunk opsplitsen in kleinere hunks zoals `git add -p` met `s`; losse regels kiezen dekt
  dat al.

### M5 — Merge en conflicten ✅

Keuzes: een volledige merge-editor; bij lokale wijzigingen beslist git; `--no-ff` per merge.

Opgeleverd:
- Lopende bewerking (`internal/git/operation.go`): merge, rebase (beide backends),
  cherry-pick, revert en `git am` worden herkend aan hun bestanden in de .git-map, met stap en
  totaal bij een rebase. De status geeft de bewerking mee, met leesbare namen voor beide kanten
  (een branch of tag op die commit, anders de korte hash); de .git-map wordt per repository
  onthouden.
- `OperationService`: mergen (met `--no-ff` als gekozen) en rebasen op een bekende branch,
  remote branch of tag; doorgaan, overslaan en afbreken. Synchronisatie, merge en rebase delen
  één slot per repository. Een conflict is geen fout maar een uitkomst (`conflict`); een stap die
  na het oplossen niets meer toevoegt geeft `empty_step`.
- `ConflictService`: de drie versies uit de index (`ls-files --unmerged`), opnieuw samengevoegd
  met `git merge-file --zdiff3` zodat de basis er altijd bij staat, los van de
  `merge.conflictStyle` van de gebruiker. Oplossen met een hele kant, met verwijderen, met de
  tekst uit de editor, of "markeren als opgelost" voor wie het elders deed (met een controle
  op markeringen). Wat er in de werkmap stond, gaat eerst als kopie naar de prullenbak.
- Frontend: de balk boven elke weergave (wat er loopt, hoeveel conflicten, Merge
  afronden/Doorgaan, Overslaan, Afbreken, met bevestiging). Mergen en Rebasen per branch, remote
  branch en tag. Bij Wijzigingen opent een bestand met een conflict de merge-editor: bovenaan ons,
  basis en hun van het conflict onder de cursor, daaronder het resultaat met gekleurde blokken,
  vorige/volgende en de knoppen Ons, Hun, Beide (twee volgordes) en Basis. Andere conflicten
  (verwijderd aan een kant, binair, te groot) krijgen keuzes voor het hele bestand. Het
  commitpaneel vult bij een merge het voorgestelde bericht in en is geblokkeerd tijdens een
  rebase, cherry-pick of revert.
- Tests: 154 Go-tests en 132 Vitest-tests. Doorgeklikt in server-modus: een merge met twee
  conflicten in één bestand en een aan één kant verwijderd bestand (Hun, Ons, zelf typen,
  ongedaan maken, concept bewaard bij wisselen, opslaan, verwijderen, Merge afronden: een
  merge-commit met twee ouders), en een rebase die bij stap 1 van 2 stopt en na oplossen en
  Doorgaan beide commits met hun eigen bericht bovenop `main` zet.

Bevindingen:
- **"Ons" is bij een rebase de branch waarop je opbouwt**, en "hun" je eigen commit. De app
  noemt de kanten daarom bij naam (`main`, `fafc63c`) en zegt er alleen klein "ons"/"hun" bij.
- **Oplossen gaat via de index**, niet door het bestand te schrijven: `hash-object` van het
  resultaat in repository-vorm, `update-index --index-info` met stage 0 (dat vervangt alle
  conflictversies), dan `checkout-index`. Zo krijgt de werkmap dezelfde regeleinden en filters
  als bij een checkout (getest met `core.autocrlf=true`).
- **Een commit zonder wijzigingen mag tijdens een merge**: wie elk conflict met de eigen versie
  oplost, maakt nog steeds een merge-commit. De controle op "niets gestaged" slaat dan over.
- **`rebase --continue` laat een commit die leeg is geworden zelf weg**; `cherry-pick
  --continue` niet. Dat laatste geeft `empty_step`, met Overslaan als weg. Het onderscheid komt
  uit de toestand na de aanroep, niet uit de (vertaalbare) melding.
- **De markeringen zijn de enige bron in de editor**: na elke wijziging wordt het resultaat
  opnieuw doorzocht. Wie zelf de markeringen weghaalt, heeft dat conflict dus ook opgelost, en
  ongedaan maken werkt voor knoppen en typen samen.
- **CodeMirror in jsdom** meet tekst via `Range.getClientRects`, dat jsdom niet heeft; de test
  vult het met een lege lijst.

Bewust nog niet:
- Interactieve rebase, en cherry-pick of revert starten vanuit de app (voortzetten en afbreken
  kan wel).
- Hernoem-conflicten waarbij de versies onder verschillende paden staan, en octopus-merges
  (alleen de eerste binnenkomende commit krijgt een naam).
- Syntax highlighting in de editor, en de volledige bestanden van ons en hun naast elkaar.
- Een bestand met gemengde regeleinden krijgt bij opslaan het meest gebruikte; tekst die geen
  UTF-8 is, kan alleen als hele kant.

### M6 — Ingebouwde MCP-server voor Claude Code ✅

Keuzes: eigen JSON-RPC zoals docker-swarm-mx; alleen de open repository; alle vier groepen
acties, elk standaard uit en per actie te bevestigen.

Opgeleverd:
- `internal/mcp`: het endpoint op `http://127.0.0.1:39218/mcp` (poort in te stellen),
  overgenomen van docker-swarm-mx: alleen POST met één JSON-RPC-bericht, `Host` moet 127.0.0.1 of
  localhost met de eigen poort zijn (tegen DNS-rebinding), een verzoek met `Origin` wordt
  geweigerd (een browser), Bearer-token in vaste tijd vergeleken, hooguit 1 MB, sessies per
  initialize met de naam van de client. Het token staat met DPAPI versleuteld in
  `mcp-secrets.dat`; de configuratie gaat via het klembord, zonder geschiedenis en cloud, en
  verdwijnt daar na een minuut.
- Tools (17), allemaal op de repository die open is in de app:
  - lezen: `get_state` (repo, branch, bewerking, weergave en selectie in de GUI), `get_status`,
    `get_diff` (werkmap, staged of in een commit, als unified diff), `get_log`, `get_commit`,
    `list_branches`, `get_conflict` (met markeringen in zdiff3-stijl);
  - tonen: `show_file` en `show_commit` zetten de app op dat bestand of die commit;
  - acties: `stage_files`, `unstage_files`, `commit`, `switch_branch`, `create_branch`, `fetch`,
    `pull`, `push`. Alleen als de groep in Instellingen aan staat, en na "Toestaan" in de app
    (standaard heeft Weigeren de focus; zonder antwoord na twee minuten gaat het niet door). De
    bevestiging toont wat er precies gebeurt: de paden, het commitbericht met de gestagede
    bestanden, de branch waar een push heen gaat. Elke uitkomst komt in `mcp-audit.json`.
- Alle tools roepen dezelfde services aan als de GUI (dezelfde instanties, dus ook hetzelfde slot
  per repository). `HistoryService.Commits` leest de log zonder de graph-sessie van de GUI te
  verstoren.
- Frontend: pagina **Instellingen** (aan/uit, poort, stand en laatste aanroep, configuratie
  kopiëren voor Claude Code of Claude Desktop, token vernieuwen, de vier groepen acties, het
  auditlog), de bevestigingsdialoog, en een brug die de GUI-stand meldt en `show_*` uitvoert.
- Tests: 166 Go-tests en 145 Vitest-tests. Doorgelopen in server-modus met curl als client:
  initialize met sessie, 401 zonder token en 403 met `Origin`, de leestools met de echte
  GUI-stand, `show_commit` (de app sprong naar Historie met het bestand gekozen), `stage_files`
  na Toestaan, `commit` na Weigeren (niets gecommit), `push` terwijl synchroniseren uit stond, en
  die drie uitkomsten in het auditlog op de pagina.

Bevindingen:
- **Servermodus**: daar is geen klembord, dus geen configuratie om te kopiëren.
  `GIT_CLIENT_MX_MCP_TOKEN` geeft dan een vast token, alleen voor tests.
- **Een tool zonder padparameter** is eenvoudiger en veiliger: de app bepaalt de repository, en
  de services controleren dat die echt geopend is.
- **Geweigerd is definitief**: de foutmelding zegt het model dat het niet opnieuw moet proberen,
  en een actie die uit staat zegt dat alleen de gebruiker hem kan aanzetten.
- **De kolom met een lange actienaam** liet de pagina Instellingen opzij scrollen in een smal
  venster; de tabel scrolt nu in een eigen vak.

Bewust nog niet:
- Resources en prompts van MCP; alleen tools.
- Een andere repository dan de open repository lezen.
- Merge, rebase en conflicten oplossen via MCP, en regels stagen.
- Het kopiëren naar het klembord is in deze app niet met de hand getest (de servermodus heeft
  geen klembord); de code is die van docker-swarm-mx.

### Na M6: top bar in plaats van zijbalk ✅

- Bovenaan: het repository-menu (CDK Menu: openen, de recente repositories, sluiten), het
  branch-menu (een paneel met zoekveld als combobox: pijltjes en Enter wisselen; een nieuwe
  branch; naar Branches), de sync-knoppen met voortgang of uitkomst ernaast, en rechts het thema
  en Instellingen. Daaronder tabs, met bij Wijzigingen het aantal gewijzigde bestanden.
- Een fout van fetch, pull of push staat als balk onder de top bar (daar past de melding van git),
  net als de balk van een lopende merge of rebase.
- Iconen als kleine SVG's (`shared/ui/icon.ts`): de Unicode-tekens die eerst dienden, waren in
  het lettertype van Windows klein en onduidelijk.
- De merge-editor laadt pas bij een conflict (`@defer`): de eerste lading ging van 1,01 MB naar
  690 kB; CodeMirror (336 kB) komt pas als je hem nodig hebt.
- Bekeken in de echte app op volle breedte; 148 Vitest-tests.

### Na M6: Claude in de app ✅

Keuzes: Claude stelt een plan voor en de gebruiker keurt het één keer goed; git-commando's via
een vaste lijst; een paneel rechts en een knop bij elke fout.

Opgeleverd:
- `internal/assistant`, zoals de assistent van docker-swarm-mx: de Messages API via
  `anthropic-sdk-go`, streamend, met adaptief denken (weergave "updates": korte meldingen tussen
  de commando's door), effort hoog, prompt caching, en bij een weigering de fallback van de API.
  Standaard Opus 5.5; Sonnet, Haiku en Fable zijn te kiezen. Alleen naar api.anthropic.com: de
  client leest geen `ANTHROPIC_*`-omgevingsvariabelen. De sleutel staat met DPAPI versleuteld in
  `assistant-secrets.dat` en wordt bij opslaan gecontroleerd met een gratis aanroep.
- Twee tools. `git` voert één commando uit zonder shell, na `Check` in `policy.go`: lezen
  (status, log, diff, show, branch -vv, stash list, reflog, …) mag altijd; wat de repository
  verandert (add, commit, stash, merge, rebase, reset, switch, fetch, pull, …) alleen als het
  precies zo in het goedgekeurde plan staat, en elke stap één keer; gevaarlijk (push, clean,
  branch -D, stash drop) vraagt daarna nog een keer. Nooit: globale opties zoals `-c`,
  interactief (`-i`, `-p`), editors, hooks overslaan, de config of remotes veranderen,
  `--exec`/`--upload-pack` en dergelijke, en alles wat niet op de lijst staat (gc, update-ref,
  filter-branch). `propose_plan` toont het plan; vóór "Uitvoeren" verandert er niets.
- Herstelpunt (`restore.go`) vlak voor de eerste wijziging van een plan: HEAD, de branch, alle
  lokale branches, en index plus werkmap als stash-commit, vastgehouden met refs onder
  `refs/git-client-mx/restore/`. Terugdraaien breekt een lopende bewerking af en zet alles terug.
  Midden in een conflict kan git geen stash maken; het herstelpunt zegt dan dat de werkmap er
  niet in zit.
- Frontend: de knop met de sterretjes in de top bar opent het paneel rechts (breedte te slepen en
  onthouden). Het gesprek toont de vraag, de meldingen, elk commando met uitvoer, het antwoord
  (een eigen Markdown-weergave zonder `innerHTML`), het plan met Uitvoeren / Niet doen en een
  opmerking, de bevestiging van een gevaarlijke stap, het herstelpunt met Terugdraaien, en de
  tokens van het gesprek. **Laat Claude dit oplossen** staat bij de fout van fetch, pull en push,
  van de lopende bewerking, van Wijzigingen, het commitpaneel, het conflictpaneel, Branches en het
  branch-menu; **Hulp van Claude** in de balk van een lopende merge of rebase. Instellingen heeft
  een sectie Claude: sleutel, verwijderen en model.
- Tests: 178 Go-tests (de agentlus tegen een nagebootste API: lezen, een wijziging zonder plan
  geweigerd, plan goedkeuren met herstelpunt, een stap maar één keer, push nog een keer gevraagd
  en geweigerd, een plan met een verboden stap komt niet bij de gebruiker; het herstelpunt na
  reset, branch -D en wisselen, en midden in een conflict) en 173 Vitest-tests. In de servermodus
  doorgelopen: het paneel zonder sleutel, een sleutel van de verkeerde vorm, een verzonnen sleutel
  die de echte API afwijst, en **Laat Claude dit oplossen** bij een mislukte push. De
  gespreksregels zijn met nagebootste events bekeken in licht en donker.

Bevindingen:
- **De SDK stuurt de sleutel** in deze versie als `Authorization: Bearer`, niet als `x-api-key`.
- **De tool-invoer staat na het streamen in `Input`**; `JSON.Input` is de lege start.
- **Een voortgangsmelding** gaat pas naar het paneel als het denkblok af is: één regel per
  melding in plaats van losse stukjes.
- **Witruimte in een template met `pre-wrap`** werd zichtbaar als extra spaties rond `code`;
  de inline-weergave staat nu op één regel.

Bewust nog niet:
- Een echt gesprek met Claude is niet in de tests of de controle doorgelopen (dat kost tokens).
- Meer dan één gesprek tegelijk; het gesprek bewaren na sluiten van de app.
- Conflicten laten oplossen door Claude in de merge-editor; nu kan hij alleen hele kanten kiezen
  via git of de gebruiker naar de editor sturen.

### Na M6: stash in de app ✅

Nummer 1 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `git/stash.go` en `StashService`: de lijst (met branch, tijd, eigen bericht of dat van git, en
  of er niet-gevolgde bestanden in zitten), de bestanden en de diff van een stash (ook de
  niet-gevolgde, uit de derde ouder), opbergen, toepassen, toepassen en weggooien, en weggooien.
  Toepassen zet ook terug wat gestaged was (`--index`); kan dat niet, dan gaat het zonder. Bij
  conflicten blijft de stash bewaard. Toepassen en weggooien geven index en hash mee: verschuift
  de lijst intussen (een terminal, Claude), dan is de fout `stale_stash` in plaats van de
  verkeerde stash.
- Een nieuwe fout `local_changes`: git weigert te wisselen, mergen, rebasen of pullen omdat
  lokale wijzigingen overschreven zouden worden. Bij die fout staat **Opbergen en opnieuw
  proberen**: de app bergt de wijzigingen op (met de niet-gevolgde), doet de actie opnieuw en zet
  ze terug. Stopt de actie voor conflicten, dan blijft de stash klaarstaan met **Terugzetten**
  zodra de bewerking klaar is; mislukt hij, dan gaan de wijzigingen meteen terug.
- Frontend: de tab **Stashes** (met het aantal), met de lijst, de gekozen stash met bestanden en
  diff, en de knoppen; **Opbergen** bij Wijzigingen (met omschrijving en de keuze voor
  niet-gevolgde bestanden, die aan staat als er zulke bestanden zijn); een balk onder de top bar
  voor de melding na opnieuw proberen en de stash die nog terug moet.
- Tests: 185 Go-tests en 184 Vitest-tests. In de servermodus doorgelopen met een repository
  waarin wisselen naar een andere branch een lokale wijziging zou overschrijven: de fout met de
  knop, opbergen, wisselen en terugzetten (de wijziging in een andere regel kwam zonder conflict
  mee), en een oudere stash die bleef staan.

Bevindingen:
- **`git stash push -u` liet niet-gevolgde bestanden staan.** Stash ruimt ze op met
  `git clean … :/`, en met `GIT_LITERAL_PATHSPECS=1` uit de runner is `:/` een bestandsnaam.
  Opbergen draait daarom met `--no-literal-pathspecs` (er gaan geen paden mee); de assistent doet
  dat ook voor `stash`.
- **`local_changes` herkent de app aan de Engelse melding** ("would be overwritten by", "or stash
  them"). Een vertaalde git geeft dan een gewone fout, met Claude als uitweg.

### Na M6: ongedaan maken ✅

Nummer 2 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `UndoService` met een logboek per repository in `<git-dir>/git-client-mx/undo.json` (de
  laatste 30 acties). De services leggen na een geslaagde actie vast hoe hij terug kan:
  - **commit**: `reset --soft` naar de vorige HEAD, de wijzigingen staan weer gestaged; de eerste
    commit van een branch maakt de branch weer leeg;
  - **amend**: `reset --soft` naar de commit van voor de aanpassing;
  - **weggooien** (hele bestanden en losse regels): de inhoud ervoor als object, en die komt
    precies zo terug, met dezelfde regeleinden;
  - **branch verwijderen**: de branch terug op dezelfde commit, met zijn upstream;
  - **merge, rebase en pull**: `reset --merge` naar de HEAD ervoor; lokale wijzigingen blijven.
    Stopt zo'n actie voor conflicten, dan komt hij pas in de lijst als hij afgerond is (afronden,
    doorgaan, overslaan of committen); afbreken vergeet hem;
  - **stash weggooien**: `stash store` met het oude onderwerp.
- Vóór het terugdraaien controleert de app of het nog veilig kan: HEAD en branch nog hetzelfde en
  geen bewerking bezig, het bestand niet weer veranderd, geen branch met die naam, de stash niet
  al terug. Zo niet, dan `undo_blocked` met de reden.
- Ook acties via MCP komen in de lijst: die gaan door dezelfde services.
- Frontend: na een actie die terug kan, een balk met **Ongedaan maken** (30 seconden, of tot de
  volgende actie); een knop in de top bar met een menu van de laatste acties, en wat niet meer
  kan grijs met de reden.
- Tests: 190 Go-tests en 190 Vitest-tests. In de servermodus doorgelopen: alles stagen,
  committen, de balk, Ongedaan maken (HEAD terug, de wijzigingen weer gestaged) en het menu.

Bewust nog niet:
- Opnieuw doen (redo) na ongedaan maken; de commit staat nog in de reflog.
- Ongedaan maken van stagen, wisselen van branch en een stash toepassen; die zijn met één klik
  zelf terug te zetten.

### Na M6: acties op commits in Historie ✅

Nummer 3 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- Een menu op een commit: met de rechtermuisknop (of de contextmenutoets) in de lijst, of met
  **Acties** bij de details. Een rechtsklik kiest de commit eerst.
  - **Branch hier maken** (direct wisselen staat aan) en **Tag hier maken** (een lichte tag).
  - **Cherry-pick** naar de huidige branch en **Revert**; niet bij een merge-commit (welke kant?).
    Bij conflicten loopt de bewerking zoals een merge, met de balk bovenaan.
  - **Checkout** (losse HEAD), na een uitleg wat dat betekent.
  - **Resetten naar deze commit**, met een dialoog voor soft, mixed (standaard) of hard en wat
    elk doet. Hard is rood.
  - **Hash kopiëren**.
- Alles kan ongedaan gemaakt worden: cherry-pick en revert met `reset --merge`, een tag
  verdwijnt weer, en een reset gaat terug. Bij een harde reset legt de app eerst index en
  werkmap vast (`stash create`), en ongedaan maken zet die terug; zijn er sindsdien nieuwe
  wijzigingen, dan weigert hij (`worktree_changed`).
- Staan lokale wijzigingen een checkout of cherry-pick in de weg, dan is er ook hier
  **Opbergen en opnieuw proberen**.
- De menustijl is globaal (`styles/_menu.scss`): menu's staan in een overlay en komen nu op
  meer plekken voor.
- Tests: 194 Go-tests en 193 Vitest-tests. In de servermodus bekeken: het menu op de huidige
  commit (cherry-pick, checkout en reset uit) en op een oudere, en de resetdialoog.

### Na M6: commitbericht van Claude ✅

Nummer 4 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `assistant.SuggestCommitMessage`: één aanroep naar Claude Haiku 5.5, zonder tools en zonder
  denken, met de branch, de onderwerpen van de laatste 20 commits (voor taal en stijl), de lijst
  met gestagede bestanden en de gestagede diff (hooguit 60.000 tekens). Het antwoord wordt het
  bericht: de eerste regel de samenvatting, de rest de toelichting; een codeblok of
  aanhalingstekens eromheen gaan eraf.
- Bij het commitbericht de knop **Voorstel van Claude**, alleen met een sleutel en als er iets
  gestaged is. De uitleg bij de knop zegt dat de diff naar Anthropic gaat. Het voorstel vervangt
  wat er stond; een fout van de API staat eronder in gewone woorden.
- Tests: 196 Go-tests (het verzoek tegen een nagebootste API, en het uitpakken van het antwoord)
  en 196 Vitest-tests. Een echt voorstel is niet doorgelopen: de servermodus heeft geen sleutel.

### Na M6: Claude in de merge-editor ✅

Nummer 5 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `assistant.SuggestResolution`: Claude krijgt het resultaat zoals het in de editor staat (met de
  conflicten in diff3-stijl, ook als een deel al is opgelost), de bestandsnaam en de namen van de
  kanten, en geeft per conflictblok de tekst die ervoor in de plaats komt plus een zin uitleg, als
  JSON. Het model uit Instellingen (standaard Opus), met adaptief denken en effort medium;
  streamend. De app controleert het antwoord: precies één voorstel per blok en geen markeringen
  erin.
- In de werkbalk van de merge-editor **Voorstel van Claude** (alleen met een sleutel). De editor
  vervangt alle blokken in één stap, zodat Ctrl+Z het hele voorstel terugdraait; boven de editor
  staat de uitleg per conflict. Opslaan doet de gebruiker zelf. Is het resultaat intussen
  veranderd (een ander aantal conflicten), dan verandert er niets en zegt de app dat.
- Tests: 198 Go-tests (het verzoek tegen een nagebootste API, en het controleren van het
  antwoord) en 198 Vitest-tests (neerzetten, uitleg, opslaan pas na een klik, en een voorstel dat
  niet meer past). Een echt voorstel is niet doorgelopen: de servermodus heeft geen sleutel.

### Na M6: review door Claude ✅

Nummer 6 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `assistant.ReviewStaged`: Claude kijkt de gestagede diff na (hooguit 100.000 tekens) op
  duidelijke fouten, vergeten debugcode, uitgecommentarieerde code en nieuwe TODO's, geheimen,
  bestanden die er niet in horen en conflictmarkeringen. Alleen echte bevindingen in de
  gewijzigde regels, geen smaak. Het antwoord is JSON met een samenvatting en hooguit 15
  bevindingen (fout, let op, tip; met bestand en regel); de app laat onbekende soorten en lege
  meldingen weg en zet de zwaarste bovenaan. Het model uit Instellingen, met adaptief denken.
- Bij het commitbericht naast **Voorstel van Claude** de knop **Review door Claude**. De
  uitkomst staat in een dialoog; **Bekijken** kiest het bestand in de gestagede lijst. De review
  verandert niets en houdt het committen niet tegen.
- Tests: 200 Go-tests en 199 Vitest-tests. Het commitpaneel met de twee knoppen en de dialoog
  met een nagebootste review zijn in de servermodus bekeken; een echte review niet (geen sleutel).

### Na M6: bestandshistorie en blame ✅

Nummer 7 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- **Bestandshistorie**: het padfilter van Historie, en is het pad één bestand in HEAD, dan met
  `--follow`, zodat de commits van voor een hernoeming meekomen.
- **Blame** (`git blame --porcelain`): per regel de commit die hem het laatst veranderde, op een
  commit of in de werkmap (regels die nog niet gecommit zijn, staan apart). Een eigen weergave met
  virtual scroll; hash, auteur en datum alleen bij de eerste regel van een reeks, en een klik
  daarop opent die commit in Historie. Een binair bestand of een bestand met meer dan 50.000
  regels geeft een nette melding.
- Knoppen **Historie** en **Blame** in de kop van het diffpaneel: bij Wijzigingen voor een bestand
  dat er in HEAD al was, bij Historie voor het bestand in de gekozen commit (Blame op die commit,
  niet bij een verwijderd bestand). Vanuit Blame **Historie van dit bestand** en **Terug**.
- Tests: 203 Go-tests en 202 Vitest-tests. In de servermodus doorgelopen: van Wijzigingen naar
  Blame (met een regel die nog niet gecommit is) en van daar naar de historie van het bestand.

### Na M6: betere diff ✅

Nummer 8 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- **Woordniveau** (`shared/diff/word-diff.ts`): verwijderde en toegevoegde regels worden gekoppeld
  zoals in de weergave naast elkaar, en per paar markeert een LCS op woorden, witruimte en
  leestekens wat er binnen de regel veranderde, in een sterkere tint. Niet bij regels langer dan
  500 tekens of met minder dan 30% gemeen: dan zegt het niets meer. Onder elkaar en naast elkaar.
- **Witruimte negeren**: een knop in de kop van elke diff (onthouden, en overal tegelijk). De
  backend geeft dan `--ignore-all-space` mee. Zo'n diff past niet meer als patch, dus losse regels
  en hunks stagen kan dan niet; is alleen de witruimte veranderd, dan zegt de diff dat.
- **Afbeeldingen**: bij een binaire png, jpg, gif, webp, avif, bmp, ico of svg staan voor en na
  naast elkaar, op een geblokte achtergrond en met de afmetingen; als data-URL uit de backend
  (`Images`, `CommitImages`), hooguit 8 MB per kant. Bij Wijzigingen en Historie.
- Tests: 205 Go-tests en 209 Vitest-tests. In de servermodus doorgelopen: een gewijzigde PNG,
  een regel met een andere waarde en andere inspringing, en dezelfde diff met witruimte negeren.

### Na M6: vanzelf ophalen ✅

Nummer 9 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `SyncService.FetchInBackground`: `fetch --all --prune` zonder iets te vragen. De runner zet
  daarvoor de askpass-variabelen leeg en geeft `GCM_INTERACTIVE=never`,
  `SSH_ASKPASS_REQUIRE=never` en `GIT_TERMINAL_PROMPT=0` mee (`Runner.RunQuietly`): een remote
  die een wachtwoord wil, laat het ophalen mislukken in plaats van een dialoog te tonen. Zegt of
  er opgehaald is (niet zonder remotes); busy als er al iets loopt.
- `AutoFetchStore`: 15 seconden na het openen van een repository en daarna elke 10 minuten
  (instelbaar bij Instellingen → Synchroniseren: uit, 5, 10, 15 of 30 minuten; onthouden per
  machine). Niet tijdens een andere synchronisatie. De statusbalk zegt "Opgehaald om …", of
  "Vanzelf ophalen mislukt" met de melding van git als tooltip. Met de hand ophalen of pullen telt
  ook.
- Tests: 207 Go-tests en 214 Vitest-tests (met nep-tijd). In de servermodus doorgelopen met een
  repository met een remote achter een testserver die om een wachtwoord vraagt: de statusbalk
  meldde de mislukking, er kwam geen dialoog, en de server kreeg alleen een verzoek zonder
  credentials.

Bewust nog niet:
- Een remote met een wachtwoord in de achtergrond toch ophalen (met een opgeslagen wachtwoord van
  de credential manager lukt dat wel; alleen vragen gebeurt niet).

### Na M6: command palette en sneltoetsen ✅

Nummer 10 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `Commands` (`features/palette/commands.ts`): alle commando's op één plek, met wat er open is:
  naar een weergave, ophalen, pull (met dezelfde vraag om merge of rebase als de knop), push of
  publiceren, alles stagen, opbergen, een nieuwe branch, wisselen naar elke lokale branch, de
  laatste actie ongedaan maken, het paneel van Claude, een repository openen of sluiten, de
  recente repositories, Instellingen, het thema en witruimte negeren. Wat nu niet kan, staat grijs.
- **Command palette** met Ctrl+K of de knop in de top bar: bovenin het venster, zoeken op woorden
  in naam en groep (wat ermee begint eerst), pijltjes en Enter; een combobox met
  `aria-activedescendant`.
- **Sneltoetsen**: Ctrl+1 tot en met Ctrl+4 voor de weergaven, Ctrl+, voor Instellingen,
  Ctrl+Shift+F/L/P voor ophalen, pull en push, Ctrl+Shift+A voor Claude en Ctrl+Shift+Z voor de
  laatste actie ongedaan maken. In een tekstveld of de editor alleen Ctrl+K.
- Tests: 207 Go-tests en 218 Vitest-tests. In de servermodus doorgelopen: Ctrl+K, zoeken, en
  Ctrl+2 naar Historie.

### Na M6: meerdere repositories in tabs ✅

Nummer 11 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- Backend: de watcher volgt meerdere repositories tegelijk (een sessie per hoofdmap); sluiten
  laat alleen die repository los. De services werkten al per root, en de werkruimte hield al een
  set open repositories bij.
- `RepositoryStore`: de open repositories als tabs, met de actieve. Openen voegt een tab toe (of
  wisselt naar de tab als hij al open is); sluiten maakt de tab ernaast actief, en pas zonder tabs
  gaat de app naar het startscherm. De rest van de app werkt met de actieve repository en laadt
  opnieuw bij een wissel, net als vroeger bij een andere repository. De tabs en de actieve komen
  na een herstart terug (localStorage); wat niet meer bestaat, valt weg.
- Een tabstrook boven de top bar, vanaf twee open repositories: wisselen, sluiten met het kruisje
  of de middelste muisknop, en + voor nog een. Tijdens een synchronisatie, merge of rebase kan
  er niet gewisseld worden. In de command palette Volgende en Vorige repository (Ctrl+PageDown en
  Ctrl+PageUp) en Naar … per tab. MCP werkt op de actieve tab (die meldt de GUI).
- Tests: een globale test-setup maakt localStorage voor elke test leeg (keuzes lekten anders
  tussen testbestanden). 208 Go-tests en 222 Vitest-tests. In de servermodus doorgelopen: twee
  repositories openen, wisselen, en na herladen staan de tabs er weer.

Bewust nog niet:
- Een gesprek met Claude, de selectie en de scrollpositie per tab bewaren; wisselen begint die
  opnieuw, zoals het openen van een andere repository.
- Synchroniseren in een tab die niet actief is.

### Na M6: CI op Codeberg ✅

Nummer 12 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- Forgejo Actions in `.forgejo/workflows/ci.yml`, bij elke push en pull request (niet als alleen
  documentatie verandert) en met de hand. Twee jobs op `codeberg-medium`, naast elkaar:
  - Go: de tests op Linux zonder cgo met `-tags purego` (de Linux-backend van Wails 3.1 laadt
    GTK en WebKit pas bij het starten, dus de runner heeft geen headers nodig), `golangci-lint`
    v2.15.0 voor Linux en voor Windows (`GOOS=windows`: het klembord, de dialogen en de
    prullenbak), en een Windows-build. Een lege `frontend/dist` volstaat voor `go:embed`.
  - Frontend: `npm ci`, ESLint, Vitest en de productiebuild met de budgetten.
- Beide jobs lokaal doorgelopen in verse containers (`golang:1.27`, `node:24`), met alleen de
  bestanden uit Git: Go 151 s, frontend 144 s met een koude `npm ci`. Ruim binnen de 10 minuten
  van `codeberg-medium`.
- Gevonden op Linux: `TestValidPath` verwachtte dat `C:/abs.txt` overal ongeldig is, maar
  `filepath.IsLocal` volgt het platform; dat geval (en `NUL`) test nu alleen op Windows.
- `wails_windows_amd64.syso` uit Git: de Windows-build maakt dat bestand tijdelijk en gooit het
  daarna weg; een build die toevallig liep tijdens een commit, nam het mee. `*.syso` staat nu
  in `.gitignore`.

Achterhaald (23 nov. 2026): Actions aanzetten op Codeberg en een gedeelde runner zijn niet meer
nodig. De workflows draaien op de eigen runner (`runs-on: knorretje`, commit `266d8d9`); zie CI in
[ONTWIKKELEN.md](ONTWIKKELEN.md).

Bewust nog niet:
- Controleren of `frontend/bindings` bij de Go-code past (dat vraagt `wails3` in de CI).
- Tests op Windows zelf: Codeberg heeft alleen Linux-runners.
- End-to-end-tests: nummer 13.

### Na M6: end-to-end-tests met Playwright ✅

Nummer 13 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- Playwright 1.64 in `frontend/e2e`, tegen de app in de servermodus. `npm run e2e:build` bouwt de
  frontend en `bin/git-client-mx-server` (zonder cgo: op Linux halen een paar Wails-pakketten
  anders ook in de servermodus GTK binnen); `npm run e2e` start de server via `serve.mjs` met een
  eigen git-config, eigen instellingen en een voorbeeldrepository in de recente lijst.
- Elke test maakt zijn eigen repository (`fixtures.ts`) en opent die via de bewaarde tabs, de weg
  die de app na een herstart ook neemt; alleen de mapkeuze kan in de servermodus niet. De test
  van het startscherm draait als eerste (een eigen project), want de recente lijst houdt er
  twaalf en de andere tests duwen de voorbeeldrepository eruit.
- Negen tests: openen vanaf het startscherm; stagen, diff, committen en ongedaan maken; een
  wijziging uit de terminal; historie met details en zoeken; een branch maken en wisselen;
  opbergen en terugzetten; pushen en pullen met een bare remote op schijf; de command palette en
  sneltoetsen; twee repositories in tabs, ook na herladen.
- Een derde CI-job: Chromium (alleen de headless shell), de server, de tests, en bij een fout
  het rapport als artifact. In de runner-image van Codeberg (4 CPU, 8 GB) doorgelopen: zo’n 170 s,
  en 25 van 25 groen met `--repeat-each=3 --retries=0`. Lokaal op Windows in de geïnstalleerde
  Edge, met hoogstens vier workers: git starten is daar traag.
- Gevonden: de app vroeg de stashlijst op terwijl een pop de laatste stash weghaalde; git meldt
  dan "bad revision 'refs/stash'" en de app gaf een fout. Dat is nu een lege lijst.
- Gevonden in de tests zelf: op Linux is de app zo snel dat lijsten er al staan voordat een test
  klikt; de knoppen Vanaf hier heten "Nieuwe branch vanaf …", dus "Nieuwe branch" moet exact.

Bewust nog niet:
- Conflicten en de merge-editor, Claude (vraagt een API-sleutel), MCP, en de askpass-dialoog
  (vraagt een remote met een wachtwoord).
- Schermafdrukken vergelijken.

### Na M6: installer, updates en ondertekenen ✅

Nummer 14 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- `.forgejo/workflows/release.yml`: bij een tag `v*` een release op Codeberg met de
  Windows-installer en `SHA256SUMS`. De versie komt uit de tag (in de exe via `-X
  main.appVersion` en de versie-informatie, in de installer via `INFO_PRODUCTVERSION`), de
  release-notes zijn de commits sinds de vorige tag. `wails3` gaat er zonder cgo in
  (`-tags purego`), anders wil hij op Linux GTK.
- De NSIS-installer per gebruiker (`%LOCALAPPDATA%\Programs`, zonder UAC), in het Nederlands, en
  op de laatste pagina de app starten.
- Ondertekenen met `build/windows/sign.sh` (osslsigncode), alleen als de secrets
  `SIGN_PFX_BASE64` en `SIGN_PFX_PASSWORD` er zijn: de exe, en via `!finalize` en
  `!uninstfinalize` ook de installer en de uninstaller, met een tijdstempel van DigiCert.
- `internal/update`: de nieuwste release via de Forgejo-API, de versie vergelijken
  (major.minor.patch, een pre-release is ouder), de installer ophalen en controleren met
  `SHA256SUMS`. Alleen van dezelfde server als de API, en de bestandsnaam zonder map.
- `UpdateService`: alleen in een release-build voor Windows (de workflow zet
  `-X main.updateSource=<host>/<eigenaar>/<naam>`); een eigen build en de servermodus zoeken niet.
  Install haalt de installer op, start hem en sluit de app.
- Frontend: `UpdateStore` zoekt een halve minuut na het starten en daarna elke dag, stil (geen
  melding als het niet lukt). Een nieuwere versie staat rechts in de statusbalk; de dialoog toont
  de notes, met Bijwerken, Release bekijken en Later (die versie niet meer melden). Bij
  Instellingen: de versie, vanzelf zoeken aan of uit, en Nu zoeken.
- Tests: 13 Go-tests (update, service, instelling) en 10 Vitest-tests. De release-workflow in de
  runner-image van Codeberg doorgelopen met een zelfgemaakt certificaat: 189 s, alles ondertekend
  en geverifieerd, `sha256sum -c` in orde. De installer ook lokaal gebouwd met NSIS voor Windows;
  de UI in de servermodus nagekeken met ingespoten state.

Nog aan de gebruiker:
- Een code-signing-certificaat kopen en in de secrets zetten; zonder waarschuwt SmartScreen.
- De eerste release (`git tag v0.2.0 && git push origin v0.2.0`) en de installer een keer zelf
  installeren: dat is nog niet gedaan, want het installeert de app op deze computer.

Bewust nog niet:
- De updater van Wails 3.1 (`pkg/updater`): die vervangt de exe zelf en wil ed25519-handtekeningen,
  maar zijn providers kennen Codeberg niet zonder eigen feed. Kan later, zeker met een eigen
  sleutel voor handtekeningen.
- De Authenticode-handtekening van een gedownloade installer controleren in de app; nu alleen de
  SHA-256 uit de release.
- Een MSIX voor de Microsoft Store, en macOS of Linux.

### Na M6: credentials en identiteit ✅

Nummer 15 van [ROADMAP.md](ROADMAP.md).

Opgeleverd:
- **HTTPS-logins** (`CredentialService`, `internal/credstore`): de logins die de Git Credential
  Manager (of git-credential-wincred) in Windows Referentiebeheer zet, gelezen met
  `CredEnumerateW` op `git:*` (doelnaam, gebruiker, datum; nooit het geheim). Een
  refresh-token (`git:https://refresh_token.host`) hoort bij de login van die host en gaat bij
  verwijderen mee, anders maakt de GCM de login er stil weer mee aan. Verwijderen kan alleen voor
  een id uit de lijst. Toevoegen gaat via `git credential approve` (met een token), of
  `credential fill` gevolgd door `approve` (aanmelden: de GCM toont zijn eigen venster, anders
  askpass), zodat de helper bepaalt hoe hij bewaart. Zonder helper, met een andere helper of een
  andere `credentialStore` zegt de app waarom er geen lijst is.
- **Herstel bij een geweigerde login**: `git.FindAuthProblem` herkent "Authentication failed",
  "could not read Username", 401/403 en "Permission denied (publickey)"; de fout wordt
  `auth_failed` met de remote erbij. Bij HTTPS: **Sign in again** vergeet de login
  (`credential reject` plus de referenties van die host) en doet de fetch, pull of push opnieuw
  (`SyncStore.retry`). Bij SSH: naar de sleutels bij Instellingen.
- **SSH-sleutels** (`SSHKeyService`, `internal/sshkeys`): de sleutels in `~/.ssh` met type,
  vingerafdruk, passphrase ja of nee, en voor welke hosts `~/.ssh/config` ze gebruikt. Een nieuwe
  Ed25519-sleutel met `golang.org/x/crypto/ssh` (geen passphrase op de commandoregel), nooit over
  een bestaande; verwijderen naar de prullenbak.
- **Identiteit** (`IdentityService`): `user.name` en `user.email` globaal en per repository, met
  waar de gebruikte waarde vandaan komt (`--show-scope`, ook via includeIf). Een commit zonder
  identiteit geeft `no_identity`, met **Set name and email** in het commitpaneel.
- Frontend: bij Instellingen de secties Identity en Credentials (`?section=identity`,
  `credentials` of `ssh-keys` scrolt erheen), twee commando's in de palette, en de knoppen in de
  foutbalken. De askpass-dialoog zegt nu dat de credential helper een werkend wachtwoord kan
  onthouden.
- Tests: 24 Go-tests en 21 Vitest-tests. In de servermodus doorgelopen: de secties, aanmelden met
  annuleren in askpass, een eigen identiteit in de voorbeeldrepository, de dialoog voor een
  sleutel, en `?section=ssh-keys` in het donkere thema.

Bevindingen:
- **Een eigen `GIT_CONFIG_GLOBAL` isoleert de credential helper niet.** Met
  `credential.helper=manager` in een test verwijderde `credential reject` echte logins uit
  Windows Referentiebeheer. Tests gebruiken daarom `store --file` of de nep-helper
  `!true manager`; de echte Referentiebeheer-test draait alleen met
  `GIT_CLIENT_MX_CREDENTIAL_TEST=1` en een eigen voorvoegsel.
- `git config <key> -- <waarde>` zet de waarde op "--" (dat is een value-pattern); het moet
  `git config -- <key> <waarde>` zijn.

Security-review (17 nov. 2026), en wat eruit is opgelost:
- **Tokens naar Anthropic**: de assistent mag `git remote -v`, `remote get-url` en
  `config --list`/`--get` draaien, en die tonen een token in een remote-URL of
  `http.extraHeader` letterlijk. `redactSecrets` (`internal/assistant/redact.go`) haalt
  wachtwoorden en tokens uit URL's, Authorization-headers en config-regels met een sleutel als
  `extraheader`, `password` of `token`, in de uitvoer van commando's, in `git status` aan het
  begin en in de foutmelding waarmee een gesprek begint.
- **Stuurtekens in een adres**: `loginURL` weigert een stuurteken, ook gecodeerd (`%0d`). Git
  vóór de fix voor CVE-2024-52006 (januari 2025) gaf een CR uit de gebruikersnaam of het pad door
  aan de helper, die hem als nieuw veld kon lezen. Git 2.54 weigert het zelf ook.
- **Oude git**: de app accepteert git vanaf 2.40.0. `ProtectsCredentialProtocol` meet of git het
  credential-protocol beschermt (met alleen de helper `!true`; een test bewijst dat de echte
  helper niet meedoet), en bij git-credential-wincred telt ook de fix voor CVE-2025-48386 (2.50.1
  en de backports). Mist er een, dan waarschuwt HTTPS logins.
- **Apparaatnamen**: een sleutel `NUL` liet de privésleutel in het NUL-apparaat verdwijnen
  terwijl `NUL.pub` wel bleef (gezien op Windows 11). Namen van Windows-apparaten, ook met
  extensie, en een punt aan het eind worden nu geweigerd.
- **Sign in again** vergelijkt hosts nu in kleine letters en zonder standaardpoort, en de
  gebruiker zonder op hoofdletters te letten; het refresh-token wordt verwijderd met de doelnaam
  zoals hij in Referentiebeheer staat.
- **Een sleutel verwijderen** kan alleen nog voor een sleutel uit de lijst, zoals bij logins.
- In orde bevonden: geen aanroep geeft een geheim terug; wachtwoorden gaan via stdin naar git;
  Wails logt argumenten alleen op Debug en releasebuilds loggen niets; geen HTML-sinks in de
  frontend; de servermodus houdt andere origins en DNS-rebinding tegen; MCP geeft de nieuwe
  services niet door.

Bewust nog niet:
- Een verbinding over SSH testen (`ssh -T`), ssh-agent beheren, en een sleutel aan een host
  koppelen in `~/.ssh/config`.
- Een remote omzetten tussen HTTPS en SSH, en per remote een account kiezen
  (`credential.<url>.username`).
- Logins van een helper buiten Referentiebeheer (store, cache) tonen.

### Na M6: security-review van de rest van de app ✅

Security-review (17 nov. 2026) van wat de review van credentials niet bekeek: git-aanroepen,
paden, de assistent, MCP, de servermodus, de updater, de instellingen, de frontend en de
dependencies. Wat eruit is opgelost, allemaal in `Check` (`internal/assistant/policy.go`):
- **Lezen dat geen lezen was.** Deze commando's gingen als "alleen lezen" door, dus zonder plan en
  zonder vraag. Een prompt-injectie in een commitbericht of bestand kan Claude ze laten draaien:
  - `grep -O<programma>` (`--open-files-in-pager`) start een programma via de shell: code
    uitvoeren zonder bevestiging. Nu geweigerd, ook samen met andere korte opties (`-iO`).
  - `clean -n --no-dry-run -f` en `clean -e -n -f` gooien niet-gevolgde bestanden weg:
    `--no-dry-run` zet de dry run weer uit, en `-e` eet de `-n` op als patroon. Een clean is nu
    alleen lezen met `-n` of `--dry-run` en verder alleen opties zonder waarde; anders vraagt de app
    het, zoals elke clean.
  - `branch --sort=… --del --forc <branch>` en `tag --sort=… --del <tag>` verwijderden zonder
    vraag: git leest een afgekorte optie als de hele, en `--sort`, `--format`, `-a` en `-r` golden
    als lijst. Lezen is nu: zonder naam, of met een optie waar git zelf een lijst van maakt (`-l`,
    `--contains`, `--merged`, …) en dan elke wijziging weigert.
  - `blame --contents`, `blame -S`, `blame --ignore-revs-file`, `grep -f` en `config --file` of
    `--blob` lezen een bestand buiten de repository, en de inhoud ging naar Anthropic (`-S` zet
    elke regel in een foutmelding, `grep -f` een patroon dat geen geldige regex is).
  - `remote show <URL of pad>`: een onbekende naam is voor git een adres, dus verbinding met elke
    server (gegevens in de URL, of een inlogvraag van askpass voor die server). Alleen namen nog.
  - `reflog write` veranderde de reflog; alleen `show`, `list` en `exists` mogen nog.
- **Afkortingen en samengevoegde korte opties.** `Runner.Exec` (alleen voor de assistent) zet
  `GIT_TEST_DISALLOW_ABBREVIATED_OPTIONS`, zodat git `--upload-p`, `--no-verif` en dergelijke
  weigert. `Check` herkent afkortingen daarnaast zelf bij de verboden en de gevaarlijke opties, en
  korte opties in één argument (`commit -nm`, `rebase -xmake`, `branch -Df`).
- Tests: alle commando's hierboven door de agentlus met een nagebootste API (geweigerd; het
  programma liep niet, en het bestand, de branch en de tag zijn er nog; met de oude `Check` gingen
  ze allemaal door), de indeling met wat wel moet blijven werken (`log --merge`,
  `branch --sort=-committerdate`, `clean -nd`, `remote show origin`, `blame --ignore-rev`), en git
  zelf met een afgekorte optie via `Exec`.

In orde bevonden:
- **Git-aanroepen**: invoer staat na `--end-of-options` of `--`, hashes via `ValidHash`, namen via
  `check-ref-format`; `GIT_LITERAL_PATHSPECS` maakt van `:(glob)` een gewone bestandsnaam.
- **Paden**: `validPath` (`filepath.IsLocal`, op Windows ook zonder `:` en apparaatnamen) houdt
  elk pad binnen de repository; weggooien werkt alleen op paden uit de status, een conflict
  oplossen alleen op paden met conflictversies.
- **Herstelpunten**: gemaakt vlak voor de eerste stap van een goedgekeurd plan; terugzetten kan
  alleen met een id uit het eigen bestand in de `.git`-map.
- **MCP**: 17 tools, waarvan 8 acties (stagen, committen, branches, fetch, pull, push); die staan
  per groep uit, vragen elke keer toestemming en komen in het auditlog. Host, `Origin` en token
  gaan voor alles.
- **Servermodus**, nagelopen met curl tegen de echte server: alleen dezelfde origin komt bij de
  bindings. Een andere poort, een andere site, `Origin: null`, een DNS-rebinding-host en
  `Sec-Fetch-Site: cross-site` krijgen 403, ook bij de websocket.
- **Updater**: alleen `https://` op de host uit de build, de installer en `SHA256SUMS` van dezelfde
  server, alleen een nieuwere versie (geen downgrade), en alleen de bestandsnaam in een eigen map
  in `%TEMP%`.
- **Instellingen**: de sleutel staat met DPAPI in `assistant-secrets.dat`, gaat alleen naar
  api.anthropic.com, en een fout van de SDK komt zonder de headers in de app.
- **Frontend**: geen `innerHTML` of `bypassSecurityTrust*`, de eigen Markdown kent geen links, en
  alleen de releasepagina gaat via `Browser.OpenURL` open.
- **Dependencies**: `npm audit --omit=dev` vindt niets. `govulncheck` vindt twee kwetsbaarheden in
  de standaardbibliotheek van de lokale Go 1.27.2 (GO-2026-6859 in net/http, GO-2026-6809 in
  crypto/x509, opgelost in 1.27.4 en 1.27.3); CI en de release nemen met `go-version: '1.27'` de
  nieuwste patch. Verder alleen `x/crypto/openpgp`, dat de app niet aanroept.

Bewust nog niet:
- Het herstelpunt bewaart geen niet-gevolgde bestanden: een goedgekeurd plan met `add -A` en
  `reset --hard`, of `checkout -f`, kan ze kwijtmaken zonder dat de app het nog een keer vraagt.
- Een stap van een plan kan een bestand buiten de repository lezen (`commit -F`,
  `--pathspec-from-file`) of een willekeurige URL ophalen (`fetch <URL>`); de gebruiker ziet het
  commando voluit voordat hij het plan goedkeurt.
- `GIT_TEST_DISALLOW_ABBREVIATED_OPTIONS` geldt ook voor een hook die git bij een stap van de
  assistent start; een hook die zelf afgekorte opties gebruikt, faalt dan.
- De servermodus heeft geen login: een programma zonder `Origin` (geen browser) kan de bindings
  aanroepen, en `GIT_CLIENT_MX_MCP_TOKEN` wordt niet op vorm gecontroleerd. Het is een testbuild
  (`-tags server`) die niet in de release zit.
- Askpass vergelijkt het token niet in vaste tijd: 32 willekeurige bytes, alleen op 127.0.0.1 en
  alleen in de omgeving van git.

### Na M6: agent-cockpit ✅

Nummer 16 van [ROADMAP.md](ROADMAP.md) (18 nov. 2026): een weergave **Worktrees** voor parallelle
agents van Claude Code, die elk in een eigen worktree werken.

Opgeleverd:
- **Git-laag** (`internal/git/worktree.go`):
  - `Worktrees` leest `worktree list --porcelain -z`, met lock en prunable.
  - `Divergence` telt ahead en behind tussen twee commits.
  - `RangeFiles` en `RangeDiff` geven wat een branch veranderde sinds hij afsplitste.
  - `MergeConflicts` gebruikt `merge-tree --write-tree --name-only`, zonder een werkmap aan te raken.
  - Verder `AddWorktree`, `RemoveWorktree`, `PruneWorktrees` en `ExcludeLocally` (een regel in
    `.git/info/exclude`).
- **`WorktreeService`**:
  - Per worktree geeft hij: hoofdwerkmap, de tab, agent (onder `.claude/worktrees`), locked
    (*Running*), ahead/behind tegenover de branch van de tab, ongecommitte bestanden, laatste
    activiteit, conflicten met de basis, en overlap met andere agents.
  - De uitkomsten van merge-tree onthoudt hij per paar commits.
  - Een agent-worktree maken (`agent/<naam>` in `.claude/worktrees/<naam>`).
  - Weghalen: met ongecommit werk naar de prullenbak; nooit de hoofdwerkmap, een open tab of een
    lock. Desgewenst gaat de branch mee, met Undo.
  - Prune, en Claude Code starten.
  - Elk pad moet een worktree zijn die git zelf noemde.
- **Claude Code starten** (`internal/desktop/terminal_windows.go`):
  - Het gaat met een eigen console (`CREATE_NEW_CONSOLE`), via `CreateProcess` zelf en niet via
    `exec.Cmd`. Windows 11 toont die console in de standaardterminal, meestal Windows Terminal.
    Eerst ging het met `wt.exe -d <map> claude`; zie de bevindingen hieronder.
  - Er gaat niets van de gebruiker op de commandoregel.
  - Dit kan niet in de servermodus.
  - Zolang die Claude Code loopt, locked de app de worktree. De reden van de lock is
    `Claude Code, started by Git Client MX (pid <pid>, <starttijd>)`. Stopt het proces, dan haalt de
    app de lock weg. Na een herstart doet `List` dat, als dat pid met die starttijd niet meer
    loopt. Locks met een andere reden blijven staan.
- **Claude Code in de app** (`StartAgentInApp`, `TerminalService`, `desktop.PseudoConsole`), naast
  de eigen terminal, die de standaard blijft (18 nov. 2026):
  - Claude Code draait in een pseudoconsole (ConPTY) en in een Job object met
    `KILL_ON_JOB_CLOSE`: stopt de app, of sluit de gebruiker de tab, dan stopt ook alles wat
    Claude Code startte. Dezelfde lock als bij Start Claude Code, via een gedeelde `startAgent`.
  - Uitvoer gaat als event `terminal:output` naar de frontend, in base64 (`[]byte`), want een stuk
    kan midden in een UTF-8-teken ophouden; xterm.js zet de bytes zelf om. `terminal:exited`
    komt na de laatste uitvoer: de service sluit de pseudoconsole pas als het proces stopte, en
    meldt het einde als `Read` `io.EOF` gaf.
  - Go onthoudt de laatste 256 KiB per terminal (`Backlog`), zodat de frontend na herladen het
    scherm opnieuw opbouwt. De `TerminalStore` luistert vanaf de start, want de eerste uitvoer
    komt voordat `StartAgentInApp` de terminal teruggeeft.
  - Het paneel en xterm.js laden met `@defer` bij de eerste terminal; zo blijft de initiële bundel
    onder 1 MB.
- **Status via MCP** (`AgentStatuses`, `AgentReporter`, de tool `report_status`):
  - Een agent meldt *working*, *waiting*, *done* of *blocked* met één regel tekst.
  - Het pad moet in een worktree van een open repository liggen.
  - Er is geen actiegroep en geen bevestiging, want er verandert niets aan git.
  - Het event `worktrees:status` ververst de weergave meteen.
- **Botsingen voorkomen** (`WorktreeInfo.Editing`, `WhoEdits`, de tool `who_edits`; ROADMAP 19,
  18 nov. 2026):
  - Per worktree onthoudt `List` de bestanden die hij raakt: ongecommit in de werkmap (uit de
    `git status` die er al was) en in eigen commits sinds de basis (`changedFiles`, al gecachet).
  - Twee worktrees botsen in een bestand als ze het allebei raken en het aan minstens één kant nog
    niet gecommit is. Zijn beide kanten gecommit, dan beslist `Overlaps` met merge-tree, en die
    meldt alleen echte conflicten; zo komt niets dubbel in beeld.
  - Alle worktrees doen mee, ook de hoofdwerkmap: de gebruiker kan zelf in hetzelfde bestand zitten.
  - `who_edits` werkt zoals `report_status` zonder gekozen repository: de agent geeft zijn worktree,
    en `Workspace.worktreeOf` zoekt die in de open repositories, met de hoofdwerkmap als root.
  - Op Windows vergelijkt `who_edits` bestandsnamen zonder op hoofdletters te letten.
- **Merge-wachtrij** (`MergeQueue`, ROADMAP 20, 18 nov. 2026):
  - `git.TrialMerge`: `merge-tree --write-tree` voor de tree, `commit-tree -p base -p head` voor de
    commit, met het bericht van `git merge --no-ff` ("Merge branch 'agent/x'"). Geen werkmap, geen
    branch; `TestTrialMergeAndFastForward` controleert dat de tree gelijk is aan die van een echte
    merge.
  - Eén worker per repository (sleutel: de hoofdwerkmap) zet de wachtende items één voor één klaar.
    Het testcommando draait in een losse worktree (`git worktree add --detach`) onder
    `%TEMP%\git-client-mx-trials`, die `List` weglaat en die daarna met `--force` weggaat. De review
    (`assistant.ReviewBranch`, op `base...head`) loopt ernaast.
  - Elk item heeft een generatie: weghalen of opnieuw beginnen maakt een lopende uitslag oud.
  - `List` kijkt of een uitslag nog klopt (basis en branch onveranderd), anders begint het item
    opnieuw. `Land` controleert dat nog eens onder het slot van de repository, en doet dan een
    fast-forward naar de proef-merge, met Undo zoals elke merge.
  - Het testcommando staat per repository in `settings.json` (`testCommands`), op het pad van de
    hoofdwerkmap. Het draait met `cmd.exe /d /s /c`, zoals getypt, met `CI=true` en zonder venster
    (`CREATE_NO_WINDOW`); in de desktop-app in een Job object (`desktop.RunShell`), zodat afbreken
    ook `go test` of `node` stopt.
  - `report_status` met `done` zet de agent in de rij (`AgentStatuses.onDone`), naast de melding.
- **Agent-smells in de wachtrij** (`queue_smells.go`, ROADMAP 21, 18 nov. 2026):
  - `prepare` zoekt na de proef-merge in `base..trial`: `CommitFiles` voor verwijderde en hernoemde
    testbestanden, dan `git.TreeDiff` voor alleen de bestanden waar een regel voor is. `TreeDiff`
    knipt de paden in porties van 16 kB (commandoregel op Windows) en houdt een hernoeming bij
    elkaar; verwijderde bestanden laat hij weg (`--diff-filter=d`).
  - Pathspecs met jokertekens kunnen niet: de runner zet `GIT_LITERAL_PATHSPECS`. Daarom eerst de
    lijst en het filter in Go.
  - `smellRules` zoekt per regel (met `next` voor twee regels na elkaar, zoals een lege catch die
    ook telt als alleen de body wegging); `fileChecks` kijkt naar een heel bestand (level, `count`,
    lintconfiguratie, snapshots). Hoogstens 200 per item; faalt git, dan geen smells.
  - `QueueItem.Smells` is altijd een lijst (nooit `null`), zoals `Conflicts`.
- **De vraag achter een commit** (`record_intent`, `AgentReporter.RecordIntent`; ROADMAP 18, 18 nov.
  2026):
  - `git.AppendNote` schrijft via stdin (`git notes --ref=refs/notes/agents append -F -`): een vraag
    kan met "-" beginnen of meer regels hebben. Een tweede note komt eronder.
  - `git.Notes` leest notes voor veel commits in één aanroep (`git log --no-walk=unsorted
    --no-notes --notes=<ref> --format=%H%x00%N%x1e`), in porties van 200 vanwege de lengte van de
    commandoregel op Windows. `--no-notes` ervoor: anders tellen de standaardnotes mee.
  - `CommitDetails.Intent` en `BlameCommit.Intent`; een fout bij het lezen betekent geen vraag, nooit
    een kapotte weergave.
  - `record_intent` heeft geen actiegroep en vraagt geen bevestiging: een note verandert geen
    branch, commit of bestand, en blijft lokaal. Bij elke commit van een agent om toestemming
    vragen, zou het onbruikbaar maken.
  - `get_commit` zet de details eerst om naar een eigen `commitResult`; daar moest `intent` apart in.
- **Frontend**:
  - Het tabblad Worktrees (Ctrl+5), met de `WorktreeStore`, die elke 5 seconden opnieuw kijkt
    zolang de weergave open is.
  - Een detailpaneel met conflicten, bestanden en diff.
  - `WorktreeActions`: Open as tab, Start Claude Code, Merge, altijd met `--no-ff`, en Remove,
    met een eigen dialoog.
  - New agent, Prune, en een commando in de palette.
- **Tests**:
  - 23 Go-tests (git-laag, service, reporter, MCP), 21 Vitest-tests en een Playwright-test
    (`e2e/worktrees.e2e.ts`: twee agents die conflicteren, en er een weghalen met zijn branch).
  - In de servermodus doorgelopen, met twee agents die met main en met elkaar conflicteren:
    aanmaken, mergen met een merge-commit, weghalen met de branch (Undo staat klaar), en
    `report_status` via het MCP-endpoint, live in de weergave.

Bevindingen:
- **Overlap tussen agents mag alleen tellen wat beide agents zelf veranderden.** Een agent die na
  een commit op main begon, conflicteerde met merge-tree ook met de oudere agents, alleen door die
  commit. Dat conflict staat al bij de oudere agents als conflict met main.
- **`git check-ignore` weigert met `GIT_LITERAL_PATHSPECS=1`**, en die zet de runner altijd.
  `ExcludeLocally` leest daarom `.git/info/exclude` zelf.
- **De context van een aanroep mag niet naar de terminal**: `exec.CommandContext` sluit het proces
  zodra die context afloopt. `OpenTerminal` gebruikt daarom geen context.
- **`exec.Cmd` met `CREATE_NEW_CONSOLE` geeft Claude Code geen terminal.** Go zet altijd
  `STARTF_USESTDHANDLES`, met het nulapparaat voor een lege `Stdin` of `Stdout`. Het
  consolevenster verscheen, maar Claude Code las en schreef `NUL`, zag geen terminal en stopte
  meteen: het venster flitste alleen even op. `startConsole` roept `CreateProcess` aan zonder die
  vlag, en `TestStartConsole` kijkt of het kind zijn console als stdin, stdout en stderr heeft
  (18 nov. 2026).
- **Bij een pseudoconsole juist wél `STARTF_USESTDHANDLES`, met ongeldige handles.** Zonder de
  vlag erft het programma de stdin, stdout en stderr van de app als die omgeleid zijn, zoals
  onder `go test`, en komt er in de pseudoconsole niets aan. Met `INVALID_HANDLE_VALUE` krijgt
  het de handles van de pseudoconsole. `TestPseudoConsole` faalt zonder.
- **Afbreken van een testcommando moet de hele boom stoppen.** `exec.CommandContext` stopt alleen
  `cmd.exe`; het programma dat die startte (`go test`, `ping` in de test) houdt de uitvoer open, en
  `Wait` wacht dan de volle `WaitDelay`, terwijl het programma de tijdelijke worktree vasthoudt.
  `desktop.RunShell` zet `cmd.exe` in een Job object; `TestRunShellCancelStopsTheWholeTree` duurt
  zonder 11 seconden en met 1.
- **Een item dat test, heeft nog geen uitslag om te controleren.** De eerste versie van `List` zag de
  lege Base en Head van een item dat test als "verschoven" en begon het opnieuw; met elke 20 ms een
  `List` in de tests kwam het nooit klaar. Nu kijkt `List` alleen naar items met een uitslag.
- **Lazy routes, niet `@defer` rond een klein paneel, om onder het bundelbudget te blijven.** Met
  de merge-wachtrij en de vraag achter een commit kwam de eerste bundel net boven 1 MB. Een `@defer`
  rond het wachtrijpaneel (7 kB) maakte hem juist 15 kB groter: de bundler verdeelde gedeelde code
  anders. Branches, Stashes, Worktrees, Blame en Settings laden nu bij het eerste bezoek
  (`loadComponent` in `app.routes.ts`); de eerste bundel ging van 1.002 naar 884 kB (18 nov. 2026).
- **Testtools in watch-modus stoppen nooit.** `ng test` en vitest wachten zonder `CI=true` op
  wijzigingen; daarom zet `ShellEnv` die variabele.
- **Bindings via Bash, niet via PowerShell 5.1.** Daar valt de lege `-f ''` van
  `wails3 generate bindings` weg, waarna `-clean=true` als waarde van `-f` geldt.
- **Claude Code locked een worktree alleen als hij die zelf maakt.** Een `claude` die je in een
  bestaande worktree start, zoals met Start Claude Code, locked niets. De cockpit toonde zo'n agent
  als *Idle*, en Remove hield hem niet tegen; bij het opruimen bleven lege mappen achter die de
  draaiende sessies als werkmap hadden. Nu zet de app zelf een lock (18 nov. 2026).
- **Via `wt.exe` weet de app niet wanneer Claude Code stopt**: dan is `claude` een kind van
  Windows Terminal. Met een eigen console is het een kind van de app, en keert `Wait` terug
  zodra de gebruiker de terminal sluit.

Bewust nog niet:
- De taak voor een nieuwe agent gaat niet mee naar `claude`: Windows Terminal leest `;` als
  scheidingsteken, en een prompt op de commandoregel is te breekbaar. Je typt hem in Claude Code.
- Ongecommit werk telt niet mee in de conflicten: merge-tree werkt op commits. Wel zie je sinds
  ROADMAP 19 welke werkmappen nu dezelfde bestanden veranderen (`Editing`), alleen niet of dat
  echt conflicteert.
- Overlap tussen agents rekent de app voor hoogstens 8 agent-worktrees uit.
- Meldingen van agents staan alleen in het geheugen. Een MCP-tool waarmee een agent de andere ziet
  (`list_worktrees`) is er sinds ROADMAP 17, fase 1.

### Na de MVP
Zie [ROADMAP.md](ROADMAP.md) voor de volgorde en de stand.

Interactieve rebase, cherry-pick, revert, reset, stash, tags beheren, blame,
bestandshistorie, worktrees, submodules, meerdere repo's in tabs of vensters,
commit-signing, auto-update.

## Testen

- **Go**: table-driven parsertests met vaste fixtures; integratietests die met echte
  `git` een repo in `t.TempDir()` opbouwen (conflicten, hernoemingen, binaire bestanden,
  unicode-paden, CRLF). `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_NOSYSTEM` en
  `GIT_CEILING_DIRECTORIES` houden de config van de ontwikkelaar buiten de test. Maar niet de
  opslag van een credential helper: zet in een test nooit `credential.helper=manager` (zie
  credentials hierboven).
- **Angular**: Vitest voor stores en components, met `createFakeBackend()`.
- **End-to-end**: Playwright tegen de server-modus, in `frontend/e2e` (nummer 13 van de
  roadmap). De server krijgt via `GIT_CLIENT_MX_SETTINGS` en `GIT_CONFIG_GLOBAL` eigen
  instellingen en een eigen git-config; elke test maakt zijn eigen repository en opent die via
  de bewaarde tabs. Zie End-to-end-tests in ONTWIKKELEN.md.

## Nog open

1. **Distributie**: NSIS-installer, updates en ondertekenen zijn er (nummer 14). Open: een
   code-signing-certificaat (kost geld; zonder waarschuwt SmartScreen), en of er ook een MSIX
   voor de Microsoft Store komt.

Afgehandeld:
- **Platforms**: alleen Windows. macOS en Linux zijn *won't do* sinds 20 nov. 2026 (nummer 38 van
  de roadmap); de CI op Linux blijft de enige dekking daarbuiten.
- **App-icoon**: een eigen icoon sinds 14 nov. 2026 (`7a679e0`); het ontwerp staat in
  [icon/ONTWERP.md](icon/ONTWERP.md).
