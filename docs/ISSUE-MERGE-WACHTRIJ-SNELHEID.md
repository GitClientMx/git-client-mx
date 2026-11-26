# Merge-wachtrij: tests duren te lang (checkout, Windows-shell, herhaalde rondes)

## Probleem

Tests duren in de merge-wachtrij veel langer dan lokaal. Uit de code (`internal/services/merge_queue.go`, `wsl.go`), niet gemeten:

1. Het testcommando draait standaard in de Windows-shell; WSL is een opt-in per repository. Git-processen zijn op Windows veel duurder (zie de opmerking in `wsl.go`). `wails3 task test` kost via WSL ca. 73 s.
2. Elke ronde maakt een verse tijdelijke worktree (`trialPath`, onder `%TEMP%`) en checkt die helemaal uit. Het testcommando van deze repository bevat bovendien `npm ci`, `ng test`, `ng build` en `golangci-lint`, dus alle caches beginnen steeds opnieuw. Met WSL staat de map nog op `/mnt/c` (9P, traag).
3. Tests en Claude-review lopen parallel, maar `wg.Wait()` wacht op de langzaamste: een trage review houdt het item in `testing`.
4. De wachtrij werkt één item tegelijk per repository, en `Land` zet de rest terug (`other.restart()`). Bij N agents zijn dat tot N·(N+1)/2 volledige rondes achter elkaar, terwijl de agent dezelfde tests lokaal al draaide.

## Metingen (25 nov. 2026)

Het testcommando van deze repository, fase voor fase, in WSL (Ubuntu-24.04, 4 processors en 4 GB volgens
`.wslconfig`), op een verse proef-checkout zoals de wachtrij die maakt. Elke fase had een grens van 115 s.

| Fase | `/mnt/c` (zoals de wachtrij tot nu) | ext4 (`~/…`) |
|---|---|---|
| `go test -tags purego ./internal/...` | > 112 s, afgebroken | 38 s, alles groen |
| `npm ci` | 106 s | 10 s |
| `npm run lint` | > 112 s, afgebroken | 35 s (30 s met `--concurrency=auto`) |
| `ng test` | niet gemeten | 57 s |
| `ng build` | 84 s | 16 s |
| `golangci-lint` | niet gemeten | 5 s (cache) |
| checkout | 1 s (`git worktree add` op Windows) | + 2,7 s parallel kopiëren naar ext4 |

Samen op ext4 ongeveer 2¾ minuut, na elkaar; op `/mnt/c` ver boven de 8 minuten. Waarom: `/mnt/c` is 9P, en
elk bestand dat een test opent of `npm ci` schrijft, is een rondreis naar Windows. In een trace van `go test`
duurde het linken van `git.test` 58 s, en `git lfs version` hing in `p9_client_rpc`: git zoekt `git-lfs` ook in
de Windows-mappen van het PATH, over 9P.

Overige vondsten:

- **WSL heeft 4 van de 16 processors** (`processors=4` in `%UserProfile%\.wslconfig`, bewust gekozen voor
  docker). Go en Vitest gebruiken elke core; meer processors versnelt beide.
- **`TestSnapshotReflogListExpireAndDelete` faalde één keer** onder WSL op `/mnt/c` (`internal/git`, tijd-
  afhankelijk). Een flaky test kost in de wachtrij een hele ronde.
- **`git worktree remove --force` faalt op een proefmap met `node_modules`** ("Filename too long"); de app valt
  dan terug op `os.RemoveAll` (4 s). Met de kopie naar ext4 komt `node_modules` niet meer in de map op Windows.
- `git archive` naar ext4 is nog sneller (1 s), maar laat bestanden met `export-ignore` weg, in PHP-pakketten
  vaak `/tests`. Dan slaagt de proef zonder tests; daarom kopieert de wachtrij de echte checkout.

## Voorstellen (op volgorde van opbrengst)

- [x] **Meet per fase**: checkout-, test- en reviewduur in `QueueTest`/`QueueItem` en in het dossier, zodat te zien is waar de tijd zit (26 nov. 2026, #33). De kopie naar ext4 zit in het shellscript en telt dus mee in de testduur; "wachten op de langzaamste" bestaat niet meer sinds de review het item niet tegenhoudt.
- [ ] **WSL standaard aanbieden** bij het eerste testcommando op Windows als `wslReady` slaagt (nu een stille opt-in).
- [x] **Proef op ext4** in WSL: `wslTrialScript` kopieert de proef-checkout naar `~/.cache/git-client-mx/trials/` en draait het commando daar (25 nov. 2026). Bisect niet: die kan in de werkmap van de gebruiker testen.
- [x] **Eén blijvende proef-worktree per repository** en `git checkout --detach <merge>`, zodat npm-/Go-caches warm blijven (26 nov. 2026, #35; zie "Blijvende proef-worktree" hieronder).
- [x] **Niet opnieuw testen na `Land`** (26 nov. 2026, #36: instelling per repository, standaard uit; `merge_queue_skip.go`) als de nieuwe basis schoon onder de proef-merge past en de bestandssets niet overlappen (`predict_merge`/`compare_refs`); status "ready, niet opnieuw getest". Door de gebruiker te kiezen: snelheid tegen zekerheid.
- [ ] **Speculatief testen**: item 2 testen op `base + item 1` (zoals GitHub's merge queue), zodat de rij pijplijnt.
- [x] **Review niet blokkerend** (26 nov. 2026, #38): `ready` zodra de tests slagen, review loopt na met een eigen status.

## Voorstel voor volgorde

Eerst meten, dan WSL-standaard en ext4-checkout; de blijvende worktree en speculatief testen zijn een groter ontwerp.

## Blijvende proef-worktree (A3, 26 nov. 2026, #35)

Code: `merge_queue_persistent.go` (de map), `git.ResetDetachedWorktree` (het resetten) en `wslPersistentScript` in
`wsl.go` (de ene kopie op ext4).

### Hoe het werkt

- Per repository (sleutel: de hoofdwerkmap) één map `trials/persist-<hash>` en, voor WSL, één `…-wsl` (die
  wordt met LF uitgecheckt, dus een CRLF-tree komt nooit in een Linux-proef). De eerste ronde maakt hem met
  `git worktree add --detach`; elke volgende zet hem met `checkout --force --detach <merge>`, `reset --hard` en
  `clean -ffdx -e <caches>` op de proef-merge.
- In WSL werkt `wslSync` één kopie `~/.cache/git-client-mx/trials/persist-<hash>-wsl` bij met
  `rsync -a --delete` (zonder rsync: opnieuw kopiëren, zoals `wslCopy`). De kopie blijft na afloop staan.
- Een slotbestand `persist-<hash>.lock` naast de map (`O_EXCL`; een slot ouder dan `staleTrialAge` is van een
  gestopt proces en vervalt) laat één ronde tegelijk in de map. Is hij bezet, bijvoorbeeld door een backport
  op dezelfde repository, of door de app naast de servermodus, dan krijgt die ronde een wegwerpmap zoals
  voorheen (`trialPath`, en `wslTrialScript`). Ook als het resetten mislukt, wordt de map vervangen, en bij
  een fout daarbij valt de ronde terug op een wegwerpmap.
- Backports, bisect, de mutatiecheck en de semantische controle blijven wegwerpmappen met een willekeurige naam
  in dezelfde trials-map; ze raken `persist-*` niet. `removeStaleTrials` en de opruiming in `wslCopy` slaan
  `persist-*` over; een blijvende map die 14 dagen ongebruikt bleef (`persistentTrialAge`), gaat weg.
  `Worktrees.List` verbergt hem zoals elke proef (`isTrial`).

### Hoe voorkom je dat een test slaagt op een overblijfsel van een vorige ronde

Dat is het gevaar van hergebruik: een bestand dat de vorige ronde maakte (`dist/`, een gegenereerd bestand,
een door de test aangepast snapshot) laat een test groen worden die op een schone checkout rood is. Daarom:

1. **Gevolgde bestanden** gaan terug met `checkout --force` en `reset --hard` (Windows) of `rsync` (ext4: elk
   bestand met een andere grootte of wijzigingstijd wordt teruggezet).
2. **Niet-gevolgde en genegeerde bestanden** gaan weg met `clean -ffdx` (Windows) en `rsync --delete` (ext4),
   behalve de namen in `trialKeep`: `node_modules`, `.angular`, `.nx`, `.turbo`, `.parcel-cache`, `.gradle`.
   Dat zijn caches waarvan de inhoud bij de bron hoort; al het andere dat git negeert wordt niet gespaard.
3. **Controle achteraf**: na het resetten moet `HEAD` precies de proef-merge zijn en `git status --porcelain`
   leeg. Is dat niet zo (bijvoorbeeld een cache die niet in `.gitignore` staat), dan is het resetten een fout
   en wordt de map opnieuw gemaakt: trager, maar nooit onzeker.
4. **Een andere lockfile** (`package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `composer.lock`, op elke diepte)
   tussen de vorige commit en deze gooit ook de caches weg (`keptCaches=false`; in WSL gaat dat als `$4=0` mee
   naar het script). Een `node_modules` van andere afhankelijkheden blijft dus nooit staan. `npm ci` wist
   `node_modules` sowieso zelf.
5. **Restrisico**: een cache die in `trialKeep` blijft, kan een fout bewaren (een kapotte `node_modules` na
   een afgebroken `npm install`). Gevolg is een ronde die faalt, geen ronde die ten onrechte slaagt; een
   de map handmatig weghalen (of 14 dagen niets doen) geeft een schone start. rsync vertrouwt grootte en
   wijzigingstijd; een test die een gevolgd bestand wijzigt met dezelfde grootte én `touch -r`-tijd zou
   ongemerkt blijven, en dat doet geen gewone test.

Tests: `merge_queue_persistent_test.go` (hergebruik, overblijfsels weg, caches blijven, lockfile, bezette en
verdwenen map, opruiming) en `wsl_persistent_script_test.go` (het script op Linux).

### Metingen (26 nov. 2026)

Echte WSL (Ubuntu-24.04, 4 processors), de checkout van deze repository (1614 bestanden zonder `node_modules`),
Windows 11 met de app als proces; drie rondes na elkaar op verschillende commits (`main~6`, `main`, `main~3`)
via `MergeQueue.runTests`. "Voor" is de situatie van vóór #35 (elke ronde een nieuwe map en kopie, die daarna
weggaat); "na" is de blijvende map, met de kopie al van een eerdere ronde (de allereerste ronde kopieert
alles en kost evenveel als "voor"). De tijden zijn `CheckoutMs` en `DurationMs` uit `QueueTest`.

| Commando | Voor: checkout + commando | Na: checkout + commando |
|---|---|---|
| `true` (alleen de kopie) | 0,7–1,0 s + 3,7–3,9 s | 0,4–0,6 s + 2,3–2,6 s |
| `cd frontend && npm ci` | 0,7–0,8 s + 13,9–15,7 s | 0,4–0,6 s + 11,8–13,0 s |

Dat is 1,3–2 s per ronde winst, vooral doordat de kopie naar ext4 nu alleen bijwerkt (rsync: ruim een seconde
voor 1614 bestanden op 9P, tegen enkele seconden voor opnieuw kopiëren) en `git worktree add` wegvalt. `npm ci`
zelf wint niets: het wist `node_modules` en gebruikt de npm-cache in `~/.npm`, die ook voor deze wijziging al
warm bleef. De winst van de blijvende map zit dus vooral in de kopie, en in commando's die `node_modules` of
`.angular` hergebruiken (`ng build` na `ng test`). Een repository met grotere bronnen wint meer: de kopie
schaalt met het aantal bestanden, rsync met het aantal wijzigingen.
