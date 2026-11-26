# Toekomst: wat ik aan git-client-mx zou toevoegen

Ideeën van 19 nov. 2026, na het lezen van [ROADMAP.md](../ROADMAP.md) (punt 1 tot 39), de README en
de code van de app. Het zijn voorstellen, geen toezeggingen. Ze zijn genummerd vanaf 40, zodat ze
straks in de roadmap kunnen aansluiten.

## Uitgangspunten

Wat ik heb aangehouden, uit wat de app al is en uit afspraken die al gelden:

- **De app blijft een schil om `git`.** Geen eigen opslag, geen eigen algoritmen waar git een
  commando heeft. Elk idee hieronder is een commando of een combinatie daarvan, met uitleg en
  Ongedaan maken eromheen.
- **Elke gevaarlijke stap krijgt een vangnet.** Een idee dat iets kan wegnemen, gebruikt de
  snapshots (30) en het herstelpunt (2), en zegt dat vooraf.
- **Geen voorkeur voor een forge.** Alles in [forge-en-teams.md](forge-en-teams.md) kiest een
  adapter aan de remote, zoals 26.
- **Geen kosten- of tokenbeheer.** Geen idee hieronder houdt bij wat Claude kost.
- **Tests nooit met een echte credential helper.** Dat geldt ook voor wat hier nieuw is
  (`helper=manager` wiste echte logins).
- **Zo weinig mogelijk Claude waar een vast patroon volstaat**, zoals bij de agent-smells (21).

## Het overzicht

De kolom **Status** is bijgewerkt op 21 nov. 2026: wat er in `main` staat, en wat van het voorstel bewust nog niet. "Eerste stap"
betekent dat alleen de eerste stap uit het voorstel is gebouwd.

Inspanning: **S** is een dag of minder, **M** een paar dagen, **L** een week of meer.
Waarde is mijn inschatting voor iemand die dagelijks met Claude Code-agents werkt.

| # | Onderdeel | Thema | Inspanning | Waarde | Status |
|---|---|---|---|---|---|
| 40 | Commit-splitser | [Agents](agents.md) | M | Hoog | Klaar: een keuzelijst per hunk; geen voorstel van Claude, geen ongecommitte wijzigingen |
| 41 | Terugspoelen per prompt | [Agents](agents.md) | M | Hoog | Klaar |
| 42 | Meldingen als een agent op je wacht | [Agents](agents.md) | S | Hoog | Klaar |
| 43 | Taakrij: opdrachten klaarzetten voor agents | [Agents](agents.md) | M | Hoog | Klaar (eerste stap): de rij; geen vanzelf starten en geen afhankelijkheden |
| 44 | Agent-ketens (gestapelde branches) | [Agents](agents.md) | L | Midden | Klaar: de keten en de bewaking, en Rebase onto voor een keten waarvan de ouder via een squash- of rebase-merge geland is (knop in de cockpit; zonder Undo-regel, de oude top staat in Lost & found) |
| 45 | Fixup en absorb | [Dagelijks](dagelijks.md) | M | Hoog | Klaar: fixup en absorb per hunk; wat niet eenduidig is blijft staan |
| 46 | Voorspellen of een merge botst, voor je mergt | [Dagelijks](dagelijks.md) | S | Hoog | Klaar |
| 47 | Branches opruimen | [Dagelijks](dagelijks.md) | S | Midden | Klaar |
| 48 | `.gitignore`, remotes, config en hooks | [Dagelijks](dagelijks.md) | M | Hoog | Klaar (eerste stap): `.gitignore`, hooks en remotes (Remotes… in het palette: adres wijzigen, hernoemen, verwijderen, toevoegen); config met herkomst nog niet |
| 49 | Patches uitwisselen | [Dagelijks](dagelijks.md) | S | Laag | Klaar: kopiëren en opslaan; toepassen (`apply`) nog niet |
| 50 | Conflictoplossingen onthouden (`rerere`) | [Dagelijks](dagelijks.md) | S | Midden | Klaar (eerste stap) |
| 51 | Grote repositories: sparse, partial, onderhoud | [Dagelijks](dagelijks.md) | L | Midden | Partial en shallow clone, sparse checkout en onderhoud (Repository health) zitten erin; de graph op schaal nog niet |
| 52 | Zoeken over alle repositories | [Dagelijks](dagelijks.md) | M | Midden | Eerste stap: zoeken in bestanden (`git grep`); `log -S` over alle repositories nog niet |
| 53 | Bladeren door de boom van een commit | [Dagelijks](dagelijks.md) | S | Midden | Klaar: de boom en de inhoud, met History en Blame, kleuring van commentaar, tekst, getallen en sleutelwoorden (eigen kleurder, geen bibliotheek), en Open in editor (alleen-lezen kopie in een tijdelijke map; de editor staat onder Instellingen) |
| 54 | CI-fout van de forge naar de agent | [Forge en teams](forge-en-teams.md) | M | Hoog | Klaar; tegen echte Codeberg geprobeerd op 21 nov. 2026 (Actions-taken als de commit geen statussen heeft; de Forgejo-API geeft geen log); GitHub en GitLab niet |
| 55 | Een bestaande pull request volgen en reviewen | [Forge en teams](forge-en-teams.md) | L | Midden | Klaar: de status lezen en de opmerkingen van reviewers (Comments in de cockpit, met Send to agent), voor GitHub, GitLab en Forgejo (Codeberg); niet inline in de diff zelf, tegen echte Codeberg geprobeerd op 21 nov. 2026 (status, gesprekken met resolved, een gemerged request); GitHub en GitLab niet, en nog niet met een token op een privé-repository |
| 56 | Issues koppelen | [Forge en teams](forge-en-teams.md) | M | Midden | Klaar: `#123` en `PROJ-45` klikbaar, titel en stand in de tooltip van `#123` en New agent from issue, voor GitHub, GitLab en Forgejo (Codeberg); trackers als Jira hebben geen API, dus geen titel |
| 57 | Commandolog: wat deed de app echt? | [Fundament](fundament.md) | S | Hoog | Klaar |
| 58 | Een Nederlandse interface | [Fundament](fundament.md) | M | Midden | **Niet gedaan**: bewust besloten (21 nov. 2026) |
| 59 | `gcmx` op de commandoregel en links | [Fundament](fundament.md) | S | Midden | Eerste stap: `gcmx <map>` opent een tab; `gcmx://`-links nog niet |
| 60 | Diagnosepakket en prestatiemeting | [Fundament](fundament.md) | S | Midden | Klaar: Copy diagnostics en fuzz-tests voor 30 parsers in `internal/git` (vonden vier fouten); prestatiemeting in CI nog niet |
| 61 | Vragen aan de geschiedenis | [Fundament](fundament.md) | M | Midden | Eerste stap: één vraag, één antwoord, met geverifieerde bronnen; tegen de echte Anthropic-API geprobeerd op 21 nov. 2026 (een vraag met twee echte commits als bron, een vraag zonder antwoord in de geschiedenis geeft de fout 'geen bronnen') |

## Wat er nog echt moet gebeuren

Stand van 21 nov. 2026, na v0.15.0. Elk open punt uit de kolom Status is in de code nagelopen (geen
`git apply`, `sparse-checkout`, `maintenance`, `show-origin`, Go-fuzz, benchmark of `gcmx://`-schema
gevonden). Hieronder staat wat ik nog zou bouwen, op volgorde, en wat ik laat liggen.

**Eerst: nakijken tegen de echte dienst.** Dit is geen nieuw werk, maar het mist nog het bewijs.

| # | Wat | Waarom |
|---|---|---|
| 54, 55, 56 | Dezelfde dingen met GitHub en GitLab, en op een privé-repository met een token | Codeberg (Forgejo) is op 21 nov. 2026 tegen de echte dienst geprobeerd en vond twee fouten. Op 23 nov. 2026 zijn de lijsten van de tab Repository (runs, issues, pull requests) anoniem tegen echte Codeberg, GitHub en GitLab geprobeerd (`TestLiveForge`, zie [PLAN-REPOSITORY-TAB.md](../PLAN-REPOSITORY-TAB.md)); de functies van 54, 55 en 56 zelf zijn op GitHub en GitLab nog alleen met nagebootste antwoorden getest, en nergens op een privé-repository met een token |

**Daarna bouwen.** Niets meer in volgorde: Absorb, 45, issues, 56, remotes, 48, fuzz-tests, 60, opmerkingen van reviewers, 55, en Rebase onto, 44, zijn klaar op 21 nov. 2026.

**Kan wachten.** Klein of weinig waard voor wie dagelijks met agents werkt: 49 `apply` (waarde
Laag), 52 `log -S` over alle repositories, 48 config met
herkomst, 51 sparse en onderhoud, 60 prestatiemeting in CI.

**Pas als er een aanleiding is.**
- **51 Graph op schaal.** Eerst meten (zie 60) op een grote repository; zonder meting weet je niet of er iets aan moet.
- **59 `gcmx://`-links.** Dit schrijft een URL-handler in het register, en een link kan van elders komen. Alleen bouwen als een agent of CI-bericht echt naar de app moet verwijzen.

**Laten liggen.** Dit hoort bij de bedoeling van het item en is geen gat.
- **61 Vervolgvragen.** Het voorstel zegt zelf: één vraag, één antwoord, geen gesprek.
- **40 Voorstel van Claude voor de splitsing**, en ongecommitte wijzigingen. De keuzelijst per hunk dekt het gebruik.
- **43 Vanzelf starten.** Afhankelijkheden tussen taken komen mee met 44, niet los.
- **58 Een Nederlandse interface.** Bewust besloten op 21 nov. 2026.

## Waar ik mee zou beginnen

Zes stappen, op volgorde. Eerst wat klein is en meteen merkbaar, dan wat de agent-kant afmaakt.

1. **57 Commandolog.** Klein, en het maakt de belofte "het is gewoon git" zichtbaar. Het helpt
   ook bij elke bugmelding die hierna komt.
2. **42 Meldingen.** De hooks geven al `asking` en `idle` (22). Wie met drie agents werkt, kijkt nu
   steeds naar het tabblad. Een melding is bijna alleen aansluiten.
3. **46 Merge-voorspelling.** `merge-tree` is er al; het ontbreekt op elke branch, niet alleen op
   agent-branches.
4. **45 Fixup en absorb.** Wat mensen aan een GUI waarderen en wat de rebase-editor (35) en Blame
   (34) al voor driekwart kunnen.
5. **54 CI-fout naar de agent.** Sluit de lus tussen de forge (26) en de merge-wachtrij (22).
6. **40 Commit-splitser en 41 Terugspoelen.** Samen maken ze van een agent-run iets dat je netjes
   inlevert en dat je zonder angst bijstuurt.

## Wat ik bewust niet voorstel

- **Een eigen git-implementatie of een eigen opslagformaat.** Dat is de reden dat de app licht en
  voorspelbaar is.
- **Synchronisatie via een cloud of een eigen account.** Settings en tokens blijven lokaal en per
  gebruiker versleuteld.
- **Telemetrie.** Het diagnosepakket (60) is iets wat de gebruiker zelf verstuurt.
- **Eén forge voortrekken.** Zie de uitgangspunten.
- **`stage_lines` via MCP** (open in 17): die vraagt eerst een ontwerp van de bevestiging.
- **macOS en Linux** (38) staan al op de roadmap; ik herhaal ze niet, al zou ik ze vóór 51
  oppakken als er anderen met de app gaan werken.

## Hoe je dit leest

Elk voorstel heeft dezelfde vier delen: **Probleem**, **Idee**, **Sluit aan op** (wat er al staat
en wat je dus hergebruikt) en **Eerste stap**. Waar iets een risico heeft, staat dat erbij. Of een
bestaand onderdeel iets al doet, heb ik in de code en de roadmap nagekeken; waar ik het niet kon
vinden, staat dat zo in de tekst.
