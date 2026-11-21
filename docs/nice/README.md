# Nice to have: git en AI verder brengen

Ideeën van 21 nov. 2026, uit een brainstorm over wat de app met **git** en **AI** nog beter kan
doen. Ze zijn vrij gedacht, zonder naar de bouwkosten te kijken. Het zijn voorstellen, geen
toezeggingen. Ze zijn genummerd vanaf 62, zodat ze aansluiten op [ROADMAP.md](../ROADMAP.md) (1 tot
39) en [toekomst/](../toekomst/README.md) (40 tot 61).

## Uitgangspunten

Dezelfde als in [toekomst/](../toekomst/README.md#uitgangspunten), en wat daar niet staat:

- **De app blijft een schil om `git`.** Waar git een commando heeft (`range-diff`, `patch-id`,
  `merge-tree`, `notes`, `cherry`), gebruiken we dat en bouwen we geen eigen algoritme.
- **Elke gevaarlijke stap krijgt een vangnet** (snapshots 30, herstelpunt 2), en zegt dat vooraf.
- **Geen voorkeur voor een forge** (26). Ideeën die een forge nodig hebben, kiezen de adapter aan de
  remote. De meeste hieronder werken lokaal.
- **Geen kosten- of tokenbeheer.** Geen idee houdt bij wat Claude kost of hoeveel tokens het gebruikt.
- **Claude doet het oordeel, een vast patroon doet het tellen.** Zoals bij de agent-smells (21): een
  regex of een git-commando waar dat volstaat, Claude voor wat uitleg of afweging nodig heeft.
- **De mens beslist, Claude stelt voor.** Wat Claude bedenkt komt als voorstel met een diff,
  nooit als stille wijziging. Dat geldt voor CLAUDE.md, voor commits en voor instructies aan agents.
- **Alles wat naar Claude gaat, gaat eerst door `internal/redact`**, en de gebruiker kan zien wat er
  gaat (zie 72).
- **Tests nooit met een echte credential helper.**

## De rode draad

De app ziet als enige tool de **agent-run, de worktree, de test en de merge** op één plek. De
sterkste ideeën zijn daarom **lussen**: wat de agent deed, wat de tests zeiden en wat de mens vond,
vloeit terug naar de volgende run. Daaruit komen twee zwaartepunten:

1. **De review-lus** ([review.md](review.md)): commentaar van de mens gaat rechtstreeks naar de
   agent, en je ziet wat er per ronde veranderde.
2. **De leerlus** ([leerlus.md](leerlus.md)): afwijzingen en herstelrondes worden regels voor de
   volgende agent.

## Het overzicht

Inspanning: **S** een dag of minder, **M** een paar dagen, **L** een week of meer. Waarde is mijn
inschatting voor iemand die dagelijks met Claude Code-agents werkt. **Bouwt op** noemt wat er al
staat.

| # | Onderdeel | Thema | Inspanning | Waarde | Bouwt op |
|---|---|---|---|---|---|
| 62 | Afwijzingen worden regels | [Leerlus](leerlus.md) | M | Hoog | wachtrij 20 tot 22, smells 21, dossier 24 |
| 63 | Promptbibliotheek per repository | [Leerlus](leerlus.md) | M | Midden | taakrij 43, wachtrij 20 |
| 64 | Agent-profielen per soort taak | [Leerlus](leerlus.md) | S | Laag | cockpit 16, best-of-N 23 |
| 65 | Inline review die naar de agent teruggaat | [Review](review.md) | M | Hoog | Send to agent 55, dossier 24 |
| 66 | Range-diff tussen pogingen | [Review](review.md) | S | Hoog | herstelrondes 22, best-of-N 23 |
| 67 | Intentie tegenover diff (scope drift) | [Review](review.md) | S | Hoog | intent-notes 18, dossier 24 |
| 68 | Een tegenspeler-reviewer | [Review](review.md) | M | Midden | wachtrij 20, review 6 |
| 69 | Mutatiecheck op nieuwe tests | [Review](review.md) | L | Midden | smells 21 |
| 70 | Een leesvolgorde voor grote diffs | [Review](review.md) | S | Midden | review 6, Compare 28 |
| 71 | Herkomst van elke commit | [Vertrouwen](vertrouwen.md) | M | Midden | intent-notes 18, blame 34 |
| 72 | Preview van wat naar Claude gaat | [Vertrouwen](vertrouwen.md) | M | Hoog | `internal/redact`, commandolog 57 |
| 73 | Geheimen vóór de commit | [Vertrouwen](vertrouwen.md) | M | Hoog | `internal/redact`, Changes |
| 74 | Een lokaal model voor de kleine dingen | [Vertrouwen](vertrouwen.md) | L | Laag | `internal/assistant` |
| 75 | Hotspots en risicokaart | [Geschiedenis](geschiedenis.md) | M | Midden | Historie, regelhistorie 32 |
| 76 | Welke tests raakt deze diff? | [Geschiedenis](geschiedenis.md) | M | Midden | wachtrij 20, pickaxe 33 |
| 77 | Bisect met een reproductie | [Geschiedenis](geschiedenis.md) | M | Midden | bisect 36 |
| 78 | Verhalen bij een bestand of branch | [Geschiedenis](geschiedenis.md) | S | Midden | vragen aan de geschiedenis 61 |
| 79 | Onboarding-rondleiding | [Geschiedenis](geschiedenis.md) | S | Laag | 75, 78 |
| 80 | Achtergrond-agents die alleen voorstellen | [Agents slimmer](agents-slimmer.md) | M | Midden | taakrij 43, wachtrij 20, grenzen 25 |
| 81 | Semantische conflicten vooraf | [Agents slimmer](agents-slimmer.md) | M | Midden | voorspellen 46, botsingen 19 |
| 82 | Een gedeeld geheugen voor agents | [Agents slimmer](agents-slimmer.md) | M | Midden | MCP 17 |
| 83 | Een overdracht tussen agents | [Agents slimmer](agents-slimmer.md) | S | Midden | dossier 24, snapshots 30 |
| 84 | Structurele diff | [Git dieper](git-dieper.md) | L | Hoog | diff 8 |
| 85 | Is dit al binnen? (patch-id) | [Git dieper](git-dieper.md) | S | Midden | branches opruimen 47 |
| 86 | Backports naar release-takken | [Git dieper](git-dieper.md) | M | Midden | cherry-pick 3, merge-editor 5 |
| 87 | Een graph met agent-lanes | [Git dieper](git-dieper.md) | M | Midden | cockpit 16, Historie |
| 88 | Merge-conflicten met intentie | [Git dieper](git-dieper.md) | S | Hoog | merge-editor 5, intent-notes 18 |

## Waar ik mee zou beginnen

Op volgorde, met waarom:

1. **65 en 66 samen: de review-lus.** Het sluit de lus tussen mens en agent, en alles wat nodig
   is staat er al (dossier, Send to agent, herstelrondes).
2. **62: afwijzingen worden regels.** Weinig scherm, veel effect, en alleen deze app heeft de data
   om het te doen.
3. **67: intentie tegenover diff.** Eén Claude-aanroep, direct bruikbaar in het dossier.
4. **72: preview van wat naar Claude gaat.** Vertrouwen is de rem op AI in een git-tool, en de
   redactie bestaat al.
5. **88: conflicten met intentie.** Klein, en de merge-editor wordt er merkbaar beter van.
6. **84: structurele diff.** De grootste winst in leesbaarheid van agent-werk, maar ook de grootste
   klus; pas na de rest.

## Wat ik bewust niet voorstel

- **Een eigen agent in de app.** De app stuurt Claude Code aan en leest wat die doet. Een tweede
  agent-runtime erbij zou concurreren met de tool die de gebruiker al kiest.
- **Automatisch mergen of pushen zonder bevestiging.** Ook de achtergrond-agents (80) leveren een
  branch in de wachtrij, nooit een landing.
- **Scores die de gebruiker niet kan nalopen.** Een risicolabel (75) of een agent-profiel (64)
  toont altijd waar het getal vandaan komt, met een klik naar de commits erachter.
