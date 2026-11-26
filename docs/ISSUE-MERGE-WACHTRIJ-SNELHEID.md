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
- [ ] **Eén blijvende proef-worktree per repository** en `git checkout --detach <merge>`, zodat npm-/Go-caches warm blijven.
- [x] **Niet opnieuw testen na `Land`** (26 nov. 2026, #36: instelling per repository, standaard uit; `merge_queue_skip.go`) als de nieuwe basis schoon onder de proef-merge past en de bestandssets niet overlappen (`predict_merge`/`compare_refs`); status "ready, niet opnieuw getest". Door de gebruiker te kiezen: snelheid tegen zekerheid.
- [ ] **Speculatief testen**: item 2 testen op `base + item 1` (zoals GitHub's merge queue), zodat de rij pijplijnt.
- [x] **Review niet blokkerend** (26 nov. 2026, #38): `ready` zodra de tests slagen, review loopt na met een eigen status.

## Voorstel voor volgorde

Eerst meten, dan WSL-standaard en ext4-checkout; de blijvende worktree en speculatief testen zijn een groter ontwerp.
