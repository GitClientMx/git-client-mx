# Dagelijks git: de gaten

Wat mensen elke dag doen en waar ik in de app (nog) geen scherm voor vond. Bij elk punt: gezocht
in `internal/` en `frontend/src` naar het commando of de weergave.

## 45. Fixup en absorb

**Probleem.** Je ziet een typfout in een commit van drie stappen terug. De nette weg is een
`fixup!`-commit en een autosquash-rebase. De meeste mensen laten het dan zo.

**Idee.** In Changes, bij gestagede wijzigingen, een actie **Fix up commit…**: een lijst van de
laatste commits, met bovenaan de commit die de aangepaste regels het laatst veranderde (uit blame).
Kies er een, en de app maakt `fixup!` en doet de rebase. **Absorb** doet dat per hunk voor alles wat
gestaged is: elke hunk gaat naar de commit die de regels het laatst raakte, en wat dubbelzinnig is,
blijft staan en wordt gemeld.

**Sluit aan op.** `internal/rebaseedit` en `InteractiveRebaseService` (35) kennen `fixup` en de
autosquash-vlag al (`internal/git/rebase.go`). Blame (34) en `git blame -L` geven de commit per
regel. Het herstelpunt en de snapshots gelden bij elke rebase al.

**Eerste stap.** Eén commit kiezen en `fixup!` plus autosquash. Absorb is daarna een lus over
hunks.

**Risico.** Een fixup op een commit die al gepusht is, herschrijft geschiedenis. De app moet dat
zeggen en weigeren boven een gepushte grens, tenzij de gebruiker het expliciet kiest.

## 46. Voorspellen of een merge botst, voor je mergt

**Probleem.** Op een agent-branch zie je een botsing vooraf (16). Op elke andere branch niet: je
begint de merge, en dan heb je conflicten.

**Idee.** In het branch-menu en in Branches naast elke branch een stil stipje: *merget schoon*,
*botst in 3 bestanden* of *al gemerged*. **Merge…** toont het aantal bestanden voordat je op de
knop drukt, met de lijst. Hetzelfde voor Pull: wat gebeurt er als ik nu pull?

**Sluit aan op.** Het werk is al gedaan voor de cockpit: `git merge-tree --write-tree` zonder
werkmap (zie het overlap-deel van `WorktreeService.List`). Compare (28) heeft de merge-base.

**Eerste stap.** Alleen bij **Merge…** en **Pull**, bij het openen van de bevestiging. Het
stipje in de hele lijst pas na meting: bij veel branches is het een zware lijst.

## 47. Branches opruimen

**Probleem.** Een repository met vijftig lokale branches, waarvan de meeste al gemerged zijn of
waarvan de remote weg is.

**Idee.** **Clean up branches…** in Branches: groepen *gemerged in main*, *remote is weg (gone)*,
*lang geen commit* (instelbaar), met de laatste commit en of er ongepushte commits op staan. Alles
vooraf aangevinkt wat veilig is, niets bij ongepushte commits. Verwijderen per groep, met Ongedaan
maken (2).

**Sluit aan op.** `internal/git/branches.go` kent de upstream en `gone`; `fetch --prune` bestaat.
Het verwijderen van een branch heeft al Ongedaan maken. Agent-branches van een verwijderde worktree
horen er ook bij (zie 29: de commits staan dan nog in de reflog).

**Eerste stap.** De groep *gemerged*, want die is het veiligst en het vaakst.

## 48. `.gitignore`, remotes, config en hooks

**Probleem.** Vier dingen waar mensen de terminal voor openen, en waar de app nu geen scherm voor
heeft (ik zocht op `gitignore`, `remote set-url` en `git config`; alleen de assistent en
Repository health raken er aan):

1. **`.gitignore`.** Een bestand in Changes negeren met een rechtsklik. En de vraag "waarom wordt
   dit bestand genegeerd?", met `git check-ignore -v` (welke regel, uit welk bestand).
2. **Remotes.** Toevoegen, hernoemen, het adres wijzigen, en een fork-opzet (`origin` en
   `upstream`). Het adres gaat eerst door `CheckSubmoduleURL`-achtige validatie (geen `ext::`,
   geen `-` vooraan).
3. **Config met herkomst.** Een lijst `git config --show-origin --show-scope`: welke waarde komt uit
   welk bestand. De meeste verrassingen (een `autocrlf` van een oud global bestand) zijn daar te
   zien. Bewerken van de veilige sleutels, en de rest alleen lezen.
4. **Hooks.** Welke hooks zijn actief (`core.hooksPath`, `.git/hooks`, husky of lefthook), en als
   een commit door een hook faalt: de uitvoer van de hook in de foutmelding, met een knop **Commit
   anyway (skip hooks)** na een bevestiging. Dat laatste is wat mensen met `--no-verify` doen, en wat
   deze app nu niet kan zeggen.

**Sluit aan op.** Repository health (31) heeft al het patroon *controle, uitleg, oplossing, Ongedaan
maken*; deze vier zijn dezelfde vorm. De identiteit en de logins (15) staan al in Instellingen.

**Eerste stap.** `.gitignore` en de hook-uitvoer bij een falende commit: dat zijn de twee die
dagelijks voorkomen.

**Risico.** `.gitignore` aanpassen raakt een gevolgd bestand. Een bestand dat al in de index zit,
blijft gevolgd: de app moet dat zeggen en `git rm --cached` aanbieden, met Ongedaan maken.

## 49. Patches uitwisselen

**Probleem.** Een wijziging als bestand delen, of een patch van een collega toepassen, zonder
remote.

**Idee.** **Copy as patch** en **Save as patch…** op een commit, een bereik (Compare, 28) of de
gestagede wijzigingen (`format-patch` en `diff`); **Apply patch…** met `git apply --3way` of `git
am`, met een voorbeeld vooraf (`--check`).

**Sluit aan op.** De diff-weergaven bestaan; alleen het bestand en `apply` zijn nieuw.

**Eerste stap.** Opslaan en klembord; toepassen daarna.

## 50. Conflictoplossingen onthouden (`rerere`)

**Probleem.** Bij een lange rebase of een terugkerende merge los je hetzelfde conflict meerdere
keren op.

**Idee.** Een instelling **Remember conflict resolutions** (`rerere.enabled`), met in de merge-editor
(5) een melding *"Dit conflict is eerder opgelost; toegepast"* en een knop om de opgeslagen
oplossing te bekijken of te vergeten (`git rerere forget`). Ook handig bij agent-branches die elke
keer opnieuw tegen main worden getest (20).

**Sluit aan op.** De merge-editor (5) en de proef-merge (20). Let op: `rerere` schrijft in
`.git/rr-cache`; op de proef-merge in een losse worktree moet dat dezelfde gedeelde map zijn.

**Eerste stap.** Alleen de instelling en de melding in de editor.

## 51. Grote repositories: sparse, partial, onderhoud

**Probleem.** Een monorepo of een repository met veel geschiedenis: clone duurt lang, de werkmap is
te groot, Windows wordt traag. Repository health (31) waarschuwt voor grote bestanden en lange
paden, maar biedt geen manier om het kleiner te maken.

**Idee.**
- **Clone met `--filter=blob:none`** (partial) en `--depth` (shallow), als keuze in **Clone…** (27),
  met een uitleg wat je daarvoor opgeeft.
- **Sparse checkout** (`git sparse-checkout`): een boom van mappen waarvan je er een paar aanvinkt.
- **Onderhoud**: `git maintenance` aan (een geplande taak op Windows), `core.fsmonitor` en
  `core.untrackedCache` voor een snelle status, en een overzicht van `count-objects -vH`. Een knop
  **Optimise** met uitleg wat hij doet.
- **Graph op schaal**: meet de graph van Historie op een repository met honderdduizenden commits
  (zie 60) en pagineer of verdun waar het nodig is.

**Sluit aan op.** De clone-dialoog, Repository health en `SyncProgress`.

**Eerste stap.** De opties in **Clone…**: dat is waar de keuze valt. Onderhoud en sparse daarna.

**Risico.** Een partial clone haalt bij Blame of een diff objecten op die er niet zijn; de app moet
dat als *wachten* tonen en niet als een fout.

## 52. Zoeken over alle repositories

**Probleem.** "In welk van mijn projecten stond die functie ook al weer?" De command palette (10)
kent alleen branches en recente repositories.

**Idee.** In de palette een zoekmodus **Search in all repositories**: `git grep` in de werkmap, of
`log -S` (33), over de recente en geopende repositories, met per resultaat de repository, het
bestand en de regel. Een klik opent de repository op die plek. Alleen lezen, afbreekbaar, met een
limiet per repository.

**Sluit aan op.** De recente lijst staat in de instellingen; `git grep` is er alleen voor LFS
(`internal/git/lfs.go`), dus een lees-pad voor tekst moet nieuw. Zoeken in de inhoud van wijzigingen
(33) is al gebouwd.

**Eerste stap.** Één repository: **Search in files** in een eigen weergave. Over alle repositories
is dan een lus.

## 53. Bladeren door de boom van een commit

**Probleem.** Een bestand zien zoals het was op een tag of commit, zonder uit te checken.

**Idee.** Bij een commit of tag in Historie een knop **Browse files**: de mappenboom op dat
moment, een bestand openen met syntax-kleuring, en daar de bestandshistorie (7) of Blame vandaan
starten. **Open in my editor** schrijft het bestand naar een tijdelijke map (alleen lezen).

**Sluit aan op.** `TreeFiles` en `TreeFileDiff` (28) kennen de boom van een commit al; Blame
(`blame -- <pad> <rev>`) heeft er een revisie voor.

**Eerste stap.** De boom en de bestandsinhoud; de koppeling met blame daarna.
