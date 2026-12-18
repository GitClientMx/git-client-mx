# Releasevoorstel v0.57.0

Opgesteld op 18 december 2026. Er is niets getagd, gepusht of gepubliceerd.

- Versie: **v0.57.0** (minor: nieuwe functies, zoals MCP-toestemming per client, Markdown in Browse files, New agent
  in de top bar, pull requests op Dossiers en reviewen via Dossiers)
- Vorige tag: v0.56.0 (op `e19fb5ef`, 14 dec.), 90 commits geleden, 63 op de first-parent-lijn van `main`
- Te taggen commit: `1a5300c7190e6e83fd82784ec8e3409d67c11a6b` (`main`, gelijk aan `origin/main`)
- CI op die commit (origin, commit-status-API): **groen**, 5 van 5 geslaagd (CI-run 475: Go, Frontend, Prestaties,
  End-to-end; Site-run 476).
- Codeberg en GitHub: `main` staat daar op `6c0b72de`, twee merges achter.

## Nakijken vóór het taggen

De gegenereerde notes worden openbaar en lezen niet goed:

- Titels zijn chatzinnen, sommige afgekapt: "MCP-toestemming in Claude Desktop beant…", "Work on issue #113: Code
  review 16 dec.…", twee keer "Issue 101: het is gemerged, ga verder (…", "Onderzoek een testwachtrij zodat agent…",
  "Beschrijving die ik in de nieuw…", "Looks stuck moet blijven staan tot ik…".
- Vier uitleggen breken midden in een zin af, ondanks het afkappen op hele zinnen (19a2b80b): "in quarantaine
  gezet," (#119), "of een Answ" (#112), "die rejected naar de eigenaar stuurt. De" (#107) en "is de standa" (6 GB per
  agentslot). Vermoedelijk telt een regeleinde in de bron niet als zinsgrens.
- Drie keer dezelfde titel "ongebruikte frontend-code opruimen" (#120, #121, #122).
- Twee uitleggen noemen de gebruiker "hij"; beter "de gebruiker".
- Het meeste is intern (opruimen, events, testwachtrij, CLAUDE.md, security-reviewrondes) en hoort niet in de notes.

`release.yml` maakt de notes zelf; vervang de tekst na de run in de releases door die hieronder. Ik heb de functies
niet zelf in de app geprobeerd; de lijst komt uit de merge-berichten.

## Voorgestelde tekst

Wat er veranderd is sinds v0.56.0:

- MCP-toestemming per client: beantwoord de vraag in de app, in de client zelf (Claude Desktop, Claude Code, ook
  onderweg met /rc), of vertrouw de eigen toestemmingsvraag van de client. Push en andere gevaarlijke acties blijven in
  de app. De teksten in de instellingen zijn in gewone taal.
- Browse files toont Markdown opgemaakt, met een keuze Preview | Source, over de volle breedte.
- New agent: een knop in de top bar en op Dossiers, Worktrees en Repository, met een eigen icoon. In de dialoog kies
  je het Claude-model (de laatste keuze wordt onthouden), en een beschrijving blijft bewaard als je de agent niet
  meteen start.
- Dossiers toont de open issues en pull requests van de forge. Een vraag van een agent opent zijn dossier.
- Reviewen via Dossiers en Compare: commentaar met + in de kantlijn of met C, een overzicht en de review afronden.
- Op een issue reageren, in de app en via MCP (`comment_on_issue`); een nieuw issue wordt aan jou toegewezen.
- Rules: zelf een regel toevoegen, en zien of een regel helpt.
- Een ingebouwde routine controleert elke dag om 10:00 de gezondheid van de repository.
- De cockpit meldt een agent die in een lus zit; "Looks stuck" blijft staan tot je hem wegklikt.
- Meldingen staan rechtsonder samen op één kaart.
- Een kapot `settings.json` geeft nu een melding.
- Veiligheid: de servermodus luistert alleen op het eigen apparaat, de installer is veiliger, de assistent krijgt
  strengere regels voor git-opdrachten en symlinks, en een plan waarschuwt als een stap hooks van de repository
  start.

## Commando's

```sh
git tag -a v0.57.0 1a5300c7190e6e83fd82784ec8e3409d67c11a6b -m "Versie 0.57.0"
git push origin main
git push origin v0.57.0
git push codeberg main
git push codeberg v0.57.0
```

Het pushen van de tag naar `origin` start `release.yml`. Sinds v0.55.0 bouwt en ondertekent de laptop de
Windows-installer (`build/release/windows.sh v0.57.0`, zie `docs/ONDERTEKENEN.md`).

## Gegenereerde notes (`go run ./cmd/release-notes -previous v0.56.0 -ref main`, ongewijzigd)

Zo maakt `release.yml` ze: `refs/notes/agents` staat niet op origin, dus zonder de vragen van agents.

Wat er veranderd is sinds v0.56.0:

- toestemmingsteksten in gewone taal
  De gebruiker vroeg om de teksten in de instellingen zo te verduidelijken dat ook een leek begrijpt wat er staat. De kop, de drie keuzes en de uitleg per client zijn herschreven in gewone taal: "programma" in plaats van "client", met herkenbare namen voor Claude Code en Claude Desktop.
- MCP-toestemming per client kiezen
  Op verzoek: voor Claude Desktop is de eigen allow/deny van de client genoeg, maar push blijft in de app goedkeuren. Per client is er nu een derde keuze (TrustClient). Confirm keurt een actie goed zonder vraag als de client vertrouwd is en de actie niet Danger is.
- MCP-toestemming in Claude Desktop beantwoorden
  Gebruiker vroeg om toestemmingsvragen van MCP-tools in Claude Desktop en Claude Code in de client zelf te beantwoorden, en niet als popup in de app, ook wanneer de gebruiker met /rc niet thuis is. Het gekozen pad is elicitation, met de app als terugval.
- MCP-toestemming in Claude Desktop beant…
- markdown in Browse files volle breedte
  De gebruiker vroeg om de max-width van 52rem op .md in de markdown-viewer weg te halen, zodat de tekst de hele beschikbare breedte gebruikt. Deze branch verwijdert die ene regel uit markdown-view.scss. De wrapper .preview had geen eigen breedtegrens, dus er was verder niets nodig.
- .md renderen in Browse files
  In Browse files werden .md-bestanden ruw getoond; gevraagd was een weergave als gerenderde HTML. De branch leest de markdown met marked (GFM) in tokens en zet die als Angular-elementen neer, zonder innerHTML en zonder href op links. Browse files krijgt voor .md een Preview | Source-keuze.
- ongebruikte code in settings weg
  Store.Warning werd nooit getoond: een kapot settings.json werd wel in quarantaine gezet,
- ongebruikte code in services weg
  Issue #118 vroeg om ongebruikte code in internal/services op te ruimen, alleen waar de agent zeker van was. Op verzoek is Expires verwijderd; Clip(…, 60) is behouden.
- ongebruikte code in git en assistant weg
  Issue #117 vroeg om ongebruikte code in internal/git en internal/assistant op te ruimen, maar alleen waar de agent zeker van was. Ook de tak found == nil is op verzoek weggehaald.
- ongebruikte frontend-code opruimen
  Issue #120 vroeg om ongebruikte code in frontend core en shared op te ruimen, alleen waar de agent zeker van was. Punten 4 en 10 (behalve squashMerge) en Laag bleven bewust staan.
- ongebruikte frontend-code opruimen
  Issue #121 vroeg om ongebruikte code in de frontend van worktrees, dossiers, history en changes op te ruimen, alleen waar de agent zeker was. De branch verwijdert ongebruikte SCSS-regels en exports in 25 bestanden (netto 44 regels minder).
- ongebruikte frontend-code opruimen
  Issue #122 vroeg om ongebruikte code in de overige frontend-features op te ruimen, met de instructie alleen te verwijderen wat zeker ongebruikt is. Punten 1-7 zijn gedaan; punt 8 en de lage exports zijn bewust blijven staan.
- Meldingen: alles rechtsonder als één kaart in vier tonen (D51)
- New agent: hulpmiddelen op het vak, vier regels op één labelkolom (D50)
- model kiezen bij New agent en snapshot-fix
  Met deze merge kan de gebruiker het Claude-model overschrijven in het dialog van New agent, ook bij een start vanuit Dossiers en vanuit een issue. Modellen worden als alias aangeboden en de laatste keuze wordt onthouden (AgentModelStore in localStorage).
- Iconen in een groene knop krijgen de kleur van de tekst
- Review-dossier: opmerkingen zonder vinkjes, hooguit twee knoppen (D49)
- reviewen via Dossiers en Compare
  Reviewen via Compare was omslachtig. Fase 1 en 2 gaven het review-dossier ingangen in de cockpit, het vraag-dossier en Compare, en je schrijft commentaar met een + in de kantlijn of met C, in een composer onder de diff.
- Open issues en PR's in de Dossiers-gids
  Op de Dossiers-pagina staan nu open issues en open pull requests. De gebruiker vroeg de site daarop bij te werken en een nieuw screenshot te maken, met een tweede plaatje bij de secties en een opnieuw gemaakt dossiers.png.
- agent-knoppen krijgen een hoed met een bril
  Op de Dossiers-, Worktrees- en Repository-pagina starten knoppen een nieuwe agent. Die krijgen nu het hoed-met-bril-icoon, in de kleur van de knoptekst. Het icoon vervangt de vorige symbolen op zes knoppen. De hoed erft de tekstkleur. Alleen in de top bar blijft hij rood, via een aparte regel.
- New agent krijgt een hoed met een bril
  De gebruiker vond het icoon van New agent onduidelijk en vroeg om vijf alternatieven. Hij koos voorstel 5 (geheim agent). Dit merge brengt dat icoon in de top bar: een rode hoed met rechte rand en een bril. Naam en kleur bleven gelijk.
- knop New agent krijgt een gleufhoed
  De gebruiker vroeg om het icoon van de knop New agent in de top bar te vervangen door een gleufhoed, met een rode kleur.
- knop New agent in de top bar
  Er kwam een icoonknop zonder tekst om direct een nieuwe agent te starten, na Settings in de top bar. De knop toont een robot-icoon in plaats van een plus. Met een repository open gaat de klik naar /worktrees en roept dezelfde AgentLaunchActions.newAgent() aan als het command palette.
- pull requests op Dossiers
  Op de Dossiers-pagina staat een lijst met open issues. Die lijst is nu uitgebreid met open pull requests, direct onder de issues, met een knop Open die naar de pull request in de tab Repository gaat.
- toezicht en wachtende tools
  Issue #114 vroeg om de punten van de code review van 16 dec. voor agent-toezicht, grenzen en wait_for_queue_event in de backend af te maken. Punt 4 (stopAgent) is op verzoek van de gebruiker weggelaten.
- Work on issue #113: Code review 16 dec.…
- scheduler, testronde en routines
  Code review van 16 dec. vroeg om zeven bevindingen in scheduler, testronde en routines op te lossen (issue #112). Bij punt 4 koos de gebruiker dat elke prompt na een blocked-melding (via de hook UserPromptSubmit of een Answ
- testscripts en Dossiers-issues
  Code review van 16 dec. (issue #115) met acht punten: de git-hook deny-bare-tests, agent-test.sh, test-changed.sh, de Dossiers-issues en QuestionShow. Voor punt 3 is gekozen om lokaal ook golangci-lint, ESLint en ng build te draaien.
- beleid voor git-opdrachten
  Issue #116 (code review 16 dec.) vroeg om het beleid voor git-opdrachten van de assistent aan te scherpen. Punt 7 vroeg alleen om een betere melding.
- Dossiers: open issues van de forge tonen
- Docs: D48 open issues op Dossiers toegevoegd
- Dossiers: een vraag van een agent opent zijn question-dossier
- Issues: een nieuwe issue gaat naar de gebruiker van het token
- dagelijkse git-health-routine om 10:00
  Vraag: een routine die elke dag om 10.00 uur de health status van de git-repository controleert en optimaliseert.
- Docs: kop Events uit CLAUDE.md verwijderd
- naamconventie en tabellen uit de code (#109)
  De gebruiker vroeg om één afleidbare naam per event (draad, Go-constante, definitie, frontend), afgedwongen door een test, en om de tabellen in docs/events.md uit de broncode te laten genereren zodat ze niet kunnen verouderen. De conventies staan ook in CLAUDE.md.
- MCP-meldingen via de registry (#108)
  Het verzoek was issue #108: MCP-meldingen via de events-registry sturen in plaats van via een tap. De koppeling van een event naar een MCP-resource staat nu in een lijst bij het MCP-endpoint (eventResources en EventEmitted), niet als eigenschap in internal/events.
- listeners alleen via eigenaar (#107)
  Doel uit issue #107: interne listeners uniform en op één plek aanmelden. De aanmelding gaat nu via de methodes onLanded en onRejected op MergeQueue, die rejected naar de eigenaar stuurt. De
- getypeerde frontend-API voor events
  Issue #106: de frontend-API voor events uit de registry afleiden in plaats van met de hand schrijven. Het branch vervangt de wrappers door één generieke Backend.on over de CustomEvents-interface die Wails uit de registratie genereert, met de gegenereerde namen als BackendEvent.
- events getypeerd versturen (#105)
  Issue #105 vroeg om events getypeerd te versturen en de payloads een naam te geven. Gekozen is getypeerd versturen met benoemde Go-types en launch:open zonder data.
- events centraal registreren (#104)
  De gebruiker vroeg om inzicht in de events: wie ze stuurt en wie ze luistert. Dat staat nu in tabellen in docs/events.md. Verder is dit de eerste stap van de centralisatie (#104, epic #110): de eventnamen en losse payloads staan in internal/events, en de registraties in internal/events/wails.
- plan waarschuwt over repo-hooks
  Issue #102 punt 6: de plan-preview vermeldde niet dat goedgekeurde stappen (commit, merge, checkout, push) hooks van de repository starten. Plan.Notice noemt nu de actieve hooks uit git/hooks.go wanneer een stap zo'n hook zou raken.
- git-policy en symlinks in assistant
  Issue #102 vroeg om een security-review van internal/assistant op de git-policy-gaten en het lezen van symlinks (punten 1-5).
- reageren op issues in app en MCP
  Issue #103 vraagt om op een issue te kunnen reageren, in de app en via MCP (comment_on_issue).
- security-review ronde 9 afgerond
  Issue 101 vroeg om een security-review van de repo-config-afhandeling, en de agent heeft de laatste twee rondes gedaan. Ronde 8 zet de push op een expliciete refspec en laat skip-retest hernoemingen zien (--no-renames).
- security-review ronde 7 afgerond
  Vervolg op issue 101: de agent moest de nog ongelezen delen van de security-review nalopen, met twee reviewers.
- Issue 101: het is gemerged, ga verder (…
- security-review ronde 4 afgerond
  Issue 101 vraagt om de mechanische lage punten van de security-review af te ronden: symlinkcontrole op de overige plekken en validCloneURL.
- security-review ronde 3 afgerond
  Issue 101 vroeg om de rest van de services na te lezen, het middel in de done-melding te repareren en twee punten met laag risico op te lossen: de git-versie bij submodule-clone en de redirect-client.
- Issue 101: het is gemerged, ga rustig v…
- loopback-only server, veilige installer
  Issue 101 vroeg om #1 en #2 nu te doen, #5 alleen als proof of concept, en de rest later. Daarbij moest rekening worden gehouden met Windows en met Vite-tests zonder symlinks.
- fase 4, brede testruns geweigerd
  De gebruiker vroeg om fase 4 van de testwachtrij af te maken voordat hij een week gaat testen. Deze branch voegt een PreToolUse-hook in Node toe (scripts/hooks/deny-bare-tests.mjs, geregistreerd in .claude/settings.json).
- standaard 6 GB per agentslot
  Onderdeel van de testwachtrij voor agents (agent-test.sh en de eigen agentpool op de server). Na de volledige test met meerdere agents is de standa
- Onderzoek een testwachtrij zodat agent…
- Rules: zelf een regel toevoegen
  Gebruiker vroeg om handmatig regels te kunnen toevoegen. Op het bord Rules opent de knop "Add a rule…" de bestaande regeldialoog met een lege notitie, en het bord verschijnt nu ook als het leeg is.
- CLAUDE.md: draai de testsuite in WSL in plaats van Windows
- Ja, begin: eerst opruimen, dan he…
- Na "merge into main" moet een eve…
- Beschrijving die ik in de nieuw…
- Looks stuck moet blijven staan tot ik…
- Punt 4: injectietests voor de MCP-lee…
- Pak punt 3 op: loop-melding in de coc…
- Er mogen niet veel dingen tegelijk dr…
- Werk punt 1 uit: per CLAUDE.md-regel …
- Werk zelfstandig de documentatie bij voor de…
