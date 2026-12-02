# Agents slimmer: werk dat 's nachts klaarstaat, en agents die van elkaar weten

De cockpit (16), de taakrij (43) en de wachtrij (20) beheren agents die de gebruiker start. Hier
komen agents bij die op eigen initiatief *voorstellen* doen, en agents die informatie delen.

## 80. Achtergrond-agents die alleen voorstellen

**Probleem.** Er is altijd werk dat nuttig is en nooit dringend: dependency-updates, flaky tests,
verouderde TODO's. Het blijft liggen omdat het nooit de volgende taak is.

**Idee.** Een lijst **Routines** per repository, elk met een opdracht en een ritme ("elke nacht",
"na elke merge", "op verzoek"). Een routine draait in een eigen worktree, binnen de grenzen van 25,
en levert hooguit een **branch in de wachtrij** op. Er landt niets: de wachtrij toetst hem zoals
elke andere branch, en 's ochtends staat er een lijstje klaar om af te wijzen of te mergen. Een
routine die drie keer achter elkaar werd afgewezen, pauzeert zichzelf (en voedt 62).

**Sluit aan op.** De taakrij (43) voor het klaarzetten, de wachtrij (20) voor de toetsing, de
grenzen (25) voor wat een routine mag aanraken, en de meldingen (42).

**Eerste stap.** Eén routine: "run de tests, en als er één faalt die eerder slaagde, maak een branch
met een voorstel." Dat vraagt geen planner, alleen een knop **Run now**.

**Risico.** Branches die zich opstapelen. Daarom maximaal N open routine-branches per repository, en
een routine start niet als zijn vorige nog open staat.

**Status (21 nov. 2026).** De eerste stap staat: `internal/services/routines.go` en de lijst Routines in
de cockpit (onder de taakrij). Eén ingebouwde routine, "Fix newly failing tests", met een opdracht die
de gebruiker kan bewerken, en een knop **Run now**. Een run maakt via `CreateAgents` een worktree
`routine-<id>-<tijd>` (zoals de taakrij) en de frontend start Claude Code erin; de opdracht noemt de
grenzen van 25 en zegt dat de agent alleen voorstelt. De branch komt in de wachtrij zoals elke agent
die done meldt (`agentDone`), dus er landt niets zonder merge. Open is: de branch bestaat, is niet
afgewezen (gebeurtenis van 62) en niet gemerged. Het maximum open routine-branches is per repository
instelbaar (standaard 3); een routine met een open branch start niet; drie afwijzingen achter elkaar
pauzeren hem, met reden en een melding (soort queue), tot de gebruiker hem hervat (schone lei). Bewust
niet: een ritme of planner, eigen routines toevoegen of schrappen, en "na elke merge".

**Status (26 nov. 2026, vervolg).** Af: eigen routines en een planner met ritme. **Add routine…** in de lijst maakt een
routine (titel, opdracht, ritme; hoogstens 20 per repository, `RoutineService.Add`), **Remove** schrapt hem
(`Remove`; de ingebouwde niet, en een routine met een open branch ook niet). Het ritme is `""` (alleen op verzoek),
`daily` of `after_merge` (`Routine.Schedule`, `SetSchedule`, ook te kiezen in Edit…). `RoutineInfo.Due` zegt of de
routine volgens zijn ritme aan de beurt is én kan starten (niet gepauzeerd, geen open branch, binnen het maximum):
dagelijks is 24 uur na de laatste run of na het instellen van het ritme, na een merge is de hoofdbranch verder
dan bij de laatste run of het instellen (`SeenHead`). Een nieuw ritme laat de routine dus niet meteen starten. De
backend plant niets zelf, want Claude Code start in een terminal van de app: `RoutinePlanner`
(`features/worktrees/routine-planner.ts`, ingeschakeld in `app.ts`) kijkt elke minuut en bij het openen of
een routine `due` is, en start hem dan zoals Run now, één tegelijk. Een routine die de planner probeerde komt
10 minuten niet terug, zodat een mislukte poging niet elke minuut herhaalt. Gevolg: alleen terwijl de app open is en
voor de repository die open is; een gemiste beurt loopt bij het openen in. Het maximum aan open branches, het pauzeren
na drie afwijzingen en "niet starten met een open branch" gelden ook voor de planner. Daarna ook af:
een vast tijdstip voor dagelijks (`daily@HH:MM`, in de tijdzone van de gebruiker; aan de beurt zodra dat tijdstip voorbij is
en de laatste run ervoor lag, dus na een gemist tijdstip start hij bij het openen) en een melding boven de lijst als de planner
een routine startte. Routines die tegelijk aan de beurt zijn, starten na elkaar, niet naast elkaar (de grens voor open
branches blijft gelden).

**Status (28 nov. 2026, release-routine).** Tweede ingebouwde routine: "Prepare a release" (`BuiltinRoutineRelease`, ritme alleen op verzoek). De agent zoekt de laatste tag, toont de commits en de release-notes (`build/release/notes.sh`), leest de CI-status van de main-commit, stelt de volgende versie voor en geeft de exacte tag- en pushcommando's. Hij tagt en pusht nooit en maakt geen commit: dat blijft aan de gebruiker (zie de aantekening over releases). Een run zonder commit telt als "nothing" en geeft zijn slot dus meteen terug.

**Status (28 nov. 2026, prune-routine).** Derde ingebouwde routine: "Prune old releases" (`BuiltinRoutinePrune`, alleen op verzoek). De agent kiest de Forgejo-compatibele remotes (eigen server, Codeberg), draait per remote de proefrun van `build/release/prune.sh` (zonder `--delete`, token uit `RELEASE_TOKEN`) en meldt wat er zou blijven en verdwijnen, met de exacte commando's. Hij verwijdert nooit zelf, pusht niet en maakt geen commit: het weghalen van releases blijft aan de gebruiker. Het script staat op main; de routine werkt dus pas in een worktree die main bevat.

**Status (22 nov. 2026, reparatie van het slot).** Een routine die niets vond houdt zijn slot niet meer
vast. Meldt de agent van een routine-run done (`AgentStatuses`) terwijl de branch nog op zijn beginpunt
staat (geen eigen commits), dan telt de run als `nothing found`: hij is niet meer open, de routine
kan weer starten en de lijst zegt "last run: nothing found" (`RoutineInfo.LastResult`, bewaard in
`RoutineRun.Nothing`, dus ook na een herstart). De lege branch en worktree worden opgeruimd, maar
alleen na een expliciete controle: geen commits, geen wijzigingen in de werkmap en geen genegeerde
bestanden. Is er iets, dan gebeurt er niets en blijft de run "waiting". Staat de worktree nog op slot
(Claude Code draait), dan geeft de run het slot toch vrij en probeert de volgende List het opruimen
opnieuw. Verwijderen gaat zonder Force, dus ook `WorktreeService.Remove` weigert bij wijzigingen.

## 81. Semantische conflicten vooraf

**Probleem.** Twee agent-branches die textueel schoon mergen, maar samen niet bouwen of een test
breken. De wachtrij ziet dat bij het mergen, dus laat. Het voorspellen van botsingen (46) en de
bewaking van ongecommit werk (19) kijken naar tekst.

**Idee.** Terwijl twee branches open staan, maakt de app op de achtergrond een proef-merge van elk
paar (`git merge-tree --write-tree`, zoals 46) en draait daarop het snelle controlecommando
(compileren, type-check, linter) in een wegwerp-worktree. Slaagt de merge maar faalt het
controlecommando, dan krijgen beide agents in de cockpit een waarschuwing: *A en B kunnen samen niet
bouwen: A hernoemt `Foo`, B roept `Foo` aan*. Dat is een **semantische** botsing. De gebruiker kan
beide agents de melding sturen (zoals 22).

**Sluit aan op.** `merge_outlook.go` (46), `agent_groups.go`, de botsingen (19), en het
controlecommando dat de wachtrij al per repository kent.

**Status (21 nov. 2026): eerste stap gebouwd.** `semantic_conflicts.go` (`SemanticService`). Per
repository staat in de instellingen een controlecommando (`buildCommands`, knop *Build check* in de
cockpit); de wachtrij kende alleen een testcommando, en tests zijn hier te traag. Zonder commando
gebeurt er niets. `List` (de cockpit vraagt het bij elke poll) zoekt de paren open agent-branches
met eigen commits, maakt van elk paar een proef-merge (`TrialMerge`) en draait het commando in een
wegwerp-worktree. Slaagt de merge en faalt het commando, dan komt er bij beide agents een
waarschuwing met de uitvoer, een melding (soort `semantic`) en *Send to both agents* (zoals 22).
Grenzen: hoogstens 10 paren, een paar wordt alleen opnieuw gecontroleerd als een van zijn commits
verandert, één controle tegelijk per repository, een time-out van 5 minuten en *Stop check*.
Bewuste keuzes: twee pogingen van dezelfde Best-of-N-opdracht vormen geen paar (er wordt er één
gekozen), en een paar waarvan één branch het commando ook alleen al laat falen, geeft geen
waarschuwing (dan ligt het niet aan de combinatie). Nog niet: de zin *A hernoemt Foo, B roept Foo
aan* (de waarschuwing toont de uitvoer van het commando), tests in de controle, en het controlecommando
voorstellen uit de projectbestanden.

**Status (nagekeken op 2 dec. 2026).** De drie punten onder "Nog niet" staan er. De zin staat in
`semantic_reason.go` ("one removes or renames Foo, and two uses it in new lines"), het voorstel voor het
commando komt uit `SuggestBuildCommand`, en wie dat aanvinkt laat na het bouwcommando ook het testcommando
van de wachtrij draaien (`BuildWithTests`, standaard uit).

**Eerste stap.** Alleen voor de paren die al in een groep staan, en alleen het type-check- of
bouwcommando. Geen tests, die zijn te traag voor op de achtergrond.

**Risico.** Rekentijd en lawaai. Daarom een bovengrens op het aantal paren, en de controle alleen na
een commit, niet bij elke bestandswijziging.

## 82. Een gedeeld geheugen voor agents

**Probleem.** Agent A ontdekt dat de integratietests een database nodig hebben en hoe je die
start. Agent B in een andere worktree ontdekt dat een uur later opnieuw.

**Idee.** Een notitieblok per repository, bereikbaar via MCP (17): `remember(onderwerp, tekst)` en
`recall(onderwerp)`. De app toont het in de cockpit; de gebruiker kan notities nalopen, bewerken en
verwijderen. Nieuwe agents krijgen de notities als resource (zie `docs/MCP-RESOURCES-PROMPTS.md`),
en de notities die vaak terugkomen kunnen als voorstel naar CLAUDE.md (62). Alles wat een agent
schrijft gaat door `redact`.

**Sluit aan op.** De MCP-server (17) met zijn bevestiging en auditlog voor alles wat iets wijzigt;
de resources en prompts.

**Eerste stap.** Twee MCP-tools en een lijst in de cockpit. Geen koppeling aan CLAUDE.md.

**Risico.** Verouderde of foutieve notities, die een volgende agent op een dwaalspoor zetten.
Elke notitie heeft een datum en een agent, en de gebruiker kan ze met één klik wissen. Notities
schrijven valt onder de bevestiging van MCP (aan, met audit), net als andere wijzigingen.

**Status (22 nov. 2026): eerste stap gebouwd.** `internal/services/agent_notes.go` (`NotesService` voor de
gebruiker, `AgentNotes` voor MCP) bewaart de notities in `<.git>/git-client-mx/memory/notes.json`, dus
nooit in een commit en gedeeld door alle worktrees. Een notitie heeft onderwerp (hoogstens 80 tekens),
tekst (4000), datum en de naam van de MCP-client; hoogstens 100 notities; wat een agent schrijft gaat
door `redact.Secrets`; hetzelfde onderwerp vervangt de tekst. MCP-tools (`internal/mcp/tools_notes.go`):
`remember` is een wijzigende actie in een nieuwe groep Notes (uit tenzij aangezet, bevestiging, auditlog),
`recall` en `list_notes` lezen; alle drie zeggen dat een notitie achtergrond is en geen opdracht. De
gebruiker leest, bewerkt en wist de notities onder Instellingen, tabblad MCP, sectie Agent notes.
Bewust niet: de resource `gitmx://notes` (de resources uit `docs/MCP-RESOURCES-PROMPTS.md` zijn nog
niet gebouwd, dus dat is geen kleine stap), koppeling met CLAUDE.md, automatisch meegeven aan nieuwe
agents, en de sessie van de agent (de MCP-client geeft alleen zijn naam op).

**Status (nagekeken op 2 dec. 2026).** Van "Bewust niet" is intussen gebouwd: de resources
`gitmx://notes` en `gitmx://notes/{topic}`, zelf een notitie toevoegen (**Add note**), `CLAUDE.md` inlezen als
notitie (`ImportClaudeMD`), en nieuwe agents de onderwerpen meegeven (alleen de onderwerpen, nooit de tekst;
per repository, standaard uit). Er gaat nog steeds niets van een notitie naar `CLAUDE.md`, en dat is een keuze:
dat is een instructiebestand, en een notitie is data. De sessie van de agent is niet nagekeken.

## 83. Een overdracht tussen agents

**Probleem.** Een agent loopt vast (of de context raakt vol) en je start een nieuwe. Alles wat de
eerste wist, is weg.

**Idee.** **Hand over…** in de cockpit maakt een overdrachtsnotitie uit wat de app al weet: de
opdracht, de commits tot nu toe, de ongecommitte wijzigingen (snapshot, 30), de tijdlijn van
prompts (41), en de laatste fout uit de wachtrij (22). Claude vat het samen tot: wat is gedaan, wat
faalt, wat is geprobeerd. De nieuwe agent start in dezelfde worktree (of een kopie) met die notitie
als eerste prompt. Voor een mens als ontvanger is het dezelfde tekst.

**Sluit aan op.** `prompt_snapshots.go` (41), het dossier (24), de snapshots (30) en de taakrij (43)
voor het starten.

**Eerste stap.** Zonder Claude: de notitie uit de bestaande gegevens samenstellen en aanbieden als
tekst die je zelf in de nieuwe terminal plakt.

**Risico.** Een overdracht die fouten van de eerste agent doorgeeft. Daarom staat er "wat is
geprobeerd" in, zodat de tweede de weg niet opnieuw bewandelt, en de notitie is vooraf te bewerken.

**Status (83, eerste stap af).** Hand over… staat in de kop van een agent in de cockpit
(`handover-button.ts`, `handover-dialog.ts`) en roept `HandoverService.Note` aan
(`internal/services/handover.go`). De notitie komt uit gegevens die de app al heeft: de vragen uit
record_intent als opdracht (anders de eerste opdracht uit de tijdlijn), de commits sinds de basis,
de ongecommitte bestanden, de laatste melding van de agent, de laatste fout uit de wachtrij
(conflict, tests, smells, review) en de laatste vijf opdrachten uit de tijdlijn van 41. Delen die de
app niet kent ontbreken. Alles gaat door `internal/redact` en de notitie blijft binnen
`MaxAgentTask`: past er te veel in, dan vallen de minst belangrijke delen als eerste weg. De
gebruiker bewerkt de tekst, kopieert hem, of start een nieuwe agent in een nieuwe worktree op de
branch van de oude, of in dezelfde (als daar geen agent draait), via CreateAgents en StartTaskInApp
zoals de taakrij.

**Status (83, vervolg, 26 nov. 2026).** Af: de samenvatting door Claude en de verse snapshot. **Summarize with Claude**
in de dialoog gaat langs de Prompt-bouwer (`assistant/handover_summary.go`, `service_handover.go`): elk deel van de
notitie (`Handover.Parts`) is een stuk dat de gebruiker kan doorstrepen, en `sendGated` toont het venster Show what is sent
als de repository om bevestiging vraagt (`SummarizeHandover` weigert dan met `assistant_confirm_required`). Claude geeft drie
lijsten (gedaan, faalt nog, geprobeerd); de app kort ze in, laat herhaling en lege punten weg en zet ze als blok
"Summary by Claude (check it against the code)" vóór het eerste deel van de notitie (`withSummary`), een eerdere samenvatting
vervangend. Claude leest de notitie die de app opnieuw samenstelt, niet de bewerkingen van de gebruiker. De verse snapshot is
`HandoverService.Snapshot` (reden `handover`); de frontend roept hem aan vlak voor **Start new agent**, niet bij Copy. Mislukt de
snapshot, dan gaat de overdracht door.
