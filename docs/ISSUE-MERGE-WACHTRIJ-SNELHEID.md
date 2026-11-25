# Merge-wachtrij: tests duren te lang (checkout, Windows-shell, herhaalde rondes)

## Probleem

Tests duren in de merge-wachtrij veel langer dan lokaal. Uit de code (`internal/services/merge_queue.go`, `wsl.go`), niet gemeten:

1. Het testcommando draait standaard in de Windows-shell; WSL is een opt-in per repository. Git-processen zijn op Windows veel duurder (zie de opmerking in `wsl.go`). `wails3 task test` kost via WSL ca. 73 s.
2. Elke ronde maakt een verse tijdelijke worktree (`trialPath`, onder `%TEMP%`) en checkt die helemaal uit. Het testcommando van deze repository bevat bovendien `npm ci`, `ng test`, `ng build` en `golangci-lint`, dus alle caches beginnen steeds opnieuw. Met WSL staat de map nog op `/mnt/c` (9P, traag).
3. Tests en Claude-review lopen parallel, maar `wg.Wait()` wacht op de langzaamste: een trage review houdt het item in `testing`.
4. De wachtrij werkt één item tegelijk per repository, en `Land` zet de rest terug (`other.restart()`). Bij N agents zijn dat tot N·(N+1)/2 volledige rondes achter elkaar, terwijl de agent dezelfde tests lokaal al draaide.

## Voorstellen (op volgorde van opbrengst)

- [ ] **Meet per fase**: checkout-, test- en reviewduur in `QueueTest`/`QueueItem` en in het dossier, zodat te zien is waar de tijd zit.
- [ ] **WSL standaard aanbieden** bij het eerste testcommando op Windows als `wslReady` slaagt (nu een stille opt-in).
- [ ] **Proef-checkout op ext4** in WSL (bijv. `~/.cache/git-client-mx/trials/`) in plaats van `/mnt/c`.
- [ ] **Eén blijvende proef-worktree per repository** en `git checkout --detach <merge>`, zodat npm-/Go-caches warm blijven.
- [ ] **Niet opnieuw testen na `Land`** als de nieuwe basis schoon onder de proef-merge past en de bestandssets niet overlappen (`predict_merge`/`compare_refs`); status "ready, niet opnieuw getest". Door de gebruiker te kiezen: snelheid tegen zekerheid.
- [ ] **Speculatief testen**: item 2 testen op `base + item 1` (zoals GitHub's merge queue), zodat de rij pijplijnt.
- [ ] **Review niet blokkerend**: `ready` zodra de tests slagen, review loopt na met een eigen status.

## Voorstel voor volgorde

Eerst meten, dan WSL-standaard en ext4-checkout; de blijvende worktree en speculatief testen zijn een groter ontwerp.
