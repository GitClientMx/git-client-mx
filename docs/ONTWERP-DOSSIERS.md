# Ontwerp: elke taak is een dossier

Richting D uit de ontwerpronde van 22 nov. 2026 (canvas "Git Client MX – alternatieve ontwerpen",
rijen *D* en *D uitgewerkt*). Dit document legt de layouts vast en is de maatstaf bij het bouwen:
wijkt de code ervan af, dan past eerst dit document aan, daarna de code.

De filosofie, de layout van de hele app en de look and feel (kleur, tonen, letter, ruimte, tekst)
staan in [ONTWERPTAAL.md](ONTWERPTAAL.md).

De interface blijft Engels; dit document, de code-commentaren en de commits zijn Nederlands, zoals
de rest van de repository (zie [ONTWIKKELEN.md](ONTWIKKELEN.md)).

## Waarom

De app heeft inmiddels een scherm per git-functie: acht tabs (Changes, History, Branches, Stashes,
Worktrees, Lost & found, Search, Browse files), plus Compare, Blame, Command log en Settings als
route, en daarbovenop dialogen en balken voor het merge-dossier, de merge-editor, de rebase-editor,
bisect, undo, de wachtrij, routines, lessen en de promptbibliotheek. Wie iets wil afmaken, moet eerst
weten in welk scherm dat woont.

Een dossier draait dat om. Er is één vorm, voor elke taak dezelfde, en die beantwoordt steeds vijf
vragen: wat is dit en hoe ver is het, wat loop ik door, waar kijk ik nu naar, wat is het bewijs, en
wat beslis ik. Een dossier hoort bij een **taak** (een agent die iets vraagt, een conflict, eigen
werk dat nog niet gecommit is), niet bij een **functie** van git.

## De vijf vlakken

```
┌───────────────────────────────────────────────────────────────────────────┐
│ 1  Wat en waar   ← Dossiers · [icoon] Titel           ● ─ ● ─ ◉ ─ ○ ─ ○   │
│                  branch → basis · omvang                (de stappen)       │
├──────────────┬──────────────────────────────────────────┬─────────────────┤
│ 2  Volgorde  │ 3  Materiaal                             │ 4  Bewijs       │
│ voortgang    │ het ene ding waar je nu naar kijkt:      │ kaarten: tests, │
│ ① gelezen    │ een diff, een conflict, een vraag,       │ review, botsing,│
│ ② nu         │ een oude versie                          │ wat er gevraagd │
│ ③ nog        │                                          │ werd            │
│ ─────        │                                          │                 │
│ Wat je vroeg │                                          │                 │
├──────────────┴──────────────────────────────────────────┴─────────────────┤
│ 5  Beslissing   samenvatting in één zin        [rustig] [tweede] [HOOFD →] │
└───────────────────────────────────────────────────────────────────────────┘
```

| Vlak | Inhoud | Regels |
|---|---|---|
| 1 Wat en waar | Terug naar **Dossiers**, het icoon van de soort, de titel, één regel met branch → basis en omvang (`4 files, +71 −2`), rechts de stappen | Altijd bovenaan, altijd dezelfde opbouw. Minimaal 60 px hoog. De stappen lopen als lijst (`<ol aria-label="Progress">`), de huidige met `aria-current="step"` |
| 2 Volgorde | Wat je doorloopt, met een voortgangsbalk en "2 of 4 read": bestanden, conflicten, momenten, de stappen van de agent | 280–300 px breed. Onderaan, los, **What you asked**: de opdracht zoals de gebruiker hem gaf, als die er is |
| 3 Materiaal | Het ene ding waar je nu naar kijkt | Neemt de rest van de breedte. Opmerkingen van jou en van Claude staan *in* het materiaal, bij de regel waar ze over gaan |
| 4 Bewijs | Kaarten met icoon, kop en één zin uitleg; eventueel één of twee kleine knoppen | 300–330 px breed. Volgorde: wat tegenhoudt eerst (rood, dan oranje), dan wat geruststelt (groen), dan wat neutraal is |
| 5 Beslissing | Links in één zin wat er nog openstaat; rechts hoogstens drie knoppen | De hoofdactie rechts en gevuld met de accentkleur; links daarvan een gewone knop; daarvoor een rustige tekstknop (gevaarlijk in rood, zoals **Reject…** of **Abort merge**). Dit is de enige plek waar het dossier iets doet met de repository |

**Smal venster.** De drie kolommen zijn een rij met `flex-wrap`: onder ongeveer 1100 px komt
Bewijs onder het materiaal, onder ongeveer 800 px ook Volgorde erboven. Vlak 1 en 5 lopen dan door
en hun knoppen lopen naar een tweede regel. Niets is `position: sticky` en niets rekent met `100vh`.

**Stappen.** Elke soort dossier heeft vaste stappen (hieronder). Een stap is *done* (gevuld, vinkje),
*current* (open cirkel in de accentkleur, vet label), *todo* (lege grijze cirkel) of *skipped*
(gestippelde cirkel, met een title die zegt waarom, zoals "No test command"). Een stap wordt nooit
weggelaten om de rij korter te maken: de gebruiker herkent de soort aan de rij.

## De soorten dossier

| Soort | Toon | Stappen | Volgorde (2) | Materiaal (3) | Bewijs (4) | Beslissing (5) |
|---|---|---|---|---|---|---|
| **Review** (agentwerk) | success | Asked · Built · Tested · You review · Merged | Bestanden in leesvolgorde, met "Outside the request" waar de agent buiten de opdracht ging | Diff van het gekozen bestand, met jouw opmerkingen en die van Claude bij de regel; "Changed since round 1" | Tests, mutatiecontrole, Claude-review, agent-smells, grenzen, bouwt samen met de andere agents; knop "Let a second agent try to break it" Buiten de wachtrij: Remove… · Add to merge queue · **Merge into main…**. In de wachtrij: Reject… · Send back to <agent> (bij gefaalde tests of conflicten) · **Land in main…** (alleen als hij klaar is). Mergen en landen openen nog het merge-dossier voor het bericht en de grenzen |
| **Your work** (eigen wijzigingen) | accent | Changed · Staged · Committed · Pushed | **In the commit** en **Not in the commit** (de bestandenlijst van Changes: aanvinken is stagen), daaronder het commitbericht. Later: voorgestelde commits, **Kept out** en een stash die dezelfde bestanden raakt | Titel en beschrijving van de commit, tabs per bestand, de diff; Claude zegt wat niet in het bericht staat | Tests die deze bestanden raken, botsing met een agent (`editing`), een geheim dat buiten blijft, stand tegenover origin | Park everything… · Line by line in Changes · **Commit to <branch>**; zonder wijzigingen maar met commits **Push to <upstream>**. Het bericht staat in het commitpaneel van Changes onderaan vlak 2 (met Suggest with Claude, de geheimwaarschuwing, amend en fixup), zonder eigen knop |
| **Conflict** | danger | Started · Resolve · Finish (bij een rebase zegt de title van Started welke stap). Een conflict in de wachtrij is geen eigen dossier: het opent het review-dossier, dat het zegt en Send back aanbiedt | Bestanden met een conflict (opgelost / nu / nog), daaronder "N other files merged cleanly"; onderaan **What each side wanted** (de intenties) | De twee kanten naast elkaar met **Take this**, daaronder het resultaat met het voorstel van Claude en één zin waarom | Waarom de volgorde ertoe doet, tests nog niet gedraaid, wie hierachter wacht, "Safe to try" (de snapshot) | Abort <bewerking>… · Skip this commit… (rebase, cherry-pick, revert) · **Complete merge** of **Continue**, pas als er geen conflict meer is. Het conflict-paneel van Changes staat in vlak 3, met de merge-editor, de voorstellen van Claude en een kant kiezen voor het hele bestand; de operatiebalk valt op deze pagina weg |
| **Question** (een agent vraagt iets) | warning | Working · Asks you · Continues · You review | Het plan van de agent met de stap waar hij op wacht | De vraag, groot, met de uitleg van de agent; antwoorden als radiokaarten met voorbeeld; "Something else" met een tekstveld | Wat de agent vond (hoe het nu is, wie het leest), wat er nog meer door geraakt wordt, "Picks up right away" | Open in Worktrees · **Send answer** (draait de agent in de app) of **Copy answer** (anders, naar het klembord). Links staan zijn commits tot nu toe en de vraag van de gebruiker uit de notities; het plan van de agent als stappen kan pas als hij dat meldt |
| **Get it back** | muted | Find · Compare · Restore | Tijdlijn van vandaag (undo, reflog, snapshots), zoekveld, "Show yesterday" | De diff van nu naar toen: groen komt terug | Wat terugzetten raakt, dat de huidige versie bewaard blijft (snapshot), botsing met een agent, tests die het raken | Copy old code · Restore on a new branch · **Restore <bestand>** |

De toon bepaalt alleen het icoonvlak van de soort (in de werkbak en in vlak 1). Kleuren komen uit
`src/styles/_tokens.scss`; het ontwerp introduceert geen nieuwe kleuren. De zachte achtergrond
van een toon is de tokenkleur met 10 % dekking (`color-mix(in srgb, var(--color-…) 10%, transparent)`).

## De werkbak

Route `/dossiers`, tab **Dossiers**, met als telling het aantal dossiers waar de gebruiker aan zet is.

```
┌ top bar (bestaand) ───────────────────────────────────────────────────────┐
├──────────────────────────────────────────────────────┬────────────────────┤
│ Your turn                                            │ Look up            │
│ Ordered by how much other work is waiting on it      │ History            │
│ ┌──────────────────────────────────────────────────┐ │ Who wrote this?    │
│ │ [?] api-docs needs an answer   ▮▮▯▯ Asks you 2/4 │ │ Branches           │
│ │ [⑂] tide-cache can't enter …   ▮▮▯▯ Resolve 2/4  │ │ Worktrees          │
│ │ [◉] Review rate-limit          ▮▮▮▮▯ You review  │ │ Parked work (1)    │
│ │ [●] Your work on main          ▮▮▯▯ Staged 2/4   │ │ ┄ Get something    │
│ └──────────────────────────────────────────────────┘ │   back             │
│ AGENTS WORKING · nothing to do yet                   │                    │
│ ● timezone-fix  Fixing 2 failed tests        [Open]  │                    │
└──────────────────────────────────────────────────────┴────────────────────┘
```

- **Your turn**, in deze volgorde: een agent die vastzit (Blocked), een agent die iets vraagt
  (Waiting), een conflict (lopende bewerking met conflicten, of een conflict in de wachtrij), een
  agent die klaar is (Done met eigen commits, of Ready / Failed in de wachtrij), en eigen werk
  (ongecommitte wijzigingen, of commits die nog niet gepusht zijn). Binnen een groep het oudste eerst.
- Elke rij: het icoonvlak van de soort, de titel, één regel uitleg (het bericht van de agent, of wat
  er speelt), een korte waarschuwing ernaast als die er is ("Clash ahead with api-docs"), de
  stappen als staafjes met "Asks you · 2 of 4", en hoe lang het al zo is.
- **Agents working**: agents die bezig zijn of in de wachtrij wachten of getest worden. Geen actie
  nodig; **Open** gaat naar de agent.
- **Look up**: de functies die geen taak zijn, als rustige lijst; ze openen het bestaande scherm
  als tab (zie Look up).
- Leeg: "Nothing needs you" met in één zin wat er wel loopt.

## Look up

Wat geen taak is (`features/lookup/lookups.ts`). Eerst gebouwd als zijpaneel boven het dossier
(een tweede router-outlet); dat vond de gebruiker een klik te veel ("eerst Open as page"). Nu:

- Tabs: **Dossiers** (met wat op je wacht), **Worktrees** (met het aantal andere worktrees),
  **Changes** (met het aantal gewijzigde bestanden) en **History**, altijd in beeld; daarna de pagina
  waar je bent als die geen dossier en geen vaste tab is (Branches, …), en als laatste **Look up ▾**.
- **Look up ▾** is een menu met de rest: Branches, Parked work, Search, Browse files, Compare,
  Lost & found, Command log en Get something back. Een keuze opent de pagina, die dan als tab
  naast de vaste tabs staat.
- De rustige lijst in de werkbak opent dezelfde pagina's; Ctrl K en de sneltoetsen zijn
  ongewijzigd (`Ctrl+2` History, `Ctrl+5` Worktrees, …), met **Go to Dossiers** erbij.
- Na het openen, klonen, aanmaken of terugzetten van een repository begin je in de werkbak
  (`core/start-view.ts`).

## Waar de schermen van nu heen gaan

| Nu | Wordt | Fase |
|---|---|---|
| Worktrees (de cockpit: lijst, status, `attention`), merge-wachtrij, takenwachtrij | **Werkbak** | 1 |
| Merge-dossier (dialoog), lokale review, leesvolgorde, ronde-diff, review-opmerkingen, adversary, mutatiecontrole, gerelateerde tests, grenzen, geheimen in de branch, semantische controle, pull request | **Review**-dossier | 2 |
| Changes (bestandenlijst, commit-paneel, geheimwaarschuwing, absorb, fixup, split, ignore), push vanuit de sync-balk, stashes als **Parked work** | **Your work**-dossier | 3 |
| Conflict-paneel en merge-editor, de operatiebalk, mislukte cherry-pick, conflict in de wachtrij, chain-rebase | **Conflict**-dossier | 4 |
| Status Waiting/Blocked van een agent (het bericht van `report_status`), overdracht, prompt-tijdlijn | **Question**-dossier | 5 |
| Lost & found (reflog en snapshots), undo-menu en undo-balk | **Get it back**-dossier | 6 |
| History, Branches, Stashes (de lijst), Blame, Browse files, Search, Compare, Command log, remotes, submodules, tags | **Look up**: Worktrees, Changes, History en Repository als vaste tab, de rest in het menu Look up ▾ en de lijst in de werkbak | 7 |
| Settings (met credentials, MCP, diagnostiek, meldingen), terminal, Claude-paneel, command palette, startscherm, update, gezondheid | **Blijven** zoals ze zijn | – |
| Bisect, interactieve rebase | Blijven voorlopig eigen werkstromen; kandidaat voor een dossier "Find the bad commit" | later |

Regel voor elke fase: het oude scherm blijft bereikbaar tot het dossier alles kan wat het oude
scherm kon. Pas in fase 7 verdwijnen tabs.

## Fasen

| # | Onderdeel | Status |
|---|---|---|
| 1 | Fundament (`shared/dossier`: stappen, layout met de vijf vlakken, bewijskaart) en de werkbak `/dossiers` op echte gegevens; rijen openen nog het bestaande scherm | Klaar op branch `ontwerp/dossiers` (22 nov. 2026) |
| 2 | Review-dossier als pagina `/dossiers/review?worktree=<pad>`, gebouwd op het merge-dossier, de leesvolgorde en de acties van de cockpit | Klaar op branch `ontwerp/dossiers` (22 nov. 2026). Nog open: opmerkingen bij de regel in de diff (nu staan ze onder de diff), en Changed since round 1 als knop in de kop van het materiaal |
| 3 | Your work-dossier `/dossiers/work` op de Changes-gegevens, het commitpaneel en de push van de sync-balk | Klaar op branch `ontwerp/dossiers` (22 nov. 2026). Nog open: commits laten voorstellen (Grouped), Kept out, en geparkeerd werk dat dezelfde bestanden raakt |
| 4 | Conflict-dossier `/dossiers/conflict` op het conflict-paneel, de merge-editor en de acties van de operatiebalk | Klaar op branch `ontwerp/dossiers` (22 nov. 2026). Nog open: de twee kanten naast elkaar met Take this boven het resultaat (nu de merge-editor zoals in Changes), en Hand back to <agent> |
| 5 | Question-dossier `/dossiers/question?worktree=<pad>`; `report_status` kreeg `options` (tot vier antwoorden bij waiting) en `WorktreeService.Answer` geeft het antwoord aan de agent | Klaar op branch `ontwerp/dossiers` (22 nov. 2026). Nog open: het plan van de agent als stappen (nu zijn commits tot nu toe), en Stop the agent… |
| 6 | Get it back-dossier `/dossiers/restore`: één tijdlijn per dag van Undo, snapshots en verloren commits uit de reflog, met filter; Undo this, Restore these files of Restore as a branch…; de werkbak linkt erheen | Klaar op branch `ontwerp/dossiers` (22 nov. 2026). Nog open: zoekveld, Copy old code, Restore één bestand, en botsing met een agent of tests in het bewijs. Lost & found blijft voor de hele reflog en het terugspoelen van een worktree |
| 7 | De tabs terug naar Dossiers, History, Worktrees en Look up ▾ (een menu dat de pagina als tab opent), de werkbak als eerste scherm na het openen | Klaar op branch `ontwerp/dossiers` (22 nov. 2026). Het zijpaneel uit de eerste versie is weer weg. Nog open: de handleiding (site) beschrijft nog de oude tabs; een melding van het besturingssysteem opent nog de cockpit in plaats van het dossier van die agent |

## Bouwregels

- Componenten in `src/app/shared/dossier/`: `DossierStepper` (de stappen), `DossierLayout` (de
  vijf vlakken als content projection: `[dossierOrder]`, `[dossierMaterial]`, `[dossierEvidence]`,
  `[dossierDecision]`) en `EvidenceCard`. Een dossier zelf is een feature-pagina die deze vult.
- Welke dossiers er zijn, bepaalt een pure functie (`features/dossiers/dossier-list.ts`) uit de
  bestaande stores. Geen nieuwe backend-aanroepen in fase 1.
- Echte knoppen, links en invoervelden; icoonknoppen met `aria-label`; tekst minstens 4,5:1.
- Tekst in de interface is Engels en kort, in de stijl van de bestaande app.
