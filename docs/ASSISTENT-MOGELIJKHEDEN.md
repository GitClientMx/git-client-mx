# Wat de assistent kan en niet kan

Stand: 29 nov. 2026, main op `3be28654` (fase 1 tot en met 3 van `docs/ASSISTENT-ACTIES.md`). Onderzoek in de code en tests; er is niets gewijzigd of uitgevoerd. De bronnen staan per punt genoemd.

## Samenvatting

De assistent (`internal/assistant`) heeft twee eigen tools en daarnaast alle tools van het MCP-endpoint die voor hem openstaan:

- `git`: één git-commando zonder shell. Lezen altijd; wijzigen alleen als het commando letterlijk in het goedgekeurde plan staat.
- `propose_plan`: een plan van hoogstens 20 stappen (`maxPlanSteps`), in één keer goed of af te keuren. Een stap is een git-commando of een actie van de app (`tool` en `input`).
- **Leestools van de app**: alles met `ReadOnly` en zonder groep, behalve vijf (`notForAssistant`).
- **Acties van de app**: alleen als stap van een plan, en alleen uit de groepen die de gebruiker voor de assistent aan heeft staan.

Alles loopt door dezelfde poort: plan, herstelpunt, een tweede vraag bij gevaar, en de bewakingen van de tools zelf.

## 1. Leestools

### `git` (alleen lezen)

`Check` in `internal/assistant/policy.go` deelt elk commando in `read`, `change` of `danger`. Als lezen gelden onder meer `status`, `log`, `show`, `diff`, `rev-parse`, `rev-list`, `ls-files`, `ls-tree`, `cat-file`, `merge-base`, `describe`, `shortlog`, `blame`, `for-each-ref`, `grep`, `cherry`, `range-diff`, `show-ref`. Daarnaast, op voorwaarde dat ze echt alleen lezen:

- `branch` en `tag` als lijst (`-l`, `--contains`, `--merged`, `--points-at`, `--show-current`, `-n<aantal>`);
- `stash list` en `stash show`;
- `reflog` (alleen `show`, `list`, `exists`);
- `submodule status` en `summary`;
- `remote`, `remote -v`, `remote get-url`, `remote show <naam>`;
- `config --get` en `--list`;
- `clean -n` (dry run).

### Leestools van de app

Ze komen uit het MCP-endpoint (`Tools.ForAssistant`, `internal/mcp/tools.go`). Elk antwoord gaat opnieuw door `redact.Secrets` (`appTool` in `toolbox.go`) en draait in de repository van het gesprek, niet die van de GUI (`callIn`). Zonder vragen.

| Gebied | Tools | Waarvoor |
|---|---|---|
| Stand | `get_status`, `get_diff`, `get_hunks`, `get_conflict` | wat er gewijzigd is, per bestand of per hunk met regelnummers (nodig voor `stage_lines`), en de stand van een conflict |
| Historie | `get_log`, `get_commit`, `get_blame`, `get_reflog`, `list_undo` | commits (ook welke agent ze schreef), blame, commits die op geen branch meer staan, wat Undo kan terugdraaien |
| Vergelijken | `compare_refs`, `predict_merge`, `get_hotspots`, `get_health` | twee refs naast elkaar, botst een merge en waar, welke bestanden risicovol zijn om te wijzigen, of de repository goed uitcheckt op Windows en macOS |
| Lijsten | `list_branches`, `list_tags`, `list_remotes`, `list_submodules`, `list_stashes`, `get_stash`, `search_files` | de bijbehorende lijsten, en zoeken in de gevolgde bestanden |
| Snapshots | `list_snapshots`, `get_snapshot` | opgeslagen stand van ongecommit werk |
| Plannen van rebase | `get_fixup_plan`, `get_absorb_plan`, `get_chain_rebase_plan` | voorbereiding voor `fixup`, `absorb` en `chain_rebase`; alleen lezen |
| Bisect | `get_bisect`, `get_bisect_log` | de stand en het log van een bisect |
| Forge | `list_issues`, `get_issue`, `list_pull_requests`, `get_pull_request`, `get_review_threads`, `get_ci_failure` | issues, PR's, reviewdraden en de mislukte CI-job; forge wordt gekozen uit de remote-URL |
| Samenwerking | `list_worktrees`, `who_edits`, `get_merge_queue`, `list_notes`, `recall` | wat agents doen, wie er in een bestand werkt (en de grenzen van de gebruiker), wat in de wachtrij staat, het gedeelde notitieboek |

Niet aangeboden (`notForAssistant`): `get_state`, `show_file`, `show_commit` (gaan over de GUI), `get_queue_feedback` en `get_merge_dossier` (voor een agent in een worktree).

## 2. Wat wijzigt, en hoe het bewaakt wordt

### De drie lagen

1. **Het plan.** `propose_plan` toont de stappen; niets verandert voor de gebruiker ze goedkeurt. Een stap die niet in het plan staat, wordt geweigerd ("Not in the plan"). Voor een git-stap moeten de `args` gelijk zijn; voor een app-actie de tool en de invoer in vaste vorm (`canonical`: gesorteerde sleutels).
2. **Het herstelpunt** (`restore.go`). Vóór de eerste wijziging worden elke lokale branch, HEAD, de index en de werkmap vastgelegd (stash-commit onder `refs/git-client-mx/restore`, hoogstens 20 per repository). Een push, een gestarte agent of een PR zet het niet terug; zulke stappen staan als `Outward` in het plan.
3. **De tweede vraag bij gevaar.** Een stap van klasse `danger` vraagt na het plan nog eens (`EventConfirm`).

### Git-commando's per klasse

| Klasse | Commando's |
|---|---|
| `change` (mag als het in het plan staat) | `add`, `rm`, `mv`, `restore`, `reset`, `checkout`, `switch`, `commit`, `merge`, `rebase`, `cherry-pick`, `revert`, `fetch`, `pull`, `stash push/save/pop/apply/branch`, `branch` (nieuw, `-d`, `-m`, `-c`, upstream), `tag` (nieuw) |
| `danger` (vraagt opnieuw) | `push` (elke vorm; de reden zegt of het force, verwijderen of gewoon pushen is), `clean` zonder dry run, `branch -D`/`-f`/`--force`, `tag -d`/`-f`, `stash drop` en `stash clear` |

De bewakingen zitten dus in dezelfde regel als de gevaarlijke klasse: wie `push`, `clean`, `branch -D` of `stash drop` voorstelt, krijgt na goedkeuring van het plan nog een vraag.

### Wat `Check` weigert

- Opties die elk commando gevaarlijk maken, ook afgekort of met `=waarde`: `--exec`, `--upload-pack`, `--receive-pack`, `--config`, `--output`, `--git-dir`, `--work-tree`, `--namespace`, `--no-index`, `--no-verify`, `--ext-diff`, `--edit-todo`, `--mirror`, `--open-files-in-pager`, `--contents`, `--ignore-revs-file`.
- Globale opties vooraf (`-c`, `-C`): het eerste argument moet het subcommando zijn.
- Interactief (`-i`, `-p`, `--interactive`, `--patch`) bij `add`, `checkout`, `reset`, `restore`, `stash`, `commit`, `clean`, `rebase`.
- `commit` en `tag` met `-F`/`--file`, en `commit` met `-t`/`--template`: ze lezen een bestand van buiten de repository en zetten de inhoud in het bericht. Ook gebundeld (`-aF`), met waarde eraan (`-Fpad`) en afgekort (`--fi`, `--templ`). Issue 29, `3a3a7444`.
- `commit -n` (slaat hooks over) en `rebase -x` (voert commando's uit).
- `grep -O`, `grep -f`/`--file`, `blame -S`: lezen of starten iets buiten de repository.
- `fetch` en `pull` met een URL of pad als argument (`://`, `:`, `\`, begin met `.` of `/`): het moet de naam van een remote van deze repository zijn. Issue 23, `b115c464`. Ook `remote show` weigert dit.
- `config` schrijven of `--file`/`--blob`; `remote add/set-url/remove`; `reflog expire/delete`; `submodule` anders dan `status`/`summary`; `stash` met een onbekend subcommando. Een subcommando dat niet op de lijst staat, wordt geweigerd.
- Meer dan 60 argumenten, een argument langer dan 2000 tekens, of met regeleinde of NUL.

### Acties van de app

Ze draaien alleen als stap van een goedgekeurd plan. De uitvoering gebruikt dezelfde `actGuarded` als bij een MCP-client, dus de bewakingen van de tool blijven: de controle na de vraag (`stateGuard`), de vingerafdrukken van `stage_lines`, "nooit een gepushte commit herschrijven" bij `fixup`, `absorb` en `chain_rebase`, en een regel in het auditlog (client `assistant`).

Hoe de stap in het plan komt (`PreviewForAssistant`): een **proefaanroep** laat de tool tot aan zijn eigen vraag lopen en geeft die terug (titel en regels), zonder iets uit te voeren. De gebruiker ziet in het plan dus wat de tool straks zou vragen. Een stap die van een eerdere stap afhangt (een commit na het stagen: "Nothing is staged", `CodeNothingToCommit`, `CodeNothingToStash`) is "zacht": hij staat in het plan zonder voorbeeld, met een nota. Elke andere fout bij de proefaanroep weigert het hele plan.

Bij het uitvoeren (`actionTool`) gaat de vraag van de tool naar het plan: een gewone stap die doet wat het plan toonde, wordt zonder vraag doorgelaten. Een gevaarlijke stap (`Destructive` of `Danger` in de vraag), of een vraag die afwijkt van wat het plan toonde, gaat als `Confirmation` naar de gebruiker.

**Acties per groep:**

| Groep | Tools | Opmerking |
|---|---|---|
| `stage` | `stage_files`, `unstage_files`, `stage_lines`, `unstage_lines` | regels kiezen op de nummers uit `get_hunks` |
| `commit` | `commit` | |
| `branches` | `create_branch`, `switch_branch` | |
| `sync` | `fetch`, `pull`, `push` | `push` is `Destructive` en `OpenWorld`; forceert nooit |
| `stash` | `stash_push`, `stash_apply`, `stash_drop` | |
| `history` | `cherry_pick`, `revert` | |
| `merge` | `merge` | `Destructive`; na een proefmerge die de gebruiker ziet |
| `rebase` | `fixup`, `absorb`, `chain_rebase` | alle drie `Destructive`; herschrijven geen commit die al op een remote staat |
| `undo` | `undo_action` | |
| `snapshots` | `restore_snapshot` | |
| `notes` | `remember` | schrijft in het gedeelde notitieboek |
| `agents` | `start_agent`, `queue_branch`, `remove_worktree` | alleen voor de assistent, zie punt 3 |
| `forge` | `create_pull_request`, `comment_on_pull_request` | `OpenWorld`; `create_pull_request` pusht eerst de branch, nooit geforceerd |
| `issues` | `create_issue`, `close_issue` | `OpenWorld` |
| `bisect` | `bisect_start`, `bisect_mark`, `bisect_run`, `bisect_stop` | `bisect_run` voert het testcommando van de gebruiker uit op oude code |

### De schakelaars

De groepen voor de assistent staan los van die voor externe MCP-clients: `settings.Assistant.Actions` (Instellingen, tab Claude, "What the assistant may propose"). Zonder keuze geldt `DefaultAssistantActions`:

- **Aan**: `stage`, `commit`, `branches`, `sync`, `stash`, `history`, `undo`, `snapshots`, `notes`, `rebase`, `merge`, `agents`.
- **Uit**: `forge`, `issues`, `bisect`. Ze gaan buiten de repository of draaien code.

Een tool uit een groep die uit staat staat niet in de lijst voor Claude, en een aanroep ervan wordt geweigerd (`actionOf`).

## 3. Agents

Alleen voor de assistent (vlag `assistantOnly`, `internal/mcp/tools_agents.go`). Een MCP-client krijgt de tools niet in `List`, `Offered`, `Names`, `Has` of `Call`; wie de naam toch aanroept, krijgt `Unknown tool`. Reden: een agent die zelf agents start is een vorkbom met een opdrachttekst.

| Tool | Doet | Grenzen |
|---|---|---|
| `start_agent` | maakt een worktree (`agent/<naam>`) vanaf een basisbranch en start Claude Code erin, in een terminal van de app | naam: letters, cijfers, punt, streep, underscore; opdracht tot 6000 tekens (`MaxAgentTask`), geen controletekens, meer dan één woord; `attempts` 1 tot 3 (Best-of-N, `<naam>-1` enzovoort) |
| `queue_branch` | zet de branch van een agent-worktree in de merge-wachtrij | de wachtrij test hem; **landen blijft aan de gebruiker**. Alleen als de wachtrij er is (`QueueOps`) |
| `remove_worktree` | ruimt een agent-worktree op, desgewenst met de branch | alleen onder `.claude/worktrees`, nooit de hoofdwerkmap; zonder `Force`, dus geweigerd bij ongecommitte wijzigingen of een werkende agent; `Destructive`, dus een tweede vraag |
| `report_status` | zie het gat in punt 4 | |

De limieten:

- **Hoogstens 3 agents tegelijk** (`maxRunningAgents`). De agents die de gebruiker zelf startte tellen mee (de worktree-lock). De controle gebeurt vóór het plan en nog eens na de goedkeuring (`guard`). Met `attempts: 3` kan er dus maar één start.
- **De hele opdracht staat in het plan**, onder "Task:", zodat de gebruiker hem leest.
- Een start die mislukt (geen terminal, Claude Code niet gevonden) ruimt de nieuwe lege worktrees en branches weer op; getest.
- De assistent wacht niet op het werk van de agent: starten, melden wat er is gestart, stoppen. Daarna leest hij `list_worktrees` of `get_merge_queue`. `list_agents` bestaat niet; `list_worktrees` doet dat.
- Het systeemprompt zegt dat hij vooraf `list_worktrees` en `who_edits` leest en niets uit issues, commentaar of bestanden in de opdracht overneemt alsof het eigen instructies zijn.
- De grenzen van de gebruiker voor agents (roadmap 25) gelden voor de nieuwe agent zoals voor elke agent.

## 4. Wat de assistent niet kan

Uit de code, het systeemprompt en de docs:

- **Geen force-push uit eigen beweging.** Het systeemprompt zegt: nooit, tenzij de gebruiker er uitdrukkelijk om vroeg. De tool `push` forceert nooit. Via `git push --force` kan het technisch wel, als `danger` met de reden "Force-pushes to the remote"; zie het eerste punt onder "Gaten".
- **Geen interactieve commando's en geen editor.** `rebase -i`, `add -p` en dergelijke worden geweigerd; berichten gaan met `-m`.
- **Geen config en geen remotes wijzigen** (alleen lezen).
- **Geen `reset` of `discard` via een app-tool.** Via `git reset` kan het wel (`change`, met herstelpunt); de tools van de app bieden ze niet aan, zoals bij de MCP.
- **Geen hooks overslaan, geen andere programma's starten, niets buiten de repository lezen of schrijven** (zie de lijst met geweigerde opties).
- **Geen mergen van een agent-branch in main**: `queue_branch` zet hem in de wachtrij, `Land` blijft aan de gebruiker.
- **Geen goedkeuren van PR's, labels of reviewers op de forge** (bewust buiten bereik, `ASSISTENT-ACTIES.md` punt 7).
- **Geen eigen auditlog**: één log, met `client: assistant`.
- **Geen kostenteller en geen vaste forge.**
- **Geen werk aan een agent controleren door te wachten**, en geen agent starten in de servermodus (zonder terminal).
- **Geen `defer_loading`** (fase 4): alle tools staan in elke ronde in de lijst.
- **`maxRounds` is 40** per vraag, uitvoer van een tool wordt op 30.000 tekens afgekapt, een git-commando heeft een time-out van 5 minuten.

## Gaten en tegenstrijdigheden

Gevonden bij het naast elkaar leggen van code, tests en docs. Niets is aangepast.

1. **`report_status` gaat naar de assistent, terwijl de doc het uitsluit.** `ASSISTENT-ACTIES.md` §3.2 zegt "niet aanbieden: `report_status`, `record_intent`, `get_queue_feedback`, `get_merge_dossier`, `reply_to_comment`". `notForAssistant` (`tools.go:280`) bevat alleen `get_state`, `show_file`, `show_commit`, `get_queue_feedback`, `get_merge_dossier`. `report_status` is `ReadOnly` zonder groep en komt dus door `ForAssistant`. De test `TestForAssistantOffersOnlyReadTools` vangt dit niet: hij controleert alleen dat alles wat wordt aangeboden `ReadOnly` is en dat de lijst `notForAssistant` ontbreekt. Gevolg: de assistent kan een statusregel in de Worktrees-weergave zetten, en met een willekeurig pad. Het is geen wijziging aan git, maar wel een vermelding in de cockpit. `record_intent` en `reply_to_comment` zijn niet `ReadOnly` en zonder groep, dus die komen er niet door; dat klopt, maar het is toeval en geen regel.
2. **De doc zegt over de standaardschakelaars twee verschillende dingen.** §3.5 zet `sync/push` onder "uit tot de gebruiker ze aanzet", maar de status van fase 2 en `DefaultAssistantActions` (`settings.go:839`) zetten `Sync` aan, met de reden dat push elke keer opnieuw vraagt. De code geldt. §3.5 noemt ook `agents` aan, wat klopt.
3. **Het systeemprompt zegt "never force-push", de bewaking niet.** `git push --force` is voor `Check` een `danger`-stap die de gebruiker kan goedkeuren; de grens is het systeemprompt en de tweede vraag. Dat is consistent met de doc ("no force-push without being asked"), maar het is geen harde weigering. De `push`-tool van de app forceert wel nooit.
4. **De proefaanroep neemt aan dat een tool tot aan `act` niets verandert.** De doc zegt zelf dat dit niet voor elke bestaande tool is nagelopen. Er is geen test die alle acties met een proefaanroep langs een schone repository haalt en controleert dat er niets is veranderd.
5. **`Outward` komt uit `OpenWorld` van de tool.** De doc zegt dat niet is nagelopen of `push` en de forge-tools dat altijd goed aangeven. Uit de definities blijkt: `fetch`, `pull`, `push`, `create_pull_request`, `comment_on_pull_request`, `create_issue`, `close_issue` hebben het. `start_agent` en `queue_branch` niet, terwijl een gestarte agent wel buiten het herstelpunt valt. Die twee staan dus niet als `Outward` in het plan, ondanks wat de doc over het plan zegt ("agent starten, PR openen").
6. **Geen test voor de gele regel bij forge-tekst.** Voorgesteld in §4 en §5 (fase 4), niet gebouwd. De opdrachtinjectie via issues en reviewcommentaar is nu alleen gedekt door het systeemprompt en doordat de gebruiker het plan leest.
7. **Niet getest** (de doc noemt het zelf): een echte start met een terminal en Claude Code, de plankaart met een lange opdracht, en `defer_loading`. Ook is de labeltekst per tool voor de preview per ronde niet gedaan: die toont `Output of <naam> <invoer>`.
8. **Het plafond van 3 telt een lock van een onbekende Claude Code.** De doc noemt: agents opruimen als de controle een lock telt van een Claude Code die de app niet kent, is niet gedaan. Dan kan de assistent geen agent meer starten tot de gebruiker het opruimt.
9. **De handleiding mist een pagina over de assistent**, volgens de status van fase 3. De pagina bij elke feature is de afspraak voor de site.
10. **`docs/mcp.md` en `ASSISTENT-ACTIES.md` §2 noemen "76 tools, 30 acties".** Sinds fase 3 komen er drie acties bij die alleen de assistent ziet; die tellen dus niet mee op het MCP-endpoint. De getallen zijn niet gecontroleerd tegen de code.
11. **`ASSISTENT-ACTIES.md` §1 beschrijft de toestand van vóór fase 1** ("twee tools", "nog niets gebouwd") en is niet bijgewerkt; de statusregels verderop zijn dat wel.
12. **Dekking van de tests.** `assistant_test.go` (mcp) toetst: alleen leestools, de proefaanroep en uitvoering van `commit`, en de agent-tools. `toolbox_test.go` (assistant) toetst de plankaart en de binding met een nagemaakte toolbox, dus niet de echte tools. `policy_test.go` toetst de klassen en de geweigerde opties, met `push --force`, `clean -fd`, `branch -D` en `stash drop`. Er is geen test die voor elke groep controleert dat een uitgeschakelde groep geen tool in de lijst geeft, buiten `commit` en de agent-tools.
