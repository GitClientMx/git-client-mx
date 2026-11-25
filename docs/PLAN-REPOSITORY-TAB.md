# Tab "Repository": acties, issues en pull requests op één plek

Opdracht van 23 nov. 2026, vastgelegd vóór de bouw. Dit is de opdracht in de woorden van de
eigenaar, plus de aanpak die daaruit volgt. Onderaan staat wat nog onderzocht moet worden.

## 1. De opdracht (letterlijk)

> ik wil een extra tab "Repository", deze hoeft niet altijd in beeld te staan. Ik wil dat het de
> laatste 15 actions toont (codeberg, github en gitlab), luistert naar issues en pull request.
> Wanneer er iets gepushed wordt monitor de workflow. Een deel hebben we al denk ik, maar een
> fatsoenlijke module van die, gebruikt maakt van wat er al is. (Refactoring is altijd goed).
> Houd rekening met de nieuwe layout en filosofie.

## 2. Eisen

| # | Eis | Toelichting |
|---|---|---|
| 1 | Extra tab "Repository" | Niet altijd in beeld: de gebruiker kan hem openen en sluiten |
| 2 | Laatste 15 actions | Van Codeberg, GitHub en GitLab (en Forgejo, zie 3) |
| 3 | Luistert naar issues en pull requests | Wijzigingen verschijnen zonder handmatig verversen |
| 4 | Monitort de workflow na een push | Na een push de bijbehorende run volgen tot die klaar is |
| 5 | Hergebruik wat er al is | Eerst in kaart brengen, dan een nette module eromheen |
| 6 | Refactoring is welkom | Dubbele of verspreide forge-code samenbrengen |
| 7 | Nieuwe layout en filosofie | Zie `PLAN.md` en `ONTWERPTAAL.md`; geen eigen stijl introduceren |

## 3. Uitgangspunten

- **Forge-neutraal.** Geen voorkeursforge: de forge wordt herkend aan de remote-URL (GitHub,
  GitLab, Forgejo, Codeberg). Eén interface, per forge een adapter.
- **Geen kosten- of tokenregistratie.** Alleen status, duur en uitkomst van runs.
- **Uitbreiden vóór bijbouwen.** `internal/forge` heeft al adapters (`adapters.go`), CI-logs
  (`ci_log.go`), Forgejo Actions (`forgejo_actions.go`) en releases (`releases.go`). De nieuwe
  module bouwt daarop voort in plaats van ernaast.
- **Tab op verzoek.** De tab hoeft niet permanent zichtbaar te zijn; hij verschijnt bij openen of
  wanneer er iets te melden is (bijvoorbeeld een lopende run na een push).

## 4. Aanpak in stappen

1. **Verkennen.** Wat doet `internal/forge` al, welke Angular-code toont CI-status, hoe worden
   tabs en panelen in de nieuwe layout opgebouwd, en is er al een pollmechanisme of eventkanaal.
2. **Contract.** Eén forge-neutrale interface vastleggen: `ListRuns(limit)`, `ListIssues`,
   `ListPullRequests`, `WatchRun`. Vastleggen vóór de adapters worden aangepast.
3. **Backend.** Adapters voor GitHub en GitLab toevoegen naast de bestaande Forgejo/Codeberg;
   bestaande code erachter laten schuiven waar dat dubbel werk scheelt.
4. **Monitoring.** Na een push de run opsporen op commit-SHA en pollen tot de status eindigt.
   Backoff bij rate limits; stoppen als de tab of de repo sluit.
5. **Frontend.** Tab "Repository" in de bestaande layout, met een lijst van de laatste 15 runs,
   issues en pull requests. Hergebruik bestaande componenten voor status en lijsten.
6. **Tests.** Per adapter tegen een nepserver (geen echte netwerktoegang of echte
   inloggegevens in tests); frontend met de bestaande testopzet.
7. **Handleiding.** Een pagina in `site/` bij de feature, zoals bij elke andere functie.

## 5. Bevindingen van de verkenning

Alle paden zijn relatief aan de repo-root; regelnummers zijn de stand van 23 nov. 2026.

**Wat er al is**

- `internal/forge` herkent GitHub, GitLab en Forgejo/Codeberg (`detect.go`) en heeft per forge een
  adapter met `CIStatus` (`ci.go`, `adapters.go`) plus losse capabilities: `FailedJob`, `ReadIssue`,
  `FindRelease`, `CreatePullRequest`/`FindPullRequest`, `ReadPullRequest`, `ReadThreads`.
- `Client` heeft `getJSON`, `pagedJSON[T]`, een 401-terugval zonder token en `RateLimitError{Until}`.
- Auth loopt via `ForgeService.resolve` (`internal/services/forge.go`): token per host uit de kluis,
  anders het git-token. Geen nieuwe instelling nodig.
- Eventkanaal: Wails Events (`Notifier.Emit`, `Events.On`). `repo:changed` is een
  metadata-watcher, geen forge-event.
- Forgejo kan al runs lezen zonder sha-filter (`forgejo_actions.go`): direct een "laatste 15".
- Frontend: `ci-status` (vinkje/kruis/stip), `CiStore`, `ReleaseStore.follow` (het dichtstbijzijnde
  voorbeeld van "na een actie monitoren") en `LOOKUPS` met `pinned: false` voor tabs die niet
  altijd in beeld zijn.

**Wat ontbreekt**

- Geen `ListRuns`, `ListIssues`, `ListPullRequests` of `WatchRun`; alles werkt per sha, nummer of
  branch. Er is geen forge-neutraal type voor een run, issue of pull request in een lijst.
- GitHub en GitLab hebben alleen check-runs/pipelines per sha, geen "laatste 15".
- Geen backend-poller voor forges. Al het pollen zit in de frontend (`CiStore` 20 s,
  `ReleaseStore`, `AutoFetchStore`), elk met een eigen timer.
- Niemand koppelt een push aan een run (`SyncService.Push` meldt alleen voortgang).
- Geen conditionele verzoeken (ETag) en geen tijdelijk zichtbare tab bij "iets te melden".

**Refactorkandidaten**

- Drie adapters herhalen per capability hetzelfde patroon (URL, `getJSON`, mappen). Gedeelde
  helpers zoals `githubStyleIssue` bestaan al; die aanpak uitbreiden naar runs en lijsten.
- `ForgeService.ask`/`CIStatuses`, `ci_feedback.go` en `IssueService` lossen elk zelf het doel op.
  Eén gedeelde laag "target voor root" met rate-limit-bewaking.
- Drie frontend-timers (`CiStore`, `ReleaseStore`, `AutoFetchStore`) naar één gedeelde poller.
- CI-state naar label/icoon staat op twee plekken (`ci-status.ts`, `ReleaseStore.ciOf`).

**Antwoorden op de oorspronkelijke vragen**

| Vraag | Antwoord |
|---|---|
| Welke forges? | GitHub, GitLab, Forgejo/Codeberg volledig herkend; Bitbucket en Azure alleen herkend |
| Bestaand eventkanaal? | Ja, Wails Events; geen forge-events |
| Authenticatie? | Hergebruik `ForgeService.resolve`; zonder token werkt een publieke repo |
| Pollfrequentie? | Niet per forge vastgelegd; basis is `RateLimitError.Until`. Anoniem GitHub is 60 per uur, dus voor pollen is een token nodig. Limieten per forge nog bevestigen |
| Plek in de layout? | `LOOKUPS`-entry met `pinned: false` plus lazy route |

## 6. Voorgestelde bouw (volgorde)

1. **Domeintypes en contract:** `Run`, `IssueSummary`, `RequestSummary` en de capabilities
   `RunLister`, `IssueLister`, `RequestLister`. Eerst vastleggen, daarna pas adapters.
2. **Adapters:** Forgejo eerst (runs bestaan al), dan GitHub (`/actions/runs`, `/issues`,
   `/pulls`) en GitLab (`/pipelines`, `/issues`, `/merge_requests`). Tests met `httptest`.
3. **Gedeelde target-laag** in `ForgeService` met rate-limit-backoff.
4. **Backend-poller** per geopende tab, stopt bij sluiten, `Emit("forge:changed", root)`.
   Push-hook in `SyncService.Push` zoekt de run op de HEAD-sha en volgt hem tot hij klaar is.
5. **Frontend:** `ForgeActivityStore` (`RepositoryStore` bestaat al voor open repo's), gedeelde
   poller, pagina onder `features/repository/`, `LOOKUPS`-entry en route, `backend.ts` en
   `fake-backend.ts`, melding-balk voor een lopende run.
6. **Handleiding** in `site/` en bijwerken van `ONTWERPTAAL.md` als het scherm afwijkt.

## 7. Keuzes en wat ervan gebouwd is

Deze keuzes stonden open bij het ontwerp; hieronder staat wat er feitelijk is gebouwd.

- **Zichtbaarheid: beide.** De tab was eerst een Look up-tab (`pinned: false`); sinds 25 nov. 2026 is hij een
  vaste tab naast History (`LOOKUPS`, `pinned: true`, niet "everyday"), omdat de gebruiker hem vaak opent. Daarnaast
  toont de sync-balk na een push "Waiting for CI / CI running / CI passed / CI failed"; een klik opent de tab
  Repository en telt een afgeronde run als gezien (`sync-bar.ts`).
- **Sluiten: weggaan is genoeg.** Er is geen expliciete sluitknop. De tab blijft staan, maar bij het weggaan stopt
  de backend-poller (`UnwatchActivity`): die loopt alleen zolang de pagina open is. De tab heeft daarom ook geen
  teller.
- **Polling: backend-poller met events.** `ForgeService.WatchActivity` meldt een verandering met `forge:changed`;
  de frontend pollt niet meer zelf (zie sectie 8).

## 8. Status

- Verkenning, contract en adapters (GitHub, GitLab, Forgejo/Codeberg) klaar; `RepositoryActivity` in de backend.
- Tab Repository klaar (Look up, `pinned: false`), met polling zolang hij open is.
- **Push volgen klaar (23 nov. 2026).** `SyncStore` meldt na een geslaagde push de HEAD-sha aan
  `RepositoryActivityStore.follow`. Die pollt (5 s tot de run er is, daarna 15 s) tot de run van die commit
  klaar is, ook met een dichte tab; de sync-balk toont "Waiting for CI / CI running / CI passed / CI failed".
  Hij geeft op na 3 min zonder run (repository zonder CI). De gevolgde push staat in localStorage
  (`git-client-mx.followed-push`), dus een herstart van de app (Wails) hervat het volgen bij het openen van
  dezelfde repository, tot 30 min na de push. De forge zegt zelf hoe ver de run is; er is geen andere state.
- **Backend-poller klaar (23 nov. 2026).** `ForgeService.WatchActivity/UnwatchActivity/BoostActivity` (`forge_watch.go`):
  één goroutine per repository vraagt de forge zonder de cache (15 s zolang een run loopt, anders 90 s, 5 s na een
  push gedurende 3 min) en meldt een verandering met `forge:changed`. De frontend pollt niet meer zelf; hij vraagt het
  antwoord op bij een melding. De poller stopt bij `UnwatchActivity` en als de repository sluit.
- **Gedeelde poller klaar.** `core/state/poller.ts` (`once`/`every`/`stop`, stopt met de store) vervangt de losse timers
  in `CiStore`, `ReleaseStore`, `AutoFetchStore` en `RepositoryActivityStore`.
- **Tegen echte forges geprobeerd** (anoniem, publieke repositories; `GCMX_LIVE_FORGE=1 go test ./internal/services -run
  TestLiveForge -v`): Codeberg, GitHub en GitLab geven runs, issues en pull requests. Dat vond twee fouten, nu opgelost:
  een lijst die faalde (Codeberg doet 20 s over de pull requests van `forgejo/forgejo`) werd stil een lege lijst en kwam
  een minuut in de cache. Nu is de time-out 45 s, krijgt zo'n antwoord reden `unreachable`, komt het niet in de cache en
  houdt de lijst die faalde zijn vorige inhoud. GitHub anoniem is na een paar vragen `rate-limited` (60 per uur): de
  tab zegt dat.
- **CI-state-mapping samengebracht (23 nov. 2026).** `core/state/ci-progress.ts` heeft het type `CiProgress`
  (`waiting | running | passed | failed`) met `progressOfState` (commitstatus, voor `ReleaseStore`), `progressOfRun`
  (run van de forge, voor `RepositoryActivityStore`) en `isFinished`. `ReleaseCi` en `FollowState` zijn nu
  `CiProgress` plus hun eigen extra waarde (`unknown`, `none`). `ci-status.ts` blijft apart: dat is het teken per
  commit, geen voortgang, en het heeft alleen een label per `CIState` nodig.
- **GitLab-pipelines van merge requests klaar (23 nov. 2026).** GitLab zet op zo'n pipeline de ref
  `refs/merge-requests/<n>/head` in plaats van een branchnaam. `GitLabAdapter.ListRuns` (`internal/forge/runs.go`) haalt
  het nummer eruit (`mergeRequestOfRef`): de run heet nu "Pipeline #id (merge request !n)" en de branchkolom toont `!n`.
  Pipelines van gewone branches blijven ongewijzigd.
