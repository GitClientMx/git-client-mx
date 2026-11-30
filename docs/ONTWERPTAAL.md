# Ontwerptaal: filosofie, layout, look and feel

Hoe Git Client MX eruitziet en waarom, sinds de dossiers (richting D, gebouwd op 22 nov. 2026).
Dit document is de maatstaf voor elk nieuw scherm en elke wijziging aan de interface. De precieze
opbouw van elk dossier staat in [ONTWERP-DOSSIERS.md](ONTWERP-DOSSIERS.md); hoe je bouwt en test
in [ONTWIKKELEN.md](ONTWIKKELEN.md).

De interface is Engels; dit document, de code-commentaren en de commits zijn Nederlands.

## Filosofie

**1. Taken, geen functies.** Wie de app opent, wil iets afmaken: een vraag van een agent
beantwoorden, een conflict oplossen, eigen werk committen, werk van een agent reviewen. De app
begint daarom bij *Your turn*, niet bij een lijst git-functies. Een scherm hoort bij een taak; de
functies van git zijn het gereedschap daaronder.

**2. Eén vorm voor elke taak.** Elk dossier heeft dezelfde vijf vlakken: wat en waar, de volgorde,
het materiaal, het bewijs en de beslissing. Wie één dossier kent, kent ze allemaal. Een nieuwe taak
krijgt geen nieuw soort scherm, maar een nieuw dossier in dezelfde vorm.

**3. Eerst het bewijs, dan de beslissing.** Wat tegenhoudt staat bovenaan het bewijs, wat
geruststelt daaronder. De knoppen die iets met de repository doen, staan op één plek: onderaan, in
de beslissing, met één hoofdactie. Elders in een dossier kijk, lees en kies je; alleen daar handel je.

**4. Zeg wat er gebeurt voordat het gebeurt.** Een knop zegt wat hij doet ("Commit to main",
"Restore these files", "Send answer"), en de zin ernaast wat er nog openstaat of wat de actie raakt
("Restoring can be undone like any other action", "Today’s version is kept"). Geen verrassingen na
de klik.

**5. Alles kan terug.** Undo, snapshots en verloren commits staan samen in *Get something back*.
Een gevaarlijke actie bewaart eerst de huidige stand. Daardoor kan de app zonder bevestigingsdialoog
voor elke kleinigheid: de vangst zit achteraf, niet vooraf.

**6. De agent is een collega, jij beslist.** Een agent die iets vraagt, krijgt een eigen dossier met
de vraag groot in beeld en antwoorden om te kiezen. Bij een review staat wat je de agent vroeg naast
wat hij deed. De app voert nooit zelf iets uit wat de gebruiker niet koos; de agent ook niet zonder
de goedkeuring in de app.

**7. Opzoeken is geen taak, maar wel altijd dichtbij.** Worktrees, Changes, History en Repository staan
altijd als tab in beeld; de rest (Branches, Search, …) staat onder *Look up* en opent als tab. Opzoeken
onderbreekt een taak niet: Dossiers is altijd één klik terug.

**8. Rustig.** Geen nieuwe kleuren per scherm, geen versiering. Kleur draagt betekenis (zie Tonen)
en staat nooit alleen: er is altijd een woord of icoon bij. Dichte informatie, maar met lucht
tussen de vlakken.

**9. Het oude blijft bereikbaar.** Een dossier vervangt een scherm pas als het alles kan wat dat
scherm kon. Tot die tijd linkt het dossier ernaartoe ("Line by line in Changes", "Open Lost &
found").

## Layout

### De shell

```
┌ repositorytabs ──────────────────────────────────────────────────────────────────────┐
├ top bar: Guide │ Repository ▾ │ Branch ▾ │ Fetch · Pull · Push          ⌘ ↶ ✦ ◐ ⚙   ┤
├ tabs: Dossiers 2 · History · Worktrees 3 · [Changes 9] · Look up ▾                   ┤
├ meldingen: sync-fout, stash, gezondheid, undo, lopende bewerking (alleen als nodig)   ┤
│                                                                        │             │
│  de weergave: de werkbak, een dossier, of een pagina uit Look up       │  Claude     │
│                                                                        │  (paneel)   │
├ terminals (alleen als er een terminal is) ─────────────────────────────┴─────────────┤
└ statusbalk: git-versie · pad · remote · auto-fetch · update                          ┘
```

- **Top bar**: de repository en branch als menu met label en waarde, synchroniseren, en rechts
  icoonknoppen (Ctrl K, undo, Claude, thema, instellingen). Hoogte 48 px, achtergrond `bg-subtle`.
- **Tabs**, in deze volgorde:
  1. **Dossiers**, met het aantal dossiers waar jij aan zet bent. Het eerste scherm na het openen,
     klonen, aanmaken of terugzetten van een repository (`core/start-view.ts`).
  2. **History** en **Worktrees** (met het aantal andere worktrees): altijd in beeld.
  3. De pagina waar je bent, als die geen dossier en geen vaste tab is (Changes met het aantal
     wijzigingen, Branches, Search, …). Verlaat je die, dan verdwijnt de tab weer.
  4. **Look up ▾**: een menu met Changes, Branches, Parked work, Search, Browse files, Compare,
     Lost & found, Command log en Get something back. Een keuze opent de pagina als tab
     (`features/lookup/lookups.ts`).
- **Meldingen** staan als smalle balk tussen de tabs en de weergave, en alleen als er iets is.
- **Claude** is een paneel rechts met een splitter; de **terminals** onderaan, ook met een splitter.

### De werkbak (`/dossiers`)

```
┌─────────────────────────────────────────────────────────────┬──────────────────┐
│ Your turn                                                   │ Look up          │
│ Ordered by how much other work is waiting on it             │ Branches         │
│ [?] api-docs needs an answer      ▮▮▯▯ Asks you · 2 of 4    │ Parked work 1    │
│ [⑂] Merging tide-cache into main  ▮▮▮ Finish · 3 of 3       │ Search           │
│ [◉] Review rate-limit             ▮▮▮▯▯ You review          │ Browse files     │
│ [●] Your work on main             ▮▮▯▯ Staged · 2 of 4      │ Compare          │
│ AGENTS WORKING · nothing to do yet                          │ ┄ Get something  │
│ ● timezone-fix  Fixing 2 failed tests             [Open]    │   back           │
└─────────────────────────────────────────────────────────────┴──────────────────┘
```

Links wat op jou wacht, in de volgorde van hoeveel ander werk erop wacht; daaronder de agents die
bezig zijn. Rechts een rustige lijst om op te zoeken en, gestippeld, *Get something back*. Een rij
is één knop: icoonvlak van de soort, titel, één regel uitleg, eventueel een waarschuwing, de stappen
als staafjes, en hoe lang het al zo is. Leeg: "Nothing needs you" met één zin over wat er loopt.

### Het dossier

```
┌───────────────────────────────────────────────────────────────────────────────┐
│ 1  ← Dossiers │ [icoon] Titel                          ● ─ ● ─ ◉ ─ ○          │
│                 branch → basis · omvang                (de stappen)           │
├────────────────┬────────────────────────────────────────────┬─────────────────┤
│ 2  Volgorde    │ 3  Materiaal                               │ 4  Bewijs       │
│ 280–300 px     │ de rest van de breedte                     │ 300–330 px      │
├────────────────┴────────────────────────────────────────────┴─────────────────┤
│ 5  wat er nog openstaat, in één zin          [rustig]  [tweede]  [HOOFDACTIE] │
└───────────────────────────────────────────────────────────────────────────────┘
```

Vijf soorten, elk met een eigen route en vaste stappen:

| Soort | Route | Stappen |
|---|---|---|
| Review | `/dossiers/review?worktree=<pad>` | Asked · Built · Tested · You review · Merged |
| Your work | `/dossiers/work` | Changed · Staged · Committed · Pushed |
| Conflict | `/dossiers/conflict` | Started · Resolve · Finish |
| Question | `/dossiers/question?worktree=<pad>` | Working · Asks you · Continues · You review |
| Get it back | `/dossiers/restore` | Find · Compare · Restore |

Regels die voor elk dossier gelden:

- Vlak 1 en 5 lopen over de hele breedte; 2, 3 en 4 zijn een rij met `flex-wrap`. Onder ongeveer
  1100 px komt het bewijs onder het materiaal, onder ongeveer 800 px ook de volgorde erboven.
- Niets is `position: sticky`, niets rekent met `100vh`; alleen het materiaal scrolt zelf.
- Een stap wordt nooit weggelaten: *done* (gevuld, vinkje), *current* (open cirkel in de
  accentkleur, vet label), *todo* (lege grijze cirkel), *skipped* (gestippeld, met een title waarom).
- De beslissing heeft hoogstens drie knoppen: rechts de hoofdactie (gevuld, accentkleur), links
  daarvan een gewone knop, daarvoor een rustige tekstknop (in rood als hij iets weggooit).
- Bouwstenen in `src/app/shared/dossier/`: `DossierLayout` (de vlakken als content projection:
  `[dossierOrder]`, `[dossierMaterial]`, `[dossierEvidence]`, `[dossierDecision]`),
  `DossierStepper`, `EvidenceCard`, `KIND_LOOK`. Wat een dossier toont, rekent een pure functie uit
  (`*-evidence.ts`, `dossier-list.ts`); de component vult alleen de vlakken.

### Het commitpaneel

Onder de bestandenlijst in Changes, en in vlak 2 van het Your work-dossier (canvas D6,
`features/changes/commit-panel`). Dezelfde regels als een dossier, klein:

- **Message**: de samenvatting met de ✦-knop van Claude in het veld, de toelichting, en één regel
  wie het schreef met *What is sent*. Een teller `23 / 50` (oranje boven 50, rood boven 72).
- **Into**: *New commit · Last commit · Earlier…* in plaats van losse knoppen voor amend, fixup
  en absorb. Last commit toont die commit en of hij al op een remote staat; Earlier… kiest tussen
  "Each line to where it came from" (absorb, standaard) en "All into one commit you pick" (fixup).
- **Before you commit**: een mogelijk geheim en de controle van Claude als bewijskaarten, wat
  tegenhoudt eerst. Een zeker geheim houdt de commit tegen; een voorbeeld in docs of tests niet.
- Onderaan één zin wat erin gaat, en één knop die zegt wat hij doet (*Commit to main*,
  *Amend 3f2a1c4*, *Show where they go…*). In het dossier staat die knop in de beslissing.

### De bestandenlijst

Boven het commitpaneel in Changes, en in vlak 2 van het Your work-dossier (canvas D7). Beide
gebruiken hetzelfde component, `features/changes/change-groups` (`<app-change-groups>`): de werkbalk
en de groepen, met de klassen `change-group` uit `styles/_change-groups.scss` voor eigen groepen
eronder (Submodules, LFS locks). In het dossier zonder *Park…*, want die staat in de beslissing.

- Een rustige werkbalk: *List / Tree* als twee icoonknoppen, één regel samenvatting
  ("12 files · 1 in the commit"), *Park…* (stash) en verversen.
- Groepen met een klein label en een teller: *Conflicts* (rood), *In the commit*, *Changes*. De
  knoppen *Unstage all*, *Discard all…* (rood bij hover) en *Stage all* (accent) zijn tekst met
  een icoon achter het kopje, zonder rand. Zit er niets in de commit, dan zegt een gestippeld vak
  wat je kunt doen.
- De soort wijziging is een gekleurd vlakje met de letter; een verwijderd bestand is doorgestreept.
  Deelt de hele boom één map, dan staat dat pad één keer boven de boom. Mappen tonen hun aantal.
- Terugdraaien en stagen verschijnen op de gekozen rij en bij hover; Enter of Spatie staget.
- Iconen in deze rustige knoppen volgen de kleur van hun knop, niet de kleur per icoon uit
  `styles/_icons.scss`.

Er is één bestandenlijst: `shared/files` (`<app-files>`, canvas D9), in Changes (via de wrapper
`features/changes/file-list`), Compare, History, Stash en Worktrees. Wat per plek verschilt is een
invoer, geen eigen markup: `view` (list, tree), `actions` (stage, unstage, none), `discardable`,
het contextmenu van een bestand en van een map (een template van de pagina), en `lines` per
bestand voor vijf staafjes rechts: groen erbij, rood eraf, de getallen in de tooltip. De backend
telt ze met dezelfde `git diff-tree --numstat` als de totalen (`CommitFile.lines`, nil bij een
binair bestand); Compare, History, Stash en Worktrees tonen ze. Changes niet: daar staan de
knoppen om te stagen. De leesvolgorde (`features/review/read-order`) blijft een eigen lijst.

### De diff

Eén component, `shared/diff/diff-panel`, op elke plek met een diff. De kop:

- Het pad met de map gedempt en de naam vet, met `+N −M` van de getoonde diff ernaast.
- Eén label in een pilletje voor waar de diff over gaat: *Staged*, `main...feature`, `3f2a1c4`.
- Rechts *Unified / Split* als schakelaar (`.view-switch`), *Whitespace* en *Structure* als rustige
  aan/uit-knoppen (`.quiet`, aan is zacht accent met een vinkje), en ⋯ met de acties van de pagina
  (History, Blame) en *Copy path*. Knoppen die alleen op één plek horen (een submodule bijwerken,
  een hotspot) komen via `[diffActions]` vóór de schakelaar.

Met *Structure* aan staat er onder de kop één regel over het bestand in beeld
(`shared/diff/structure-summary`): "12 lines came from other files; shown muted", met de rest van
de wijziging kort erachter ("elsewhere 2 files only moved"). Waar de blokken vandaan kwamen staat
pas onder *Show where*. Een melding is één regel met één actie, nooit een lijst die de diff
wegduwt.

`.view-switch` en `.quiet` staan in `styles/_controls.scss` en zijn voor de hele app.

### Compare

Canvas D8, `features/compare/compare-page`. Van boven naar onder:

- **De kop:** *From ⇄ To* als twee vakken met een klein kopje, en één zin over hoe ze zich
  verhouden ("feature has 2 commits main doesn't"), met daaronder de andere kant en waar ze
  splitsten (een link naar de merge-base). Rechts *What it adds / Every difference*
  (`A...B` of `A..B`), *Patch ▾* (kopiëren of opslaan) en verversen.
- **Links** de commits, inklapbaar met *Hide*: de twee kanten als schakelaar met hun aantal
  ("2 only on feature"), en een compacte lijst (onderwerp; hash en tijd). Een klik op een commit
  toont alleen zijn bestanden en diff, met een regel *Only commit abc1234 · Show all files*.
  Open in History staat in het rechtsklikmenu. Daaronder de bestanden (FILES, teller, `+ −`, List /
  Tree / Reading order).
- **Rechts** de diff.
- **Onderaan** wat je ermee kunt: *Merge into main…* als To iets toevoegt en From een lokale branch
  is, of *Delete feature…* als alles van To al in From zit. Altijd *Open in History*.

### History

Canvas D12, `features/history/history-page`. Eén balk boven de lijst, van links naar rechts: wat je
bekijkt, wat je zoekt, wat je vraagt.

- **Wat je bekijkt:** *Commits / Hotspots* als schakelaar, en bij Commits welke commits: de huidige
  branch of *All branches*.
- **Wat je zoekt:** één zoekveld voor de berichten, met *Filters* erin. Filters opent een paneel
  eronder met auteur, map of bestand, zoeken in de wijzigingen zelf (*Text / Regex*) en, als er
  agents zijn, de twee schakelaars voor agents. De knop telt wat er aan staat ("Filters · 2").
  Klik buiten het zoekveld of Escape sluit het paneel.
- **Wat aan staat** staat als chips onder de balk, elk met een kruisje, en *Clear all*. Zo zie je
  altijd waarom de lijst korter is, ook met het paneel dicht.
- **De stand** staat rechts van het zoekveld ("12 commits · no graph while filtered"); tijdens het
  zoeken in wijzigingen de tijd, de voortgang en *Stop*.
- **Wat je vraagt**, rechts: *Ask Claude* en *Explore ▾* (Who wrote what, Tour of the repository).

### Branches

Canvas D17, `features/branches` (`branch-rows.ts`). Eén regel per branch, waar hij ook staat:

- **De kop:** één zin ("main is the only branch with work of its own · 5 merged into main and can go ·
  origin is 11 commits behind main, codeberg 15"), *Branches / Tags* als schakelaar, filteren, en bij
  Branches *Clean up…* en *New branch…*, bij Tags *New tag…* en *Release…*.
- **Links** de branches in groepen naar wat ze zijn ten opzichte van de huidige branch (`BaseAhead` en
  `BaseBehind` uit de backend): *Current*, *In progress* (eigen werk dat er niet in zit) en *Merged into
  main* (kan weg). Een lokale branch en zijn remotes zijn één regel, met chips voor waar hij staat
  (`● here`, `origin · 11 to push`). Een branch van een agent krijgt *Agent*.
- **Rechts** de gekozen branch als dossier: *Where it lives* (hier en elke remote, met *Switch*, *Check
  out*, *Push* of *Push here too*), wat hij is ten opzichte van de huidige branch, zijn laatste commits,
  en een hoofdknop die past: *Push* bij de huidige, *Merge into…* bij werk in uitvoering, *Delete here and
  on origin…* bij een gemergede branch. De acties van vroeger staan onder ⋯ en in het rechtsklikmenu.
- **Tags:** bovenaan de laatste release met hoeveel commits er sindsdien zijn, en *Release…*; rechts de
  gekozen tag met *Details…*, *Browse files* en *Compare*.

### Outgoing

Canvas D16, `features/outgoing` en `SyncService.Outgoing`. Weten wat er met Push meegaat, voor je pusht:

- **Push in twee delen:** `Push | 9 ▾`. Het aantal opent een venster onder de knop: hoeveel commits naar
  welke upstream, de bestanden en regels, de nieuwste vijf commits, de controles als chips, en *Push 9
  commits* of *Review before pushing…*.
- **De pagina Outgoing** (`/outgoing`): een kop met één zin ("9 commits · 72 files · +6,125 −1,017 · by 1
  author, 1 by an agent · the oldest from 4 h ago"), *Open in Compare* en *Push*.
  - **Links** *In short* (Claude vertelt wat erin zit via het verhaal van een branch: je ziet wat er
    verstuurd wordt, en elke zin wijst naar zijn commits) en de commits per dag, met *Merge* en *Agent*.
    Een klik kiest tot waar *Push part of it* gaat; dubbelklikken opent de commit in History.
  - **In het midden** *Where it lands*: de mappen met een staaf +/−, de meest veranderde eerst; een klik
    toont de bestanden.
  - **Rechts** *Before you push*: fast-forward (of hoeveel de remote verder is), geheimen, binaire
    bestanden, hotspots, merges en agents, handtekeningen; en *Push part of it* (`git push <remote>
    <hash>:<branch>`).

### De command palette

Canvas D21, `features/palette/command-palette` en `commands.ts`. Ctrl K, overal:

- **Het veld** met rechts de wissel *All / Commands / Branches / Repositories* (Tab), met aantallen zodra je typt.
- **Leeg:** *Now* (pushen of pullen als de branch voor of achter loopt, en de eerste dossiers van *Your turn*), *Go to* (de
  weergaven als gewone regels, met wat ze tonen en hun toets) en *Recent* (de laatste vijf uit de palette, in localStorage).
- **Een regel:** een tegeltje in de kleur van de soort, de naam (bij typen de geraakte letters opgelicht) en één zin wat
  hij doet of hoe het ervoor staat; rechts de toetsen. Wat nu niet kan, zegt waarom in plaats van grijs te worden.
- **Niets gevonden:** commando's die er bijna zo heten (Damerau-Levenshtein), en zoeken in de bestanden of in History.
- **Onderaan** wat de gekozen regel doet, en de toetsen ↑ ↓, Enter, Tab en Esc.

### De pull-downs van de top bar

Canvas D22, `features/shell/branch-menu`, `repository-menu` en `panel.scss`. Twee panelen van 460 px, met een sneltoets
(Ctrl+B, Ctrl+O; `TopBarMenus`). Sneltoetsen staan nergens in de panelen; *All branches* is een knop. Het zoekveld staat onder de kaart:

- **Branch:** bovenaan de huidige branch als kaart (*You are here · 2 commits not on origin/main yet*; zonder eigen knop,
  want Pull en Push staan ernaast in de top bar). Daaronder één regel per branch, waar hij ook staat (`branchRows`, zoals Branches), met labels *here*, de
  remotes en *Agent*; groepen *In progress* en, ingeklapt tot één regel, *Merged into main*. Rechts wat Enter doet:
  *Switch*, *Check out* of *Open worktree*. Een naam die nog niet bestaat wordt *New branch …* (Ctrl+Enter).
- **Voor het wisselen** zegt de regel onderaan wat er met je wijzigingen gebeurt: ze komen mee, of de andere branch heeft
  een van je gewijzigde bestanden ook anders (Compare direct, HEAD tegen de branch) en git zou stoppen; dan *Stash and
  switch*.
- **Repository:** de open repository als kaart (map, branch, wat er gewijzigd is, worktrees; een kruisje om hem te
  sluiten), het zoekveld, de recente repositories met een lettertegel en hun map (zonder tijd). Een geplakt adres wordt
  *Clone …*, dat de kloondialoog ingevuld opent. Onderaan *Open folder*, *Clone* en *New*, met een icoon en zonder
  puntjes. Het zoekveld heet `.finder`: `.field` is globaal een kolom voor dialogen.

### De merge-wachtrij

Canvas D23, `features/worktrees/merge-queue` en `queue-card.ts`. Per branch een kaart die eerst zegt hoe het ging:

- **Het oordeel:** een tegel, een gekleurde rand (groen klaar, rood mislukt of conflict, blauw bezig, grijs wachtend) en
  een kop: *Ready to merge*, *Tests failed*, *Conflicts with main*, *Testing…*, *Waiting*. Daaronder één zin met waarom.
  Iets om naar te kijken maakt de kaart niet rood: *Ready to merge · 1 thing to look at*.
- **De controles:** één regel elk, in vaste volgorde: *Trial merge*, *Tests*, *Lowered the bar?*, *Claude's review*;
  met ✓, !, ✕ of – en de uitkomst. Het lange testcommando staat niet in beeld: de regel noemt de stappen
  (`testSteps`), *Output* toont het commando en de uitvoer. Smells en zware bevindingen gaan vanzelf open; bij een
  mislukte test de foutregels (`failureLines`) in een donker blok, *Full output* voor de rest.
- **De knoppen:** wat bij de stand past is blauw (*Merge into main*, of *Send to agent*), *Retry* ernaast; *Note…*,
  *Reject…* en *Remove* in ⋯. Rechts klein hoe lang de branch in de rij staat en hoe vaak de opdracht vanzelf ging.

### De nieuwe agent

Canvas D24, `features/worktrees/new-agent-dialog` met `new-agent-dialog.scss`. Een dialoog van 600 px in de beeldtaal van
de dossiers:

- **De kop:** een paarse tegel met ✦ (`--graph-4`), *New agent* en één zin: "Claude Code works on its own branch from
  main; your working folder stays as it is."
- **Vanuit een issue** (`issueInitial`) staat bovenaan een kaartje met de status (*Open*), *#78* en de titel, en *Open
  issue ↗* (de browser). De opdracht blijft zoals `issueTask` hem maakt.
- **De opdracht eerst**, als grootste veld (*Task · its first prompt*, "Ctrl + Enter creates the agent."); daaronder
  *Name* met een vaste `agent/` ervoor in mono, zodat je de branch ziet die het wordt.
- ***Kind of task* als chips**, één tegelijk aan of uit (`aria-pressed`), en *+ your own* dat een klein veldje opent; een
  eigen soort komt daarna als chip ernaast. De suggestie met aantallen staat eronder.
- **Attempts** als `.view-switch` 1 | 2 | 3, met bij meer dan één "Best of N: side by side in the cockpit, keep the best".
  Rechts *Start Claude Code* als drie radiokaarten met één regel uitleg; *In the app* is de standaard (was: een
  terminalvenster).
- **De voet:** links welke branch en map er komen, rechts *Cancel* en *Create agent* of *Create 3 agents*.

### Het startscherm

Canvas D25, `features/start/start-page` en `start-recent.ts`. Eén kolom van 600 px:

- **Bovenaan** een tegel, de naam en één zin; daaronder één veld zoals in het Repository-menu: het filtert de recente
  lijst, en een geplakt adres wordt *Clone …*.
- **Drie wegen naar binnen** als kaarten met één regel uitleg, zonder puntjes: *Open folder*, *Clone*, *New*.
  *Repository groups…* is een link bij *Recent*.
- **Recent:** een lettertegel per repository, de map en de tijd (*today 20:25*, *yesterday*, *24 Nov*); worktrees
  (`.claude\worktrees`, `.task`) onder hun repository; verdwenen mappen samen op één regel met *Forget them*; het
  kruisje pas bij aanwijzen.
- **Git** als statusregel onderaan; ontbreekt hij, dan bovenaan als waarschuwing met *Search again*, en de kaarten
  wachten.

### Groepen en Across

Canvas D26, `features/groups` (`group-view.ts`) en `features/across` (`across-view.ts`).

- **Repository groups:** links de groepen met elk één regel hoe ze erbij staan (`groupLine`), rechts de gekozen groep als
  dossier: één zin (`groupSentence`), de acties op één rij, *Rename…* en *Delete…* in ⋯. Elke repository met een lettertegel en
  labels voor zijn stand (`stateChips`); de stand komt van `AcrossService.Local`, alleen git, geen forge. Weghalen met een × bij
  aanwijzen, *Add repository* als laatste regel.
- **Across repositories:** een schakelaar voor wat je ziet (Open tabs, dan de groepen), vier vakken met de totalen, en één regel
  per repository in kolommen. Een nul is een streepje, onbekend een vraagteken; een regel met iets voor jou valt op en staat open
  met de requests en issues zelf.

### Git flow opzetten

Canvas D27, `features/branches/gitflow-dialog` en `gitflow-setup.ts`. Een dialoog van 560 px: kop met tegel en één zin, één
regel met hoe werk beweegt (met de eigen namen), de twee branches en zes voorvoegsels als velden (met of ze bestaan, en
*Reset to the usual*), de config-sleutels uitgelijnd en alleen op verzoek, en onderaan of er een branch gemaakt wordt. Een
naam die git niet wil of een voorvoegsel zonder "/" staat bij het veld; de knop wacht.

### Routines

Canvas D28, `features/worktrees/routines` en `routines-text.ts`. Het paneel *Routines* op Worktrees, op een grijs vlak met
witte kaarten:

- **Kaart:** een tegel, de naam, het ritme als label (*every day at 07:00*, *after every merge*, *only when you run it*) en de
  laatste run zoals `whenText` (D25: *today 18:58*, *22 Nov*, of *never ran*). Gepauzeerd vervaagt alleen de naam en de tegel,
  nooit de knoppen.
- **Rechts de stand** (`routineStand`): *idle*, *running*, *proposal waiting* met de branch eronder (dan staat er
  **Review in the queue** in plaats van *Run now*) of *paused* met de reden onder de naam.
- **Knoppen:** *Run now*, *Edit…*, *Pause* of *Resume*, en een rode prullenbak. De prullenbak is uit bij een open branch, met de
  reden als `title`, en vraagt eerst bevestiging; bij een ingebouwde routine staat er "You can add it back later."
- **Onderaan** *N built-in routine(s) removed · Add it back* (bij meer dan één per naam), alleen als er iets geschrapt is.
- **Kop:** *Open branches at most* als − N + en een teller; **+ Add routine** is blauw en heeft geen puntjes.

### Repository tour

Canvas D29, `features/history/repo-tour-dialog` en `tour-format.ts`. Een dialoog van 1040 px:

- **Kop:** tegel, titel en één zin (`tourSentence`): *694 commits in 12 months, all by X. Most of it in frontend/ and
  internal/, and they usually change together.* "All by" alleen als elke map één en dezelfde auteur heeft. Rechts het venster
  als schakelaar (`windowLabel`: *3 m* … *5 y*).
- **Links *Where the work was*:** elke map een regel met pijltje, naam, een balk naar de grootste map (`share`) met het getal
  erop, en wanneer. Daaronder alleen bij meer dan één auteur wie (*3 authors · most by Ann (12) · last by Bo*), en de hotspots
  als bestandslabels met een risicostip en **+** voor wat ermee verandert. Submappen springen in met een lichtere balk.
- **Rechts drie kaarten:** *In short* (Claude: *Summarize*, *Show what is sent*), *Changes together* (de bovenste vijf paren met
  een balk, dan *N more pairs*; een paar opent zijn nieuwste commit) en *ARCHITECTURE.md* met een stip en één regel
  (`mapLine`: geen kaart, bij, of *N commits behind*) en *Propose a map* / *Propose an update*; de diff verschijnt in de kaart.
- **Voet:** *Made today 15:46 at 97eb64f · nothing is sent anywhere unless you ask Claude* (`madeText`), dan *Refresh*,
  *Copy as Markdown* en *Close* (blauw; *Cancel* zolang er iets loopt).

### MCP endpoint en Audit log

Canvas D30, `features/settings` (`settings-page`, `audit-log`, `mcp-actions.ts`). Twee tabbladen onder Connections:

- **MCP endpoint** in witte kaarten. Bovenaan één regel: een schakelaar (`.switch`, uit `_controls.scss`; hij werkt meteen),
  een label *Listening* / *Off* / *Not listening* met het adres of de reden, de laatste aanroep, en rechts de poort met *Save*.
  Dan *Set up a client* met Claude Code en Claude Desktop als kaarten, elk één kopieerknop, en *Renew token* als link.
- **De acties** in vier groepen (`ACTION_GROUPS`: Your work, Branches and history, Remote and forge, Agents) in twee kolommen,
  met een schakelaar, de uitleg eronder en rechts hoe vaak de laatste week gevraagd (`usageText`; amber *asked N× while off*).
  De backend zegt per tool in welke groep hij valt (`EndpointStatus.groups`). *Read only* en *Allow all* (na bevestiging) in de
  kop; de groep van de assistent blijft staan. Dan *Agent notes* als kaart, en de tools ingeklapt onderaan.
- **Audit log** als eigen tabblad, met in de zijbalk *N off* als er deze week iets gevraagd werd dat uit stond
  (`offThisWeek`). Bovenaan de totalen per uitkomst als tegels, die ook het filter zijn; een gele balk met wat het vaakst
  tegen een uitgezette actie aanliep en *Turn on …* als die nog uit staat; zoeken, tool en client; en het log per dag
  (`dayLabel`), de uitkomst vooraan als gekleurd label en de fout of de uitgezette actie onder de regel.

### Het merge-dossier

Canvas D20, `features/worktrees/merge-dossier-dialog` met `dossier-check.ts`. De beslissing om een branch te mergen, in
één dialoog van 1080 px:

- **De kop:** "Merge agent/x into main?", één zin met wat er binnenkomt en hoe er gemerged wordt, en rechts de tellers
  (*1 problem · 1 to look at · 3 done · 4 not run*).
- **Links *Before you merge*:** elke controle is een `app-dossier-check`: één regel met teken, naam en uitkomst, en de knop
  op de regel als hij nog kan draaien. Eén tegelijk open (`DossierChecks`); een probleem gaat vanzelf open en staat
  bovenaan (`order`), een waarschuwing daarna. De details blijven in de pagina als ze dicht zijn. *Not run* is geen
  probleem: elke controle is een hint, de proef-merge van de wachtrij is de poort.
- **Rechts** kaarten: *What lands* (de commits, *Compare with previous round*), *Your review* (leesvolgorde, opmerkingen),
  *The agent* (wat hij meldde).
- **Onderaan** het bericht op één regel met *Edit*, het vinkje bij de grenzen, *Suggest with Claude*, *Cancel* en de knop
  die zegt wat er gebeurt: *Merge into main*, *Merge anyway* (rood, na het vinkje) of *Retest with this message*.

### Repository

Canvas D19, `features/repository/repository-page` en `repository-aside`, met `repository-runs.ts` en
`RepositoryActions`. De forge achter de remote, zonder de app te verlaten:

- **De kop:** de repository en de host, één zin ("main is green since 13:00 · 2 open issues · no open pull
  requests", of "main is red: CI failed on c1fa3b9"), een chip *✓ Token* of *Read-only · Add token…*, en rechts
  *Refresh*, *New issue…* en *New pull request…* (de hoofdknop).
- **CI per branch:** een strook met per branch en tag de workflows van zijn nieuwste commit; een klik kiest die commit.
- **Links** een wissel *Everything / Issues / Pull requests / Runs* met aantallen. Runs staan per commit: één regel
  met elke workflow als chip (de nieuwste run per workflow telt), een ring voor een mislukte commit, en *Only failed*.
- **Rechts** het gekozen ding als dossier: een issue (beschrijving vers van de forge, het aantal reacties, de commits
  die ernaar verwijzen; *New agent on #N…*, *Close issue…*, *Copy link*, *Copy as task*), een pull request (zijn
  branches en de runs daarop; *Compare*), of de runs van een commit (elke workflow met *Open the log*, en of een latere
  commit op dezelfde branch hem weer groen maakte; *Open the failed log*, *Show commit in History*, *Compare with …*).
- **Wat de forge niet toelaat** staat als kaartje onder de kop met de uitweg: *Add a token…*, *Try again*, of bij geen
  forge *Remotes…*.

### Search

Canvas D18, `features/search/search-page` en `search-preview`, met `FileSearchStore` en `SearchService.Files` en
`Context`. Tekst in de bestanden vinden, en meteen zien waar het staat:

- **De balk:** één veld dat zoekt terwijl je typt, met de opties erin als knopjes (*Aa*, *ab|* voor hele
  woorden, *.\** voor een reguliere expressie, en wissen); *In* voor mappen en patronen vanaf de root
  (`src/, *.ts`, met `!` iets erbuiten); en het bereik *This repository / All repositories ▾*.
  Daaronder één zin ("137 matches in 24 files") met knoppen per map bovenaan en per soort bestand: een
  klik houdt alleen die over. Rechts *Collapse files* en *Copy results*.
- **Links** de treffers per bestand: de naam voorop met een tegeltje voor de soort, de map als context,
  het echte aantal (`git grep -c`, ook voorbij de grenzen van de lijst). Per bestand eerst drie regels,
  dan *and N more in this file*; waar de lijst bij een grens ophield, *Search only this file*.
- **Rechts** de gekozen treffer in zijn bestand: tien regels ervoor en erna, wie de regel het laatst
  veranderde (`git blame -L`) of dat hij nog niet gecommit is, *Match 3 of 5 in this file* met ↑ ↓, en de
  acties *Open in Blame at line N* (de hoofdknop), *Show in Browse files*, *History of this file*,
  *Open in editor* (het echte bestand), *Copy path* en *Copy line*.
- **Toetsen:** ↑ ↓ door de treffers, Enter opent in Blame (of zoekt meteen als het typen nog niet
  stil was), Ctrl Enter in de editor, Esc wist het veld, Ctrl F zet de cursor terug in het veld.
- **Zonder zoekopdracht** *Recent* (zoekopdrachten waar je iets mee deed) en wat het veld kan; **zonder
  treffers** wat de zoekopdracht beperkte, met per beperking een knop die verruimt en opnieuw zoekt
  (*Clear In*, *Turn off Aa*, *Turn off whole words*, *All repositories*).

### Blame

Canvas D15, `features/blame/blame-page` en `blame-aside`. Opgezet zoals Browse files:

- **De kop:** één zin ("As of 8009ac2 on main · 17 lines from 3 commits by 1 author · last changed 4
  days ago"), *Color the lines by: Age / Commit / Author*, en rechts *Options ▾* (verplaatste regels
  volgen, en de commits uit `.git-blame-ignore-revs` overslaan; de knop zegt wat er anders staat),
  *Browse files* en *File history*.
- **De balk:** Back, het pad als links naar Browse files, bij Age een legenda Older → Newer, en zoeken
  (*Find, or :42 for a line*; Enter gaat naar de volgende treffer).
- **Links** de regels. Per blok een streep in de gekozen kleur, op de eerste regel de hash en het
  onderwerp van de commit (waarom), op de tweede wie en hoe lang geleden. Een klik op een blok of een
  regelnummer kiest die regel; de andere regels van dezelfde commit lichten op.
- **Rechts** zonder keuze *Who wrote this file* (de commits met hun regels, de auteurs als balk, wat
  van een agent kwam, de leeftijd); met een keuze de tabs *Commit* (de commit als dossier: *Show commit*,
  *Blame before this change*, ⋯, de vraag van de agent, waar zijn regels staan, het bericht) en *Line
  history* (`git log -L`, het paneel van vroeger).

### Browse files

Canvas D14, `features/browse/browse-page` en `browse-dossier`. Opgezet zoals de Command log:

- **De kop:** één zin over de commit ("As they are in the latest commit on main · '…' · 12 min ago"), de
  commit als knop met een menu (de nieuwste, kiezen in History, de hash kopiëren) en rechts *Tour of the
  repository*. Een oudere commit kleurt de kop amber, met "31 commits behind main" en *Back to the latest*.
  In History opent het menu op een commit (en op een bestand in de details) *Browse files* op die commit.
- **De balk:** Terug, Vooruit, Omhoog, het pad als links, en zoeken: *Filter this folder* of, bij een
  open bestand, *Find in this file* (de regels met een treffer kleuren).
- **In het midden** de map (naam, een chip *Warm* of *Hot* voor een hotspot, grootte) of het bestand.
- **Rechts** wat gekozen is als dossier: een bestand, een map, of zonder keuze de map zelf. De knoppen
  (*Open*, *Open in editor*, *Blame*, *History*; *Changes since then* als hoofdknop als het pad na deze
  commit veranderde) en ⋯ met *Restore this version…*, *Save a copy…*, *Story*, *Who wrote what*, en
  *Copy path / contents / link to this version*. Daaronder *Since this commit*, *Last changed*, een
  kaartje als het een hotspot is (of de heetste bestanden in een map), en de feiten.

### Command log

Canvas D13, `features/command-log/command-log-page`. Zien welk commando bij welke knop hoorde:

- **De kop:** één zin ("642 commands in this repository since 21:40 · 2 failed · 1 call to
  Claude"), *Everything / Changes / Failed · 2*, *deze repository / All repositories*, het zoekveld,
  de telling en *Clear log*.
- **Links** de aanroepen in momenten (`command-moments.ts`): wat binnen een seconde na elkaar draait
  hoort bij één druk op een knop, en heet naar wat het veranderde (Commit, Stage, Fetch, Ask Claude);
  alleen reads heet Refresh. Wat veranderde, mislukte of naar een model ging staat voluit op één
  regel (teken, commando met een grijze `git`, duur); de reads die lukten zijn één ingeklapte regel
  ("14 reads · log, diff-tree, show"). Kopiëren staat bij hover op de regel.
- **Rechts** het gekozen commando als klein dossier: het commando met Copy, waar het draaide, bij
  welk moment het hoort en wat voor aanroep het was; bij een fout *What git said* in rood, bij een
  model *Sent to Anthropic* (na het weghalen van geheimen); en wat er verder in dat moment draaide.

### Worktrees

Canvas D10 en D11, `features/worktrees/worktrees-page`. Opzoeken, maar wel in de vorm van de rest:

- **De kop:** één zin over alle worktrees ("5 worktrees · 1 needs you · 2 working · compared with
  main"), en rechts *Checks ▾*, *Queue task…* en *New agent…* (de hoofdknop). Checks bundelt wat de
  merge-wachtrij controleert (tests, auto-send, build together, boundaries), elk met zijn stand; de
  knop zegt wat er aan staat ("Checks: tests only").
- **Links** de worktrees in secties op wat ze van je vragen: *Needs you*, *Ready*, *Working*,
  *Other* (`worktree-sections.ts`). Een rij is een icoonvlak in de toon van de stand, de naam, één
  regel uitleg en hoogstens één chip; de rest staat in de title. Pogingen van één opdracht staan
  ingesprongen onder die opdracht.
- **Around the agents**, onderaan links: Merge queue, Task queue, Routines, Prompt library en
  Lessons, elk met zijn stand in een paar woorden. Een klik zet het bord rechts, op de plek van de
  agent; ze staan nooit meer boven de lijst.
- **Rechts** de gekozen worktree als dossier (`DossierLayout` zonder weg terug): de stappen van een
  review, links *You asked* (met *Use as template* en de tijdlijn van de prompts) en de bestanden,
  de diff, het bewijs (`review-evidence.ts`, plus grenzen en build together), en de beslissing met
  ⋯, *Continue in Claude Code ▾* en één hoofdactie die past bij de stand (Pick this one, Land,
  Send back, Merge into).

## Look and feel

### Kleur

Alle kleuren zijn tokens (`src/styles/_tokens.scss`), als custom properties (`var(--color-…)`).
Het thema volgt het systeem, of de keuze in de app (System, Light, Dark). Een scherm brengt geen
eigen kleuren mee.

| Token | Licht | Donker | Waarvoor |
|---|---|---|---|
| `bg` / `bg-subtle` / `bg-sunken` | `#ffffff` / `#f4f5f7` / `#eceef1` | `#18191c` / `#1f2024` / `#141517` | vlak, balken en zijkolommen, putjes en tellers |
| `text` / `text-muted` | `#1f2328` / `#636b76` | `#e3e5e8` / `#959ba5` | tekst, uitleg en labels |
| `border` | `#d9dce1` | `#2f3136` | elke lijn: 1 px |
| `accent` | `#2f6fde` | `#5a8ff0` | jouw actie, de huidige stap, selectie, links |
| `success` | `#1a7f37` | `#4cc36e` | geruststellend: tests groen, kan terug, review |
| `warning` | `#9a6700` | `#d9a53a` | let op: een vraag, een botsing op komst |
| `danger` | `#c9372c` | `#f0705f` | houdt tegen: conflict, kan niet meer terug, weggooien |

### Tonen

Een toon is een betekenis, geen versiering. Hij kleurt het icoonvlak van een dossier, het icoon van
een bewijskaart en een korte waarschuwing; nooit een heel vlak. De zachte achtergrond van een toon
is de tokenkleur met 10 % dekking: `color-mix(in srgb, var(--color-…) 10%, transparent)`.

| Toon | Betekenis | Dossier |
|---|---|---|
| danger | dit houdt tegen | Conflict (`merge`) |
| warning | dit vraagt je aandacht | Question (`message`) |
| success | dit kun je vertrouwen of afronden | Review (`eye`) |
| accent | dit is jouw werk, jouw volgende stap | Your work (`commit`) |
| muted | neutraal, achtergrond | Get it back (`undo`) |

Bewijs staat altijd in de volgorde danger, warning, accent, success, muted.

### Typografie

- Letter: de systeemletter (`system-ui`, Segoe UI op Windows). Monospace (`Cascadia Mono`,
  `JetBrains Mono`, Consolas) voor paden, hashes, branchnamen in code en diffs.
- Maten: 12 px (`sm`: uitleg, tellers), 13 px (`md`: de basis), 15 px (`lg`: titels in het
  materiaal), 20 px (`xl`: de kop van de werkbak).
- Gewicht: 400 voor tekst, 500 voor titels in een lijst, 600 voor koppen, de actieve tab en de
  huidige stap. Groepskoppen (zoals TODAY, IN THE COMMIT) in hoofdletters, 11 px, 600, met
  `letter-spacing: 0.06em`, in `text-muted`.

### Ruimte en vorm

- Ruimte in stappen van 4: 4, 8, 12, 16, 24, 32 px (`--space-1` … `--space-8`).
- Hoeken: 4 px (`radius-sm`) voor knoppen en velden, 6 px (`radius-md`) voor kaarten en lijsten;
  filterchips helemaal rond.
- Lijnen: 1 px `border`. Geen schaduwen, behalve voor wat boven alles zweeft: menu's en dialogen.
- Panelen en balken die naast elkaar staan, zijn even hoog (`--bar-height`, 2,75 rem), zodat de lijn
  eronder doorloopt.

### Onderdelen

- **Knoppen.** Primair: gevuld in de accentkleur, één per beslissing. Gewoon: lijn en achtergrond.
  Rustig: alleen tekst. Gevaarlijk: rustig, in rood, met `…` als er nog een vraag komt.
- **Icoonvlak.** 32–36 px, ronde hoeken, het icoon in de toon op de zachte achtergrond van die toon.
- **Bewijskaart.** Icoon in de toon, een kop van een paar woorden, één zin uitleg, hoogstens twee
  kleine knoppen.
- **Stappen.** Cirkels met een lijn ertussen; in de werkbak compact als staafjes met
  "Staged · 2 of 4".
- **Bestandstabs.** Een letter voor de soort wijziging (M, A, D, R) in de kleur van `.tone--*`, het
  pad in monospace, de gekozen tab onderstreept in de accentkleur.
- **Tabs.** Icoon, label, eventueel een teller in een grijs putje; actief is vet met een streep in
  de accentkleur.

### Beweging

Bijna geen. Wat verschijnt, verschijnt; hooguit een korte overgang bij hover. Alles werkt met
`prefers-reduced-motion: reduce`.

### Tekst

- Engels, kort, concreet, en een hoofdletter alleen aan het begin ("Get something back", niet
  "Get Something Back").
- Een knop is een werkwoord met het ding erbij: "Commit to main", "Restore these files",
  "Send answer". Een `…` betekent dat er nog een vraag of dialoog volgt.
- Tellen in woorden die je kunt lezen: "2 of 4 read", "3 files", "36 things can come back".
- Woorden van de gebruiker, niet die van git, waar dat kan: *Parked work* (stash), *Get something
  back* (reflog, undo, snapshots), *Your work* (de werkmap).
- Nooit de schuld bij de gebruiker; zeg wat er is en wat je kunt doen.

### Toegankelijkheid

- Echte knoppen en links; een icoonknop heeft een `aria-label` en een `title`.
- De stappen als lijst (`<ol aria-label="Progress">`), de huidige met `aria-current="step"`.
- Tekst minstens 4,5:1 tegen de achtergrond, in licht en donker.
- Kleur staat nooit alleen: elke toon heeft een icoon of woord erbij.
- Alles kan met het toetsenbord: Ctrl K voor alle commando's, de sneltoetsen in de handleiding
  (*Shortcuts*), Esc sluit wat zweeft.

## Bij een nieuw scherm

1. Is het een taak? Dan een dossier in de vijf vlakken, met vaste stappen en een plek in de werkbak.
2. Is het iets om op te zoeken? Dan een pagina in `LOOKUPS`; alleen als hij net zo vaak nodig is
   als Worktrees, Changes, History en Repository, een vaste tab.
3. Alleen tokens, alleen de tonen hierboven, de tekstregels hierboven.
4. Eerst dit document of ONTWERP-DOSSIERS.md aanpassen als het nieuwe scherm ervan afwijkt; daarna
   de code.
