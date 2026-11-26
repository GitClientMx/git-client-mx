# Git dieper: de diff, de graph en de conflicten leesbaarder maken

Hier staat wat bij git zelf hoort, met Claude waar dat helpt. Het zwaartepunt is **leesbaarheid van
agent-werk**: agents herstructureren veel, en een regel-diff laat dat zien als een bak rood en
groen.

## 84. Structurele diff

**Probleem.** Een agent verplaatst een functie naar een ander bestand en hernoemt hem. In de diff
staat 400 regels verwijderd en 400 toegevoegd. Eén hernoeming of herformattering verbergt een echte
wijziging van drie regels.

**Idee.** Naast de regel-diff een weergave **Structure**. Een parser (tree-sitter, per taal) leest
de oude en nieuwe versie, vergelijkt de boom en meldt: *functie `Foo` verplaatst van a.go naar
b.go*, *`bar` hernoemd naar `baz`*, *alleen herformattering*, en laat daarna alleen de echte
wijzigingen als diff zien. Bij een verplaatsing staan oud en nieuw naast elkaar met alleen de
verschillen gemarkeerd. Talen zonder parser vallen terug op de bekende diff, met de bestaande
woord-niveau-markering (8).

**Sluit aan op.** De diff-weergave en de woord-niveau-diff (8); de smells (21) die nu per regel
zoeken, zouden hiermee per functie kunnen werken; het kleuren van de boom-inhoud (53) heeft al een
eigen lichte lexer, maar dit is iets anders en vraagt echte parsers.

**Eerste stap.** Alleen **verplaatst bestand** en **alleen herformattering** herkennen, met git zelf
(`diff --color-moved`, `-w`), en dat als samenvatting boven de diff tonen. Geen parser nodig.

**Risico.** Een tree-sitter-afhankelijkheid in een app die licht wil blijven, en een parser per taal
die kan misgaan. De regel-diff blijft altijd beschikbaar; de structuurweergave is een toevoeging,
nooit de enige weergave.

**Status (22 nov. 2026).** De eerste stap is gebouwd, zonder parser: schakelaar **Structure** in de kop
van het diff-paneel (Changes, History en Compare; standaard uit, de regel-diff blijft volledig).
`StructureService` draait read-only drie git-aanroepen per bereik: `--raw -M -C` (bestanden die alleen
verplaatst zijn: R100 of C100 met gelijke modus), `--numstat` met en zonder `-w` (alleen witruimte) en
`--color-moved=blocks` met vaste kleuren, die we zelf parsen. Verplaatste blokken staan gedempt in de
diff; de herkomst noemen we alleen als de regels aan beide kanten precies gelijk zijn. Wat git niet
betrouwbaar herkent: blokken korter dan 20 letters en cijfers, een verplaatsing met andere inspringing,
een hernoeming met kleine wijziging (blijft gewoon in de diff), en nieuwe niet-gevolgde bestanden in
Changes. Witruimte is niet altijd opmaak: bestanden als Python, YAML, Makefile en Markdown tellen nooit als
"alleen herformattering". Nog open: hernoemde functies en per-functie-vergelijking (vragen een parser),
en samenvatting per commit in de lijst.

## 85. Is dit al binnen? (patch-id)

**Probleem.** Na een rebase, een squash of een cherry-pick staat dezelfde wijziging onder een andere
hash. "Is deze branch al gemerged?" geeft dan het verkeerde antwoord, en opruimen (47) kan twijfelen.

**Idee.** `git patch-id` en `git cherry` herkennen een wijziging aan haar inhoud. De app toont bij
branches en commits een label **already in main (same change)** als de patch-id er al staat, ook
onder een andere hash. In Historie krijgt een cherry-pick een link naar zijn tweeling. Bij een
backport (86) laat het zien in welke takken de wijziging al zit.

**Sluit aan op.** `branch_cleanup.go` (47) beslist nu op ancestors en op een pull-request-status;
`cherry` staat in de toegestane Claude-commando's (`policy.go`).

**Eerste stap.** `git cherry` bij Clean up branches: een branch waarvan alle commits "equivalent"
zijn, krijgt een groen vinkje en wordt veilig verwijderbaar.

**Risico.** Een squash-merge maakt één nieuwe patch-id uit meerdere commits; dat vindt `cherry` niet.
Dat wordt gezegd ("geen exacte gelijke, wel dezelfde bestanden") en voor squashes blijft het pull
request de bron (26).

**Status (21 nov. 2026).** De eerste stap is gebouwd. `CleanupPlan` (`branch_cleanup.go`) neemt een
branch op met reden `same-change` als `git cherry` al zijn commits als gelijkwaardig markeert en er geen
merge-commit in zit (cherry slaat merges over, dus daar zeggen we niets over). Zo'n branch is veilig
(`Safe`), met een groen vinkje en het label "already in main (same change)". Het bestaande gedrag
(voorouder, remote weg) is ongewijzigd, en een deels gekozen branch blijft onveilig. Bij een branch die
niet gelijkwaardig is maar waarvan de gewijzigde bestanden ook in de basis zijn gewijzigd, zegt de lijst
"No exact match; same files changed" (`SameFiles`): een aanwijzing voor een squash, nooit veilig; het
pull request blijft de bron. In Historie toont de Details-tab van een commit de tweeling
(`TwinService`, `commit-twins.ts`): kandidaten zijn commits met dezelfde auteur en auteursdatum, het
bewijs is de patch-id. Een commit die met een andere auteursdatum is herschreven vinden we dus niet.

**Status (26 nov. 2026).** Beide open punten zijn gebouwd. `BranchService.List` zet `SameChange` op een branch die niet gemerged is maar
waarvan elke commit die HEAD mist onder een andere hash in HEAD zit (dezelfde `sameChange` als bij Clean up; hoogstens 60 branches met elk
hoogstens 50 eigen commits per lijst, een fout geeft alleen geen label). De Branches-pagina zegt dan "already in main (same change)" in plaats
van "N commits ahead"; een branch waarvan niet elke plek (lokaal en remote) gelijk is, blijft "ahead". `BackportService.Check` noemt per commit in
`SameChangeIn` de takken (hoogstens 12, release-takken eerst, de gekozen doeltak niet) die de wijziging wel hebben maar niet de commit zelf; de
dialoog toont dat als "same change in release/1.3". Een squash-merge vindt dit niet, zoals gezegd.

## 86. Backports naar release-takken

**Probleem.** Een fix moet ook naar `release/1.4`. Je kiest commits, cherry-pickt, lost conflicten
op en draait de tests, per tak.

**Idee.** **Backport…** bij een commit of branch: kies een of meer doeltakken. De app maakt per tak
een wegwerp-worktree, cherry-pickt de commits, en meldt per tak: *schoon*, *conflict* (met de
merge-editor en Claude erbij, 5) of *tests falen*. Een schone tak krijgt een branch `backport/…`
die in de wachtrij kan, en na de merge is het via 85 zichtbaar dat de wijziging er staat.

**Sluit aan op.** Cherry-pick (3), de wachtrij (20), de mislukte picks (`failed_pick.go`) en
snapshots (30).

**Eerste stap.** Eén doeltak tegelijk, zonder tests. Meerdere takken en de testronde volgen.

**Risico.** Een backport die schoon pickt maar niet werkt omdat de tak verder af is. Daarom komt de
testronde voor de wachtrij, en blijft een backport een voorstel dat de gebruiker toetst.

**Status (22 nov. 2026).** De eerste stap is gebouwd, voor één doeltak en zonder tests
(`BackportService`, `backport.go`; in Historie "Backport to…" in het commitmenu, `backport-dialog.ts`).
De gebruiker kiest een doeltak (lokale branches, en remote branches die op een release lijken, zoals
`origin/release/1.4`, zonder lokale tegenhanger; release-takken bovenaan). De dialoog toont per commit of
de doeltak de wijziging al heeft (voorouder, of dezelfde patch-id via `git cherry`, 85) en in welke
branches de commit zelf zit. `Run` maakt een wegwerp-worktree onder de map van de proef-worktrees van de
wachtrij, met een nieuwe branch `backport/<doel>/<naam>` op de doeltak, en cherry-pickt met `-x`. Uitkomsten:
**clean** (de branch blijft, de worktree is weg), **conflict** (de bestanden worden genoemd; de poging
wordt afgebroken en alles opgeruimd) en **already** (niets gedaan). Een commit die al in de doeltak zit,
wordt overgeslagen en de rest gepickt. De doeltak en de werkmap van de gebruiker worden nooit aangeraakt.
Daarom geen snapshot: er is niets om terug te zetten. Wel een regel in Ongedaan maken (`UndoBackport`):
die verwijdert de branch, zolang hij nog op de commit van de backport staat.

Bewust nog niet: bij een conflict de merge-editor openen (de eenvoudigste goede variant is afbreken en
de bestanden noemen; de merge-editor werkt op een geopende repository, en de wegwerp-worktree is dan al
weg), de backport in de wachtrij zetten (de wachtrij voegt een worktree samen in de huidige branch van het
tabblad, dus de gebruiker zet de doeltak daarvoor zelf in een tab), meerdere doeltakken, de testronde, en
een actie in het dossier. De API neemt wel een reeks commits; de dialoog in Historie geeft er nu één.

**Status (22 nov. 2026, tweede stap).** Het conflictgeval en de reeks commits zijn gebouwd. De alinea hierboven over
"conflict: afbreken en opruimen" is daarmee achterhaald.

- *Conflict.* `Run` cherry-pickt nu als één reeks van git zelf (`cherry-pick -x a b c`, `CherryPickSequence`).
  Stopt git op een conflict, dan blijven de worktree (onder de trials-map, mapnaam `backport-<hex>`) en de branch
  bestaan, met de cherry-pick halverwege; het resultaat noemt `worktree`, `branch` en de bestanden. De dialoog
  biedt **Resolve in a new tab**: de worktree gaat als repository-tab open (`RepositoryService.Open`), waar de
  merge-editor en Claude (5) het conflict oplossen en de gewone Continue van de bewerkingsbalk de pick voortzet;
  git doet dan ook de rest van de reeks. Naast Resolve staat **Abort this backport**: de pick wordt afgebroken en
  de worktree en de branch gaan weg; staat de tab open, dan sluit de dialoog hem eerst. De doeltak en de werkmap
  van de gebruiker blijven onaangeroerd. Een pick die door eerdere commits leeg wordt, slaat de app over.
- *Afronden.* Is de pick klaar, dan toont de dialoog de backport als "ready" met **Finish backport**
  (`BackportService.Finish`): de worktree gaat weg, de branch blijft, en er komt een regel in Ongedaan maken
  (`UndoBackport`), net als bij een schone backport. Dat gaat alleen als er niets meer loopt en niets
  onopgeslagen staat. De gebruiker moet dus na het oplossen terug naar de dialoog (Backport to… in Historie).
- *Achtergebleven werk.* `Pending` zoekt de backport-worktrees van de repository (`git worktree list`, onder de
  trials-map, met een `backport/`-branch), ook na een herstart; de dialoog toont ze bij het openen, met Resolve,
  Finish of Abort/Clean up. De app verwijdert nooit iets uit zichzelf: `RemoveStaleTrials` laat een map
  `backport-…` met een werkende worktree staan, hoe oud ook (een lege map zonder worktree gaat wel weg).
  `Finish` en `Abort` nemen alleen een pad dat `Pending` noemt.
- *Reeks.* In Historie kiest Ctrl+klik een tweede commit; "Backport N commits to…" geeft alle commits tussen de twee
  in de lijst mee, de oudste eerst (`backportRange`), zonder merges; de dialoog meldt hoeveel merges
  zijn weggelaten en weigert meer dan 50. De reeks volgt de volgorde van de lijst, dus bij een vertakte
  geschiedenis kunnen er commits van een zijtak tussen zitten; de controle per commit (al in de doeltak?) toont het.

Bewust nog niet: de wachtrij, een actie in het dossier, en een
"Finish" rechtstreeks vanuit de tab van de worktree.

**Status (26 nov. 2026, derde stap).** Meerdere doeltakken en de testronde zijn gebouwd.

- *Meerdere takken.* `RunMany` doet dezelfde reeks naar hoogstens acht doeltakken, één voor één (elk met `Run`: een eigen worktree en een eigen
  branch `backport/<doel>/<naam>`). Een tak die mislukt (onbekende tak, een git-fout) zet de reden in `Error` van zijn uitslag; de rest gaat door.
  Een conflict blijft staan zoals bij één tak en komt via `Pending` terug in de dialoog, die nu alle takken van de poging toont. In de dialoog
  staat onder de doeltak "Also backport to" met een vinkje per andere tak.
- *Testronde.* Met `test` draait na elke schone backport het testcommando van de repository op de punt van de nieuwe branch
  (`MergeQueue.testCommit`, dus dezelfde omgeving, WSL-keuze en time-out als de proef-merge van de wachtrij). De uitslag staat in `Test`; kan er
  niet getest worden (WSL ontbreekt) dan zegt `TestError` waarom, en zonder testcommando blijft `Test` leeg en meldt de dialoog dat. De backport
  blijft in alle gevallen staan: een rode test is een uitslag, geen reden om de branch weg te halen. Een backport met een conflict wordt niet getest.
- *Nog open:* de wachtrij. Die voegt een agent-worktree samen in de huidige tak van het tabblad en landt met een fast-forward; een schone
  backport-branch heeft geen worktree meer en de doeltak staat meestal niet in een tab. Daar is een ontwerp voor nodig.

## 87. Een graph met agent-lanes

**Probleem.** De commit-graph toont takken, niet *wie* ze maakte of *waarom*. Bij vier parallelle
agents is dat de belangrijkste informatie.

**Idee.** De graph kleurt per agent (naam of opdracht uit de cockpit, 16), toont waar een branch
afsplitste, en laat de status (werkt, wacht, in de wachtrij, geland) als markering op de kop van de
tak zien. Een tak die een ketting (44) is, toont de ouder-kindlijn. Een klik op een tak opent het
dossier (24).

**Sluit aan op.** De graph in Historie, `agent_status.go` en `agent_chains.go`.

**Eerste stap.** Alleen de kleur en het label bij de kop van de branch, uit de bestaande agent-status.

**Risico.** Rommelige graph bij veel takken. De lanes zijn te filteren (alleen agents, alleen deze
keten), en de standaardweergave blijft zoals hij is.

**Status.** De eerste stap is gebouwd. De agent-worktrees en de wachtrij die de cockpit al laadt,
leveren per agent een label bij de kop van zijn branch (naam, stand: Working, Waiting, In the queue,
Landed, en bij een keten "on <ouder>") en een vaste kleur per naam voor de lijn van de branch tot waar
hij afsplitste. Een klik op het label opent het dossier, alleen om te lezen. De knoppen Agent lanes
(standaard aan, onthouden) en Only agents staan er alleen als er agent-worktrees zijn. Het
vervolg: een keuzelijst "Only one chain" laat alleen de commits van één keten zien (de graph is dan
verborgen, zoals bij Only agents), en een keten-kind krijgt op de commit waar hij afsplitste een
markering "↳ naam branches off here", als ouder-kindlijn. Een echte lijn tussen twee rijen is bewust
niet getekend: de graph is virtueel gescrold. Only agents verbergt de graph zelf.
De lijn volgt de eerste ouders over zoveel commits als de branch voorloopt op de basis, dus een branch
met merges van zijkanten kan iets te ver kleuren.

## 88. Merge-conflicten met intentie

**Probleem.** Een conflict toont twee kanten, zonder het *waarom*. Wie het oplost, moet raden wat
beide partijen wilden. Claude in de merge-editor (5) werkt nu met de tekst.

**Idee.** Boven elk conflict een regel per kant: *Ours (agent A, "vereenvoudig de API")* en *Theirs
(commit abc, "veld `x` toevoegen aan het antwoord")*. De bron is de intent-note van de commit (18),
de opdracht van de agent (43), of anders het commitbericht. Het voorstel van Claude krijgt die
intenties mee, zodat "welke van de twee wint?" een vraag over bedoelingen wordt, niet alleen over
tekst. Als de intenties elkaar uitsluiten, zegt Claude dat, in plaats van stil te kiezen.

**Sluit aan op.** `conflicts.go` en de merge-editor (5), `intent.go` (18), de prompts van de agents
(41).

**Eerste stap.** Alleen tonen: boven elk conflict de intent-regels, zonder Claude. Meegeven aan
Claude is een kleine uitbreiding van de prompt.

**Risico.** Een intent die ontbreekt (de agent riep `record_intent` niet aan). Dan staat er het
commitbericht, en als dat ook leeg is, niets: geen verzonnen tekst.

**Status (21 nov. 2026).** Eerste stap en prompt-uitbreiding gebouwd: de intentie per kant boven het conflict in de merge-editor (intent-note, anders opdracht van de Best-of-N-groep, anders commitbericht, anders niets) en mee in het voorstel van Claude via `internal/redact`, met de instructie te melden als de intenties elkaar uitsluiten. Open: de opdracht komt alleen uit Best-of-N-groepen (een losse agent-worktree heeft geen opgeslagen opdracht); bij een rebase staan de notes op de originele commits, dus "ons" valt daar terug op het commitbericht; er is geen aparte vlag voor uitsluitende intenties, alleen de uitleg van Claude.

**Status (26 nov. 2026, vervolg).** De drie open punten zijn af.

- *De opdracht van een losse agent.* `ConflictService.agentTask` kijkt eerst naar de Best-of-N-groep en dan naar de promptbibliotheek van 63: de nieuwste opdracht voor de branch (`KeepConflictPromptsIn`, gevoed door de instellingen). Een lege opdracht telt niet.
- *Rebase.* `git.Operation.OrigHead` en `Runner.RewrittenCommits` (`rebase-merge/rewritten-list`, `rebase-apply/rewritten`) geven bij een rebase de originele commit van elke commit die al opnieuw is gemaakt. "Ons" bestaat nu uit de commits die het bestand raakten sinds het afsplitspunt van de branch (net als bij een merge), en de note van het origineel gaat voor. Zonder afsplitspunt valt het terug op HEAD zelf.
- *De vlag.* `BlockResolution.IntentsExclude` komt uit het veld `intentsExclude` in het antwoord van Claude. `CompleteResolution` zet hem terug op onwaar als Claude niet de intenties van allebei de kanten kreeg (een kant "not known", of het stuk doorgestreept): wie een intentie niet las, kan haar niet tegenspreken. De merge-editor toont een waarschuwing boven het voorstel met de nummers van de conflicten, en markeert de uitleg van die conflicten.

Bewust niet: de intentie per hunk toewijzen met blame. De intentie hoort bij de commits die het bestand raakten, niet bij de regels van het conflict; de handleiding zegt dat.
