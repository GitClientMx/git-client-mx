# Bitbucket Cloud in de app: plan van aanpak

Status: 2 dec. 2026. B0 (fundament) en B1 (CI-status) zijn gebouwd en met nagebootste antwoorden getest.
B2 (pull requests maken, bij een branch lezen en de lijst), B3 (repositorylijst, gebruiker, repository
aanmaken), B4 (mergen, reageren, oordelen, doel en beschrijving) en B5 (pipelines en logs) zijn gebouwd;
B6 (issues) vervalt: Atlassian heeft de issuetracker op
20 augustus 2026 verwijderd. De tabel "Wat
er al is" beschrijft de stand van vóór B0.

Op een echt account bevestigd (2 dec.): een token zonder e-mailadres werkt als Bearer met
`read:repository:bitbucket` en `write:repository:bitbucket`; `/user/workspaces` vraagt
`read:workspace:bitbucket` en `/user` vraagt `read:user:bitbucket`; de adapter vraagt de statussen van een
commit zonder fout en geeft "geen CI" als er geen zijn. Een met de API gezette status op `martijn/test` kwam
terug als "bezig" (`INPROGRESS`) en daarna "geslaagd" (`SUCCESSFUL`); het schrijven lukte met bovenstaande
rechten.

Voor B2 bevestigd: branch en commit via `/src`, een pull request maken, een tweede keer "bestaat al" (de app
zoekt eerst zelf; wat Bitbucket bij een dubbele doet, is niet geprobeerd), de waarschuwingen voor labels en
een onbekende reviewer, lezen bij de branch en de lijst met `fields=+values.reviewers`. Lezen vraagt
`read:pullrequest:bitbucket`.

Ook in de app zelf bevestigd: de CI-status in Historie, de tab Repository, en een pull request maken met
push vooraf (#2) en als concept (#3).

Voor B4 bevestigd (via de adapter): reageren onder de request, bij een regel en als antwoord, en de
gesprekken teruglezen; goedkeuren en om wijzigingen vragen, ook op de eigen pull request; de beschrijving
vervangen en de doelbranch omzetten (titel, beschrijving en "geen concept" bleven staan); weigeren bij een
verschoven commit; mergen met een merge-commit en de bronbranch verwijderen. Een leeg verzoek mag geen
`Content-Type: application/json` hebben, anders antwoordt Bitbucket met 400.

**Niet bevestigd voor B4:** squash en rebase, een merge die Bitbucket later afmaakt (202), reviewers behouden
bij het aanpassen, en de knoppen in de app zelf.

Voor B3 bevestigd (via de adapter, alleen lezen): de gebruiker, in dezelfde vorm als de schrijver van een pull
request; de workspaces; de repositorylijst met adressen (de gebruikersnaam is uit het https-adres gehaald).

**Niet bevestigd voor B3:** een repository aanmaken (volgens de documentatie `admin:repository:bitbucket`),
meer dan één workspace of pagina, en Clone en Publish to… in de app zelf.

B5: lezen van `/pipelines` lukte (200); de testrepository heeft geen pipelines. `/pipelines_config` (staat het
aan?) vraagt `admin:repository:bitbucket`, dus de app vraagt dat niet. Weigert Bitbucket de pipelines (geen
`read:pipeline:bitbucket`) of staat Pipelines uit, dan toont de app geen runs en geen fout: een fout zou ook de
CI-status en de pull requests tien minuten stilleggen.

**Niet bevestigd voor B5:** alles met een echte pipeline: de velden van een run, de stappen en de log.
Geprobeerd op 2 dec.: Pipelines aangezet, `bitbucket-pipelines.yml` op `gcmx-pipeline` en op `main`, pushes via
de API en met git. Bitbucket maakte geen enkele pipeline (`size=0`, geen commitstatus) en gaf geen melding; de
oorzaak ligt buiten de app en is niet gevonden.

**B6 vervalt.** `GET /repositories/{ws}/{repo}/issues` antwoordt op een echt account met 410, `CHANGE-3071 -
Functionality has been deprecated` (2 dec.). De adapter implementeert daarom geen issue-interfaces; de tab
Repository laat issues weg en zegt dat Bitbucket geen issuetracker heeft.

**Nog niet bevestigd:** een bestaande reviewer, reviewoordelen, `FAILED` en `STOPPED`
en `e-mail:token` als Basic.

Dit vervangt H7a in [nov-27.md](../nov-27.md) en het besluit "Won't do" bij issue 26 in
[ROADMAP.md](../ROADMAP.md#26-de-forge-in-de-app-ci-status-pull-merge-requests-en-releases): de
gebruiker heeft nu een Bitbucket-account en wil Bitbucket Cloud erbij. **Azure DevOps (H7b) blijft
buiten beeld**, en Bitbucket Data Center (zelf gehost, `/rest/api/1.0`) komt pas na deze fase.

## Uitgangspunten

- **Geen voorkeur voor een forge.** Bitbucket is één adapter naast GitHub, GitLab en Forgejo
  (Codeberg). Wat Bitbucket niet kan, laat de app weg en zegt dat in de UI; geen lege lijst.
- **Alles via `forge.Client` en `safe.go`.** Geen eigen HTTP-client, geen redirect naar een andere host.
- **Elke capability is een eigen interface** (`internal/forge`), net als bij de andere forges. De
  services vragen met een type-assertion of de adapter iets kan; ze kennen Bitbucket niet bij naam.
- **Tests nooit met een echte credential helper** en nooit met een echt token in de repository.
- Geen kosten- of tokenbeheer.

## Wat er al is

| Onderdeel | Stand |
|---|---|
| `detect.go` | `bitbucket.org` is een `Kind` en wordt zonder vraag herkend; `ssh.bitbucket.org` niet |
| `NewAdapter` (`ci.go`) | geeft `ErrUnsupported` voor `Bitbucket` |
| `Remote` (`remote.go`) | `workspace/repo` past: `Owner()` is de workspace, `Name()` de repo-slug |
| Kluis per host | `ForgeService.SetForgeToken` bewaart één string per `WebHost()` |
| `ChooseForge` | kent alleen github, gitlab, forgejo; voor `bitbucket.org` is kiezen niet nodig (vaste host) |

## Wat Bitbucket anders doet

Dit bepaalt het ontwerp en is de reden dat het niet "de GitHub-adapter met een andere URL" is.

1. **Aanmelden is Basic, geen Bearer.** `Client.get` zet altijd `Authorization: Bearer <token>`.
   Een Bitbucket **API-token** (de opvolger van app passwords) gaat mee als Basic met het
   Atlassian-account-e-mailadres als gebruikersnaam. Een *repository* of *workspace access token*
   werkt wel als Bearer. Zie [Aanmelden](#aanmelden).
2. **App passwords zijn weg.** Atlassian stopte het aanmaken op 9 sept. 2025 en schakelt alle bestaande
   uit in 2026 (de bronnen noemen 9 juni, daarna 28 juli 2026). Bouw dus alleen op API-tokens en access
   tokens; steun nooit op app passwords.
3. **SSH-host verhuist.** Git-over-SSH gaat naar `ssh.bitbucket.org`; `bitbucket.org` blijft alleen
   HTTPS (web en API). De uiterste datum schuift: eerst 12 nov. 2026, daarna 10 dec. 2026 volgens een
   secundaire bron. Een bestaande remote `git@bitbucket.org:…` blijft dus een tijd bruikbaar voor de
   *app*, die alleen de API raadpleegt, maar de gebruiker moet zijn remote omzetten voor git zelf.
4. **Alle lijsten zijn "envelop plus `next`".** `{"values":[…],"next":"<volledige url>","page":…}`. De
   bestaande `pagedList` (`paging.go`) vraagt pagina's met een paginanummer en stopt bij een niet-volle
   pagina; dat past, mits de fetch het `page=`-argument en `pagelen=50` meegeeft. De `next`-URL volgen
   we niet blind (die kan naar een andere host wijzen; `safe.go` weigert dat toch).
5. **Reviewers zijn UUID's, geen gebruikersnamen.** `PullRequestRequest.Reviewers` bevat namen. De
   adapter moet ze eerst omzetten (workspace-members of `/users/{…}`), en meldt een onbekende naam als
   waarschuwing, zoals bij de andere forges.
6. **Geen labels op pull requests, geen releases.** Labels komen als waarschuwing terug; een
   `ReleaseFinder` bestaat niet (Bitbucket heeft alleen *Downloads*).
7. **Statussen heten anders.** Commit statuses geven `SUCCESSFUL`, `FAILED`, `INPROGRESS`, `STOPPED`.
8. **Issues zijn optioneel per repository.** Staat de issue tracker uit, dan geeft de API een 404; dat is
   "niet aan", geen fout. Controleer vooraf of Atlassian de issue tracker nog aanhoudt.

## Aanmelden

Doel: de gebruiker plakt één ding in **Instellingen → Credentials → Forge tokens** en het werkt.

- **API-token (aanbevolen):** de kluis bewaart `e-mail:token` in dezelfde ene string per host. Het
  e-mailadres bevat geen dubbele punt, dus splitsen op de eerste `:` is eenduidig. Zo hoeft de kluis,
  de `ForgeAccount`-lijst en `SetForgeToken` niet te veranderen. De UI toont bij `bitbucket.org` een
  hint: "e-mailadres van je Atlassian-account, een dubbele punt en je API-token".
- **Access token:** een token zonder dubbele punt is een Bearer-token (repository- of workspace access
  token). Geen UI-keuze nodig.
- **`forge.Client` krijgt een `BasicUser string`** (of een `Auth func(*http.Request)`). Is die gevuld,
  dan gaat `Authorization: Basic base64(user:token)` mee in plaats van Bearer. De bestaande regels
  blijven: alleen over https, en bij een 401 één keer opnieuw zonder (`rejected`).
- **Git Credential Manager als terugval:** `ForgeService.resolve` haalt nu alleen het *wachtwoord* uit
  `git credential fill`. Bij Bitbucket is de *gebruikersnaam* nodig (en een Bitbucket-gebruikersnaam is
  niet het e-mailadres dat de API wil). Dus: geen stille terugval op de GCM voor de API; alleen het
  token uit de kluis. Zonder token werkt een publieke repository, zoals bij de andere forges.
- **Scopes van het API-token.** Het token wordt met scopes aangemaakt. Vermoedelijk nodig, en vóór B2
  op het echte account te bevestigen: `read:repository:bitbucket`, `write:repository:bitbucket`,
  `read:pullrequest:bitbucket`, `write:pullrequest:bitbucket`, `read:pipeline:bitbucket`,
  `read:issue:bitbucket`, `write:issue:bitbucket` en iets voor de huidige gebruiker. Een ontbrekende
  scope is een 403: de bestaande `sendAction` toont de melding van de forge, zodat de gebruiker leest
  welk recht mist.

## Capabilities en volgorde

Tabel: wat de adapter levert, hoe, en wat hij bewust niet levert.

| # | Capability (interface) | Bitbucket Cloud | Opmerking |
|---|---|---|---|
| B1 | herkennen, `Adapter` met `CIStatus` | `GET /repositories/{ws}/{repo}/commit/{sha}/statuses` | `combine()` van de statussen; Pipelines zetten hier zelf een status |
| B2 | `PullRequester`, `RequestReader`, `RequestLister`/`RequestPager` | `POST/GET /repositories/{ws}/{repo}/pullrequests` | `draft`, reviewers via UUID; "bestaat al" is een 400 met een melding |
| B3 | `RepositoryLister`, `UserLooker`, `RepositoryCreator` | `/user/workspaces`, `/repositories/{ws}`, `POST /repositories/{ws}/{slug}` | de lijst voor Repository en Clone; één workspace tegelijk |
| B4 | `RequestCommenter`, `CommentReader`, `LineCommenter`, `RequestApprover`, `RequestMerger`, `BranchRemover`, `RequestRetargeter`, `RequestDescriber` | `…/pullrequests/{id}/comments`, `/approve`, `/merge`, `PUT` | merge-strategieën `merge_commit`, `squash`, `fast_forward`; inline reactie met `inline.path` en `inline.to` |
| B5 | `RunLister`, `LogFetcher` | `…/pipelines`, `…/steps/{uuid}/log` | de CI-lijst en de log bij een falende stap |
| B6 | `IssueLister`/`IssuePager`, `IssueReader`, `IssueCreator`, `IssueCloser` | `…/issues` | vervallen: de tracker is op 20 aug. 2026 verwijderd |
| — | `ReleaseFinder` | niet | geen releases op Bitbucket |
| — | `SigningKeyUploader` | niet | geen ondertekende-commits-sleutel zoals GitHub/Forgejo; de SSH-sleutel uploaden kan later |

B1 en B2 samen zijn de eerste oplevering: CI-status in Historie en een pull request vanuit de
cockpit. De rest is daarna elk los te leveren.

### B0. Fundament (klein, eerst, één branch)

Dit raakt gedeelde bestanden en moet dus vóór de rest, anders botsen de latere branches in
`detect.go` en `ci.go` (zie [nov-27.md](../nov-27.md): H7a en H7b raakten allebei die twee).

- `detect.go`: `ssh.bitbucket.org` erbij in `KnownKind`.
- **Hostnormalisatie.** `Remote.WebHost()` geeft nu `ssh.bitbucket.org` (en bestaand ook
  `ssh.github.com`): daarmee gaat de kluis, de accountlijst en `WebURL()` naar een host zonder API.
  Normaliseer in `ParseRemote`: `ssh.bitbucket.org` → `bitbucket.org`, `ssh.github.com` → `github.com`,
  `altssh.gitlab.com` → `gitlab.com`. Controleer eerst of de GitHub- en GitLab-varianten nu al een fout
  geven: zo ja, is dat een los, bestaand probleem dat dit meteen oplost.
- `NewAdapter`: een `case Bitbucket` met vaste API `https://api.bitbucket.org/2.0`, alleen bij
  precies twee padsegmenten, anders `ErrUnsupported`. De adapter is meteen een `BitbucketAdapter`
  struct; latere branches voegen alleen **eigen bestanden** met methoden toe, zodat `NewAdapter` niet
  opnieuw verandert.
- `forge.Client`: Basic of Bearer, afgeleid uit het token (`user:token` of niets).
- `RequestName(Bitbucket)` is "pull request"; de standaard klopt al.
- `ForgeService.ChooseForge`: geen wijziging; `bitbucket.org` is een vaste host.
- Tests: `detect_test.go`, `adapters_test.go` (nu `ErrUnsupported` voor Bitbucket: omzetten naar
  de nieuwe adapter), `remote_test.go` voor de normalisatie.

### B1. CI-status

- `GET {api}/repositories/{ws}/{repo}/commit/{sha}/statuses?pagelen=100`.
- Mapping: `SUCCESSFUL` → `CIPassed`; `FAILED` → `CIFailed`; `INPROGRESS` → `CIRunning`;
  `STOPPED` → `CINone` (geen oordeel, zoals een geannuleerde check bij GitHub).
- Een 404 is `CINone` (commit onbekend of geen toegang): hergebruik `errNotFound`.
- `CommitURL`: `https://bitbucket.org/{ws}/{repo}/commits/{sha}` voor de klik op het teken in Historie.
- Rate limit: Bitbucket geeft een 429; `Client.rateLimit` vangt dat al af (`Retry-After` of een minuut).
- **Uitzoeken met het echte account:** zetten Pipelines altijd een commit status, ook bij een gestopte
  of gefaalde stap? Zo nee, dan combineren we met `GET …/pipelines?sort=-created_on` per commit.

### B2. Pull requests

- `POST …/pullrequests` met `title`, `description`, `source.branch.name`, `destination.branch.name`,
  `draft`, `reviewers: [{"uuid": …}]`, `close_source_branch` uit.
- "Bestaat al" is een 400; herken de melding en geef `ErrRequestExists`. `FindPullRequest` zoekt met
  `?q=source.branch.name="…" AND destination.branch.name="…" AND state="OPEN"` (de query-taal van
  Bitbucket vraagt de aanhalingstekens goed te escapen; test met een branchnaam met een `"` of `\`).
- Labels: `Warnings` met "Bitbucket heeft geen labels op pull requests".
- Reviewers: namen naar UUID omzetten; onbekend is een waarschuwing, de request blijft staan.
- `ForgeService.PullRequestSupport` en `CreatePullRequest` veranderen niet: ze vragen de interface.

### B3 tot B6

Volg de vorm van de Forgejo-bestanden (`forgejo_runs.go`, `listings.go`, `repos.go`) en geef elke
capability een eigen bestand `bitbucket_<onderwerp>.go` plus `bitbucket_<onderwerp>_test.go`. Per
bestand dezelfde afspraken:

- Tests met nagebootste antwoorden (`httptest`), ook voor 401, 403, 404, 429 en een lege lijst.
- Lijsten door `pagedList`; `next` wordt niet gevolgd.
- Een forge-melding komt letterlijk bij de gebruiker via `RejectedError`.
- Bitbucket heeft geen "GitHub-stijl" Link-header; `listPageSize` (50) is ook de maximale `pagelen`
  voor de meeste endpoints, dus geen aanpassing nodig. Controleer dat per endpoint.

## Frontend en documentatie

- Geen nieuwe schermen. De bestaande UI (CI-teken, **Create pull request…**, tab Repository, Instellingen)
  kijkt naar wat de adapter kan; Bitbucket sluit daar bij aan.
- **Forge tokens**: bij `bitbucket.org` een hint over `e-mail:token`, en een tekst dat een
  *repository access token* ook kan.
- De UI zegt wat Bitbucket niet kan (labels, releases, ondertekeningssleutel) in plaats van het te
  verbergen.
- Bijwerken na elke oplevering: [ROADMAP.md](../ROADMAP.md) (regel 26 en de *Won't do*-regel),
  [ONTWIKKELEN.md](../ONTWIKKELEN.md) (de zin "Bitbucket en Azure DevOps nog niet"),
  [nov-27.md](../nov-27.md) (H7a), de gebruikershandleiding onder `site/src/content/docs/`
  (`repository-tab.md`, `logins-and-privacy.md`, `history.md`, `agent-cockpit.mdx`) en de MCP-teksten in
  `internal/mcp/tools_*.go` die nu "Bitbucket, Azure DevOps" als niet-ondersteund noemen.
- Opmerkingen in `internal/forge/*.go` die "(Bitbucket, Azure DevOps)" noemen, worden "(Azure DevOps)".

## Testen op het echte account

Volgens de werkwijze voor tijdelijke sleutels:

1. Maak een **tijdelijke** API-token met alleen de scopes die de fase nodig heeft, met een korte
   vervaldatum, en een **aparte testrepository** in een eigen workspace. Nooit je werkrepository.
2. Geef het token mee via een omgevingsvariabele (`BITBUCKET_TOKEN=e-mail:token`), nooit in een bestand
   in de repository. Voeg een geval voor Bitbucket toe aan `TestLiveForge`; zonder de variabele wordt
   het overgeslagen.
3. Gebruik geen echte credential helper in een test (`helper=manager` wist anders echte logins).
4. Trek het token in na de test.
5. Bevestig live: statussen van een commit mét en zonder Pipelines, een pull request maken (ook een
   tweede keer, voor "bestaat al"), een concept, een reviewer op naam, en de merge-strategieën.

## Fasering voor agents

Één worktree per item, golven op basis van bestandsoverlap, altijd via de merge-wachtrij.

| Golf | Items | Waarom |
|---|---|---|
| 1 | B0 | raakt `detect.go`, `ci.go`, `remote.go`, `Client`: moet alleen staan |
| 2 | B1 en B2, daarna B3 | B1 en B2 delen alleen het adapter-struct, en dat staat dan al; elk eigen bestanden |
| 3 | B4, B5, B6 | elk eigen bestanden; geen overlap met elkaar |
| 4 | Documentatie en handleiding | pas als de golven erboven in `main` staan |

Elke branch: `golangci-lint` lokaal draaien, tests via WSL (maximaal twee minuten), daarna
`report_status` met `done` en de wachtrij laten testen.

## Risico's en open vragen

| Vraag of risico | Aanpak |
|---|---|
| Atlassian verandert de datums voor SSH en app passwords | De app raakt SSH niet; alleen de hostnormalisatie. Geen harde datum in de code. |
| API-token scopes kloppen niet met bovenstaande lijst | Bevestigen bij B1 op het echte account; de lijst in deze tekst bijwerken. |
| De GCM geeft een Bitbucket-gebruikersnaam, geen e-mail | Geen stille terugval; kluis-token is verplicht voor een privérepository. |
| Eén `e-mail:token`-string is een smalle ingang | Als meer forges Basic nodig hebben, de kluis een gestructureerde waarde laten bewaren (aparte wijziging). |
| Issue tracker van Bitbucket Cloud vervalt of wijzigt | B6 als laatste; eerst nagaan of dit nog in gebruik is. |
| Reviewer-namen naar UUID kost extra verzoeken | Alleen als er reviewers zijn opgegeven; één opzoeking per naam, daarna in `Warnings`. |
| Bitbucket Data Center (zelf gehost) | Niet nu. Herkennen kan later via `/rest/api/1.0/application-properties`, met een eigen `Kind`. |
| Azure DevOps | Blijft buiten beeld; dit plan raakt `Azure` niet. |

## Bronnen

- [Bitbucket Cloud transitions to API tokens](https://www.atlassian.com/blog/bitbucket/bitbucket-cloud-transitions-to-api-tokens-enhancing-security-with-app-password-deprecation)
- [Bitbucket Cloud enters phase 2 of app password deprecation](https://www.atlassian.com/blog/bitbucket/bitbucket-cloud-enters-phase-2-of-app-password-deprecation)
- [Deprecation notice: password authentication](https://developer.atlassian.com/cloud/bitbucket/deprecation-notice-password-authentication/)
- [Upcoming change to Bitbucket Cloud SSH access](https://community.atlassian.com/forums/Bitbucket-articles/Upcoming-change-to-Bitbucket-Cloud-SSH-access-move-from/ba-p/3234032)
- [Bitbucket Cloud SSH change (DeployHQ)](https://www.deployhq.com/blog/bitbucket-cloud-ssh-hostname-change)

De datums en de precieze Basic-gebruikersnaam (e-mail of gebruikersnaam) komen uit zoekresultaten en
secundaire bronnen, niet uit de officiële REST-documentatie. Bevestig ze bij B0/B1 op het echte account
voordat de code ervan afhangt.
