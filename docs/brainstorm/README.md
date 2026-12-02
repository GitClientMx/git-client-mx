# Brainstorm van 1 dec. 2026: groot denken

Een vrije brainstorm ("als je helemaal los mocht gaan"), gedaan vanuit de geheugennotities over het
project en daarna naast de code en [nice/](../nice/README.md) gelegd. Het zijn voorstellen, geen
toezeggingen. Ze zijn genummerd vanaf 89, zodat ze aansluiten op [ROADMAP.md](../ROADMAP.md) (1 tot
39), [toekomst/](../toekomst/README.md) (40 tot 61) en [nice/](../nice/README.md) (62 tot 88).

## Uitgangspunten

Dezelfde als in [nice/](../nice/README.md#uitgangspunten): de app blijft een schil om `git`, elke
gevaarlijke stap krijgt een vangnet, geen voorkeur voor een forge, geen kosten- of tokenbeheer, de
mens beslist en Claude stelt voor, alles naar Claude gaat door `internal/redact`, en tests draaien
nooit met een echte credential helper. Bitbucket en Azure DevOps blijven buiten beeld.

## Wat de brainstorm leerde: het meeste staat er al

De eerste lijst had negen thema's. Bij het nalopen bleek de code verder dan de notities waarop de
lijst rustte. Dat is zelf een bevinding: **de status in de documenten loopt achter op de code**
(bijvoorbeeld [nice/agents-slimmer.md](../nice/agents-slimmer.md) noemde bij 81 nog als open wat al
gebouwd was; 80 tot 82 zijn op 2 dec. 2026 rechtgezet, de andere regels daar niet nagelopen).

| Thema uit de brainstorm | Staat er al | Wat echt ontbreekt |
|---|---|---|
| Intent als eerste klas object (waarom-weergave) | 18 intent-notes, 71 herkomst per commit én per regel in Blame, 41 terugspoelen per prompt, 63 promptbibliotheek | Bijna niets: het review-dossier is die keten al (89). Open blijft alleen een tijdas over meerdere rondes |
| Semantische conflicten | 81 proef-merge met bouwcontrole, de zin per paar en een voorstel voor het commando, 84 structurele diff voor Go | Een **merge** die verplaatste en hernoemde functies begrijpt, in plaats van alleen waarschuwen (90) |
| Merge-trein | 20 wachtrij, 35 blijvende proef-worktree, 36 niet opnieuw testen na Land, #37 ontwerp | Het speculatief testen zelf: ontbrak bij de brainstorm, sindsdien gebouwd (91) |
| Stacked diffs | 44 agent-ketens, Rebase onto | Niets groots; wel een betere weergave van de keten in de graph (87 open) |
| Review als verhaal | 40 commit-splitser, 70 leesvolgorde, 65 inline review, 66 range-diff | Een voorstel voor de splitsing van Claude: bewust laten liggen (zie toekomst/) |
| Repository-geheugen | 82 gedeeld geheugen, 61 vragen, 77 bisect met reproductie | Notities die **tussen machines** reizen (92) |
| Vertrouwen en herkomst | 71, 72, 73, 25 grenzen voor agents | Een **ondertekende attestatie** van de herkomst (93) |
| Stem | agent/voice, de assistent met de handen van de app | Niet nagelopen of alles te dicteren is; eerst proberen (94) |
| Onderweg | 42 meldingen, `servermode_server.go` | Niet nagelopen wat servermodus al kan; een goedkeur-scherm voor de telefoon is nieuw (95) |
| Schaal | 51 sparse, partial, onderhoud | Graph op schaal: eerst meten (zoals toekomst/ al zegt) |
| Een jj-achtig model | niets | Past niet bij "schil om git"; zie "Bewust niet" |

## Wat echt nieuw is

| # | Onderdeel | Inspanning | Waarde | Bouwt op | Status |
|---|---|---|---|---|---|
| 89 | Intent-keten per verzoek | S | Laag | review-dossier 24 | Grotendeels al gebouwd, zie hieronder |
| 90 | Semantische merge voor Go | L | Midden | structurele diff 84, semantische waarschuwing 81 | Voorstel |
| 91 | Speculatief testen (de merge-trein) | L | Midden | ontwerp #37 in [ISSUE-MERGE-WACHTRIJ-SNELHEID.md](../ISSUE-MERGE-WACHTRIJ-SNELHEID.md) | Klaar en uitgebracht in v0.43.0 (2 dec. 2026), in de app en op de thuisserver geprobeerd (`QUEUE_SLOTS=2`) |
| 92 | Notities die tussen machines reizen | S | Laag | gedeeld geheugen 82, Release… (18) | Voorstel |
| 93 | Ondertekende herkomst | M | Laag | herkomst 71, `gpgkeys.go`, `sshkeys` | Voorstel |
| 94 | Alles dicteerbaar maken | S | Midden | `internal/voice`, assistent | Eerst nalopen wat al kan |
| 95 | Goedkeuren vanaf de telefoon | L | Midden | meldingen 42, servermodus | Eerst nalopen wat servermodus al kan |

### 89. Intent-keten per verzoek

**Gecorrigeerd na het lezen van de code.** Het eerste voorstel was een weergave die opdracht, commits,
herkomst, testuitslag en merge samenbrengt. Dat is het review-dossier al: `reviewSteps` in
`review-evidence.ts` loopt langs *Asked, Built, Tested, You review, Merged*, en `MergeDossier`
(`merge_dossier.go`) draagt de vragen met hun aanpak (`Requests`), de commits, de status van de
agent, het wachtrij-item en de scope. Een tab erbij zou dubbel werk zijn, tegen de afspraak van
[ONTWERP-DOSSIERS.md](../ONTWERP-DOSSIERS.md) dat elk dossier dezelfde vijf vlakken heeft.

**Wat overblijft.** Een tijdas over meerdere herstelrondes (22) in vlak 2: per ronde de vraag, wat de
agent veranderde (range-diff, 66) en wat de wachtrij zei. De gegevens zijn er; alleen de weergave per
ronde ontbreekt. Inspanning S, waarde laag; pas doen als iemand het mist.

### 90. Semantische merge voor Go

**Probleem.** 81 waarschuwt dat A een functie hernoemt en B haar aanroept. De gebruiker lost dat nog
met de hand op.

**Idee.** Voor Go (waar `go/parser` al in 84 zit): bij een conflict of een bouwfout door een
hernoeming, stelt de app voor de aanroepen mee te hernoemen, als diff, nooit stil. Alleen als de
hernoeming ondubbelzinnig is (één oude naam, één nieuwe, in hetzelfde pakket).

**Risico.** Hoog als het geraden wordt. Daarom alleen met een bouwcontrole in de proef-merge die het
voorstel bewijst, en anders geen voorstel.

### 91. Speculatief testen (de merge-trein)

**Gebouwd op 1 dec. 2026, keuze 1** uit [ISSUE-MERGE-WACHTRIJ-SNELHEID.md](../ISSUE-MERGE-WACHTRIJ-SNELHEID.md#gebouwd-de-merge-trein-1-dec-2026-keuze-1):
per repository een diepte van 1 tot 3 (standaard 1, uit), *Test ahead* in het menu van de wachtrij. Het eerste echte gat uit deze brainstorm.
`scripts/queue-remote.sh` draait er twee naast elkaar met `QUEUE_SLOTS=2` (zelfde budget, gedeeld).

**Geprobeerd en uitgebracht op 2 dec. 2026** (v0.43.0, in v0.43.1 en daarna bijgeschaafd), met de gids
[Test the next branch ahead](../../site/src/content/docs/test-ahead.md). De uitslagen staan in het wachtrijdocument.
Nooit geprobeerd: een derde branch die wacht, en twee runs terwijl de CI-runner op dezelfde server bouwt.

### 92 tot 95

Klein of nog niet nagelopen; zie de tabel. 92 staat bewust in strijd met een eerdere keuze (notes
reizen niet mee tenzij je Release… kiest), dus alleen als instelling, standaard uit.

## Bewust niet

- **Een jj-achtig model** (stabiele change-ID's, conflicten als data). Dat is een eigen versiebeheer
  naast git en breekt de afspraak dat de app een schil om `git` is. Wat jj goed doet (undo van
  alles, automatisch herbasen van een keten) dekken snapshots (30), Ongedaan maken en 44 al.
- **Een tweede agent-runtime** en **automatisch mergen**: zie [nice/](../nice/README.md#wat-ik-bewust-niet-voorstel).
