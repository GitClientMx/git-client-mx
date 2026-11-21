# Agents: de rest van de levenscyclus

De cockpit (16), de botsingen (19), de wachtrij (20 tot 22), best-of-N (23), het dossier (24) en de
grenzen (25) dekken wat er gebeurt *nadat* een agent werkt. Wat nog ontbreekt: het *aanleveren* van
werk, het *bijsturen* tijdens het werk, en het *terugdraaien* van een agent die de verkeerde kant op
gaat.

## 40. Commit-splitser

**Probleem.** Een agent levert vaak één grote commit, of een hoop `wip`. Voor de merge wil je
logische commits: eerst de refactor, dan de feature, dan de tests. Nu doe je dat met de hand in
Changes, hunk voor hunk. Het staat al als idee onder 16 en is nog niet gebouwd.

**Idee.** In het dossier van een agent-branch (24) en in Changes een knop **Split into commits…**.
De app geeft Claude de diff van `base..head` (of de ongecommitte wijzigingen) en vraagt om een
indeling: een lijst commits, elk met een bericht en de hunks die erbij horen. De gebruiker ziet het
voorstel als een rij kaarten, versleept hunks tussen kaarten, past een bericht aan en bevestigt.
Daarna bouwt de app de commits.

**Sluit aan op.**
- Stagen per hunk en per regel bestaat al in Changes (de patchopbouw die de hunk-knoppen gebruiken).
- Het bouwen kan zonder de werkmap te raken: per commit een kopie van de index als
  `GIT_INDEX_FILE` met `apply --cached` en `commit-tree`, zoals de snapshots (30). Pas aan het eind
  gaat de branch met `update-ref` naar de nieuwe keten.
- Een herstelpunt en een snapshot ervoor, en Ongedaan maken erna (2).
- Een controle die geen Claude nodig heeft: de boom van de laatste nieuwe commit moet gelijk zijn
  aan de boom van de oude `head`. Zo niet, dan breekt de app af. Dat is de garantie dat er niets
  verloren ging.

**Eerste stap.** Zonder Claude: een dialoog die de hunks van een bereik laat verdelen over N
commits en de boom-controle doet. Claude erbij als voorstel komt daarna, met `SuggestMessage` als
voorbeeld voor de berichten.

**Risico.** Hunks die van elkaar afhangen (een functie en de aanroep ervan). De splitsing hoeft
niet te compileren per commit, maar de app kan wel vragen of de gebruiker per commit de tests wil
draaien (een `git rebase --exec` achteraf, zie 35).

## 41. Terugspoelen per prompt

**Probleem.** Een agent gaat na je derde instructie de fout in. Je wilt terug naar de stand van
vóór die instructie, in de worktree, zonder dat de agent opnieuw begint. Claude Code heeft eigen
checkpoints, maar die zie je niet naast git en ze gaan niet over de rest van de repository.

**Idee.** De hooks (`internal/services/agent_hooks.go`) melden `UserPromptSubmit` en `Stop`. Bij
elke `UserPromptSubmit` maakt de app een snapshot van die worktree met als reden de eerste regels
van de prompt. In de cockpit staat per agent een tijdlijn: *prompt, snapshot, prompt, snapshot*.
**Rewind to here** zet de bestanden terug (met de bescherming van Restore: niets overschrijven dat
sinds die tijd veranderde zonder eerst een snapshot te nemen).

**Sluit aan op.**
- `SnapshotService` en `KeepSnapshots` (30) doen het zware werk; het gaat om *wanneer* en *met welk
  label*. De refs staan al per worktree.
- De terminal-tab toont al `working`, `idle` of `asking` (22).

**Eerste stap.** Een snapshot op `UserPromptSubmit` met de prompt als reden, en de lijst in het
detailpaneel van de worktree. De tijdlijn met knop is daarna een kleine stap.

**Risico.** Veel snapshots. De bewaartijd en een maximum per worktree moeten zijn ingesteld; een
snapshot met een gelijke boom wordt al overgeslagen. Een rewind kan commits niet terugdraaien: dat
blijft Reset (3). Zeg dat in de knop.

## 42. Meldingen als een agent op je wacht

**Probleem.** Een agent die om toestemming vraagt of klaar is, merk je pas als je in de cockpit
kijkt. Dat is het ergste soort wachttijd: stil en onzichtbaar.

**Idee.** Een Windows-melding en een teller op het pictogram in het systeemvak wanneer een agent
overgaat naar *asking*, *done* of *blocked* (via `report_status`), of wanneer een wachtrij-item
klaar of gefaald is. Een klik opent de cockpit bij die agent. Per soort aan of uit in Instellingen,
en niet als het venster al vooraan staat.

**Sluit aan op.** `Terminal.prompt` komt al uit de hooks. `autostart` en de splash in
`internal/desktop` laten zien dat de app al met het besturingssysteem praat. Voor macOS en Linux
(38) is dit een trait per platform, net als het opslaan van sleutels.

**Eerste stap.** Eén melding voor `asking`, want dat is waar de agent letterlijk stilstaat.

## 43. Taakrij: opdrachten klaarzetten voor agents

**Probleem.** **New agent…** (23) start een agent nu direct. Wie tien taken heeft, start er niet
tien: de machine en het abonnement houden dat niet vol. Je typt de opdrachten op de achtergrond in
een notitie en start ze met de hand.

**Idee.** Een lijst taken per repository: titel, opdracht, het aantal pogingen (1 tot 3, zoals
best-of-N), en een optionele afhankelijkheid ("pas starten als *schema* gemerged is"). De app start
er hoogstens N tegelijk (instelling, standaard 2) en pakt de volgende zodra een agent `done`
meldt of een wachtrij-item landt. Een taak is een *plan*, geen proces: de gebruiker kan hem
herordenen, schrappen of nu starten.

**Sluit aan op.** `CreateAgents` doet het starten al, alles-of-niets, en bewaart de groep in de
instellingen van de app (`agentGroups`). De rij komt daarnaast in dezelfde `settings.json`, niet in
de repository (een agent zou hem anders zelf kunnen aanpassen, zoals bij het testcommando en 25).

**Eerste stap.** De rij en een knop **Start next**; de automatische start (en de afhankelijkheid)
pas daarna.

**Risico.** Een agent die nooit `done` meldt blokkeert de rij. Daarom een eigen tijdslimiet, en de
mogelijkheid de taak als *overgeslagen* te markeren.

## 44. Agent-ketens (gestapelde branches)

**Probleem.** Agent B moet voortbouwen op wat agent A deed, voordat A in main zit. Nu start B vanaf
main en mist de wijziging, of de gebruiker merget A eerst en wacht.

**Idee.** **New agent on top of this agent…**: B krijgt een branch vanaf A (`agent/b` op
`agent/a`). De cockpit toont de keten. De wachtrij weet dat B niet vóór A kan landen. Landt A, dan
rebaset de app B op main (in de proef-merge, zoals de wachtrij nu al doet, niet in de worktree
van B), en test hem opnieuw.

**Sluit aan op.** De proef-merge met `merge-tree` en `commit-tree` (20) werkt op commits en kent
dus al een "basis"; die moet dan de ouder-branch kunnen zijn. De merge-volgorde is de enige echte
nieuwigheid.

**Eerste stap.** Alleen het *tonen* van de keten en het blokkeren van de merge van B zolang A er
niet is. Het opnieuw rebasen komt daarna.

**Rebase onto (gebouwd).** Na een squash- of rebase-merge van A op de forge zit A's top niet in main en blijft B geblokkeerd.
In de cockpit staat dan **Rebase onto <basis>…** bij die regel: de dialoog toont de eigen commits van B die worden
afgespeeld, en blockers (niet-gecommitte wijzigingen, een draaiende agent, een merge-commit in het bereik, een ouder die
al gemerged is). Het speelt ze af in de worktree van B en wist de koppeling met A. Gepushte commits vragen een vinkje.
Bij een conflict loopt de rebase door in de worktree van B; is hij af (of rebaset de gebruiker B zelf op de basis), dan
houdt A B niet meer tegen: de bewaking kijkt naar het punt waar B van A afsplitste, niet naar A's top. Er is geen Undo-regel: de
oude top staat in de reflog en in Lost & found.

**Risico.** Hoog: het raakt de wachtrij, en de belofte "wat landt is precies wat getest is" moet
blijven staan. Daarom staat dit onderaan de agent-kant.
