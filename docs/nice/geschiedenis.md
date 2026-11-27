# Geschiedenis: Claude en git samen laten begrijpen waarom code is zoals ze is

De geschiedenis van een repository is een bron die bijna niemand leest. De app heeft de commando's
(`log -L`, `-S`, `blame`, `bisect`) al achter knoppen. Hier komt daar uitleg bij, en een kaart.

## 75. Hotspots en risicokaart

**Probleem.** Niet alle bestanden zijn even gevaarlijk om te veranderen. Wie lang in een repository
werkt, weet welke dat zijn; een agent weet het niet, en een nieuwe collega ook niet.

**Idee.** Een tabblad **Hotspots** in Historie. Per bestand: hoe vaak het veranderde (churn), door
hoeveel verschillende mensen, hoe vaak het in een revert of een fix-commit zat, en hoe groot het
is. Dat levert een risicolijst op. Bij een diff (Changes, dossier) krijgt elk bestand dat in die
lijst hoog staat een label, en de diff een totaal: *deze wijziging raakt 2 hotspots*. Alles komt uit
`git log --numstat` en een paar vaste regels (een commit met `revert` of `fix` in de titel); Claude
is niet nodig voor het tellen.

**Sluit aan op.** `searchscan.go` en `linelog.go` scannen de geschiedenis al; Historie kent de
commits.

**Eerste stap.** De lijst per bestand met churn en aantal auteurs. Het label in de diff komt
daarna.

**Risico.** Een score zonder uitleg. Elk getal heeft een klik naar de commits erachter (zie de
uitgangspunten in de README); de app noemt het "risico-aanwijzing", niet "kans op fouten".

**Status (21 nov. 2026): eerste stap en het label in Changes gebouwd.** Historie heeft de tabbladen Commits en
Hotspots. De telling (`git.FileChurns`, `services.HotspotService`) leest `git log --no-merges --numstat` als stroom,
zonder de uitvoer te bewaren, voor de laatste 12 maanden (instelbaar: 3, 6, 12, 24 of 60) en hoogstens 5000 commits
(`Truncated` zegt het als er meer was). Commits met 300 of meer bestanden (imports, herformatteringen) tellen niet
mee en worden gemeld. Per bestand: commits, auteurs (op e-mailadres), commits met `fix` of `revert` in de titel
(twee kolommen), grootte op HEAD en laatste wijziging; een bestand dat er niet meer is, staat er niet in. De "risk
hint" (laag, middel, hoog) komt uit vaste punten voor churn, auteurs, fixes en reverts en grootte; de tooltip noemt
de regels die punten gaven. Elk getal is een knop naar History van dat bestand. Hernoemingen worden niet gevolgd
(`--no-renames`): een hernoemd bestand begint opnieuw. Het rapport wordt per HEAD, vraag en dag onthouden. In
Changes toont de diff-kop "Hotspot: high" bij het gekozen bestand en "N hotspots in this change" voor de hele
wijziging (`HotspotService.DiffHotspots`). Nog niet: het label in het merge-dossier (dat kent alleen een aantal
bestanden, geen paden), een telling over alle branches, en de drempels instelbaar maken.

## 76. Welke tests raakt deze diff?

**Probleem.** Een agent draait alle tests, of geen. Bij een grote repository is alles draaien traag
en niets draaien onverantwoord.

**Idee.** Uit de geschiedenis volgt welke bestanden samen veranderen met welke testbestanden
(co-change): als `parser.go` en `parser_test.go` in 40 commits samen voorkomen, hoort de test bij de
wijziging. De app stelt voor de diff van een branch een lijst tests voor, en het dossier toont ze
met een knop **Run these**. In de wachtrij kan dit de eerste, snelle ronde zijn, vóór de volledige
set. Het is een versnelling, geen vervanging: de volledige set blijft de laatste poort.

**Sluit aan op.** `merge_queue.go` kent het testcommando per repository; de pickaxe (33) en
`linelog` voor co-change.

**Eerste stap.** Een naamconventie (`x.go` bij `x_test.go`, `x.ts` bij `x.spec.ts`) plus
co-change uit `git log`. Een knop die het testcommando met de gekozen bestanden draait, voor talen
waar dat kan.

**Risico.** Een test die niet in de lijst staat maar wél breekt. Daarom is de lijst nooit de enige
controle, en toont het dossier "snelle ronde" en "volledige ronde" apart.

**Status (21 nov. 2026).** Eerste stap gebouwd (`internal/services/dossier_related_tests.go`). Het merge-dossier heeft de sectie "Tests that touch this diff", met per test de reden: de test zit zelf in de diff, de naam hoort bij een gewijzigd bestand (Go, JS/TS, PHP, Python, dezelfde herkenning als `isTestFile`), of co-change (testbestanden die in minstens twee commits samen met het bestand veranderden, uit `git log --name-only` over hoogstens 300 commits, zonder commits met meer dan 40 bestanden). De knop Run these draait `go test` over de pakketten van de Go-tests, in de worktree van de agent; andere talen blijven een lijst. De UI zegt dat dit een snelle ronde is en dat de volledige set de laatste poort blijft; de uitslag komt niet in de wachtrij. Een Go-module in een submap werkt sinds 26 nov. 2026: `goTestPackage` zoekt de dichtstbijzijnde `go.mod`, en de opdracht draait de root-module met `go test` en elke andere met `go -C <map> test`, achter elkaar met `&&`. Nog niet: de snelle ronde als eerste stap in de wachtrij zelf (raakt `merge_queue.go`, pas na de A-reeks), JS- en PHP-tests draaien, en `linelog` voor co-change per regel.

## 77. Bisect met een reproductie

**Probleem.** Bisect (36) werkt als je een commando hebt dat slaagt of faalt. Wie alleen een
symptoom heeft ("de export geeft soms lege regels"), heeft dat commando niet.

**Idee.** Je beschrijft het symptoom. Een agent (in een wegwerp-worktree, binnen de grenzen van 25)
schrijft een kleine reproductie die op de huidige HEAD faalt, en test hem op een oude, goede commit
die jij aanwijst. Slaagt dat, dan start de app `git bisect run` met dat commando, en toont de
schuldige commit met het dossier van 18 erbij: wat was de vraag, wat was de aanpak. Het script
wordt buiten de repository bewaard (een tijdelijk bestand) en na afloop opgeruimd, tenzij je het
als test wilt houden.

**Sluit aan op.** `bisect.go` (36) met knoppen, het logboek en `--no-checkout`; worktrees (16).

**Eerste stap.** Alleen het uitvoeren: de gebruiker levert zelf het script en de app doet de rest.
Het schrijven door een agent komt daarna.

**Risico.** Een reproductie die iets anders test dan het symptoom. De app toont het script en laat
de gebruiker het bevestigen vóór de bisect begint.

**Status.** De eerste stap is gebouwd (`BisectReproService`): script plakken, goede en foute commit
kiezen, bevestigen, en `git bisect run` draait in een wegwerp-worktree met vooraf een snapshot. Eerst
controleert de app dat het script op de foute commit faalt en op de goede slaagt. De schuldige commit komt
met zijn intent-notes. 
**Tweede stap (26 nov. 2026).** `ReproWriterService` (`bisect_repro_agent.go`) laat een agent het script schrijven. De start loopt zoals bij de tegenspeler (68): `CreateAgents` maakt de worktree, de frontend start Claude Code erin, en de agent krijgt het symptoom en de foute en goede commit. Hij levert alleen het bestand `.mx-repro.sh`. Meldt hij done, of drukt de gebruiker op Read the script now, dan leest de app het bestand (alleen een gewoon bestand, hoogstens 64 kB, tekst), ruimt de worktree en zijn branch op en zet de tekst in het scriptveld van de dialoog. De app voert het niet uit: de gebruiker bevestigt het zoals altijd, en `BisectReproService.Run` controleert dat het faalt op de foute en slaagt op de goede commit. Eén agent per repository, de stand staat alleen in het geheugen, en zijn done-melding komt niet in de merge-wachtrij.

## 78. Verhalen bij een bestand of branch

**Probleem.** "Hoe is dit bestand geworden wat het is?" kun je beantwoorden door honderd commits te
lezen. Of door het te vragen.

**Idee.** Bij een bestand (Browse, History) en bij een branch (dossier) een tab **Story**. Claude
krijgt de relevante commits (de geschiedenis van het bestand, met `--follow`, of de commits van de
branch), met berichten en diffstat, en schrijft een kort verhaal: wat was de eerste vorm, welke
keerpunten, wat is er nu. Elke zin staat vast aan een of meer commits die erbij horen, zoals bij 61;
een zin zonder bron wordt niet getoond. Het verhaal is te kopiëren voor een PR-beschrijving.

**Sluit aan op.** `internal/assistant/history.go` (61) doet al "een vraag, een antwoord met
geverifieerde bronnen"; Story is dezelfde machine met een vaste vraag.

**Eerste stap.** De tab bij een bestand, met een vaste vraag aan 61.

**Risico.** Verzonnen verbanden. De bronnen worden geverifieerd zoals bij 61: een commit die Claude
noemt maar niet in de aangeleverde lijst stond, valt weg.

**Status (21 nov. 2026).** Eerste stap gebouwd voor een bestand: de knop Story in Browse opent een
venster. De app leest zelf de log (`--follow`, berichten en diffstat, de 60 nieuwste commits) en geeft
die als Prompt aan Claude (`internal/assistant/story.go`), dus met redactie, Show what is sent en de
bevestigingsinstelling van 72. Claude antwoordt met zinnen die elk aan commits uit die lijst hangen; een
zin zonder geldige bron, en een commit buiten de lijst of die de gebruiker doorstreepte, valt weg. Het
verhaal is te kopiëren. Het is geen aparte tab in History maar een venster bij het bestand. De backend
kan ook een branch (`base..head`); de knop in het dossier is niet gebouwd.

## 79. Onboarding-rondleiding

**Probleem.** Een nieuwe repository, voor een mens of een nieuwe agent: waar begin je?

**Idee.** Een eenmalige rondleiding op basis van 75 en 78: de modules (mappen met veel eigen
geschiedenis), wie ze onderhoudt (aantal auteurs en recentheid), wat vaak samen verandert, en de
hotspots. Als tekst voor de mens, en als voorstel voor een bestand `ARCHITECTURE.md` of een stuk
CLAUDE.md voor agents. Je neemt het over als diff, zoals bij 62.

**Sluit aan op.** 75 en 78.

**Eerste stap.** Alleen de kaart uit 75 per map, zonder Claude.

**Risico.** Een rondleiding die veroudert. De app zet de datum en de commit waarop hij is gemaakt
erbij, en biedt na een tijd een nieuwe aan.

**Status (22 nov. 2026): eerste stap gebouwd, zonder Claude.** Het venster "Repository tour" opent met de knop Tour
in Historie en met het commando "Repository tour…" in het command palette. `git.DirActivities` leest `git log
--no-merges --no-renames --name-only` als stroom (zelfde limiet van 5000 commits, zelfde bulkgrens van 300 bestanden
en hetzelfde tijdvenster als 75) en telt per map op het bovenste niveau en een niveau dieper: commits, auteurs
(op e-mailadres), wie de meeste commits had, wie het laatst, hoe recent, en de drie nieuwste commits voor de klik. Paren
mappen op hetzelfde niveau die in dezelfde commit veranderden, tellen vanaf drie gezamenlijke commits; een commit die
meer dan 20 mappen raakt telt niet voor paren. De hotspots per map komen uit de telling van 75 (`HotspotService`, per
HEAD onthouden; middel en hoog, hoogstens drie per map). `TourService` onthoudt de kaart per HEAD, vraag en dag.
Het venster zegt dat het een "map from history" is die kan afwijken van de echte opbouw, met datum, commit en titel.
Elk getal is een knop (map: History van die map; commits: de nieuwste commit erachter; paren: drie voorbeeldcommits).
"Copy as Markdown" geeft dezelfde kaart als tekst, gemaakt in Go. De telling is afbreekbaar (Cancel). Nog niet: het
voorstel als diff op ARCHITECTURE.md, een Claude-samenvatting, een melding dat de kaart verouderd is, en co-change op
bestandsniveau; mappen in de root hebben geen History-knop (alleen de commits erachter).

**Vervolg (26 nov. 2026): de vijf open punten zijn gebouwd.**
- *Voorstel als diff:* `TourService.Propose` zet de kaart tussen `<!-- map-from-history:start commit=… date=… -->` en
  `<!-- map-from-history:end -->` in ARCHITECTURE.md (koppen een niveau lager): onderaan een bestaand bestand, of in een nieuw
  bestand onder `# Architecture`; staat er al een kaart, dan vervangt het voorstel alleen dat stuk. Het resultaat is een
  unified diff (`unifiedDiff`: één hunk, drie regels context). De app schrijft het bestand nooit.
- *Verouderd:* `TourService.MapStatus` leest de markering, telt `rev-list --count commit..HEAD` en noemt de kaart verouderd bij
  50 commits of 30 dagen, of als de commit uit de geschiedenis is (herschreven). De dialoog toont dan de melding met een knop
  "Propose an update".
- *Samenvatting van Claude:* `assistant.BuildTourPrompt` en `CompleteTour`, met `PreviewTour`/`SendTour` langs de preview van 72.
  Naar Claude gaan per map alleen aantallen, de laatste wijziging en de bestandsnamen van de hotspots, plus de paren; geen
  auteursnamen, geen berichten, geen code. Het antwoord is JSON (overzicht plus een zin per map); een map die niet in de
  aangeleverde stukken zat (of die de gebruiker doorstreepte) valt weg, en zonder iets geldigs is de fout `assistant_no_tour`.
- *Co-change per bestand:* `TourService.FileCoChange` bekijkt de laatste 300 commits van het bestand, slaat commits met meer dan
  40 bestanden over, en noemt de bestanden die in minstens drie commits meeveranderden en nog bestaan (hoogstens vijf). De
  dialoog haalt ze op bij een klik op + naast een hotspot.
- *History voor de root:* het pad `.` in `git.LogOptions` betekent de bestanden direct in de root (`:(glob)*`, met
  `GIT_LITERAL_PATHSPECS=0` voor dat ene commando).
- Nog niet: de voorstellen schrijven niet naar CLAUDE.md voor agents (alleen ARCHITECTURE.md); de samenvatting komt niet in het
  voorstel en niet in "Copy as Markdown"; co-change telt niet mee in de tekst van de kaart.

**Status (27 nov. 2026).** Alle open punten van 76 zijn gebouwd. "Run these" draait ook JS/TS (via het `test`-script van het
package.json erboven: `ng test`, Vitest of Jest, met `npm --prefix`) en PHP (PHPUnit, composer.json in de root). Co-change per regel
gebruikt `git log -L` over de oude regels die de branch veranderde (`Runner.ChangedRanges`, `Runner.LineLogHashes`) en geeft de reden
`line-change`, die boven co-change van het hele bestand staat; een branch die alleen regels toevoegt, valt terug op het bestand. De
snelle ronde in de wachtrij (`queue_quick_round.go`) is een instelling per repository, standaard uit: eerst de Go-tests uit de lijst,
daarna het volledige commando. Alleen Go, omdat een verse uitcheck van de proef-merge geen `node_modules` of `vendor` heeft; een JS- of
PHP-test zou daar om iets buiten de branch falen.
