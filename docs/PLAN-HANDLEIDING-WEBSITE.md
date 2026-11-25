# Handleiding als website: brainstorm

Gedachten van 19 nov. 2026 over een website die uitlegt hoe git-client-mx werkt en wat elke functie
doet, ook voor wie git niet van binnen kent. Dit is een plan, nog geen bouwopdracht: onderaan staan de
keuzes die jij moet maken.

## 1. Het probleem

De README beschrijft wat de app kan, maar gaat ervan uit dat je de woorden al kent. *Bisect*,
*reflog*, *cherry-pick*, *worktree*, *hunk*, *merge-base*, *MCP*: wie die niet kent, haakt af bij de
eerste regel. Dat is geen toeval maar een ontwerpkeuze die we kunnen omdraaien: **de app kan veel
dat in de terminal moeilijk te vinden is, en juist dat moet de handleiding laten zien.**

Jouw eigen reactie is de toets: je kende "bisect" niet. Als een functie in de README staat en jij
niet begrijpt wat hij oplost, dan begrijpt een nieuwe gebruiker het ook niet. Elke pagina moet die
vraag beantwoorden voordat hij uitlegt waar je op klikt.

## 2. Voor wie

| Lezer | Wat hij zoekt | Wat de site hem geeft |
|---|---|---|
| **Git-beginner** | Wat is een commit, waarom een branch | Begrippenlijst en korte uitleg bij elke functie |
| **Git-gebruiker uit de terminal** | Wat doet dit anders dan de CLI | Bij elke functie het bijbehorende `git`-commando |
| **Claude Code-gebruiker** | Agents, worktrees, merge-wachtrij, MCP | Een eigen route: de agent-cockpit van begin tot eind |
| **Twijfelaar** | Is dit iets voor mij | Een startpagina met screenshots en drie redenen |

De derde groep is wat deze app uniek maakt, dus die krijgt een eigen ingang op de startpagina.

## 3. Hoe een functiepagina eruitziet

Elke functie krijgt dezelfde vier blokken. Dat maakt de site voorspelbaar en dwingt mij, bij het
schrijven, om de vraag "waarom zou je dit willen?" te beantwoorden.

1. **Het probleem in gewone woorden.** Een situatie, geen definitie.
2. **Zo gebruik je het.** Genummerde stappen met een screenshot, plus de sneltoets.
3. **Wat er onder de motorkap gebeurt.** Het `git`-commando dat de app uitvoert. Dit past bij de
   belofte van de README ("it is just git") en bouwt vertrouwen.
4. **Als het misgaat.** Is het ongedaan te maken (`Ctrl+Shift+Z`), staat er een snapshot, wat zegt
   de foutmelding.

### Voorbeeld: bisect

Zo zou de pagina openen, als toonvoorbeeld voor de rest:

> **Welke wijziging heeft dit stukgemaakt?**
> Gisteren werkte het nog. Sindsdien zijn er 1000 commits bijgekomen en nu klopt er iets niet. Je
> kunt ze niet één voor één langslopen.
>
> **Bisect** doet wat je zou doen bij "raad een getal tussen 1 en 1000": telkens de helft. Je
> wijst één commit aan waarvan je weet dat het goed ging en één waarvan je weet dat het fout is. De
> app springt naar het midden en vraagt: *werkt het hier?* Je antwoordt **good** of **bad**, en de
> helft die niet meer in aanmerking komt valt af. Na ongeveer tien antwoorden (2^10 = 1024) staat
> de schuldige commit er.
>
> Heb je een test die de fout aantoont? Kies dan **Run test command** en de app beantwoordt de
> vragen zelf, tot hij de commit vindt.
>
> *Onder de motorkap:* `git bisect start`, `git bisect good` / `bad` en `git bisect run`.

Deze opbouw (situatie, analogie, getal, knop, commando) is het sjabloon voor alle begrippen die
nieuw voor je zijn.

## 4. Structuur van de site

```
Start
├── Aan de slag
│   ├── Installeren (Windows, git 2.40+, auto-update)
│   ├── Een repository openen, klonen of maken
│   └── Je eerste commit (Changes → stage → commit)
├── Dagelijks werk
│   ├── Wijzigingen en commits      (staging per regel, amend, commitbericht door Claude)
│   ├── Historie                    (graaf, zoeken, "Search changes", CI-status, handtekeningen)
│   ├── Branches en synchroniseren  (merge, ahead/behind, fetch/pull/push, stash)
│   ├── Twee refs vergelijken       (Compare)
│   ├── Submodules en LFS
│   └── Ondertekende commits        (SSH-sleutel)
├── Oplossen als het misgaat
│   ├── Mergeconflicten en de merge-editor
│   ├── Ongedaan maken             (Ctrl+Shift+Z)
│   ├── Lost & found en snapshots   (reflog in gewone taal)
│   └── Repository health          (Windows-valkuilen)
├── Uitzoeken wat er gebeurd is
│   ├── Blame en bestandshistorie
│   ├── Geschiedenis van regels     (git log -L)
│   └── Bisect                      (de pagina hierboven)
├── Geschiedenis opschonen
│   ├── Interactive rebase
│   └── Cherry-pick, revert, reset  (met "wat verlies je?")
├── Werken met Claude Code
│   ├── De agent-cockpit            (worktrees, status, botsingen)
│   ├── Een nieuwe agent starten    (en Best-of-N)
│   ├── Grenzen voor agents
│   ├── De merge-wachtrij en agent-smells
│   ├── Het merge-dossier
│   ├── MCP: Claude Code laten meekijken
│   └── Claude in de app           (conflicten, review, kosten)
├── Sneltoetsen en command palette
├── Begrippenlijst
└── Veelgestelde vragen / probleemoplossing
```

Per mapnaam hierboven hoort een pagina; de mappen in `frontend/src/app/features` (bisect, blame,
compare, lost-found, rebase, worktrees, mcp, health, …) lopen vrijwel een-op-een mee, dus niets
raakt vergeten.

### De begrippenlijst is het hart

Elk jargonwoord wordt in de tekst een link naar de begrippenlijst, met een tooltip van één zin. Zo
hoeft niemand een pagina te verlaten om te weten wat *hunk* is. Startlijst:

commit, branch, merge, fast-forward, merge-base, upstream, ahead/behind, stash, hunk, staging,
amend, rebase, squash, cherry-pick, revert, reset (soft/mixed/hard), reflog, blame, bisect,
worktree, submodule, LFS, detached HEAD, conflict, MCP, token, audit log.

Elk begrip krijgt: een zin in gewone woorden, een voorbeeld uit het dagelijks leven, en een
verwijzing naar de functie in de app. Voor *bisect* is dat de uitleg uit paragraaf 3.

## 5. Wat de site extra doet (en geen losse tekst is)

- **Zoeken.** Een zoekbalk waarmee je "ik wil iets terugdraaien" intikt en bij *Ongedaan maken*,
  *revert* en *reset* uitkomt. Mensen kennen hun probleem, niet de naam van de functie.
- **"Ik wil…"-pagina.** Een lijst van taken in gewone taal die doorverwijst: *"Ik heb per ongeluk
  iets weggegooid"* → Lost & found. *"Ik weet niet wie deze regel schreef"* → Blame. *"Het werkte
  gisteren nog"* → Bisect.
- **Screenshots die niet verouderen.** `npm run screenshots` maakt ze nu al van een verzonnen
  demo-repository. Die set uitbreiden tot één screenshot per functie en in CI opnieuw laten
  maken, zodat de handleiding altijd het huidige scherm toont.
- **Sneltoetsenoverzicht** dat uit dezelfde bron komt als de command palette, zodat tekst en app
  niet uit elkaar lopen.
- **Licht en donker thema**, net als de app.

Wat ik bewust *niet* voorstel: een interactieve git-simulator in de browser. Dat is een project op
zichzelf; de statische uitleg met een goed diagram doet 90% van het werk. Voor bisect en rebase
zou één eenvoudig diagram (een rij commits, de helft die wegvalt) al veel opleveren; dat kan met de
diagram-skill.

## 6. Techniek

Alle opties draaien op Node 24, die het project al heeft.

| Optie | Voor | Tegen |
|---|---|---|
| **Astro Starlight** (aanbevolen) | Zoeken, zijbalk, donker thema, Markdown en meertaligheid zitten erin | Een extra dependency en framework naast Angular |
| **Platte HTML + CSS** | Geen build, niets om te onderhouden | Geen zoekfunctie, zijbalk handmatig, 40 pagina's kopiëren is foutgevoelig |
| **Angular hergebruiken** | Eén stack | Zwaar voor statische tekst; `PLAN-ANGULAR-HERGEBRUIK.md` gaat over iets anders |

Aanbeveling: **Starlight**, in een eigen map `site/` (naast `frontend/`), zodat de app-build er niet
door verandert. Inhoud als Markdown, dus makkelijk te schrijven en te laten reviewen.

**Hosting:** Codeberg Pages, gecontroleerd tegen de documentatie van 19 nov. 2026. Het draait nu
op git-pages: een Forgejo Actions-workflow bouwt de site en de action
`codeberg.org/git-pages/action@v2` publiceert `site/dist/` op
`https://<gebruiker>.codeberg.page/git-client-mx/`, met de token van de workflow zelf. Geen
`pages`-branch en geen webhook. Gedaan in `.forgejo/workflows/site.yml`; zie `ONTWIKKELEN.md`.

**Taal:** zie vraag 1 hieronder.

## 7. Fasering

1. **Fundament (klein, snel).** Starlight-skelet, thema, startpagina, *Aan de slag* en de
   begrippenlijst met de eerste tien begrippen. Hosting werkend.
2. **Dagelijks werk.** Changes, Historie, Branches, Stash, Conflicten, Ongedaan maken.
3. **Alles wat niemand kent.** Bisect, Lost & found, Blame, `git log -L`, Rebase, Compare. Hier
   zit de meeste uitlegwaarde, en hier begon jouw vraag.
4. **Claude Code-route.** Cockpit, merge-wachtrij, MCP, grenzen, Claude in de app.
5. **Gereedschap.** "Ik wil…"-pagina, screenshots per functie in CI, link-check en
   spellingscontrole.

Fase 3 komt bewust vóór de agent-pagina's: die zijn het best gedocumenteerd (in de README en in
`ONTWIKKELEN.md`), terwijl de gewone-git-uitleg ontbreekt.

## 8. Onderhoud

De grootste kans op falen is een handleiding die achterloopt. Drie maatregelen:

- Een feature uit de roadmap is pas **klaar** als de handleidingpagina erbij staat; dat past bij
  de manier waarop de roadmap al "Klaar" bijhoudt.
- Screenshots komen uit het script, niet uit de hand.
- Een link-check in CI, zodat een hernoemde pagina niet stil een dode link wordt.

## 9. Besluiten (19 nov. 2026)

- **Taal:** Engels.
- **Publiek:** ja, op Codeberg.
- **Doelgroep:** lezers met enige ervaring met git. "Aan de slag" blijft dus kort en legt geen
  commit of branch uit; de begrippenlijst vangt de rest op.
- **Framework:** Starlight (`@astrojs/starlight` in `site/`), gepubliceerd op Codeberg Pages via
  `.forgejo/workflows/site.yml`. De pagina's in `site/src/content/docs` zijn gewone Markdown met
  een korte kop en werken ook met een ander raamwerk.
- **Volgorde:** eerst de begrippenlijst en de "onbekende" pagina's. Geschreven: `glossary`,
  `bisect`, `lost-and-found`, `blame-and-line-history`, `interactive-rebase`, `compare`.

De pagina's die de tekst al noemde maar toen nog niet bestonden (`merge-conflicts`,
`history-actions` en `agent-cockpit`), staan er inmiddels; de site heeft 29 pagina's (25 nov. 2026).

## 10. Oorspronkelijke vragen

1. **In welke taal?** De app, de README en Claude zijn Engels; de ontwikkeldocumentatie is
   Nederlands. De handleiding is voor gebruikers, dus Engels ligt voor de hand, met Nederlands als
   tweede taal later (Starlight kan dat). Wil je Nederlands eerst?
2. **Hoe publiek?** Een openbare site op Codeberg Pages, of alleen intern bruikbaar (bijvoorbeeld
   meegeleverd in de app als "Help")?
3. **Beginners of gevorderden?** Mikken we op iemand die nog nooit een commit maakte, of op wie
   git kent maar de geavanceerde functies niet? Dat bepaalt of "Aan de slag" een korte pagina of
   een heel hoofdstuk wordt.
4. **Starlight akkoord**, of liever zonder framework?
5. **Begin ik met fase 1**, of eerst alleen de begrippenlijst en de pagina's uit fase 3, zodat je
   direct ziet of de toon klopt?
