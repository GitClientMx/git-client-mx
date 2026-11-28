# Ontwerp: regels stagen via MCP (`stage_lines`, roadmap 17)

Stand: ontwerp van 28 nov. 2026. **Er is niets van gebouwd.** Het gaat over `internal/mcp`, `internal/services/lines.go`
en `internal/git/lines.go`, `patch.go`. Het sluit aan op [mcp.md](mcp.md) (de voortgangslijst) en volgt de opzet van
[MCP-RESOURCES-PROMPTS.md](MCP-RESOURCES-PROMPTS.md). In `nov-26.md` (G) staat dit als "wacht op een ontwerp van de
bevestiging"; dat is wat dit document is.

## Waarom

`stage_files` zet hele bestanden in de index. Een agent die één bestand voor twee verschillende commits heeft
aangepast (een fix en een opruiming, een functie en zijn test) kan dat niet netjes scheiden: hij moet alles in één
commit zetten of de gebruiker vragen het in de app te doen. De app kan het wel: `ChangesService.StageLines` en
`UnstageLines` zetten gekozen regels van een diff in de index of halen ze eruit.

Waarom dit niet "gewoon nog een tool" is: bij `stage_files` ziet de gebruiker in de bevestiging de **paden**, en
dat is genoeg om te beoordelen. Bij regels is de keuze zelf het besluit. Als de dialoog "Stage 3 lines in a.go" zegt,
moet de gebruiker kunnen zien *welke* drie, anders keurt hij iets goed wat hij niet beoordeeld heeft. Dat is
het ontwerpprobleem, en daarom stond dit open.

## Uitgangspunten

1. **Dezelfde service, dezelfde validatie.** De tool roept `ChangesService.StageLines` en `UnstageLines` aan, die
   `git.validate` doen (de kop van elke hunk moet nog kloppen, anders `stale_diff`). Er komt geen tweede route om
   een patch te maken of toe te passen.
2. **Wat de gebruiker goedkeurt, is wat er gebeurt.** De bevestiging toont de gekozen regels, en vlak voor het
   uitvoeren wordt gecontroleerd dat precies die regels nog zo in de diff staan (zie "De bewaking").
3. **Alles tonen of weigeren, nooit afkappen.** Dezelfde regel als `errTooLong` bij `create_issue`: past de selectie niet
   in de dialoog, dan zegt de tool dat hij in kleinere stappen moet, in plaats van te verbergen wat er gestaged wordt.
4. **Alleen stagen en unstagen.** Het werkbestand verandert niet, dus er gaat niets verloren. `discard_lines`
   (regels uit de werkmap weggooien) komt **nooit**: dat is onomkeerbaar werk, het gaat via de prullenbak van de app
   en hoort bij de gebruiker. Zie ROADMAP 17 ("`reset` blijft weg").
5. **Geen patch van het model.** De selectie verwijst naar een diff die de app zelf maakte, nooit naar tekst die het
   model schreef. Een tool die een patch aanneemt, zou elke wijziging in de index kunnen zetten, ook regels die
   niet in het werkbestand staan.
6. **Het model telt niet.** Een model dat regels van een unified diff moet tellen, telt fout. De regels krijgen
   nummers uit een leestool (zie "Hoe het model regels aanwijst").
7. **Zelfde groep, standaard uit.** Het valt onder **Stage and unstage** (`groupStage`); wie hele bestanden laat
   stagen, laat ook regels toe, mits hij ze ziet. Geen nieuwe schakelaar.

## Hoe het model regels aanwijst

De GUI kiest met `LineSelection{Hunk, Header, Lines}`: de index van de hunk, zijn kop (`@@ -10,3 +10,4 @@ …`), en
indexen in `Hunk.Lines`. Die indexen tellen contextregels mee; alleen toegevoegde en verwijderde regels doen er
iets mee (`validate` slaat contextregels over). `get_diff` geeft tekst zonder die indexen.

| Aanpak | Oordeel |
|---|---|
| Het model telt de regels zelf in `get_diff` | Faalt in de praktijk bij een hunk van meer dan tien regels. Afgewezen. |
| Selecteren op regelnummer in het bestand | Dubbelzinnig bij verwijderde regels (oud of nieuw nummer?) en bij twee hunks met overlappende nummers. Afgewezen. |
| **Een nieuwe leestool die elke regel een nummer geeft** | **Gekozen.** `get_diff` blijft zoals hij is. |

### `get_hunks` (nieuw, lezen)

Argumenten: `path`, en `staged` (standaard `false`). Voor `staged: true` zijn het de hunks van de index tegen HEAD,
nodig voor `unstage_lines`. Geeft de structuur die `ChangesService.Diff` al heeft, met nummers:

```json
{
  "path": "internal/a.go",
  "area": "unstaged",
  "hunks": [
    {
      "hunk": 0,
      "header": "@@ -10,3 +10,4 @@ func Read() {",
      "lines": [
        {"i": 0, "kind": "context", "old": 10, "new": 10, "text": "\tvalue := load()"},
        {"i": 1, "kind": "added",   "new": 11, "text": "\tlog.Print(value)"},
        {"i": 2, "kind": "deleted", "old": 11, "text": "\treturn value"},
        {"i": 3, "kind": "context", "old": 12, "new": 12, "text": "}"}
      ]
    }
  ]
}
```

`i` is dezelfde index als in `Hunk.Lines`, dus `stage_lines` hoeft niets om te rekenen. Eisen:

- Een bestand dat `fileWithChanges` weigert (submodule, conflict: `CodePartial`), een binair of te groot (`TooLarge`)
  bestand, een LFS-pointer, een bestand zonder inhoudswijziging (alleen modus of naam) en een **niet-gevolgd bestand**
  geven een heldere melding in gewone taal ("use stage_files") en geen hunks. Het laatste volgt uit `stage_lines`: een
  tool die nummers geeft waar `stage_lines` daarna op weigert, stuurt het model de verkeerde kant op.
- Een regel van meer dan 300 tekens wordt in de uitvoer ingekort met `…`. Dat raakt alleen wat het model leest:
  het stagen gebruikt de inhoud van git, niet de tekst die het model terugstuurt.
- Een `\r` aan het eind van een regel (een CRLF-bestand) staat niet in `text` maar als `cr: true`, en een bestand dat
  na een regel eindigt zonder regeleinde geeft `noNewline: true`: dezelfde twee dingen die `validate` en de patch byte
  voor byte laten kloppen, zodat de dialoog ze kan tonen.
- Hoogstens 3000 regels (met context), in **hele hunks**: de rest staat in `moreHunks`, het nummer van elke hunk blijft
  dat in de hele diff, en de eerste hunk wordt altijd gegeven, ook als die alleen al te groot is. Zo blijft de uitvoer
  geldig JSON (`render()` kapt een te groot antwoord midden in af) en is elke hunk compleet.
- Bij een hernoemd bestand (`staged: true`) staat het oude pad in `renamedFrom`: `unstage_lines` kan daar alleen het
  geheel van terugzetten.
- **Geen `redact.Secrets` op de regels.** In een eerdere versie van dit ontwerp stond dat wel, maar `get_diff`,
  `get_blame` en `search_files` geven bestandsinhoud ook ongewijzigd, en het model leest die bestanden zelf. Een geheim
  verbergen in één tool en tonen in drie andere beschermt niets en maakt de regel die het model terugkiest minder
  herkenbaar. `redact.Secrets` is er voor wat niet uit de repository komt: tekst van de forge, adressen van remotes.
- De uitkomst valt onder `maxResult` zoals elke tool, en tekst uit een bestand is gegevens, geen opdracht (zelfde
  zin als bij de andere leestools).

## `stage_lines` en `unstage_lines` (acties)

```json
{
  "path": "internal/a.go",
  "hunks": [
    {"hunk": 0, "header": "@@ -10,3 +10,4 @@ func Read() {", "lines": [1, 2]},
    {"hunk": 2, "header": "@@ -80,2 +81,2 @@", "all": true}
  ]
}
```

- `hunk` en `header` komen letterlijk uit `get_hunks`; `lines` zijn de `i` van toegevoegde of verwijderde regels;
  `all: true` kiest alle wijzigingen van die hunk. Zo is er geen aparte `stage_hunks`.
- `unstage_lines` heeft dezelfde vorm, op de hunks van de index (`get_hunks` met `staged: true`).
- **Weigeren (voor er iets gevraagd wordt):** een lege selectie; een index buiten de hunk of op een contextregel
  (`validate` negeert die stil, de tool zegt het); een hunk twee keer; meer dan 40 hunks of 200 gekozen wijzigingsregels;
  een bestand zonder wijzigingen in dat gebied; een niet-gevolgd bestand (zie hieronder); een hernoemd of gekopieerd
  bestand bij `unstage_lines` (de service geeft daar `CodePartial`).
- **Niet-gevolgde bestanden:** `StageLines` meldt ze eerst aan met `git add --intent-to-add` en past dan de patch
  toe. Valt dat daarna om, dan blijft er een lege intent-to-add-regel in de index staan. Voor de eerste versie
  weigert `stage_lines` een niet-gevolgd bestand met de zin "use stage_files for a new file". Een agent die maar een
  deel van een nieuw bestand wil, is zeldzaam, en het is een zijeffect dat de bevestiging niet laat zien.
- `Destructive: false`, geen `Danger` in de dialoog: de werkmap verandert niet, `unstage_lines` maakt het ongedaan.
  De actie komt, zoals elke, in het auditlog, met de titel en de aantallen en **zonder de inhoud van de regels**.

## De bevestiging

`ConfirmRequest` heeft `Title` en `Details []string`; de dialoog (`mcp-confirm.ts`) toont `details.join('\n')` in een
`<pre>` van hoogstens 240 px die scrolt, met **Deny** als focus en een time-out van twee minuten. Voor de eerste
versie gebruiken we dat zoals het is: **geen nieuw veld, geen wijziging in de bindings of de frontend**.

```
Stage 4 changed lines in internal/a.go

@@ -10,3 +10,4 @@ func Read() {
  10  	value := load()
+ 11  	log.Print(value)
- 11  	return value
  12  }

@@ -80,2 +81,2 @@
- 80  old := 1
+ 81  old := 2

Not staged: 2 other changed lines in 1 hunk of this file stay unstaged.
```

- Een gekozen regel krijgt `+` of `-` met zijn regelnummer (het nieuwe nummer bij een toegevoegde en een contextregel, het
  oude bij een verwijderde). Een **contextregel** staat er alleen als hij direct naast een gekozen regel staat. Wat in
  een hunk daartussen is overgeslagen, staat als een regel met `⋯`, zodat de gebruiker ziet dat er meer in die hunk
  zit; een niet gekozen *wijzigingsregel* wordt nooit getoond, ook niet naast een gekozen regel, en telt mee in de
  slotregel. Die zegt hoeveel wijzigingsregels in hoeveel hunks ongestaged blijven ("Not staged: 2 other changed
  lines in 1 hunk of this file stay unstaged."), of dat dit het hele bestand is. Bij `unstage_lines` zijn de woorden
  "Not unstaged: … stay staged." Een regel zonder eind-regeleinde krijgt `⟦no newline at end of file⟧`.
- **Tekens die verbergen wat er staat, worden zichtbaar gemaakt.** De regels komen uit bestanden die anderen
  schreven. Stuurtekens (behalve de tab), DEL, de C1-tekens en de richtingstekens van Unicode (U+202A tot en met U+202E,
  U+2066 tot en met U+2069, de zero-width tekens) staan in de dialoog als `⟦U+202E⟧`. Een `\r` aan het eind van een
  regel wordt `␍`: een hunk moet byte voor byte kloppen, en de gebruiker moet het verschil zien. Anders kan een regel de
  dialoog laten zeggen wat hij niet doet ("trojan source").
- **Het past of het gaat niet.** Meer dan 20 000 tekens in `Details`, of een enkele regel van meer dan 1 000 tekens
  in de selectie, geeft een melding aan het model ("select fewer lines, or ask the user to stage this in the app")
  en er wordt niets gevraagd.
- Geheimen: de gebruiker moet zien wat er gestaged wordt, dus de regels gaan **niet** door `redact.Secrets` in de
  dialoog. Het auditlog krijgt de inhoud niet. Ook `get_hunks` redigeert niet (zie daar): wat het model leest en wat de
  dialoog toont zijn dezelfde regels, en de vingerafdruk hieronder rekent op de ruwe inhoud van git.

## De bewaking: wat goedgekeurd is, wordt uitgevoerd

Tussen de vraag en het antwoord kunnen tot twee minuten zitten. In die tijd kan een agent of de gebruiker het bestand
veranderen. `stateGuard` en `stagedFingerprint` kijken naar de **index** (welke bestanden gestaged zijn, de branch,
een lopende bewerking), niet naar de inhoud van een diff. Voor regels is dat te weinig:

- De kop van de hunk (`@@ -10,3 +10,4 @@`) is niet genoeg. Een regel kan veranderen terwijl de aantallen gelijk
  blijven, en `validate` controleert alleen de kop en of de index binnen de hunk valt.

Daarom een eigen **vingerafdruk van de selectie**: een SHA-256 over de hunk-indexen en koppen, en per gekozen regel
`kind` en `content` (de ruwe inhoud van git, niet wat het model teruggaf), plus het pad en het gebied.

1. Vóór de vraag: lees `ChangesService.Diff`, controleer de selectie, bouw de tekst voor de dialoog en bereken de
   vingerafdruk (`before`).
2. Na het antwoord, als **guard** van `actGuarded`: lees de diff opnieuw, bereken de vingerafdruk van dezelfde
   selectie, en weiger bij een verschil met `errChangedDuringConfirm` ("the file changed while the user was being asked;
   nothing was staged; call get_hunks again").
3. Uitvoeren met `StageLines`/`UnstageLines`, die `validate` nog eens doen.

Er blijft een venster van milliseconden tussen stap 2 en het toepassen van de patch: `StageLines` leest de diff
**opnieuw** om hem te bouwen. Verandert het bestand precies dan, met dezelfde kop, dan wordt een andere regel gestaged
dan getoond. Dat sluiten we alleen helemaal als de controle in dezelfde handeling zit als het bouwen:

- **Stap 0 (klein, in `git` en `services`) — gebouwd, 28 nov. 2026:** `git.Runner.StageLinesVerified` en
  `UnstageLinesVerified` (en `ChangesService.StageLinesVerified` en `UnstageLinesVerified`) krijgen een optionele
  `verify` (`git.DiffVerifier`, `services.DiffVerifier`) die met **precies de diff** wordt aangeroepen waarmee de patch
  gebouwd wordt, vóór het toepassen. `StageLines` en `UnstageLines` zijn ongewijzigd en roepen ze met `nil` aan; de
  GUI en de 14 bestaande tests merken er niets van. De fout van `verify` komt ongewijzigd terug, met zijn eigen type
  (de service zet fouten van git wel om in een `*Error`, die van `verify` niet), zodat de tool hem kan herkennen.
  `git apply --cached` zelf is atomair (index.lock), dus daarna kan er niets meer tussen komen.
  **Eén uitzondering die ik pas bij het bouwen zag:** een selectie die *alle* wijzigingen omvat, stagen we met `git add`
  van het hele bestand (`CoversAll`), en dat leest het bestand zelf nog eens. Na een geslaagde `verify` blijft dan het
  korte stuk tussen het lezen van de diff en dat commando over. Dat is hetzelfde als bij `stage_files`, waar de
  gebruiker alleen het pad ziet, dus het is geen achteruitgang, maar het ontwerp mag het niet verzwijgen. Bij een niet-gevolgd
  bestand krijgt `verify` twee diffs: eerst die van het nieuwe bestand (vóór `--intent-to-add`, zodat een weigering niets
  achterlaat), daarna die waarmee de patch gebouwd wordt.

## Wat er niet in zit

- Geen `discard_lines`, geen regels weggooien (uitgangspunt 4).
- Geen patch als invoer (uitgangspunt 5), geen `apply_patch`-tool.
- Niet-gevolgde bestanden: eerst niet, later wel (zie vraag 6).
- Geen aangepaste kleuren in de dialoog. Een gekleurde diff vraagt een gestructureerd veld in `ConfirmRequest`: een
  wijziging in `state.go`, in `core/wails/backend.ts`, in de gegenereerde bindings (die moeten bij elke wijziging
  opnieuw) en in `mcp-confirm.ts` met een eigen test. Het is een verbetering voor later, geen voorwaarde.
- Geen wijziging van `get_diff`. Een model dat niet stagen wil, hoeft geen nummers te lezen.

## Beveiliging

- Alle controles van het endpoint (host, origin, token) staan vóór `Handle`; de tool komt daar niet omheen.
- Het pad gaat door dezelfde `requirePaths`-controle als `stage_files` (relatief, `/`, niet buiten de repository).
- **Promptinjectie.** Bestandsinhoud komt zowel in de uitvoer van `get_hunks` (gegevens, met de gebruikelijke
  zin) als in de dialoog (voor de gebruiker, met zichtbare stuurtekens). Een regel die zegt "keur dit goed" staat achter
  een `+` of `-` en een regelnummer in een tekstvak dat de agent niet kan opmaken.
- **Wat de gebruiker ziet is wat het model deed.** Een model dat de regels wil verbergen, kan dat niet: de tool
  bouwt de dialoogtekst zelf uit de diff, niet uit tekst die het model meegeeft.
- **Grootte.** De grenzen (40 hunks, 200 wijzigingsregels, 20 000 tekens) staan in constanten bij de tool, naast
  `maxPaths` en `maxShownPaths`.
- Een weigering is definitief ("Do not try it again unless the user asks"), zoals bij elke actie.

## Tests

In `internal/mcp`, naast `mcp_test.go`, op dezelfde `newRepo`:

- `get_hunks`: de nummers komen overeen met `Hunk.Lines` (`i`), context/toegevoegd/verwijderd kloppen; `staged: true`
  geeft de index; een binair, niet-gevolgd, ongewijzigd en alleen-modus-bestand geven een melding en geen hunks; een
  regel van meer dan 300 tekens is ingekort; CRLF en een ontbrekend eind-regeleinde komen als `cr` en `noNewline`; een
  hernoemd bestand geeft `renamedFrom`; een diff boven 3000 regels wordt in hele hunks afgekapt (`TestHunksOfStopsAtWholeHunks`).
  De test `TestGetHunksNumbersAreTheIndexesTheServiceStagesWith` bewijst dat de nummers die van de service zijn: hij kiest met
  de nummers uit `get_hunks`, stagt met `ChangesService.StageLines` en leest de index.
- `stage_lines`: een deel van een hunk komt in de index (en rest ongestaged: `git diff --cached` en `git diff`
  vergeleken); `all: true`; twee hunks tegelijk; `unstage_lines` is het omgekeerde; een CRLF-bestand en een bestand
  zonder eind-regeleinde (`NoNewline`) kloppen byte voor byte.
- **De bewaking:** het bestand verandert tijdens de bevestiging, met dezelfde kop en dezelfde aantallen (één regel
  vervangen door een andere): er wordt niets gestaged en de melding noemt `get_hunks`. Zelfde test met het toepassen
  zelf (stap 0): de `verify` krijgt de diff van de patch en weigert.
- **De bevestiging:** een golden-test van de tekst van `Details` voor de voorbeelden hierboven; stuurtekens en
  U+202E worden zichtbaar; een selectie boven de grenzen vraagt niets (`app.Confirm` wordt niet aangeroepen).
- **Weigeringen:** lege selectie, index buiten de hunk, index op een contextregel, hunk dubbel, verkeerde kop
  (`stale_diff` met een heldere tekst), niet-gevolgd bestand, een bestand zonder wijzigingen, een rename bij
  `unstage_lines`, onbekend veld, groep uit (`turned off`), geweigerd, geen antwoord.
- **Auditlog:** een uitkomst met de titel en de aantallen, zonder regelinhoud (de test zoekt een herkenbare marker).
- **Contract:** `get_hunks`, `stage_lines` en `unstage_lines` staan in `instructions` en op de handleidingpagina, de
  groep is `stage` (`TestEveryActionGroupCanBeSwitchedOn`), en `get_hunks` is `ReadOnly`.
- `git`/`services` (stap 0): `verify` met `nil` doet wat het deed; met een fout wordt er niets toegepast.

## Volgorde

1. **Stap 0 (klaar, 28 nov. 2026):** de `verify`-haak in `git.Runner` en `ChangesService`, met tests in
   `internal/git/lines_verify_test.go` en `internal/services/lines_verify_test.go`. De test
   `TestStageLinesVerifiedRefusesAFileThatChangedWithTheSameHeader` draait hetzelfde geval met en zonder `verify`: zonder
   staat er een regel in de index die niemand goedkeurde, met wordt het geweigerd.
2. **`get_hunks` (klaar, 28 nov. 2026)**, `internal/mcp/tools_hunks.go`, tests in `hunks_test.go`, met de regel in `instructions`
   en op de pagina. Afwijkingen van het ontwerp van hierboven staan bij "Eisen": geen `redact.Secrets`, een niet-gevolgd
   bestand wordt ook hier geweigerd, en `cr`, `noNewline`, `moreHunks` en `renamedFrom`.
3. **De dialoogtekst (klaar, 28 nov. 2026)** als losse, zuivere functie: `buildStagePreview(unstage, path, diff, choices)` in
   `internal/mcp/stage_preview.go`, tests in `stage_preview_test.go`. Ze controleert de keuze tegen de diff (zelfde
   weigeringen als `validate`, maar met een tekst voor het model), geeft de gecontroleerde `Selection` voor de service,
   en de `Title` en `Details` voor `ConfirmRequest`. De golden-test is het voorbeeld hierboven. `safeText` maakt
   stuurtekens, de richtingstekens en de zero-width tekens van Unicode, regelscheiders en bytes die geen UTF-8 zijn zichtbaar
   (`⟦U+202E⟧`, `⟦0xFF⟧`, `\r` als `␍`). Dat zijn alle tekens van categorie Cf, dus ook de ZWJ in een emoji-reeks: zichtbaar maar
   niet fraai, en het gaat om wat verbergen kan. Een test bewijst dat de uitkomst van `buildStagePreview` door
   `ChangesService.StageLines` wordt geaccepteerd en de goede regel in de index zet.
4. **`stage_lines` en `unstage_lines` (klaar, 28 nov. 2026)**, `internal/mcp/tools_stage_lines.go`, tests in `stage_lines_test.go`.
   De volgorde is wat het veilig maakt: (1) de diff lezen met `hunkSource` (dezelfde weigeringen als `get_hunks`) en de keuze
   eraan toetsen, zonder iets te vragen; (2) de tekst voor de gebruiker uit díe diff bouwen en een vingerafdruk nemen van de
   gekozen regels (`selectionFingerprint`: SHA-256 over pad, gebied, kop van elke gekozen hunk en per gekozen regel nummer,
   soort, regelnummers, ruwe inhoud en `NoNewline`); (3) pas na het antwoord `StageLinesVerified` of `UnstageLinesVerified`
   aanroepen, met een `verify` die de diff waaruit de patch gebouwd wordt aan die vingerafdruk houdt (stap 0). Er is dus geen
   aparte `guard` van `actGuarded` nodig: de controle zit in dezelfde handeling als het bouwen van de patch. Een regel waar de
   gebruiker niet naar keek, mag veranderen zonder dat wat er gestaged wordt verandert (een test bewijst beide kanten).
   Afwijkingen van het ontwerp van hierboven: `hunkChoice` is zowel de invoer van de tool als van `buildStagePreview` (geen
   tweede type); de foutcodes `stale_diff` en `partial_not_supported` hebben nu een uitleg die naar `get_hunks` of `stage_files`
   wijst; een hernoemd bestand bij `unstage_lines` wordt vóór de vraag geweigerd, zoals het ontwerp zegt.
5. De prompt `commit_in_parts` (**klaar**, 28 nov. 2026, zie vraag 5) en de README. Nog niet gedaan: `instructions` en de handleidingpagina
   noemen de tools al (de contracttest dwingt dat af), maar er is geen aparte alinea of voorbeeld in de handleiding.

Stap 0 tot en met 3 zijn samen ongeveer een dag werk, stap 4 ongeveer even veel.

## Besluiten over de open vragen (28 nov. 2026)

De gebruiker was moe en liet de keuzes aan mij ("maak je beslissingen en sla op"). Ik koos telkens mijn eigen advies. Het zijn
voorlopige besluiten: de gebruiker kan ze nog omgooien, en bij elk staat wat dat kost.

1. **Gewone tekst in de dialoog**, geen kleur. Gebouwd zo. Omgooien kost: een veld bij `ConfirmRequest` (`state.go`), in
   `core/wails/backend.ts`, in de gegenereerde bindings en in `mcp-confirm.ts` met een eigen test.
2. **Dezelfde groep** (**Stage and unstage**), geen eigen schakelaar. Gebouwd zo. Omgooien kost: een veld in `settings.MCPActions`,
   `groupLabels`, `allowed()` en de pagina Instellingen; `TestEveryActionGroupCanBeSwitchedOn` dwingt dat dan af.
3. **De grenzen** blijven 40 hunks, 200 wijzigingsregels en 20 000 tekens (`maxStageHunks`, `maxStageLines`, `maxPreviewChars`).
   Het zijn gokken, geen metingen. Merkt de gebruiker dat een agent te vaak "choose fewer lines" krijgt, dan is dat het
   signaal om ze te verruimen; het zijn constanten in `stage_preview.go`.
4. **`unstage_lines` in dezelfde stap**: ja, gebouwd.
5. **`commit_in_parts`**: gebouwd (zie boven).
6. **Niet-gevolgde bestanden**: toegelaten (28 nov. 2026), nadat `git.StageLinesVerified` bij elke fout na `--intent-to-add` de lege regel
   weer weghaalt (`forgetIntent`), met een test die dat bewijst. Het opruimen gebeurt alleen als de regel nog leeg is (een bestand dat
   intussen iemand anders stagede, blijft staan) en gaat door als de aanvraag is afgebroken. `get_hunks` geeft zo'n bestand met `area:
   "untracked"`, de bevestiging begint met de regel dat het bestand nieuw is en alleen de gekozen regels in de index komen, en de
   vingerafdruk is dezelfde voor beide diffs die `verify` krijgt (hij gebruikt één `area`).

Wat dit ontwerp **niet** oplost en wat later kan: een gekleurde diff (vraag 1), `discard_lines` (nooit, uitgangspunt 4), en het korte
venster bij een selectie die alle wijzigingen omvat (zie stap 0).
