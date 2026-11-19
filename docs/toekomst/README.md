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

Inspanning: **S** is een dag of minder, **M** een paar dagen, **L** een week of meer.
Waarde is mijn inschatting voor iemand die dagelijks met Claude Code-agents werkt.

| # | Onderdeel | Thema | Inspanning | Waarde |
|---|---|---|---|---|
| 40 | Commit-splitser | [Agents](agents.md) | M | Hoog |
| 41 | Terugspoelen per prompt | [Agents](agents.md) | M | Hoog |
| 42 | Meldingen als een agent op je wacht | [Agents](agents.md) | S | Hoog |
| 43 | Taakrij: opdrachten klaarzetten voor agents | [Agents](agents.md) | M | Hoog |
| 44 | Agent-ketens (gestapelde branches) | [Agents](agents.md) | L | Midden |
| 45 | Fixup en absorb | [Dagelijks](dagelijks.md) | M | Hoog |
| 46 | Voorspellen of een merge botst, voor je mergt | [Dagelijks](dagelijks.md) | S | Hoog |
| 47 | Branches opruimen | [Dagelijks](dagelijks.md) | S | Midden |
| 48 | `.gitignore`, remotes, config en hooks | [Dagelijks](dagelijks.md) | M | Hoog |
| 49 | Patches uitwisselen | [Dagelijks](dagelijks.md) | S | Laag |
| 50 | Conflictoplossingen onthouden (`rerere`) | [Dagelijks](dagelijks.md) | S | Midden |
| 51 | Grote repositories: sparse, partial, onderhoud | [Dagelijks](dagelijks.md) | L | Midden |
| 52 | Zoeken over alle repositories | [Dagelijks](dagelijks.md) | M | Midden |
| 53 | Bladeren door de boom van een commit | [Dagelijks](dagelijks.md) | S | Midden |
| 54 | CI-fout van de forge naar de agent | [Forge en teams](forge-en-teams.md) | M | Hoog |
| 55 | Een bestaande pull request volgen en reviewen | [Forge en teams](forge-en-teams.md) | L | Midden |
| 56 | Issues koppelen | [Forge en teams](forge-en-teams.md) | M | Midden |
| 57 | Commandolog: wat deed de app echt? | [Fundament](fundament.md) | S | Hoog |
| 58 | Een Nederlandse interface | [Fundament](fundament.md) | M | Midden |
| 59 | `gcmx` op de commandoregel en links | [Fundament](fundament.md) | S | Midden |
| 60 | Diagnosepakket en prestatiemeting | [Fundament](fundament.md) | S | Midden |
| 61 | Vragen aan de geschiedenis | [Fundament](fundament.md) | M | Midden |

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
