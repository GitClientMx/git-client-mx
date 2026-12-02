# Wat concurrenten hebben en wij niet, als opdrachten voor agents (27 nov. 2026)

Dit document komt uit een vergelijking op 26 nov. 2026 met GitKraken, Tower, Fork en GitButler (hun
releases tot en met november 2026), en met GitHub Desktop en Sublime Merge. Elk punt is in onze code
nagekeken: wat onder **Nu** staat, is gezocht, niet aangenomen. De bronnen staan onderaan.

Elk punt is één opdracht voor één agent in een eigen worktree. Het werk dat al op de lijst stond
(sparse checkout, een patch toepassen), staat in [nov-26.md](nov-26.md) als D4 en D1 en niet hier.

## Hoe je dit leest

- **Werkwijze.** Lees eerst de [werkwijze in nov-26.md](nov-26.md#werkwijze-voor-elke-agent). Die
  geldt hier ook: tests van hooguit 2 minuten, de bindings, de controles, de MCP-tools, niet pushen,
  en een handleidingpagina bij elke functie die de gebruiker ziet.
- **Waarom** zegt wie het heeft en wat de gebruiker eraan heeft.
- **Nu** zegt wat er in de code is, met bestand en regel.
- **Opdracht** zegt wat er moet komen, **Let op** waar het mis kan gaan, **Klaar als** wanneer het
  af is, en **Raakt** welke bestanden waarschijnlijk veranderen.
- De grootte is **S** (een dag of minder), **M** (een paar dagen) of **L** (een week of meer).
- Bij **eerst vragen** schrijf je eerst een kort ontwerp onder het punt in dit document en meld je
  met `report_status` `waiting` (met `options`) dat de gebruiker moet kiezen. Bouw pas na een ja.

## Uitgangspunten die hier extra tellen

- **Forge-neutraal.** Wat je voor de ene forge bouwt, bouw je voor GitHub, GitLab en Forgejo
  (Codeberg, Gitea) samen. Kan een forge het niet, zeg dat dan in de UI. Kies geen voorkeursforge.
- **Geen kosten.** Geen diensten die geld kosten of tokens tellen. Graphite en een betaalde AI zijn
  dus geen route.
- **Niets naar buiten zonder klik.** Alles wat iets op de forge verandert (mergen, een reactie, een
  repository aanmaken), krijgt een bevestiging die precies zegt wat er gebeurt en waar.
- **Geen programma uit de config van een repository.** Een programma dat de app start (diff-tool,
  editor), komt uit de instellingen van de app of uit de *globale* git-config, nooit uit
  `.git/config`. Een repository van een ander kan anders een eigen programma laten starten. Zo
  doet de app het nu ook met `gpg.program` (zie ROADMAP 37).
- **Tokens.** Tokens staan in de kluis van de app (`TokenVault`, `internal/services/forge_accounts.go`),
  per host. Ze verlaten de app alleen richting de forge zelf en komen nooit in een log.
- **Verzoeken naar buiten** gaan via de `forge.Client` met de bescherming uit `internal/forge/safe.go`:
  geen redirect naar een andere host, geen privé-adres zonder `AllowPrivate`.

## Volgorde

Werk met hooguit twee agents tegelijk. Dit zijn de knooppunten waar agents elkaar raken:

- `internal/forge/`: H1, H6, H7, H9, H10, H12.
- `frontend/src/app/features/history/`: H4 en H5.
- `frontend/src/app/shared/diff/`: H2 en H3.
- `internal/settings/settings.go`: H3, H5, H10, H12 en H14.
- Altijd: de bindings, `backend.ts` en `fake-backend.ts`.

Voorstel, per regel twee punten die elkaar niet raken:

1. H2 + H8
2. H3 + H16
3. H5 + H11
4. H4 (na H5) + H12
5. H1 + H15
6. H6 (na H1) + H14
7. H7a + H9
8. H7b + H13
9. Als laatste H10, omdat het op de meeste andere punten leunt, en H17 (eerst vragen).

---

## Hoog: merk je dagelijks

### H1. Pull requests afhandelen op de forge (L) — klaar met nagebootste antwoorden (27 nov. 2026); echte forge nog niet bewezen

- **Waarom:** GitKraken en Tower laten je een pull request mergen, goedkeuren en erop reageren
  zonder de browser. Wij lezen de status en de gesprekken, maar de gebruiker moet voor elke handeling
  alsnog naar de website.
- **Nu:**
  - Lezen gebeurt in `internal/forge/request_status.go` (`RequestReader`) en
    `internal/forge/request_threads.go` (`CommentReader`).
  - In de frontend staan de gesprekken in `features/requests/request-comments.ts`, met Send to
    agent.
  - Iets terugschrijven kan alleen als reactie bij het sluiten van een issue (`issue_close.go`).
  - Een pull request aanmaken kan wel (`forge/request.go`, `PullRequester`;
    `services/forge_request.go`).
- **Opdracht:** in deze volgorde, elk deel een eigen commit.
  1. **Merge…** met de keuze merge, squash of rebase (alleen de methoden die de forge toestaat), en
     daarna het aanbod om de branch op te ruimen (47).
  2. Een algemene reactie plaatsen, en antwoorden op een gesprek.
  3. **Approve** en **Request changes**.
  4. Een reactie bij een regel: vanuit Compare, of een lokaal gesprek uit "Your review" (65) op de
     forge zetten.

  Elk deel komt als capability-interface in `internal/forge` (zoals `IssueCloser`), voor GitHub,
  GitLab en Forgejo.
- **Let op:**
  - Een weigering van de forge laat je zien met de reden: branch-bescherming, een verplichte review,
    of CI die niet groen is. Zeg niet alleen "mislukt".
  - Een token zonder de juiste rechten geeft een duidelijke melding met welk recht er mist.
- **Klaar als:** er zijn Go-tests per adapter met nagebootste antwoorden, inclusief weigeringen,
  Vitest voor de knoppen en bevestigingen, en een uitbreiding van de livetest (zie D6 in
  nov-26.md) die de gebruiker met een token draait.
- **Raakt:** `internal/forge/request*.go`, `services/forge_request*.go`, `features/requests/*`,
  de bindings.

- **Nu (27 nov. 2026):** alle vier de delen staan, elk als eigen commit en als capability-interface in `internal/forge`
  (`RequestMerger` en `BranchRemover` in `request_merge.go`, `RequestCommenter` in `request_comment.go`, `RequestApprover` in
  `request_review.go`, `LineCommenter` in `request_line.go`) voor GitHub, GitLab en Forgejo. De services staan in
  `services/forge_request_actions.go`, `_comment.go`, `_review.go`, `_line.go` en `_abilities.go`; de knoppen in
  `features/requests/request-status.*` met de bevestigingen in `forge-action-dialog.ts` en `request-actions.ts`.
  - Mergen kiest alleen uit wat de forge toestaat. GitLab laat de projectinstelling de manier bepalen: daar is alleen squash te
    kiezen en geen rebase. Daarna volgt het aanbod de branch op te ruimen, op de forge en lokaal.
  - GitLab kent geen Request changes in zijn API: de knop ontbreekt en het vak zegt waarom (`RequestAbilities.Limits`).
  - Forgejo kent geen antwoorden op een regel: een antwoord is een opmerking op dezelfde plek in een review.
  - Een weigering komt met de reden (`explainRefusal`) plus de melding van de forge; een 403 noemt het recht dat het token mist
    (`neededRight`). Dat tweede is een schatting per forge, geen gegarandeerde naam van het recht.
  - Bewezen met nagebootste antwoorden: Go-tests per adapter (merge-manieren, weigeringen 403/405/409/422, zonder token) en per
    service, Vitest voor de knoppen en bevestigingen. Nog niet bewezen op een echte forge: `TestLiveForgeRequestActions`
    (`services/forge_live_actions_test.go`) leest standaard alleen; met `GCMX_LIVE_FORGE_WRITE=1` en `GCMX_LIVE_FORGE_REVIEW=1`
    schrijft hij. Mergen test hij nooit; dat doet de gebruiker met de hand op een wegwerprequest.
  - Open: GitLab-positie bij een hernoemd bestand (oud en nieuw pad zijn gelijk gezet), een reactie over meer regels op Forgejo
    en GitLab is één regel met het bereik in de tekst, en de uitkomst van de livetest staat nog niet in `toekomst/README.md`.

### H2. Kleur voor code in de diff en in Blame (M)

- **Waarom:** Tower 15 (Windows, 2026), Fork, Sublime Merge en GitKraken kleuren code in de diff.
  Dat leest veel sneller, en we zien het elke dag.
- **Nu:**
  - De eigen kleurder `frontend/src/app/shared/syntax/highlight.ts` bestaat, maar alleen Browse
    gebruikt hem (`features/browse/browse-page.ts:16`).
  - De diff-rijen (`shared/diff/diff-rows.ts`, `diff-viewer.*`) en Blame (`features/blame/`) zijn
    ongekleurd.
- **Opdracht:** kleur de regels in de diff-weergave (Changes, History, Compare, stashes, snapshots)
  en in Blame met dezelfde kleurder. Zet er een schakelaar bij in de diff-voorkeuren
  (`diff-preferences.ts`), standaard aan.
- **Let op:**
  - De woordverschillen (`word-diff.ts`) en de gedempte verplaatste blokken (`structure.ts`) moeten
    zichtbaar blijven boven de kleur.
  - Een meerregelige string of opmerking die in een eerdere hunk begint, kleurt binnen één hunk
    misschien fout. Neem de toestand mee binnen een hunk, en accepteer de rest.
  - Houd grote bestanden snel: begrens het aantal regels dat gekleurd wordt, of kleur alleen wat
    zichtbaar is.
  - Contrast minstens 4,5:1, in het lichte en het donkere thema.
- **Klaar als:** er is Vitest voor de combinatie van kleur met woordverschil en voor een groot
  bestand, plus screenshots in de handleiding.
- **Raakt:** `shared/diff/*`, `shared/syntax/*`, `features/blame/*`.
- **Status: af (27 nov. 2026).**
  - Af: de schakelaar **Colors** in `DiffPreferences.syntax` (standaard aan, ook in het menu van het diff-paneel en
    onder Options in Blame); `highlightLines` in `highlight.ts` en `shared/diff/diff-syntax.ts` (kleur per hunk, per
    kant, met de toestand binnen de hunk); `mergePieces` legt de woordmarkering over de kleur; verplaatste blokken
    blijven gedempt en gekleurd; grens van 5000 regels per diff of bestand en geen kleur voor een hunk met een regel
    langer dan 2000 tekens; eigen tokens `diff-syntax-*` die in beide thema's 4,5:1 halen op alle achtergronden
    (getest in `diff-syntax.spec.ts`); Vitest voor kleur + woordverschil, het grote bestand en Blame; handleiding en
    screenshots (`changes`, `blame`, `diff-colors-dark`).
  - Nog niet: een tekst of opmerking die in een eerdere hunk begint, kleurt fout (bewust geaccepteerd); in Blame
    alleen de eerste 5000 regels; geen taal buiten de lijst van `highlight.ts`; de demping van verplaatste blokken
    (opacity 0.6) valt buiten de 4,5:1.

### H3. Een externe diff- en merge-tool (M)

- **Waarom:** Fork, Tower, SourceTree en SmartGit openen een diff of conflict in Beyond Compare,
  KDiff3, Meld, WinMerge of VS Code. Wie zo'n tool gewend is, mist hem meteen.
- **Nu:**
  - Er is geen `difftool` of `mergetool` in de code.
  - Wel is er "Open in editor" (`internal/services/browse_editor.go`). Die zet een alleen-lezen kopie
    in een tijdelijke map en start de editor uit de instellingen van de gebruiker
    (`features/settings/editor-settings.ts`). Volg dat patroon.
- **Opdracht:**
  - Onder Instellingen kies je een tool uit voorinstellingen (Beyond Compare, KDiff3, Meld,
    WinMerge, VS Code met `code --wait --diff` en `--merge`), of je geeft zelf een programma met
    argumenten en de plaatshouders `{base}`, `{local}`, `{remote}` en `{merged}`.
  - **Open in diff tool** in het menu van een bestand in de diff: de app zet beide kanten als
    alleen-lezen kopie in een tijdelijke map.
  - **Open in merge tool** bij een conflict:
    - Eerst een snapshot.
    - Dan base, ours en theirs naar tijdelijke bestanden, en wachten tot de tool sluit.
    - Daarna de vraag "Use the result?" voordat het bestand wordt overschreven en gestaged.
- **Let op:**
  - Lees nooit `diff.tool`, `merge.tool` of `mergetool.*.cmd` uit de config van de repository; zie
    de uitgangspunten.
  - Start het programma met losse argumenten, niet via een shell, zodat een bestandsnaam geen
    commando kan worden.
- **Klaar als:** er zijn Go-tests met een nep-tool (een klein testprogramma) voor diff, voor merge
  met en zonder wijziging, en voor een tool die faalt, plus Vitest en een handleidingpagina.
- **Raakt:** `browse_editor.go` (of een nieuwe `diff_tool.go`), de instellingen, `shared/diff/*`, de
  merge-editor.
- **Status: af (27 nov. 2026), op twee dingen na.**
  - Af: `DiffToolService` in `internal/services/diff_tool.go` (`OpenDiff`, `OpenMerge`) met `desktop.RunTool` (losse
    argumenten, geen shell, wacht tot de tool sluit). Het programma komt uit de instellingen van de app
    (`DiffToolPreference`, localStorage zoals de editor), nooit uit `diff.tool`, `merge.tool` of `mergetool.*.cmd`.
    Voorinstellingen: Beyond Compare, KDiff3, Meld, WinMerge, VS Code, of een eigen programma met `{base}`, `{local}`,
    `{remote}` en `{merged}`. **Open in diff tool** zit in het menu van de diff bij Changes, History en Compare
    (`shared/diff/diff-tool-actions.ts`); **Open in merge tool** staat in het conflictpaneel. De merge maakt eerst een
    snapshot (`SnapshotMergeTool`), geeft het resultaat terug zonder het bestand te wijzigen, en de frontend vraagt
    "Use the result?" voor `saveConflict` het bewaart en stagt. Go-tests met een nep-tool (het testprogramma zelf) voor
    diff, merge met en zonder wijziging, een falende en een ontbrekende tool; Vitest voor instellingen, menu en
    conflictpaneel; handleidingpagina `diff-and-merge-tool.md`.
  - Nog niet: de commandoregels van WinMerge en Beyond Compare zijn niet met de echte programma's geprobeerd; screenshots
    voor de handleidingpagina; "Open in diff tool" in het review-dossier van een agent.

### H4. Slepen in de graph (M) — gedaan (27 nov. 2026)

- **Waarom:** in GitKraken, Tower en Fork sleep je een branch op een branch (merge of rebase) of een
  commit op een branch (cherry-pick). Dat is de snelste manier om te doen wat je ziet.
- **Nu:** slepen kan alleen in de rebase-editor (`features/rebase/rebase-editor.ts`, met CDK
  drag-drop). De graph staat in `features/history/commit-list.*`, `graph-cell.ts` en
  `graph-paths.ts`. Merge, rebase en cherry-pick bestaan al als acties in de menu's.
- **Opdracht:** maak de kop van een branch en een commit sleepbaar in de graph.
  - Laat je los op een branch, dan verschijnt een klein menu: **Merge <A> into <B>**, **Rebase <A>
    onto <B>** of **Cherry-pick <commit> onto <B>**.
  - Staat B niet uitgecheckt, dan zegt het menu dat de app eerst naar B wisselt.
  - Elke keuze gaat via de bestaande actie, met dezelfde bevestiging, snapshot en Ongedaan maken.
- **Let op:**
  - Slepen komt erbij en vervangt niets: elke actie blijft via het menu en het toetsenbord
    bereikbaar.
  - Een sleep die per ongeluk loslaat, doet niets zonder het menu.
- **Hangt af van:** H5 (dezelfde bestanden).
- **Klaar als:** er is Vitest voor slepen en loslaten, het menu en annuleren, en een e2e-test voor
  één merge.
- **Raakt:** `features/history/*`.
- **Gedaan:** het label van een branch en een commit (elders in de rij) zijn sleepbaar in `CommitList` (eigen pointer-gebeurtenissen, drempel
  6 px, Escape breekt af; de CDK-sleep past niet bij virtual scroll). Loslaten op het label van een lokale branch meldt `dropped`; de
  geschiedenispagina toont dan `GraphDropMenu` (Merge A into B, Rebase A onto B, Cherry-pick X onto B; keuzes in `graph-drop.ts`). Loslaten
  elders, op dezelfde of een remote branch, of Escape doet niets. De acties staan nu in `IntegrateActions` (`features/branches/`), dat ook de
  weergave Branches en het commitmenu gebruiken: dezelfde bevestiging, snapshot en Ongedaan maken. `GraphDropActions` zet het wisselen
  ervoor: eerst vragen, dan `switchTo`, en alleen bij succes de actie; een mislukte wissel (lokale wijzigingen) stopt alles.
  Vitest in `graph-drag.spec.ts`, e2e in `e2e/graph-drag.e2e.ts` (een merge), handleiding in `history.md` met `history-drag` en `history-drag-menu`.
  - Een rebase van A op B gebeurt op A, dus daar wisselt de app naar A (niet naar B); merge en cherry-pick wisselen naar B.
  - Nog niet: automatisch scrollen van de lijst bij slepen naar de rand; slepen met het toetsenbord of aanraking (de menu's blijven daarvoor);
    een remote branch als doel; een commit loslaten op een tag. Als je na het wisselen de bevestiging van de actie annuleert, blijft de
    doelbranch uitgecheckt (de eerste vraag zegt dat).

### H5. Branches in de graph verbergen, alleen één tonen, en vastpinnen (S tot M) — gedaan (27 nov. 2026)

- **Waarom:** GitKraken (vastpinnen sinds 11.10) en Fork laten je branches verbergen, één branch
  alleen tonen ("solo"), of een branch links in de graph vastzetten. Met veel agent-branches is de
  graph anders onleesbaar.
- **Nu:** niets daarvan. `HistoryQuery` (`internal/services/history.go`) kiest wat `git log` toont.
  De lanes worden in `features/history/graph-paths.ts` verdeeld. Er zijn wel de schakelaars Agent
  lanes en Only agents (`agent-lane-toggles.ts`).
- **Opdracht:**
  - In het menu van een branch: **Hide**, **Show only this** en **Pin to the left**.
  - Bewaar de keuze per repository.
  - Boven de graph staat een chip "3 branches hidden", met **Show all**.
  - Verbergen betekent: de ref niet als startpunt van `git log` meegeven. Een commit die ook op een
    zichtbare branch zit, blijft staan.
- **Klaar als:** er zijn Go-tests voor de query met verborgen refs en Vitest voor de chip en het
  vastpinnen.
- **Raakt:** `history.go`, `features/history/*`, de instellingen.
- **Gedaan:** `HistoryQuery.HiddenRefs` en `PinnedRefs` (volledige refnamen). Verborgen refs gaan als `--exclude=<naam>` vóór
  `--branches` en `--remotes` mee (`git.LogOptions.Hidden`); HEAD gaat altijd mee, dus de huidige branch blijft staan. Vastpinnen:
  `git.Graph.Pin` houdt de meest linkse banen vrij voor de tips van de vastgepinde branches. De keuze staat per repository in
  `settings.GraphViews` (`internal/settings/graphview.go`, aparte struct) en gaat via `HistoryService.GraphView` en `SetGraphView`.
  Frontend: `GraphViewStore`, rechtsklik op een branchlabel in de lijst (menu **Hide**, **Show only this**, **Pin to the left** /
  **Unpin from the left**) en een chip "N branches hidden" met **Show all**. Een lokale branch gaat samen met de remote branch die hij
  volgt weg, anders blijft hij door die remote in beeld. Pagina: `history.md`, met twee screenshots.
  - **Show only this** bewaart een korte lijst zichtbare branches (`HistoryQuery.OnlyRefs`, `GraphView.Only`; startpunten via `for-each-ref`, niet `--glob`)
    in plaats van elke andere branch als verborgen te noemen: dat paste niet boven `maxViewRefs` (500). Hoogstens 20 branches.
  - **Niet gedaan:** tags worden niet verborgen (**Show only this** laat ze staan); er is geen menu op een branch buiten de graph
    (de Branches-pagina); een vastgepinde branch die geen tip is, maar al door een andere baan loopt, krijgt zijn baan niet links;
    slepen (H4) volgt.

### H6. Gestapelde pull requests (M tot L) — klaar voor ketens van agents met nagebootste antwoorden (27 nov. 2026); echte forge nog niet bewezen

- **Waarom:** GitButler (0.22, met de gestapelde pull requests van GitHub) en Tower (via Graphite)
  maken van een keten branches een stapel pull requests, elk tegen de branch eronder. Wij hebben
  ketens van agents (44), maar alleen lokaal.
- **Nu:** de ketens staan in `internal/services/agent_chains.go` en `chain_rebase.go` (Rebase onto).
  Een pull request aanmaken gaat via `PullRequester` (`internal/forge/request.go`). Er is geen
  pull-request-stapel.
- **Opdracht:**
  - **Open stacked pull requests** bij een keten. Elke branch krijgt een pull request met als basis
    zijn ouder-branch; de onderste gaat tegen `main`. De beschrijving van elk pull request noemt de
    stapel met links.
  - Landt de ouder, dan zet de app de basis van het volgende pull request om naar `main`. Daar is
    een nieuwe capability voor nodig: het doel van een pull request wijzigen, voor GitHub, GitLab
    en Forgejo.
  - Werkt de gestapelde pull request van GitHub via de API, gebruik dat dan voor GitHub, en val
    elders terug op gewone pull requests met de juiste basis.
- **Let op:** geen Graphite of andere externe dienst. Begin met ketens van agents. Een keten van
  eigen branches is een tweede stap (eerst vragen).
- **Hangt af van:** H1 (dezelfde bestanden in `internal/forge`).
- **Klaar als:** er zijn Go-tests voor de volgorde van aanmaken, de beschrijving en het omzetten van
  de basis, per forge.
- **Status: af voor ketens van agents (27 nov. 2026); een keten van eigen branches is niet gebouwd.**
  - **Af:**
    - `forge.RequestRetargeter` (`RetargetPullRequest`) en `forge.RequestDescriber` (`SetPullRequestBody`) in
      `internal/forge/request_retarget.go`, voor GitHub, GitLab en Forgejo (Gitea, Codeberg).
    - `StackService` (`internal/services/forge_stack.go`): `StackPlan` leest en zegt per branch van de keten wat er gebeurt
      (`create`, `retarget`, `keep`, `landed`, `manual`), `ApplyStack` voert het uit van onder naar boven.
    - Het plan heeft een sleutel; is de stapel intussen veranderd, dan weigert `ApplyStack`.
    - De beschrijving van elk nieuw request noemt de hele stapel met links; die wordt na het aanmaken bijgewerkt, want de
      adressen van de requests erboven bestaan dan pas.
    - Een bestaand request houdt zijn eigen beschrijving.
    - Een mislukking stopt de stapel: wat er stond blijft, de rest wordt niet begonnen, en de melding noemt de namen. De app
      haalt niets weg.
    - Frontend: **Open stacked pull requests…** in het menu ⋯ van een agent die op een andere voortbouwt, en in het
      contextmenu; de dialoog (`stack-dialog.ts`) toont plan, voortgang en uitkomst. Handleiding: `stacked-pull-requests.md`.
  - **Keuze voor GitHub:** gewone pull requests met de ouder-branch als basis, net als bij de andere forges. GitHub heeft een
    eigen gestapelde variant, maar ik kon geen API vinden die de app kan aanroepen en nagaan (en er is geen echte
    GitHub-forge om het te proberen). De dialoog en de handleiding zeggen dit.
  - **Bewezen met nagebootste antwoorden** (`forge_stack_test.go`, `request_retarget_test.go`, `stack.spec.ts`, per forge):
    de volgorde van aanmaken (onder naar boven, ouder als basis), de beschrijving met de stapel, het omzetten van de basis na het
    landen (en alleen dat verzoek), een mislukking midden in de stapel, een verouderd plan, geen token, een bestaand request.
  - **Nog niet:**
    - Een keten van eigen branches, zonder agents. **Eerst vragen** (zie het ontwerp hieronder).
    - Het omzetten gebeurt op een klik in dezelfde dialoog, niet vanzelf op de achtergrond zodra de forge meldt dat de ouder
      landde: er is geen poll van de forge voor.
    - Landt de ouder als squash- of rebase-merge, dan bevat de bovenste branch nog commits van de ouder: **Rebase onto…** en een
      push zijn nog handwerk.
    - De echte forges: alleen een echte GitHub, GitLab en Forgejo kunnen bewijzen dat `PATCH`/`PUT` met `base` of
      `target_branch` daar zo wordt aangenomen, en hoe elke forge een basis weigert die niet bestaat.
  - **Ontwerp voor een keten van eigen branches (wacht op een ja):** de koppeling branch-naar-ouder staat nu alleen voor agents
    (`AgentParents`, in de instellingen). Voor eigen branches zou de gebruiker een ouder kiezen bij **Create pull request…**
    (een lijst met zijn lokale branches), de app bewaart die keuze op dezelfde plek, en `StackService.chain` loopt dezelfde
    ketting af. De rest (plan, volgorde, beschrijving, omzetten) blijft gelijk. Risico: een koppeling die de gebruiker met git
    zelf verbreekt (rebase, branch hernoemen) wijst dan een verkeerde ouder aan; het plan toont de ouder altijd.

### H7. Bitbucket en Azure DevOps (twee opdrachten, elk L)

- **Waarom:** GitKraken, Tower en Fork ondersteunen ze. Ons uitgangspunt is dat we geen forge
  voortrekken; nu herkennen we deze twee wel, maar doen we er niets mee.
- **Nu:**
  - `internal/forge/detect.go:24` en `:39` herkennen Bitbucket (en Azure).
  - `NewAdapter` (`internal/forge/ci.go:73`) geeft `ErrUnsupported` voor beide.
  - De interfaces die een adapter kan implementeren:
    - `Adapter` (CI-status, `ci.go:47`)
    - `RequestReader`, `PullRequester`, `CommentReader`
    - `RunLister`, `IssueLister`, `RequestLister`
    - `IssueReader`, `IssueCreator`, `IssueCloser`
    - `RepositoryLister`, `ReleaseFinder`, `SigningKeyUploader`, `LogFetcher`
- **H7a is uitgevoerd** (2 dec. 2026), volgens [bitbucket/README.md](bitbucket/README.md); daar staat ook wat
  live bevestigd is. Issues vervielen: Bitbucket heeft ze verwijderd. De SSH-host staat in `detect.go`.
- **Opdracht H7a, Bitbucket Cloud:**
  - Een adapter op `https://api.bitbucket.org/2.0`, in deze volgorde: CI-status (commit statuses),
    pull requests lezen en aanmaken, de lijsten voor de tab Repository, en issues (als de
    repository ze aan heeft staan).
  - Inloggen met een API-token uit de kluis.
  - Bitbucket Data Center (`/rest/api/1.0`) komt later.
  - Ga ook na wat de nieuwe SSH-host van Bitbucket is: GitKraken meldt dat bitbucket.org vanaf
    12 nov. 2026 geen SSH-verbindingen meer aanneemt. Voeg die host toe aan `detect.go`.
- **Opdracht H7b, Azure DevOps:**
  - Herken de vormen `https://dev.azure.com/<org>/<project>/_git/<repo>`,
    `git@ssh.dev.azure.com:v3/<org>/<project>/<repo>` en de oude `<org>.visualstudio.com`.
  - Een adapter op `https://dev.azure.com/<org>/<project>/_apis/...` met `api-version`, en een PAT
    uit de kluis.
  - Volgorde: build-status van een commit, pull requests lezen en aanmaken, de lijsten. Work items
    (Boards) komen later.
- **Let op:**
  - Alles loopt via `forge.Client` en `safe.go`.
  - Zeg in de UI wat een forge niet kan, in plaats van een lege lijst te tonen.
- **Klaar als:** er zijn Go-tests per capability met nagebootste antwoorden, `TestLiveForge` is
  uitgebreid met een publieke repository, en de status van 26 in ROADMAP en ONTWIKKELEN.md is
  bijgewerkt.
- **Raakt:** `internal/forge/*` (nieuwe bestanden, `detect.go`, `ci.go`). H7a en H7b raken allebei
  `detect.go` en `ci.go`: draai ze na elkaar.

---

## Midden

### H8. Commit-sjablonen en mede-auteurs (S tot M)

- **Waarom:** Tower 11 kreeg commit-sjablonen; GitHub Desktop heeft mede-auteurs met een keuzelijst.
  Teams met een vaste vorm of met pair-programming missen dat.
- **Nu:** we lezen `commit.template` niet en er is niets met `Co-authored-by`. Het commitpaneel staat
  in `features/changes/commit-panel.ts`, het committen in `internal/services/commit.go`. Er is een
  commitconcept per repository (issue 7).
- **Opdracht:**
  - **Sjabloon:** is het bericht leeg en is er geen concept, vul het dan met het bestand uit
    `commit.template`.
    - Haal regels die met het commentteken beginnen (`core.commentChar`, standaard `#`) weg bij het
      committen, zoals git dat doet.
    - Een concept gaat altijd voor het sjabloon.
  - **Mede-auteurs:** een veld "Co-authors". Suggesties komen uit `git shortlog -sne` over de
    recente geschiedenis en uit eerder gekozen mede-auteurs. Bij het committen komen ze als
    `--trailer "Co-authored-by: Naam <e-mail>"` mee (de app eist git 2.40, dat kan dit).
- **Let op:**
  - `commit.template` kan naar elk pad wijzen, ook uit de config van de repository. Lees alleen een
    gewoon bestand van hoogstens 64 KiB.
  - Gaat de tekst daarna naar Claude (commitbericht laten voorstellen), dan via `internal/redact`.
- **Klaar als:** er zijn Go-tests voor sjabloon, commentregels en trailers, plus Vitest voor het
  veld.
- **Raakt:** `commit.go`, `commit-panel.ts`, `internal/git` (config lezen).
- **Status:** af. Sjabloon (`CommitService.Template`, bestand van hoogstens 64 KiB, gewoon bestand),
  commentregels weg bij het committen (`core.commentString` of `core.commentChar`, `auto` geldt als
  `#`) en mede-auteurs als `--trailer` (`CommitWithCoAuthors`, `CoAuthorSuggestions`) hebben Go-tests;
  het veld heeft Vitest. Een concept gaat voor: het sjabloon vult alleen een leeg bericht en wijkt voor
  een merge-bericht of een voorstel. Niet gedaan: de eerder gekozen mede-auteurs staan in
  `localStorage` (per machine, niet per repository); er gaat nergens sjabloontekst naar Claude, dus
  `internal/redact` is niet nodig geweest; geen screenshot in de handleiding.

### H9. Een lokale repository publiceren op de forge (M) — klaar met nagebootste antwoorden (27 nov. 2026); echte forge nog niet bewezen

- **Waarom:** GitHub Desktop en GitKraken hebben **Publish repository**: van een map zonder remote
  maak je in één stap een repository op de forge. Wij kunnen alleen clonen uit een lijst.
- **Nu:** `internal/forge/repos.go` (`RepositoryLister`) leest alleen de lijst. Remotes beheer je in
  `internal/services/remotes.go`, pushen gebeurt in `sync.go`.
- **Opdracht:** **Publish to…** bij een repository zonder remote, en in de palette.
  - De gebruiker kiest een host waarvoor een token in de kluis staat, de eigenaar (zichzelf of een
    organisatie of groep), een naam, of de repository privé is (standaard ja) en een beschrijving.
  - De app maakt de repository aan via een nieuwe capability `RepositoryCreator`, voor GitHub,
    GitLab en Forgejo. Daarna zet hij `origin` en pusht de huidige branch met upstream.
- **Let op:**
  - De bevestiging zegt of de repository publiek wordt.
  - Lukt de push niet, dan blijft de lege repository op de forge staan. Zeg dat; verwijder niets
    vanzelf.
- **Klaar als:** er zijn Go-tests per forge met nagebootste antwoorden, Vitest voor de dialoog, en
  een handleidingpagina.
- **Raakt:** `internal/forge/repos.go` (of een nieuw bestand), `remotes.go`,
  `features/start/new-repository-dialog.ts`.
- **Gedaan (27 nov. 2026):**
  - `internal/forge/publish.go`: `RepositoryCreator` (`RepositoryOwners`, `CreateRepository`) voor GitHub, GitLab
    (groep bij nummer, `namespace_id`) en Forgejo/Gitea/Codeberg. Een weigering komt terug als `RejectedError` met de
    reden van de forge; een bestaande naam krijgt een eigen melding; bij 401, 403 en 404 staat per forge welk recht
    het token mist.
  - `internal/services/forge_publish.go`: `PublishHosts`, `PublishOwners` en `PublishRepository` op `ForgeService`.
    Vaste volgorde: controleren (geen remote, een branch met een commit, de eigenaar staat in de lijst van de forge),
    aanmaken, `origin` zetten, pushen met upstream. Lukt de push niet, dan is dat geen fout maar `Pushed` onwaar met
    `PushError`; `origin` en de lege repository blijven staan en de app verwijdert niets.
  - `features/publish/publish-dialog.ts` (host, eigenaar, naam, beschrijving, privé standaard aan, bevestiging die
    zegt wat, waar en of het publiek wordt), de knop **Publish to…** in **Remotes…** zolang er geen remote is, en het
    palette-commando (alleen zonder remote). Handleiding: `publish-to-a-forge`.
  - Bewezen met nagebootste antwoorden: aanmaken, naam bestaat al, geen recht (per forge, 401 en 403), ongeldige naam,
    privé of publiek, organisatie of groep als eigenaar, de volgorde (origin pas na de forge), een mislukte push,
    en weigeringen vóór er iets naar de forge gaat. Niet bewezen: een echte forge (GitHub, GitLab, Forgejo), de echte
    rechten die een token nodig heeft, en de push met de login van git naar een echte forge.
  - Niet gedaan: een README, licentie of .gitignore op de forge meegeven (de repository is leeg; zie New repository),
    GitLab `internal` als zichtbaarheid, meer dan 100 organisaties of groepen, en een SSH-adres als `origin` (het is het
    https-adres, want het token en de login van git gaan over https).

### H10. Overzicht over al je repositories (L) — deel 1 en 2 klaar met nagebootste antwoorden (27 nov. 2026); deel 3 (eigen venster) niet gebouwd; echte forge nog niet bewezen

- **Waarom:**
  - GitKraken heeft Launchpad (pull requests, issues en CI van al je repositories op één plek) en
    Workspaces (groepen van repositories).
  - Fork 2.71 heeft workspaces per venster.
  - Wij hebben tabs, en per repository de tab Repository.
- **Nu:**
  - Per repository geeft `forge_activity.go` de runs, issues en pull requests.
  - `forge_watch.go` pollt de open repository.
  - De recente repositories staan in de instellingen.
- **Opdracht, in twee delen:**
  1. **Groepen van repositories.** Een naam en een lijst mappen, in de instellingen. Een groep open
     je in één keer als tabs, en Fetch werkt voor de hele groep.
  2. **Across repositories**, een pagina die per repository uit een groep (of uit de open tabs)
     toont:
     - de CI van de hoofdbranch;
     - open pull requests waar je om review gevraagd wordt of die van jou zijn;
     - aan jou toegewezen issues.

     De pagina gebruikt `RunLister`, `RequestLister` en `IssueLister`, en een klik opent de
     repository op die plek.
- **Let op:**
  - Snelheidslimieten: alleen laden bij openen en bij **Refresh**, via de cache, en
    `RateLimited` laten zien in plaats van stil te falen.
  - Wie "jij" bent, verschilt per host: haal dat op met het token van die host.
  - Gebruik de zoek-API van GitHub niet als enige route, want dat is niet forge-neutraal.
- **Eerst vragen:** wat precies op de pagina komt, en of groepen ook een eigen venster krijgen.
- **Besluiten van de gebruiker (27 nov.):** de pagina toont per repository de CI van de hoofdbranch, de open pull requests
  waar om jouw review gevraagd wordt of die van jou zijn, de aan jou toegewezen issues en de lokale stand (branch,
  onopgeslagen wijzigingen, voor/achter). Een groep krijgt later ook een eigen venster (deel 3, niet gebouwd).
- **Af, deel 1 (27 nov.):** groepen van repositories.
  - `internal/settings/groups.go` (de lijst `repositoryGroups`, één additief veld in `settings.go`) en
    `internal/services/groups.go` (`GroupService`): aanmaken, hernoemen, verwijderen, mappen toevoegen en weghalen, en
    `Fetch` voor de hele groep (drie tegelijk, voortgang via `group:fetch`, een samenvatting per repository; een
    mislukking stopt de rest niet, en het vraagt nooit om een wachtwoord). `SyncService.fetchQuietly` is de gedeelde kern met
    het vanzelf ophalen.
  - Een map die niet meer bestaat of geen repository meer is, wordt gemeld (`missing`, `not-repository`) en blijft staan
    tot de gebruiker hem weghaalt.
  - Pagina `/groups` (startscherm en palette: Repository groups…), handleiding `repository-groups`.
- **Af, deel 2 (27 nov.):** de pagina Across repositories (`/across`, palette: Across repositories…).
  - `AcrossService` (`internal/services/across.go`) geeft per map van de groep (of van de open tabs) de lokale stand en het
    forge-deel (`forge_across.go`): de nieuwste run op de hoofdbranch (`origin/HEAD`, anders `main` of `master`), de open
    requests waar om jouw review gevraagd wordt of die van jou zijn, en de aan jou toegewezen issues. Het gebruikt de lijsten
    en de cache van `forge_activity.go` (een eigen aanroep per repository, drie tegelijk, alleen bij openen en bij Refresh).
  - "Jij" komt van de nieuwe capability `forge.UserLooker` (`CurrentUser`, `/user` bij GitHub en Forgejo, `username` bij
    GitLab), met het token van die host en onthouden bij de target; geen zoek-API. `IssueSummary.Assignees` en
    `RequestSummary.Reviewers` (ook GitLab) zijn nieuw; het filter loopt in de service.
  - Zonder forge, zonder token, geweigerd (`no-access`), `rate-limited` of `unreachable` komt als reden terug naast de lokale
    stand; een map die niet bestaat of geen repository is, geeft één regel (`missing`, `not-repository`). Een klik opent de repository
    in de tab Repository op de juiste lijst en het juiste ding (`?view=…&choose=…`), of in Changes bij de lokale stand.
  - Bewezen met nagebootste antwoorden: CI, requests en issues, "jij" per host, `rate-limited` (en daarna met rust laten), een
    repository zonder token, zonder forge, een geweigerd token, een ontbrekende map, een map buiten de groep, de grens van drie
    tegelijk, en `CurrentUser` per forge. Niet bewezen: een echte GitHub, GitLab of Forgejo (de velden `requested_reviewers` en
    `reviewers`, het gedrag bij echte tokens en echte limieten).
  - Niet gedaan: de lijsten hebben de limiet van 15 van de tab Repository, dus een oud toegewezen issue in een drukke
    repository kan ontbreken; teams als reviewer (GitHub `requested_teams`) tellen niet mee; deel 3 (een eigen venster).

### H11. Een build voor Windows op ARM (S tot M)

- **Waarom:** GitKraken (11.8) en Tower (11) leveren sinds 2026 een ARM-build. Op een Snapdragon-
  laptop draait onze amd64-build via emulatie, en git-processen zijn daar duur.
- **Nu:** `.forgejo/workflows/release.yml:147` bouwt alleen `GOARCH: amd64`. De updater kan al
  kiezen: `internal/update/update.go:235` zoekt `-<arch>-installer.exe`, en `Arch` staat op
  `update.go:111`.
- **Opdracht:**
  - Bouw in de release-workflow ook `GOARCH=arm64` (`CGO_ENABLED=0`, zoals nu): een eigen `.syso`
    en een eigen NSIS-installer `…-arm64-installer.exe`.
  - Neem beide op in `SHA256SUMS` met de handtekening, en laat `publish.sh` beide uploaden naar
    Forgejo en Codeberg.
  - Zorg dat een ARM-installatie alleen de ARM-installer kiest.
- **Let op:**
  - We hebben geen ARM-machine. Controleer in CI het machinetype in de PE-kop van de exe (0xAA64),
    en laat de gebruiker hem op een echt apparaat proberen.
  - De runner `knorretje` is Linux; cross-compileren werkt zonder cgo.
- **Klaar als:** een release (of een droge run van de workflow) levert beide installers met
  geldige `SHA256SUMS`, en er is een Go-test dat de updater de juiste installer kiest.
- **Raakt:** `release.yml`, `publish.sh`, `internal/update/*`.

- **Af (27 nov.):** de release-workflow bouwt `amd64` en `arm64` (`CGO_ENABLED=0`), met een eigen `.syso`
  en een eigen NSIS-installer per architectuur; beide staan in `SHA256SUMS` (ondertekend) en `publish.sh`
  uploadt alles in `dist/release`. `build/release/check-pe.sh` controleert in CI het machinetype in de
  PE-kop (0x8664 of 0xAA64). `TestLatestKiestInstallerPerArchitectuur` toont dat de updater per
  architectuur de juiste installer kiest. **Nog niet bewezen:** een echte workflow-run (met `makensis`) en
  een installatie op een ARM-apparaat.

### H12. Jira en Linear met API (M) — gedaan (27 nov. 2026)

- **Gedaan:** `forge.Tracker` (`internal/forge/tracker.go`) leest een issue van Jira Cloud (API 3, e-mail en token),
  Jira Data Center (API 2, Bearer) en Linear (GraphQL, sleutel zonder Bearer); `IssueService.TrackerDetails`
  (`internal/services/issues.go`) zoekt de tracker op voorvoegsel en haalt de sleutel uit de kluis onder de host
  (`api.linear.app` voor Linear). `settings.IssueTracker` heeft `kind`, `base`, `email` en `allowPrivate`; de sleutel zelf
  staat alleen in de kluis. De dialoog Issue trackers heeft per regel een koppeling; `LinkedText` (tooltip) en New agent
  from issue (`PROJ-45`) gebruiken haar. De tekst gaat door `redact.Secrets`. Een privé-adres mag alleen met
  `allowPrivate` na een bevestiging in de dialoog. Handleiding: `jira-and-linear.md`.
  Niet gedaan: de beschrijving van Jira Cloud (ADF, geen platte tekst), Trello, zoeken of lijsten, en screenshots van de
  nieuwe dialoog. Alleen een echte Jira of Linear bewijst dat de antwoordvormen kloppen.

- **Waarom:** GitKraken haalt titel en stand op uit Jira, Linear en Trello. Wij maken `PROJ-45` alleen
  klikbaar.
- **Nu:** een tracker is een URL-sjabloon (`internal/settings/settings.go:144`,
  `features/issues/issue-trackers-dialog.ts`, `internal/services/issues.go`). Voor de forges halen we
  de titel en de stand al op in de tooltip van `#123`, en in New agent from issue.
- **Opdracht:** per tracker een optionele API-koppeling.
  - **Jira Cloud:** `GET {basis}/rest/api/3/issue/{sleutel}?fields=summary,status`, met e-mail en
    API-token.
  - **Jira Data Center:** `/rest/api/2/issue/{sleutel}`, met een persoonlijk token.
  - **Linear:** een GraphQL-vraag naar `https://api.linear.app/graphql`, met een API-sleutel.
  - De sleutel staat in de kluis, per host.
  - Gebruik de koppeling op dezelfde plekken als bij forge-issues: de tooltip en New agent from
    issue.
- **Let op:**
  - Een eigen Jira staat vaak op een intern adres: dat mag alleen na `AllowPrivate` en een
    bevestiging van de gebruiker.
  - De tekst van een issue gaat door `internal/redact` voordat hij in een opdracht voor een agent
    komt.
- **Klaar als:** er zijn Go-tests met nagebootste antwoorden per tracker, Vitest voor de dialoog, en
  een handleidingpagina.

---

## Laag

### H13. git-flow (S, eerst vragen) — gedaan (27 nov. 2026)

- **Keuze van de gebruiker:** de app maakt en merget zelf branches volgens de `gitflow.*`-config en roept `git flow` niet aan.
- **Gedaan:** `internal/git/gitflow.go` leest en valideert de sleutels (`Runner.GitFlow`, `SetGitFlow`, `ValidateGitFlow`: geen
  optie, geen glob-teken, geen `..`, alleen letters, cijfers en `. _ - /`; een ongeldige waarde is `ErrInvalidGitFlowConfig`).
  `internal/services/gitflow.go` (`GitFlowService`: `Config`, `Init`, `Start`, `Finish`) gebruikt de bestaande acties
  (`BranchService.Create/Switch/Delete/CreateTag`, `OperationService.Merge`), dus snapshot en Ongedaan maken blijven gelden.
  Finish controleert vooraf: schone werkmap, geen lopende bewerking, doelbranches en tagnaam. Een conflict is een uitkomst
  (`GitFlowFinish.Conflict` met wat klaar is en wat nog moet), geen fout; Finish opnieuw aanroepen slaat klare stappen over en gaat
  verder. Frontend: `GitFlowStore`, `GitFlowActions`, `features/branches/gitflow-text.ts`, items in het menu van een branch en
  commando's in de palette; `confirm` heeft een optioneel vinkje gekregen. Handleiding: `git-flow.md`.
- **Niet gedaan:** support-branches (alleen het voorvoegsel wordt gelezen), bugfix heeft wel Finish maar geen eigen Start, pushen,
  en een Finish vanuit de palette terwijl je niet op de git-flow-branch staat (gebruik het menu van de branch).

### H14. Sneltoetsen zelf instellen (S) — gedaan (26 nov. 2026)

- **Waarom:** de meeste clients laten je sneltoetsen wijzigen.
- **Nu:** de standaardtoetsen en de keuzes van de gebruiker staan in `features/palette/shortcuts.ts`
  (service `Shortcuts`, per machine in `localStorage` onder `shortcuts`). `commands.ts` leest daaruit.
  De lijst staat bij Instellingen, General, Keyboard shortcuts (`features/settings/shortcut-settings.ts`).
  Een toets is altijd Ctrl/Cmd met of zonder Shift; bij een botsing moet de gebruiker "Use anyway"
  kiezen. Niet gedaan: toetsen zonder Ctrl, en toetsen voor commando's met een dynamische id
  (branches, recente repositories).
- **Opdracht:**
  - Een lijst onder Instellingen waarin je per commando een toets zet of wist.
  - Waarschuw bij een botsing.
  - Bewaar de keuzes in de instellingen, met **Reset to defaults**.
  - De pagina `shortcuts.md` van de handleiding moet de standaardtoetsen blijven noemen.

### H15. `.gitignore` en een licentie bij New repository (S) — gedaan (26 nov. 2026)

- **Gedaan:** `CloneService.InitWith` en `StarterTemplates` (`internal/services/clone_starter.go`, sjablonen in
  `internal/services/starter/`); twee keuzelijsten plus houder en jaar (alleen MIT) in de dialoog. Licenties zijn de
  officiële teksten; de `.gitignore`-sjablonen zijn eigen werk. Een bestaand bestand blijft staan. Handleiding: getting-started.


- **Waarom:** GitHub Desktop biedt bij een nieuwe repository een `.gitignore`-sjabloon en een
  licentie.
- **Nu:** `features/start/new-repository-dialog.ts` doet `git init` met een branchnaam.
- **Opdracht:** twee keuzelijsten in de dialoog. De sjablonen zitten in de app, zonder netwerk:
  - een handvol `.gitignore`-sjablonen (Go, Node, Python, PHP, .NET, Java, VisualStudio);
  - de licenties MIT, Apache-2.0, GPL-3.0, MPL-2.0 en "None".

  De gebruiker vult zelf jaar en naam in, met de identiteit uit git als voorstel. Vermeld bij de
  sjablonen waar ze vandaan komen en onder welke licentie ze staan.

### H16. Het PR-sjabloon van de repository gebruiken (S) — gedaan (26 nov. 2026)

- **Gedaan:** `ForgeService.PullRequestTemplate` leest het sjabloon uit git (basis-branch, anders de remote-branch);
  `withTemplate` zet de dossiertekst onder de eerste beschrijvingskop of eronder. Handleiding: agent-cockpit.


- **Waarom:** GitHub, GitLab en Forgejo vullen een nieuw pull request op de website met het sjabloon
  van de repository. In onze dialoog ontbreekt dat.
- **Nu:** `features/worktrees/worktree-actions.ts:431` vult titel en beschrijving uit het
  merge-dossier (`requestText`). `features/worktrees/pull-request-dialog.ts` toont ze.
- **Opdracht:** lees het sjabloon van de basis-branch. Zoek op de plekken die de forges kennen:
  - `.github/pull_request_template.md` (en de hoofdlettervorm), in de root en in `docs/`;
  - `.gitlab/merge_request_templates/Default.md`;
  - `.gitea/` en `.forgejo/` met `pull_request_template.md`.

  Zet de tekst uit het dossier onder een kop in het sjabloon, of eronder als het sjabloon geen
  plek heeft. Lees het bestand uit git (de basis-branch), niet uit de werkmap.

### H17. Meer AI-aanbieders (M, eerst vragen)

- **Waarom:** GitKraken laat je kiezen tussen Claude, OpenAI en Gemini.
- **Nu:** `internal/assistant` praat met Claude. Voor de kleine dingen is er een lokaal
  OpenAI-compatibel eindpunt (`local.go`), met een bevestiging voor een adres dat niet loopback is.
- **Eerst vragen:** past een andere betaalde aanbieder bij "geen kosten"? Zo ja, ga dan uit van het
  OpenAI-compatibele pad van `local.go`, met de Prompt-bouwer, de redactie en de
  bevestigingsinstelling van 72 ongewijzigd.

---

## Bewust anders (niet oppakken)

- **Avatars via Gravatar.** Wij tonen initialen. Gravatar zou een hash van elk e-mailadres naar een
  externe dienst sturen.
- **Virtuele branches in één werkmap** (GitButler). Wij kozen voor worktrees, één per agent; dat
  past bij de cockpit, de wachtrij en de snapshots.
- **macOS en Linux.** Alle concurrenten hebben het, maar het is *won't do* (ROADMAP 38).

## Wat we al hadden van hun nieuws in 2026

Zodat niemand het opnieuw bouwt:

| Bij hen | Bij ons |
|---|---|
| Worktrees en een agent starten vanuit een issue (GitKraken 12.1 en 12.4) | De cockpit (16) en New agent from issue (56) |
| "Fully Merged": een branch herkennen die via squash of rebase al binnen is (Tower 14) | patch-id (85) |
| Verouderde branches kiezen, en voor en achter in de werkbalk (Fork 2.62) | Clean up branches (47) en de Sync-balk |
| Historie van een stuk code, en een review door Claude (Fork 2.59) | `log -L` (32) en de review (6) |
| AI-commitberichten (Tower 16) | 4 |

## Bronnen (stand 26 nov. 2026)

- [GitKraken Desktop release notes](https://help.gitkraken.com/gitkraken-desktop/11x/),
  [V12.1.0](https://www.componentsource.com/product/gitkraken/releases/2962616),
  [V11.10.0](https://www.componentsource.com/product/gitkraken/releases/2951151),
  [V11.8.0](https://www.componentsource.com/product/gitkraken/releases/2943716)
- [Tower 11 for Windows](https://alternativeto.net/news/2026/2/tower-11-for-windows-brings-commit-templates-arm-native-support-and-other-improvements),
  [Tower 14 for Windows](https://alternativeto.net/news/2026/9/tower-14-for-windows-launches-with-enhanced-branch-management-and-smarter-merge-detection/),
  [Tower 15 beta for Windows](https://alternativeto.net/news/2026/10/tower-15-beta-brings-syntax-highlighting-across-diffs-and-the-blame-view-for-windows-users/),
  [Tower 16 for Mac](https://alternativeto.net/news/2026/5/tower-16-for-mac-launches-with-ai-commit-messages-redesigned-working-copy-view-and-more/),
  [Tower 10 met Graphite](https://alternativeto.net/news/2025/11/powerful-git-client-tower-10-for-windows-introduces-comprehensive-graphite-support)
- [GitButler 0.22](https://blog.gitbutler.com/gitbutler-0-22),
  [GitButler Agents tab](https://docs.gitbutler.com/features/agents-tab)
- [Fork release notes (Releasebot)](https://releasebot.io/updates/git-fork),
  [Fork release notes (fork.dev)](https://fork.dev/releasenotes)
