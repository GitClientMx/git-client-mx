# Security-review (issue 101)

Stand 15 dec. 2026, na ronde 9. Handmatige review van de code, geen volledige audit. Elke reparatie staat in een commit op de agent-branch en is door `scripts/agent-test.sh --all` (met lint) gekomen. Niets is in de draaiende app geprobeerd: alles is met tests gecontroleerd. Een vervolg over het reageren op een issue staat in #103.

## De zeven punten uit het issue

| # | Stand | Wat er gebeurd is |
|---|---|---|
| 1 | Opgelost (`66e0bceb`) | De servermodus start niet met een `WAILS_SERVER_HOST` die geen loopback is (`desktop.CheckServerHost`); de controle staat in `main.go` vóór Wails start. |
| 2 | Opgelost (`66e0bceb`) | De installer staat in `%LocalAppData%\git-client-mx\update`. `PrepareDir` weigert een symlink en zet rechten recht (op Linux). De hash wordt vlak voor het starten opnieuw gecontroleerd (`Fetch` en `VerifyFile`). De TOCTOU is kleiner, niet weg. |
| 3 | Opgelost (`94631463`) | Het geheim van de SessionStart-hook staat in een curl-configbestand (0600) en niet op de commandoregel. De hooklistener weigert een andere `Host` dan zijn eigen adres. |
| 4 | Deels (`94631463`) | Het askpass-token wordt in vaste tijd vergeleken. Herkomst tonen in het askpass-venster is niet gedaan. |
| 5 | Bevestigd en opgelost (`94631463`, `d4271a53`) | `Undo` schreef via een symlink buiten de repository. Zie hieronder. |
| 6 | Bewust niet gewijzigd | De config gaat al via `SecureClipboard` en wordt na een minuut gewist. Wat rest is het token in het commando dat je plakt. Een omgevingsvariabele is een alternatief, maar of Claude Code daar goed mee werkt is niet nagegaan. |
| 7 | Opgelost (`94631463`) | Procedure voor het vervangen en intrekken van de updatesleutel in [ONDERTEKENEN.md](ONDERTEKENEN.md). Intrekking op afstand kan niet: bij een gelekte sleutel moet de gebruiker de nieuwe installer zelf downloaden. |

### Punt 5 in het kort

`filepath.Join(root, pad)` volgt een symlink in een map van het pad stilzwijgend. Het scenario: een ongetrackt bestand `data/evil` wordt weggegooid, daarna wordt `data` een symlink naar een map buiten de repository, en `Undo` maakt het bestand terug daarbuiten. Twee helpers in `internal/services/path_in_root.go`:

- `joinInRoot`: de mappen boven het pad moeten na het volgen van symlinks binnen de root blijven. Het laatste deel wordt niet gevolgd, zodat een symlink als bestand weg kan.
- `joinReadable`: ook een symlink als bestand moet binnen de root blijven. Voor lezen en overschrijven.

Toegepast op undo, snapshot-restore, conflicts, adversary, images, zoekcontext, de editor en `mutation_check`. Symlinks in tests staan in een tijdelijke map, nooit in de repository (Vite loopt er anders over).

## Extra bevindingen uit de vervolgrondes

| Wat | Commit | Reparatie |
|---|---|---|
| `report_status(done)` startte het testcommando zonder goedkeuring op elke worktree | `99269891` | Alleen een worktree onder `.claude/worktrees` gaat vanzelf in de merge-rij; zelf in de rij zetten kan nog. |
| Kloon met submodules met een git zonder de fixes voor CVE-2024-32002 en CVE-2025-48384 | `99269891` | Geweigerd onder de versie met de fix, per git-lijn (`Version.SafeForSubmoduleClone`): 2.43.7, 2.44.4, 2.45.4, 2.46.4, 2.47.3, 2.48.2, 2.49.1, 2.50.1. Een distro-git met een eigen versienummer wordt voorzichtig geweigerd. |
| De download-client van de forge volgde een redirect naar een naam die naar een privé-adres wijst | `99269891` | De dial weigert dat; alleen de host van het eerste verzoek mag privé zijn (een forge op het LAN). |
| Klonen met een host die met `-` begint (`ssh://-oProxyCommand=…`) | `d4271a53` | Geweigerd via `git.ErrDashHost`. |
| `blame`, `log -S/-G` en de geheimen-zoekactie starten een `diff.<x>.textconv` uit de repo-config | `d3f8f274` | `--no-textconv`, met git 2.54 bewezen. |
| `ImportClaudeMD` volgde een symlink en bewaarde geheimen in een notitie voor agents | `d3f8f274` | `joinReadable` en `redact.Secrets`. |
| De omschrijving van een stap in de "vast"-melding kon een geheim tonen | `d3f8f274` | `redact.Secrets`. |
| `git status` startte een `filter.<x>.clean` uit de eigen `.git/config` al bij het openen, vóór de waarschuwing (met git 2.54 bewezen) | `3f9d4236` | Config-bewaking in de `Runner` (`Workspace.configGuard`): zolang de risicovolle config niet vertrouwd is, krijgt elke git-aanroep de `filter.*`- en `alias.*`-commando's leeg mee. `alias.lfs` en `alias.subtree` tellen nu als risicovol. Een repository met `git lfs install --local` toont zonder Trust mogelijk LFS-bestanden als gewijzigd. |
| Gewone `git push` volgde `remote.<x>.push`, `push.default` en `push.followTags` uit de repo-config | `dc6c13b3` | Push met expliciete refspec naar de remote en ref waar git hem heen zou sturen (`%(push:remotename)`), zonder tags. |
| Skip-retest miste hernoemde bestanden | `dc6c13b3` | `ChangedFiles` met `--no-renames`. |
| De configwaarschuwing was een tooltip en één klik op Trust | ronde 9 | De knop heet nu "Review settings" en opent een bevestiging met alle instellingen, hun waarden en wat uit blijft; pas "Trust settings" vertrouwt. |
| Handtekeningcontrole start `gpg.program` uit de eigen config van een onvertrouwde repository | `733d8015` | `-c`-opties met de programma's uit de globale config, zolang de gebruiker de risicovolle config niet vertrouwt (`Workspace.signingContext`). Voor `VerifySignatures`, `VerifyTag` en `OutgoingLog`. |

## Bewust niet gewijzigd

- **Hooks bij Land en bij MCP `merge`.** Bij een relatieve `core.hooksPath` (husky) draait een hook uit de gelande branch. Dat is gewoon git-gedrag en de eigen werkwijze van de gebruiker; een lege `core.hooksPath` zou ook die hooks uitzetten.
- **Fork-PR met dezelfde branchnaam (Forgejo, GitLab).** `ReadPullRequest` filtert op de naam van de head-ref; een gemergede fork-PR kan zo als de eigen request tellen, waarna "branch weghalen" een branch met die naam raakt. Het scenario is smal (bevestigingsvakje, niet-beschermde branch), en een filter op forks zou eigen fork-PR's verbergen. Een mogelijke reparatie: alleen weghalen als de remote-branch nog op de `HeadSHA` van de gemergede request staat.

## Nog open (laag)

- `cmd.exe` zoekt eerst in de werkmap (`services/shell_windows.go`, `desktop/shell_windows.go`).
- `guardPrivate` werkt niet achter een proxy (`ProxyFromEnvironment` blijft actief), en de forge-API-verzoeken na detectie zijn niet tegen privé-adressen beschermd.
- De auditlog van MCP toont geen parameters, en de clientnaam is wat de client zelf opgeeft.
- De persistente WSL-kopie laat `node_modules` staan tussen testrondes, en rsync gebruikt geen `--checksum` (alleen relevant als agents niet vertrouwd worden).
- De servermodus heeft geen Origin- of Host-controle op de webserver (onbewezen, alleen de testbuild).
- `commit.template` leest elk gewoon bestand uit de repo-config; de inhoud komt ook bij de assistent en MCP.
- #6 en de herkomstregel bij askpass.
- `images.go` en `search_context.go` hebben geen eigen symlink-test, alleen de helper heeft er een. De handtekeningcontrole heeft geen service-test voor vertrouwd tegenover onvertrouwd, alleen een git-test.

## Wat gelezen is

Door mij en door alleen-lezen reviewers; elke bevinding is daarna nagelopen. Gelezen: de MCP-server en -tools, de updater, alle forge-adapters, het beleid van de assistent, `credstore`, de voice-download, de frontend op gevaarlijke plekken (geen `innerHTML`, `bypassSecurityTrust` of eigen markdown-renderer), hooks, het landpad van de merge-wachtrij en de bestandspaden in de services.

Ronde 7 las de rest van de merge queue, het push-pad, de WSL-scripts (vaste scripts, argumenten positioneel: geen injectie), `lfs_locks.go` en de frontend (geen XSS-bron, geen eval of innerHTML).

## Wat niet gelezen is

`task_waves.go` (alleen een grep), `ResetDetachedWorktree`, `desktop.RunWSL`, `adversary_langs.go`, `forge_publish.go` (push naar `PublishRemote`), `git/remotes.go` na regel 460, de Wails-vendorcode (Origin, `window.open`) en de padvalidatie van Browse, Config, Terminal en DiffTool.
