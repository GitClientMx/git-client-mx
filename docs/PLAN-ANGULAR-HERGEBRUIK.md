# Plan: meer hergebruik in de Angular-frontend

Uitkomst van een code review van `frontend/src/app` (±23.000 regels, 60 componenten, 15 stores). De
architectuur is gezond: `core/state` voor de stores, `features/` per scherm, `shared/` voor wat
gedeeld is. Er is al een goed begin met `shared/ui` (`confirm`, `prompt`, `Icon`, `Splitter`,
`TextMenu`) en globale stijlen in `styles/` (`_buttons`, `_menu`, `_tones`, `_overlay`).

De winst zit in een paar patronen die in de loop van de mijlpalen steeds opnieuw zijn
uitgeschreven. Hieronder staat per patroon hoe vaak het voorkomt, waar, en wat het gedeelde
alternatief is, daarna de volgorde.

Status: uitgevoerd op de branch `agent/code-review-angular` en gemerged in `main` (18 nov. 2026), zie "Uitgevoerd" onderaan. Alle stappen zijn gedragsbehoudend: geen wijziging in wat
de gebruiker ziet, behalve waar genoemd.

## Bevindingen

### 1. Dialoogstijl staat 11 keer uitgeschreven — hoogste winst

Elke dialoog heeft een eigen kopie van dezelfde "kaart": `display: flex`, `gap`, `width`,
`max-width: calc(100vw - 32px)`, `padding: var(--space-4)`, rand, `border-radius`, achtergrond en
`box-shadow: 0 8px 32px rgb(0 0 0 / 30%)`. Daarna volgt telkens `__title`, `__hint` en `__actions`.

| Waar | Eigen kopie |
|---|---|
| `shared/ui/confirm-dialog.ts`, `shared/ui/prompt-dialog.ts` | `.confirm`, `.prompt` |
| `features/branches/merge-dialog.ts` | `.merge` |
| `features/history/reset-dialog.ts` | `.reset` |
| `features/worktrees/remove-worktree-dialog.ts` | `.remove` |
| `features/sync/pull-strategy-dialog.ts`, `askpass-dialog.ts` | `.choice`, … |
| `features/update/update-dialog.ts`, `features/changes/review-dialog.ts`, `features/mcp/mcp-confirm.ts` | eigen blok |
| `features/credentials/credentials-dialog.scss` | `.dialog` (de enige gedeelde, maar alleen voor 3 dialogen) |

De stijl in `credentials-dialog.scss` (`.dialog`, `.field`, `.choice`) is bijna precies wat de rest
nodig heeft, maar staat in `features/credentials` en wordt dus niet gebruikt door anderen.

**Voorstel**

- Nieuwe partial `styles/_dialog.scss` met `.dialog` (met `--narrow`/`--wide` of een
  `--dialog-width`-variabele in plaats van vaste 420/440/460/480/500 px), `.dialog__title`,
  `__hint`, `__error`, `__actions`, plus `.field` en `.choice` uit de credentials-stijl. Opnemen in
  `styles.scss`, zoals `_buttons`.
- Alle dialogen schakelen over op die klassen en verliezen hun `styles: \`…\``-blok.
- Daarna `credentials-dialog.scss` verwijderen.
- Afwegingen: de verschillende breedtes zijn waarschijnlijk toeval, niet ontwerp. Kies
  drie maten (smal 420, normaal 480, breed 560) en pas alle dialogen daarop aan.

**Geschatte winst:** ±350 regels CSS-in-TS weg, en één plek voor het uiterlijk van een dialoog.

### 2. Dialoogmechaniek: `open…Dialog` en de vorm van de componenten

Zeven dialoogfuncties (`confirm`, `confirmMerge`, `askReset`, `confirmRemove`, `openIdentityDialog`,
`openLoginDialog`, `openSshKeyDialog`) hebben dezelfde vorm: `dialog.open(Comp, { data, role?,
ariaLabelledBy, restoreFocus: true })` gevolgd door `await firstValueFrom(ref.closed)`.

De credentialsdialogen herhalen daarnaast: `busy`-signal, `error`-signal, `submit(event)` met
`preventDefault()`, `if (!valid || busy) return`, `try/catch/finally` en `ref.close(true)`.

**Voorstel**

- `shared/ui/dialog.ts` met `openDialog<R, D>(dialog, component, { data, labelledBy, role })` dat
  `restoreFocus`, `firstValueFrom` en de `?? null`-afhandeling op één plek doet.
- Een kleine `FormDialogBase` of een helper `submitting(signalen, taak)` (zie ook punt 3) voor
  `busy` + `error` + `try/finally` in de drie credentialsdialogen en `login-dialog`/`ssh-key-dialog`.
- Optioneel: een `<app-dialog-actions>`-component (Cancel + primaire knop) als het na stap 1 nog
  loont; de knoppen zelf zijn al globaal gestijld.

### 3. Foutafhandeling in de componenten: 23× dezelfde `computed`

```ts
protected readonly errorMessage = computed(() => {
  const error = this.store.error();

  return error === null ? null : describeError(error);
});
```

Staat in 23 componenten (assistant-panel, blame-page, branches-page, changes-page, commit-panel,
conflict-panel, history-page, operation-bar, settings-page, branch-menu, stash-notice, alle
credentialsdialogen, …). Negen keer daarvan met dezelfde uitbreiding
`${describeError(error)}${error.detail ? \` (${error.detail})\` : ''}`.

**Voorstel**

- Eén helper in `core/wails/error-messages.ts`:
  `export function errorText(error: Signal<AppError | null>, withDetail = false): Signal<string | null>`
  (of een pure `messageOf(error: AppError | null, withDetail?)` die de componenten in hun
  `computed` aanroepen). Gebruikt `describeError`, dus de teksten blijven hetzelfde.
- Vervang de 23 blokken door één regel.

### 4. Banner, melding en "Loading…/leeg/fout" per pagina

- `.banner` is gedefinieerd in `branches-page.scss`, `changes-page.scss`, `history-page.scss` en
  `worktrees-page.scss`: vrijwel identiek (flex-kolom, rode rand, `__detail` met `max-height: 120px`).
- `.message` (laden / leeg / fout) staat in 6 stylesheets; de drie-wegen-`@if`
  (`errorMessage` → `Loading…` → leeg → lijst) staat in `stashes-page`, `worktrees-page`,
  `history-page`, `branches-page`, `blame-page` en in de `…-settings`-componenten.
  "Loading…" komt 19 keer voor.
- `.notice` heeft drie definities (`credentials.scss`, `stash-notice.ts`, `worktrees-page.scss`).
- In `worktrees-page.html` staan twee `banner`-blokken (`store.actionError` en `operations.error`)
  die elkaar regel voor regel herhalen.

**Voorstel**

- `<app-banner>` in `shared/ui` met inputs `tone` (`error` | `info`), `message`, `detail` en een
  uitvoer `dismissed`. Vervangt `.banner` en `.notice` (en `stash-notice` wordt daar een dunne
  laag omheen).
- `<app-list-state>` (of een `*appLoadState`-directive) die `loaded`, `error`, `empty` en een
  lege-tekst-slot (`ng-content select="[empty]"`) bundelt; de lijstpagina's houden alleen de
  `@for`.
- `styles/_tones.scss` bestaat al voor kleurtonen; de `.state--ok/--muted`-combinaties
  (settings-page, worktree-state) daar onder brengen.

### 5. Stores: `request`-token, laden en acties

In de stores (`core/state`) staat 114 keer `try`/`catch` en 33 keer `finally`; tien plekken
gebruiken de "laatste verzoek wint"-teller (`const request = ++this.request; … if (request !==
this.request) return;`): `branch-store`, `changes-store`, `conflict-store`, `history-store` (2×),
`stash-store` (2×), `undo-store`, `worktree-store` (2×).

Daarnaast is er in `stash-store`, `worktree-store` en `history-store` bijna dezelfde "lijst + gekozen
item + bestanden + gekozen bestand + diff"-structuur (`filesState`, `filesErrorState`,
`selectedFileState`, `diffState`, `diffLoadingState`, `diffErrorState`), en de `act`-methode met
`busy` + `actionError` + `try/catch/finally` + `load()` staat in `branch-store`, `conflict-store`,
`stash-store`, `worktree-store`, `operation-store`, `changes-store`.

**Voorstel** (in volgorde van veiligheid)

1. `core/state/latest.ts`: `class Latest { next(): () => boolean }` (of `latestOnly(fn)`), zodat
   `const isCurrent = this.latest.next(); … if (!isCurrent()) return;` het getal vervangt. Klein,
   goed te testen, en maakt de races expliciet.
2. `core/state/action-state.ts`: `ActionState` met `busy`, `error` en
   `run<T>(fn): Promise<T | undefined>` die busy zet, de fout vangt (via `toAppError`) en in
   `finally` loslaat. De stores houden hun eigen `after`-stap (`load()` / `refresh()`).
3. Pas daarna, en alleen als 1 en 2 de stores echt korter maken: `FileDiffSelection` in
   `core/state/` voor de gedeelde "bestanden + diff"-substate van stash, worktree en history. Dit
   is de grootste ingreep; doe hem niet vóór 1 en 2.

### 6. Formatteren: datums en meervoud

- Zeven datumformaten in templates (`'d MMM y'` 5×, `'d MMM, HH:mm'` 3×, …), zonder één plek die ze
  benoemt.
- Meervoud met de hand in 17 plekken: `n === 1 ? '1 stash' : n + ' stashes'`.
- `value(event)`-helper (`(event.target as HTMLInputElement).value`) staat 21 keer als eigen
  `protected value()`.

**Voorstel**

- `shared/format.ts` met `plural(n, 'stash', 'stashes')` en constanten voor de datumformaten
  (`DATE`, `DATE_TIME`, `DATE_TIME_LONG`), of een `appDate`-pipe met een `kind`-parameter.
- `shared/ui/input-value.ts` met `export function inputValue(event: Event): string`, of beter
  `appModel`-directive voor tekstvelden; de credentialsdialogen en `prompt-dialog` hebben het
  meeste baat.

### 7. Lijstitems (master/detail)

`stashes-page.scss` en `worktrees-page.scss` hebben dezelfde knop-als-lijstitem (`.stash`/`.worktree`:
`width: 100%`, geen rand, `hover`, `--selected`, titel + meta). `history-page`/`commit-list` en
`branches-page` hebben varianten. `credentials.scss` heeft een eigen `.list` met `__item`, `__title`,
`__meta`.

**Voorstel:** een partial `styles/_list.scss` met `.row` (`--selected`, `__title`, `__meta`) en
`.master-detail` (grid met `--list-width`, splitter). Gebruik eerst in stash en worktrees (identiek),
daarna branches. De `.list` in credentials heet dan `.card-list` om niet te botsen.

### 8. Wat al goed is (laten staan)

- `TextMenu`, `Splitter`, `ViewportSize`, `Icon`, `Selection` zijn netjes gedeeld.
- De stores hebben tests en een duidelijke scheiding van `Backend`.
- De context-menu's (`CdkContextMenuTrigger` in 15 bestanden) zijn herhaling van CDK-API, geen
  eigen logica; een wrapper levert weinig op. Wel de menu-stijl: die staat al in `_menu.scss`.

## Volgorde

| Stap | Wat | Risico | Winst |
|---|---|---|---|
| 1 | Punt 6: `plural`, datumformaten, `inputValue` | Laag | Klein, snel, opwarmer |
| 2 | Punt 3: `errorText` voor de 23 `errorMessage`-blokken | Laag | ±100 regels |
| 3 | Punt 1: `styles/_dialog.scss`, dialogen omzetten | Laag (visueel: breedtes) | ±350 regels |
| 4 | Punt 2: `openDialog` en gedeelde submit-logica | Midden | ±150 regels |
| 5 | Punt 4: `<app-banner>` en `<app-list-state>` | Midden | ±200 regels |
| 6 | Punt 7: `_list.scss` en master/detail | Midden | ±120 regels |
| 7 | Punt 5.1 en 5.2: `Latest` en `ActionState` | Midden (races) | ±200 regels, minder bugs |
| 8 | Punt 5.3: `FileDiffSelection` | Hoger | Alleen doen als 7 goed uitpakt |

Elke stap is een eigen commit, en elke stap laat `npm run lint`, `npm test` (Vitest) en de
Playwright-tests (`npm run e2e`) groen.

## Controle per stap

- `wails3 task lint` en `wails3 task test`.
- Bij de dialogen (stap 3 en 4): de screenshots opnieuw maken (`npm run screenshots`) en
  vergelijken, en elke dialoog één keer openen: confirm, prompt, merge, reset, remove-worktree,
  pull-strategy, askpass, update, review, MCP-bevestiging, identity, login, SSH-sleutel.
- Bij de stores (stap 7): de bestaande specs (`stash-store.spec.ts`, `worktree-store.spec.ts`,
  `history-store.spec.ts`, …) moeten zonder wijziging slagen; dat is het bewijs dat het gedrag
  gelijk bleef. Voeg een eigen spec toe voor `Latest` en `ActionState`.

## Buiten bereik

- Eén generieke "table/list"-component: de lijsten verschillen te veel (virtual scroll in history
  en blame, Angular Aria-listbox in de bestandenlijst) om er een gemeenschappelijke te vormen.
- Een UI-bibliotheek erbij halen. De eigen SCSS + CDK + Aria-keuze staat in `PLAN.md` en blijft.
- `core/wails/backend.ts` (904 regels) en `testing/fake-backend.ts` splitsen: ze zijn groot maar
  één op één met de gegenereerde bindings; dat is een apart onderwerp.

## Uitgevoerd

Alles in aparte commits; na elke stap lint, de Vitest-tests (316) en de productiebuild groen.

| Punt | Wat er gekomen is | Afwijking van het plan |
|---|---|---|
| 6 | `shared/format.ts` (`plural`, `inputValue`) en `shared/ui/plural-pipe.ts` | De datumformaten zijn **niet** samengebracht: het zijn zeven formaten met elk een eigen betekenis, en een constante per formaat voegde niets toe. |
| 3 | `errorText()` en `describeErrorDetailed()` in `core/wails/error-messages.ts`; 23 blokken vervangen | — |
| 1 | `styles/_dialog.scss` (`.dialog`, `--narrow` 420px, `--wide` 560px, `.field`, `.choice`); alle dialogen omgezet; `credentials-dialog.scss` weg | De breedtes zijn teruggebracht tot drie maten (420/480/560), dus sommige dialogen verschoven 10 tot 20 px. Elke dialoog houdt een eigen wortelklasse (`.confirm`, `.prompt`, `.reset`, …) als haakje voor tests. |
| 2 | `shared/ui/open-dialog.ts` (`openDialog`) in tien dialoogfuncties | De gedeelde submit-logica van de dialogen is `ActionState` (punt 5.2) geworden, geen basisklasse. |
| 4 | `shared/ui/error-banner.ts` (`<app-error-banner>`) in zeven banners; `styles/_messages.scss` met `.message` en `.banner` | `<app-list-state>` is **niet** gebouwd: met de gedeelde `.message`-stijl blijft per pagina een `@if`-keten van enkele regels over, en een component die de inhoud projecteert verbergt de volgorde van de takken. `.notice` is niet gedeeld, want de varianten in credentials en stash zijn bewust anders. |
| 7 | `styles/_master-detail.scss` (`.master-detail`, `.pick-list`, `.pick`) voor Stashes en Worktrees | Branches en History zijn niet omgezet: hun lijsten zijn geen knoppen met titel en meta. |
| 5.1 | `core/state/latest.ts` (`Latest`) in zeven stores, met spec | — |
| 5.2 | `core/state/action-state.ts` (`ActionState`) in de changes-, stash-, worktree-, branch- en conflict-store en in de identiteit- en SSH-sleuteldialoog, met spec | `operation-store` (een conflict is daar een uitkomst, geen fout) en `login-dialog` (annuleren heeft eigen afhandeling) zijn niet omgezet. |
| 5.3 | `FileDiffSelection` | **Vergeleken, niet gebouwd** (27 nov. 2026, #46): zie [5.3 vergeleken](#53-filediffselection-vergeleken) hieronder. Advies: een kleine gedeelde klasse voor alleen het gedeelde deel, en wat verschilt blijft in de store. |

### 5.3 FileDiffSelection vergeleken

Stash (`stash-store.ts`), worktree (`worktree-store.ts`) en history (`history-store.ts`) bewaren elk "het gekozen
bestand plus zijn diff". Dit is wat ze gemeen hebben en wat niet.

**Gelijk in alle drie**

- Vier signals met dezelfde vorm: het gekozen bestand (`selectedFileState`), de diff (`diffState`), `diffLoadingState` en
  `diffErrorState`, met een read-only weergave eronder (`selectedFile`, `diff`, `diffLoading`, `diffError`).
- Een `effect` op `DiffPreferences.ignoreWhitespace()` die, als er een bestand gekozen is, de diff opnieuw laadt. In stash
  en worktree staat die in de constructor en roept `selectFile(file)` aan; in history roept hij `loadDiff()` aan.
- Het leegmaken van bestand, diff en fout bij het kiezen van een andere stash, worktree of commit.
- Een bescherming tegen een trage oude aanvraag: een nieuw antwoord mag een nieuwere keuze niet overschrijven.
- De vorm van het laden: loading aan, fout leeg, backend vragen, bij succes de diff zetten, bij een fout de diff leeg en
  `toAppError(error)` zetten, loading uit.

**Verschillend**

| | stash | worktree | history |
|---|---|---|---|
| Soort bestand | `StashFile` (met `untracked`) | `CommitFile` | `CommitFile` |
| Backend-aanroep | `stashDiff(root, hash, path, origPath, untracked, ws)` | `worktreeDiff(root, path, file, origPath, ws)` | `commitDiff(root, hash, file, origPath, ws)` |
| Bescherming tegen een oud antwoord | `isCurrent()` van een `Latest` plus `selectedFileState() === file` | hetzelfde | alleen `diffRequest = new Latest()`, in `async`/`await` |
| Na een verversing hetzelfde bestand houden | nee | ja (`select(path, keepFile)`) | nee |
| Afbeeldingen bij binair of LFS | nee | nee | ja (`commitImages`, naast de diff) |

De verschillen zitten in drie dingen: welke backend-aanroep, wat er naast de diff meegeladen wordt (alleen history:
afbeeldingen) en wanneer het bestand blijft staan (alleen worktree). De rest is gelijk.

**Advies: wel doen, maar klein, en pas als iemand aan deze drie stores toch moet werken.**

Eén klasse `FileDiffSelection<F>` in `core/state/file-diff-selection.ts` met precies het gedeelde deel:

- de vier signals en hun read-only weergave,
- een `Latest` voor de aanvraag,
- `select(file: F | null)` dat de aanvraag start via een door de store meegegeven functie `load: (file: F) => Promise<FileDiff>`
  en loading en fout bijhoudt,
- `reset()` voor het leegmaken bij het kiezen van een andere stash, worktree of commit,
- de `effect` voor `ignoreWhitespace`, in de constructor van de klasse.

Wat blijft in de store: de backend-aanroep (de `load`-functie), de afbeeldingen van history (die staan naast de diff, dus
history houdt een eigen signal voor de beelden en laadt ze in zijn `load` mee) en `keepFile` van worktree.

Waarom niet groter: een gedeelde basisklasse of een store die alle drie vervangt zou de verschillen in de aanroep, de
afbeeldingen en `keepFile` als opties moeten dragen, en dan is de klasse moeilijker te lezen dan de drie plekken nu zijn.
Het besparen is bescheiden: naar schatting 35 regels per store (4 signals, 4 read-only regels, het effect, de load-methode
met zijn bescherming), samen naar schatting 100 regels, in drie centrale stores met grote specs. Het levert vooral één plek op voor
de bescherming tegen een oud antwoord, waar nu twee varianten bestaan (stash en worktree vergelijken ook het bestand,
history alleen het aanvraagnummer).

Volgorde als het gebouwd wordt: eerst history als voorbeeld (het gebruikt al alleen `Latest`), dan stash, dan worktree
(de moeilijkste door `keepFile`). Na elke stap draaien de specs van die store. Niet in één keer.

### Wat nog openstaat

- 5.3 is vergeleken en heeft een advies (zie hierboven); bouwen is nog niet gebeurd. Verder de settings-componenten (`identity-settings`, `login-settings`, `ssh-key-settings`, `settings-page`, `autostart-settings`): die hebben dezelfde `busy`/`try/finally` en kunnen met `ActionState` korter.
- De Playwright-tests en de screenshots zijn sindsdien bijgewerkt en opnieuw gedraaid (22 en 23 nov. 2026).

### Elke dialoog bekeken (26 nov. 2026)

Elke dialoog is geopend in de echte app (servermodus, poort 9881, de voorbeeldrepository van `e2e/serve.mjs`) met voorbeelddata, bewust met lange namen, paden en onderwerpen. Per dialoog is een screenshot gemaakt (1300 × 800) en is gemeten: de breedte, tekst die buiten zijn vak loopt, knoppen die onder elkaar vallen en of de kaart in het scherm past. Alle screenshots zijn met het oog bekeken, behalve die van de login zonder Credential Manager (alleen gemeten). Waar "foutstaat" staat, liet de voorbeelddata alleen de foutmelding zien, dus de inhoud niet.

De 55 openingen zijn 52 verschillende dialogen: de stash- en LFS-vergrendeldialoog zijn `prompt`, en de login komt twee keer voor (met en zonder Git Credential Manager).

| Dialoog | Breedte | Uitslag |
|---|---|---|
| confirm | 420 | **Gerepareerd**: de tekst had 24 px lucht rondom, door de lokale klasse `.message` die de gedeelde stijl uit `_messages.scss` meekreeg. Nu `.confirm__message`. |
| prompt (ook stash en LFS-vergrendelen) | 420 | In orde. Een lange naam scrolt in het veld. |
| merge, reset | 480 | In orde. Lange branchnamen breken af. |
| remove-worktree | 480 | **Gerepareerd**: dezelfde 24 px lucht als bij confirm. Nu `.remove__message`. |
| pull-strategy | 560 | In orde. |
| askpass, mcp-confirm | 480 | In orde. |
| update | 560 | In orde. Bij lange notes scrollen de notes en blijft de kaart binnen het scherm (736 van 800 px). |
| identity, login, ssh-key | 480 | In orde. Bij identity (en handover en nieuwe agent) stond de keuzegroep 14 px ingesprongen: **gerepareerd**, zie hieronder. |
| tag-details | 560 | Foutstaat: de tag bestond niet. Zie "Niet opgelost". |
| cleanup | 560 | In orde. Een lange branchnaam wordt met een ellips afgekapt; dat is zo bedoeld. |
| release | 560 | In orde. |
| absorb, fixup, ignore | 560 | In orde. Bij ignore breekt het label "Only this file" over twee regels naast een heel lang pad. |
| health | 560 | In orde. De kaart is 768 px hoog en scrolt zelf. |
| sparse | 560 | Foutstaat (repository niet open in de voorbeelddata). Zie ook de focusrand hieronder. |
| backport | 480 | In orde. |
| create-tag | 420 | In orde. |
| split | 560 | In orde. De keuzelijst per hunk is klein ("1. (no message yet)"). |
| story, ask | 560 | In orde (beginstand, zonder Claude). |
| repo-tour | 560 | **Gerepareerd**: zes tot zeven knoppen in één rij werden smal en hoog. Ze vallen nu over twee rijen. |
| agent-share | 560 | In orde. |
| issue-trackers, remotes, boundaries | 560 | In orde. |
| apply-patch | 560 | **Gerepareerd**: een blauwe rand om de hele kaart, zie hieronder. |
| issue, issue-close | 560 | In orde. |
| rebase | 640 | In orde, maar de breedte is geen van de drie maten. |
| config | 720 | In orde, maar de breedte is geen van de drie maten. |
| merge-dossier | 1080 | Gedeeltelijk: de kaart en de koppen zijn gezien; het dossier zelf laadde niet met verzonnen data. De inhoud heeft zijn eigen spec. |
| handover, new-agent, routine, task | 560 | In orde. |
| pull-request | 560 | In orde. |
| chain-rebase | 560 | In orde. |
| clone, new-repository | 560 / 480 | In orde. |
| diagnostics | 560 | In orde. |
| sent (Show what is sent) | 560 | In orde. |
| repro (bisect met script) | 560 | In orde. |

#### Wat gerepareerd is

- **`.message` in confirm en remove-worktree.** De gedeelde `.message` (leeg- en laadstand van een pagina, met `padding: var(--space-6)`) lekte via een lokale klasse met dezelfde naam in twee dialogen. Ze heten nu `.confirm__message` en `.remove__message`; de kaarten zijn 48 px lager (210 → 162 en 298 → 250).
- **`.choice` (keuzegroep) had de standaardinspringing van een `fieldset`.** `_dialog.scss` zet nu `margin`, `padding` en `min-width` op 0. Dit raakt identity, handover, nieuwe agent en ook de ondertekeningsinstellingen (Settings), die niet bekeken zijn.
- **Knoppen in `.dialog__actions` wrappen** in plaats van samen te knijpen (`flex-wrap: wrap`).
- **Geen focusrand om de hele kaart** (`.cdk-dialog-container:focus-visible`): bij apply-patch en sparse staat `cdkFocusInitial` op een uitgeschakelde knop, waardoor de focus op de kaart valt en die een rand kreeg.

#### Niet opgelost

- Drie dialogen hebben een eigen breedte buiten 420/480/560: rebase (640), config (720) en merge-dossier (1080). Het zijn werkvensters met een lijst of tabel; laat ze zo, of voeg een vierde maat toe.
- Veel dialogen zijn gewoon `.dialog` (480) zonder `--narrow` of `--wide`: merge, reset, askpass, mcp-confirm, identity, login, ssh-key, backport en new-repository. Dat is de middelste maat en geen fout.
- tag-details toont bij een tag die niet bestaat "This folder does not exist (anymore)": een verwarrende tekst voor een tag. Niet gerepareerd, want het is een foutvertaling in de backend, geen stijl.
- Niet gezien: de inhoud van merge-dossier met echte data, de resultaatstand van backport, repro, clone en new-repository (na het starten), en de voortgangsstanden van update. Daarvoor is een scenario nodig dat de dialoog echt uitvoert.
