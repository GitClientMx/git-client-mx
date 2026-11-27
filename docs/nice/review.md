# Review: agent-werk beoordelen zoals je een pull request beoordeelt, maar lokaal

Het merge-dossier (24) en de wachtrij (20) laten zien wat een agent-branch is en of die slaagt.
Wat de gebruiker nog niet kan: **regel voor regel reageren**, zien **wat er per ronde veranderde**,
controleren of de agent deed **wat gevraagd was**, en het werk **laten aanvallen**. Dat is wat een
goede reviewer doet.

## 65. Inline review die naar de agent teruggaat

**Probleem.** Je ziet in het dossier twee regels die je anders wilt. Nu kopieer je ze naar de
terminal van de agent en typ je er een zin bij. Bij een pull request op de forge kan het al, met
Send to agent (55), maar dat werkt alleen als er een request is.

**Idee.** In de diff van een agent-branch (dossier, Compare) selecteer je regels en schrijf je
commentaar. Elk commentaar is een **gesprek** met bestand, regels en tekst, lokaal bewaard bij de
branch. **Send to agent** bundelt de gekozen gesprekken tot één opdracht, in dezelfde vorm als bij
55, en zet die in de terminal van de agent. De agent werkt; bij de volgende commit komt de
branch terug in het dossier, met de gesprekken als **opgelost** gemarkeerd waar de regel is
veranderd, en **open** waar niet.

**Sluit aan op.**
- `review_feedback.go` bouwt de opdracht al uit gesprekken (limieten, `redact`, één opdracht).
  Alleen de bron verschilt: lokaal in plaats van van de forge.
- De terminal van de agent kent al een invoer via het paneel (22).
- Een afgewezen of herhaald gesprek voedt 62.

**Eerste stap.** Commentaar per regel in het dossier, opslaan, en Send to agent. Het "opgelost"
bijhouden kan daarna met `git blame` op de regel, of met 66.

**Risico.** Regels verschuiven tussen rondes. De app bewaart bij elk gesprek de commit waarop het
stond en volgt de regel met dezelfde mechaniek als regelhistorie (32); lukt dat niet, dan blijft het
gesprek open met de tekst van de regel erbij.

**Status (21 nov. 2026): eerste stap gebouwd.** In Compare (B is een lokale branch) kies je regels, en in het menu staat
Comment on this line. Het gesprek bewaart pad, regels, de tekst van de regels en de tip van de branch, lokaal in
`<.git>/git-client-mx/review/` (`local_review.go`, `LocalReviewService`). In het merge-dossier staat "Your review": de
gesprekken met vinkjes en Send to agent, dat dezelfde bouwer gebruikt als 55 (`writeReviewThreads`, met `redact`, de
limieten en het klembord als terugval). Nog niet: gesprekken vanzelf als opgelost markeren, antwoorden van de agent, en
commentaar vanuit het dossier zelf (het dossier toont geen diff; je schrijft het in Compare).

**Status (22 nov. 2026): tweede stap gebouwd, de stand per gesprek.** `local_review_state.go` bepaalt per gesprek
open, addressed of unknown. De regel wordt gevolgd van de commit van het gesprek naar de tip met `git diff -U0` per commit
van de eerste-ouderketen (rename-detectie, hunks vóór de regel schuiven hem op, een hunk erin of een verwijderd bestand
maakt hem "addressed", met die commit). Is de commit geen voorganger meer (herschreven branch) of de keten langer dan
100 commits, dan is het één diff van begin tot tip, zonder commit erbij. "unknown", met reden en de tekst van de regel erbij:
oude kant van de diff, binair bestand, bestand dat er toen nog niet was, commit verdwenen. In het dossier ("Your review")
staat een filter All, Open, Addressed (unknown valt onder Open) en kiest Send to agent vooraf alleen de open gesprekken. Per
gesprek Reopen of Mark addressed met de hand (`LocalThread.Manual`); komt de keuze overeen met de commits, dan vervalt ze.
Nog niet: antwoorden van de agent, commentaar schrijven in het dossier, regels volgen over samengevoegde of verplaatste
code (alleen regelverschuiving en hernoemen).

## 66. Range-diff tussen pogingen

**Probleem.** Na een herstelronde (22) of bij best-of-N (23) wil je weten wat er *tussen* twee
versies veranderde, niet de hele diff opnieuw lezen.

**Idee.** `git range-diff` toont voor twee reeksen commits welke commits gelijk bleven, welke zijn
veranderd, en wat er in die verandering zat. De app toont het in het dossier als **Compare with
previous round**. De versies komen uit de rondes die de wachtrij al bijhoudt, of uit de reflog van
de branch (29). Bij best-of-N kies je twee pogingen en zie je hoe ze verschillen.

**Sluit aan op.** `compare.go` (28) vergelijkt twee refs; range-diff is de variant voor reeksen
commits. Het staat al in de toegestane commando's voor Claude (`internal/assistant/policy.go`), dus
alleen lezen is vooraf goedgekeurd.

**Eerste stap.** Een knop in het dossier die `git range-diff old...new` draait en de uitvoer in de
bekende diff-weergave toont. Geen nieuwe parser nodig voor de eerste versie: de uitvoer is een diff
van diffs.

**Risico.** Na een squash of een grote herschrijving zijn de commits niet te koppelen. Zeg dat dan
("geen overeenkomst gevonden") en val terug op Compare (28) van de twee koppen.

**Status (21 nov. 2026): eerste stap gebouwd.** Het merge-dossier heeft Compare with previous round. De vorige ronde is
de tip van de branch bij de laatste Send to agent (65), of anders de stand vóór zijn laatste beweging uit de reflog
(zonder stand die al in de basis zat). De app draait `git range-diff` met voor elke tip zijn eigen afsplitspunt, telt de
kopregels en kleurt de uitvoer; bij "geen overeenkomst" noemt hij de twee tips voor Compare. Nog niet: de rondes van de
wachtrij als bron (die bewaart alleen een teller), twee pogingen van best-of-N kiezen.

**Status (27 nov. 2026): ook die twee.** De wachtrij bewaart per item de tip van elke testronde (`QueueItem.RoundTips`, hoogstens 20), en het
merge-dossier laat naast de knop een ronde kiezen (**Against**). Boven de pogingen van een opdracht staat **Compare … with …**: twee
pogingen via `git range-diff`, elk vanaf zijn eigen afsplitspunt. Dezelfde uitvoerweergave (`RoundOutput`) voor alle bronnen.

## 67. Intentie tegenover diff (scope drift)

**Probleem.** Je vraagt "los de bug in de parser op". De agent doet dat, en herformatteert drie
bestanden en verhoogt een dependency. Dat zie je pas als je alles leest.

**Idee.** Het dossier toont naast de diff een regel: **gevraagd** (de opdracht, 43 of de vraag uit de
intent-notes, 18) en **gedaan** (een samenvatting van de diff). Claude krijgt beide en antwoordt met
twee lijsten: wat hoorde bij de opdracht, en wat niet. Bestanden die buiten de opdracht vallen,
krijgen een label in de bestandenlijst. Het is een waarschuwing, geen poort: de gebruiker kan het
negeren, of de oorzaak als afwijzing noteren (62).

**Sluit aan op.** `intent.go` bewaart per commit de vraag en de aanpak; het dossier toont al of een
commit een intent heeft (`DossierCommit.Intent`). De smells (21) zijn de vaste-patroon-variant van
hetzelfde idee: dit is de variant die wél een oordeel over de opdracht nodig heeft.

**Eerste stap.** Zonder Claude: bestanden markeren die in `git diff --stat` staan maar niet in de
tekst van de opdracht genoemd worden en in een andere map liggen. Grof, maar het vangt
herformattering en lockfiles. Daarna Claude voor de rest.

**Risico.** Valse alarmen bij een opdracht als "ruim de module op". De prompt zegt dat een breed
geformuleerde opdracht een brede diff mag hebben; het label is "buiten de genoemde bestanden", niet
"fout".

**Status (21 nov. 2026).** Gebouwd, beide stappen. Het dossier (`MergeDossier.Scope`, in
`internal/services/dossier_scope.go`) zet het label op bestanden uit de diff die de opdracht niet
noemt en die een lockfile zijn, alleen herformatteerd (`git diff -w`) of in een andere map liggen dan wat de
opdracht noemt. De opdracht is de tekst van de vragen uit de intent-notes; de mappen komen uit de
bestanden en paden die daarin staan. Noemt de opdracht geen bestand of map, dan is er geen label per
map: lockfiles en herformattering blijven wel. Zonder opdracht geen knop en geen aanroep. Op de knop
"Compare with Claude" gaat de opdracht met de diff (door `internal/redact`) naar Claude, die twee
lijsten teruggeeft; alleen bestanden die echt in de diff staan komen erin. Bewust niet: het resultaat
bewaren, en "noteer als afwijzing" (62) vanuit het dossier.

## 68. Een tegenspeler-reviewer

**Probleem.** Dezelfde Claude die iets schreef, vindt zijn eigen fout zelden. Een review van de
gestagede wijzigingen (6) is een tweede paar ogen, maar geen paar dat actief probeert te breken.

**Idee.** Bij een branch in de wachtrij kun je **Try to break it** kiezen. De app start een tweede
agent in een wegwerp-worktree van de branch, met de opdracht: schrijf een test die faalt op deze
wijziging, of zeg eerlijk dat je niets vond. Een gevonden test komt als **voorstel** in het dossier
(als commit op een aparte branch), en kan door de wachtrij als extra poort worden meegenomen. De
tegenspeler mag niets op de branch zelf veranderen.

**Sluit aan op.** Worktrees voor agents (16), de grenzen (25) om de tegenspeler te beperken tot
testbestanden, en de wachtrij (20) die al tests draait op de proef-merge.

**Eerste stap.** Een vaste prompt en een worktree die na afloop wordt opgeruimd; de uitkomst is
alleen een tekst in het dossier. De test als commit komt later.

**Risico.** Een tegenspeler die altijd "iets" vindt. Daarom telt alleen een test die aantoonbaar
faalt op de branch en slaagt op de basis: de app draait hem op beide.

**Status (22 nov. 2026).** Gebouwd: de eerste stap.

- AdversaryService (`internal/services/adversary.go`) start via CreateAgents (zoals een routine, 80) een
  wegwerp-worktree `break-<naam>-<tijd>` op een eigen branch vanaf de agent-branch; de frontend start er
  Claude Code in. De vaste Engelse opdracht noemt de gewijzigde bestanden, dat alleen nieuwe testbestanden
  mogen, en de grenzen van 25; alles gaat door `internal/redact`. De tegenspeler komt nooit in de wachtrij.
- Meldt hij done (of drukt de gebruiker op "Check now"), dan sorteert de app wat hij aanraakte: toegevoegde
  testbestanden (met inhoud bewaard), aangepaste bestaande tests (niet gecontroleerd) en al het andere
  (genegeerd). Voor Go draait ze de nieuwe tests (`go test -run` met hun namen, per pakket, zoals 76) in
  twee wegwerp-worktrees: op de branch en op het afsplitspunt, met alleen zijn testbestanden erbij.
- Alleen "found" als de test op de branch faalt (en niet door een compileerfout) en op de basis slaagt.
  Slaagt hij op de branch: "nothing found". Alle andere gevallen, ook andere talen, zijn "unverified".
- Daarna gaan de worktree, zijn branch en zijn terminal weg. De uitkomst (alleen in het geheugen) staat in
  het dossier onder "Try to break it", met de tests ter inzage.
- Bewust niet: controle van andere talen dan Go.

**Status (27 nov. 2026).** Na de vraag aan de gebruiker drie stappen gebouwd:

- De uitkomst wordt bewaard (`adversary_saved.go`, `results_store.go`: `.git/git-client-mx/results/adversary.json`) en overleeft
  een herstart. Hij hoort bij de tip van de agent-branch toen de ronde begon (`AdversaryState.Head`); `Current` zegt of de branch er nog
  op staat.
- `AdversaryService.Propose` zet de gevonden test als commit op `adversary/<naam>` (`git.Runner.CommitWithFiles`: een tijdelijke index,
  geen werkmap en geen echte index), vanaf die tip. Alleen bij "found" en bij bestanden die in hun geheel bewaard zijn.
- De poort (`queue_adversary_gate.go`): `Land` weigert met `queue_adversary` als de uitkomst "found" is voor precies de commit die de
  wachtrij zou landen; `LandAnyway` is de keuze van de gebruiker in het dossier (geen MCP-tool). Een uitkomst over een eerdere stand
  houdt niets tegen.

**Status (27 nov. 2026, andere talen).** `adversary_langs.go`: de controle draait ook JS/TS en PHP. Per ronde bepaalt `plan` een commando
per taal: Go (`go test -run` met de namen), JS/TS (het `test`-script van het package.json erboven, via dezelfde `scriptTest` als "Run these") en
PHP (PHPUnit). Meerdere talen in één ronde lopen samen (`&&`), en de uitkomst zegt hoeveel testbestanden niet te draaien waren (Python, of een
project zonder testscript). Een verse checkout heeft geen `node_modules` of `vendor`; de twee wegwerp-worktrees lenen ze daarom van de
worktree van de agent (`linkDirectory`: symlink, op Windows een junction via `mklink /J`). Ontbreken ze daar, dan is het "unverified" met de
vraag ze te installeren. De koppelingen gaan er altijd eerst uit met `os.Remove` en nooit `os.RemoveAll`, en pas dan de worktree: lukt dat niet,
dan blijft de worktree staan. Of de tests niet eens startten (syntaxfout, module niet gevonden, runner ontbreekt) herkent een regex per taal; zo'n
mislukking telt nooit als "found".

## 69. Mutatiecheck op nieuwe tests

**Probleem.** Agents schrijven tests die altijd slagen. De smells (21) vangen overgeslagen tests en
losgemaakte linters, maar niet een test die niets controleert.

**Idee.** Voor de nieuwe of gewijzigde tests in een branch: draai ze, draai ze opnieuw op een kopie
van de code waarin de logica is omgedraaid (een mutatie: `<` wordt `>=`, een `return x` wordt
`return 0`), en meld mutaties die de test overleven. Dat is een **mutation test**, beperkt tot de
regels die de branch veranderde.

**Sluit aan op.** De wachtrij heeft al een proef-merge en een testcommando per repository; de
mutaties draaien in dezelfde wegwerp-worktree.

**Eerste stap.** Eén soort mutatie (de vergelijkingsoperator op de gewijzigde regels), alleen voor
talen waarvoor het testcommando snel is. Meld "3 van 5 mutaties overleefden", met de regels.

**Risico.** Rekentijd. Daarom is het een aparte knop in het dossier en geen vaste poort, met een
limiet op het aantal mutaties.

**Status (22 nov. 2026).** Gebouwd: de eerste stap, als knop "Check the tests" in het merge-dossier.

- MutationService (`internal/services/mutation_check.go`, de zuivere delen in `mutation_sites.go`) leest
  met `git diff --unified=0` welke regels de branch toevoegde of veranderde (alleen productie-Go, geen
  `_test.go`, niets gegenereerd), vindt met go/parser de vergelijkingen op die regels en draait per
  mutatie `go test` voor het pakket in een wegwerp-worktree onder de trials-map. De mutatie is een
  tekstvervanging op de gevonden positie (`<` wordt `>=`, `==` wordt `!=`); de werkmap en de branch
  van de agent blijven onaangeroerd.
- Per pakket draaien de tests eerst zonder mutatie: falen ze al, of zijn er geen, dan zegt een mutatie
  niets en telt hij niet mee. Uitkomsten: killed, survived, not-compiling, timed-out, untested, failing.
  De uitslag is "N of M mutations survived" met M = killed + survived; de rest staat apart.
- Begrensd: standaard 10 mutaties per run (instelbaar tot 50), 2 minuten per mutatie, 20 minuten in
  totaal, afbreekbaar, en één run tegelijk per repository. Geen poort, niet in de wachtrij, geen Claude.
- Eerlijk in de UI: alleen Go (veranderde code in andere talen wordt genoemd, niet gemuteerd), en een
  overlevende mutatie bewijst niet altijd een slechte test (gelijkwaardige mutanten, dode code).
- Bewust niet: andere talen, en een poort of automatische run in de wachtrij.

**Status (26 nov. 2026).** Tweede stap: vier soorten mutaties en een keuze naar kans op overleven.

- Naast de omgedraaide vergelijking: `&&` wordt `||`, een geheel getal in een vergelijking schuift met 1
  (`n < 3` wordt `n < 4`, alleen gewone decimale getallen), en een `return` met één resultaat geeft de
  nulwaarde van het type (`false`, `0`, `""`, `nil`). Functies met meer resultaten, benoemde resultaten of
  een eigen type slaan we over: daar is de nulwaarde niet zeker.
- Zijn er meer plaatsen dan de limiet, dan kiest `pickMutations` niet de eerste N maar de plaatsen met de
  grootste kans ongemerkt te blijven (grens, dan `&&`/`||`, dan `return`, dan vergelijking), verspreid over
  bestanden en regels. Het gewicht is een rangorde uit ervaring, geen meting.
- Open: andere talen.

## 70. Een leesvolgorde voor grote diffs

**Probleem.** Een diff van 40 bestanden is geen verhaal. Je leest alfabetisch.

**Idee.** Claude krijgt de bestandenlijst met de diffstat en de commitberichten, en geeft een
volgorde terug: eerst de kern (wat de opdracht vroeg), dan de gevolgen, dan tests, dan
herformatteringen. Bij elk bestand staat één zin over *waarom het erbij zit*. Je vinkt bestanden af
als gelezen, en het dossier onthoudt dat per branch. Rondes (65, 66) laten alleen zien wat sinds je
laatste lezing veranderde.

**Sluit aan op.** `ReviewStaged` (6) voor de aanpak met Claude, en de bestandenlijst van Compare
(28).

**Eerste stap.** Zonder Claude: sorteren op een vaste regel (productiecode vóór tests vóór
lockfiles) en de vinkjes. Claude voor de zin per bestand daarna.

**Risico.** Een zin die niet klopt. Daarom toont elke zin de bestandsnaam en de diffstat ernaast, en
is hij hooguit een hulp: de diff zelf blijft het gezag.
**Status (21 nov. 2026).** Gebouwd: de eerste stap en de zin per bestand.

- ReadOrderService (`internal/services/read_order.go`) sorteert de bestanden van een branch in vaste
  volgorde: productiecode, tests, lockfiles, herformatteringen. De classificatie komt uit de scope van
  het dossier (lockfiles, herformattering) en de smells (`isTestFile`); binnen een groep op pad.
- Het vinkje "gelezen" staat lokaal in `<.git>/git-client-mx/read/<branch>.json` en bewaart de blob van
  de versie die je zag. Verandert een bestand in een volgende ronde, dan staat het weer ongelezen met de
  aantekening "changed since you read it". Het staat nooit in een commit.
- De lijst staat in het merge-dossier (sectie Reading order) en in Compare (weergave Reading order, als B
  een lokale branch is).
- De zin per bestand ("Why are these here?") gaat door de Prompt-bouwer van 72: met preview, doorstrepen
  en de bevestigingsinstelling. Claude krijgt de onderwerpen van de commits en per bestand de naam, de
  diffstat en een stuk van de diff. De app laat een zin weg bij een bestand dat niet in de diff zit of
  dat je doorstreepte. De zin staat naast de diffstat; de diff blijft het gezag.
- Bewust niet: een volgorde door Claude (de vaste regel volstaat), de opdracht van de agent in de prompt
  (alleen de commitonderwerpen), en een knop "alles gelezen".
