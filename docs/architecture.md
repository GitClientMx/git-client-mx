# Architectuur

Een overzicht van hoe Git Client MX in elkaar zit: welke lagen er zijn, wie met wie praat en waar je
moet kijken als je iets wilt veranderen. De details (commando's, testen, CI, releases, afzonderlijke
functies) staan in [ONTWIKKELEN.md](ONTWIKKELEN.md); wat de app doet staat in de
[README](../README.md).

- [In één oogopslag](#in-één-oogopslag)
- [Lagen](#lagen)
- [Het pad van een klik naar git](#het-pad-van-een-klik-naar-git)
- [Van git naar het scherm: events](#van-git-naar-het-scherm-events)
- [Drie ingangen, één API](#drie-ingangen-één-api)
- [Agents, merge queue en assistent](#agents-merge-queue-en-assistent)
- [Opslag en geheimen](#opslag-en-geheimen)
- [Beveiligingsgrenzen](#beveiligingsgrenzen)
- [Mapindeling](#mapindeling)
- [Waar zet je een nieuwe functie neer?](#waar-zet-je-een-nieuwe-functie-neer)

## In één oogopslag

De app is een Go-proces met een native webview (Wails v3). De Angular-frontend toont, de Go-backend
beslist en voert uit, en alle git-werk gebeurt door de `git` die al op de computer staat. Er is geen
eigen repositoryformaat en geen herimplementatie van git.

```
                         ┌────────────────────────────────────────────┐
  Claude Code ──HTTP──▶  │  internal/mcp   (127.0.0.1, Bearer-token)  │
  (andere MCP-clients)   └───────────────────┬────────────────────────┘
                                             │ roept aan
┌────────────────────┐   bindings (Wails)    ▼
│ Angular-frontend   │ ───────────▶  ┌──────────────────────┐   ┌─────────────────────┐
│ core/ features/    │               │  internal/services   │──▶│  internal/git       │──▶ git (CLI)
│ shared/            │ ◀───────────  │  validatie, DTO's,   │   │  runner + parsers   │
└────────────────────┘    events     │  foutcodes, regels   │   └─────────────────────┘
                                     └───┬─────────┬────────┘
                                         │         │
                          ┌──────────────▼─┐   ┌───▼──────────────────────────────┐
                          │ internal/forge │   │ settings, repo (watcher), askpass │
                          │ GitHub, GitLab,│   │ assistant, redact, secretscan, …  │
                          │ Forgejo, …     │   └──────────────────────────────────┘
                          └────────────────┘
```

Kernregel: **`internal/git` en `internal/services` weten niets van Wails.** Alles wat Wails of
Windows nodig heeft (dialogen, klembord, terminal, ConPTY) zit in `internal/desktop` en wordt
in `main.go` via kleine interfaces (`services.Launcher`, `services.PTYStarter`, …) aan de services
gehangen. Daardoor draaien de services ook in tests, in de servermodus en achter het MCP-endpoint.

## Lagen

| Laag | Pakket | Verantwoordelijkheid |
|---|---|---|
| Bootstrap | `main.go`, `servermode_*.go`, `assistant_toolbox.go`, `updates.go` | Services maken en koppelen, events registreren, venster openen. Dezelfde binary is ook de askpass-helper en de editor van een interactieve rebase |
| Frontend | `frontend/src/app` | Weergave en toestand (signals). Vertrouwt de backend, valideert niets dat de backend niet óók valideert |
| API | `internal/services` | De enige API: validatie, DTO's, foutcodes, "één bewerking per repository tegelijk". Wat de GUI doet en wat een MCP-tool doet, loopt hier doorheen |
| Git | `internal/git` | `git` starten met losse argumenten, uitvoer parsen (porcelain en `-z`), graph-lanes, patches voor regels stagen |
| Forges | `internal/forge` | De forge uit de remote-URL herkennen en bevragen: CI, pull requests, issues, releases |
| Ingang voor agents | `internal/mcp` | Eigen JSON-RPC over Streamable HTTP; leestools, acties in groepen met bevestiging, auditlog |
| Claude in de app | `internal/assistant` | Agentlus met een streng beperkte set git-commando's, herstelpunten, commitberichten, review |
| Platform | `internal/desktop`, `credstore`, `trash`, `sshkeys`, `voice` | Windows-specifiek of lokaal: dialogen, Referentiebeheer, prullenbak, SSH-sleutels, dicteren |
| Randvoorwaarden | `settings`, `repo`, `askpass`, `rebaseedit`, `redact`, `secretscan`, `pathglob` | Instellingen en kluis, watcher, wachtwoordvragen, geheimen weren, grenzen voor agents |

De afhankelijkheden lopen één kant op: frontend → services → git/forge/settings. `internal/git` kent
`services` niet, en de frontend importeert nooit rechtstreeks uit `internal/`.

## Het pad van een klik naar git

Een voorbeeld: de gebruiker commit.

1. **Component** roept een store in `core/state` aan (`commit-store.ts`). De store gebruikt
   `ActionState` voor busy- en foutstatus.
2. **`core/wails/backend.ts`** is de enige plek die de gegenereerde bindings (`frontend/bindings`)
   en `@wailsio/runtime` importeert. Tests vervangen hem door `createFakeBackend()`.
3. **Wails** zet de aanroep om naar een Go-methode op een service, met een `context` die bij het
   annuleren van de promise afbreekt.
4. **Service** (`internal/services/commit.go`) controleert de invoer (paden moeten `filepath.IsLocal`
   zijn, de repository moet via `Open` geopend zijn), neemt de `busy`-vergrendeling van de
   repository en logt de actie in het ongedaan-maken-logboek als dat kan.
5. **Runner** (`internal/git`) start `git` via `exec.CommandContext` met losse argumenten, nooit via
   een shell, met vaste opties (`core.quotepath=false`, `GIT_TERMINAL_PROMPT=0`,
   `GIT_LITERAL_PATHSPECS=1`, …) en parseert de uitvoer naar Go-structuren.
6. **Fouten** komen terug als `services.Error{code, detail}`. De frontend maakt er een `AppError`
   van en vertaalt de code; de app parseert dus geen vertaalde git-meldingen waar dat vermeden kan.

Elke git-aanroep komt in de **Command log**, zodat zichtbaar blijft wat de app deed.

## Van git naar het scherm: events

De richting terug loopt via events, niet via polling:

- `internal/repo` watcht `.git` en `refs/` (fsnotify, met debounce) en meldt `repo:changed`.
  Wijzigingen in de werkmap ziet de app niet via de watcher maar bij focus van het venster.
- Services sturen voortgang en meldingen via een `Notifier` (in `main.go`: `eventNotifier`):
  synchronisatie, askpass-vragen, terminaluitvoer, merge queue, bisect, bevestigingen van MCP en
  gebeurtenissen van de assistent. Elk event is in `main.go` getypeerd geregistreerd, zodat de
  bindings er TypeScript-types voor maken.
- Dezelfde `Notifier` heeft een `tap`: elk event gaat ook naar het MCP-endpoint, dat er
  meldingen voor zijn abonnees van maakt.
- De frontend reageert met `Latest` (laatste aanvraag wint) en `Poller` in plaats van eigen timers.

## Drie ingangen, één API

Dezelfde services worden op drie manieren aangeroepen:

| Ingang | Hoe | Opmerking |
|---|---|---|
| **Desktop** | Wails-bindings vanuit het venster | De gewone weg |
| **MCP** | `internal/mcp` op `127.0.0.1/mcp` | Alleen de repository die open is, geen padparameter. Acties staan standaard uit en vragen bevestiging in de app |
| **Servermodus** | Build-tag `server`: HTTP-server zonder venster | Voor de end-to-end-tests in de browser; opent geen terminals; token van het MCP-endpoint uit een omgevingsvariabele |

Omdat MCP en GUI door dezelfde service lopen, hebben ze dezelfde validatie en dezelfde foutcodes. Er
is geen "tweede route" die iets mag wat de GUI niet mag. MCP voegt alleen een laag toe: groep aan?
vraag aan de gebruiker, controle dat de toestand nog is wat de vraag toonde, uitvoeren, auditlog.

## Agents, merge queue en assistent

Dit is wat de app onderscheidt van andere git-clients.

- **Cockpit voor worktrees.** Elke Claude Code-agent werkt in een eigen worktree. De app toont wie
  werkt, wie wacht en wie met wie dreigt te conflicteren (`agent_*.go` in services). Agents melden
  zich via MCP-tools (`report_status`, `who_edits`, `record_intent`) die geen bevestiging nodig
  hebben, omdat ze geen branch, commit of bestand veranderen.
- **Merge queue** (`services.NewMergeQueue`). Na `report_status` met `done` test de app de branch:
  proefmerge op de actuele `main`, het testcommando (per repository in te stellen, desgewenst in WSL
  of in een container) en controles op overgeslagen tests, gedempte linters en versoepelde config.
  Wat landt is precies de commit die getest is.
- **Review.** Reviewgesprekken per regel, wat er veranderd is sinds de vorige ronde, bestanden
  buiten de opdracht, een tweede agent of mutatiecontrole als tegenspeler. Herkomst van
  agent-commits staat als git note in `refs/notes/agents-origin`.
- **Assistent** (`internal/assistant`). Claude in de app krijgt een agentlus waarvan de commando's
  door `policy.go` worden gecontroleerd. "Lezen" is streng gedefinieerd, want een prompt-injectie in
  een commit of bestand mag geen commando's laten draaien. Voor riskante stappen komt eerst een
  herstelpunt.

## Opslag en geheimen

| Wat | Waar |
|---|---|
| Instellingen, recente repositories, leerlus, routines, bouw- en testcommando | `settings.json` in de app-map, buiten de repository zodat een agent ze niet kan aanpassen |
| Tokens en sleutels (Claude, forges, MCP) | Naast `settings.json`, versleuteld met Windows DPAPI; een geheim komt nooit terug uit een aanroep |
| Logins van git | Git Credential Manager (Windows Referentiebeheer); de app bewaart geen wachtwoorden |
| Per repository | `<gemeenschappelijke .git>/git-client-mx/`: `undo.json`, `review/`, `read/`, `memory/`, `results/`. Nooit in een commit |
| Herkomst van agent-commits | git notes in `refs/notes/agents-origin` |

De app heeft geen telemetrie; [PRIVACY.md](../PRIVACY.md) noemt elk verzoek dat de app doet.

## Beveiligingsgrenzen

De bindings geven JavaScript in het venster feitelijk toegang tot git op de schijf, dus een
XSS-lek is meteen ernstig. De grenzen, van buiten naar binnen:

- **Webview:** strikte CSP (alleen `'self'`), repository-inhoud nooit via `innerHTML` of
  `bypassSecurityTrust*`, een eigen Markdown-weergave zonder links.
- **Services valideren in Go**; de frontend is geen vertrouwde partij.
- **Argument-injectie:** invoer na `--end-of-options` of `--`, refnamen via `check-ref-format`,
  hashes via `ValidHash`, paden via stdin (`--pathspec-from-file`).
- **MCP:** alleen 127.0.0.1, `Host` gecontroleerd (DNS-rebinding), `Origin` geweigerd, Bearer-token
  in vaste tijd vergeleken. Alles wat tools teruggeven geldt als gegevens, nooit als opdracht.
- **Wat naar Claude gaat** gaat eerst door `internal/redact`; geheimen in een diff worden vóór de
  commit gevonden door `internal/secretscan`.
- **Askpass:** de app-binary is zelf `GIT_ASKPASS`/`SSH_ASKPASS` en vraagt via TCP op 127.0.0.1 met
  een geheim token aan de draaiende app. Het antwoord wordt nergens bewaard.
- **Destructief:** eerst de prullenbak, dan `git restore`; ongedaan maken via `Ctrl+Shift+Z`;
  snapshots van ongecommit werk vóór riskante acties. MCP kent geen `reset` en geen `discard`.

## Mapindeling

```
main.go, servermode_*.go    bootstrap, venster of servermodus
cmd/release-notes           release-notes, ook lokaal
internal/git                git aanroepen en uitvoer parsen
internal/services           de API voor frontend en MCP
internal/mcp                MCP-endpoint, tools, bevestiging, auditlog
internal/assistant          Claude in de app
internal/forge              GitHub, GitLab, Forgejo/Gitea, Bitbucket Cloud, Azure DevOps
internal/desktop            Wails- en Windows-specifiek
internal/repo               watcher op git-metadata
internal/settings           instellingen en kluis
internal/redact, secretscan, pathglob, askpass, rebaseedit, credstore, sshkeys, trash,
         update, releasenotes, voice, osv, registry, chatlog, textutil
frontend/bindings           gegenereerd door wails3: niet met de hand wijzigen
frontend/src/app            core (Backend, stores, thema), features (weergaven), shared
frontend/e2e                Playwright tegen de servermodus
site/                       gebruikershandleiding (Starlight, Engels)
scripts/, build/            test-, bench-, sync- en releasescripts; icon en Windows-build
docs/                       ontwikkeldocumentatie, roadmap, release-notes
```

## Waar zet je een nieuwe functie neer?

1. **Git-gedrag** (aanroep, parser) in `internal/git`, met parsertests op vaste fixtures.
2. **Validatie, DTO en foutcodes** in een service in `internal/services`. Het frontend noch MCP
   mag iets doen wat hier niet is goedgekeurd.
3. **Bindings regenereren** (`wails3 task build:frontend`, via Bash) na elke wijziging van een
   publieke servicemethode of Go-doccomment.
4. **Frontend:** een store in `core/state` en een weergave onder `features/<naam>`; zware onderdelen
   lazy laden vanwege het bundelbudget.
5. **MCP (optioneel):** een tool in `internal/mcp`. Een leestool heeft geen groep; een actie hoort
   in een groep, loopt door `actGuarded` en vraagt voorwaarden vóór de vraag.
6. **Handleidingpagina** in `site/`: een functie is pas klaar als die pagina er staat.
7. **Tests:** Go via `wails3 task test` (WSL), Vitest voor stores en componenten, Playwright voor
   flows over de servermodus.
