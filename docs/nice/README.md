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

De kolom **Status** is bijgewerkt op 22 nov. 2026, na zes golven in `main`. "Klaar (eerste stap)"
betekent dat alleen de eerste stap uit het hoofdstuk is gebouwd, "Klaar (tweede stap)" dat ook een
vervolg is gebouwd; wat daarna in het hoofdstuk staat, staat achter **Open**. Alles is getest met unit- en componenttests, builds en lint, en niet
door iemand in een draaiende app uitgeprobeerd: dat geldt vooral voor de schermen (75, 79, 87) en
voor wat code laat draaien (68, 69, 77). De regels 80, 81 en 82 zijn op 2 dec. 2026 opnieuw naast de code gelegd;
de andere niet, en kunnen dus achterlopen.

| # | Onderdeel | Thema | Inspanning | Waarde | Bouwt op | Status |
|---|---|---|---|---|---|---|
| 62 | Afwijzingen worden regels | [Leerlus](leerlus.md) | M | Hoog | wachtrij 20 tot 22, smells 21, dossier 24 | Klaar (eerste stap): Reject en Note, de kandidaat-regels en Suggest rules met een diff op CLAUDE.md. Open: smells en Send to agent als gebeurtenis, `.claude/`-regels, automatisch voorstellen |
| 63 | Promptbibliotheek per repository | [Leerlus](leerlus.md) | M | Midden | taakrij 43, wachtrij 20 | Klaar (eerste stap): opdracht, model en uitkomst per branch, de lijst met filters en een sjabloon in New agent. Open: Claude die een opdracht scherper maakt |
| 64 | Agent-profielen per soort taak | [Leerlus](leerlus.md) | S | Laag | cockpit 16, best-of-N 23 | Klaar (tweede stap): het label 'Kind of task' in New agent, het overzicht 'By kind of task' en een suggestie per model, alleen met genoeg gegevens en altijd met de aantallen. Open: Claude die labels voorstelt, een label voor branches buiten de app, een instelbare drempel |
| 65 | Inline review die naar de agent teruggaat | [Review](review.md) | M | Hoog | Send to agent 55, dossier 24 | Klaar (tweede stap): commentaar per regel in Compare, de stand open, addressed of unknown per gesprek met filter en Reopen, en Send to agent vanuit het dossier (standaard alleen de open gesprekken). Een gesprek loopt mee met een verplaatst blok (git color-moved), en de agent antwoordt met de MCP-tool reply_to_comment (zichtbaar in de lijst en in de diff). Commentaar schrijven kan ook in de diff van het review-dossier, en een gesprek loopt mee met regels die samengevoegd of anders verdeeld zijn (gelijke tekst zonder witruimte, alleen als het ondubbelzinnig is). Geen open punten meer |
| 66 | Range-diff tussen pogingen | [Review](review.md) | S | Hoog | herstelrondes 22, best-of-N 23 | Klaar (eerste stap): Compare with previous round. Open: rondes uit de wachtrij als bron, twee best-of-N-pogingen kiezen |
| 67 | Intentie tegenover diff (scope drift) | [Review](review.md) | S | Hoog | intent-notes 18, dossier 24 | Klaar: de labels zonder Claude en de Claude-stap (Compare with Claude). Open: het oordeel bewaren, noteren als afwijzing naar 62 |
| 68 | Een tegenspeler-reviewer | [Review](review.md) | M | Midden | wachtrij 20, review 6 | Klaar (eerste stap): Try to break it, met controle op de branch en de basis, alleen Go. Open: de test als commit op een voorstel-branch, een extra poort in de wachtrij |
| 69 | Mutatiecheck op nieuwe tests | [Review](review.md) | L | Midden | smells 21 | Klaar (tweede stap): Check the tests met vier soorten mutaties, gekozen op kans om te overleven, alleen Go. Open: andere talen |
| 70 | Een leesvolgorde voor grote diffs | [Review](review.md) | S | Midden | review 6, Compare 28 | Klaar: vaste volgorde met gelezen-vinkjes en de zin per bestand van Claude. Doorklikken naar de diff werkt in Compare (de lijst markeert het bestand dat openstaat), en de knop 'All read' vraagt een tweede klik. Open: doorklikken in het merge-dossier-dialoog (geen diffpaneel) |
| 71 | Herkomst van elke commit | [Vertrouwen](vertrouwen.md) | M | Midden | intent-notes 18, blame 34 | Klaar (eerste stap): badge in Historie en Details (git note `agents-origin`) en het venster Agents met het aandeel per map. Open: herkomst per regel in Blame |
| 72 | Preview van wat naar Claude gaat | [Vertrouwen](vertrouwen.md) | M | Hoog | `internal/redact`, commandolog 57 | Klaar (tweede stap): elke plek die tekst naar Claude stuurt gaat via de Prompt-bouwer of weigert zolang de bevestiging aan staat. Met venster: commitbericht, review, conflictvoorstel, Suggest rules, Story en de zin per bestand. Zonder venster maar weigerend: de branch-review van de wachtrij, het merge-bericht en de scope-check; weigerend omdat Claude zelf leest: het gesprek en de vragen (61). Open: een venster voor die laatste vijf, losse regels doorstrepen |
| 73 | Geheimen vóór de commit | [Vertrouwen](vertrouwen.md) | M | Hoog | `internal/redact`, Changes | Klaar (tweede stap): scan van de gestagede diff, zoeken in de historie, de smell 'possible secret' in de merge-wachtrij, 'Scan this branch for secrets' in het dossier en een checklist met een te kopiëren filter-repo-commando (de app voert niets uit). Open: een wizard die de geschiedenis herschrijft, een scan in de pre-commit-controle, een smell kunnen afzetten |
| 74 | Een lokaal model voor de kleine dingen | [Vertrouwen](vertrouwen.md) | L | Laag | `internal/assistant` | Klaar (eerste stap): een lokaal OpenAI-compatibel eindpunt voor het commitbericht. Open: de andere kleine functies, een instelling per functie |
| 75 | Hotspots en risicokaart | [Geschiedenis](geschiedenis.md) | M | Midden | Historie, regelhistorie 32 | Klaar (eerste stap): tab Hotspots en het label in Changes. Open: het label in het merge-dossier, hernoemingen volgen |
| 76 | Welke tests raakt deze diff? | [Geschiedenis](geschiedenis.md) | M | Midden | wachtrij 20, pickaxe 33 | Klaar (eerste stap): de lijst in het dossier en Run these voor Go. Open: een snelle ronde in de wachtrij, andere talen |
| 77 | Bisect met een reproductie | [Geschiedenis](geschiedenis.md) | M | Midden | bisect 36 | Klaar (eerste stap): `git bisect run` met een eigen script in een wegwerp-worktree. Open: een agent die de reproductie schrijft |
| 78 | Verhalen bij een bestand of branch | [Geschiedenis](geschiedenis.md) | S | Midden | vragen aan de geschiedenis 61 | Klaar (eerste stap): Story bij een bestand in Browse. Open: een Story bij een branch in het dossier (de backend kan het al) |
| 79 | Onboarding-rondleiding | [Geschiedenis](geschiedenis.md) | S | Laag | 75, 78 | Klaar (eerste stap): het venster Repository tour met Copy as Markdown. Open: een voorstel als diff op ARCHITECTURE.md, een Claude-samenvatting |
| 80 | Achtergrond-agents die alleen voorstellen | [Agents slimmer](agents-slimmer.md) | M | Midden | taakrij 43, wachtrij 20, grenzen 25 | Klaar: de lijst Routines met drie ingebouwde en eigen routines, Run now, en een planner (dagelijks, ook op een vast tijdstip, of na een merge) die werkt zolang de app open is. Een routine die niets vond geeft zijn slot vrij en ruimt de lege branch op (nooit met commits of ongecommitte wijzigingen) |
| 81 | Semantische conflicten vooraf | [Agents slimmer](agents-slimmer.md) | M | Midden | voorspellen 46, botsingen 19 | Klaar: proef-merge van paren en een bouwcontrole met een waarschuwing in de cockpit, de zin 'A hernoemt Foo, B gebruikt Foo', een voorstel voor het controlecommando, en op verzoek ook de tests |
| 82 | Een gedeeld geheugen voor agents | [Agents slimmer](agents-slimmer.md) | M | Midden | MCP 17 | Klaar: remember, recall en list_notes, de resources `gitmx://notes`, een lijst in Instellingen waar je ook zelf notities toevoegt, CLAUDE.md inlezen als notitie, en op verzoek de onderwerpen meegeven aan nieuwe agents. Bewust niet: van notitie naar CLAUDE.md |
| 83 | Een overdracht tussen agents | [Agents slimmer](agents-slimmer.md) | S | Midden | dossier 24, snapshots 30 | Klaar: Hand over… met een samenvatting door Claude (via de Prompt-bouwer) en een verse snapshot bij het starten |
| 84 | Structurele diff | [Git dieper](git-dieper.md) | L | Hoog | diff 8 | Klaar (eerste stap): zonder parser, verplaatste bestanden en blokken en herformattering uit git. Klaar (tweede stap): hernoemde en verplaatste Go-functies via `go/parser`. Open: andere talen (tree-sitter), samenvatting per commit |
| 85 | Is dit al binnen? (patch-id) | [Git dieper](git-dieper.md) | S | Midden | branches opruimen 47 | Klaar (eerste stap): het label bij Clean up branches en de tweeling in de commitdetails. Open: labels bij gewone branches |
| 86 | Backports naar release-takken | [Git dieper](git-dieper.md) | M | Midden | cherry-pick 3, merge-editor 5 | Klaar (tweede stap): Backport to… naar één doeltak, ook voor een reeks commits; bij een conflict blijft de backport staan en los je het op in een nieuw tabblad met de merge-editor (Resolve, Abort, Finish). Open: de wachtrij, meerdere doeltakken en een testronde |
| 87 | Een graph met agent-lanes | [Git dieper](git-dieper.md) | M | Midden | cockpit 16, Historie | Klaar (eerste stap): kleur en label bij de kop van een agent-branch. Open: een filter op één keten, een ouder-kindlijn |
| 88 | Merge-conflicten met intentie | [Git dieper](git-dieper.md) | S | Hoog | merge-editor 5, intent-notes 18 | Klaar: de intentie per kant in de merge-editor en mee in het voorstel van Claude, de opdracht van losse agents uit de promptbibliotheek, de notes van originele commits bij een rebase, en een aparte vlag voor uitsluitende intenties |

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
