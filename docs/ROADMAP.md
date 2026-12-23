# Roadmap

Stand van 2 dec. 2026: wat er gebouwd is (op nummer, zoals de code ernaar verwijst), wat open staat
en wat bewust niet gebeurt. Hoe de app werkt, staat in [ONTWIKKELEN.md](ONTWIKKELEN.md).

## Nummers 1 tot en met 114

K = klaar; "K, rest" = klaar, met een punt onder Open; N = bewust niet. 1-39 komen uit de oude roadmap, 40-61 en 62-88 uit latere ideeënlijsten, 89-95 uit de brainstorm van 1 dec. 2026, 96-100 uit de ronde over vibe coding van 2 dec. 2026, 101-110 uit de wensenlijst van 7 dec. 2026, 111-114 uit het voorstel over geplande taken van 14 dec. 2026.

| # | Onderdeel | Status | # | Onderdeel | Status |
|---|---|---|---|---|---|
| 1 | Stash in de app | K | 49 | Patches uitwisselen en toepassen | K |
| 2 | Ongedaan maken voor elke actie | K | 50 | Conflictoplossingen onthouden (rerere) | K (eerste stap) |
| 3 | Acties op commits in Historie | K | 51 | Grote repositories: sparse, partial, onderhoud | K, rest |
| 4 | Commitbericht voorstellen (Claude) | K | 52 | Zoeken over alle repositories | K, rest |
| 5 | Claude in de merge-editor | K | 53 | Bladeren door de boom van een commit | K |
| 6 | Review van gestagede wijzigingen | K | 54 | CI-fout van de forge naar de agent | K, rest |
| 7 | Bestandshistorie en blame | K | 55 | Bestaande pull request volgen en reviewen | K, rest |
| 8 | Diff op woordniveau, witruimte, afbeeldingen | K | 56 | Issues koppelen | K, rest |
| 9 | Vanzelf ophalen | K | 57 | Commandolog | K |
| 10 | Command palette en sneltoetsen | K | 58 | Nederlandse interface | N |
| 11 | Meerdere repositories in tabs | K | 59 | gcmx op de commandoregel en links | K; links N (voorlopig) |
| 12 | CI (nu eigen runner) | K | 60 | Diagnosepakket en prestatiemeting | K |
| 13 | End-to-end-tests (Playwright) | K | 61 | Vragen aan de geschiedenis | K |
| 14 | Installer, auto-update, code signing | K, rest | 62 | Afwijzingen worden regels | K, rest |
| 15 | Credentials en identiteit | K | 63 | Promptbibliotheek | K, rest |
| 16 | Agent-cockpit | K | 64 | Agent-profielen per soort taak | K, rest |
| 17 | MCP uitbreiden | K | 65 | Inline review terug naar de agent | K |
| 18 | Blame met de vraag (intent-notes) | K | 66 | Range-diff tussen pogingen en rondes | K |
| 19 | Botsingen tussen agents voorkomen | K | 67 | Intentie tegenover diff | K |
| 20 | Lokale merge-wachtrij | K | 68 | Tegenspeler-reviewer | K (Go, JS/TS, PHP) |
| 21 | Agent-smells in de wachtrij | K | 69 | Mutatiecheck op nieuwe tests | K, rest |
| 22 | Wachtrij laat de agent herstellen | K, rest | 70 | Leesvolgorde voor grote diffs | K, rest |
| 23 | Best-of-N | K | 71 | Herkomst van elke commit | K, rest |
| 24 | Merge-dossier | K | 72 | Preview van wat naar Claude gaat | K, rest |
| 25 | Grenzen voor agents | K | 73 | Geheimen vóór de commit | K, rest |
| 26 | Forge: CI, pull requests, releases | K (GitHub, GitLab, Forgejo, Bitbucket Cloud); Azure N | 74 | Lokaal model voor kleine dingen | K, rest |
| 27 | Clone en init | K | 75 | Hotspots en risicokaart | K |
| 28 | Twee refs vergelijken | K | 76 | Welke tests raakt deze diff? | K (Run these niet voor Python) |
| 29 | Reflog als Lost & found | K | 77 | Bisect met een reproductie | K |
| 30 | Snapshots van ongecommit werk | K | 78 | Verhaal bij bestand of branch | K |
| 31 | Windows-dokter | K | 79 | Repository tour | K, rest |
| 32 | Geschiedenis van regels (log -L) | K | 80 | Achtergrond-agents die voorstellen | K |
| 33 | Zoeken in wijzigingen (-S/-G) | K | 81 | Semantische conflicten vooraf | K |
| 34 | Slimmere Blame | K | 82 | Gedeeld geheugen voor agents | K |
| 35 | Interactieve rebase | K | 83 | Overdracht tussen agents | K |
| 36 | Bisect met knoppen | K | 84 | Structurele diff | K, rest |
| 37 | Ondertekende commits en tags | K, rest | 85 | Is dit al binnen? (patch-id) | K |
| 38 | macOS en Linux | N | 86 | Backports | K, rest |
| 39 | Submodules en LFS | K | 87 | Graph met agent-lanes | K |
| 40 | Commit-splitser | K | 88 | Conflicten met intentie | K |
| 41 | Terugspoelen per prompt | K | 89 | Intent-keten per verzoek | grotendeels er al; rest open |
| 42 | Meldingen als een agent wacht | K | 90 | Semantische merge voor Go | voorstel |
| 43 | Taakrij voor agents | K; vanzelf starten: zie 112 | 91 | Speculatief testen (merge-trein) | K (v0.43.0), rest |
| 44 | Agent-ketens | K | 92 | Notities die tussen machines reizen | voorstel |
| 45 | Fixup en absorb | K | 93 | Ondertekende herkomst | voorstel |
| 46 | Merge-botsing voorspellen | K | 94 | Alles dicteerbaar | voorstel, eerst nalopen |
| 47 | Branches opruimen | K | 95 | Goedkeuren vanaf de telefoon | N (zie 109) |
| 48 | .gitignore, remotes, config, hooks | K, rest | 96 | Probeer deze branch | K, rest |
| | | | 97 | Worktree klaarzetten | K, rest |
| | | | 98 | Zo controleer je het zelf | K, rest |
| | | | 99 | Schermbewijs voor en na | K, rest |
| | | | 100 | Nieuwe dependencies apart tonen | K, rest |
| | | | 101 | Spec eerst, opsplitsen in golven | K, rest |
| | | | 102 | Visuele review met scenario's | K, rest |
| | | | 103 | Dekking van de diff | voorstel |
| | | | 104 | Pakketcontrole | K, rest |
| | | | 105 | Geschiedenis opschonen vóór de PR | K, rest |
| | | | 106 | Gesprekken en transcripten bewaren | voorstel |
| | | | 107 | Database en services per worktree | voorstel |
| | | | 108 | Agents op een eigen server | voorstel |
| | | | 109 | Goedkeuren vanaf de telefoon | N |
| | | | 110 | Voorvertoning in de graph en Redo | K, rest |
| | | | 111 | Scheduler in de backend, routines vanuit de tray | voorstel |
| | | | 112 | Tijdstip voor taken in de taakrij | voorstel |
| | | | 113 | Nachtvenster voor de merge-wachtrij | voorstel |
| | | | 114 | Geplande testronde op main | K |
| | | | 114a | Toolchain per project (testcommando per taal) | K |
| | | | 115 | Laatste groene stand | K |
| | | | 116 | Build strip per worktree | K |
| | | | 117 | Fouten uit de draaiende app | K |
| | | | 118 | Wijs aan in de preview | K |
| | | | 119 | Testvangnet aanleggen | K |
| | | | 120 | Ongedekte regels terug naar de agent | K |
| | | | 121 | Best-of-N over aanbieders | K |

Details waar code op leunt (nummers en regels behouden):

- 17: MCP heeft cherry_pick en revert, maar `reset` blijft weg; tools hebben geen padparameter (alleen de open repository).
- 18: intent-notes (`refs/notes/agents`) blijven lokaal; alleen Release… pusht ze, als de gebruiker dat kiest (standaard uit).
- 20/24: Land is een fast-forward naar precies de geteste merge-commit; een ander bericht betekent opnieuw testen. Uitzondering alleen met de keuzes van A4 (niet opnieuw testen na Land, standaard uit).
- 21: smells en het oordeel van Claude blokkeren niets.
- 22: automatisch sturen bevat alleen test en conflict, nooit smells of review; geen Enter als Claude Code de gebruiker iets vraagt.
- 25: grenzen staan in de instellingen van de app, niet in de repository; geen `!`, hoofdletters tellen niet.
- 26: forge-neutraal, geen voorkeursforge. 30: geen MCP-tool om een snapshot weg te gooien. 35: geen `--rebase-merges`.
- 34: een agent of de assistent geeft nooit zelf een pad aan `--ignore-revs-file`.
- 37: `tag.gpgsign` zet de app niet aan; een programma (gpg, diff-tool, editor) komt nooit uit de config van een repository.
- 71: herkomst staat in `refs/notes/agents-origin`, los van de intent-notes.

## Open

Nagekeken op 2 dec. 2026. "Code" = met grep of git bevestigd; "n.g." = niet gecontroleerd (alleen uit de documenten). De punten A1-A6, B1-B6, C1, C3, D1, D4, D5, E1, E2 en H1-H6, H8-H16 (behalve de resten hieronder) uit de takenlijsten van 26 en 27 nov. zijn gebouwd. Zulke codes (A-H) verwijzen naar die lijsten; ze staan in de git-geschiedenis van `docs/`. `origin` en `codeberg` zijn gelijk met `main`; `github/main` loopt 26 commits achter (code).

### Merge-wachtrij en tests
- **Proef "frontendfasen overslaan"** (`scripts/queue-test.sh`): beoordeeld op 6 dec. 2026 en gehouden. Van 163 runs in `~/.cache/git-client-mx/queue-test.log` sloegen er 52 de frontend over (allemaal groen; mediaan 16 s tegen 224 s voor een volledige run op de thuisserver, samen ruim 2,5 uur gewonnen). Van de 165 first-parent-commits van main in die week hadden er 16 een rode CI; één daarvan was de frontendjob (e95fa7ec, "heap out of memory" door 509 mocks per test; hersteld in fae437a5), en dat was geen gevolg van het overslaan. Open: de queue heeft 12 GB geheugen en de CI-runner minder, dus zulke geheugenfouten ziet de queue niet. (code)
- **Zware specs goedkoper maken** (`@defer`, grote lijsten in jsdom): de enige echte oplossing voor de traagheid; nu ruimere grenzen via `allowHeavySpec`. `maxWorkers: 2` (code) is op de laptop-VM afgestemd; op de thuisserver sinds 19 dec. 4 workers via `VITEST_MAX_WORKERS` (met akkoord).
- **Merge-trein (91), nooit geprobeerd:** een derde branch die moet wachten, twee runs terwijl de CI-runner bouwt, een keten van drie op diepte 3. Geheugenmarge met `QUEUE_SLOTS=2 QUEUE_MEMORY=12g` is ongeveer 0,8 GiB per run: groeit de suite, dan valt dit het eerst om. Ook niet nagemaakt: 60 s stilte op de verbinding. (n.g.)
- **WSL-geheugen:** `.wslconfig` staat nu op `memory=4GB` (code), terwijl de metingen van 28 nov. van 6 GB uitgaan. Meten niet tegelijk met een queue-run.
- Rondetips van de wachtrij (66) en de testrondetelling van best-of-N (23) overleven een herstart niet: de wachtrij staat in het geheugen. (n.g.)

### Forges
- **Nog niet bewezen op een echte forge:** H1 (mergen, reageren, goedkeuren; `TestLiveForgeRequestActions` schrijft alleen met `GCMX_LIVE_FORGE_WRITE=1`/`_REVIEW=1`, mergen met de hand), H6 (basis omzetten), H9 (publiceren, benodigde tokenrechten), H10 (reviewers, limieten), H12 (Jira/Linear-antwoordvormen). (n.g.)
- **D6: 54, 55, 56 tegen GitHub en GitLab en een privé-repository met token.** `forge_live_test.go` test nog alleen de lijsten, anoniem (code). Vraagt een door de gebruiker aangewezen repository; token uit een omgevingsvariabele.
- **Bitbucket Cloud:** niets met een echte pipeline bevestigd (velden van run, stappen, log; Bitbucket maakte er geen); squash/rebase, merge met 202, reviewers behouden, repository aanmaken, meer dan één workspace of pagina; Merge-knoppen, Clone en Publish to… in de app. (n.g.)
- **H10 deel 3:** een groep in een eigen venster; door de gebruiker gewild, niet gebouwd (code). Ook: lijsten hebben limiet 15, teams als reviewer tellen niet.
- **H6:** stapel voor een keten van eigen branches (eerst vragen; ontwerp: ouder kiezen bij Create pull request…, bewaren als `AgentParents`, code: alleen die bron). Omzetten van de basis gaat niet vanzelf; na squash/rebase van de ouder is Rebase onto en pushen handwerk.
- **H1:** GitLab-regelreactie bij een hernoemd bestand zet `old_path` gelijk aan `new_path` (code); meerregelige reactie op GitLab/Forgejo wordt één regel.
- **Bitbucket Data Center:** later, niet gepland voor nu.

### Release en distributie
- 14: code signing met een certificaat van Certum op een smartcard (9 dec. 2026). Bouwen en ondertekenen op de laptop (`build/release/windows.sh`), de CI controleert en publiceert. v0.55.0 (9 dec. 2026, run 359) was de eerste ondertekende release; `osslsigncode verify` en `signedby` slaagden op de runner. MSIX: wacht op de gebruiker.
- H11: de arm64-installer is nooit op een ARM-apparaat geïnstalleerd. (De workflow bouwt hem, code.)

### Kleine functionele resten
- **48:** config bewerken (alleen lezen gebouwd, code); alleen een vaste lijst veilige sleutels, nooit sleutels die een programma starten.
- **51:** graph op schaal: eerst meten (benchmarks bestaan nu in `internal/git/bench_test.go`).
- **52:** `log -S` over alle repositories (code: niet in `file_search.go`).
- **C2:** `FileDiffSelection<F>` in `core/state/`: vergeleken, advies is een kleine gedeelde klasse; wacht op een ja (code: bestaat niet).
- **H3:** "Open in diff tool" ontbreekt in het review-dossier (code); commandoregels van WinMerge en Beyond Compare niet met de echte programma's geprobeerd.
- **Handleiding zonder screenshots** (code): `diff-and-merge-tool.md`, `jira-and-linear.md`, `what-claude-sees.md`. Ook H8 en de instellingen van 74.
- **Dossiers** (n.g.): een voorgestelde groep in één klik committen; groeperen op diff-inhoud (B2); Hand back voor een conflict buiten de worktree van de tab (B3); plan via hooks en een agent buiten de app stoppen (B4); zoeken in alle bestanden van een snapshot, tests via co-change, bestand terug uit een andere worktree (B5); forge-reviewopmerkingen en regels buiten de hunks in de diff (B1).
- **H4/H5/H8/H12/H13** (n.g.): niet automatisch scrollen bij slepen; tags niet verbergen, geen menu op de Branches-pagina; eerder gekozen mede-auteurs per machine; Jira Cloud-beschrijving (ADF) niet gelezen; git-flow zonder support-branches, bugfix-Start en push.
- **22:** een agent buiten de app krijgt niets vanzelf (alleen `get_queue_feedback`).
- **32/34** (n.g.): History of these lines bij een gestagede hernoeming niet geprobeerd; regelnummer in de ouder bij Blame before is bij benadering.
- **37:** GPG-sleutel maken of intrekken (code: niet); lage waarde.

### Restpunten 62-88
- 62: regels vanzelf voorstellen na een merge (eerst vragen). Smells, Send-to-agent-opmerkingen en het lezen van `.claude/rules` zijn af (code).
- 63: Claude een opdracht laten aanscherpen (code: niet). 64: Claude stelt een label voor (eerst vragen).
- 69: andere talen dan Go gebouwd met 119 (tekstmutaties en het testcommando van de wachtrij). 70: doorklikken vanuit het merge-dossier-dialoog (geen diffpaneel).
- 71: markering voor een mens die een agentregel aanpaste; andere agents dan Claude Code (code: niet).
- 72: preview van het gesprek toont niet wat uit eerdere rondes meeging; "eerst bevestigen" niet te wijzigen in het venster van een achtergrondroute. (n.g.)
- 73: eerst vragen: scan in de pre-commit-controle (bv. `scan-staged` plus zelf te installeren hook) en een wizard die de geschiedenis herschrijft. Er is wel een scan vóór push (code: `sync_outgoing.go`).
- 74: titel en label alleen via de dialoog, niet in het palet (code); streaming toont ruwe tekst.
- 79: geen voorstel voor CLAUDE.md; samenvatting niet in het voorstel. (n.g.)
- 84: samenvatting per commit, andere talen, hernoemd én licht gewijzigd. (n.g.)
- 86: backport via de merge-wachtrij (code: alleen de testronde gebruikt de wachtrij).

### Voorstellen (89-95)
- 89: tijdas per herstelronde in het review-dossier (S, waarde laag; pas als iemand het mist).
- 90: semantische merge voor Go: bij een hernoeming de aanroepen meehernoemen als diff, alleen ondubbelzinnig en bewezen met een bouwcontrole.
- 92: notities tussen machines (alleen als instelling, standaard uit). 93: ondertekende attestatie van herkomst.
- 94: nalopen wat al te dicteren is. 95: nalopen wat servermodus kan; goedkeurscherm voor de telefoon is nieuw. Uitgewerkt als 109.

### Vibe coding (96-100)
Wie agents laat bouwen, leest niet elke regel: eerst zien of het werkt. Volgorde: 97 en 96 samen, dan 98, dan 100 en 99.

- 96 (gebouwd, in een terminal in de app): knop in het dossier van de merge, best-of-N alle pogingen in een klik; in de draaiende app geprobeerd (3 dec. 2026).
- 97 (gebouwd): het setupcommando draait niet vanzelf bij een nieuwe worktree, alleen via Set up worktree.
- 98 (gebouwd, in het worktree-dossier): de oordelen overleven een herstart niet; niet in het merge-dossier-dialoog; geen screenshot bij een afgekeurde stap.
- 99 (gebouwd, in het worktree-dossier): webpagina's en vensters via de DevTools-poort (Wails v3 en Electron geprobeerd, Wails v2 niet; splash screens worden overgeslagen; wachttijd instelbaar tot 120 s, melding als de branch achterloopt), één pagina of venster per keer, zonder aanmelding of klikken; niet in het merge-dossier; foto's alleen in het geheugen; geen knop om te stoppen; niet in de draaiende app geprobeerd. Vervolg: 102.
- 100 (gebouwd, als smell in de wachtrij): alleen zichtbaar na een proef-merge; geen eigen akkoordvinkje (smells blokkeren niet, zie 21); alleen npm, composer, go.mod en requirements*.txt, niet Cargo, pyproject of NuGet; geen lockfiles (indirecte pakketten). Vervolg: 104.

### Wensenlijst (101-110)
Uit de ronde van 7 dec. 2026 over wat gebruikers het hoogst op hun lijst hebben (AI, vibe coding, git). Bij het opstellen met grep nagekeken dat geen ervan al bestond; ronde 1 is dezelfde dag gebouwd. Grootte: S, M of L. Bewust niet in deze reeks: macOS en Linux (38) en andere agents dan Claude Code (zie Doen we niet).

Volgorde (besluit 7 dec. 2026). Ronde 1: 105 (voorstel van Claude in de splitsdialoog, `SplitCommits`, niet de rebase-editor; het nee bij 40 blijft gelden voor ongecommit werk), 110 alleen Redo, 102 alleen de pixeldiff, 104 alleen offline (lockfiles, Cargo, pyproject, NuGet, lijkende namen). Ronde 2: 103 (eerst Go en Vitest), 106, 101 alleen de spec. Later: de rest van 101, 102, 104 en 110, 107 (eerst `{project}` en de compose-naam) en 109 (eerst een beveiligingsontwerp; waarschijnlijk een endpoint in de desktop-app en niet de servermodus). 108 nu niet: eerst meten of het geheugen op de laptop echt knelt. Open: welke database bij 107.

- 101 (spec gebouwd, "Spec first…" bij Start an agent): de criteria worden controlestappen (samen met die van de agent hooguit 8) en de spec de intentie; niet in de dialoog New agent; met Cancel is de spec weg; in de draaiende app geprobeerd met een echte aanroep: schrijven, opmerking per regel, herzien en overnemen (7 dec. 2026); het starten van de agent en de controlestappen daarna niet. Afgekapte regelnummers, een smal opmerkingenveld en een verdwijnend opdrachtveld zijn daarna hersteld; ook die herstellingen zijn in de app gezien. Golven gebouwd (7 dec. 2026): **Split into tasks…** bij een spec in het vak; Claude stelt taken met verwachte bestanden voor (mee gaan de spec en de namen van de gevolgde bestanden, geen inhoud), de app deelt ze in golven in (voorspelling als bij 19 en 46) en waarschuwt bij paden die een agent-worktree al verandert. Starten blijft handwerk (43); de app schrijft niet naar CLAUDE.md (62). Niet in de draaiende app en nooit met een echte aanroep geprobeerd, dus hoe goed de voorspelde bestanden zijn is onbekend. Het voorstel is niet aan te passen, verdwijnt bij het sluiten van de app en houdt niet bij welke golf gemerged is; een agent voor zo'n taak krijgt de spec niet als intentie en niet als controlestappen. Golven in de draaiende app geprobeerd met een echte aanroep (7 dec. 2026): twee taken in één golf, Use as task, wisselen van weergave en weggooien; niet met overlappende taken (meer golven) of een agent starten. De kaarten boven het voorstel krompen daarbij; hersteld, nog niet in de app gezien.
- 102 (pixeldiff gebouwd, in "Before and after"): exact en zonder tolerantie, dus een klok of animatie telt mee; niet in het dossier zelf; in de draaiende app geprobeerd met een webpagina (7 dec. 2026). Rest (M): per project een lijst routes en stappen (inloggen, klikken, invullen) en een gebied op de foto aanwijzen met een opmerking die naar de agent gaat zoals bij 65. Inloggen alleen met testgegevens uit het project, nooit uit de kluis van de app. Rest gebouwd (ronde 4, 7 dec. 2026): "Routes and steps…" en een opmerking bij een gebied op de foto. Inlogwaarden staan onversleuteld in de instellingen; stappen alleen op lokale adressen, niet in frames, shadow DOM of een select; geen stopknop; in de draaiende app geprobeerd met één route en een klikstap, en een opmerking bij een gebied die als taak op het klembord kwam (7 dec. 2026); niet met Fill in, Wait for, Go to, meer routes, een desktopvenster of een draaiende agent.
- 103 (gebouwd voor Go en Vitest, in het merge-dossier): de gebruiker geeft in de app de rapportpaden op; blokkeert niets (21); niet in `get_merge_dossier`. Rest: PHPUnit clover. Voor deze repository zelf: de testcommando's moeten rapporten schrijven en `scripts/queue-remote.sh` moet ze van de thuisserver terughalen. In de draaiende app geprobeerd met Go (7 dec. 2026): de drie onaangeroerde regels klopten; Vitest, "Ask the agent for tests" en Retry niet.
- 104 (offline deel gebouwd): meer manifesten, lockfiles en gelijkende namen. Niet `yarn.lock` en `pnpm-lock.yaml`; valse meldingen niet gemeten op grote lockfiles. Rest: bestaat het pakket, hoe oud, hoeveel downloads, install-scripts, kwetsbaarheden via een offline OSV-database. Naar het register gaan alleen pakketnamen, en pas na akkoord van de gebruiker. Blokkeert niets (21). In de draaiende app geprobeerd (7 dec. 2026); onder de pakketsmells staat daar de uitleg over overgeslagen tests, die er niet bij past. Online opzoeken gebouwd (ronde 3, 7 dec. 2026): knop op de queuekaart, versturen pas na akkoord op de getoonde namen en hosts; de lijst met namen en hosts in de app gezien (7 dec. 2026); nog nooit tegen een echt register geprobeerd. Niet in het merge-dossier; OSV niet. Privéregisters uit pnpm-workspace, bunfig of machinebrede config worden niet herkend. OSV gebouwd (7 dec. 2026): **Known vulnerabilities…** op de queuekaart vergelijkt toegevoegde en gewijzigde versies lokaal met de openbare export per ecosysteem (`internal/osv`), alleen na een klik gedownload. Zonder vaste versie staat een pakket onder "Could not be determined". De import is met de echte exports geprobeerd (lokaal geserveerd); niet gemeten: het geheugen op Windows tijdens een npm-import naast de rest van de app. Niet in het merge-dossier en niet voor MCP of de agent; geen Go-stdlib; dezelfde kwetsbaarheid kan onder twee ID's staan (GHSA en PYSEC/RUSTSEC); sluiten van de dialoog breekt een lopende download niet af. OSV-controle in de draaiende app geprobeerd (7 dec. 2026): npm gedownload, uitslag en wissen; de vijf meldingen voor lodash 4.17.15 waren gelijk aan die van osv.dev. Andere ecosystemen, lockfiles en Refresh niet.
- 105 (gebouwd, in de splitsdialoog): alleen niet-gepushte commits; berichten van één regel; in de draaiende app geprobeerd met een echte aanroep (7 dec. 2026). Het valse alarm op de `eslint-disable` en `@ts-ignore` uit gegenereerde `frontend/bindings` is weg (10 dec. 2026).
- 106 (gebouwd): gesprekken met de assistent worden standaard bewaard (naast `settings.json`, niet versleuteld); transcripten van Claude Code alleen met de instelling aan (standaard uit). Niet tegen echte transcripten geprobeerd; commits via de MCP-tool `commit` worden niet gekoppeld; niet na amend of rebase. Gesprekken in de draaiende app geprobeerd: bewaren, zoeken, openen en wissen (7 dec. 2026); het koppelen van een transcript aan een commit niet.
- 107 Database en services per worktree (M): vervolg op 97. Variabelen `{db}` en `{project}`, een eigen compose-projectnaam per worktree, de database klonen of vullen bij Set up worktree, opruimen bij verwijderen. Eerst kiezen welke databases (MySQL, Postgres, SQLite). Deel 1 gebouwd (ronde 3): {project} en COMPOSE_PROJECT_NAME per worktree, een eigen naam gaat voor; niet voor het testcommando van de queue en niet in WSL; in de app gezien met Set up worktree, en de voorrang van de variabele met Docker Compose 5.6 nagegaan (7 dec. 2026); niet met draaiende containers geprobeerd. Databasedeel geparkeerd (7 dec. 2026): geen behoefte nu, misschien later; niet voorstellen als volgende stap.
- 108 Agents op een eigen server (L): worktrees en Claude Code via SSH op een andere machine (bv. de thuisserver); cockpit, terminals en dossiers blijven in de app. Reden: het geheugen van de laptop (WSL 4 GB). Geen cloud of account, en het blijft Claude Code (geen tweede runtime). Uit te zoeken: pseudoconsole over SSH, notities, snapshots en wachtrij aan de juiste kant.
- 109 Goedkeuren vanaf de telefoon (M): werkt 95 uit. Servermodus als installeerbare webapp met meldingen, voor wat de app zelf vraagt: MCP-acties, een vraag van een agent, Land na een groene wachtrij. Remote Control van Claude Code dekt alleen diens eigen sessie. Eerst de beveiliging: servermodus luistert nu alleen op 127.0.0.1; geen meldingsdienst van derden zonder akkoord. Beveiligingsontwerp (7 dec. 2026, niets gebouwd): `docs/ontwerp-goedkeuren-telefoon.md`; de servermodus gaat daarin niet open (geen aanmelding), in plaats daarvan een eigen kleine listener. **Besluit (7 dec. 2026): niet doen.** De app is er ook voor anderen, zonder thuisserver en met onbekende telefoons: zij zouden zelf een tunnel moeten inrichten, zonder meldingen heeft het weinig nut, en het is een deur naar hun computer die onderhouden moet worden. Remote Control van Claude Code dekt de wachtende agent. Het ontwerp blijft bewaard voor als gebruikers erom vragen.
- 110 (Redo gebouwd, in het Undo-menu en het palet): alleen acties die HEAD verplaatsen; geen sneltoets; in de draaiende app geprobeerd na een harde reset en een splitsing (7 dec. 2026). Undo overschrijft sinds 7 dec. 2026 geen niet-gevolgd of genegeerd bestand meer (`file_in_way`, dezelfde controle als Redo). Rest (M): vóór rebase, merge, reset of cherry-pick grijze schaduwcommits in de graph, en een tijdlijn van de acties. De graph is virtueel gescrold (zie 87 onder Doen we niet); de schaduwcommits moeten daarin passen. Rest gebouwd (ronde 4): schaduwcommits in History bij reset, merge, rebase en cherry-pick, en een tijdlijn van de acties. Niet bij revert, pull, interactieve rebase of vanuit Branches, Compare of dossiers. In de draaiende app gezien: de voorvertoning bij reset en cherry-pick en de tijdlijn (7 dec. 2026); niet bij merge of rebase, niet Undo of Redo vanuit de tijdlijn, en niet in een klein venster.

### Geplande taken (111-114)

Voorstel van 14 dec. 2026: één scheduler in de Go-backend laat routines, taken uit de taakrij en queue-tests op een vast moment draaien, ook terwijl het venster in de tray verborgen is. Landen blijft altijd handmatig: geplande agents leveren branches op die de gebruiker mergt, en de queue test alleen. Voorstelpagina: "Voorstel: geplande taken, ook vanuit de tray".

**Besluit (14 dec. 2026):** het "niet" bij 43 (taken vanzelf starten) vervalt. Het stond bij de eerste stap van de taakrij als afbakening ("geen vanzelf starten en geen afhankelijkheden", 21 nov.) en kreeg bij het samenvoegen van de docs (2 dec.) de plek onder Doen we niet, zonder reden. Het bezwaar dat in de code staat (tien taken tegelijk houden machine en abonnement niet vol) wordt opgelost met de limiet van 111. Routines (80) starten al vanzelf terwijl de app open staat.

Gekozen: geplande taken mogen altijd draaien; taken krijgen zowel een vast tijdstip als een nachtvenster; `MaxScheduledAgents` is standaard 2; een melding is gewenst, als ochtendsamenvatting op een vaste tijd (08:00) met inhalen bij het eerste gebruik als de app dan niet draaide.

Volgorde: 111 eerst; daarna 112 en 113 parallel (weinig overlap in bestanden); dan 114. Meldingen en het overzicht "Scheduled" bouwt elk item voor zijn eigen bron.

- 111 Scheduler in de backend, routines vanuit de tray (M): een `ScheduleService` in de app-process die elke minuut tikt, voor alle recente repositories. Bronnen (routines, taakrij, queue-venster) zeggen wat er mag draaien; de gedeelde limiet `MaxScheduledAgents` (standaard 2), de tray-pauze (`PauseUntil`), inhalen van een gemiste beurt (één keer, na een wachttijd van ongeveer 2 minuten), backoff na een mislukte start en drie mislukkingen achter elkaar pauzeren de bron, een dagplafond voor starts en een geschiedenis van runs. Routines: `Due`, `whyNot` en `Run` blijven; na `Run` start de backend zelf Claude Code (`startTaskInApp`) en de Angular-`RoutinePlanner` wordt een luisteraar die een toast toont. Melding: nieuwe soort `AttentionScheduled` in `AgentAttention`, de ochtendsamenvatting, directe meldingen bij uitzonderingen, een regel "Volgende geplande run" in het tray-menu en het overzicht "Scheduled" in Worktrees. Eerst nagaan (code): of `startTaskInApp` zonder open venster werkt (standaardgrootte voor de PTY), of de volgorde worktree, terminal, status robuust is zonder frontend, en of een terminal zonder luisterend venster niet vastloopt op een volle buffer. Bestanden: `internal/services/routines.go`, nieuw `internal/services/schedule*.go`, `agent_attention.go`, `main.go`, `tray_actions.go`, `internal/desktop/tray_menu.go`, frontend `routine-planner.ts`. Tests: een fake klok en een fake `TerminalService`, in de stijl van `routines_test.go`. De publiceerroutine staat in de scheduler standaard uit, ook met een ritme zonder bevestiging. **Deel 1 gebouwd (14 dec. 2026):** `ScheduleService` (`schedule.go`) met een tik per minuut over de recente repositories, `MaxScheduledAgents` 2 (vast, nog geen instelling), de tray-pauze, 2 minuten wachttijd na het opstarten, backoff 10 min tot 2 uur, pauze na drie mislukkingen met melding (`AttentionScheduled`), dagplafond 12 en een geschiedenis van 100 uitkomsten; bron `RoutineSchedule` start de routine zelf met `StartTaskInApp`, zonder publiceerroutine; `RoutinePlanner` toont alleen nog een toast bij het event `schedule:started`. Regel "Next scheduled run" in het tray-menu gebouwd (15 dec. 2026; elke bron zegt via `ScheduleForecaster` wanneer hij weer start). Ochtendsamenvatting gebouwd (15 dec. 2026; 08:00 of bij het eerste gebruik daarna, uit de geschiedenis, die sinds 15 dec. een herstart overleeft). Overzicht "Scheduled" gebouwd (15 dec. 2026): bord in Worktrees met de stand (agents die lopen, pauze), het eerstvolgende moment en de uitkomsten van deze repository sinds de app startte. Limiet en nachtvenster instelbaar (15 dec. 2026): Instellingen > Scheduled runs (agents tegelijk 1-8, starts per dag 1-50, venster in hele uren, ook overdag of over middernacht, en taken per nacht 1-10); de scheduler en zijn bronnen lezen ze bij elke tik. De geschiedenis en de stand van de ochtendsamenvatting blijven bewaard over een herstart (`ScheduleLog` in de instellingen, 100 uitkomsten); gemiste beurten haalden de bronnen al in, omdat hun eigen gegevens (laatste run, `StartAt`, laatste testronde) bewaard zijn. De publiceerroutine start alleen vanzelf als de gebruiker dat aanzet in Instellingen > Scheduled runs ("Let the publish routine run by itself", standaard uit, met bevestiging; 15 dec. 2026). Een bron die na drie mislukkingen gepauzeerd was, probeert het na een herstart opnieuw. Niet in de draaiende app geprobeerd, en een gepauzeerde bron blijft alleen tot de volgende herstart gepauzeerd (zo kan een herstart een vastgelopen start opnieuw proberen).
- 112 Tijdstip voor taken in de taakrij (S-M): vervolg op 43. `QueuedTask` krijgt `StartAt`: leeg (handmatig, zoals nu), `at:YYYY-MM-DDTHH:MM` (eenmalig) of `window` (de eerstvolgende vrije plek in het nachtvenster, standaard 23:00-06:00, met een instelbaar aantal starts per nacht). De scheduler (111) roept `TaskQueueService.Start` aan voor de eerstvolgende taak met `StartAt` in het verleden; een taak met `Attempts` 3 telt voor drie agents in de limiet. Mislukt het maken van de worktrees (bijvoorbeeld een bestaande naam), dan blijft de taak staan met een foutmelding. Zonder `StartAt` start een taak nooit vanzelf. UI: keuze "Wanneer: nu / op een tijdstip / in het nachtvenster" in de taakdialoog en een klokje met tijd in de rij. Hangt af van 111. Bestanden: `internal/services/task_queue.go`, `internal/settings/settings.go` (`QueuedTask`), frontend taakdialoog en rij. **Gebouwd (14 dec. 2026):** `StartAt` en `Error` op `QueuedTask`, bron `TaskSchedule` (`task_schedule.go`), keuze "When" in de taakdialoog en een regel met tijd of fout in de rij. Het venster telt starts per nacht alleen in het geheugen (2 per nacht, vast; geen instelling), en een mislukte taak start pas weer na aanpassen. Niet in de draaiende app geprobeerd.
- 113 Nachtvenster voor de merge-wachtrij (S): een instelling per repository "Tests alleen in het nachtvenster". Een item dat buiten het venster binnenkomt blijft `waiting` met de aanduiding "wacht tot 23:00"; `QueueWaiting` wordt alleen later verlaten, `MaxSpeculativeDepth` en de proefmappen blijven ongewijzigd. Een knop "Nu testen" overschrijft het venster per item. Hangt af van 111 (klok en limiet). Bestanden: `internal/services/merge_queue.go`, instellingen, de queuekaart in de frontend. Landen blijft handmatig. **Gebouwd (14 dec. 2026):** instelling "Test only at night" in het Checks-menu (`merge_queue_night.go`, standaard uit), `waitsUntil` op het item en "Test now" per item; de scheduler maakt de wachtrij om 23:00 wakker via `ScheduleOptions.Each`. Het venster is vast 23:00-06:00. Wat al test of klaarstaat blijft zoals het is; de limiet van 111 geldt niet voor de wachtrij (die start geen agents). Niet in de draaiende app geprobeerd.
- 114 Geplande testronde op main (M): optioneel wekelijks of nachtelijks het testcommando op `main` zonder merge, met het resultaat in de geschiedenis (hergebruikt `testCommit`). Koppeling met de ingebouwde routine "Fix newly failing tests" (80): een rode nachtronde start die routine, binnen zijn gewone grenzen (niet gepauzeerd, geen open branch, maximum aan open routine-branches). Hangt af van 111 en 113. Risico: lokaal testen op de laptop knelt door de 4 GB van WSL; een nachtronde via `scripts/queue-remote.sh` op de thuisserver is een vervolgstap. **Gebouwd (14 dec. 2026):** keuze "Test main on a schedule" (uit, nachtelijks, wekelijks) in het Checks-menu; bron `TestRoundSchedule` (`test_round.go`) draait `testCommit` op de HEAD van main in het nachtvenster, de uitslag komt in de geschiedenis van de scheduler en als toast, een rode ronde geeft een melding en laat de scheduler de routine "Fix newly failing tests" voorstellen als die mag starten. De ronde loopt op de achtergrond en telt niet mee voor de agent-limiet; de herstelroutine wel. Niet in de draaiende app geprobeerd. **Thuisserver (15 dec. 2026):** de ronde gebruikt het testcommando van de merge-wachtrij, dus met `bash scripts/queue-remote.sh` als commando draait hij op de thuisserver. Zegt dat script "GEEN TESTS GEDRAAID" met exitcode 75 (server uit en `QUEUE_LOCAL_FALLBACK=0`), dan is de uitslag `not-run`: geen rode ronde, geen melding over rood en geen herstelroutine; een wekelijkse ronde probeert het de volgende nacht opnieuw. De server gaat om 21.00 uur uit, dus kies een venster waarin hij aan staat (Instellingen > Scheduled runs).

Buiten dit voorstel: een Windows Task Scheduler-taak (de app moet draaien; met autostart staat hij na het inloggen in de tray, maar niet bij uitloggen of uitschakelen) en dagen kiezen (`weekdays@HH:MM`), dat naast `daily@HH:MM` past zonder omwerking.

### Vibe coding, ronde 2 (114a, 115-121)

Voorstel van 21 dec. 2026: wie vibe codet leest niet elke regel, dus de app laat na elke prompt zien of het nog werkt en kan terug naar de laatste stand die werkte. Voor elke taal, niet alleen web: wat een taal niet kan, valt terug op het volledige testcommando. Schermontwerpen voor 115-119 staan in een artifact van de gebruiker. Volgorde: 114a, dan 115 en 116 samen, dan 117, 119, 118, 120, 121.

- 114a Toolchain per project (gebouwd): `internal/toolchain` herkent PHP, Node, Go, .NET (sln, slnx, csproj, fsproj, vbproj), Maven, Gradle, Python (alleen pytest; uv, Poetry) en Rust in de hoofdmap, met het testcommando (wrappers `mvnw`/`gradlew`, cmd.exe-schrijfwijze op Windows). `SuggestTestCommand` gebruikt het. Bij meer dan één .NET-solution geen voorstel. Stap 2: testbestanden van C#/F#/VB, de JVM-talen en Rust (`tests/`) worden herkend en "Run these" (76) draait ze met `dotnet test --filter`, `mvn -Dtest`, `gradle :sub:test --tests`, pytest en `cargo test --test`, via `Project.RunTests`; de Gradle-subproject-naam is de map boven `src/test`. Rest gebouwd (22 dec.): Go, JavaScript en PHP van 76 staan ook in het pakket (`toolchain.Tree`, `RunTests`); de dekking per taal kwam met 119; de snelle ronde van de wachtrij draait elke taal (`RunFresh`: JavaScript en PHP installeren eerst, keuze van de gebruiker) en laat weg wat ook buiten de branch om kan falen (Gradle zonder zekere klasse, Android, pytest zonder tests, een te lang commando); het buildcommando komt uit `toolchain.BuildCommand`, nu ook .NET, Maven en Gradle. Stap 3: `toolchain.Faults` herkent stacktraces van .NET, de JVM, Node, Go (panic), Python (Traceback) en Rust (panicked, oude en nieuwe vorm) in uitvoer, met de binnenste plek eerst en dezelfde fout opgeteld; 117 gebruikt het. Niet in submappen (frontend/).
- 115 Laatste groene stand (M, gebouwd): `RoundService` (`agent_rounds.go`) start na elke beurt (Stop-hook, `onPrompt` idle) een ronde: snapshot `round` van de stand, dan de geraakte tests van 76 (de snapshot als head, dus ook ongecommit werk) of het testcommando van de wachtrij, met de runner van de wachtrij; wacht zolang de wachtrij test, stopt bij een nieuwe opdracht. Per repository aan te zetten (`RoundTests`, standaard uit), "Test now" altijd. Rondes in `<.git>/git-client-mx/rounds/`, 30 per worktree. `SnapshotService.BackToGreen` = Rewind naar de snapshot van de ronde, met eerst reset mixed als de agent sindsdien committe, alleen over ongepushte commits (`green_published`). "Send failures to agent" via `deliver`. De tijdlijn van 41 toont per opdracht de uitslag. Event `agent-round:changed`.
- 116 Build strip (M, gebouwd): `app-build-strip` in het worktree-dossier: rondes als kaartjes (prompt, tijd, commits, uitslag), de gekozen ronde met commits, commando, uitvoer en schermfoto (99, alleen als het startcommando van de worktree draait), en bovenaan de melding "Round N broke the tests" met de laatste groene ronde. Per ronde de falende tests (22 dec.; `toolchain.FailedTests` leest de namen uit de uitvoer van elke bekende runner) tegenover de vorige ronde met een uitslag: nieuw, al rood, en na een groene ronde met hetzelfde commando "no longer failing"; de app bewijst niet dat een test eerder slaagde (keuze van de gebruiker). "Show diff" opent Compare met `Point` en `Snapshot` van de ronde, "Before and after" zet de schermfoto's naast elkaar. Sinds 23 dec. is het geen aparte strip meer: `app-agent-timeline` zet Now (ook het ongecommitte werk, met de diff eronder), de rondes, de opdrachten zonder ronde (41) en "You asked" in één tijdlijn. Een testopdracht die niet kon starten is `RoundNotStarted`, niet rood; rondes draaien bewust niet vanzelf in WSL, want ze delen `node_modules` met de agent. Sinds 23 dec. heeft een repository een eigen testcommando voor rondes (`settings.RoundCommand`, dialoog via "Test command…" in de tijdlijn en bij een ronde die niet startte): het gaat voor de geraakte tests en het commando van de wachtrij, draait standaard op deze computer en alleen op uitdrukkelijke keuze in WSL (`MergeQueue.runIn` in de worktree zelf); de wachtrij merkt er niets van.
- 117 Fouten uit de draaiende app (S-M): stacktraces uit de uitvoer van het startcommando (elke taal, 114a stap 3); voor web, Wails v3 en Electron ook console en netwerk via de DevTools-poort. Met één klik als prompt naar de agent, zoals 54; niets vanzelf. Stap 1 gebouwd: `WorktreeService.AppErrors` leest de uitvoer van het startcommando (sinds Clear list) met `toolchain.Faults` en losse foutregels (`errorLine`: ERROR, fail:, Internal server error, …), paden relatief, geheimen eruit; `SendAppErrors` via `deliver`; paneel `app-running-errors` in het worktree-dossier, ververst bij nieuwe uitvoer. Stap 2 gebouwd: `devtools.Watch` (Runtime, Log en Network aan, geen code in de pagina; console.error, exceptions, browserfouten, mislukte verzoeken en status 400+), vanzelf bij een desktopvenster (`Window` met `{port}`) zodra Try start, en voor een web-app op verzoek (`WatchAppPage`: onzichtbare browser met leeg profiel op het lokale adres van Try, `desktop.WatchPage`); fouten per terminal, lokale server en query weg uit adressen; event `app-error:changed`. Niet gebouwd: meekijken met de browser van de gebruiker zelf (kan niet zonder zijn DevTools-poort).
- 118 Wijs aan in de preview (M): element aanklikken, de agent krijgt selector, tekst, uitsnede en waarschijnlijke bronbestanden. Alleen web, Wails v3 en Electron; native vensters (WPF, WinForms, Swing) niet. Gebouwd: `devtools.Pick` zet de aanwijsmodus van DevTools zelf aan (`Overlay.setInspectMode`, het element licht op, een klik kiest) en leest met één vaste functie de selector, tekst, label, componenten (elementen met een streepje) en plek, plus een uitsnede (`Page.captureScreenshot` met clip); `WorktreeService.PointAt` doet dat in het venster op `{port}` van Try, of voor een web-app in een zichtbare browser met leeg profiel (`desktop.OpenPage`) die openblijft tot Try stopt; bronbestanden met `git grep` op componentnamen, id, tekst, label en klassen, zonder tests en docs, gewogen; uitsnede in de .git-map; kaart `app-point-at` in het dossier met "What should change?" en Send to agent (`SendPointed` via `deliver`); event `pointed-element:changed`.
- 119 Testvangnet aanleggen (M): bij een repository zonder tests een agent-taak die een runner, tests voor de logica, een rooktest, het queue-commando en een dekkingsrapport aanlegt, binnen een grens zonder app-code, met mutatiecheck (69). Standaard per ecosysteem: xUnit, JUnit 5, go test, pytest, cargo test, PHPUnit/Pest, Vitest; Playwright alleen bij web. Stap 1 gebouwd: `WorktreeService.SafetyNet` (toolchain-project in de hoofdmap, geen testbestand; Rust ook `#[test]` in de code) met een opdracht per ecosysteem; kaart "No tests yet" in de Worktrees-weergave opent New agent met `safetyNet`; de branch onthoudt het (`safety-nets` in de resultaten); de hook weigert (deny) bewerkingen buiten `testSupport` (tests, testmappen, manifesten en runnerconfig) met de vraag om report_status waiting; zulke bestanden staan als grensbestand (patroon "safety net: tests only") in de cockpit en het merge-dossier; `AllowAppCode` heft het op; het dossier toont het herkende testcommando met "Use for the merge queue". Rest gebouwd: de opdracht noemt per ecosysteem een vast rapportpad (`safetyNetCoverage`: lcov, coverage.out, JaCoCo, Clover) en `SafetyNetCommand` geeft dat pad mee (Go en, met cargo-llvm-cov, Rust met een commando dat het rapport schrijft), zodat "Use for the merge queue" ook de rapporten instelt; de dekking leest ook JaCoCo-, Clover- en Cobertura-XML en alle talen van de toolchain, koppelt een relatief pad op zijn staart (`bySuffix`) en telt bij een testvangnet alle app-code (`QueueCoverage.Whole`); de mutatiecheck muteert ook JavaScript/TypeScript, C#, de JVM-talen, PHP, Python en Rust met tekstmutaties (`mutation_text.go`: commentaar en strings gemaskeerd, operatoren alleen tussen spaties) en het volledige testcommando van de wachtrij in een proef-worktree (`mutation_runner.go`), en bij een testvangnet op de app-regels die het rapport als uitgevoerd noemt.
- 120 Ongedekte regels terug naar de agent (S): knop bij de dekking (103) in het merge-dossier, als herstelronde. Gebouwd: de knop bestond al (103); nu ook een automatische ronde als Auto-send aanstaat en de tests slagen (`coverageRoundDue`, ook via wait_for_queue_event), de regels in get_queue_feedback (`AgentFeedback.Coverage`), een opdracht die bij een testvangnet over alle app-code gaat, en "Ask the agent to catch these" voor overlevende mutaties (`SendMutations`).
- 121 Best-of-N over aanbieders (S-M): dezelfde opdracht naar Claude Code, Codex, Vibe en later Gemini CLI, met testuitslag per poging (23). Gebouwd: `NewAgents.Agents` geeft elke poging een eigen agent en model (elke branch bewaart de zijne); New agent heeft per poging "Same as above" of een eigen keuze; de tabel krijgt een rij Agent als die verschilt. Maximum blijft 3 (keuze gebruiker).

### CI en tests

- CI controleert niet of `frontend/bindings` bij de Go-code past, en draait geen tests op Windows.
- Geen e2e-tests voor de merge-editor, MCP, askpass en Claude.

### Git en interface

- Regels stagen kiezen kan alleen met de muis; met het toetsenbord zijn alleen de hunk-knoppen bereikbaar.
- Historie: niet zoeken op hash, geen relatieve datums.
- Merge-editor zonder syntax highlighting (de diff heeft die wel).
- SSH: geen verbindingstest (`ssh -T`), geen ssh-agent-beheer, geen sleutel aan host koppelen; geen account per remote (`credential.<url>.username`).
- Zoeken in wijzigingen: met `--follow` (één bestand) en via MCP `get_log` nog met `--skip`, zonder voortgang.
- Eerste logpagina op 100.000 commits kost 350 ms door `--date-order`; daar zit de winst als het sneller moet.
- Meldingen van agents (`report_status`) staan alleen in het geheugen.
- Tag-details van een niet-bestaande tag toont "This folder does not exist (anymore)." (`not_found` heeft één tekst).
- Niet visueel nagekeken: merge-dossier met echte data, resultaatstanden van backport/repro/clone/new-repository, voortgang van update.
- Geen conditionele verzoeken (ETag/If-None-Match); anoniem GitHub is snel rate-limited.
- Rate limits per forge niet bevestigd; basis is alleen `RateLimitError.Until`.

### Ontbrekende git-features (G1-G16)

Nagekeken op 5 dec. 2026 met grep in de code. G1-G15 zijn die dag gebouwd, nagelopen in servermodus en daarna deels in de desktop-app en via MCP geprobeerd; echt `git lfs`-gedrag niet. G1 (force push met lease) is gebouwd: Outgoing, de foutbalk na een geweigerde push en het palet. G2 (tags pushen en verwijderen, ook op de remote) is gebouwd, in het tagmenu. G3 (`continue_operation`, `skip_commit`, `abort_operation`, eigen MCP-groep) is gebouwd. G4 is gebouwd: bestanden (menu in Changes, `paths` bij `stash_push`) en losse hunks of regels (knop bij de hunk en bij gekozen regels, niet via MCP, niet van nieuwe bestanden). G5 (squash merge in de merge-dialoog en `squash` bij MCP `merge`) is gebouwd, alleen zonder conflicten. G6 (merge-commits reverten en cherry-picken met een gekozen ouder, in Historie en via `mainline` bij MCP) is gebouwd. Slepen en backport slaan merges nog over. G13 (`create_tag`, `rename_branch`, `delete_branch` in een eigen MCP-groep; `rebase` in de rebase-groep) is gebouwd. G7 (submodule toevoegen via het palet of Changes, verwijderen in het rijmenu) is gebouwd. Verwijderen heeft geen forceren, en MCP kan het niet. G8 (dialoog "Git LFS patterns": palet, LFS-groep en bestandsmenu) is gebouwd. `untrack` bewerkt `.gitattributes` zelf, omdat git-lfs op Windows geen patroon met een backslash vindt. G9 (melding boven Historie met "Fetch 500 more" en "Fetch all history") is gebouwd. De andere branches van een shallow clone komen er niet bij. G10 (vinkje "Sign off" in het commitvak, per repository bewaard) is gebouwd. Bewust niet via MCP: Signed-off-by is een verklaring van de gebruiker. G11 (keuze in de merge-dialoog en `favor` bij MCP `merge`) is gebouwd. Niet bij squash, pull, rebase of de merge queue. G12 (vinkje in de rebase-editor dat andere branches op de herschreven commits meeverplaatst, met Undo) is gebouwd. Vergeleken met gestapelde pull requests (H6) en Rebase onto: die verplaatsen niets lokaal bij een interactieve rebase, dus ze overlappen niet; branches in een worktree (de agent-ketens) laat git zelf staan. Niet bij de gewone rebase, pull of via MCP. G14 ("Create branch…" in het stashmenu, "New orphan branch…" in het palet) is gebouwd en niet via MCP. G15 ("Export as archive…" bij commit, branch en tag, "Save as bundle…" bij branch en tag, beide ook in het palet) is gebouwd en niet via MCP. Een bundle lezen gaat via Clone met het pad; fetchen uit een bundle heeft geen knop.

Config bewerken (48), zoeken op hash en reageren op een regel via MCP staan elders onder Open.

G16 (skip-worktree, `worktree move`/`repair`, `fsck`, `replace`, `subtree` add/pull/push) is op 5 dec. 2026 gebouwd; niet in de draaiende app geprobeerd en niet via MCP. `subtree split` en `merge` zijn er niet, en de app onthoudt map, adres en branch van een subtree niet.

### Handleiding

- Geen "Ik wil…"-pagina (taak in gewone taal naar functie).
- Screenshots worden niet in CI opnieuw gemaakt; geen spellingscontrole.
- Sneltoetsenpagina is handwerk, niet uit dezelfde bron als de command palette.
- Begrippen linken naar de begrippenlijst, maar zonder tooltip.

### Agents scherper

Onderzoek van 10 dec. 2026. Gebouwd: de MCP-instructies passen binnen de 4.096 tekens die Claude Code leest (met een test), wat een generator zelf onderdrukt is geen smell, en het model komt binnen via een `command`-hook op `SessionStart` (een `http`-hook vuurt daar niet). Oude lessen en herkomstnotities veranderen niet.

Open, in deze volgorde:

- Lessen compacter: gebouwd (10 dec. 2026). `get_lessons` geeft alleen wat iets zegt (woorden van de gebruiker, buiten de opdracht, of de regel die de wachtrij aanwees) en telt de rest; nieuwe gebeurtenissen bewaren hoogstens 5 regels. Het venster in de app en het voorstel voor CLAUDE.md gebruiken die regels nog niet; wel tellen bestanden daar sinds 10 dec. 2026 ook alleen uit gebeurtenissen met woorden of `scope`.
- Lessen op het moment dat het speelt: gebouwd (10 dec. 2026), in plaats van bij de start kiezen. Gaat een agent een bestand veranderen waarover de gebruiker iets zei, dan hoort hij dat. Notities blijven zoals ze waren: bij de start alleen de onderwerpen. In de app gezien (10 dec. 2026): herstelronde en afwijzing, en geen herhaling.
- Meldingen tussen agents: gebouwd (10 dec. 2026): waarschuwen bij hetzelfde bestand, een grens voorleggen en melden dat een geland branch jouw bestanden raakt (alleen via de merge queue; een agent die niets doet hoort het pas bij zijn volgende actie), via het antwoord op de hooks; geen vrije chat tussen agents. In de app gezien met twee agents (10 dec. 2026); niet gezien: of een agent bij echt werk zijn aanpak erop aanpast. Niet voor bewerkingen via de shell, niet voor agents buiten de app, en claims en berichten overleven een herstart niet.
- Voorgestelde notities: gebouwd (10 dec. 2026). `suggest_note` wacht niet; de gebruiker keurt goed of wijst af op de Worktrees-pagina of onder Agent notes. Nog niet in de app gezien; geen melding op andere pagina's, en een voorstel is niet te bewerken vóór het goedkeuren.

### Dossiers

- Bisect en interactieve rebase zijn nog eigen werkstromen; "later" kandidaat voor een dossier *Find the bad commit* (er zijn vijf soorten, deze niet).

### Meldingen

- `BisectStore.error` staat dubbel in beeld als de bisect-balk (`bisect-bar.html`) en de banner van History (`history-page.ts`, `actionError`) allebei zichtbaar zijn.
- Een toast heeft geen actieknop; daarom blijft "Created issue #N." met *Open it on …* een regel op de Repository-pagina.

### Dicteren

- Termen uit de open repository (branches, bestanden, agentnamen) in de prompt; `PromptFor` is nu vast per taal.
- `Clean` uitbreiden: meer verkeerd verstane woorden als een meting ze toont (bv. "gemurkt"), filter voor standaard-hallucinaties, eventueel gesproken leestekens.
- Opname via `AudioWorklet` in plaats van `MediaRecorder` (Opus-omweg), met normaliseren, stilte aan het eind weg en stiltecheck op RMS in plaats van piek.
- Decodeervlaggen meten (`-bs 5`, `-nth`, `-sns`, `--vad`); eerst nalopen met `whisper-cli --help` van b5907.
- `whisper-server` in plaats van `whisper-cli` (model blijft geladen); eerst meten hoeveel van de wachttijd laden is. Telt zwaarder nu het model van 574 MB er is.
- Derde meetset met vakwoorden die niet in de prompt staan: helpt de prompt ook daarvoor?
- Nagaan of de chips voor taal en model in de smalle terminalbalk passen (niet in de app geprobeerd).

### Assistent

- `report_status` komt bij de assistent terecht (`ReadOnly`, geen groep, niet in `notForAssistant`), terwijl het ontwerp hem uitsloot; hij kan zo een status in Worktrees zetten.
- `record_intent` en `reply_to_comment` vallen alleen toevallig buiten de assistent (niet `ReadOnly`, geen groep); geen vlag `agentOnly` en geen test die elke tool bewust een plek geeft.
- `start_agent` en `queue_branch` missen `OpenWorld`, dus het plan zegt niet dat het herstelpunt ze niet terugzet.
- `start_agent` wordt ook in de servermodus aangeboden (ontwerp: niet); hij faalt pas bij het starten en ruimt dan op.
- Geen test dat de proefaanroep voor elke actie niets verandert; niet per tool nagelopen.
- De waarschuwing "tekst van anderen" telt alleen forge-tools, niet `git log`/`git show` of bestandsinhoud.
- Het label in de preview per ronde is generiek (`Output of <naam> <invoer>`, `rounds.go`).
- Zoektool/`defer_loading` alleen tegen een nagebootste SSE-server getest; drempel 12 is niet gemeten.
- In de draaiende app niet bekeken (stand 29 nov.): lange opdracht in de plankaart, `attempts` 2-3, `queue_branch`, `remove_worktree`.
- Elke vergrendelde worktree telt mee voor het plafond van 3, ook met een lock die de app niet herkent (alleen verlopen app-locks worden vrijgegeven).
- "Nooit force-pushen" is alleen systeemprompt plus tweede vraag; `git push --force` wordt niet hard geweigerd.

### MCP

- `resources/subscribe` (SSE) en `tools/list_changed` zijn niet tegen een echte client geprobeerd; een client die de melding negeert houdt een oude lijst tot opnieuw verbinden.
- Forge: niet reageren op een regel of in een reviewgesprek (alleen `comment_on_pull_request`).
- Geen completion voor `gitmx://notes/{topic}`; `context.arguments` wordt niet gebruikt.
- `compare_refs` biedt geen volgende pagina's aan (de service kan het via `CompareCommits`); `get_hotspots` met `paths` heeft geen offset.
- Outputschema's zonder beschrijving per veld; `get_chain_rebase_plan` alleen tegen een ingevulde waarde getoetst, niet tegen een echt antwoord.
- `chain_rebase` (actie) alleen op weigerpaden getest, `bisect_run` draait in de MCP-tests niet echt (de servicetests wel).
- Een forge die minder dan 50 items per pagina geeft ziet eruit als het einde van de lijst (geen Link-header).
- Grenzen van regels stagen (40 hunks, 200 regels, 20.000 tekens) zijn gokken; verruimen als agents vaak "choose fewer" krijgen.
- Later mogelijk: gekleurde diff in de bevestiging (nieuw veld in `ConfirmRequest`, bindings, `mcp-confirm.ts`).
- Bij een selectie die alle wijzigingen omvat blijft een kort venster tussen `verify` en `git add` (`CoversAll`).

### Overig

- Bitbucket in de livetests: het geplande geval met `BITBUCKET_TOKEN` ontbreekt.
- Schermen van 62 tot 88: bij oplevering alleen met unit- en componenttests bewezen; wat intussen in de draaiende app is geprobeerd, is niet gecontroleerd.
- 78: Story van een branch in het dossier; de backend kan `base..head`, de knop staat alleen in Browse.

## Doen we niet

### Product en roadmap

- **38 macOS en Linux** (20 nov. 2026): de komende maanden niet, een eigen project (Keychain, procesgroepen, pty, pakketten, updates). CI op Linux is de enige dekking.
- **Azure DevOps (26, H7b)**: CI-status (A0-A1) en pull requests (A2) gebouwd. Mergen, reageren en reviewers (A3) ook. Runs en logs (A5) ook. Repositories (A4) en work items als issues (A6) ook, net als de webpagina van een commit of bestand en Across repositories.
- **Release op de forge zonder tag-workflow** (26): niet.
- **OAuth-aanmeldscherm per forge**: vraagt per forge een app-registratie; een desktop-app kan geen client-geheim veilig meeleveren.
- **58 Nederlandse interface**: bewust besloten (21 nov.).
- **59 `gcmx://`-links**: schrijft een URL-handler in het register en een link kan van elders komen; pas bij een echte aanleiding.
- **61 vervolgvragen**: één vraag, één antwoord, geen gesprek.
- **40 voorstel van Claude voor de splitsing** en ongecommitte wijzigingen: de keuzelijst per hunk dekt het.
- **21 een kleiner aantal testfuncties tellen**: onbetrouwbaar zonder de code te parsen.
- **24 dezelfde tree met nieuw bericht landen zonder test**: de belofte van de wachtrij is de geteste hash.
- **30 Restore zet de index niet terug**: bewust (een snapshot legt de index niet apart vast).
- **33 voortgang bij `-S` op één bestand**: `--follow` werkt niet met `--no-walk`. **32 percentage bij `log -L`**: git geeft geen totaal; wel een teller.
- **37 ongetekende proef-merge**: niet; Land zet precies die commit, dus liever een passphrasevraag midden in de wachtrij.
- **17 andere repository lezen via MCP**: botst met "geen padparameter". **36 `git bisect visualize`**: Historie toont de bisect al.
- **82 van notitie naar CLAUDE.md**: niet. **62**: de app schrijft nooit naar CLAUDE.md.
- **H17 meer betaalde AI-aanbieders**: niet doen (besluit 27 nov.); geen kosten.
- **Geen kosten- of tokenbeheer**, geen Graphite of betaalde diensten, geen telemetrie, geen cloudsync of eigen account.
- **Avatars via Gravatar**: zou een hash van elk e-mailadres naar buiten sturen.
- **Virtuele branches** (GitButler) en **een jj-achtig model**: we kiezen worktrees en een schil om git.
- **Een tweede agent-runtime** en **automatisch mergen of pushen** zonder bevestiging.
- **A3-keuze:** niet via `git archive` naar ext4 kopiëren (`export-ignore` laat tests weg).
- **Meting 28 nov.:** happy-dom (trager en brozer), `eslint --cache` (typegestuurde regels) en tests schrappen verworpen. **Meer WSL-geheugen** niet: de laptop heeft 15,3 GB; nooit twee suites tegelijk in de VM.
- **Merge-trein:** geen geheugenvoorwaarde op `.wslconfig` (tests draaien op de thuisserver); een test die op de server faalt, valt nooit terug op lokaal.

### Techniek

- Updater van Wails (`pkg/updater`): vervangt de exe zelf en kent Codeberg niet; eigen updater met ed25519-handtekening.
- Pickaxe met `--pickaxe-regex`, `--text` of maximum aantal commits: `-G` is duidelijker, binair is traag, en zoeken is af te breken.
- MCP-SDK: vier berichten volstaan, en elke controle staat vooraan.
- UI-bibliotheek of generieke lijst/tabelcomponent: eigen SCSS + CDK + Aria; de lijsten verschillen te veel.
- `<app-list-state>`, gedeelde `.notice` en gedeelde datumformaten: verbergt meer dan het bespaart; de varianten zijn bewust anders.
- Eigen dialoogbreedtes van rebase (640) en config (720) gelijktrekken: het zijn werkvensters.
- Interactieve git-simulator in de handleiding: een project op zich; een diagram volstaat.
- Handleiding in het Nederlands: Engels, voor gebruikers met enige git-ervaring (19 nov. 2026).
- Begrenzingen die blijven: graph 24 banen, bestandenlijst 2000 regels.
- Plan van de assistent dat buiten de repository leest (`commit -F`, `fetch <URL>`) niet apart blokkeren: de gebruiker ziet het commando voluit vóór goedkeuring.
- Servermodus zonder login en askpass-token niet in vaste tijd: testbuild resp. alleen 127.0.0.1 met 32 willekeurige bytes.

### Interface, meldingen en dicteren

- Geen toast bij elke fetch of push: "Fetched"/"Pushed" naast de knoppen verdwijnt vanzelf; een toast zou te druk worden.
- `BisectStore.error` en `OperationStore.error` niet naar een toast: dezelfde fout biedt in History of Branches *Stash and retry* en *Ask Claude*.
- Geen toast voor kopiëren in merge-editor, terminal en tekstmenu: stil, zoals Ctrl+C overal.
- "You have the latest version." blijft als status staan (ook de automatische controle zet hem); suggestiefouten in het commitpaneel blijven in het formulier waar je opnieuw probeert.
- Geen bevestigingsdialoog voor elke kleinigheid: de vangst zit achteraf (undo, snapshots).
- Geen zijpaneel voor Look up (tweede router-outlet): de gebruiker vond "eerst Open as page" een klik te veel.
- Geen teller op de tab Repository: die zou de forge bevragen terwijl de tab dicht is.
- Geen lijnstaafjes in de bestandenlijst van Changes: daar staan de knoppen om te stagen. De leesvolgorde blijft een eigen lijst.
- "stage" en "tag" niet in de woordcorrectie van dicteren: het zijn echte woorden.
- Whisper en model niet meeleveren met de app: pas na bevestiging downloaden, met vaste SHA-256.

### MCP en assistent

- `reset`, `discard`, `discard_lines` als tool: onomkeerbaar werk hoort bij de gebruiker. (De assistent kan `git reset` wel via een planstap met herstelpunt.)
- Patch van het model of `apply_patch`: kan regels in de index zetten die niet in het werkbestand staan.
- Mergen, goedkeuren, labels en reviewers op de forge: die beslissen wat er in de code komt.
- Een gepushte commit herschrijven via MCP of assistent-tools; een vlag om de merge-guard te omzeilen.
- Agents starten via het MCP-endpoint: vorkbom met een opdrachttekst. Agent-branches landen blijft bij de gebruiker.
- Geen `list_agents` (`list_worktrees` doet dat) en niet wachten op een gestarte agent.
- Testen tegen een andere MCP-client dan Claude Code: voorlopig niet (besluit gebruiker, 28 nov. 2026).
- `search_context`: `get_blame` met `from`/`to` geeft hetzelfde met de commit erbij.
- Issues uit externe trackers (Jira, Linear): ander token en andere dienst. Geen lijst van CI-runs: `get_ci_failure` en `get_pull_request` volstaan.
- `release` (plannen/maken) en `provenance` als tool: geen lijst, resp. al als `origin` in log en commit.
- `cursor`/`nextCursor` van het protocol: `offset` is stateloos en een client die het negeert mist geen tools.
- Geen MCP-tool voor het auditlog (van de gebruiker); geen groter log of datumfilter.
- Geen `redact.Secrets` op bestandsinhoud: andere tools en het model zelf lezen die toch.
- Geen resources met willekeurige bestanden of voor een andere repository; geen aparte schakelaar voor prompts en resources.
- Geen eigen auditlog voor de assistent, geen kosten- of tokenteller, geen voorkeursforge.

### Ideeën

- **Eigen git-implementatie of opslagformaat**, ook geen jj-achtig model (stabiele change-ID's, conflicten als data): de app blijft een schil om `git`. Undo, snapshots en ketens dekken het nuttige.
- **Scores die niet na te lopen zijn**: elk getal toont zijn bron.
- **Bitbucket-issues**: Atlassian verwijderde de issuetracker op 20 aug. 2026 (API geeft 410). Releases en signing key ook niet: Bitbucket heeft ze niet in die vorm.
- **48** Config bewerken in de app: het scherm leest alleen.
- **87** Een getekende lijn tussen ouder en kind in de graph: die is virtueel gescrold; er is een markering.
- **88** Intentie per hunk via blame: de intentie hoort bij de commits die het bestand raakten.
